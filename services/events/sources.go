package events

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"telebrain/domain/event"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/environment"
)

// StatusSource publishes status when the mode, its reason or the pending-apply flag of the runtime snapshot
// changes; the uptime is not part of the comparison.
func StatusSource(provider runtimedomain.StatusProvider) Source {
	return Source{Topic: event.TopicStatus, Fingerprint: func(context.Context) string {
		snapshot := provider.Snapshot()
		reason := ""
		if snapshot.Reason != nil {
			reason = *snapshot.Reason
		}
		return fmt.Sprintf("%s|%s|%t", snapshot.Mode, reason, snapshot.SettingsPendingApply)
	}}
}

// UpdateSource publishes status when a newer version appears or goes away; available answers the updateAvailable field
// of GET /api/status.
func UpdateSource(available func(ctx context.Context) bool) Source {
	return Source{Topic: event.TopicStatus, Fingerprint: func(ctx context.Context) string { return strconv.FormatBool(available(ctx)) }}
}

// BrainSource publishes brain when the response of GET /api/brain changes; current produces that response and
// a failure counts as a state of its own.
func BrainSource(current func(ctx context.Context) (any, error)) Source {
	return responseSource(event.TopicBrain, current)
}

// OnboardingSource publishes onboarding when the response of GET /api/onboarding changes; current produces that
// response and a failure counts as a state of its own.
func OnboardingSource(current func(ctx context.Context) (any, error)) Source {
	return responseSource(event.TopicOnboarding, current)
}

// responseSource publishes topic when the response current produces, or its failure, changes.
func responseSource(topic event.Topic, current func(ctx context.Context) (any, error)) Source {
	return Source{Topic: topic, Fingerprint: func(ctx context.Context) string {
		response, err := current(ctx)
		if err != nil {
			return "error: " + err.Error()
		}
		encoded, err := json.Marshal(response)
		if err != nil {
			return "unencodable: " + err.Error()
		}
		return string(encoded)
	}}
}

// LogsSource publishes logs when the size or modification time of the newest log file in directory changes, or
// when another file becomes the newest.
func LogsSource(directory string) Source {
	return Source{Topic: event.TopicLogs, Fingerprint: func(context.Context) string { return newestLog(directory) }}
}

// newestLog describes the newest daily log file; the date in the file name orders the files.
func newestLog(directory string) string {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return "none"
	}
	newest := ""
	for _, entry := range entries {
		if name := entry.Name(); !entry.IsDir() && strings.HasPrefix(name, environment.LogFilePrefix) && name > newest {
			newest = name
		}
	}
	if newest == "" {
		return "none"
	}
	info, err := os.Stat(filepath.Join(directory, newest))
	if err != nil {
		return "none"
	}
	return fmt.Sprintf("%s|%d|%d", newest, info.Size(), info.ModTime().UnixNano())
}
