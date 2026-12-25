package agent

import (
	"strings"
	"testing"
)

func TestClassifyMitigation(t *testing.T) {
	cases := []struct {
		out  string
		want string
	}{
		{"CONFIG_KASAN_HW_TAGS=y", "kernel_mte_active"},
		{"gpu_shared true", "gpu_sidechannel"},
		{"GCSPR_EL0 set", "gcs_present"},
		{"HVCI enabled", "cet_active"},
		{"mte_sync mode", "mte_sync"},
		{"nothing", ""},
	}
	for _, c := range cases {
		if got := ClassifyMitigation("check", c.out); got != c.want {
			t.Errorf("ClassifyMitigation(%q) = %q, want %q", c.out, got, c.want)
		}
	}
}

func TestApplyMitigationLabel(t *testing.T) {
	col, delta := ApplyMitigationLabel("kernel_mte_active")
	if col != "mte_cost" || delta != 0.8 {
		t.Errorf("kernel_mte_active: got %s %f", col, delta)
	}
	col, delta = ApplyMitigationLabel("unknown")
	if col != "" || delta != 0 {
		t.Errorf("unknown: got %s %f", col, delta)
	}
}

func TestShouldRunDetectionInitial(t *testing.T) {
	if !ShouldRunDetectionInitial(0) {
		t.Error("round 0 should trigger")
	}
	if ShouldRunDetectionInitial(1) {
		t.Error("round 1 should not trigger")
	}
}

func TestMaybeRegenerateImplant(t *testing.T) {
	m := &MainAgent{}
	newImpl, bypass, err := m.MaybeRegenerateImplant("cet_active", "original")
	if err != nil || bypass != "byoud" || newImpl == "original" {
		t.Errorf("cet regeneration failed: %v %s %s", err, bypass, newImpl)
	}
	_, bypass, _ = m.MaybeRegenerateImplant("other", "original")
	if bypass != "" {
		t.Errorf("non-critical should not regenerate")
	}
}

func TestStaticSkillRunner(t *testing.T) {
	r := NewStaticSkillRunner()
	results, err := r.RunSkill("detection-initial", nil)
	if err != nil || len(results) == 0 || results[0].Tool != "detection-initial" {
		t.Fatalf("static runner failed: %v %v", err, results)
	}
	empty, err := r.RunSkill("other", nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("unexpected results for other skill")
	}
}

func TestLiveSkillRunner(t *testing.T) {
	r := NewLiveSkillRunner("../skills")
	results, err := r.RunSkill("detection-initial", nil)
	if err != nil || len(results) == 0 {
		t.Fatalf("live runner failed: %v", err)
	}
	found := false
	for _, res := range results {
		if strings.Contains(res.Output, "KASAN") || strings.Contains(res.Output, "checked") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected detection output, got %v", results)
	}
}

func TestPathUtility(t *testing.T) {
	u := PathUtility(0.8, 0.2)
	if u < 1.5 || u > 1.7 {
		t.Errorf("unexpected utility %f", u)
	}
	if !ShouldUseSideChannel(0.8) {
		t.Error("high cost should allow side-channel")
	}
	if ShouldUseSideChannel(0.3) {
		t.Error("low cost should not allow side-channel")
	}
	seq := OrderedHeapSequence("test")
	if len(seq) != 3 {
		t.Errorf("heap sequence length %d", len(seq))
	}
}
