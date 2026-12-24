package agent

import (
	"context"
	"errors"
	"iter"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

func TestIsContextOverflowRecognisesLocalAndHostedPhrasings(t *testing.T) {
	yes := []string{
		"prompt is too long: 140000 tokens > 131072 maximum",
		"This model's maximum context length is 131072 tokens",
		"HTTP status 413: request entity too large",
		"error: context_length_exceeded",
		"the request exceeds the available context size. try increasing the context size or enable context shift",
		`{"error":{"code":400,"message":"the request exceeds the available context size","type":"exceed_context_size_error"}}`,
		"Context size has been exceeded.",
		"input is too long for requested model",
		"requested tokens exceed context window",
		"n_ctx exceeded",
	}
	for _, msg := range yes {
		if !IsContextOverflow(errors.New(msg)) {
			t.Errorf("IsContextOverflow(%q) = false, want true", msg)
		}
	}
	no := []string{
		"HTTP status 401: invalid api key",
		"dial tcp: connection refused",
		"rate limit exceeded",
		"tool output too large",
	}
	for _, msg := range no {
		if IsContextOverflow(errors.New(msg)) {
			t.Errorf("IsContextOverflow(%q) = true, want false", msg)
		}
	}
	if IsContextOverflow(nil) {
		t.Fatal("nil error must not be overflow")
	}
}

func TestNormalizeContextOverflowRewritesLocalPhrasing(t *testing.T) {
	orig := errors.New("the request exceeds the available context size")
	got := NormalizeContextOverflow(orig)
	if got == orig {
		t.Fatal("local overflow must be rewritten so the harness recognises it")
	}
	if !strings.Contains(strings.ToLower(got.Error()), "prompt is too long") {
		t.Fatalf("rewritten error = %q, want it to contain %q", got.Error(), "prompt is too long")
	}
	if !strings.Contains(got.Error(), orig.Error()) {
		t.Fatalf("rewritten error = %q, want original text preserved", got.Error())
	}
	hosted := errors.New("prompt is too long")
	if NormalizeContextOverflow(hosted) != hosted {
		t.Fatal("already-recognised overflow must pass through unchanged")
	}
	other := errors.New("connection refused")
	if NormalizeContextOverflow(other) != other {
		t.Fatal("non-overflow errors must pass through unchanged")
	}
}

type overflowStub struct {
	err error
}

func (s overflowStub) Complete(context.Context, llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	return llm.Message{}, "", llm.Usage{}, s.err
}

func (s overflowStub) Stream(context.Context, llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		yield(llm.StreamEvent{}, s.err)
	}
}

func TestOverflowProviderRewritesCompleteAndStream(t *testing.T) {
	inner := overflowStub{err: errors.New("the request exceeds the available context size")}
	p := wrapOverflowProvider(inner)
	_, _, _, err := p.Complete(context.Background(), llm.CompletionRequest{})
	if err == nil || !strings.Contains(err.Error(), "prompt is too long") {
		t.Fatalf("Complete error = %v, want rewritten overflow", err)
	}
	var streamErr error
	for _, err := range p.Stream(context.Background(), llm.CompletionRequest{}) {
		streamErr = err
	}
	if streamErr == nil || !strings.Contains(streamErr.Error(), "prompt is too long") {
		t.Fatalf("Stream error = %v, want rewritten overflow", streamErr)
	}
}
