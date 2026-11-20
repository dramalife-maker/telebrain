package contracttests

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

const (
	// testTimeout bounds every I/O call a single test makes.
	testTimeout = 2 * time.Minute
	// eventTimeout bounds waits for server-pushed events and bot traffic.
	eventTimeout = 30 * time.Second
)

func TestMain(m *testing.M) {
	code := m.Run()
	harness.Cleanup()
	os.Exit(code)
}

// startInstance starts a default instance and returns it with a context that
// bounds the test's I/O.
func startInstance(t *testing.T) (context.Context, *harness.Instance) {
	t.Helper()
	ctx := harness.NewContext(t, testTimeout)
	return ctx, harness.Start(ctx, t, harness.Options{})
}

// verifies records which openspec capability and Requirement a test covers.
func verifies(t testing.TB, capability, requirement string) {
	t.Helper()
	t.Logf("verifies openspec/specs/%s: %s", capability, requirement)
}

// formatTodoID formats a JSON number id for use in a URL path.
func formatTodoID(id float64) string { return strconv.FormatInt(int64(id), 10) }

// readObject returns object[key] as a JSON object, failing the test otherwise.
func readObject(t testing.TB, object map[string]any, key string) map[string]any {
	t.Helper()
	value, isObject := object[key].(map[string]any)
	if !isObject {
		t.Fatalf("%q is not an object in %v", key, object)
	}
	return value
}

// readNumber returns object[key] as a JSON number, failing the test otherwise.
func readNumber(t testing.TB, object map[string]any, key string) float64 {
	t.Helper()
	value, isNumber := object[key].(float64)
	if !isNumber {
		t.Fatalf("%q is not a number in %v", key, object)
	}
	return value
}

// readString returns object[key] as a string, failing the test otherwise.
func readString(t testing.TB, object map[string]any, key string) string {
	t.Helper()
	value, isString := object[key].(string)
	if !isString {
		t.Fatalf("%q is not a string in %v", key, object)
	}
	return value
}

// readList returns object[key] as a JSON array, failing the test otherwise.
func readList(t testing.TB, object map[string]any, key string) []any {
	t.Helper()
	value, isList := object[key].([]any)
	if !isList {
		t.Fatalf("%q is not an array in %v", key, object)
	}
	return value
}
