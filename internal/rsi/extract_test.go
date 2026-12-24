package rsi

import "testing"

func TestExtract(t *testing.T) {
	steps := []RunStep{
		{Index: 0, Tool: "ffuf", Skill: "web-content-enum", Status: "tool_missing"},
		{Index: 1, Tool: "sqlmap", Skill: "sqli-discovery", Status: "failed", Error: "exit 4"},
		{Index: 2, Tool: "curl", Skill: "sqli-discovery", Status: "ok", Operator: true},
		{Index: 3, Tool: "nuclei", Skill: "web-content-enum", Status: "ok", Duration: 400000},
		{Index: 4, Tool: "bash", Status: "ok"},
	}
	got := Extract(steps, "run-9")
	want := map[string]int{GapMissingTool: 1, GapSkillFailure: 1, GapManualIntervention: 1, GapSlowPath: 1}
	if len(got) != len(want) {
		t.Fatalf("extraiu %d, quer %d: %+v", len(got), len(want), got)
	}
	for _, l := range got {
		want[l.GapType]--
		if l.SourceRunID != "run-9" {
			t.Fatalf("run id perdido: %+v", l)
		}
		if l.Status != "" && l.Status != StatusPending {
			t.Fatalf("status pré-definido: %+v", l)
		}
	}
	for gt, n := range want {
		if n != 0 {
			t.Fatalf("%s faltou", gt)
		}
	}
}

func TestRecordFromRun(t *testing.T) {
	s := newStore(t)
	steps := []RunStep{{Tool: "ffuf", Skill: "web-content-enum", Status: "tool_missing"}}
	n, err := RecordFromRun(t.Context(), s, "run-1", steps)
	if err != nil || n != 1 {
		t.Fatalf("record: %d %v", n, err)
	}
	pending, _ := s.ListPending(t.Context(), 10)
	if len(pending) != 1 || pending[0].Status != StatusPending {
		t.Fatalf("não gravou pendente: %+v", pending)
	}
}

func TestRecordFromRunSemRunID(t *testing.T) {
	s := newStore(t)
	if _, err := RecordFromRun(t.Context(), s, "", nil); err == nil {
		t.Fatal("esperava erro sem run id")
	}
}

func TestBuildInjectionSoAprovadas(t *testing.T) {
	in := BuildInjection([]Lesson{
		{ID: 1, SkillSlug: "a", GapType: GapSlowPath, Trigger: "x", Status: StatusPending},
		{ID: 2, SkillSlug: "b", GapType: GapMissingTool, Trigger: "y", Status: StatusApproved},
		{ID: 3, SkillSlug: "c", GapType: GapSlowPath, Trigger: "z", Status: StatusRejected},
	}, 0)
	if len(in.IDs) != 1 || in.IDs[0] != 2 {
		t.Fatalf("injeção inesperada: %+v", in)
	}
}
