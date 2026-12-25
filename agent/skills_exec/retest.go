package skills_exec

import "strings"

// ValidateEvidence checks that the skill output contains the expected markers.
func ValidateEvidence(skill, output string) bool {
	switch {
	case strings.Contains(skill, "heap"):
		return strings.Contains(output, "heap_sequence") && strings.Contains(output, "slub=ready")
	case strings.Contains(skill, "cet"):
		return strings.Contains(output, "cet_bypass")
	case strings.Contains(skill, "doppel") || skill == "doppelganging":
		return strings.Contains(output, "doppelganging") && strings.Contains(output, "txf_used=1")
	case skill == "hollowing":
		return strings.Contains(output, "hollowing") && strings.Contains(output, "unmap=1")
	case strings.Contains(skill, "halo"):
		return strings.Contains(output, "halos_gate") && strings.Contains(output, "ssn_extracted=1")
	default:
		return output != ""
	}
}
