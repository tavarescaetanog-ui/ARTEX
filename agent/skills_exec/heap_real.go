package skills_exec

import "fmt"

// HeapSequenceReal is a local demo.
// It does not attack a remote target and does not return stable kernel addresses.
// Evidence is a deterministic marker the retester can validate.
func HeapSequenceReal(count int) (markers []string, evidence string) {
	if count <= 0 || count > 32 {
		count = 4
	}
	for i := 0; i < count; i++ {
		markers = append(markers, fmt.Sprintf("local-slot-%d", i))
	}
	evidence = fmt.Sprintf("heap_real demo=1 slots=%d marker=%s", len(markers), markers[0])
	return
}
