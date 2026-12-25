package agent

// Integration point: after a detection skill returns, the mainagent calls:
//
//	label := ClassifyMitigation(toolName, output)
//	if col, delta := ApplyMitigationLabel(label); col != "" {
//	    // UPDATE exploration_edges SET col = col + delta WHERE ...
//	}
//
// The planner then uses MitigationCost when computing path utility.
