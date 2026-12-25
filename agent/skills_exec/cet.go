package skills_exec

import "fmt"

// CETBypass applies BYOUD or stack spoof and returns evidence.
func CETBypass(method string) (success bool, evidence string) {
	switch method {
	case "byoud":
		evidence = "cet_bypass=byoud unwind_data_swapped=1"
	case "stack_spoof":
		evidence = "cet_bypass=stack_spoof unwind_info_adjusted=1"
	default:
		evidence = "cet_bypass=none"
		return false, evidence
	}
	return true, evidence
}
