// Package selfupdate finds newer releases of the tray build, downloads and verifies them and restarts into them.
package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	settingsdomain "telebrain/domain/settings"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// State is where the update is.
type State string

// The states of an update.
const (
	// StateIdle is no newer version that the operator wants.
	StateIdle        State = "idle"
	StateAvailable   State = "available"
	StateDownloading State = "downloading"
	// StateReady is a downloaded and verified version waiting for the restart.
	StateReady State = "ready"
	// StateError is a failed check before any check succeeded.
	StateError State = "error"
	// StateDisabled is a build that does not update itself.
	StateDisabled State = "disabled"
)

// The codes of the failure of a status.
const (
	CodeNetwork          = "network"
	CodeReleaseInvalid   = "release_invalid"
	CodeSignatureInvalid = "signature_invalid"
	CodeChecksumMismatch = "checksum_mismatch"
	CodeDownloadFailed   = "download_failed"
	CodeHelperFailed     = "helper_failed"
	CodeBackupFailed     = "update_backup_failed"
)

var failureMessages = map[string]string{
	CodeNetwork:          "無法連到 GitHub",
	CodeReleaseInvalid:   "這個發布缺少可驗證的執行檔",
	CodeSignatureInvalid: "這個發布沒有正確的簽章，可能不是你發布的，已拒絕更新",
	CodeChecksumMismatch: "下載的檔案和發布的 SHA256 不符",
	CodeDownloadFailed:   "下載失敗",
	CodeHelperFailed:     "無法啟動更新程式",
	CodeBackupFailed:     "無法備份目前的執行檔，沒有重新啟動",
}

var (
	// ErrDisabled is an action on a build that does not update itself.
	ErrDisabled = errors.New("selfupdate: this build does not update itself")
	// ErrState is an action the current state has no use for.
	ErrState = errors.New("selfupdate: the update is not in a state for this")
)

// BusyError is a restart refused because work is running; Work names it for the operator.
type BusyError struct{ Work string }

// Error implements error.
func (err *BusyError) Error() string { return "selfupdate: " + err.Work }

// Failure is why the latest action failed.
type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Status is what the console shows.
type Status struct {
	Current string `json:"current"`
	// Latest is the newest version found, blank when the current one is the newest.
	Latest string `json:"latest"`
	// Notes are the release notes of Latest as they are written: they must be shown as text.
	Notes     string     `json:"notes"`
	State     State      `json:"state"`
	Progress  int        `json:"progress"`
	CheckedAt *time.Time `json:"checkedAt"`
	Error     *Failure   `json:"error"`
	Skipped   string     `json:"skipped"`
	AutoCheck bool       `json:"autoCheck"`
	// Previous is the path of the copy of an earlier version, blank when there is none.
	Previous string `json:"previous"`
}

// engine is what the manager needs of the Wails updater besides its restart.
type engine interface {
	Check(ctx context.Context) (*updater.Release, error)
	DownloadAndInstall(ctx context.Context) error
}

// Manager runs one update action at a time. It does nothing until Enable.
type Manager struct {
	current     string
	preferences settingsdomain.UpdatePreferences
	// busy names the work that is running, blank for none.
	busy func() string

	// actions serialises the checks and the restart.
	actions sync.Mutex

	// mutex guards the fields below.
	mutex  sync.Mutex
	engine engine
	// restart hands over to the helper of the updater; executable is the running one.
	restart    func(ctx context.Context) error
	executable string
	state      State
	latest     string
	notes      string
	progress   int
	checkedAt  *time.Time
	failure    *Failure
	// isBroken is true once the running download has not received the whole file.
	isBroken bool
}

// New creates the manager of the build current; busy names the work that is running, blank for none.
func New(current string, preferences settingsdomain.UpdatePreferences, busy func() string) *Manager {
	return &Manager{current: current, preferences: preferences, busy: busy, state: StateDisabled}
}

// Enable connects the manager to the Wails updater and the releases of source; executable is the running one. A "dev"
// build stays disabled.
func (manager *Manager) Enable(wails *updater.Updater, source Source, executable string) error {
	if manager.current == "" || manager.current == "dev" {
		return nil
	}
	provider, err := newReleases(source, manager.setProgress, manager.breakDownload)
	if err != nil {
		return err
	}
	if err := wails.Init(updater.Config{CurrentVersion: manager.current, Providers: []updater.Provider{provider}}); err != nil {
		return fmt.Errorf("set up the updater: %w", err)
	}
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.engine, manager.restart, manager.executable, manager.state = wails, wails.Restart, executable, StateIdle
	return nil
}

// Status is the current status; preferences that cannot be read show as their defaults.
func (manager *Manager) Status(ctx context.Context) Status {
	skipped, autoCheck := manager.choices(ctx)
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	return Status{
		Current: manager.current, Latest: manager.latest, Notes: manager.notes, State: manager.state, Progress: manager.progress,
		CheckedAt: manager.checkedAt, Error: manager.failure, Skipped: skipped, AutoCheck: autoCheck, Previous: previousOf(manager.executable),
	}
}

// Available tells whether there is a newer version to tell the operator about.
func (manager *Manager) Available(context.Context) bool {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	switch manager.state {
	case StateAvailable, StateDownloading, StateReady:
		return true
	}
	return false
}

func (manager *Manager) choices(ctx context.Context) (skipped string, autoCheck bool) {
	skipped, err := manager.preferences.SkippedVersion(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the skipped version", "error", err)
	}
	autoCheck, err = manager.preferences.AutoCheck(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the automatic check setting", "error", err)
		autoCheck = true
	}
	return skipped, autoCheck
}

func (manager *Manager) snapshot() (engine, State) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	return manager.engine, manager.state
}

// Check looks for the latest release; it does nothing while a download runs or waits for the restart. A failed check
// keeps the result of the last successful one.
func (manager *Manager) Check(ctx context.Context) error {
	manager.actions.Lock()
	defer manager.actions.Unlock()
	engine, state := manager.snapshot()
	if engine == nil {
		return ErrDisabled
	}
	if state == StateDownloading || state == StateReady {
		return nil
	}
	found, err := engine.Check(ctx)
	skipped, _ := manager.choices(ctx)

	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if err != nil {
		slog.WarnContext(ctx, "could not check for a new version", "error", err)
		code := CodeNetwork
		if strings.Contains(err.Error(), errUnverifiable.Error()) { // the updater joins the errors of the providers as text
			code = CodeReleaseInvalid
		}
		if strings.Contains(err.Error(), errUnsigned.Error()) {
			code = CodeSignatureInvalid
		}
		manager.failure = failureOf(code)
		if manager.checkedAt == nil {
			manager.state = StateError
		}
		return fmt.Errorf("check for a new version: %w", err)
	}
	now := time.Now()
	manager.checkedAt, manager.failure, manager.progress = &now, nil, 0
	manager.state, manager.latest, manager.notes = StateIdle, "", ""
	if found != nil {
		manager.latest, manager.notes = found.Version, found.Notes
		if found.Version != skipped {
			manager.state = StateAvailable
		}
	}
	return nil
}

// Download starts the download of the available version and returns at once.
func (manager *Manager) Download() error {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if manager.engine == nil {
		return ErrDisabled
	}
	if manager.state != StateAvailable {
		return ErrState
	}
	manager.state, manager.progress, manager.failure, manager.isBroken = StateDownloading, 0, nil, false
	go manager.download(manager.engine)
	return nil
}

func (manager *Manager) download(engine engine) {
	// the download outlives the request that started it and ends with the process
	err := engine.DownloadAndInstall(context.Background())

	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if err == nil {
		manager.state, manager.progress = StateReady, 100
		return
	}
	slog.Warn("could not download the new version", "error", err)
	code := CodeDownloadFailed
	switch {
	case manager.isBroken:
		code = CodeNetwork
	// the updater reports a wrong SHA256 with this text only
	case strings.Contains(err.Error(), "digest mismatch"):
		code = CodeChecksumMismatch
	}
	manager.state, manager.progress, manager.failure = StateAvailable, 0, failureOf(code)
}

func (manager *Manager) setProgress(written, total int64) {
	if total <= 0 {
		return
	}
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.progress = int(min(written*100/total, 100))
}

func (manager *Manager) breakDownload() {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.isBroken = true
}

// Restart keeps a copy of the running executable and quits into the downloaded version. Running work refuses it with a
// *BusyError and a copy that cannot be written with ErrBackup; the download stays ready.
func (manager *Manager) Restart(ctx context.Context) error {
	manager.actions.Lock()
	defer manager.actions.Unlock()
	engine, state := manager.snapshot()
	if engine == nil {
		return ErrDisabled
	}
	if state != StateReady {
		return ErrState
	}
	if work := manager.busy(); work != "" {
		return &BusyError{Work: work}
	}
	manager.mutex.Lock()
	restart, executable := manager.restart, manager.executable
	manager.mutex.Unlock()
	if err := keepPrevious(executable); err != nil {
		slog.ErrorContext(ctx, "could not keep a copy of the running executable", "error", err)
		manager.fail(CodeBackupFailed)
		return errors.Join(ErrBackup, err)
	}
	if err := restart(context.WithoutCancel(ctx)); err != nil {
		slog.ErrorContext(ctx, "could not restart into the new version", "error", err)
		manager.fail(CodeHelperFailed)
		return fmt.Errorf("restart into the new version: %w", err)
	}
	return nil
}

// fail records why the latest action failed without changing the state.
func (manager *Manager) fail(code string) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.failure = failureOf(code)
}

// Skip stops telling the operator about version. A download that runs or is ready cannot be skipped.
func (manager *Manager) Skip(ctx context.Context, version string) error {
	engine, state := manager.snapshot()
	if engine == nil {
		return ErrDisabled
	}
	if state == StateDownloading || state == StateReady {
		return ErrState
	}
	if err := manager.preferences.SetSkippedVersion(ctx, version); err != nil {
		return fmt.Errorf("skip the version: %w", err)
	}
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if manager.state == StateAvailable && manager.latest == version {
		manager.state = StateIdle
	}
	return nil
}

// SetAutoCheck turns the scheduled checks on or off.
func (manager *Manager) SetAutoCheck(ctx context.Context, isOn bool) error {
	if err := manager.preferences.SetAutoCheck(ctx, isOn); err != nil {
		return fmt.Errorf("set the automatic check: %w", err)
	}
	return nil
}

func failureOf(code string) *Failure {
	return &Failure{Code: code, Message: failureMessages[code]}
}
