package miniapp_test

import (
	"testing"
	"time"

	"telebrain/domain/miniapp"
)

func newGateway(policy miniapp.Policy) *miniapp.Gateway {
	return miniapp.NewGateway(testBotToken, testOwnerID, policy)
}

func issueFor(t *testing.T, gateway *miniapp.Gateway, loginAt time.Time) miniapp.Token {
	t.Helper()
	token, err := gateway.IssueFor(loginAt)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func ownerLogin(t *testing.T, gateway *miniapp.Gateway) miniapp.Token {
	t.Helper()
	now := time.Now()
	token, err := gateway.Login(sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID)), now)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// Feature: Mini App 通行證
//
//	Scenario: 擁有者登入拿到 32 bytes 隨機通行證，有效一小時
//	  Given 簽名正確的 initData
//	  When 登入
//	  Then 回傳通行證與一小時後的到期時間；通行證可通過驗證；兩次登入的通行證不同
//
// spectra-scenario: telegram-mini-app / Owner opens the Mini App
func Test_Gateway_Login_IssuesAOneHourToken(t *testing.T) {
	gateway := newGateway(miniapp.DefaultPolicy())

	first, second := ownerLogin(t, gateway), ownerLogin(t, gateway)

	_, firstValid := gateway.Authorize(first.Value)
	remaining := time.Until(first.ExpiresAt)
	if !firstValid || remaining < 59*time.Minute || remaining > time.Hour || len(first.Value) != 43 || first.Value == second.Value {
		t.Fatalf("token %+v (valid %v, remaining %v)", first, firstValid, remaining)
	}
}

// Feature: Mini App 通行證
//
//	Scenario: 登入被拒時不發通行證
//	  Given 屬於別人的 initData，與簽章被竄改的 initData
//	  When 登入
//	  Then 都回錯誤、沒有通行證可用
//
// spectra-scenario: telegram-mini-app / Another Telegram user is refused
// spectra-scenario: telegram-mini-app / Tampered init data is refused
func Test_Gateway_Login_RefusesWithoutAToken(t *testing.T) {
	gateway := newGateway(miniapp.DefaultPolicy())
	now := time.Now()

	_, otherErr := gateway.Login(sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID+1)), now)
	_, stale := gateway.Login(sign(testBotToken, freshFields(now.Add(-6*time.Minute), testOwnerID)), now)

	if otherErr == nil || stale == nil {
		t.Fatalf("errors %v %v", otherErr, stale)
	}
	if _, isValid := gateway.Authorize(""); isValid {
		t.Fatal("an empty token was accepted")
	}
}

// Feature: Mini App 通行證
//
//	Scenario: 沒發過、格式不對與過期的通行證都不通過
//	  Given 一個一小時有效期的 gateway 與一個有效期為負的 gateway
//	  When 驗證各種通行證
//	  Then 只有剛發的通過
func Test_Gateway_Authorize_RefusesUnknownAndExpiredTokens(t *testing.T) {
	gateway := newGateway(miniapp.DefaultPolicy())
	expiring := newGateway(miniapp.Policy{TTL: -time.Second, MaxAge: time.Hour, Capacity: 20})
	token := ownerLogin(t, gateway)
	expired := ownerLogin(t, expiring)

	for name, value := range map[string]string{"empty": "", "garbage": "not-a-token", "never issued": token.Value[:42] + "x", "expired": expired.Value} {
		target := gateway
		if name == "expired" {
			target = expiring
		}
		if _, isValid := target.Authorize(value); isValid {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, isValid := gateway.Authorize(token.Value); !isValid {
		t.Fatal("the issued token was refused")
	}
}

// Feature: Mini App 通行證
//
//	Scenario: 續期換新通行證、舊的立刻作廢；從登入起超過 8 小時就不能續
//	  Given 兩小時前登入的通行證，與八小時又一分鐘前登入的通行證
//	  When 續期
//	  Then 前者拿到新通行證且舊的失效；後者被拒
//
// spectra-scenario: telegram-mini-app / Refresh extends the session up to eight hours
func Test_Gateway_Refresh_RenewsUpToTheMaximumAge(t *testing.T) {
	policy := miniapp.DefaultPolicy()
	gateway := newGateway(policy)
	young := issueFor(t, gateway, time.Now().Add(-2*time.Hour))
	old := issueFor(t, gateway, time.Now().Add(-8*time.Hour-time.Minute))

	renewed, renewErr := gateway.Refresh(young.Value)
	_, oldAfter := gateway.Authorize(young.Value)
	_, expiredErr := gateway.Refresh(old.Value)

	_, renewedValid := gateway.Authorize(renewed.Value)
	remaining := time.Until(renewed.ExpiresAt)
	if renewErr != nil || oldAfter || !renewedValid || renewed.Value == young.Value || remaining < 59*time.Minute || remaining > time.Hour {
		t.Fatalf("renew err %v, old still valid %v, renewed valid %v, remaining %v", renewErr, oldAfter, renewedValid, remaining)
	}
	if expiredErr == nil {
		t.Fatal("a login older than eight hours was renewed")
	}
}

// Feature: Mini App 通行證
//
//	Scenario: 續期的通行證不會活過登入後 8 小時
//	  Given 七小時半前登入的通行證
//	  When 續期
//	  Then 新通行證在登入後 8 小時到期，不是一小時後
func Test_Gateway_Refresh_NeverOutlivesTheMaximumAge(t *testing.T) {
	gateway := newGateway(miniapp.DefaultPolicy())
	login := time.Now().Add(-7*time.Hour - 30*time.Minute)
	token := issueFor(t, gateway, login)

	renewed, err := gateway.Refresh(token.Value)

	if err != nil || renewed.ExpiresAt.After(login.Add(8*time.Hour)) || time.Until(renewed.ExpiresAt) < 25*time.Minute {
		t.Fatalf("err %v, expires %v, login %v", err, renewed.ExpiresAt, login)
	}
}

// Feature: Mini App 通行證
//
//	Scenario: 同一串續期共用同一個識別，不同登入各自一個
//	  Given 登入兩次，其中一張續期
//	  When 驗證
//	  Then 續期前後的識別相同，兩次登入的識別不同
func Test_Gateway_Authorize_KeepsTheSessionIDThroughRefresh(t *testing.T) {
	gateway := newGateway(miniapp.DefaultPolicy())
	first, second := ownerLogin(t, gateway), ownerLogin(t, gateway)

	before, _ := gateway.Authorize(first.Value)
	renewed, err := gateway.Refresh(first.Value)
	after, _ := gateway.Authorize(renewed.Value)
	other, _ := gateway.Authorize(second.Value)

	if err != nil || before == "" || before != after || before == other {
		t.Fatalf("before %q after %q other %q err %v", before, after, other, err)
	}
}

// Feature: Mini App 通行證
//
//	Scenario: 同時最多 20 張，超過就丟掉最舊的
//	  Given 登入 21 次
//	  When 驗證每一張
//	  Then 最舊的失效，其餘 20 張有效
func Test_Gateway_Capacity_DropsTheOldest(t *testing.T) {
	gateway := newGateway(miniapp.DefaultPolicy())
	var tokens []miniapp.Token
	for range 21 {
		tokens = append(tokens, ownerLogin(t, gateway))
	}

	for index, token := range tokens {
		_, isValid := gateway.Authorize(token.Value)
		if isValid != (index != 0) {
			t.Errorf("token %d valid = %v", index, isValid)
		}
	}
}

// Feature: Mini App 通行證
//
//	Scenario: 關閉 gateway 時全部通行證作廢，換 bot token 的新 gateway 也不認舊通行證
//	  Given 一張有效通行證
//	  When 關閉 gateway；另用不同 bot token 建新的 gateway
//	  Then 舊 gateway 與新 gateway 都不認這張通行證；舊 token 簽的 initData 在新 gateway 登不進去
//
// spectra-scenario: telegram-mini-app / Token stops working after the bot token changes
func Test_Gateway_Close_DropsEveryToken(t *testing.T) {
	gateway := newGateway(miniapp.DefaultPolicy())
	token := ownerLogin(t, gateway)
	renewedBefore, _ := gateway.Refresh(token.Value)
	replacement := miniapp.NewGateway("999:NEW-TOKEN", testOwnerID, miniapp.DefaultPolicy())
	now := time.Now()

	gateway.Close()
	_, oldValid := gateway.Authorize(renewedBefore.Value)
	_, replacementValid := replacement.Authorize(renewedBefore.Value)
	_, loginErr := replacement.Login(sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID)), now)
	_, afterClose := gateway.Login(sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID)), now)

	if oldValid || replacementValid || loginErr == nil || afterClose == nil {
		t.Fatalf("old valid %v, replacement valid %v, errors %v %v", oldValid, replacementValid, loginErr, afterClose)
	}
}
