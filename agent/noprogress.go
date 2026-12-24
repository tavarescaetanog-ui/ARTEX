package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrProofStallDetected is returned when prove_goal is refused repeatedly in
// one planner round. Local models retry the same close-by-proof path until
// the round or the task times out; this guard stops that loop with the last
// refusal so the operator can see why the goal stayed open.
var ErrProofStallDetected = errors.New("prove_goal stalled")

// ProofStallError carries how many refusals were seen and the last refusal.
type ProofStallError struct {
	Count  int
	Detail string
}

func (e *ProofStallError) Error() string {
	detail := strings.TrimSpace(e.Detail)
	if detail == "" {
		detail = "the last refusal carried no detail"
	}
	return fmt.Sprintf("%v: prove_goal was refused %d times in this round; last refusal: %s",
		ErrProofStallDetected, e.Count, detail)
}

func (e *ProofStallError) Is(target error) bool { return target == ErrProofStallDetected }

// ErrNoProgressDetected is returned when a run keeps calling read-only tools
// without writing a fact, finding, intent, or other graph change.
var ErrNoProgressDetected = errors.New("no-progress loop detected")

// NoProgressError names the last read-only tool and how many idle turns ran.
type NoProgressError struct {
	Turns int
	Tool  string
}

func (e *NoProgressError) Error() string {
	tool := e.Tool
	if tool == "" {
		tool = "read-only tools"
	}
	return fmt.Sprintf("%v: %d consecutive turns called only %s without recording a fact, finding, intent, or other graph write; stop repeating the same inspection and change approach, or escalate via ask_operator",
		ErrNoProgressDetected, e.Turns, tool)
}

func (e *NoProgressError) Is(target error) bool { return target == ErrNoProgressDetected }

type proofStallGuardKey struct{}
type noProgressGuardKey struct{}

// WithProofStallGuard enables the repeated-prove_goal-refusal guard. Planner
// rounds set it: workers do not have prove_goal.
func WithProofStallGuard(ctx context.Context) context.Context {
	return context.WithValue(ctx, proofStallGuardKey{}, true)
}

func proofStallGuardFromContext(ctx context.Context) bool {
	on, _ := ctx.Value(proofStallGuardKey{}).(bool)
	return on
}

// WithNoProgressGuard enables the read-only no-progress guard for planner and
// worker runs. Chat and goal-decomposition runs leave it off so a short
// inspection turn is not aborted.
func WithNoProgressGuard(ctx context.Context) context.Context {
	return context.WithValue(ctx, noProgressGuardKey{}, true)
}

func noProgressGuardFromContext(ctx context.Context) bool {
	on, _ := ctx.Value(noProgressGuardKey{}).(bool)
	return on
}

// plannerLoopAbort turns a capture-path loop abort into a planning error the
// operator can act on. Other errors pass through unchanged.
func plannerLoopAbort(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, ErrFailLoopDetected), errors.Is(err, ErrProofStallDetected), errors.Is(err, ErrNoProgressDetected):
		return err
	default:
		return nil
	}
}

const (
	proofStallDefaultRefuse = 4
	noProgressDefaultTurns  = 8
)

func proofStallThreshold() int {
	return envIntInRange("ARTEX_PROOFSTALL_REFUSE", proofStallDefaultRefuse, 2, 20)
}

func noProgressTurnThreshold() int {
	return envIntInRange("ARTEX_NOPROGRESS_TURNS", noProgressDefaultTurns, 3, 40)
}

// proofStallDetector counts refused prove_goal results in one run. A success
// resets the count: the model closed a goal and the next refusal is a new
// attempt, not a stall.
type proofStallDetector struct {
	refused int
	last    string
}

func newProofStallDetector() *proofStallDetector { return &proofStallDetector{} }

func (d *proofStallDetector) onToolResult(tool, output string, isError bool) *ProofStallError {
	if d == nil || tool != "prove_goal" {
		return nil
	}
	if !isError {
		d.refused = 0
		d.last = ""
		return nil
	}
	d.refused++
	d.last = strings.TrimSpace(untrustedFenceRe.ReplaceAllString(output, ""))
	if d.refused >= proofStallThreshold() {
		return &ProofStallError{Count: d.refused, Detail: firstLine(d.last, 400)}
	}
	return nil
}

// progressWriteTools are calls that change the exploration graph or persist
// work product. A successful call of one of these resets the idle-turn count.
var progressWriteTools = map[string]bool{
	"record_fact": true, "report_finding": true, "insert_assets": true,
	"add_intent": true, "prove_goal": true, "goal_met": true,
	"record_coverage": true, "ingest_scan": true, "ingest_bbot": true,
	"ingest_android_surface": true, "ingest_source_surface": true,
	"save_task_credential": true, "add_task_scope": true, "add_company_scope": true,
	"upsert_hypothesis": true, "record_capability": true, "checkpoint": true,
	"TodoWrite": true, "Write": true, "Edit": true, "MultiEdit": true,
	"report_planning_wait": true, "add_hint": true, "add_task_hint": true,
	"set_goals": true, "set_constraints": true, "kill_work": true, "steer_work": true,
}

// readOnlyInspectTools are successful calls that do not themselves count as
// progress. Bash, WebFetch and scanners stay out: they can be the work.
var readOnlyInspectTools = map[string]bool{
	"graph_overview": true, "list_findings": true, "list_facts": true,
	"list_goals": true, "list_assets": true, "list_companies": true,
	"list_untested_assets": true, "list_planning_continuations": true,
	"list_task_credentials": true, "node_detail": true, "get_task_node_detail": true,
	"get_intent_context": true, "get_worker_output": true, "get_worker_trace": true,
	"search_all_worker_traces": true, "get_finding_traffic": true,
	"lease_status": true, "task_brief": true, "knowledge_lookup": true,
	"cve_lookup": true, "expand_digest": true, "Sleep": true, "Read": true,
	"LS": true, "Glob": true, "Grep": true,
}

// noProgressDetector counts consecutive model turns whose tool calls were all
// successful read-only inspections. A write, a failed call, or a tool that
// can change the target resets the count.
type noProgressDetector struct {
	idleTurns int
	lastTool  string
	turnTools []string
	turnWrite bool
	turnFail  bool
	turnOther bool
	sawResult bool
}

func newNoProgressDetector() *noProgressDetector { return &noProgressDetector{} }

func (d *noProgressDetector) onToolUse(tool string) *NoProgressError {
	if d == nil {
		return nil
	}
	// A new tool call after this turn already produced results means the
	// previous model turn is over, even if a usage event was not emitted.
	var tripped *NoProgressError
	if len(d.turnTools) > 0 && (d.turnWrite || d.turnFail || d.turnOther || d.sawResult) {
		tripped = d.onTurnEnd()
	}
	d.turnTools = append(d.turnTools, tool)
	return tripped
}

func (d *noProgressDetector) onToolResult(tool string, isError bool) {
	if d == nil {
		return
	}
	d.sawResult = true
	if isError {
		d.turnFail = true
		return
	}
	if progressWriteTools[tool] {
		d.turnWrite = true
		return
	}
	if !readOnlyInspectTools[tool] {
		d.turnOther = true
	}
	if tool != "" {
		d.lastTool = tool
	}
}

// onTurnEnd is called at each usage event (one per model turn). It returns a
// *NoProgressError once idleTurns reaches the threshold.
func (d *noProgressDetector) onTurnEnd() *NoProgressError {
	if d == nil {
		return nil
	}
	tools := d.turnTools
	write, fail, other := d.turnWrite, d.turnFail, d.turnOther
	d.turnTools = nil
	d.turnWrite, d.turnFail, d.turnOther, d.sawResult = false, false, false, false
	if len(tools) == 0 {
		// A text-only turn is not a read-only inspection loop.
		d.idleTurns = 0
		return nil
	}
	if write || fail || other {
		d.idleTurns = 0
		return nil
	}
	d.idleTurns++
	if d.idleTurns >= noProgressTurnThreshold() {
		return &NoProgressError{Turns: d.idleTurns, Tool: d.lastTool}
	}
	return nil
}
