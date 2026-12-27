package provider

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

type claudeClient struct {
	client anthropic.Client
}

func newClaude(key string) claudeClient {
	return claudeClient{client: anthropic.NewClient(option.WithoutEnvironmentDefaults(), option.WithAPIKey(key), option.WithMaxRetries(0))}
}

func (c claudeClient) Generate(ctx context.Context, request Request) (Reply, error) {
	messages := make([]anthropic.MessageParam, 0, len(request.Messages))
	for i, message := range request.Messages {
		if message.Assistant {
			messages = append(messages, anthropic.NewAssistantMessage(anthropic.NewTextBlock(message.Text)))
			continue
		}
		blocks := []anthropic.ContentBlockParamUnion{anthropic.NewTextBlock(message.Text)}
		for _, image := range message.Images {
			blocks = append(blocks, anthropic.NewImageBlockBase64(image.MIME, base64.StdEncoding.EncodeToString(image.Data)))
		}
		// Keep the reference prefix reusable when older turns leave the window.
		if i+1 == request.References {
			*blocks[len(blocks)-1].GetCacheControl() = anthropic.NewCacheControlEphemeralParam()
		}
		messages = append(messages, anthropic.NewUserMessage(blocks...))
	}
	params := anthropic.MessageNewParams{
		Model:     request.Model,
		MaxTokens: request.outputLimit(),
		System:    []anthropic.TextBlockParam{{Text: request.System}},
		Metadata:  anthropic.MetadataParam{UserID: anthropic.String(request.Identifier)},
		Messages:  messages,
	}
	if request.Cache {
		params.CacheControl = anthropic.NewCacheControlEphemeralParam()
	}
	stream := c.client.Messages.NewStreaming(ctx, params)
	defer func() { _ = stream.Close() }()
	var response anthropic.Message
	var stopped bool
	var streamErr error
	for stream.Next() {
		event := stream.Current()
		if err := response.Accumulate(event); err != nil {
			streamErr = ErrIncomplete
			break
		}
		switch event.Type {
		case "content_block_delta":
			if event.Delta.Type == "text_delta" {
				request.emit(event.Delta.Text)
			}
		case "message_stop":
			stopped = true
		}
	}
	result := Reply{Usage: Usage{
		Input:   response.Usage.InputTokens + response.Usage.CacheReadInputTokens + response.Usage.CacheCreationInputTokens,
		Cached:  response.Usage.CacheReadInputTokens,
		Written: response.Usage.CacheCreationInputTokens,
		Output:  response.Usage.OutputTokens,
	}}
	if streamErr != nil {
		return result, streamErr
	}
	if err := stream.Err(); err != nil {
		if e, ok := errors.AsType[*anthropic.Error](err); ok {
			return result, failure(e.StatusCode)
		}
		return result, ErrUnavailable
	}
	if response.StopReason == "refusal" {
		return result, ErrRefused
	}
	if response.StopReason == anthropic.StopReasonModelContextWindowExceeded {
		return result, ErrContext
	}
	var parts []string
	for _, block := range response.Content {
		if block.Type == "text" {
			parts = append(parts, block.Text)
		}
	}
	if !stopped || response.StopReason != "end_turn" || len(parts) == 0 {
		return result, ErrIncomplete
	}
	result.Text = strings.Join(parts, "\n\n")
	return result, nil
}
