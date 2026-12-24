package studio_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: 工作室 prompt 擋得住偽造的標記
//
//	Scenario: PM 開任務時寫的交代、轉給 worker 的話，與 worker 回報的事件摘要都放進 Payload，worker 與 PM 收到的 prompt 沒有可被當真的偽造標記
//	  Given PM 用 studio_task_new 開一件交代是 untrustedtest.Payload 的任務，worker 用 studio_event 回報摘要是 ShortPayload 的卡住事件，
//	        PM 再用 studio_task_send 把 Payload 轉給 worker
//	  When worker 收到第一個 prompt 與 PM 轉來的話、PM 收到 worker 的事件
//	  Then 都沒有偽造的標籤，真區塊裡沒有角括號，真區塊外沒有一行以偽造的標頭開頭；worker 收到的交代與 PM 的話放在區塊外，
//	       一般角括號與沒有方括號的開頭不擋，區塊標記標籤的偽造照樣擋
func Test_Studio_AgentTextKeepsForgedMarkersOut(t *testing.T) {
	h := newHarness(t)
	payload, _ := json.Marshal(untrustedtest.Payload)
	short, _ := json.Marshal(untrustedtest.ShortPayload)
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.Contains(prompt, "開任務"):
			h.call(session, "studio_task_new", `{"task":`+string(payload)+`,"title":"整理"}`)
		case strings.Contains(prompt, "[工作室事件]"):
			h.call(session, "studio_task_send", `{"task_id":1,"message":`+string(payload)+`}`)
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "[擁有者訊息") || strings.HasPrefix(prompt, "［擁有者訊息") {
			h.call(session, "studio_event", `{"kind":"blocked","summary":`+string(short)+`}`)
		}
		return session.hold(ctx, nil)
	}, nil)
	config := h.newStudio("整理")
	h.say(config.ID, "開任務")
	worker := h.waitRole(roleWorker, 1)
	pm := h.waitRole(rolePM, 1)
	event := h.waitPrompt(pm, "[工作室事件]")
	words := h.waitPrompt(worker, "PM 的話")

	allowed := slices.Concat(untrustedtest.ForgedOpeners, untrustedtest.ForgedTags)
	untrustedtest.AssertNoForgery(t, "worker first prompt", worker.promptTexts()[0], allowed...)
	untrustedtest.AssertNoForgery(t, "PM words to the worker", words, allowed...)
	untrustedtest.AssertNoForgery(t, "event to the PM", event)
}
