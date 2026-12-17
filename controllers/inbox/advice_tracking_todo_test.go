package inbox_test

import (
	"net/http"
	"testing"

	domain "telebrain/domain/inbox"
)

// Feature: 追蹤 API
//
//	Scenario: 已轉待辦的建議改成追蹤、採用帶追蹤的提議都回 400 與說明，什麼都不改
//	  Given 一張已加入待辦、提議帶 kind track 的建議
//	  When 改分類成 track，再採用提議
//	  Then 兩次都是 400「這則已轉待辦，請在待辦裡處理」，分類與提議不變
//
// spectra-scenario: inbox-tracking / Switching an Advice with a todo is refused
// spectra-scenario: inbox-http-api / Advice with a todo cannot be tracked
// spectra-scenario: inbox-advice-thread / Adopting tracking for an Advice with a todo is refused
func Test_TrackingAnAdviceWithATodo_API(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)
	path := "/api/inbox/advice/" + itoa(id)
	if status, body := f.call(t, http.MethodPost, path+"/accept"); status != 200 {
		t.Fatalf("accept %d %v", status, body)
	}
	proposal := `{"kind":"track","summary":"等對方回覆"}`
	if ok, err := f.advice.SetProposal(t.Context(), id, &proposal, nil, f.now); err != nil || !ok {
		t.Fatalf("propose %v %v", ok, err)
	}

	switchStatus, switchBody := f.callWith(t, http.MethodPost, path+"/kind", `{"kind":"track"}`)
	adoptStatus, adoptBody := f.call(t, http.MethodPost, path+"/proposal/adopt")

	const message = "這則已轉待辦，請在待辦裡處理"
	batch, err := f.advice.Get(t.Context(), id)
	if switchStatus != 400 || switchBody["error"] != message || adoptStatus != 400 || adoptBody["error"] != message || err != nil || batch.ProposalJSON == nil || batch.TrackNextRemindAt != nil || domain.StoredKind(batch.ResultJSON) != domain.KindAction {
		t.Fatalf("switch %d %v, adopt %d %v, batch %+v %v", switchStatus, switchBody, adoptStatus, adoptBody, batch, err)
	}
}
