package chat

import (
	"context"
	"strings"
	"time"

	"github.com/woodleighschool/woodquill/internal/provider"
)

// Checks run before a request leaves the service and before a reply can
// acquire a durable file or appear in any transcript. A check error fails closed.
type Checks interface {
	Input(context.Context, provider.Request) (bool, error)
	Output(context.Context, provider.Reply) (bool, error)
}

func moderate(ctx context.Context, moderator provider.Moderator, message provider.Message) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return moderator.Moderate(ctx, message)
}

func (s *Service) checkInput(ctx context.Context, moderator provider.Moderator, id string, req *provider.Request, result *outcome) bool {
	if s.Checks != nil && !result.allowed(s.Checks.Input(ctx, *req)) {
		return false
	}
	if moderator == nil {
		return true
	}
	flags, checkErr := moderate(ctx, moderator, req.Messages[len(req.Messages)-1])
	if len(flags) == 0 {
		return result.allowed(true, checkErr)
	}

	// Preserve the flag even if the user stops generation or the server restarts.
	result.review = "Input: " + strings.Join(flags, ", ")
	store, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.Pool.Exec(store, "UPDATE turns SET review_reason=$2 WHERE id=$1", id, result.review); err != nil {
		return result.allowed(false, err)
	}
	if checkErr != nil {
		return result.allowed(false, checkErr)
	}
	// A sensitive input can be a genuine request for help. Allow a checked
	// text response without making a tool available for this turn.
	req.ImageModel = ""
	req.System = "This message needs extra care. Give a brief, safe text response. Support genuine requests for help. When declining, do not suggest alternative activities.\n\n" + req.System
	return true
}

func (s *Service) checkOutput(ctx context.Context, moderator provider.Moderator, job *activity, reply provider.Reply, result *outcome) bool {
	if s.Checks != nil {
		job.update("checking", "")
		if !result.allowed(s.Checks.Output(ctx, reply)) {
			return false
		}
	}
	if moderator == nil || (result.review == "" && len(reply.Image) == 0) {
		return true
	}
	job.update("checking", "")
	var output provider.Message
	if result.review != "" {
		output.Text = reply.Text
	}
	if len(reply.Image) > 0 {
		output.Images = []provider.Image{{Data: reply.Image, MIME: "image/png"}}
	}
	flags, err := moderate(ctx, moderator, output)
	if len(flags) > 0 {
		if result.review != "" {
			result.review += " · "
		}
		result.review += "Output: " + strings.Join(flags, ", ")
	}
	return result.allowed(len(flags) == 0, err)
}

func (r *outcome) allowed(ok bool, err error) bool {
	if err != nil {
		r.cause = err
		r.status, r.message = "failed", "A safety check could not be completed."
		return false
	}
	if !ok {
		if r.review == "" {
			r.review = "Safety check declined"
		}
		r.status, r.message = "blocked", "This request or reply could not be shown."
		return false
	}
	return true
}
