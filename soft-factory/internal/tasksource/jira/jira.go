package jira

import (
	"context"

	"soft-factory/internal/tasksource"
)

type jira struct {
	email string
	token string
}

// NewSource returns a source that loads Jira issues using the supplied credentials.
func NewSource(email, token string) tasksource.Source {
	return jira{email: email, token: token}
}

func (j jira) LoadTask(ctx context.Context, sourceURL string) (string, error) {
	client, err := New(j.email, j.token, nil)
	if err != nil {
		return "", err
	}
	issue, err := client.GetIssue(ctx, sourceURL)
	if err != nil {
		return "", err
	}
	return issue.Task(), nil
}
