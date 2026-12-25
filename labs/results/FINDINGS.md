# Lab Findings — after improvements

## Fixed
- InsertBypassEdge: explicit ON CONFLICT target.
- LogDecision: now INSERTs into decision_log (migration 0052).
- HeapSequenceReal: stable local demo markers, no dangling pointers.

## Still limited
- Planner calls ChoosePath/SelectEdgeWithCost with src=0,dst=0.
  Real edge IDs are not yet plumbed from the planning loop.
- sessionSkillRunner has no concrete SkillCaller (agentcore has no CallSkill).
- Attack modules other than heap demo still return static evidence.
- Labs cannot run here: go binary absent, no Postgres.

## Retest
- Static review: LogDecision and heap demo are consistent.
- Runtime retest requires Go + Postgres.
