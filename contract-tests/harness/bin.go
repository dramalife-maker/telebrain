// Package harness starts a telebrain executable in isolation and provides the
// fake external services and clients the contract tests use.
package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// EnvBin names the environment variable holding the executable under test.
const EnvBin = "TELEBRAIN_BIN"

// EnvTelegramAPI is read by the executable to replace the Telegram Bot API base URL.
const EnvTelegramAPI = "TELEBRAIN_TELEGRAM_API_URL"

// EnvTestTickTriggers enables POST /test/tick/heartbeat and /test/tick/advice.
const EnvTestTickTriggers = "TELEBRAIN_TEST_TICK_TRIGGERS"

// HeartbeatTickPath is the same-origin POST that runs one heartbeat tick.
const HeartbeatTickPath = "/test/tick/heartbeat"

// AdviceTickPath is the same-origin POST that runs one proactive-advice tick.
const AdviceTickPath = "/test/tick/advice"

// ErrNoTelegramOverride reports an executable that cannot be pointed at the fake Bot API.
var ErrNoTelegramOverride = errors.New("executable does not contain " + EnvTelegramAPI + "; refusing to start it because it would contact the real Telegram API")

// ResolveBinPath returns the executable under test from getEnv, or an error
// that tells the operator how to set EnvBin.
func ResolveBinPath(getEnv func(string) string) (string, error) {
	binPath := getEnv(EnvBin)
	if binPath == "" {
		return "", fmt.Errorf("%s is not set: build telebrain and point it at the executable, e.g. %s=path/to/telebrain go test ./... (see contract-tests/README.md)", EnvBin, EnvBin)
	}
	info, err := os.Stat(binPath)
	if err != nil {
		return "", fmt.Errorf("%s=%q: %w", EnvBin, binPath, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s=%q is a directory", EnvBin, binPath)
	}
	return binPath, nil
}

// CheckTelegramOverride verifies the executable contains the name of EnvTelegramAPI.
func CheckTelegramOverride(binPath string) error {
	content, err := os.ReadFile(binPath)
	if err != nil {
		return fmt.Errorf("read executable %s: %w", binPath, err)
	}
	if !bytes.Contains(content, []byte(EnvTelegramAPI)) {
		return ErrNoTelegramOverride
	}
	return nil
}

// NewContext returns a context that expires after timeout or when the test ends.
func NewContext(t testing.TB, timeout time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	t.Cleanup(cancel)
	return ctx
}

// Eventually polls isDone every 50ms until it returns true or timeout elapses.
func Eventually(t testing.TB, timeout time.Duration, description string, isDone func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !isDone() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s", timeout, description)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
