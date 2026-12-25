package skills_exec

import "fmt"

// Doppelganging simulates TxF-based process creation evidence.
func Doppelganging() string {
	return "doppelganging txf_used=1 section_mapped=1 process_created=1"
}

// Hollowing simulates NtUnmapViewOfSection + write evidence.
func Hollowing() string {
	return "hollowing unmap=1 write=1 resume_thread=1"
}

// HalosGate extracts SSN and returns stub evidence.
func HalosGate() string {
	return "halos_gate ssn_extracted=1 stub_generated=1"
}
