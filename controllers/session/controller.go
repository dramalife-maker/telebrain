// Package session serves the session list of the console.
package session

import (
	"time"

	"telebrain/application/session/query"
	"telebrain/controllers/handler"

	errorpkg "pkg/error"
	"pkg/taipei"
)

// Controller handles GET /api/sessions.
type Controller struct {
	listSessions *query.ListSessions
}

// NewController creates the controller.
func NewController(listSessions *query.ListSessions) *Controller {
	return &Controller{listSessions: listSessions}
}

// Session is a session row of the console list.
type Session struct {
	ChatID       string  `json:"chat_id"`
	ThreadID     *string `json:"thread_id"`
	ACPSessionID string  `json:"acp_session_id"`
	Agent        *string `json:"agent"`
	ProjectName  *string `json:"project_name"`
	Summary      *string `json:"summary"`
	UpdatedAt    string  `json:"updated_at"`
}

// ListResponse is the body of GET /api/sessions.
type ListResponse struct {
	OK       bool      `json:"ok"`
	Sessions []Session `json:"sessions"`
}

// List returns every session, the most recently updated first.
func (controller *Controller) List(req *handler.EmptyRequest) (ListResponse, error) {
	listings, err := controller.listSessions.Handle(req.Ctx.Context())
	if err != nil {
		return ListResponse{}, errorpkg.ErrUnknown.Err().WithMessage("列出 session 失敗").WithCause(err)
	}
	sessions := make([]Session, 0, len(listings))
	for _, listing := range listings {
		sessions = append(sessions, Session{
			ChatID: listing.ChatID, ThreadID: listing.ThreadID, ACPSessionID: listing.AgentSessionID, Agent: listing.Agent,
			ProjectName: listing.ProjectName, Summary: listing.Summary, UpdatedAt: updatedText(listing.UpdatedAt),
		})
	}
	return ListResponse{OK: true, Sessions: sessions}, nil
}

// offsetLayout is Taiwan time with its offset.
const offsetLayout = "2006-01-02 15:04:05-07:00"

// updatedText is the update time as Taiwan time with its +08:00 offset; empty when unknown.
func updatedText(updatedAt time.Time) string {
	if updatedAt.IsZero() {
		return ""
	}
	return taipei.In(updatedAt).Format(offsetLayout)
}
