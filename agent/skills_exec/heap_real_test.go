package skills_exec

import "testing"

func TestHeapSequenceReal(t *testing.T) {
	addrs, ev := HeapSequenceReal(4)
	if len(addrs) != 4 || ev == "" {
		t.Fatalf("real heap spray failed: %v %s", addrs, ev)
	}
}
