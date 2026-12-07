package inbox

import (
	"testing"
	"time"
)

var autoAskNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.FixedZone("+08", 8*3600))

// eligibleCase is an advice that is eligible in every respect: content 15 minutes old, one question, nobody acted.
func eligibleCase() AutoAskCase {
	result := `{"decision":"suggest","summary":"s","questions":["數量多少？"],"reply_draft":null}`
	sent := autoAskNow.Add(-15 * time.Minute)
	return AutoAskCase{
		FeatureOn: true, ChatAllowed: true, Now: autoAskNow,
		Facts: AutoAskFacts{Batch: AdviceBatch{ID: 215, Status: AdviceSent, ResultJSON: &result, SentAt: &sent}, ContentAt: sent},
	}
}

// Feature: 自動詢問的符合條件
//
//	Scenario: 每個條件的反例都不符合，全部符合時才符合
//	  Given 一張全部符合的建議，與逐項破壞一個條件的版本
//	  When 判斷
//	  Then 全部符合時回空字串；每個反例回對應的原因
//
// spectra-scenario: advice-auto-ask / Chat not allowed is never asked
// spectra-scenario: advice-auto-ask / Owner acted, so no automatic question
// spectra-scenario: advice-auto-ask / Advice added to todos is never auto-asked
// spectra-scenario: advice-auto-ask / Advice with a saved memory is never auto-asked
// spectra-scenario: advice-auto-ask / Too early
// spectra-scenario: advice-auto-ask / All questions answered, no automatic question
func Test_AutoAskVerdict_EachConditionKeepsAnAdviceOut(t *testing.T) {
	ref := "#58"
	fingerprintOf := func(c AutoAskCase) *string { text := ContentFingerprint(c.Facts.Batch.ResultJSON); return &text }
	at := func(c AutoAskCase, later time.Duration) *time.Time {
		value := c.Facts.ContentAt.Add(later)
		return &value
	}
	answered := func(questions, answers string) func(*AutoAskCase) {
		return func(c *AutoAskCase) {
			result := `{"decision":"suggest","summary":"s","questions":` + questions + `}`
			c.Facts.Batch.ResultJSON, c.Facts.Batch.AnswersJSON = &result, &answers
		}
	}
	tests := []struct {
		name   string
		mutate func(*AutoAskCase)
		want   string
	}{
		{"all conditions hold", func(*AutoAskCase) {}, ""},
		{"feature off", func(c *AutoAskCase) { c.FeatureOn = false }, AutoAskDisabled},
		{"chat not allowed", func(c *AutoAskCase) { c.ChatAllowed = false }, AutoAskChatNotListed},
		{"dismissed", func(c *AutoAskCase) { c.Facts.Batch.DismissedAt = at(*c, time.Minute) }, AutoAskNotOpen},
		{"resolved", func(c *AutoAskCase) { c.Facts.Batch.ResolvedAt = at(*c, time.Minute) }, AutoAskNotOpen},
		{"not delivered", func(c *AutoAskCase) { c.Facts.Batch.Status = AdviceReady }, AutoAskNotOpen},
		{"informational", func(c *AutoAskCase) {
			result := `{"decision":"suggest","summary":"s","questions":["q？"],"kind":"fyi"}`
			c.Facts.Batch.ResultJSON = &result
		}, AutoAskNotAction},
		{"no questions", func(c *AutoAskCase) {
			result := `{"decision":"suggest","summary":"s","questions":[]}`
			c.Facts.Batch.ResultJSON = &result
		}, AutoAskNoQuestions},
		{"blank question only", func(c *AutoAskCase) {
			result := `{"decision":"suggest","summary":"s","questions":["  "]}`
			c.Facts.Batch.ResultJSON = &result
		}, AutoAskNoQuestions},
		{"every question answered", answered(`["數量多少？","交期呢？"]`, `{"0":"兩百","1":"週五"}`), AutoAskNoQuestions},
		{"one of two questions answered", answered(`["數量多少？","交期呢？"]`, `{"0":"兩百"}`), ""},
		{"a blank answer is not an answer", answered(`["數量多少？"]`, `{"0":"  "}`), ""},
		{"the only unanswered question is blank", answered(`["數量多少？","  "]`, `{"0":"兩百"}`), AutoAskNoQuestions},
		{"unreadable answers answer nothing", answered(`["數量多少？"]`, `not json`), ""},
		{"added to todos", func(c *AutoAskCase) { c.Facts.Batch.TodoRef = &ref }, AutoAskHasTodo},
		{"added to todos and re-evaluated later", func(c *AutoAskCase) {
			c.Facts.Batch.TodoRef = &ref
			c.Facts.ContentAt = c.Now.Add(-15 * time.Minute)
		}, AutoAskHasTodo},
		{"memory saved", func(c *AutoAskCase) { c.Facts.HasMemory = true }, AutoAskHasMemory},
		{"three asked already", func(c *AutoAskCase) { c.Facts.AutoSent = 3 }, AutoAskEnough},
		{"two asked so far", func(c *AutoAskCase) { c.Facts.AutoSent = 2 }, ""},
		{"assistant prefix among the inputs", func(c *AutoAskCase) { c.AssistantLoop = true }, AutoAskBotLoop},
		{"content attempted already", func(c *AutoAskCase) { c.Facts.Batch.AutoAskFingerprint = fingerprintOf(*c) }, AutoAskAttempted},
		{"another content was attempted", func(c *AutoAskCase) { other := "old"; c.Facts.Batch.AutoAskFingerprint = &other }, ""},
		{"nine minutes old", func(c *AutoAskCase) { c.Facts.ContentAt = c.Now.Add(-9 * time.Minute) }, AutoAskTooEarly},
		{"exactly ten minutes old", func(c *AutoAskCase) { c.Facts.ContentAt = c.Now.Add(-10 * time.Minute) }, AutoAskTooEarly},
		{"eleven minutes old", func(c *AutoAskCase) { c.Facts.ContentAt = c.Now.Add(-11 * time.Minute) }, ""},
		{"owner acted after the content", func(c *AutoAskCase) { c.Facts.OwnerActedAt = at(*c, 10*time.Minute) }, AutoAskOwnerActed},
		{"owner acted before the content", func(c *AutoAskCase) { c.Facts.OwnerActedAt = at(*c, -time.Minute) }, ""},
		{"owner spoke in the chat after the content", func(c *AutoAskCase) { c.OwnerSpokeAt = at(*c, 5*time.Minute) }, AutoAskOwnerSpoke},
		{"owner spoke in the chat before the content", func(c *AutoAskCase) { c.OwnerSpokeAt = at(*c, -time.Minute) }, ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			c := eligibleCase()
			testCase.mutate(&c)

			if got := AutoAskVerdict(c); got != testCase.want {
				t.Fatalf("verdict %q, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: 自動詢問的上限
//
//	Scenario: 每天 50、每聊天每小時 6、間隔 60 秒；沒到上限時為空
//	  Given 各種計數與最後一筆的時間
//	  When 判斷
//	  Then 到了其中一個上限回該上限，都沒到回空
//
// spectra-scenario: advice-auto-ask / Daily limit stops sending
func Test_AutoAskLimitReached_Table(t *testing.T) {
	recent, older := autoAskNow.Add(-59*time.Second), autoAskNow.Add(-61*time.Second)
	tests := []struct {
		name          string
		today, inChat int
		last          *time.Time
		want          string
	}{
		{"nothing sent", 0, 0, nil, ""},
		{"49 today", 49, 0, &older, ""},
		{"50 today", 50, 0, &older, "day"},
		{"5 in the chat", 10, 5, &older, ""},
		{"6 in the chat", 10, 6, &older, "chat_hour"},
		{"last one 59 seconds ago", 1, 1, &recent, "gap"},
		{"last one 61 seconds ago", 1, 1, &older, ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := AutoAskLimitReached(autoAskNow, testCase.today, testCase.inChat, testCase.last); got != testCase.want {
				t.Fatalf("limit %q, want %q", got, testCase.want)
			}
		})
	}
}
