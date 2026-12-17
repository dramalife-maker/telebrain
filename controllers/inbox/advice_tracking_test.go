package inbox_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/controllers/handler"
	domain "telebrain/domain/inbox"
)

// nudgesFake answers a nudge draft per advice: the text, or the error.
type nudgesFake struct {
	drafts map[int64]string
	errs   map[int64]error
	calls  []int64
}

func (fake *nudgesFake) DraftNudge(_ context.Context, id int64) (string, error) {
	fake.calls = append(fake.calls, id)
	if err, found := fake.errs[id]; found {
		return "", err
	}
	return fake.drafts[id], nil
}

// withTracking serves the tracking and nudge routes over the real repository and the nudges.
func (f *fixture) withTracking(nudges *nudgesFake) {
	f.controller.WithTracking(command.NewSaveAdviceTracking(f.advice, func() time.Time { return f.now }), nudges)
	f.app.Post("/api/inbox/advice/:id/tracking", handler.EmptyHandler(f.controller.SaveTracking))
	f.app.Post("/api/inbox/advice/:id/nudge", handler.EmptyHandler(f.controller.Nudge))
}

// Feature: 追蹤 API
//
//	Scenario: 切成追蹤後列表帶 kind track 與追蹤、不計入 pending_count；修改追蹤回 200 與存下的追蹤
//	  Given 一張已送出的待辦建議，現在 2026-11-22 14:20
//	  When 切成 track、列出、存期限 2026-11-27 的追蹤、再存 due_date null 的追蹤
//	  Then 列表的 tracking 是預設的「對方／摘要」、since 為現在、due_date null、pending_count 0；第一次存回 {ok, tracking} 帶期限；第二次 due_date 為 null
//
// spectra-scenario: inbox-tracking / Owner sets a deadline
// spectra-scenario: inbox-tracking / Tracked Advice is not pending
func Test_SaveTracking_API(t *testing.T) {
	f := newFixture(t)
	f.withTracking(&nudgesFake{})
	id := f.sentAdvice(t)
	path := "/api/inbox/advice/" + itoa(id)

	status, body := f.callWith(t, http.MethodPost, path+"/kind", `{"kind":"track"}`)
	_, listing := f.call(t, http.MethodGet, "/api/inbox")
	saved, savedBody := f.callWith(t, http.MethodPost, path+"/tracking", `{"waiting_on":" 王小明 ","waiting_for":"報價單","due_date":"2026-11-27"}`)
	cleared, clearedBody := f.callWith(t, http.MethodPost, path+"/tracking", `{"waiting_on":"王小明","waiting_for":"報價單","due_date":null}`)

	advice, _ := listing["advice"].([]any)
	item, _ := advice[0].(map[string]any)
	listed, _ := item["tracking"].(map[string]any)
	if status != 200 || body["ok"] != true || listing["pending_count"] != float64(0) || item["kind"] != "track" || item["expired"] != false ||
		listed["waiting_on"] != "對方" || listed["waiting_for"] != "對方請確認範圍" || listed["due_date"] != nil || listed["since"] != "2026-11-22T14:20:00+08:00" {
		t.Fatalf("kind %d %v, listing %v", status, body, listing)
	}
	tracking, _ := savedBody["tracking"].(map[string]any)
	if saved != 200 || savedBody["ok"] != true || tracking["waiting_on"] != "王小明" || tracking["waiting_for"] != "報價單" || tracking["due_date"] != "2026-11-27" ||
		tracking["since"] != "2026-11-22T14:20:00+08:00" {
		t.Fatalf("save %d %v", saved, savedBody)
	}
	if again, _ := clearedBody["tracking"].(map[string]any); cleared != 200 || again["due_date"] != nil {
		t.Fatalf("clear %d %v", cleared, clearedBody)
	}
}

// Feature: 追蹤 API
//
//	Scenario: 修改追蹤的拒絕：超出長度與壞日期 400 並說明欄位；不在追蹤 400「這則建議不在追蹤中」；壞本文 400；不存在 404；都不改內容
//	  Given 一張追蹤中的建議與一張待辦建議
//	  When 送各種不能接受的修改
//	  Then 狀態碼與訊息依序；追蹤中的建議內容不變
func Test_SaveTracking_Refusals(t *testing.T) {
	f := newFixture(t)
	f.withTracking(&nudgesFake{})
	tracked, action := f.sentAdviceFrom(t, 7), f.sentAdviceFrom(t, 8)
	if status, body := f.callWith(t, http.MethodPost, "/api/inbox/advice/"+itoa(tracked)+"/kind", `{"kind":"track"}`); status != 200 {
		t.Fatalf("kind %d %v", status, body)
	}
	before, err := f.advice.Get(t.Context(), tracked)
	if err != nil {
		t.Fatal(err)
	}
	trackedPath, actionPath := "/api/inbox/advice/"+itoa(tracked)+"/tracking", "/api/inbox/advice/"+itoa(action)+"/tracking"
	refusals := []struct {
		path, body string
		status     int
		message    string
	}{
		{trackedPath, `{"waiting_on":"","waiting_for":"報價單"}`, 400, "等誰 必須是 1 到 40 字"},
		{trackedPath, `{"waiting_on":"王小明","waiting_for":"` + strings.Repeat("報", 101) + `"}`, 400, "等什麼 必須是 1 到 100 字"},
		{trackedPath, `{"waiting_on":"王小明","waiting_for":"報價單","due_date":"12/27"}`, 400, "期限 必須是 YYYY-MM-DD 或 null"},
		{trackedPath, `not json`, 400, "無效的請求內容"},
		{actionPath, `{"waiting_on":"王小明","waiting_for":"報價單"}`, 400, "這則建議不在追蹤中"},
		{"/api/inbox/advice/999/tracking", `{"waiting_on":"王小明","waiting_for":"報價單"}`, 404, "找不到建議"},
	}
	for _, refusal := range refusals {
		status, body := f.callWith(t, http.MethodPost, refusal.path, refusal.body)
		if status != refusal.status || body["error"] != refusal.message {
			t.Fatalf("%s %s: %d %v", refusal.path, refusal.body, status, body)
		}
	}
	after, err := f.advice.Get(t.Context(), tracked)
	if err != nil || *after.ResultJSON != *before.ResultJSON {
		t.Fatalf("result changed: %v\n%s\n%s", err, *before.ResultJSON, *after.ResultJSON)
	}
}

// Feature: 追蹤 API
//
//	Scenario: 擬催促訊息回草稿；沒通過檢查的回草稿與原因；不在追蹤 400；不存在 404；擬稿失敗 502
//	  Given 一個依建議回草稿、拒絕或錯誤的擬稿者
//	  When 對各建議 POST /nudge
//	  Then 草稿回 {ok, draft} 不帶 refusal；拒絕回 {ok, draft, refusal}；ErrAdviceInvalidState 400「這則建議不在追蹤中」；ErrAdviceNotFound 404「找不到建議」；其他錯誤 502「擬催促訊息失敗，請稍後再試」且不帶原因
//
// spectra-scenario: inbox-tracking / Draft with a link is not offered
func Test_Nudge_API(t *testing.T) {
	f := newFixture(t)
	nudges := &nudgesFake{
		drafts: map[int64]string{1: "（助理代問）請問報價單進度如何？"},
		errs: map[int64]error{
			2: domain.AutoDraftRefusal{Code: domain.AutoDraftLink, Draft: "（助理代問）報價單放在 https://files.example.com 了嗎？"},
			3: domain.ErrAdviceInvalidState,
			4: domain.ErrAdviceNotFound,
			5: errors.New("agent says secret"),
		},
	}
	f.withTracking(nudges)

	drafted, draftedBody := f.call(t, http.MethodPost, "/api/inbox/advice/1/nudge")
	refused, refusedBody := f.call(t, http.MethodPost, "/api/inbox/advice/2/nudge")
	notTracked, notTrackedBody := f.call(t, http.MethodPost, "/api/inbox/advice/3/nudge")
	missing, missingBody := f.call(t, http.MethodPost, "/api/inbox/advice/4/nudge")
	failed, failedBody := f.call(t, http.MethodPost, "/api/inbox/advice/5/nudge")

	if _, hasRefusal := draftedBody["refusal"]; drafted != 200 || draftedBody["ok"] != true || draftedBody["draft"] != "（助理代問）請問報價單進度如何？" || hasRefusal {
		t.Fatalf("drafted %d %v", drafted, draftedBody)
	}
	if refused != 200 || refusedBody["ok"] != true || refusedBody["draft"] != "（助理代問）報價單放在 https://files.example.com 了嗎？" || refusedBody["refusal"] != "催促草稿沒通過檢查：含網址或網域" {
		t.Fatalf("refused %d %v", refused, refusedBody)
	}
	if notTracked != 400 || notTrackedBody["error"] != "這則建議不在追蹤中" || missing != 404 || missingBody["error"] != "找不到建議" ||
		failed != 502 || failedBody["error"] != "擬催促訊息失敗，請稍後再試" {
		t.Fatalf("not tracked %d %v, missing %d %v, failed %d %v", notTracked, notTrackedBody, missing, missingBody, failed, failedBody)
	}
	if len(nudges.calls) != 5 {
		t.Fatalf("calls %v", nudges.calls)
	}
}
