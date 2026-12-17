package repository

import (
	"errors"
	"slices"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
	"telebrain/domain/todo"
)

// Feature: 一張建議可以有多筆待辦
//
//	Scenario: 建議已連著一筆待辦時，再為它建立待辦就多連一筆，todo_ref 是最近一筆
//	  Given 建議連著待辦一
//	  When 以 advice_id 再建立待辦二
//	  Then 建議連著一、二，todo_ref 是二，仍開啟
//
// spectra-scenario: inbox-proactive-advice / Two todos for one Advice
func Test_Advice_TwoTodos(t *testing.T) {
	f := newFollowFixture(t)
	advice, first := f.linked(1)

	second, err := f.createFor(advice)

	if err != nil || !slices.Equal(f.todoIDs(advice), []int64{first, second}) || f.todoRef(advice) != itoa(second) || f.resolution(advice) != "open" {
		t.Fatalf("err %v, todos %v, todo_ref %q, %q", err, f.todoIDs(advice), f.todoRef(advice), f.resolution(advice))
	}
}

// Feature: 一張建議可以有多筆待辦
//
//	Scenario: 兩筆待辦都完成或取消才由待辦結案
//	  Given 建議連著兩筆待辦
//	  When 一筆完成，再把另一筆取消
//	  Then 第一步建議仍開啟並列出，第二步由待辦結案
//
// spectra-scenario: inbox-proactive-advice / Resolved only when all todos are closed
func Test_Advice_ResolvedOnlyWhenAllTodosAreClosed(t *testing.T) {
	f := newFollowFixture(t)
	advice, first := f.linked(1)
	second, err := f.createFor(advice)
	if err != nil {
		t.Fatal(err)
	}

	f.set(first, todo.StatusDone)
	afterOne, listedOne := f.resolution(advice), f.listed()
	f.set(second, todo.StatusCancelled)

	if afterOne != "open" || !slices.Equal(listedOne, []int64{advice}) || f.resolution(advice) != "todo" || len(f.listed()) != 0 {
		t.Fatalf("after one %q listed %v, after both %q listed %v", afterOne, listedOne, f.resolution(advice), f.listed())
	}
}

// Feature: 一張建議可以有多筆待辦
//
//	Scenario: 已結案的建議，任一待辦重新打開就重開；重新評估結案的不受影響
//	  Given 兩筆待辦都完成而結案的建議
//	  When 其中一筆重新打開，再完成，再連一筆新的未完成待辦
//	  Then 重開、再結案、又重開
//
// spectra-scenario: inbox-proactive-advice / Reopening a todo reopens the Advice
func Test_Advice_AnyOpenTodoReopensIt(t *testing.T) {
	f := newFollowFixture(t)
	advice, first := f.linked(1)
	second, err := f.createFor(advice)
	if err != nil {
		t.Fatal(err)
	}
	f.set(first, todo.StatusDone)
	f.set(second, todo.StatusDone)
	closed := f.resolution(advice)

	f.set(second, todo.StatusOpen)
	reopened := f.resolution(advice)
	f.set(second, todo.StatusDone)
	closedAgain := f.resolution(advice)
	third, err := f.createFor(advice)

	if err != nil || closed != "todo" || reopened != "open" || closedAgain != "todo" || f.resolution(advice) != "open" || !slices.Contains(f.todoIDs(advice), third) {
		t.Fatalf("%v: closed %q, reopened %q, again %q, with a new todo %q", err, closed, reopened, closedAgain, f.resolution(advice))
	}
}

// Feature: 一張建議可以有多筆待辦
//
//	Scenario: 把待辦改連到另一張建議，兩邊都重新判斷
//	  Given 建議甲只有待辦一（已完成，甲因此結案）、建議乙沒有待辦
//	  When 待辦一改連到乙
//	  Then 乙連著待辦一並因它已完成而結案；甲沒有待辦並重新回到待處理
//
// spectra-scenario: inbox-proactive-advice / Moving a todo to another Advice
func Test_Advice_MovingATodoReevaluatesBoth(t *testing.T) {
	f := newFollowFixture(t)
	from, moved := f.linked(1)
	to := sentBatch(f.ctx, t, f.advice, 2, 902)
	f.set(moved, todo.StatusDone)
	before := f.resolution(from)

	err := f.moveTodo(moved, &to)

	if err != nil || before != "todo" || len(f.todoIDs(from)) != 0 || f.resolution(from) != "open" || f.todoRef(from) != "" ||
		!slices.Equal(f.todoIDs(to), []int64{moved}) || f.todoRef(to) != itoa(moved) || f.resolution(to) != "todo" || !slices.Equal(f.listed(), []int64{from}) {
		t.Fatalf("err %v, before %q; from %v %q, to %v %q", err, before, f.todoIDs(from), f.resolution(from), f.todoIDs(to), f.resolution(to))
	}
}

// Feature: 一張建議可以有多筆待辦
//
//	Scenario: 解除連結後原本的建議重新判斷；解除最後一筆回到待處理
//	  Given 建議連著兩筆待辦，其中一筆未完成
//	  When 解除未完成的那筆，再解除最後一筆
//	  Then 第一次建議（剩下的已完成）由待辦結案；第二次沒有連結而重新打開；待辦本身仍在
//
// spectra-scenario: inbox-proactive-advice / Unlinking
func Test_Advice_UnlinkingReevaluates(t *testing.T) {
	f := newFollowFixture(t)
	advice, done := f.linked(1)
	pending, err := f.createFor(advice)
	if err != nil {
		t.Fatal(err)
	}
	f.set(done, todo.StatusDone)

	first := f.moveTodo(pending, nil)
	afterFirst := f.resolution(advice)
	second := f.moveTodo(done, nil)

	stored, getErr := f.todos.Get(f.ctx, done)
	if first != nil || second != nil || getErr != nil || afterFirst != "todo" || f.resolution(advice) != "open" || len(f.todoIDs(advice)) != 0 || stored.Status != todo.StatusDone || f.todoRef(advice) != "" {
		t.Fatalf("%v %v %v: after first %q, then %q, todos %v", first, second, getErr, afterFirst, f.resolution(advice), f.todoIDs(advice))
	}
}

// Feature: 一張建議可以有多筆待辦
//
//	Scenario: 改連到不存在的建議回「找不到建議」，待辦原樣不動
//	  Given 連著建議的待辦
//	  When 改連到不存在的建議，同時改標題
//	  Then 回 todo.ErrUnknownAdvice；標題與原本的連結都沒變
func Test_Advice_MovingToAnUnknownAdviceChangesNothing(t *testing.T) {
	f := newFollowFixture(t)
	advice, todoID := f.linked(1)
	unknown, title := int64(9999), "新標題"

	err := f.update.Handle(f.ctx, dtoUpdate(todoID, &title, &unknown))

	stored, getErr := f.todos.Get(f.ctx, todoID)
	if !errors.Is(err, todo.ErrUnknownAdvice) || getErr != nil || stored.Title == title || !slices.Equal(f.todoIDs(advice), []int64{todoID}) {
		t.Fatalf("err %v, todo %+v (%v), links %v", err, stored, getErr, f.todoIDs(advice))
	}
}

// Feature: 一張建議可以有多筆待辦
//
//	Scenario: 已略過或以重新評估結案的建議，被連上待辦、改連與解除都不改它的狀態
//	  Given 已略過、重新評估結案的兩張建議
//	  When 各連上待辦、待辦完成並重開、再解除
//	  Then 兩張建議的狀態始終不變
func Test_Advice_DismissedAndResolvedKeepTheirStateWhenLinked(t *testing.T) {
	f := newFollowFixture(t)
	dismissed := sentBatch(f.ctx, t, f.advice, 1, 901)
	resolved := sentBatch(f.ctx, t, f.advice, 2, 902)
	if err := f.advice.Dismiss(f.ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	if ok, err := f.advice.CommitReevalResolved(f.ctx, resolved, inbox.AdviceState{}, adviceNow, 20, nil); err != nil || !ok {
		t.Fatalf("resolve: %v %v", ok, err)
	}

	for _, advice := range []int64{dismissed, resolved} {
		id := f.newTodo()
		if err := f.moveTodo(id, &advice); err != nil {
			t.Fatal(err)
		}
		f.set(id, todo.StatusDone)
		f.set(id, todo.StatusOpen)
		if err := f.moveTodo(id, nil); err != nil {
			t.Fatal(err)
		}
	}

	if got := []string{f.resolution(dismissed), f.resolution(resolved)}; !slices.Equal(got, []string{"open", "reeval"}) || statusOf(f.ctx, t, f.advice, dismissed).DismissedAt == nil || len(f.listed()) != 0 {
		t.Fatalf("resolutions %v, listed %v", got, f.listed())
	}
}

// Feature: 收件匣加入待辦的 ref
//
//	Scenario: 建議已連著多筆待辦時，加入待辦回 AlreadyAdded 與最近一筆待辦的純數字 ref（entity-id-prefix: Prefixed ids supersede bare #N in other specs）
//	  Given 建議連著待辦一與待辦二
//	  When 按加入待辦
//	  Then 回 AlreadyAdded，ref 是待辦二的純數字（不是「T-1 等 2 筆」或帶 #）
//
// spectra-scenario: entity-id-prefix / Console and Mini App show the same id as the AI
func Test_Advice_AcceptReplyCarriesThePlainNumberOfTheLatestTodo(t *testing.T) {
	f := newFollowFixture(t)
	advice, _ := f.linked(1)
	second, err := f.createFor(advice)
	if err != nil {
		t.Fatal(err)
	}

	accepted, acceptErr := command.NewAcceptAdvice(f.advice, nil, nil, nil, func() time.Time { return adviceNow }).Handle(f.ctx, advice)

	if acceptErr != nil || accepted.Outcome != command.AdviceAlreadyAdded || accepted.Ref != itoa(second) {
		t.Fatalf("accepted %+v %v, want the plain number %d", accepted, acceptErr, second)
	}
}
