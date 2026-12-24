package setup_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"telebrain/application/settings/command"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	setupctrl "telebrain/controllers/setup"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v3"
)

type inboxStore struct {
	state settingsdomain.LoadState
	saved *settingsdomain.Config
}

func (store *inboxStore) Load(context.Context) (settingsdomain.LoadResult, error) {
	return settingsdomain.LoadResult{State: store.state, Config: settingsdomain.NewFirstRunConfig()}, nil
}

func (store *inboxStore) Save(_ context.Context, config settingsdomain.Config) error {
	store.saved = &config
	return nil
}

func putInbox(t *testing.T, store *inboxStore, body string) (int, string) {
	t.Helper()
	controller := setupctrl.NewController(nil, nil, nil, nil, command.NewSaveInboxWatch(store), nil, nil)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Put("/inbox", handler.BodyHandler(controller.SaveInbox))
	response, err := app.Test(httptest.NewRequest(http.MethodPut, "/inbox", strings.NewReader(body)), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// Feature: 收件匣精靈步驟存檔 API
//
//	Scenario: 存下白名單與主動建議（setup-wizard: Inbox wizard step）
//	  Given 完整設定
//	  When PUT 一個私訊、一個沒有標題的群組、建議開
//	  Then 200 ok，三項照存，沒有標題的項目沒有 label
func Test_Controller_SaveInbox_Stores(t *testing.T) {
	store := &inboxStore{state: settingsdomain.LoadStateLoaded}

	status, body := putInbox(t, store, `{"dm_whitelist":[{"chat_id":5,"label":"小美"}],"group_whitelist":[{"chat_id":-100}],"advice_enabled":true}`)

	label := "小美"
	if status != http.StatusOK || body != `{"ok":true}` || store.saved == nil {
		t.Fatalf("status %d body %s", status, body)
	}
	inbox := store.saved.Inbox
	if !reflect.DeepEqual(inbox.DMWhitelist, []settingsdomain.InboxWhitelistEntry{{ChatID: 5, Label: &label}}) || !reflect.DeepEqual(inbox.GroupWhitelist, []settingsdomain.InboxWhitelistEntry{{ChatID: -100}}) || !inbox.AdviceEnabled {
		t.Fatalf("inbox = %+v", inbox)
	}
}

// Feature: 收件匣精靈步驟存檔 API
//
//	Scenario: 缺欄位、項目不合法、沒有設定時不寫入
//	  Given 少帶任一欄位、清單為 null、chat id 為 0、尚無設定
//	  When PUT
//	  Then 缺欄位與不合法回 400，沒有設定回 409，都不寫入
func Test_Controller_SaveInbox_Refuses(t *testing.T) {
	tests := []struct {
		name  string
		state settingsdomain.LoadState
		body  string
		want  int
	}{
		{name: "no dm list", state: settingsdomain.LoadStateLoaded, body: `{"group_whitelist":[],"advice_enabled":false}`, want: http.StatusBadRequest},
		{name: "null group list", state: settingsdomain.LoadStateLoaded, body: `{"dm_whitelist":[],"group_whitelist":null,"advice_enabled":false}`, want: http.StatusBadRequest},
		{name: "no switch", state: settingsdomain.LoadStateLoaded, body: `{"dm_whitelist":[],"group_whitelist":[]}`, want: http.StatusBadRequest},
		{name: "zero id", state: settingsdomain.LoadStateLoaded, body: `{"dm_whitelist":[{"chat_id":0}],"group_whitelist":[],"advice_enabled":false}`, want: http.StatusBadRequest},
		{name: "no settings", body: `{"dm_whitelist":[],"group_whitelist":[],"advice_enabled":false}`, want: http.StatusConflict},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			store := &inboxStore{state: testCase.state}

			status, body := putInbox(t, store, testCase.body)

			if status != testCase.want || !strings.Contains(body, `"ok":false`) || !strings.Contains(body, `"error":"`) || store.saved != nil {
				t.Fatalf("status %d body %s saved %v", status, body, store.saved != nil)
			}
		})
	}
}
