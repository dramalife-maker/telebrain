package todosync

import "context"

// FeatureSwitch reads whether the external todo sync is turned on (setting features.todo_sync). A caller must treat
// an error as turned off.
type FeatureSwitch interface {
	Enabled(ctx context.Context) (bool, error)
}
