// Package hometopics serves the list of the topics of the home group.
package hometopics

import (
	"strconv"
	"time"

	settingsquery "telebrain/application/settings/query"
	"telebrain/controllers/handler"

	"pkg/taipei"
)

// Controller handles GET /settings/api/chat/home-threads.
type Controller struct {
	topics *settingsquery.ListHomeTopics
}

// NewController creates the controller.
func NewController(topics *settingsquery.ListHomeTopics) *Controller {
	return &Controller{topics: topics}
}

// Topic is one topic of the list; a null ThreadID is General.
type Topic struct {
	ThreadID   *int64  `json:"thread_id"`
	Name       *string `json:"name"`
	LastSeenAt *string `json:"last_seen_at"`
}

// ListResponse is the body of GET /settings/api/chat/home-threads.
type ListResponse struct {
	OK      bool    `json:"ok"`
	Threads []Topic `json:"threads"`
}

// List lists the topics of the home group; a thread id that is not a number is left out.
func (controller *Controller) List(req *handler.EmptyRequest) (ListResponse, error) {
	seen, err := controller.topics.Handle(req.Ctx.Context())
	if err != nil {
		return ListResponse{}, err
	}
	threads := make([]Topic, 0, len(seen))
	for _, found := range seen {
		topic := Topic{Name: found.Name}
		if found.ThreadID != nil {
			number, err := strconv.ParseInt(*found.ThreadID, 10, 64)
			if err != nil {
				continue
			}
			topic.ThreadID = &number
		}
		if !found.LastSeenAt.IsZero() {
			at := found.LastSeenAt.In(taipei.Location).Format(time.RFC3339)
			topic.LastSeenAt = &at
		}
		threads = append(threads, topic)
	}
	return ListResponse{OK: true, Threads: threads}, nil
}
