# Lab Findings — after remaining fixes

## Fixed this round
- Planner now calls FirstEdge() and uses real src/dst when an edge exists.
- LogDecision persists (0052).
- Attack modules return consistent demo=1 evidence.
- NoopSkillCaller provides a concrete SkillCaller.

## Still environmental
- go binary absent → labs cannot execute.
- no Postgres → decision_log and detection_done untested at runtime.
- agentcore still has no CallSkill; NoopSkillCaller is the stand-in.

## Ready
Code paths for cost, decision log, demo execution, and session caller are consistent.
Runtime validation needs Go + Postgres.
