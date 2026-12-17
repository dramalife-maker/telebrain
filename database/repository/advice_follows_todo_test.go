package repository

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"telebrain/application/todo/command"
	"telebrain/application/todo/dto"
	"telebrain/domain/event"
	"telebrain/domain/inbox"
	"telebrain/domain/todo"

	"gorm.io/gorm"
)

type silentPublisher struct{}

func (silentPublisher) Publish(event.Topic) {}

type followFixture struct {
	t      *testing.T
	ctx    context.Context
	db     *gorm.DB
	advice *InboxAdviceRepository
	todos  *TodoRepository
	status *command.SetTodoStatus
	update *command.UpdateTodo
	create *command.CreateTodo
}

func newFollowFixture(t *testing.T) *followFixture {
	t.Helper()
	ctx, db, advice := adviceDatabase(t)
	todos := NewTodoRepository(db)
	now := func() time.Time { return adviceNow }
	return &followFixture{
		t: t, ctx: ctx, db: db, advice: advice, todos: todos,
		status: command.NewSetTodoStatus(todos, silentPublisher{}, now),
		update: command.NewUpdateTodo(todos, silentPublisher{}, now),
		create: command.NewCreateTodo(todos, silentPublisher{}, now),
	}
}

func (f *followFixture) newTodo() int64 {
	f.t.Helper()
	id, err := f.todos.Create(f.ctx, todo.Draft{Title: "回覆交期", At: adviceNow})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

// linked is a sent advice whose todo is a new open todo.
func (f *followFixture) linked(message int64) (advice, todoID int64) {
	f.t.Helper()
	advice, todoID = sentBatch(f.ctx, f.t, f.advice, message, 900+message), f.newTodo()
	f.link(advice, todoID)
	return advice, todoID
}

func (f *followFixture) link(advice, todoID int64) {
	f.t.Helper()
	if written, err := f.advice.SetTodoRef(f.ctx, advice, strconv.FormatInt(todoID, 10), "", adviceNow); err != nil || !written {
		f.t.Fatalf("link: %v %v", written, err)
	}
}

func (f *followFixture) set(todoID int64, status string) {
	f.t.Helper()
	if _, err := f.status.Handle(f.ctx, todoID, status); err != nil {
		f.t.Fatal(err)
	}
}

// resolution is "open", or what resolved the advice.
func (f *followFixture) resolution(advice int64) string {
	f.t.Helper()
	var text string
	if err := f.db.WithContext(f.ctx).Raw(`SELECT CASE WHEN resolved_at IS NULL AND resolved_by IS NULL THEN 'open'
		WHEN resolved_at IS NOT NULL THEN ifnull(resolved_by, 'unnamed') ELSE 'half' END FROM inbox_advice_batches WHERE id = ?`, advice).Scan(&text).Error; err != nil {
		f.t.Fatal(err)
	}
	return text
}

func (f *followFixture) listed() []int64 {
	f.t.Helper()
	active, err := f.advice.ListActive(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	ids := make([]int64, 0, len(active))
	for _, batch := range active {
		ids = append(ids, batch.ID)
	}
	slices.Sort(ids)
	return ids
}

// Feature: 建議跟著待辦
//
//	Scenario: 待辦完成或取消時建議解決，重開時恢復；兩個結束狀態之間切換與只改標題不動建議（inbox-http-api: Advice follows its todo）
//	  Given 連到待辦的開啟中建議
//	  When 待辦完成、改成取消、改標題、重開
//	  Then 依序為由待辦解決且不再列出、維持、維持、恢復開啟並列出
//
// spectra-scenario: inbox-http-api / Todo done resolves the advice
// spectra-scenario: inbox-http-api / Reopening the todo reopens the advice
func Test_Advice_FollowsItsTodo(t *testing.T) {
	for _, closing := range []string{todo.StatusDone, todo.StatusCancelled} {
		t.Run(closing, func(t *testing.T) {
			f := newFollowFixture(t)
			advice, todoID := f.linked(1)
			other, _ := f.linked(2)

			f.set(todoID, closing)
			closed, listedClosed := f.resolution(advice), f.listed()
			f.set(todoID, todo.StatusCancelled)
			f.set(todoID, todo.StatusDone)
			title := "改個標題"
			if err := f.update.Handle(f.ctx, dto.UpdateTodoInput{ID: todoID, Title: &title}); err != nil {
				t.Fatal(err)
			}
			between := f.resolution(advice)
			f.set(todoID, todo.StatusDoing)

			if closed != "todo" || !slices.Equal(listedClosed, []int64{other}) || between != "todo" {
				t.Fatalf("closed %q listed %v, between %q", closed, listedClosed, between)
			}
			if got := f.resolution(advice); got != "open" || !slices.Equal(f.listed(), []int64{advice, other}) || f.resolution(other) != "open" {
				t.Fatalf("reopened %q, listed %v", got, f.listed())
			}
		})
	}
}

// Feature: 建議跟著待辦
//
//	Scenario: 部分更新（PATCH）改狀態同樣讓建議跟著走（inbox-http-api: Advice follows its todo）
//	  Given 連到待辦的開啟中建議
//	  When 以 UpdateTodo 改成 done 再改回 open
//	  Then 先解決、後恢復
func Test_Advice_FollowsAPartialUpdate(t *testing.T) {
	f := newFollowFixture(t)
	advice, todoID := f.linked(1)
	done, open := todo.StatusDone, todo.StatusOpen

	if err := f.update.Handle(f.ctx, dto.UpdateTodoInput{ID: todoID, Status: &done}); err != nil {
		t.Fatal(err)
	}
	closed := f.resolution(advice)
	if err := f.update.Handle(f.ctx, dto.UpdateTodoInput{ID: todoID, Status: &open}); err != nil {
		t.Fatal(err)
	}

	if closed != "todo" || f.resolution(advice) != "open" {
		t.Fatalf("closed %q, reopened %q", closed, f.resolution(advice))
	}
}

// Feature: 建議跟著待辦
//
//	Scenario: 重新評估解決的建議不因待辦重開而恢復；已略過的建議不受待辦影響（inbox-http-api: Advice follows its todo）
//	  Given 一則被重新評估解決、一則被群組重新評估解決、一則已略過的建議，都連到待辦
//	  When 待辦完成再重開
//	  Then 前兩則維持 reeval；略過的沒有解決紀錄
//
// spectra-scenario: inbox-http-api / Re-evaluation resolution stays
func Test_Advice_ReevaluationAndDismissalStay(t *testing.T) {
	f := newFollowFixture(t)
	single, singleTodo := f.linked(1)
	grouped, groupedTodo := f.linked(2)
	dismissed, dismissedTodo := f.linked(3)
	if ok, err := f.advice.CommitReevalResolved(f.ctx, single, inbox.AdviceState{}, adviceNow, 20, nil); err != nil || !ok {
		t.Fatalf("resolve: %v %v", ok, err)
	}
	if _, ok, err := f.advice.CommitGroupReeval(f.ctx, inbox.GroupCommit{MemberIDs: []int64{grouped}, Watermark: 20, Resolutions: []int64{grouped}, ResolvedAt: adviceNow}, adviceNow); err != nil || !ok {
		t.Fatalf("resolve the group: %v %v", ok, err)
	}
	if err := f.advice.Dismiss(f.ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}

	for _, todoID := range []int64{singleTodo, groupedTodo, dismissedTodo} {
		f.set(todoID, todo.StatusDone)
		f.set(todoID, todo.StatusOpen)
	}

	got := []string{f.resolution(single), f.resolution(grouped), f.resolution(dismissed)}
	if !slices.Equal(got, []string{"reeval", "reeval", "open"}) || len(f.listed()) != 0 {
		t.Fatalf("resolutions %v, listed %v", got, f.listed())
	}
}

// Feature: 建議跟著待辦
//
//	Scenario: 連到已經完成或取消的待辦時當下解決（inbox-http-api: Advice follows its todo）
//	  Given 已完成與已取消的待辦
//	  When 開啟中的建議連到它們
//	  Then 建議由待辦解決
func Test_Advice_LinkedToAClosedTodoIsResolved(t *testing.T) {
	for _, closing := range []string{todo.StatusDone, todo.StatusCancelled} {
		t.Run(closing, func(t *testing.T) {
			f := newFollowFixture(t)
			advice, todoID := sentBatch(f.ctx, t, f.advice, 1, 901), f.newTodo()
			f.set(todoID, closing)

			f.link(advice, todoID)

			if got := f.resolution(advice); got != "todo" {
				t.Fatalf("resolution %q", got)
			}
		})
	}
}

// Feature: 建議跟著待辦
//
//	Scenario: 建議寫不進去時待辦的狀態變更一併回滾（inbox-http-api: Advice follows its todo）
//	  Given 建議資料表拒絕更新
//	  When 待辦改成完成
//	  Then 回錯誤，待辦仍是 open、建議仍開啟
func Test_Advice_FailedSyncRollsTheTodoBack(t *testing.T) {
	f := newFollowFixture(t)
	advice, todoID := f.linked(1)
	if err := f.db.WithContext(f.ctx).Exec(`CREATE TRIGGER refuse_advice BEFORE UPDATE ON inbox_advice_batches BEGIN SELECT RAISE(ABORT, 'refused'); END`).Error; err != nil {
		t.Fatal(err)
	}

	_, err := f.status.Handle(f.ctx, todoID, todo.StatusDone)

	stored, getErr := f.todos.Get(f.ctx, todoID)
	if err == nil || getErr != nil || stored.Status != todo.StatusOpen || f.resolution(advice) != "open" {
		t.Fatalf("err %v, todo %+v (%v), advice %q", err, stored, getErr, f.resolution(advice))
	}
}

// Feature: 建議跟著待辦
//
//	Scenario: 解決後的建議不再重新評估，同來源的新訊息成為新建議（inbox-http-api: Advice follows its todo）
//	  Given 由待辦解決的建議
//	  When 列出要重新評估的建議，並以同來源的新訊息建立批次
//	  Then 清單不含它；新批次建立成功且不是它
//
// spectra-scenario: inbox-http-api / New message after resolution becomes a new advice
func Test_Advice_ResolvedByTodoIsNotReevaluated(t *testing.T) {
	f := newFollowFixture(t)
	advice, todoID := f.linked(1)
	if ok, err := f.advice.CommitReevalSeparate(f.ctx, advice, inbox.AdviceState{}, 10, adviceNow); err != nil || !ok {
		t.Fatalf("watermark: %v %v", ok, err)
	}
	f.set(todoID, todo.StatusDone)

	open, err := f.advice.ListOpenSent(f.ctx)
	group, groupErr := f.advice.ListTopicGroup(f.ctx, -100, "42", adviceNow)
	created, isNew, createErr := f.advice.CreateBatch(f.ctx, newBatch(11), adviceNow)

	if err != nil || groupErr != nil || createErr != nil || len(open) != 0 || len(group) != 0 || !isNew || created == advice {
		t.Fatalf("open %v (%v), group %v (%v), new batch %d %v (%v)", open, err, group, groupErr, created, isNew, createErr)
	}
}

// createFor is a todo made the way mytodo_add makes one with an advice_id.
func (f *followFixture) createFor(advice int64) (int64, error) {
	return f.create.Handle(f.ctx, dto.CreateTodoInput{Title: "回覆交期", Source: dto.Source{AdviceID: &advice}})
}

func (f *followFixture) todoRef(advice int64) string {
	f.t.Helper()
	batch := statusOf(f.ctx, f.t, f.advice, advice)
	if batch.TodoRef == nil {
		return ""
	}
	return *batch.TodoRef
}

// todoIDs are the todos the advice is linked to, ascending.
func (f *followFixture) todoIDs(advice int64) []int64 {
	f.t.Helper()
	return statusOf(f.ctx, f.t, f.advice, advice).TodoIDs
}

// moveTodo sets the advice of the todo the way mytodo_update does: a nil advice unlinks it.
func (f *followFixture) moveTodo(todoID int64, advice *int64) error {
	return f.update.Handle(f.ctx, dto.UpdateTodoInput{ID: todoID, Advice: todo.OptionalInt64{Set: true, Value: advice}})
}

// Feature: 建議跟著待辦
//
//	Scenario: 助理帶 advice_id 建的待辦連到開啟中、還沒有待辦的建議，之後照樣跟著走（inbox-http-api: Advice follows its todo）
//	  Given 開啟中、沒有 todo_ref 的建議
//	  When 以 advice_id 建立待辦，再把它完成
//	  Then 建議的 todo_ref 是新待辦編號，完成後由待辦解決
//
// spectra-scenario: inbox-http-api / Todo created by the assistant links the advice
func Test_Advice_LinkedByATodoCreatedForIt(t *testing.T) {
	f := newFollowFixture(t)
	advice := sentBatch(f.ctx, t, f.advice, 1, 901)

	todoID, err := f.createFor(advice)
	linked := f.todoRef(advice)
	f.set(todoID, todo.StatusDone)

	if err != nil || linked != strconv.FormatInt(todoID, 10) || f.resolution(advice) != "todo" {
		t.Fatalf("todo %d (%v), todo_ref %q, resolution %q", todoID, err, linked, f.resolution(advice))
	}
}

// Feature: 建議跟著待辦
//
//	Scenario: 助理帶 advice_id 建的待辦照樣連上已有待辦、已解決、已略過的建議，但不改它們的狀態（inbox-http-api: Advice follows its todo）
//	  Given 已有待辦、已被重新評估解決、已略過的建議
//	  When 各以 advice_id 建立待辦
//	  Then 三張都連上新待辦；已有待辦的建議仍開啟，已解決與已略過的狀態不變
//
// spectra-scenario: inbox-http-api / Todo created by the assistant links the advice
func Test_Advice_ACreatedTodoLinksWithoutChangingState(t *testing.T) {
	f := newFollowFixture(t)
	taken, first := f.linked(1)
	resolved := sentBatch(f.ctx, t, f.advice, 2, 902)
	dismissed := sentBatch(f.ctx, t, f.advice, 3, 903)
	if ok, err := f.advice.CommitReevalResolved(f.ctx, resolved, inbox.AdviceState{}, adviceNow, 20, nil); err != nil || !ok {
		t.Fatalf("resolve: %v %v", ok, err)
	}
	if err := f.advice.Dismiss(f.ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}

	var created []int64
	for _, advice := range []int64{taken, resolved, dismissed} {
		id, err := f.createFor(advice)
		if err != nil {
			t.Fatalf("todo for advice %d: %v", advice, err)
		}
		created = append(created, id)
	}

	if got := f.todoIDs(taken); !slices.Equal(got, []int64{first, created[0]}) {
		t.Fatalf("taken is linked to %v", got)
	}
	if !slices.Equal(f.todoIDs(resolved), created[1:2]) || !slices.Equal(f.todoIDs(dismissed), created[2:3]) {
		t.Fatalf("resolved %v, dismissed %v", f.todoIDs(resolved), f.todoIDs(dismissed))
	}
	got := []string{f.resolution(taken), f.resolution(resolved), f.resolution(dismissed)}
	if !slices.Equal(got, []string{"open", "reeval", "open"}) || statusOf(f.ctx, t, f.advice, dismissed).DismissedAt == nil || !slices.Equal(f.listed(), []int64{taken}) {
		t.Fatalf("resolutions %v, listed %v", got, f.listed())
	}
}

// Feature: 建議跟著待辦
//
//	Scenario: 建議寫不進去時待辦也不建立（inbox-http-api: Advice follows its todo）
//	  Given 建議資料表拒絕更新
//	  When 以 advice_id 建立待辦
//	  Then 回錯誤，沒有任何待辦
func Test_Advice_FailedLinkCreatesNoTodo(t *testing.T) {
	f := newFollowFixture(t)
	advice := sentBatch(f.ctx, t, f.advice, 1, 901)
	if err := f.db.WithContext(f.ctx).Exec(`CREATE TRIGGER refuse_advice BEFORE UPDATE ON inbox_advice_batches BEGIN SELECT RAISE(ABORT, 'refused'); END`).Error; err != nil {
		t.Fatal(err)
	}

	_, err := f.createFor(advice)

	todos, listErr := f.todos.ListByStatus(f.ctx, "", 10)
	if err == nil || listErr != nil || len(todos) != 0 {
		t.Fatalf("err %v, todos %v (%v)", err, todos, listErr)
	}
}
