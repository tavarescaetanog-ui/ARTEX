package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestProofStallDetectorTripsAfterRepeatedRefusals(t *testing.T) {
	t.Setenv("ARTEX_PROOFSTALL_REFUSE", "3")
	d := newProofStallDetector()
	if err := d.onToolResult("prove_goal", "prove_goal refused: finding 1 cannot close goal 2", true); err != nil {
		t.Fatalf("first refusal: %v", err)
	}
	if err := d.onToolResult("list_goals", "ok", false); err != nil {
		t.Fatalf("unrelated tool: %v", err)
	}
	if err := d.onToolResult("prove_goal", "prove_goal refused: finding 1 cannot close goal 2", true); err != nil {
		t.Fatalf("second refusal: %v", err)
	}
	err := d.onToolResult("prove_goal", "prove_goal refused: traffic capture is currently OFF", true)
	if err == nil {
		t.Fatal("third refusal must trip the stall guard")
	}
	if !errors.Is(err, ErrProofStallDetected) {
		t.Fatalf("errors.Is = false for %T", err)
	}
	if !strings.Contains(err.Error(), "traffic capture is currently OFF") {
		t.Fatalf("error %q must carry the last refusal", err.Error())
	}
}

func TestProofStallDetectorResetsOnSuccess(t *testing.T) {
	t.Setenv("ARTEX_PROOFSTALL_REFUSE", "2")
	d := newProofStallDetector()
	_ = d.onToolResult("prove_goal", "refused", true)
	if err := d.onToolResult("prove_goal", "goal 1 marked met", false); err != nil {
		t.Fatalf("success must not trip: %v", err)
	}
	if err := d.onToolResult("prove_goal", "refused again", true); err != nil {
		t.Fatalf("count must reset after success, got %v", err)
	}
}

func TestNoProgressDetectorTripsOnIdleReadOnlyTurns(t *testing.T) {
	t.Setenv("ARTEX_NOPROGRESS_TURNS", "3")
	d := newNoProgressDetector()
	trip := func() *NoProgressError {
		d.onToolUse("graph_overview")
		d.onToolResult("graph_overview", false)
		return d.onTurnEnd()
	}
	if trip() != nil || trip() != nil {
		t.Fatal("must not trip before the threshold")
	}
	err := trip()
	if err == nil {
		t.Fatal("third idle turn must trip")
	}
	if !errors.Is(err, ErrNoProgressDetected) {
		t.Fatalf("errors.Is = false for %T", err)
	}
}

func TestNoProgressDetectorResetsOnWriteOrFailure(t *testing.T) {
	t.Setenv("ARTEX_NOPROGRESS_TURNS", "3")
	d := newNoProgressDetector()
	idle := func() {
		d.onToolUse("list_facts")
		d.onToolResult("list_facts", false)
		if err := d.onTurnEnd(); err != nil {
			t.Fatalf("unexpected trip: %v", err)
		}
	}
	idle()
	idle()
	d.onToolUse("record_fact")
	d.onToolResult("record_fact", false)
	if err := d.onTurnEnd(); err != nil {
		t.Fatalf("write must reset: %v", err)
	}
	idle()
	idle()
	d.onToolUse("Bash")
	d.onToolResult("Bash", false)
	if err := d.onTurnEnd(); err != nil {
		t.Fatalf("Bash success is work, not idle inspection: %v", err)
	}
	idle()
	d.onToolUse("list_facts")
	d.onToolResult("list_facts", true)
	if err := d.onTurnEnd(); err != nil {
		t.Fatalf("a failed call must reset: %v", err)
	}
}

func TestLoopGuardContextFlags(t *testing.T) {
	if proofStallGuardFromContext(context.Background()) || noProgressGuardFromContext(context.Background()) {
		t.Fatal("guards must be off by default")
	}
	if !proofStallGuardFromContext(WithProofStallGuard(context.Background())) {
		t.Fatal("proof-stall guard must turn on")
	}
	if !noProgressGuardFromContext(WithNoProgressGuard(context.Background())) {
		t.Fatal("no-progress guard must turn on")
	}
}
