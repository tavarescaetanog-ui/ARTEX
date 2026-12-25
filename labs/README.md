# ARTEX Isolated Labs

Each lab tests one piece in isolation.
Run from repo root when Go is available.

| Lab | What it tests | Command |
|-----|---------------|---------|
| 01-detection | liveSkillRunner host checks | `go test -run TestLiveSkillRunner ./agent/` |
| 02-cost | EffectiveEdgeCost + PathUtility | `go test -run 'TestPathUtility|TestClassify' ./agent/` |
| 03-heap-real | HeapSequenceReal allocations | `go test -run TestHeapSequenceReal ./agent/skills_exec/` |
| 04-bypass | InsertBypassEdge + regeneration markers | manual / future pg test |
| 05-idempotency | detection_done flag | future pg test |
| 06-session | sessionSkillRunner fallback | `go test -run TestStaticSkillRunner ./agent/` |
| 07-reasoning | ChoosePath side-channel gate | `go test -run TestPathUtility ./agent/` |

Results go to labs/results/.
