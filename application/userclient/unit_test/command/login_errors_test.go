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

// Feature: 使用者帳號登入
//
//	Scenario: 錯誤碼回可讀訊息、登入仍進行中、設定不變（go-user-client: User-client login API parity）
//	  Given 驗證碼無效、手機未註冊、連線失敗各一個假 MTProto
//	  When 送驗證碼
//	  Then 各回對應的 LoginError 文字；登入仍進行中；沒有存任何設定
func Test_Login_CodeErrors_KeepTheAttemptAndSaveNothing_Table(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "invalid code", err: userclient.Failure(userclient.MessageInvalidCode), want: "驗證碼無效"},
		{name: "sign up required", err: userclient.Failure(userclient.MessageSignUpRequired), want: "此手機號碼尚未在官方 Telegram App 註冊，請先以官方 App 註冊後再登入"},
		{name: "network", err: userclient.Failure(userclient.MessageNetworkPrefix + "：dial tcp: refused"), want: "連線 Telegram 失敗：dial tcp: refused"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture(t)
			_ = f.start(t, &fake.Login{CodeError: testCase.err})

			step, err := command.NewSubmitCode(f.session).Handle(t.Context(), "000")

			var loginErr *userclient.LoginError
			if step != "" || !errors.As(err, &loginErr) || loginErr.Message != testCase.want || !f.pending.Active() || len(f.settings.Saved) != 0 {
				t.Fatalf("step %q, err %v, active %v, saved %d", step, err, f.pending.Active(), len(f.settings.Saved))
			}
		})
	}
}

// Feature: 使用者帳號登入
//
//	Scenario: 沒有進行中的登入時送碼與密碼回「沒有進行中的登入」；送碼請求失敗時不留下進行中的登入（go-user-client: User-client login API parity）
//	  Given 沒有開始登入；另一個送碼請求會失敗的假 MTProto
//	  When 送驗證碼、送密碼；開始登入
//	  Then 前兩者是 LoginError「沒有進行中的登入」；開始登入把錯誤原樣回傳、MTProto 被關閉、沒有進行中的登入
func Test_Login_WithoutAnAttempt_AndFailedRequest(t *testing.T) {
	f := newFixture(t)
	_, codeErr := command.NewSubmitCode(f.session).Handle(t.Context(), "1")
	passwordErr := command.NewSubmitPassword(f.session).Handle(t.Context(), "pw")
	failing := &fake.Login{RequestError: userclient.Failure("api_id、api_hash、phone 皆必填")}

	startErr := f.start(t, failing)

	var first, second, third *userclient.LoginError
	if !errors.As(codeErr, &first) || first.Message != "沒有進行中的登入" || !errors.As(passwordErr, &second) || second.Message != "沒有進行中的登入" {
		t.Fatalf("code %v, password %v", codeErr, passwordErr)
	}
	calls := failing.Recorded()
	if !errors.As(startErr, &third) || third.Message != "api_id、api_hash、phone 皆必填" || f.pending.Active() || calls[len(calls)-1] != "close" {
		t.Fatalf("start %v, active %v, calls %v", startErr, f.pending.Active(), calls)
	}
}

// Feature: 使用者帳號登入
//
//	Scenario: 帳號通過但存不下時回 FinishError、登入仍進行中、設定沒存（go-user-client: User-client login API parity）
//	  Given session 存檔失敗、設定無效、設定儲存失敗各一種
//	  When 送驗證碼
//	  Then 都是 *FinishError；登入仍進行中；存檔失敗與設定無效時沒有存設定
func Test_Login_FinishFailures_AreFinishErrors_Table(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*fixture, *fake.Login)
		want   string
	}{
		{name: "session file", mutate: func(_ *fixture, login *fake.Login) { login.FinishError = errors.New("disk full") }, want: "disk full"},
		{name: "invalid settings", mutate: func(f *fixture, _ *fake.Login) {
			f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: "設定壞掉"}
		}, want: "設定壞掉"},
		{name: "save", mutate: func(f *fixture, _ *fake.Login) { f.settings.SaveError = errors.New("database is locked") }, want: "database is locked"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture(t)
			login := &fake.Login{}
			_ = f.start(t, login)
			testCase.mutate(f, login)

			_, err := command.NewSubmitCode(f.session).Handle(t.Context(), "1")

			var finishErr *userclient.FinishError
			if !errors.As(err, &finishErr) || finishErr.Message != testCase.want || !f.pending.Active() || len(f.settings.Saved) != 0 {
				t.Fatalf("err %v, active %v, saved %d", err, f.pending.Active(), len(f.settings.Saved))
			}
		})
	}
}

// Feature: 使用者帳號登入
//
//	Scenario: 還沒有設定時登入成功用首次設定範本存下；api_hash 為遮罩時沿用已存的值，沒有已存的值回「api_hash 必填」（go-user-client: User-client login API parity）
//	  Given 沒有設定的資料庫；另一個已存 api_hash 的設定
//	  When 登入成功；以遮罩開始登入（有／沒有已存的值）
//	  Then 範本設定存下 configured 與憑證；遮罩時 MTProto 收到已存的 api_hash；沒有已存的值回 LoginError「api_hash 必填」且沒有呼叫 MTProto
func Test_Login_FirstRunSettings_AndMaskedHash(t *testing.T) {
	first := newFixture(t)
	first.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}
	_ = first.start(t, &fake.Login{})
	_, firstErr := command.NewSubmitCode(first.session).Handle(t.Context(), "1")

	stored := newFixture(t)
	storedConfig := settingsdomain.NewFirstRunConfig()
	storedConfig.Inbox.UserClientAPIHash = "stored-hash"
	stored.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: storedConfig}
	masked := &fake.Login{}
	maskedErr := command.NewStartLogin(stored.session, stored.factory(masked)).Handle(t.Context(), 7, settingsdomain.SecretMask, "+886911111111")

	none := newFixture(t)
	unused := &fake.Login{}
	noneErr := command.NewStartLogin(none.session, none.factory(unused)).Handle(t.Context(), 7, settingsdomain.SecretMask, "+886911111111")

	var hashErr *userclient.LoginError
	if firstErr != nil || !first.saved().UserClientConfigured || first.saved().UserClientAPIHash != "hash-abc" {
		t.Fatalf("first run: %v %+v", firstErr, first.saved())
	}
	if maskedErr != nil || !strings.HasPrefix(masked.Recorded()[0], "request 7 stored-hash ") {
		t.Fatalf("masked: %v %v", maskedErr, masked.Recorded())
	}
	if !errors.As(noneErr, &hashErr) || hashErr.Message != "api_hash 必填" || len(unused.Recorded()) != 0 {
		t.Fatalf("no stored hash: %v %v", noneErr, unused.Recorded())
	}
}

// Feature: 使用者帳號登入
//
//	Scenario: 重新開始登入會關掉上一次進行中的登入（go-user-client: User-client login API parity）
//	  Given 一次進行中的登入
//	  When 再開始一次
//	  Then 上一次的 MTProto 被關閉，新的一次進行中
func Test_Login_StartingAgain_ClosesThePreviousAttempt(t *testing.T) {
	f := newFixture(t)
	previous, next := &fake.Login{}, &fake.Login{}
	_ = f.start(t, previous)

	err := f.start(t, next)

	if err != nil || previous.Recorded()[len(previous.Recorded())-1] != "close" || !f.pending.Active() {
		t.Fatalf("err %v, previous %v, active %v", err, previous.Recorded(), f.pending.Active())
	}
}

// Feature: 使用者帳號停用
//
//	Scenario: 預算用盡後把 configured 旗標關掉並保留其他設定，設定缺漏時回錯誤（go-user-client: Long-lived receive produces observed messages）
//	  Given 已登入的設定（configured=true）；另一個沒有設定的資料庫
//	  When 停用
//	  Then 前者 configured=false 但 api_id、api_hash 保留；後者回錯誤且沒有存設定
func Test_DisableUserClient(t *testing.T) {
	f := newFixture(t)
	config := settingsdomain.NewFirstRunConfig()
	id := int32(9)
	config.Inbox.UserClientConfigured, config.Inbox.UserClientAPIID, config.Inbox.UserClientAPIHash = true, &id, "keep"
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	empty := &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}

	err := command.NewDisableUserClient(f.settings, f.settings).Handle(t.Context())
	emptyErr := command.NewDisableUserClient(empty, empty).Handle(t.Context())

	if err != nil || f.saved().UserClientConfigured || f.saved().UserClientAPIHash != "keep" || *f.saved().UserClientAPIID != 9 || emptyErr == nil || len(empty.Saved) != 0 {
		t.Fatalf("err %v, inbox %+v, empty %v", err, f.saved(), emptyErr)
	}
}
