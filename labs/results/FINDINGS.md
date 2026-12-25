# Lab Findings (static + attempted run)

## Environment
- `go` not present → all labs fail with "go: not found".
- No Postgres → migration and detection_done untested.

## What does not work / is weak

1. **InsertBypassEdge**
   - built a payload string and never stored it.
   - `ON CONFLICT DO NOTHING` lacked constraint columns (fixed).

2. **LogDecision**
   - only `log.Printf`. Nothing is written to the graph.
   - audit is lost on restart.

3. **HeapSequenceReal**
   - allocates local slices and takes addresses.
   - slices can be collected; addresses are not stable.
   - not a real SLUB/feng-shui against a target.

4. **sessionSkillRunner**
   - CallSkill path exists but no agentcore type implements SkillCaller.
   - always falls back.

5. **Planner integration**
   - SelectEdgeWithCost / ChoosePath are called with dummy IDs (0,0).
   - real edge selection still does not query the cost columns.

6. **Attack modules**
   - Doppelganging, Hollowing, HalosGate, CETBypass return static strings.
   - no interaction with a target or the traffic evidence store.

## What to improve (priority)

1. Persist LogDecision (table or edge metadata).
2. Make planner pass real src/dst when calling ChoosePath.
3. Stabilize or remove HeapSequenceReal addresses; or document it as local-only demo.
4. Add a SkillCaller adapter once agentcore exposes the method.
5. Run labs in an environment with Go 1.22+ and Postgres.
