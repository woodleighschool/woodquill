package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"

	"github.com/openai/openai-go/v4"
)

// Moderator inspects a single message independently of the chat history.
// A failed check can still return flags from earlier images.
type Moderator interface {
	Moderate(context.Context, Message) ([]string, error)
}

type moderatedClient struct {
	Client
	Moderator
}

func (c openaiClient) Moderate(ctx context.Context, msg Message) ([]string, error) {
	// The endpoint accepts 1 image per request. Check the text once on
	// its own or with each image, sharing the deadline across the message.
	var flags, names []string
	var err error
	for i := range max(1, len(msg.Images)) {
		var image *Image
		if len(msg.Images) != 0 {
			image = &msg.Images[i]
		}
		names, err = c.moderate(ctx, msg.Text, image)
		if err != nil {
			break
		}
		flags = append(flags, names...)
	}
	slices.Sort(flags)
	return slices.Compact(flags), err
}

func (c openaiClient) moderate(ctx context.Context, text string, image *Image) ([]string, error) {
	var parts []openai.ModerationMultiModalInputUnionParam
	if text != "" {
		parts = append(parts, openai.ModerationMultiModalInputParamOfText(text))
	}
	if image != nil {
		parts = append(parts, openai.ModerationMultiModalInputParamOfImageURL(
			openai.ModerationImageURLInputImageURLParam{URL: "data:" + image.MIME + ";base64," + base64.StdEncoding.EncodeToString(image.Data)},
		))
	}
	result, err := c.client.Moderations.New(ctx, openai.ModerationNewParams{
		Model: "omni-moderation-latest",
		Input: openai.ModerationNewParamsInputUnion{OfModerationMultiModalArray: parts},
	})
	if err != nil {
		return nil, openAIError(err)
	}
	if len(result.Results) != 1 || !result.Results[0].JSON.Flagged.Valid() {
		return nil, ErrIncomplete
	}
	m := result.Results[0]
	if !m.Flagged {
		return nil, nil
	}

	// Preserve the provider's category names, including new ones, without
	// assigning local thresholds to its scores.
	var categories map[string]bool
	if m.JSON.Categories.Valid() {
		if err := json.Unmarshal([]byte(m.Categories.RawJSON()), &categories); err != nil {
			return nil, ErrIncomplete
		}
	}
	var flags []string
	for name, flagged := range categories {
		if flagged {
			flags = append(flags, name)
		}
	}
	if len(flags) == 0 {
		return []string{"flagged"}, nil
	}
	return flags, nil
}
