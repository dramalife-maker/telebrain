package command_test

import (
	"errors"
	"strings"
	"testing"

	"telebrain/application/userclient/command"
	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

const sessionPath = "data/telegram_user.session"

type fixture struct {
	settings *fake.Settings
	pending  *userclient.Pending
	logins   []*fake.Login
	session  command.Session
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	settings := &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: settingsdomain.NewFirstRunConfig()}}
	pending := userclient.NewPending()
	return &fixture{settings: settings, pending: pending, session: command.Session{Path: sessionPath, Settings: settings, UserClient: settings, Pending: pending}}
}

// script is the next login the factory hands out.
func (f *fixture) factory(next *fake.Login) userclient.LoginFactory {
	return func() userclient.Login {
		f.logins = append(f.logins, next)
		return next
	}
}

func (f *fixture) start(t *testing.T, login *fake.Login) error {
	t.Helper()
	return command.NewStartLogin(f.session, f.factory(login)).Handle(t.Context(), 12345, " hash-abc ", "+886900000000")
}

func (f *fixture) saved() settingsdomain.InboxConfig {
	return f.settings.Result.Config.Inbox
}

// Feature: 使用者帳號登入
//
//	Scenario: 送碼、驗證碼通過後存下 session 與憑證，登入結束（go-user-client: User-client login API parity）
//	  Given 假 MTProto（不需 2FA）
//	  When 開始登入、送驗證碼
//	  Then 先要驗證碼（need_code 由呼叫端回應）；驗證碼通過回 authorized；MTProto 依序收到 request、code、finish（session 路徑）、close；設定存下 configured=true、api_id、api_hash（去空白）；沒有進行中的登入
func Test_Login_CodeAuthorizes_SavesSessionAndCredentials(t *testing.T) {
	f := newFixture(t)
	login := &fake.Login{}

	startErr := f.start(t, login)
	activeAfterStart := f.pending.Active()
	step, codeErr := command.NewSubmitCode(f.session).Handle(t.Context(), " 12345 ")

	inbox := f.saved()
	want := []string{"request 12345 hash-abc +886900000000", "code 12345", "finish " + sessionPath, "close"}
	if startErr != nil || !activeAfterStart || codeErr != nil || step != command.StepAuthorized || f.pending.Active() {
		t.Fatalf("start %v, active %v, step %q, err %v", startErr, activeAfterStart, step, codeErr)
	}
	if strings.Join(login.Recorded(), "|") != strings.Join(want, "|") {
		t.Fatalf("calls %q, want %q", login.Recorded(), want)
	}
	if !inbox.UserClientConfigured || inbox.UserClientAPIID == nil || *inbox.UserClientAPIID != 12345 || inbox.UserClientAPIHash != "hash-abc" {
		t.Fatalf("saved inbox %+v", inbox)
	}
}

// Feature: 使用者帳號登入
//
//	Scenario: 需要 2FA 時驗證碼之後要密碼；錯的密碼保留進行中的登入，對的密碼完成登入（go-user-client: User-client login API parity）
//	  Given 驗證碼之後需要雲端密碼的假 MTProto
//	  When 送驗證碼、送錯的密碼、送對的密碼
//	  Then 先回 need_password 且尚未存設定；錯密碼回 2FA 密碼錯誤且登入仍進行中、設定未變；對的密碼存下設定並結束
func Test_Login_TwoFactor(t *testing.T) {
	f := newFixture(t)
	login := &fake.Login{NeedPassword: true, PasswordError: userclient.Failure(userclient.MessageInvalidPassword)}
	_ = f.start(t, login)

	step, codeErr := command.NewSubmitCode(f.session).Handle(t.Context(), "111")
	savedAfterCode := len(f.settings.Saved)
	wrongErr := command.NewSubmitPassword(f.session).Handle(t.Context(), "wrong")
	activeAfterWrong, savedAfterWrong := f.pending.Active(), len(f.settings.Saved)
	login.PasswordError = nil
	rightErr := command.NewSubmitPassword(f.session).Handle(t.Context(), "secret")

	var loginErr *userclient.LoginError
	if codeErr != nil || step != command.StepNeedPassword || savedAfterCode != 0 {
		t.Fatalf("code: %q %v saved %d", step, codeErr, savedAfterCode)
	}
	if !errors.As(wrongErr, &loginErr) || loginErr.Message != "2FA 密碼錯誤" || !activeAfterWrong || savedAfterWrong != 0 {
		t.Fatalf("wrong password: %v, active %v, saved %d", wrongErr, activeAfterWrong, savedAfterWrong)
	}
	if rightErr != nil || f.pending.Active() || !f.saved().UserClientConfigured {
		t.Fatalf("right password: %v, active %v, inbox %+v", rightErr, f.pending.Active(), f.saved())
	}
}

// Feature: 使用者帳號登入
//
//	Scenario: 只有完成並存下的登入才通知（setup-wizard: Inbox wizard step）
//	  Given 需要 2FA 的登入，設定第一次存不下
//	  When 送驗證碼、密碼存檔失敗、再送一次密碼
//	  Then 只在最後一次成功時通知一次，通知時設定已存好
func Test_Login_Authorized_RunsOnlyAfterTheLoginIsSaved(t *testing.T) {
	f := newFixture(t)
	notified := 0
	f.session.Authorized = func() {
		notified++
		if !f.saved().UserClientConfigured {
			t.Error("notified before the settings were saved")
		}
	}
	_ = f.start(t, &fake.Login{NeedPassword: true})

	_, codeErr := command.NewSubmitCode(f.session).Handle(t.Context(), "111")
	f.settings.SaveError = fake.ErrBoom
	failedErr := command.NewSubmitPassword(f.session).Handle(t.Context(), "secret")
	afterFailure := notified
	f.settings.SaveError = nil
	savedErr := command.NewSubmitPassword(f.session).Handle(t.Context(), "secret")

	if codeErr != nil || failedErr == nil || savedErr != nil || afterFailure != 0 || notified != 1 {
		t.Fatalf("code %v failed %v saved %v notified %d then %d", codeErr, failedErr, savedErr, afterFailure, notified)
	}
}
