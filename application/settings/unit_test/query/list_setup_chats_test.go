package query_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"telebrain/application/settings/query"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"
)

const (
	typedToken  = "123456789:AAExampleTypedToken_abcdef"
	storedToken = "987654321:AAExampleStoredToken_abcde"
)

type modeFake entity.Mode

func (mode modeFake) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: entity.Mode(mode)}
}

type detectorFake struct{ tokens []string }

func (detector *detectorFake) DetectChats(_ context.Context, token string) (settingsdomain.ChatDetection, error) {
	detector.tokens = append(detector.tokens, token)
	return settingsdomain.ChatDetection{BotUsername: "my_bot"}, nil
}

func storedSettings(token string) fakeRepository {
	return fakeRepository{result: settingsdomain.LoadResult{
		State:  settingsdomain.LoadStateLoaded,
		Config: settingsdomain.Config{Chat: settingsdomain.ChatConfig{Token: token}},
	}}
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: 執行中拒絕偵測（settings-web-ui: Detection refused while running）
//	  Given 執行模式
//	  When 偵測
//	  Then 得到執行中錯誤，沒有呼叫 Telegram
func Test_ListSetupChats_Handle_RefusesWhileRunning(t *testing.T) {
	detector := &detectorFake{}

	_, err := query.NewListSetupChats(storedSettings(storedToken), modeFake(entity.ModeRunning), detector).Handle(context.Background(), typedToken)

	if !errors.Is(err, settingsdomain.ErrDetectWhileRunning) || len(detector.tokens) != 0 {
		t.Fatalf("err %v, detections %d", err, len(detector.tokens))
	}
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: 決定拿哪個 token 偵測
//	  Given 設定模式；請求的 token 是完整 token、前後有空白、或遮罩值；已存的設定有或沒有
//	  When 偵測
//	  Then 完整 token 修剪後使用、遮罩值改用已存的 token；格式不對或遮罩值沒有可用的已存 token 時不呼叫 Telegram
func Test_ListSetupChats_Handle_ResolvesTheToken(t *testing.T) {
	tests := []struct {
		name       string
		repository fakeRepository
		token      string
		wantUsed   []string
		wantErr    error
	}{
		{name: "typed token", repository: storedSettings(storedToken), token: typedToken, wantUsed: []string{typedToken}},
		{name: "trimmed", repository: fakeRepository{}, token: "  " + typedToken + "\n", wantUsed: []string{typedToken}},
		{name: "mask uses stored", repository: storedSettings(storedToken), token: settingsdomain.SecretMask, wantUsed: []string{storedToken}},
		{name: "mask without stored settings", repository: fakeRepository{}, token: settingsdomain.SecretMask, wantErr: settingsdomain.ErrBotTokenFormat},
		{name: "bad format", repository: storedSettings(storedToken), token: "abc", wantErr: settingsdomain.ErrBotTokenFormat},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			detector := &detectorFake{}

			detection, err := query.NewListSetupChats(testCase.repository, modeFake(entity.ModeSetup), detector).Handle(context.Background(), testCase.token)

			if !errors.Is(err, testCase.wantErr) || !reflect.DeepEqual(detector.tokens, testCase.wantUsed) {
				t.Fatalf("err %v, used %v", err, detector.tokens)
			}
			if testCase.wantErr == nil && detection.BotUsername != "my_bot" {
				t.Fatalf("detection = %+v", detection)
			}
		})
	}
}
