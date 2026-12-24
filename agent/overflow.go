package agent

import (
	"context"
	"fmt"
	"iter"
	"strings"

	"github.com/Autumn-27/norma/llm"
)

// IsContextOverflow reports whether err is a context-window rejection from the
// model server. Norma already recognises the hosted-provider phrasings
// ("prompt is too long", "maximum context", "context_length"). Local
// OpenAI-compatible servers add others that used to miss reactive compaction
// and fail the run as a generic model error: llama.cpp / llama-server
// ("exceeds the available context size", "exceed_context_size"), some
// gateways ("n_ctx", "context window"), and "input is too long".
func IsContextOverflow(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, marker := range overflowMarkers {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

var overflowMarkers = []string{
	"too long",
	"context length",
	"context_length",
	"maximum context",
	"status 413",
	"context window",
	"exceed_context_size",
	"exceeds the available context",
	"available context size",
	"context size has been exceeded",
	"n_ctx",
	"input is too long",
	"prompt exceeds",
	"requested tokens exceed",
}

// NormalizeContextOverflow rewrites a local-server overflow into a message
// Norma's harness already treats as overflow ("prompt is too long"), so
// reactive compaction runs. The original text is kept for the operator.
// Errors that are already recognised, or that are not overflow, pass through.
func NormalizeContextOverflow(err error) error {
	if err == nil || !IsContextOverflow(err) {
		return err
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "too long") || strings.Contains(lower, "context length") ||
		strings.Contains(lower, "context_length") || strings.Contains(lower, "maximum context") ||
		strings.Contains(lower, "status 413") {
		return err
	}
	return fmt.Errorf("prompt is too long: %w", err)
}

// overflowProvider rewrites overflow errors on Complete and Stream so the
// harness can compact and retry instead of ending the run.
type overflowProvider struct {
	llm.Provider
}

func wrapOverflowProvider(p llm.Provider) llm.Provider {
	if p == nil {
		return nil
	}
	if _, ok := p.(*overflowProvider); ok {
		return p
	}
	return &overflowProvider{Provider: p}
}

func (p *overflowProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	m, stop, usage, err := p.Provider.Complete(ctx, req)
	return m, stop, usage, NormalizeContextOverflow(err)
}

func (p *overflowProvider) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		for ev, err := range p.Provider.Stream(ctx, req) {
			if err != nil {
				err = NormalizeContextOverflow(err)
			}
			if !yield(ev, err) {
				return
			}
		}
	}
}

// Unwrap lets errors.As / errors.Is walk through a normalised overflow.
func (p *overflowProvider) Unwrap() llm.Provider { return p.Provider }
