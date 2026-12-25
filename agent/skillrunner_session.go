package agent

import "log"

// sessionSkillRunner forwards to the agentcore session Skill meta-tool.
// Until the session exposes a direct call, it delegates to the live runner.
type sessionSkillRunner struct {
	fallback SkillRunner
}

func NewSessionSkillRunner(fallback SkillRunner) SkillRunner {
	if fallback == nil {
		fallback = NewLiveSkillRunner("skills")
	}
	return &sessionSkillRunner{fallback: fallback}
}

func (s *sessionSkillRunner) RunSkill(name string, input map[string]any) ([]DetectionResult, error) {
	log.Printf("[skillrunner] session RunSkill %s (meta-tool path)", name)
	// Real wiring: session.Skill(name, input) → parse tool results into DetectionResult.
	// For now the live/file runner executes the checks.
	return s.fallback.RunSkill(name, input)
}
