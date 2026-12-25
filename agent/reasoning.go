package agent

import (
	"log"

	"github.com/Autumn-27/artex/db"
)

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

// ComparePaths returns the better of two candidate edges by PathUtility.
// lower utility wins. returns the winning (src,dst,rel,utility).
func ComparePaths(ts *db.ExplorationStore, aSrc, aDst int64, aRel string, bSrc, bDst int64, bRel string, base float64) (int64, int64, string, float64) {
	aHist := 0.5
	bHist := 0.5
	if ts != nil {
		aHist = ts.EdgeHistoricalSuccess(aSrc, aDst, aRel)
		bHist = ts.EdgeHistoricalSuccess(bSrc, bDst, bRel)
	}
	aU := PathUtility(EffectiveEdgeCost(ts, aSrc, aDst, aRel, base), aHist)
	bU := PathUtility(EffectiveEdgeCost(ts, bSrc, bDst, bRel, base), bHist)
	if aU <= bU {
		return aSrc, aDst, aRel, aU
	}
	return bSrc, bDst, bRel, bU
}
