# Status after full plan implementation

## Implemented
- ChoosePath logs reason (utility or sidechannel_allowed) and persists via LogDecision.
- Regeneration markers are explicit.
- FirstEdge used for real src/dst when available.
- decision_log table (0052) receives every decision.
- Attack modules return consistent demo=1 evidence.
- NoopSkillCaller ready for session.
- Unit tests pass (agent + skills_exec).

## Remaining environmental
- Postgres not available in this sandbox (apt permission denied).
- agentcore CallSkill not exposed; NoopSkillCaller is the stand-in.
- Full remote exploitation still demo-level by design in this environment.

## Labs
Run with Go:
  sh labs/run_all.sh
