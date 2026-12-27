package provider

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/shared"
)

type compatibleClient struct {
	url    string
	key    string
	effort string
}

func (c compatibleClient) Generate(ctx context.Context, request Request) (Reply, error) {
	messages := []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(request.System)}
	for _, msg := range request.Messages {
		switch {
		case msg.Assistant:
			messages = append(messages, openai.AssistantMessage(msg.Text))
		case len(msg.Images) == 0:
			messages = append(messages, openai.UserMessage(msg.Text))
		default:
			parts := []openai.ChatCompletionContentPartUnionParam{openai.TextContentPart(msg.Text)}
			for _, image := range msg.Images {
				data := "data:" + image.MIME + ";base64," + base64.StdEncoding.EncodeToString(image.Data)
				parts = append(parts, openai.ImageContentPart(openai.ChatCompletionContentPartImageImageURLParam{URL: data}))
			}
			messages = append(messages, openai.UserMessage(parts))
		}
	}

	// Construct the service directly so a compatible host never receives the
	// OPENAI_* credentials and headers that NewClient reads from the environment.
	options := []option.RequestOption{
		option.WithBaseURL(strings.TrimRight(c.url, "/") + "/"),
		option.WithMaxRetries(0),
		option.WithHTTPClient(&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}),
	}
	if c.key != "" {
		// The SDK only permits plain HTTP credentials on direct loopback connections.
		options = append(options, option.WithHeader("Authorization", "Bearer "+c.key), option.WithUnsafeAllowHTTP())
	}
	service := openai.NewChatCompletionService(options...)
	stream := service.NewStreaming(ctx, openai.ChatCompletionNewParams{
		Model: request.Model, Messages: messages, MaxTokens: openai.Int(request.outputLimit()),
		ReasoningEffort: shared.ReasoningEffort(c.effort),
		StreamOptions:   openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)},
	})
	defer func() { _ = stream.Close() }()
	var result Reply
	var text strings.Builder
	var stopped bool
	for stream.Next() {
		chunk := stream.Current()
		if chunk.Usage.PromptTokens != 0 || chunk.Usage.CompletionTokens != 0 {
			result.Usage = Usage{Input: chunk.Usage.PromptTokens, Output: chunk.Usage.CompletionTokens, Cached: chunk.Usage.PromptTokensDetails.CachedTokens}
		}
		for _, choice := range chunk.Choices {
			if choice.Index != 0 {
				continue
			}
			if choice.FinishReason == "content_filter" || choice.Delta.Refusal != "" {
				return result, ErrRefused
			}
			if stopped || text.Len()+len(choice.Delta.Content) > 2<<20 {
				return result, ErrIncomplete
			}
			text.WriteString(choice.Delta.Content)
			request.emit(choice.Delta.Content)
			stopped = choice.FinishReason == "stop"
		}
	}
	if err := stream.Err(); err != nil {
		return result, openAIError(err)
	}
	if !stopped || text.Len() == 0 {
		return result, ErrIncomplete
	}
	result.Text = text.String()
	return result, nil
}
