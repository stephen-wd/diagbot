package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type WebhookEvent struct {
	DeliveryID               string
	EventName                string
	Action                   string
	InstallationID           int64
	OrgName                  string
	RepoName                 string
	IssueNumber              int64
	GitHubIssueID            int64
	Title                    string
	Body                     string
	IssueCreatedAt           string
	SenderLogin              string
	CommentID                int64
	CommentBody              string
	CommentAuthorLogin       string
	CommentAuthorAssociation string
	CommentCreatedAt         string
	CommentUpdatedAt         string
	IsPullRequest            bool
}

type basePayload struct {
	Action       string `json:"action"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Repository struct {
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	} `json:"repository"`
	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`
}

type issuesPayload struct {
	basePayload
	Issue struct {
		ID          int64  `json:"id"`
		Number      int64  `json:"number"`
		Title       string `json:"title"`
		Body        string `json:"body"`
		CreatedAt   string `json:"created_at"`
		PullRequest *struct {
			URL string `json:"url"`
		} `json:"pull_request"`
	} `json:"issue"`
}

type issueCommentPayload struct {
	basePayload
	Issue struct {
		ID          int64  `json:"id"`
		Number      int64  `json:"number"`
		Title       string `json:"title"`
		Body        string `json:"body"`
		CreatedAt   string `json:"created_at"`
		PullRequest *struct {
			URL string `json:"url"`
		} `json:"pull_request"`
	} `json:"issue"`
	Comment struct {
		ID                int64  `json:"id"`
		Body              string `json:"body"`
		CreatedAt         string `json:"created_at"`
		UpdatedAt         string `json:"updated_at"`
		AuthorAssociation string `json:"author_association"`
		User              struct {
			Login string `json:"login"`
		} `json:"user"`
	} `json:"comment"`
}

func VerifySignature(secret string, body []byte, signature string) bool {
	if strings.TrimSpace(secret) == "" {
		return true
	}
	if !strings.HasPrefix(signature, "sha256=") {
		return false
	}
	want, err := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), want)
}

func ParseWebhook(eventName, deliveryID string, payload []byte) (WebhookEvent, error) {
	switch eventName {
	case "issues":
		var parsed issuesPayload
		if err := json.Unmarshal(payload, &parsed); err != nil {
			return WebhookEvent{}, fmt.Errorf("decode issues payload: %w", err)
		}
		return WebhookEvent{
			DeliveryID:     deliveryID,
			EventName:      eventName,
			Action:         parsed.Action,
			InstallationID: parsed.Installation.ID,
			OrgName:        parsed.Repository.Owner.Login,
			RepoName:       parsed.Repository.Name,
			IssueNumber:    parsed.Issue.Number,
			GitHubIssueID:  parsed.Issue.ID,
			Title:          parsed.Issue.Title,
			Body:           parsed.Issue.Body,
			IssueCreatedAt: parsed.Issue.CreatedAt,
			SenderLogin:    parsed.Sender.Login,
			IsPullRequest:  parsed.Issue.PullRequest != nil,
		}, nil
	case "issue_comment":
		var parsed issueCommentPayload
		if err := json.Unmarshal(payload, &parsed); err != nil {
			return WebhookEvent{}, fmt.Errorf("decode issue_comment payload: %w", err)
		}
		return WebhookEvent{
			DeliveryID:               deliveryID,
			EventName:                eventName,
			Action:                   parsed.Action,
			InstallationID:           parsed.Installation.ID,
			OrgName:                  parsed.Repository.Owner.Login,
			RepoName:                 parsed.Repository.Name,
			IssueNumber:              parsed.Issue.Number,
			GitHubIssueID:            parsed.Issue.ID,
			Title:                    parsed.Issue.Title,
			Body:                     parsed.Issue.Body,
			IssueCreatedAt:           parsed.Issue.CreatedAt,
			SenderLogin:              parsed.Sender.Login,
			CommentID:                parsed.Comment.ID,
			CommentBody:              parsed.Comment.Body,
			CommentAuthorLogin:       parsed.Comment.User.Login,
			CommentAuthorAssociation: parsed.Comment.AuthorAssociation,
			CommentCreatedAt:         parsed.Comment.CreatedAt,
			CommentUpdatedAt:         parsed.Comment.UpdatedAt,
			IsPullRequest:            parsed.Issue.PullRequest != nil,
		}, nil
	default:
		return WebhookEvent{}, errors.New("unsupported event")
	}
}
