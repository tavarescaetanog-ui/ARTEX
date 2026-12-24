package agent

import "testing"

func TestIsLocalEndpoint(t *testing.T) {
	cases := []struct {
		cfg  Config
		want bool
	}{
		{Config{Format: FormatOllama, BaseURL: "http://127.0.0.1:11434/v1"}, true},
		{Config{Format: "openai", BaseURL: "http://localhost:8080/v1"}, true},
		{Config{Format: "openai", BaseURL: "http://192.168.1.20:8080/v1"}, true},
		{Config{Format: "openai", BaseURL: "http://10.0.0.8:8000/v1"}, true},
		{Config{Format: "openai", BaseURL: "http://host.docker.internal:8080/v1"}, true},
		{Config{Format: "openai", BaseURL: "https://api.openai.com/v1"}, false},
		{Config{Format: "anthropic"}, false},
		{Config{Format: "openai", BaseURL: ""}, false},
	}
	for _, tc := range cases {
		if got := tc.cfg.IsLocalEndpoint(); got != tc.want {
			t.Errorf("IsLocalEndpoint(%+v) = %v, want %v", tc.cfg, got, tc.want)
		}
	}
}

func TestSafeCompactionWindowTokens(t *testing.T) {
	if got := SafeCompactionWindowTokens(131072); got != 117964 {
		t.Fatalf("SafeCompactionWindowTokens(131072) = %d, want 117964", got)
	}
	if got := SafeCompactionWindowTokens(0); got != ConservativeLocalWindowTokens {
		t.Fatalf("unset served window = %d, want conservative %d", got, ConservativeLocalWindowTokens)
	}
	if got := SafeCompactionWindowTokens(16000); got != 16000 {
		t.Fatalf("tiny served window = %d, want the served size itself", got)
	}
}
