package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

// errNoCommit keeps GitHub from choosing a commit that the user hasn't seen.
var errNoCommit = errors.New("it isn't known which commit this is about")

// Comment adds a comment to an issue or a pull request.
func (c *Client) Comment(ctx context.Context, ref forge.Ref, number int, body string) error {
	err := c.rest(ctx, http.MethodPost, fmt.Sprintf("%s/issues/%d/comments", repoPath(ref), number),
		map[string]string{"body": body}, nil)
	return err
}

// Review submits a review of one commit: approval, a request for changes, or a comment.
func (c *Client) Review(ctx context.Context, ref forge.Ref, number int, v forge.Verdict, sha, body string) error {
	if sha == "" {
		return errNoCommit
	}
	event := "COMMENT"
	switch v {
	case forge.Approved:
		event = "APPROVE"
	case forge.ChangesRequested:
		event = "REQUEST_CHANGES"
	case forge.NoReview, forge.ReviewNeeded, forge.Commented, forge.Dismissed:
	}
	err := c.rest(ctx, http.MethodPost, fmt.Sprintf("%s/pulls/%d/reviews", repoPath(ref), number),
		map[string]string{"event": event, "body": body, "commit_id": sha}, nil)
	return err
}

// Merge merges with a merge commit. GitHub refuses if the head has moved away from sha.
func (c *Client) Merge(ctx context.Context, ref forge.Ref, number int, sha string) error {
	if sha == "" {
		return errNoCommit
	}
	err := c.rest(ctx, http.MethodPut, fmt.Sprintf("%s/pulls/%d/merge", repoPath(ref), number),
		map[string]string{"sha": sha}, nil)
	return err
}

// RerunFailed starts the failed jobs of a run again.
func (c *Client) RerunFailed(ctx context.Context, ref forge.Ref, run int64) error {
	err := c.rest(ctx, http.MethodPost, fmt.Sprintf("%s/actions/runs/%d/rerun-failed-jobs", repoPath(ref), run), nil, nil)
	return err
}
