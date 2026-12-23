// Package inbox serves the inbox listing and the candidate actions of the console.
package inbox

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/application/inbox/query"
	"telebrain/controllers/handler"
	domain "telebrain/domain/inbox"
	"telebrain/domain/memory"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

// Texts of the failed answers.
const (
	textNotRunning       = "收件匣未在執行中"
	textNotFound         = "找不到候選"
	textAlreadyProcessed = "這則已處理過"
	textProcessing       = "處理中"
	textTimedOut         = "逾時"
	textNotDismissed     = "只有已略過的候選可以復原"
	textAdviceNotFound   = "找不到建議"
	textAdviceState      = "狀態不符"
	textNoSource         = "沒有可加入的來源訊息"
	textSourceMissing    = "找不到來源訊息"
	textImageNotFound    = "找不到圖片"
	textImageUnreadable  = "無法讀取圖片"
)

// DefaultAcceptTimeout is how long an accept waits for the todo destination.
const DefaultAcceptTimeout = 120 * time.Second

// sqliteLayout is how the console reads a time: UTC without an offset.
const sqliteLayout = "2006-01-02 15:04:05"

// Controller handles GET /api/inbox, /api/inbox/{candidates,advice}/{id}/{accept,dismiss,restore} and the advice routes.
type Controller struct {
	list          *query.ListInbox
	add           *command.AddCandidate
	dismiss       *command.DismissCandidate
	restore       *command.RestoreCandidate
	acceptAdvice  *command.AcceptAdvice
	dismissAdvice *command.DismissAdvice
	restoreAdvice *command.RestoreAdvice
	thread        *command.GetAdviceThread
	send          *command.SendAdviceMessage
	adopt         *command.AdoptAdviceDraft
	discard       *command.DiscardAdviceProposal
	reset         *command.ResetAdviceSession
	photos        *query.AdvicePhotos
	saveMemo      *command.SaveAdviceMemo
	setKind       *command.SetAdviceKind
	related       *query.RelatedAdvice
	sendAs        *command.SendAdviceOutbound
	saveTracking  *command.SaveAdviceTracking
	nudges        NudgeDrafter
	runtime       runtimedomain.StatusProvider
	// AcceptTimeout bounds an accept; zero is DefaultAcceptTimeout.
	AcceptTimeout time.Duration
}

// NewController creates the controller.
func NewController(
	list *query.ListInbox,
	add *command.AddCandidate, dismiss *command.DismissCandidate, restore *command.RestoreCandidate,
	acceptAdvice *command.AcceptAdvice, dismissAdvice *command.DismissAdvice, restoreAdvice *command.RestoreAdvice,
	thread *command.GetAdviceThread, send *command.SendAdviceMessage, adopt *command.AdoptAdviceDraft, discard *command.DiscardAdviceProposal,
	reset *command.ResetAdviceSession, photos *query.AdvicePhotos, saveMemo *command.SaveAdviceMemo, setKind *command.SetAdviceKind, related *query.RelatedAdvice, runtime runtimedomain.StatusProvider,
) *Controller {
	return &Controller{
		list: list, add: add, dismiss: dismiss, restore: restore,
		acceptAdvice: acceptAdvice, dismissAdvice: dismissAdvice, restoreAdvice: restoreAdvice,
		thread: thread, send: send, adopt: adopt, discard: discard, reset: reset, photos: photos, saveMemo: saveMemo, setKind: setKind, related: related, runtime: runtime,
	}
}

// AdviceResponse is one delivered advice of the listing.
type AdviceResponse struct {
	ID          int64   `json:"id"`
	ChatTitle   string  `json:"chat_title"`
	ThreadTitle *string `json:"thread_title"`
	// Title is the displayed title: the title of the advice, or its summary when it has none.
	Title      string   `json:"title"`
	Summary    string   `json:"summary"`
	Facts      []string `json:"facts"`
	NextStep   string   `json:"next_step"`
	Questions  []string `json:"questions"`
	ReplyDraft *string  `json:"reply_draft"`
	SentAt     *string  `json:"sent_at"`
	// TodoRef is the latest linked todo, null without one; TodoIDs are all of them, ascending.
	TodoRef *string `json:"todo_ref"`
	TodoIDs []int64 `json:"todo_ids"`
	Expired bool    `json:"expired"`
	// Kind is action, fyi or track; Memo is null when the advice proposes none; MemoTag is the tag a memo of the advice takes
	// when it has none.
	Kind    domain.AdviceKind  `json:"kind"`
	Memo    *domain.AdviceMemo `json:"memo"`
	MemoTag string             `json:"memo_tag"`
	// Memories are the long-term memories saved from the advice.
	Memories []SavedMemoryResponse `json:"memories"`
	// Tracking is what a tracked advice waits for, null for another kind.
	Tracking *TrackingResponse `json:"tracking"`
	// AutoAskCount is how many automatic questions were sent for the advice.
	AutoAskCount int `json:"auto_ask_count"`
	// AwaitingOwner is true while the other party has replied to automatic sends and the owner has not acted since.
	AwaitingOwner bool `json:"awaiting_owner"`
}

// SavedMemoryResponse names a memory saved from an advice.
type SavedMemoryResponse struct {
	ID           int64  `json:"id"`
	DisplayTitle string `json:"display_title"`
}

func adviceResponse(listed query.ListedAdvice) AdviceResponse {
	chatTitle := fmt.Sprintf("Chat %d", listed.SourceChatID)
	if listed.SourceChatTitle != nil {
		chatTitle = *listed.SourceChatTitle
	}
	memories := make([]SavedMemoryResponse, 0, len(listed.Memories))
	for _, saved := range listed.Memories {
		memories = append(memories, SavedMemoryResponse{ID: saved.ID, DisplayTitle: saved.DisplayTitle()})
	}
	return AdviceResponse{
		ID: listed.ID, ChatTitle: chatTitle, ThreadTitle: listed.SourceThreadTitle, Title: listed.Suggestion.Heading(), Summary: listed.Suggestion.Summary,
		Facts: nonNil(listed.Suggestion.Facts), NextStep: listed.Suggestion.NextStep, Questions: nonNil(listed.Suggestion.Questions),
		ReplyDraft: listed.Suggestion.ReplyDraft, SentAt: optionalUTC(listed.SentAt), TodoRef: latestTodoRef(listed.TodoIDs), TodoIDs: nonNilIDs(listed.TodoIDs), Expired: listed.Expired,
		Kind: cmp.Or(listed.Suggestion.Kind, domain.KindAction), Memo: listed.Suggestion.Memo, MemoTag: listed.MemoTag(), Memories: memories, AutoAskCount: listed.AutoAsked, AwaitingOwner: listed.Waiting,
		Tracking: listedTracking(listed.Suggestion),
	}
}

// listedTracking is the tracking of a tracked suggestion, nil for another kind.
func listedTracking(suggestion domain.AdviceAnalysisResult) *TrackingResponse {
	if suggestion.Kind != domain.KindTrack {
		return nil
	}
	return trackingResponse(suggestion.Tracking)
}

// latestTodoRef is the newest linked todo as text, nil without one.
func latestTodoRef(ids []int64) *string {
	if len(ids) == 0 {
		return nil
	}
	ref := strconv.FormatInt(ids[len(ids)-1], 10)
	return &ref
}

func nonNilIDs(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

func nonNil(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

// CandidateResponse is one pending candidate of the listing.
type CandidateResponse struct {
	ID          int64   `json:"id"`
	ChatID      int64   `json:"chat_id"`
	ThreadID    *string `json:"thread_id"`
	MessageID   int64   `json:"message_id"`
	Label       string  `json:"label"`
	ChatTitle   *string `json:"chat_title"`
	ThreadTitle *string `json:"thread_title"`
	MessageDate *string `json:"message_date"`
	Text        string  `json:"text"`
	CreatedAt   string  `json:"created_at"`
	Expired     bool    `json:"expired"`
}

func utcText(at time.Time) string { return at.UTC().Format(sqliteLayout) }

func optionalUTC(at *time.Time) *string {
	if at == nil {
		return nil
	}
	text := utcText(*at)
	return &text
}

// List is the inbox panel's listing, or {ok: true, enabled: false} while the inbox is not running or configured.
func (controller *Controller) List(req *handler.EmptyRequest) (any, error) {
	disabled := func() (any, error) { return fiber.Map{"ok": true, "enabled": false}, nil }
	if controller.runtime.Snapshot().Mode != entity.ModeRunning {
		return disabled()
	}
	listing, err := controller.list.Handle(req.Ctx.Context())
	if err != nil {
		return nil, err
	}
	if !listing.Enabled {
		return disabled()
	}
	candidates := make([]CandidateResponse, 0, len(listing.Candidates))
	for _, candidate := range listing.Candidates {
		item := CandidateResponse{
			ID: candidate.ID, ChatID: candidate.ChatID, ThreadID: candidate.Thread(), MessageID: candidate.MessageID, Label: candidate.Label,
			ChatTitle: candidate.ChatTitle, ThreadTitle: candidate.ThreadTitle, Text: candidate.Text, CreatedAt: utcText(candidate.CreatedAt), Expired: candidate.Expired,
		}
		if candidate.MessageDate != nil {
			date := candidate.MessageDate.Format(time.RFC3339)
			item.MessageDate = &date
		}
		candidates = append(candidates, item)
	}
	advice := make([]AdviceResponse, 0, len(listing.Advice))
	for _, listed := range listing.Advice {
		advice = append(advice, adviceResponse(listed))
	}
	return struct {
		OK           bool                `json:"ok"`
		LastDigestAt *string             `json:"last_digest_at"`
		NextDigestAt *string             `json:"next_digest_at"`
		PendingCount int                 `json:"pending_count"`
		Candidates   []CandidateResponse `json:"candidates"`
		Advice       []AdviceResponse    `json:"advice"`
	}{true, optionalUTC(listing.LastDigestAt), optionalUTC(listing.NextDigestAt), listing.PendingCount, candidates, advice}, nil
}

func refuse(ctx fiber.Ctx, status int, message string) error {
	return ctx.Status(status).JSON(fiber.Map{"ok": false, "error": message})
}

// ready answers 503 and reports false while the inbox is not running or not configured.
func (controller *Controller) ready(ctx fiber.Ctx) (bool, error) {
	if controller.runtime.Snapshot().Mode != entity.ModeRunning {
		return false, refuse(ctx, fiber.StatusServiceUnavailable, textNotRunning)
	}
	enabled, err := controller.list.Enabled(ctx.Context())
	if err != nil {
		return false, refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
	if !enabled {
		return false, refuse(ctx, fiber.StatusServiceUnavailable, textNotRunning)
	}
	return true, nil
}

func candidateID(ctx fiber.Ctx) (int64, bool) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	return id, err == nil
}

// Accept adds a candidate to the todos; it waits at most AcceptTimeout for the destination, which keeps working.
func (controller *Controller) Accept(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textNotFound)
	}
	type outcome struct {
		reference string
		err       error
	}
	finished := make(chan outcome, 1)
	background := context.WithoutCancel(ctx.Context())
	go func() {
		reference, err := controller.add.Handle(background, id)
		finished <- outcome{reference, err}
	}()
	timeout := controller.AcceptTimeout
	if timeout <= 0 {
		timeout = DefaultAcceptTimeout
	}
	select {
	case result := <-finished:
		return answerAccept(ctx, result.reference, result.err)
	case <-time.After(timeout):
		return refuse(ctx, fiber.StatusGatewayTimeout, textTimedOut)
	}
}

func answerAccept(ctx fiber.Ctx, reference string, err error) error {
	var sinkErr *domain.SinkError
	switch {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true, "ref": reference})
	case errors.As(err, &sinkErr):
		return refuse(ctx, fiber.StatusBadGateway, sinkErr.Reason)
	case errors.Is(err, domain.ErrProcessing), errors.Is(err, domain.ErrClaimLost):
		return refuse(ctx, fiber.StatusConflict, textProcessing)
	case errors.Is(err, domain.ErrAlreadyProcessed):
		return refuse(ctx, fiber.StatusBadRequest, textAlreadyProcessed)
	case errors.Is(err, domain.ErrCandidateNotFound), errors.Is(err, domain.ErrRecordNotFound):
		return refuse(ctx, fiber.StatusNotFound, textNotFound)
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// Dismiss sets a pending candidate aside; it is refused while an add of the candidate is in progress.
func (controller *Controller) Dismiss(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textNotFound)
	}
	switch err := controller.dismiss.Handle(ctx.Context(), id); {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true})
	case errors.Is(err, domain.ErrAlreadyProcessed):
		return refuse(ctx, fiber.StatusBadRequest, textAlreadyProcessed)
	case errors.Is(err, domain.ErrProcessing):
		return refuse(ctx, fiber.StatusConflict, textProcessing)
	case errors.Is(err, domain.ErrCandidateNotFound):
		return refuse(ctx, fiber.StatusNotFound, textNotFound)
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// Restore brings a dismissed candidate back to pending.
func (controller *Controller) Restore(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textNotFound)
	}
	switch err := controller.restore.Handle(ctx.Context(), id); {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true})
	case errors.Is(err, domain.ErrCandidateNotFound):
		return refuse(ctx, fiber.StatusNotFound, textNotFound)
	case errors.Is(err, domain.ErrNotDismissed):
		return refuse(ctx, fiber.StatusBadRequest, textNotDismissed)
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// AcceptAdvice adds the newest source of an advice to the todos; it waits at most AcceptTimeout for the destination,
// which keeps working.
func (controller *Controller) AcceptAdvice(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	type outcome struct {
		accepted command.AdviceAccepted
		err      error
	}
	finished := make(chan outcome, 1)
	background := context.WithoutCancel(ctx.Context())
	go func() {
		accepted, err := controller.acceptAdvice.Handle(background, id)
		finished <- outcome{accepted, err}
	}()
	timeout := controller.AcceptTimeout
	if timeout <= 0 {
		timeout = DefaultAcceptTimeout
	}
	select {
	case result := <-finished:
		return answerAcceptAdvice(ctx, result.accepted, result.err)
	case <-time.After(timeout):
		return refuse(ctx, fiber.StatusGatewayTimeout, textTimedOut)
	}
}

func answerAcceptAdvice(ctx fiber.Ctx, accepted command.AdviceAccepted, err error) error {
	if err != nil {
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
	switch accepted.Outcome {
	case command.AdviceAdded:
		return ctx.JSON(fiber.Map{"ok": true, "ref": accepted.Ref})
	case command.AdviceAlreadyAdded, command.AdviceInvalidState:
		return refuse(ctx, fiber.StatusBadRequest, textAdviceState)
	case command.AdviceProcessing:
		return refuse(ctx, fiber.StatusConflict, textProcessing)
	case command.AdviceNoSource:
		return refuse(ctx, fiber.StatusBadRequest, textNoSource)
	case command.AdviceNotFound:
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case command.AdviceSourceMissing:
		return refuse(ctx, fiber.StatusNotFound, textSourceMissing)
	default:
		return refuse(ctx, fiber.StatusBadGateway, accepted.Reason)
	}
}

// DismissAdvice sets an open advice aside. The body is optional: {"reason":"handled"|"not_needed"}; no body, no reason
// or a null reason dismisses with reason unknown, any other reason or a body that is not JSON is refused.
func (controller *Controller) DismissAdvice(req *handler.EmptyRequest) error {
	reason, valid := dismissReason(req.Ctx.Body())
	if !valid {
		return refuse(req.Ctx, fiber.StatusBadRequest, textBadRequest)
	}
	return controller.adviceAction(req, func(ctx context.Context, id int64) error {
		return controller.dismissAdvice.Handle(ctx, id, reason)
	})
}

// dismissReason reads the reason of an advice dismiss body; valid is false for a body that is not JSON or a reason
// that is no dismiss reason.
func dismissReason(body []byte) (reason *domain.DismissReason, valid bool) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, true
	}
	var request struct {
		Reason *string `json:"reason"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, false
	}
	if request.Reason == nil {
		return nil, true
	}
	value := domain.DismissReason(*request.Reason)
	if !value.Valid() {
		return nil, false
	}
	return &value, true
}

// RestoreAdvice brings a dismissed advice back.
func (controller *Controller) RestoreAdvice(req *handler.EmptyRequest) error {
	return controller.adviceAction(req, controller.restoreAdvice.Handle)
}

func (controller *Controller) adviceAction(req *handler.EmptyRequest, act func(ctx context.Context, id int64) error) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	switch err := act(ctx.Context(), id); {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true})
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case errors.Is(err, domain.ErrAdviceInvalidState):
		return refuse(ctx, fiber.StatusBadRequest, textAdviceState)
	case errors.Is(err, domain.ErrProcessing):
		return refuse(ctx, fiber.StatusConflict, textProcessing)
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// Texts of the discussion answers.
const (
	textBadRequest   = "無效的請求內容"
	textNotSent      = "建議狀態非 sent"
	textNoProposal   = "無待處理的草稿提議"
	textBadProposal  = "提議格式無效"
	textNoDraft      = "提議無 reply_draft"
	textTelegramSend = "Telegram 訊息送出失敗"
)

// MessageResponse is one message of the discussion of an advice.
type MessageResponse struct {
	ID        int64  `json:"id"`
	Role      string `json:"role"`
	Text      string `json:"text"`
	Via       string `json:"via"`
	CreatedAt string `json:"created_at"`
}

// Thread is GET /api/inbox/advice/{id}/thread: the discussion with the pending proposal, the answers and the draft.
func (controller *Controller) Thread(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	thread, err := controller.thread.Handle(ctx.Context(), id)
	switch {
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case err != nil:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
	messages := make([]MessageResponse, 0, len(thread.Messages))
	for _, entry := range thread.Messages {
		messages = append(messages, MessageResponse{ID: entry.ID, Role: entry.Role, Text: entry.Text, Via: entry.Via, CreatedAt: utcText(entry.CreatedAt)})
	}
	return ctx.JSON(struct {
		OK         bool                `json:"ok"`
		Messages   []MessageResponse   `json:"messages"`
		Proposal   json.RawMessage     `json:"proposal"`
		Answers    json.RawMessage     `json:"answers"`
		ReplyDraft *string             `json:"reply_draft"`
		Busy       bool                `json:"busy"`
		Outbound   []OutboundResponse  `json:"outbound"`
		Send       *SendTargetResponse `json:"send"`
	}{true, messages, nullable(thread.Proposal), thread.Answers, thread.ReplyDraft, thread.Busy, outboundResponses(thread), sendTargetResponse(thread.Send)})
}

// nullable is the JSON null for a missing value.
func nullable(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

// SendMessage is POST /api/inbox/advice/{id}/messages: the operator's message to the discussion; the answer is 202 once
// it is sent to Telegram and queued for the brain.
func (controller *Controller) SendMessage(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	var body struct {
		Text *string `json:"text"`
	}
	if err := json.Unmarshal(ctx.Req().Body(), &body); err != nil || body.Text == nil {
		return refuse(ctx, fiber.StatusBadRequest, textBadRequest)
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	sent, err := controller.send.Handle(ctx.Context(), id, *body.Text)
	var notSent *domain.NotSentError
	switch {
	case err == nil:
		return ctx.Status(fiber.StatusAccepted).JSON(fiber.Map{"ok": true, "message_id": sent})
	case errors.Is(err, domain.ErrMessageLength):
		return refuse(ctx, fiber.StatusBadRequest, domain.ErrMessageLength.Error())
	case errors.Is(err, domain.ErrDiscussionUnavailable):
		return refuse(ctx, fiber.StatusServiceUnavailable, domain.ErrDiscussionUnavailable.Error())
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case errors.As(err, &notSent):
		return refuse(ctx, fiber.StatusBadRequest, textNotSent)
	case errors.Is(err, domain.ErrNoReplyTarget):
		return refuse(ctx, fiber.StatusBadRequest, domain.ErrNoReplyTarget.Error())
	case errors.Is(err, domain.ErrTelegramSend):
		return refuse(ctx, fiber.StatusBadGateway, textTelegramSend)
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// AdoptProposal is POST /api/inbox/advice/{id}/proposal/adopt.
func (controller *Controller) AdoptProposal(req *handler.EmptyRequest) error {
	return controller.proposalAction(req, controller.adopt.Handle)
}

// DiscardProposal is POST /api/inbox/advice/{id}/proposal/discard.
func (controller *Controller) DiscardProposal(req *handler.EmptyRequest) error {
	return controller.proposalAction(req, controller.discard.Handle)
}

func (controller *Controller) proposalAction(req *handler.EmptyRequest, act func(ctx context.Context, id int64) error) error {
	ctx := req.Ctx
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	var notSent *domain.NotSentError
	switch err := act(ctx.Context(), id); {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true})
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case errors.As(err, &notSent):
		return refuse(ctx, fiber.StatusBadRequest, textNotSent)
	case errors.Is(err, domain.ErrNoProposal):
		return refuse(ctx, fiber.StatusBadRequest, textNoProposal)
	case errors.Is(err, domain.ErrProposalFormat):
		return refuse(ctx, fiber.StatusBadRequest, textBadProposal)
	case errors.Is(err, domain.ErrProposalNoDraft):
		return refuse(ctx, fiber.StatusBadRequest, textNoDraft)
	case errors.Is(err, domain.ErrAdviceHasTodo):
		return refuse(ctx, fiber.StatusBadRequest, domain.ErrAdviceHasTodo.Error())
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// ResetSession is POST /api/inbox/advice/{id}/session/reset: the next discussion message opens a new brain session.
func (controller *Controller) ResetSession(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	switch err := controller.reset.Handle(ctx.Context(), id); {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true})
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case errors.Is(err, domain.ErrAdviceBusy):
		return refuse(ctx, fiber.StatusConflict, domain.ErrAdviceBusy.Error())
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// Texts of the memo answers; the validation ones are those of the memory API.
const (
	textHandled        = "這則建議已處理"
	textMemoryNotFound = "找不到該記憶"
)

var memoRefusals = []struct {
	err     error
	message string
}{
	{memory.ErrEmpty, "記憶內容不可為空"},
	{memory.ErrTooLong, "記憶內容超過字數上限"},
	{memory.ErrTitleTooLong, fmt.Sprintf("標題最多 %d 字", memory.MaxTitleChars)},
	{memory.ErrTagTooLong, fmt.Sprintf("標籤最多 %d 字", memory.MaxTagChars)},
	{memory.ErrExpiryFormat, "有效期格式錯誤"},
	{memory.ErrAtLimit, "此範圍記憶筆數已達上限"},
	{memory.ErrHabit, "「習慣」只能從每天的提議採用，不能用「記下來」存或覆寫"},
}

// SaveMemo is POST /api/inbox/advice/{id}/memo: the memo the operator confirmed becomes a long-term memory; dismissed
// is true in the answer when the advice was informational and left the list with it.
func (controller *Controller) SaveMemo(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	var body struct {
		Title     string `json:"title"`
		Content   string `json:"content"`
		Tag       string `json:"tag"`
		ExpiresAt string `json:"expires_at"`
		ReplaceID *int64 `json:"replace_id"`
	}
	if err := json.Unmarshal(ctx.Req().Body(), &body); err != nil {
		return refuse(ctx, fiber.StatusBadRequest, textBadRequest)
	}
	saved, err := controller.saveMemo.Handle(ctx.Context(), command.SaveMemoInput{
		AdviceID: id, ReplaceID: body.ReplaceID,
		Memo: domain.AdviceMemo{Title: body.Title, Content: body.Content, Tag: body.Tag, ExpiresAt: body.ExpiresAt},
	})
	if err == nil {
		return ctx.JSON(struct {
			OK        bool  `json:"ok"`
			MemoryID  int64 `json:"memory_id"`
			Dismissed bool  `json:"dismissed,omitempty"`
		}{true, saved.MemoryID, saved.Dismissed})
	}
	for _, refusal := range memoRefusals {
		if errors.Is(err, refusal.err) {
			return refuse(ctx, fiber.StatusBadRequest, refusal.message)
		}
	}
	switch {
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case errors.Is(err, domain.ErrAdviceInvalidState):
		return refuse(ctx, fiber.StatusBadRequest, textHandled)
	case errors.Is(err, memory.ErrNotFound):
		return refuse(ctx, fiber.StatusNotFound, textMemoryNotFound)
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// SetKind is POST /api/inbox/advice/{id}/kind: an open advice becomes an action, information or tracked.
func (controller *Controller) SetKind(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	var body struct {
		Kind domain.AdviceKind `json:"kind"`
	}
	if err := json.Unmarshal(ctx.Req().Body(), &body); err != nil {
		return refuse(ctx, fiber.StatusBadRequest, textBadRequest)
	}
	switch err := controller.setKind.Handle(ctx.Context(), id, body.Kind); {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true})
	case errors.Is(err, domain.ErrAdviceKind):
		return refuse(ctx, fiber.StatusBadRequest, textBadRequest)
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case errors.Is(err, domain.ErrAdviceInvalidState):
		return refuse(ctx, fiber.StatusBadRequest, textHandled)
	case errors.Is(err, domain.ErrAdviceHasTodo):
		return refuse(ctx, fiber.StatusBadRequest, domain.ErrAdviceHasTodo.Error())
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// RelatedMemoryResponse is a memory related to an advice.
type RelatedMemoryResponse struct {
	ID           int64   `json:"id"`
	DisplayTitle string  `json:"display_title"`
	Tag          *string `json:"tag"`
	Expired      bool    `json:"expired"`
	Reason       string  `json:"reason"`
}

// RelatedCardResponse is another advice related to an advice.
type RelatedCardResponse struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
}

// Related is GET /api/inbox/advice/{id}/related: the memories and advice that have something to do with it.
func (controller *Controller) Related(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	related, err := controller.related.Handle(ctx.Context(), id)
	switch {
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case err != nil:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
	memories := make([]RelatedMemoryResponse, 0, len(related.Memories))
	for _, found := range related.Memories {
		item := RelatedMemoryResponse{ID: found.ID, DisplayTitle: found.DisplayTitle(), Expired: found.Expired, Reason: found.Reason}
		if found.Tag != "" {
			item.Tag = &found.Tag
		}
		memories = append(memories, item)
	}
	cards := make([]RelatedCardResponse, 0, len(related.Advice))
	for _, card := range related.Advice {
		cards = append(cards, RelatedCardResponse(card))
	}
	return ctx.JSON(struct {
		OK       bool                    `json:"ok"`
		Memories []RelatedMemoryResponse `json:"memories"`
		Advice   []RelatedCardResponse   `json:"advice"`
	}{true, memories, cards})
}

// ImageResponse is one photo of an advice.
type ImageResponse struct {
	MessageID int64 `json:"message_id"`
}

// Advice is GET /api/inbox/advice/{id}: the heading of the advice, every todo it is linked to and the photos it holds.
func (controller *Controller) Advice(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	card, err := controller.photos.Card(ctx.Context(), id)
	if err == nil {
		var photos []domain.StoredPhoto
		photos, err = controller.photos.List(ctx.Context(), id)
		switch {
		case errors.Is(err, domain.ErrAdviceNotFound):
			return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
		case err != nil:
			return refuse(ctx, fiber.StatusInternalServerError, err.Error())
		}
		images := make([]ImageResponse, 0, len(photos))
		for _, photo := range photos {
			images = append(images, ImageResponse{MessageID: photo.MessageID})
		}
		return ctx.JSON(struct {
			OK      bool            `json:"ok"`
			ID      int64           `json:"id"`
			Title   string          `json:"title"`
			TodoIDs []int64         `json:"todo_ids"`
			Images  []ImageResponse `json:"images"`
		}{true, id, card.Title, nonNilIDs(card.TodoIDs), images})
	}
	if errors.Is(err, domain.ErrAdviceNotFound) {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	return refuse(ctx, fiber.StatusInternalServerError, err.Error())
}

// Image is GET /api/inbox/advice/{id}/images/{message_id}: the stored JPEG. Both are numbers; anything else is 404.
func (controller *Controller) Image(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	id, valid := candidateID(ctx)
	messageID, err := strconv.ParseUint(ctx.Params("message_id"), 10, 63)
	if !valid || err != nil {
		return refuse(ctx, fiber.StatusNotFound, textImageNotFound)
	}
	content, found, err := controller.photos.Read(id, int64(messageID))
	switch {
	case err != nil:
		return refuse(ctx, fiber.StatusInternalServerError, textImageUnreadable)
	case !found:
		return refuse(ctx, fiber.StatusNotFound, textImageNotFound)
	}
	ctx.Set(fiber.HeaderContentType, "image/jpeg")
	ctx.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	return ctx.Send(content)
}
