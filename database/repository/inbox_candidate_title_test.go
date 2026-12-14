package repository

import (
	"strings"
	"testing"
	"time"
)

// Feature: 收件匣候選的標題
//
//	Scenario: 標題在寫入前清理，壞標題不會讓摘要失敗（inbox-candidate-title: Classifier gives a title for tasks）
//	  Given 100 字且多行的標題、只有空白與控制字元的標題、正常標題
//	  When SaveDigest
//	  Then 成功；分別存成換行換空白後的前 40 字、無標題、原標題
//
// spectra-scenario: inbox-candidate-title / Task gets a title
// spectra-scenario: inbox-candidate-title / Bad title does not fail the digest
func Test_SaveDigest_Title_Table(t *testing.T) {
	long := "第一行\n第二行\r\n\t" + strings.Repeat("字", 100)
	tests := []struct {
		name  string
		title string
		want  *string
	}{
		{"plain", "確認明天會議改 3 點", ptrString("確認明天會議改 3 點")},
		{"long and multi-line", long, ptrString("第一行 第二行   " + strings.Repeat("字", 30))},
		{"cut ends in a space", strings.Repeat("字", 39) + " 尾", ptrString(strings.Repeat("字", 39))},
		{"blank", " \n\x00\t ", nil},
		{"control characters", "a\x00b\u2028c", ptrString("a b c")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, _, repository := candidateDatabase(t)
			found := newCandidate(1)
			found.Title = &test.title

			save(ctx, t, repository, time.Now(), found)

			stored, err := repository.FindByKey(ctx, found.ChatID, found.ThreadKey, found.MessageID)
			if err != nil {
				t.Fatal(err)
			}
			if (stored.Title == nil) != (test.want == nil) || (test.want != nil && *stored.Title != *test.want) {
				t.Fatalf("title %q, want %q", shown(stored.Title), shown(test.want))
			}
		})
	}
}

// Feature: 收件匣候選的標題
//
//	Scenario: 之後沒有標題的寫入不清掉已有的標題；由建議建立的候選也能帶標題（inbox-candidate-title: Classifier gives a title for tasks）
//	  Given 有標題的候選
//	  When 同一則再摘要一次但沒有標題，再有新標題
//	  Then 先保留舊標題，再換成新標題
func Test_SaveDigest_Title_KeptWithoutANewOne(t *testing.T) {
	ctx, _, repository := candidateDatabase(t)
	found := newCandidate(1)
	found.Title = ptrString("舊標題")
	ensured, err := repository.Ensure(ctx, found, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	found.Title = nil
	save(ctx, t, repository, time.Now(), found)
	kept, keptErr := repository.Get(ctx, ensured.ID)
	found.Title = ptrString("新標題")
	save(ctx, t, repository, time.Now(), found)
	replaced, replacedErr := repository.Get(ctx, ensured.ID)

	if keptErr != nil || replacedErr != nil || shown(ensured.Title) != "舊標題" || shown(kept.Title) != "舊標題" || shown(replaced.Title) != "新標題" {
		t.Fatalf("ensured %q, kept %q, replaced %q, %v %v", shown(ensured.Title), shown(kept.Title), shown(replaced.Title), keptErr, replacedErr)
	}
}

// shown is the title, or <nil> without one.
func shown(title *string) string {
	if title == nil {
		return "<nil>"
	}
	return *title
}

func ptrString(text string) *string { return &text }
