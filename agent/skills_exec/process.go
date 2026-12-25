package skills_exec

import "fmt"

// Doppelganging returns structured demo evidence.
func Doppelganging() string {
	return fmt.Sprintf("doppelganging demo=1 txf_used=1 section_mapped=1")
}

// Hollowing returns structured demo evidence.
func Hollowing() string {
	return fmt.Sprintf("hollowing demo=1 unmap=1 write=1")
}

// HalosGate returns structured demo evidence.
func HalosGate() string {
	return fmt.Sprintf("halos_gate demo=1 ssn_extracted=1 stub=1")
}
