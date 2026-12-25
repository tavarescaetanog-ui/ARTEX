package skills_exec

import "fmt"

// CETBypass returns structured demo evidence for the chosen method.
func CETBypass(method string) (bool, string) {
	switch method {
	case "byoud", "stack_spoof":
		return true, fmt.Sprintf("cet_bypass demo=1 method=%s", method)
	default:
		return false, "cet_bypass demo=1 method=none"
	}
}
