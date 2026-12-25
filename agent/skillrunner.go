package agent

import "log"

// staticSkillRunner is a placeholder SkillRunner until the harness meta-tool is wired.
type staticSkillRunner struct{}

func (s staticSkillRunner) RunSkill(name string, input map[string]any) ([]DetectionResult, error) {
	log.Printf("[skillrunner] RunSkill %s (static placeholder — replace with harness meta-tool)", name)
	if name == "detection-initial" {
		return []DetectionResult{
			{Tool: "detection-initial", Output: "CONFIG_KASAN_HW_TAGS=y; HVCI=enabled", Rel: "detects"},
		}, nil
	}
	return nil, nil
}

// NewStaticSkillRunner returns the placeholder runner.
func NewStaticSkillRunner() SkillRunner { return staticSkillRunner{} }

// harnessSkillRunner is the future implementation that forwards to the session Skill meta-tool.
// Wire it when the agentcore.Session exposes a direct Skill call.
type harnessSkillRunner struct {
	// session *agentcore.Session
}

func (h harnessSkillRunner) RunSkill(name string, input map[string]any) ([]DetectionResult, error) {
	log.Printf("[skillrunner] harness RunSkill %s (not yet wired to session)", name)
	return NewStaticSkillRunner().RunSkill(name, input)
}

// UseHarnessRunner returns the harness-oriented runner (falls back to static).
func UseHarnessRunner() SkillRunner { return harnessSkillRunner{} }
