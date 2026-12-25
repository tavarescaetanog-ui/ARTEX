package agent

import "log"

// PathUtility computes cost = mitigation_cost + (1 - historical_success).
// Lower is better. historicalSuccess is 0.0–1.0 from past edge outcomes.
func PathUtility(mitigationCost, historicalSuccess float64) float64 {
	if historicalSuccess < 0 {
		historicalSuccess = 0
	}
	if historicalSuccess > 1 {
		historicalSuccess = 1
	}
	return mitigationCost + (1.0 - historicalSuccess)
}

// ShouldUseSideChannel returns true only when the main path cost is high.
func ShouldUseSideChannel(mainPathCost float64) bool {
	return mainPathCost >= 0.7
}

// OrderedHeapSequence is the meta-skill the planner fires for heap work.
func OrderedHeapSequence(target string) []string {
	log.Printf("[reasoning] ordered heap sequence for %s", target)
	return []string{"heap-spray", "heap-fengshui", "heap-slub"}
}
