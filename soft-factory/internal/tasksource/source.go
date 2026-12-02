// Package tasksource loads workflow tasks from external providers.
package tasksource

import "context"

// Source loads task text from a provider URL.
type Source interface {
	LoadTask(ctx context.Context, sourceURL string) (string, error)
}
