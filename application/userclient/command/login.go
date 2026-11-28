// Package command holds the use cases of the user-account login: the code request, the code, the 2FA password.
package command

import (
	"context"
	"errors"
	"fmt"
	"strings"

	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

// Step is what the login needs next.
type Step string

// Steps of the login.
const (
	StepNeedCode     Step = "need_code"
	StepNeedPassword Step = "need_password"
	StepAuthorized   Step = "authorized"
)

// Session is where the login saves the account session and how the settings are stored.
type Session struct {
	// Path is the session file under the data directory.
	Path     string
	Settings settingsdomain.Repository
	Pending  *userclient.Pending
	// Authorized, when set, runs after the session and the credentials of a completed login are saved.
	Authorized func()
}

// StartLogin requests a login code for a phone number.
type StartLogin struct {
	session Session
	factory userclient.LoginFactory
}

// NewStartLogin creates the command.
func NewStartLogin(session Session, factory userclient.LoginFactory) *StartLogin {
	return &StartLogin{session: session, factory: factory}
}

// Handle starts a login attempt, replacing the one in progress. An api_hash that is the keep-mask stands for the stored
// one. A refused step is a *userclient.LoginError.
func (command *StartLogin) Handle(ctx context.Context, apiID int32, apiHash, phone string) error {
	apiHash = strings.TrimSpace(apiHash)
	if apiHash == settingsdomain.SecretMask {
		stored, err := command.storedHash(ctx)
		if err != nil || stored == "" || stored == settingsdomain.SecretMask {
			return userclient.Failure(userclient.MessageHashRequired)
		}
		apiHash = stored
	}
	login := command.factory()
	if err := login.RequestCode(ctx, apiID, apiHash, phone, command.session.Path); err != nil {
		login.Close()
		return err
	}
	command.session.Pending.Put(userclient.Attempt{Login: login, APIID: apiID, APIHash: apiHash})
	return nil
}

func (command *StartLogin) storedHash(ctx context.Context) (string, error) {
	result, err := command.session.Settings.Load(ctx)
	if err != nil {
		return "", err
	}
	if result.State != settingsdomain.LoadStateLoaded {
		return "", nil
	}
	return result.Config.Inbox.UserClientAPIHash, nil
}

// SubmitCode gives the login code to the attempt in progress.
type SubmitCode struct {
	session Session
}

// NewSubmitCode creates the command.
func NewSubmitCode(session Session) *SubmitCode { return &SubmitCode{session: session} }

// Handle submits the code: the account may ask for the cloud password next, or be authorized, in which case the session
// and the credentials are saved. A refused code is a *userclient.LoginError, a login that cannot be saved a
// *userclient.FinishError; the attempt stays in progress after either.
func (command *SubmitCode) Handle(ctx context.Context, code string) (Step, error) {
	attempt, found := command.session.Pending.Take()
	if !found {
		return "", userclient.Failure(userclient.MessageNoLogin)
	}
	outcome, err := attempt.Login.SubmitCode(ctx, strings.TrimSpace(code))
	command.session.Pending.Put(attempt)
	if err != nil {
		return "", err
	}
	if outcome == userclient.PasswordRequired {
		return StepNeedPassword, nil
	}
	if err := finish(ctx, command.session); err != nil {
		return "", err
	}
	return StepAuthorized, nil
}

// SubmitPassword gives the cloud password to the attempt in progress.
type SubmitPassword struct {
	session Session
}

// NewSubmitPassword creates the command.
func NewSubmitPassword(session Session) *SubmitPassword { return &SubmitPassword{session: session} }

// Handle submits the password and, when it is right, saves the session and the credentials. The failures are those of
// SubmitCode.
func (command *SubmitPassword) Handle(ctx context.Context, password string) error {
	attempt, found := command.session.Pending.Take()
	if !found {
		return userclient.Failure(userclient.MessageNoLogin)
	}
	err := attempt.Login.SubmitPassword(ctx, strings.TrimSpace(password))
	command.session.Pending.Put(attempt)
	if err != nil {
		return err
	}
	return finish(ctx, command.session)
}

// finish saves the authorized session and the credentials of the attempt in progress and ends the attempt. Any failure
// leaves the attempt in progress.
func finish(ctx context.Context, session Session) error {
	attempt, found := session.Pending.Take()
	if !found {
		return &userclient.FinishError{Message: userclient.MessageNoLogin}
	}
	restore := func(message string) error {
		session.Pending.Put(attempt)
		return &userclient.FinishError{Message: message}
	}
	if err := attempt.Login.Finish(ctx, session.Path); err != nil {
		return restore(err.Error())
	}
	result, err := session.Settings.Load(ctx)
	if err != nil {
		return restore(err.Error())
	}
	config := result.Config
	switch result.State {
	case settingsdomain.LoadStateEmpty:
		config = settingsdomain.NewFirstRunConfig()
	case settingsdomain.LoadStateInvalid:
		return restore(result.Reason)
	}
	apiID := attempt.APIID
	config.Inbox.UserClientConfigured, config.Inbox.UserClientAPIID, config.Inbox.UserClientAPIHash = true, &apiID, attempt.APIHash
	if err := session.Settings.Save(ctx, config); err != nil {
		return restore(err.Error())
	}
	attempt.Login.Close()
	if session.Authorized != nil {
		session.Authorized()
	}
	return nil
}

// DisableUserClient turns the user client off in the stored settings, so the settings page asks for a new login.
type DisableUserClient struct {
	settings settingsdomain.Repository
}

// NewDisableUserClient creates the command.
func NewDisableUserClient(settings settingsdomain.Repository) *DisableUserClient {
	return &DisableUserClient{settings: settings}
}

// Handle clears the configured flag; settings that are missing or invalid are left alone.
func (command *DisableUserClient) Handle(ctx context.Context) error {
	result, err := command.settings.Load(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	if result.State != settingsdomain.LoadStateLoaded {
		return errors.New("settings are not loaded")
	}
	config := result.Config
	config.Inbox.UserClientConfigured = false
	if err := command.settings.Save(ctx, config); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}
