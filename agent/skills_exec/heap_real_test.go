package skills_exec

import "testing"

func TestHeapSequenceReal(t *testing.T) {
	markers, ev := HeapSequenceReal(4)
	if len(markers) != 4 || ev == "" {
		t.Fatalf("demo failed: %v %s", markers, ev)
	}
	if markers[0] != "local-slot-0" {
		t.Fatalf("unexpected marker %s", markers[0])
	}
}
