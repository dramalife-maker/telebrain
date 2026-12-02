// Package fake holds in-memory test doubles for the user client application layer.
package fake

import (
	"context"
	"errors"
	"strconv"
	"sync"

	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

// Login is a scripted userclient.Login: the code and the password decide the outcome.
type Login struct {
	mutex sync.Mutex
	// RequestError, CodeError and PasswordError make that step fail with the error.
	RequestError  error
	CodeError     error
	PasswordError error
	FinishError   error
	// NeedPassword makes a good code ask for the password.
	NeedPassword bool
	// Calls lists the steps in order, e.g. "request 12345 hash +886", "code 111", "password pw", "finish path", "close".
	Calls []string
}

var _ userclient.Login = (*Login)(nil)

func (login *Login) record(call string) {
	login.mutex.Lock()
	defer login.mutex.Unlock()
	login.Calls = append(login.Calls, call)
}

// RequestCode implements userclient.Login.
func (login *Login) RequestCode(_ context.Context, apiID int32, apiHash, phone, _ string) error {
	login.record("request " + strconv.FormatInt(int64(apiID), 10) + " " + apiHash + " " + phone)
	return login.RequestError
}

// SubmitCode implements userclient.Login.
func (login *Login) SubmitCode(_ context.Context, code string) (userclient.Outcome, error) {
	login.record("code " + code)
	if login.CodeError != nil {
		return 0, login.CodeError
	}
	if login.NeedPassword {
		return userclient.PasswordRequired, nil
	}
	return userclient.Authorized, nil
}

// SubmitPassword implements userclient.Login.
func (login *Login) SubmitPassword(_ context.Context, password string) error {
	login.record("password " + password)
	return login.PasswordError
}

// Finish implements userclient.Login.
func (login *Login) Finish(_ context.Context, path string) error {
	login.record("finish " + path)
	return login.FinishError
}

// Close implements userclient.Login.
func (login *Login) Close() { login.record("close") }

// Recorded returns the calls so far.
func (login *Login) Recorded() []string {
	login.mutex.Lock()
	defer login.mutex.Unlock()
	return append([]string(nil), login.Calls...)
}

// Settings is an in-memory settingsdomain.Repository.
type Settings struct {
	mutex  sync.Mutex
	Result settingsdomain.LoadResult
	// LoadError and SaveError make that call fail.
	LoadError error
	SaveError error
	// Saved lists every saved configuration.
	Saved []settingsdomain.Config
}

var _ settingsdomain.Repository = (*Settings)(nil)

// Load implements settingsdomain.Repository.
func (settings *Settings) Load(context.Context) (settingsdomain.LoadResult, error) {
	settings.mutex.Lock()
	defer settings.mutex.Unlock()
	return settings.Result, settings.LoadError
}

// Save implements settingsdomain.Repository; a saved configuration becomes the loaded one.
func (settings *Settings) Save(_ context.Context, config settingsdomain.Config) error {
	settings.mutex.Lock()
	defer settings.mutex.Unlock()
	if settings.SaveError != nil {
		return settings.SaveError
	}
	settings.Saved = append(settings.Saved, config)
	settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	return nil
}

var _ settingsdomain.UserClientStore = (*Settings)(nil)

// SaveUserClientLogin implements settingsdomain.UserClientStore: the credentials and the flag go into the loaded
// configuration, which is the first-run template when nothing was saved.
func (settings *Settings) SaveUserClientLogin(_ context.Context, apiID int32, apiHash string) error {
	return settings.change(func(config *settingsdomain.Config) {
		config.Inbox.UserClientConfigured, config.Inbox.UserClientAPIID, config.Inbox.UserClientAPIHash = true, &apiID, apiHash
	})
}

// DisableUserClient implements settingsdomain.UserClientStore.
func (settings *Settings) DisableUserClient(context.Context) error {
	return settings.change(func(config *settingsdomain.Config) { config.Inbox.UserClientConfigured = false })
}

func (settings *Settings) change(apply func(*settingsdomain.Config)) error {
	settings.mutex.Lock()
	defer settings.mutex.Unlock()
	if settings.SaveError != nil {
		return settings.SaveError
	}
	config := settings.Result.Config
	if settings.Result.State == settingsdomain.LoadStateEmpty {
		config = settingsdomain.NewFirstRunConfig()
	}
	apply(&config)
	settings.Saved = append(settings.Saved, config)
	settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	return nil
}

// Sessions is a query.SessionChecker whose answer is fixed.
type Sessions struct{ IsValid bool }

// Valid implements query.SessionChecker.
func (sessions Sessions) Valid(string) bool { return sessions.IsValid }

// ErrBoom is an error for the failure cases.
var ErrBoom = errors.New("boom")
