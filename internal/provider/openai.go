package provider

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/responses"
	"github.com/openai/openai-go/v4/shared"
)

type openaiClient struct {
	client openai.Client
	effort shared.ReasoningEffort
}

func newOpenAI(key, effort string) openaiClient {
	return openaiClient{
		client: openai.NewClient(option.WithEnvironmentProduction(), option.WithAPIKey(key), option.WithMaxRetries(0)),
		effort: shared.ReasoningEffort(effort),
	}
}

func (c openaiClient) Generate(ctx context.Context, request Request) (Reply, error) {
	var input responses.ResponseInputParam
	for _, message := range request.Messages {
		if message.Assistant {
			input = append(input, responses.ResponseInputItemParamOfMessage(message.Text, responses.EasyInputMessageRoleAssistant))
			continue
		}
		content := responses.ResponseInputMessageContentListParam{responses.ResponseInputContentParamOfInputText(message.Text)}
		for _, image := range message.Images {
			part := responses.ResponseInputContentParamOfInputImage(responses.ResponseInputImageDetailAuto)
			part.OfInputImage.ImageURL = openai.String("data:" + image.MIME + ";base64," + base64.StdEncoding.EncodeToString(image.Data))
			content = append(content, part)
		}
		input = append(input, responses.ResponseInputItemParamOfMessage(content, responses.EasyInputMessageRoleUser))
	}
	params := responses.ResponseNewParams{
		Model:            request.Model,
		Store:            openai.Bool(false),
		Instructions:     openai.String(request.System),
		SafetyIdentifier: openai.String(request.Identifier),
		MaxOutputTokens:  openai.Int(request.outputLimit()),
		Input:            responses.ResponseNewParamsInputUnion{OfInputItemList: input},
	}
	if !request.Title {
		params.Reasoning.Effort = c.effort
	} else if request.Model == "gpt-6-luna" {
		// Reserve the small title budget for the title itself.
		params.Reasoning.Effort = shared.ReasoningEffortNone
	}
	if request.ImageModel != "" {
		params.Tools = []responses.ToolUnionParam{{OfImageGeneration: &responses.ToolImageGenerationParam{
			Model: request.ImageModel, Quality: "low", Size: "1024x1024", OutputFormat: "png",
		}}}
		params.MaxToolCalls = openai.Int(1)
	}
	stream := c.client.Responses.NewStreaming(ctx, params)
	defer func() { _ = stream.Close() }()
	for stream.Next() {
		event := stream.Current()
		switch event.Type {
		case "response.output_text.delta":
			request.emit(event.Delta)
		case "response.image_generation_call.in_progress":
			if request.OnImageStart != nil {
				request.OnImageStart()
			}
		case "response.completed", "response.incomplete", "response.failed":
			return openAIReply(event.Response)
		}
	}
	if err := stream.Err(); err != nil {
		return Reply{}, openAIError(err)
	}
	return Reply{}, ErrIncomplete
}

func openAIReply(response responses.Response) (Reply, error) {
	result := Reply{Usage: Usage{
		Input:   response.Usage.InputTokens,
		Cached:  response.Usage.InputTokensDetails.CachedTokens,
		Written: response.Usage.InputTokensDetails.CacheWriteTokens,
		Output:  response.Usage.OutputTokens,
	}}
	if response.Status != "completed" {
		switch {
		case response.Error.Code == "context_length_exceeded":
			return result, ErrContext
		case response.IncompleteDetails.Reason == "content_filter" || policyRefusal(string(response.Error.Code)):
			return result, ErrRefused
		case response.Status == "failed":
			return result, ErrUnavailable
		default:
			return result, ErrIncomplete
		}
	}
	for _, item := range response.Output {
		for _, content := range item.Content {
			if content.Type == "refusal" {
				return result, ErrRefused
			}
		}
		if item.Type == "image_generation_call" {
			if item.Status != "completed" || item.Result == "" || len(result.Image) != 0 {
				return result, ErrIncomplete
			}
			image, err := base64.StdEncoding.DecodeString(item.Result)
			if err != nil {
				return result, ErrIncomplete
			}
			result.Image = image
		}
	}
	result.Text = response.OutputText()
	if result.Text == "" && len(result.Image) == 0 {
		return result, ErrIncomplete
	}
	return result, nil
}

func policyRefusal(code string) bool {
	return code == "content_policy_violation" || code == "moderation_blocked" || code == "content_filter"
}

func openAIError(err error) error {
	if e, ok := errors.AsType[*openai.Error](err); ok {
		if e.Code == "context_length_exceeded" || e.Type == "context_length_exceeded" {
			return &responseError{status: e.StatusCode, kind: ErrContext}
		}
		if policyRefusal(e.Code) {
			return &responseError{status: e.StatusCode, kind: ErrRefused}
		}
		return failure(e.StatusCode)
	}
	return ErrUnavailable
}
