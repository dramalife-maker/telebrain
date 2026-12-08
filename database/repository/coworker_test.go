package repository

import (
	"errors"
	"testing"
	"time"

	"telebrain/domain/coworker"
)

// Feature: 同事群組轉問的儲存
//
//	Scenario: 每個群組最多 10 筆待處理；回答、退回、不用回只對待處理生效；以主場通知找得到；過期全刪
//	  Given 群組 -300 的轉問
//	  When 建 11 筆、處理其中幾筆、再建一筆、清理
//	  Then 第 11 筆被拒；處理後可再建；重複處理無效；清理後沒有舊列
func Test_CoworkerQuestions_Lifecycle(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	questions := NewCoworkerQuestionRepository(db)
	thread := int64(7)
	create := func(chatID int64) (int64, error) {
		return questions.Create(ctx, coworker.Question{ChatID: chatID, ThreadID: &thread, AskerName: "Paul", AskerMessageID: 5, Text: "要改嗎？"}, adviceNow)
	}
	var ids []int64
	for range coworker.MaxPendingPerChat {
		id, err := create(-300)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	_, full := create(-300)
	_, other := create(-400)
	same, sameErr := questions.HasPending(ctx, -400, "要改嗎？")
	unknown, _ := questions.HasPending(ctx, -400, "別的問題")
	if sameErr != nil || !same || unknown {
		t.Fatalf("pending %v %v %v", same, unknown, sameErr)
	}

	if err := questions.SetNotice(ctx, ids[0], 1001, 90); err != nil {
		t.Fatal(err)
	}
	found, findErr := questions.ByNotice(ctx, 1001, 90)
	_, missing := questions.ByNotice(ctx, 1001, 91)
	answered, _ := questions.Answer(ctx, ids[0], "改成 30 次", adviceNow)
	twice, _ := questions.Answer(ctx, ids[0], "再一次", adviceNow)
	dismissed, _ := questions.Dismiss(ctx, ids[1], adviceNow)
	late, _ := questions.Dismiss(ctx, ids[0], adviceNow)
	_, room := create(-300)
	reopenErr := questions.Reopen(ctx, ids[0])
	reopened, _ := questions.Get(ctx, ids[0])
	pruned, pruneErr := questions.Prune(ctx, adviceNow.Add(time.Second))

	if !errors.Is(full, coworker.ErrTooMany) || other != nil || findErr != nil || found.ID != ids[0] || found.Text != "要改嗎？" || *found.ThreadID != 7 ||
		!errors.Is(missing, coworker.ErrNotFound) || !answered || twice || !dismissed || late || room != nil {
		t.Fatalf("full %v other %v found %+v %v, answered %v %v dismissed %v %v room %v", full, other, found, findErr, answered, twice, dismissed, late, room)
	}
	if reopenErr != nil || reopened.Status != coworker.StatusPending || reopened.Answer != nil || pruneErr != nil || pruned != 12 {
		t.Fatalf("reopen %v %+v, pruned %d %v", reopenErr, reopened, pruned, pruneErr)
	}
}
