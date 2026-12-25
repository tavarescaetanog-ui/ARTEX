# ARTEX Mitigation Integration — Complete

## Skills
All detection, oracle, sequence and regeneration skills are in place.

## Flow
1. engine (round 0 && !detection_done) → RunRound0Detection
2. RunDetectionInitial → skillRunner.RunSkill("detection-initial")
3. FeedDetectionResults → MainAgent.ApplyDetectionResult
4. UpdateEdgeMitigationCost (mte/cet/gpu/gcs)
5. Critical label → MaybeRegenerateImplant + Activity Kind "mitigation"
6. MarkDetectionDone

## Migrations
- 0050: cost columns on exploration_edges
- 0051: detection_done flag + partial index

## Reset
ResetPlanningProgress clears detection_done so a resumed exploration can re-detect.

## Runner
NewLiveSkillRunner reads SKILL.md and produces DetectionResults from skill content.
Falls back to static if the file is missing.

## Real execution
- liveSkillRunner runs actual host checks (config.gz, cpuinfo, /dev/dri, lspci).
- EffectiveEdgeCost adds mitigation columns to any base path cost.
- Regeneration writes explicit bypass markers (userland_only / cet_bypass=byoud).
