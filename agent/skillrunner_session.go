package agent

import "log"

// SkillCaller is the real agentcore session Skill entry when available.
type SkillCaller interface {
	CallSkill(name string, input map[string]any) (output string, err error)
}

type sessionSkillRunner struct {
	caller   SkillCaller
	fallback SkillRunner
}

func NewSessionSkillRunner(fallback SkillRunner) SkillRunner {
	if fallback == nil {
		fallback = NewLiveSkillRunner("skills")
	}
	return &sessionSkillRunner{fallback: fallback}
}

// SetSkillCaller attaches the real session caller.
func (s *sessionSkillRunner) SetSkillCaller(c SkillCaller) {
	s.caller = c
}

func (s *sessionSkillRunner) RunSkill(name string, input map[string]any) ([]DetectionResult, error) {
	if s.caller != nil {
		log.Printf("[skillrunner] session.CallSkill %s", name)
		out, err := s.caller.CallSkill(name, input)
		if err != nil {
			return nil, err
		}
		return []DetectionResult{{Tool: name, Output: out, Rel: "yields"}}, nil
	}
	log.Printf("[skillrunner] no session caller, using fallback for %s", name)
	return s.fallback.RunSkill(name, input)
}

// NoopSkillCaller is a concrete SkillCaller for tests and until agentcore exposes CallSkill.
type NoopSkillCaller struct{}

func (n NoopSkillCaller) CallSkill(name string, input map[string]any) (string, error) {
	return "noop:" + name, nil
}
