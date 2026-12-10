package main

import (
	"context"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// model is one request to the model: the loop's only dependency on it, so the
// tests drive the loop with a scripted model and no credential.
type model interface {
	turn(ctx context.Context, p anthropic.MessageNewParams) (*anthropic.Message, error)
}

// anthropicModel is the pinned model over the official SDK's Messages API.
type anthropicModel struct{ c anthropic.Client }

// newAnthropicModel builds the client; with no options it reads the
// credential from the environment (ANTHROPIC_API_KEY).
func newAnthropicModel(opts ...option.RequestOption) *anthropicModel {
	return &anthropicModel{c: anthropic.NewClient(opts...)}
}

func (a *anthropicModel) turn(ctx context.Context, p anthropic.MessageNewParams) (*anthropic.Message, error) {
	return a.c.Messages.New(ctx, p)
}

// requestParams is one turn's request, pinned by the task set: model, max
// tokens per turn, effort and top-level automatic prompt caching. It sets no
// thinking (always on for the pinned model), no sampling field (the model
// refuses them) and no fallback (a fallback would answer with another model
// and break the pin).
func requestParams(ts *TaskSet, system string, tools []anthropic.ToolUnionParam, msgs []anthropic.MessageParam) anthropic.MessageNewParams {
	return anthropic.MessageNewParams{
		Model:        anthropic.Model(ts.Model),
		MaxTokens:    int64(ts.MaxTokensPerTurn),
		System:       []anthropic.TextBlockParam{{Text: system}},
		Tools:        tools,
		Messages:     msgs,
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(ts.Effort)},
		CacheControl: anthropic.NewCacheControlEphemeralParam(),
	}
}
