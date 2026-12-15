package selfupdate_test

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"telebrain/services/desktop/selfupdate"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

const executable = "the new telebrain executable"

// runningExecutable is the content of the executable the manager under test runs as.
const runningExecutable = "the running telebrain executable"

// release is what the fake GitHub answers as the latest release.
type release struct {
	tag, notes        string
	prerelease, draft bool
	// assetName is the name of the executable asset; blank takes the name the tag calls for.
	assetName string
	// checksum is the line of checksums.txt; blank takes the one of the executable, "none" publishes no checksums.txt.
	checksum string
	// signature is the content of the signature sidecar of the executable; blank publishes none.
	signature string
}

// github is a fake of the releases API of GitHub on loopback.
type github struct {
	mutex  sync.Mutex
	latest *release
	// broken makes every request fail with HTTP 500.
	broken bool
	// brokenDownload makes the download of the executable fail.
	brokenDownload bool
	checks         int
	server         *httptest.Server
}

func newGitHub(t *testing.T, latest *release) *github {
	t.Helper()
	fake := &github{latest: latest}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *github) set(change func()) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	change()
}

func (fake *github) serve(writer http.ResponseWriter, request *http.Request) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if fake.broken {
		writer.WriteHeader(http.StatusInternalServerError)
		return
	}
	name := ""
	if fake.latest != nil {
		name = fake.latest.assetName
		if name == "" {
			name = "telebrain-desktop-" + fake.latest.tag + "-windows-amd64.exe"
		}
	}
	switch request.URL.Path {
	case "/repos/owner/app/releases/latest":
		fake.checks++
		if fake.latest == nil {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		assets := []map[string]any{{"id": 1, "name": name, "size": len(executable), "url": fake.server.URL + "/assets/exe"}}
		if fake.latest.checksum != "none" {
			assets = append(assets, map[string]any{"id": 2, "name": "checksums.txt", "size": 100, "url": fake.server.URL + "/assets/sums"})
		}
		if fake.latest.signature != "" {
			assets = append(assets, map[string]any{"id": 3, "name": name + ".sig", "size": len(fake.latest.signature), "url": fake.server.URL + "/assets/sig"})
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"tag_name": fake.latest.tag, "body": fake.latest.notes, "prerelease": fake.latest.prerelease, "draft": fake.latest.draft, "assets": assets,
		})
	case "/assets/exe":
		if fake.brokenDownload {
			writer.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = writer.Write([]byte(executable))
	case "/assets/sums":
		line := fake.latest.checksum
		if line == "" {
			sum := sha256.Sum256([]byte(executable))
			line = hex.EncodeToString(sum[:]) + "  " + name
		}
		_, _ = writer.Write([]byte(line + "\n"))
	case "/assets/sig":
		_, _ = writer.Write([]byte(fake.latest.signature))
	default:
		writer.WriteHeader(http.StatusNotFound)
	}
}

// preferences is an in-memory settings.UpdatePreferences.
type preferences struct {
	mutex   sync.Mutex
	off     bool
	skipped string
}

func (stored *preferences) AutoCheck(context.Context) (bool, error) {
	stored.mutex.Lock()
	defer stored.mutex.Unlock()
	return !stored.off, nil
}

func (stored *preferences) SetAutoCheck(_ context.Context, isOn bool) error {
	stored.mutex.Lock()
	defer stored.mutex.Unlock()
	stored.off = !isOn
	return nil
}

func (stored *preferences) SkippedVersion(context.Context) (string, error) {
	stored.mutex.Lock()
	defer stored.mutex.Unlock()
	return stored.skipped, nil
}

func (stored *preferences) SetSkippedVersion(_ context.Context, version string) error {
	stored.mutex.Lock()
	defer stored.mutex.Unlock()
	stored.skipped = version
	return nil
}

// host stands for the Wails application of the updater.
type host struct{}

func (host) Emit(string, ...any) bool                              { return true }
func (host) OnEvent(string, func(any)) func()                      { return func() {} }
func (host) OpenWindow(updater.WindowOptions) updater.WindowHandle { return nil }
func (host) Quit()                                                 {}

type fixture struct {
	manager     *selfupdate.Manager
	github      *github
	preferences *preferences
	// busy is what the manager is told is running; blank is nothing.
	busy string
	// previous is where the copy of the running executable goes.
	previous string
}

// newFixture is a manager of the version current that updates from a fake GitHub with the latest release.
func newFixture(t *testing.T, current string, latest *release) *fixture {
	t.Helper()
	return newSignedFixture(t, current, latest, nil)
}

// newSignedFixture is newFixture that wants the signature of key, or none when key is nil.
func newSignedFixture(t *testing.T, current string, latest *release, key ed25519.PublicKey) *fixture {
	t.Helper()
	folder := t.TempDir()
	running := filepath.Join(folder, "app.exe")
	if err := os.WriteFile(running, []byte(runningExecutable), 0o600); err != nil {
		t.Fatal(err)
	}
	result := &fixture{github: newGitHub(t, latest), preferences: &preferences{}, previous: filepath.Join(folder, "app.prev.exe")}
	result.manager = selfupdate.New(current, result.preferences, func() string { return result.busy })
	source := selfupdate.Source{Repository: "owner/app", BaseURL: result.github.server.URL, PublicKey: key}
	if err := result.manager.Enable(updater.New(host{}), source, running); err != nil {
		t.Fatal(err)
	}
	return result
}

func (f *fixture) check(t *testing.T) selfupdate.Status {
	t.Helper()
	if err := f.manager.Check(t.Context()); err != nil {
		t.Fatalf("check: %v", err)
	}
	return f.manager.Status(t.Context())
}

// waitState waits until the download has left the downloading state.
func (f *fixture) waitState(t *testing.T) selfupdate.Status {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		status := f.manager.Status(t.Context())
		if status.State != selfupdate.StateDownloading {
			return status
		}
		if time.Now().After(deadline) {
			t.Fatalf("still downloading: %+v", status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
