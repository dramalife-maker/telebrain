package miniapp_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/domain/miniapp"
)

const (
	testBotToken = "123456:TEST-TOKEN"
	testOwnerID  = int64(279058397)
)

// fixedVector is init data with a signature field, signed with testBotToken over the data-check string
// (every field but hash, sorted, key=value joined by newlines).
const (
	fixedVector     = "auth_date=1700000000&chat_instance=-123456789&chat_type=sender&query_id=AAHdF6IQAAAAAN0XohDhrOrc&signature=abcDEF_123-xyz&user=%7B%22id%22%3A279058397%2C%22first_name%22%3A%22Vlad%22%2C%22last_name%22%3A%22K%22%2C%22username%22%3A%22vdkfrost%22%2C%22language_code%22%3A%22en%22%7D&hash=ac70c7425962c224837894475f9db7bd8101537440cbf02b3824afec6fe0aec5"
	fixedVectorTime = 1700000000
)

// sign builds init data from fields, with the hash computed over every field.
func sign(botToken string, fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, key+"="+fields[key])
	}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(botToken))
	signer := hmac.New(sha256.New, secret.Sum(nil))
	signer.Write([]byte(strings.Join(lines, "\n")))
	values := url.Values{}
	for key, value := range fields {
		values.Set(key, value)
	}
	values.Set("hash", hex.EncodeToString(signer.Sum(nil)))
	return values.Encode()
}

func userJSON(id int64) string {
	return `{"id":` + strconv.FormatInt(id, 10) + `,"first_name":"Owner"}`
}

func freshFields(authDate time.Time, userID int64) map[string]string {
	return map[string]string{
		"auth_date": strconv.FormatInt(authDate.Unix(), 10),
		"query_id":  "AAHdF6IQAAAAAN0XohDhrOrc",
		"signature": "sig_value-1",
		"user":      userJSON(userID),
	}
}

// Feature: Mini App initData 驗證
//
//	Scenario: 簽章正確、新鮮、是擁有者的 initData 通過；官方做法的固定向量（含 signature 欄位）也通過
//	  Given 用 bot token 簽名、一分鐘前產生、user.id 是擁有者的 initData，與固定測試向量
//	  When 驗證
//	  Then 都通過
//
// spectra-scenario: telegram-mini-app / Owner opens the Mini App
func Test_VerifyInitData_AcceptsTheOwner(t *testing.T) {
	now := time.Now()

	fresh := miniapp.VerifyInitData(sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID)), testBotToken, testOwnerID, now)
	vector := miniapp.VerifyInitData(fixedVector, testBotToken, testOwnerID, time.Unix(fixedVectorTime, 0).Add(time.Minute))

	if fresh != nil || vector != nil {
		t.Fatalf("fresh %v, vector %v", fresh, vector)
	}
}

// Feature: Mini App initData 驗證
//
//	Scenario: 簽章、時間、身分任何一項不對都拒絕
//	  Given 各種被竄改、過期、來自未來、屬於別人、缺欄位、重複欄位、格式壞掉的 initData
//	  When 驗證
//	  Then 全部拒絕
//
// spectra-scenario: telegram-mini-app / Tampered init data is refused
// spectra-scenario: telegram-mini-app / Stale init data is refused
// spectra-scenario: telegram-mini-app / Another Telegram user is refused
func Test_VerifyInitData_Refuses_Table(t *testing.T) {
	now := time.Now()
	otherToken := "654321:OTHER"
	tests := []struct {
		name     string
		initData string
	}{
		{name: "user changed after signing", initData: strings.Replace(sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID)), url.QueryEscape(userJSON(testOwnerID)), url.QueryEscape(userJSON(testOwnerID+1)), 1)},
		{name: "signature field changed after signing", initData: strings.Replace(sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID)), "sig_value-1", "sig_value-2", 1)},
		{name: "signed with another bot token", initData: sign(otherToken, freshFields(now.Add(-time.Minute), testOwnerID))},
		{name: "six minutes old", initData: sign(testBotToken, freshFields(now.Add(-6*time.Minute), testOwnerID))},
		{name: "more than a minute in the future", initData: sign(testBotToken, freshFields(now.Add(2*time.Minute), testOwnerID))},
		{name: "another user", initData: sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID+1))},
		{name: "fixed vector, hours later", initData: fixedVector},
		{name: "empty", initData: ""},
		{name: "not a query string", initData: "%zz"},
		{name: "semicolon separated", initData: "auth_date=1;hash=2"},
		{name: "no hash", initData: "auth_date=" + strconv.FormatInt(now.Unix(), 10) + "&user=" + url.QueryEscape(userJSON(testOwnerID))},
		{name: "hash not hex", initData: "auth_date=" + strconv.FormatInt(now.Unix(), 10) + "&user=" + url.QueryEscape(userJSON(testOwnerID)) + "&hash=zz"},
		{name: "duplicate key", initData: sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID)) + "&auth_date=" + strconv.FormatInt(now.Unix(), 10)},
		{name: "duplicate hash", initData: sign(testBotToken, freshFields(now.Add(-time.Minute), testOwnerID)) + "&hash=00"},
	}
	for _, field := range []string{"user", "auth_date"} {
		fields := freshFields(now.Add(-time.Minute), testOwnerID)
		delete(fields, field)
		tests = append(tests, struct {
			name     string
			initData string
		}{name: "missing " + field, initData: sign(testBotToken, fields)})
	}
	for name, mutate := range map[string]func(map[string]string){
		"user is not json":        func(fields map[string]string) { fields["user"] = "owner" },
		"user without id":         func(fields map[string]string) { fields["user"] = `{"first_name":"Owner"}` },
		"user id is a string":     func(fields map[string]string) { fields["user"] = `{"id":"279058397"}` },
		"user id is a fraction":   func(fields map[string]string) { fields["user"] = `{"id":279058397.5}` },
		"user id is null":         func(fields map[string]string) { fields["user"] = `{"id":null}` },
		"auth_date is not number": func(fields map[string]string) { fields["auth_date"] = "yesterday" },
		"auth_date is empty":      func(fields map[string]string) { fields["auth_date"] = "" },
	} {
		fields := freshFields(now.Add(-time.Minute), testOwnerID)
		mutate(fields)
		tests = append(tests, struct {
			name     string
			initData string
		}{name: name, initData: sign(testBotToken, fields)})
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := miniapp.VerifyInitData(testCase.initData, testBotToken, testOwnerID, now)

			if err == nil {
				t.Fatalf("accepted %q", testCase.initData)
			}
		})
	}
}

// Feature: Mini App initData 驗證
//
//	Scenario: 時間窗的邊界
//	  Given 剛好 4 分 50 秒前與 50 秒後的 initData
//	  When 驗證
//	  Then 通過
func Test_VerifyInitData_AcceptsTheEdgesOfTheWindow(t *testing.T) {
	now := time.Now()

	for _, authDate := range []time.Time{now.Add(-4*time.Minute - 50*time.Second), now.Add(50 * time.Second)} {
		if err := miniapp.VerifyInitData(sign(testBotToken, freshFields(authDate, testOwnerID)), testBotToken, testOwnerID, now); err != nil {
			t.Errorf("auth_date %v: %v", authDate.Sub(now), err)
		}
	}
}

// Feature: Mini App initData 驗證
//
//	Scenario: 拒絕的原因只在錯誤文字裡，不含 initData 原文與 hash
//	  Given 被拒絕的 initData
//	  When 驗證
//	  Then 錯誤文字不含 hash 與 initData
func Test_VerifyInitData_ErrorDoesNotEchoTheInput(t *testing.T) {
	initData := sign(testBotToken, freshFields(time.Now().Add(-10*time.Minute), testOwnerID))
	hash := strings.Split(strings.Split(initData, "hash=")[1], "&")[0]

	err := miniapp.VerifyInitData(initData, testBotToken, testOwnerID, time.Now())

	if err == nil || strings.Contains(err.Error(), hash) || strings.Contains(err.Error(), "sig_value-1") {
		t.Fatalf("err = %v", err)
	}
}
