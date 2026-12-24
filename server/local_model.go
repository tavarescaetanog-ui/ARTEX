package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
)

const (
	localModelProbeTimeout  = 2 * time.Second
	localModelProbeTTL      = 5 * time.Minute
	localModelSlotsHeadroom = 3 // planner + main agent + goals/reporter
)

// localModelProbe is what a self-hosted server told us about its window and slots.
type localModelProbe struct {
	WindowTokens int
	Slots        int
	at           time.Time
}

type localModelProbeCache struct {
	mu    sync.Mutex
	byURL map[string]localModelProbe
}

func (c *localModelProbeCache) get(key string) (localModelProbe, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.byURL[key]
	if !ok || time.Since(p.at) > localModelProbeTTL {
		return localModelProbe{}, false
	}
	return p, true
}

func (c *localModelProbeCache) put(key string, p localModelProbe) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byURL == nil {
		c.byURL = map[string]localModelProbe{}
	}
	p.at = time.Now()
	c.byURL[key] = p
}

// LocalModelWarning is one operator-facing prerequisite that is not satisfied.
type LocalModelWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// LocalModelStatus is the health/task-start report of proof and context prerequisites.
type LocalModelStatus struct {
	Local    bool                `json:"local"`
	Warnings []LocalModelWarning `json:"warnings,omitempty"`
}

func (s LocalModelStatus) Summary() string {
	if len(s.Warnings) == 0 {
		return ""
	}
	parts := make([]string, 0, len(s.Warnings))
	for _, w := range s.Warnings {
		parts = append(parts, w.Message)
	}
	return strings.Join(parts, " ")
}

func (s *Server) localModelStatus() LocalModelStatus {
	return s.localModelStatusProbe(true)
}

func (s *Server) localModelStatusProbe(doProbe bool) LocalModelStatus {
	if s == nil {
		return LocalModelStatus{}
	}
	cfg := s.activeLLMConfig()
	local := cfg.IsLocalEndpoint()
	out := LocalModelStatus{Local: local}
	lookup := func() localModelProbe {
		if !doProbe {
			if p, ok := s.cachedLocalProbe(cfg); ok {
				return p
			}
			return localModelProbe{}
		}
		return s.probeLocalModel(cfg)
	}

	captureOn := true
	if s.m != nil {
		captureOn = s.m.TrafficEnabled()
	}
	if !captureOn {
		out.Warnings = append(out.Warnings, LocalModelWarning{
			Code:    "traffic_capture_off",
			Message: "Traffic capture is off, so HTTP findings cannot bind captured traffic and prove_goal will refuse to close those goals. Enable traffic_capture in System Settings.",
		})
	}
	bindingOn := true
	if s.m != nil && s.m.pg != nil {
		bindingOn = boolSettingOrFailClosed(s.m.pg, settingAgentTrafficBinding, defaultAgentTrafficBinding)
	}
	if !bindingOn {
		out.Warnings = append(out.Warnings, LocalModelWarning{
			Code:    "agent_traffic_binding_off",
			Message: "Agent Auto Traffic Binding is off, so the agent never sees bind_finding_traffic or report_finding traffic fields and web findings cannot get the proof binding. Enable agent_traffic_binding in System Settings.",
		})
	}

	if cfg.ContextWindowK <= 0 {
		if local {
			probe := lookup()
			if probe.WindowTokens > 0 {
				out.Warnings = append(out.Warnings, LocalModelWarning{
					Code: "context_window_unset",
					Message: fmt.Sprintf("The model profile has context_window_k = 0. The served window is %d tokens; compaction is using %d tokens until the profile is set a little below the served window (for example 120 for 128K).",
						probe.WindowTokens, agent.SafeCompactionWindowTokens(probe.WindowTokens)),
				})
			} else {
				out.Warnings = append(out.Warnings, LocalModelWarning{
					Code: "context_window_unset",
					Message: fmt.Sprintf("The model profile has context_window_k = 0. A local server is treated as a %d-token compaction window instead of the hosted 200K default, so the run does not overflow a 128K server. Set context_window_k on the profile a little below the served window.",
						agent.ConservativeLocalWindowTokens),
				})
			}
		} else {
			// Hosted profiles keep the 200K default; no warning.
		}
	} else if local {
		probe := lookup()
		configured := cfg.ContextWindowTokens()
		if probe.WindowTokens > 0 && configured > probe.WindowTokens {
			out.Warnings = append(out.Warnings, LocalModelWarning{
				Code: "context_window_above_served",
				Message: fmt.Sprintf("The profile context window is %d tokens but the model server reports %d. Compaction will start too late and the server will reject the request. Set context_window_k a little below the served window.",
					configured, probe.WindowTokens),
			})
		}
	}

	if local {
		workers := 3
		if s.m != nil {
			workers = s.m.Workers()
		}
		need := workers + localModelSlotsHeadroom
		slotProbe := lookup()
		if slotProbe.Slots > 0 && slotProbe.Slots < need {
			out.Warnings = append(out.Warnings, LocalModelWarning{
				Code: "parallel_slots_low",
				Message: fmt.Sprintf("The model server reports %d parallel slots; ARTEX needs about %d (workers=%d plus planner, main agent, and goals). Extra calls queue and intents hit their time limit. Raise --parallel / slots on the model server, or lower the worker count.",
					slotProbe.Slots, need, workers),
			})
		} else if doProbe && slotProbe.Slots == 0 {
			out.Warnings = append(out.Warnings, LocalModelWarning{
				Code: "parallel_slots_unknown",
				Message: fmt.Sprintf("Could not read parallel slots from the local model server. ARTEX needs about %d concurrent slots (workers=%d plus planner, main agent, and goals). If intents hit their time limit while the server shows queued requests, raise the server's parallel slots.",
					need, workers),
			})
		}
	}
	return out
}

func (s *Server) activeLLMConfig() agent.Config {
	if s == nil {
		return agent.Config{}
	}
	if _, cfg, ok := s.globalProvider(); ok {
		return cfg
	}
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	return s.llmCfg
}

func (s *Server) compactionWindowFor(cfg agent.Config) int {
	if cfg.ContextWindowK > 0 {
		window := cfg.CompactionWindow()
		if cfg.IsLocalEndpoint() {
			// Use a cached probe only: resolving the window must not send
			// extra HTTP to the model server on every planner/worker run.
			if probe, ok := s.cachedLocalProbe(cfg); ok && probe.WindowTokens > 0 && probe.WindowTokens < window {
				return agent.SafeCompactionWindowTokens(probe.WindowTokens)
			}
		}
		return window
	}
	if !cfg.IsLocalEndpoint() {
		return cfg.CompactionWindow()
	}
	if probe, ok := s.cachedLocalProbe(cfg); ok && probe.WindowTokens > 0 {
		return agent.SafeCompactionWindowTokens(probe.WindowTokens)
	}
	return agent.ConservativeLocalWindowTokens
}

func (s *Server) cachedLocalProbe(cfg agent.Config) (localModelProbe, bool) {
	if s == nil || !cfg.IsLocalEndpoint() {
		return localModelProbe{}, false
	}
	key := strings.TrimSpace(cfg.BaseURL) + "|" + string(cfg.Format)
	return s.localProbe.get(key)
}

func (s *Server) probeLocalModel(cfg agent.Config) localModelProbe {
	if s == nil || !cfg.IsLocalEndpoint() {
		return localModelProbe{}
	}
	key := strings.TrimSpace(cfg.BaseURL) + "|" + string(cfg.Format)
	if p, ok := s.localProbe.get(key); ok {
		return p
	}
	p := probeLocalModelServer(cfg)
	s.localProbe.put(key, p)
	return p
}

func probeLocalModelServer(cfg agent.Config) localModelProbe {
	origin := localModelOrigin(cfg)
	if origin == "" {
		return localModelProbe{}
	}
	client := &http.Client{Timeout: localModelProbeTimeout}
	var out localModelProbe
	if props := getJSON(client, origin+"/props"); props != nil {
		out.WindowTokens = firstPositiveInt(props,
			"n_ctx",
			"default_generation_settings.n_ctx",
			"default_generation_settings.n_ctx_per_seq",
		)
		out.Slots = firstPositiveInt(props, "total_slots", "n_parallel")
	}
	if out.WindowTokens == 0 || out.Slots == 0 {
		if models := getJSON(client, strings.TrimRight(cfg.BaseURL, "/")+"/models"); models != nil {
			if out.WindowTokens == 0 {
				out.WindowTokens = modelsWindow(models)
			}
		}
	}
	if out.Slots == 0 {
		if slots := getJSONArray(client, origin+"/slots"); slots > 0 {
			out.Slots = slots
		}
	}
	return out
}

func localModelOrigin(cfg agent.Config) string {
	raw := strings.TrimSpace(cfg.BaseURL)
	if raw == "" && cfg.Format == agent.FormatOllama {
		raw = agent.DefaultOllamaBaseURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func getJSON(client *http.Client, rawURL string) map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), localModelProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil
	}
	var out map[string]any
	if json.Unmarshal(body, &out) != nil {
		return nil
	}
	return out
}

func getJSONArray(client *http.Client, rawURL string) int {
	ctx, cancel := context.WithTimeout(context.Background(), localModelProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0
	}
	var arr []any
	if json.Unmarshal(body, &arr) != nil {
		return 0
	}
	return len(arr)
}

func firstPositiveInt(m map[string]any, keys ...string) int {
	for _, key := range keys {
		if n := lookupPositiveInt(m, strings.Split(key, ".")); n > 0 {
			return n
		}
	}
	return 0
}

func lookupPositiveInt(m map[string]any, path []string) int {
	var cur any = m
	for _, p := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return 0
		}
		cur = obj[p]
	}
	switch v := cur.(type) {
	case float64:
		if v > 0 {
			return int(v)
		}
	case json.Number:
		n, _ := v.Int64()
		if n > 0 {
			return int(n)
		}
	case int:
		if v > 0 {
			return v
		}
	}
	return 0
}

func modelsWindow(m map[string]any) int {
	data, _ := m["data"].([]any)
	for _, item := range data {
		obj, _ := item.(map[string]any)
		if n := firstPositiveInt(obj, "max_model_len", "context_length", "max_tokens"); n > 0 {
			return n
		}
		if meta, ok := obj["meta"].(map[string]any); ok {
			if n := firstPositiveInt(meta, "n_ctx", "n_ctx_train"); n > 0 {
				return n
			}
		}
	}
	return 0
}

func (s *Server) emitLocalModelWarnings(t *Task) {
	if s == nil || t == nil || t.Store == nil {
		return
	}
	status := s.localModelStatusProbe(false)
	if len(status.Warnings) == 0 {
		return
	}
	summary := "Local-model prerequisites are not fully met: " + status.Summary()
	log.Printf("[local-model] task %s: %s", t.ID, summary)
	if s.engine != nil {
		s.engine.emitActivity(t, db.Activity{Worker: "system", Kind: "system", IsError: true, Summary: firstLine(summary, 400), Detail: summary})
		return
	}
	_, _ = t.Store.AppendActivity(db.Activity{Worker: "system", Kind: "system", IsError: true, Summary: summary, Detail: summary})
}
