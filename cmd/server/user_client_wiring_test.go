package servercmd

import (
	"path/filepath"
	"testing"

	userclientdomain "telebrain/domain/userclient"
	"telebrain/environment"
)

// Feature: 使用者帳號登入的接線
//
//	Scenario: 完成的登入通知收訊任務（setup-wizard: Inbox wizard step）
//	  Given 組好的登入 session 與同一個 hub
//	  When 登入完成時呼叫的函式被執行
//	  Then 收訊任務等的下一次登入 channel 關閉
func Test_ProvideUserClientSession_TellsTheHubAboutALogin(t *testing.T) {
	hub := userclientdomain.NewHub()
	session := provideUserClientSession(environment.Options{DBPath: filepath.Join(t.TempDir(), "test.db")}, nil, nil, userclientdomain.NewPending(), hub)
	next := hub.NextLogin()

	if session.Authorized == nil {
		t.Fatal("nothing runs after a login")
	}
	session.Authorized()

	select {
	case <-next:
	default:
		t.Fatal("the receive task was not told")
	}
}
