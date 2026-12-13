package mcpgateway

import (
	"context"
	"net/http"
	"time"

	"telebrain/domain/mcpclient"
)

// Service builds the gateway of a running configuration over the clients and their tools.
type Service struct {
	clients mcpclient.Repository
	tools   func(salutation string) http.Handler
}

// NewService creates the service; tools builds what answers the requests the gateway lets through, for the form of
// address of the owner.
func NewService(clients mcpclient.Repository, tools func(salutation string) http.Handler) *Service {
	return &Service{clients: clients, tools: tools}
}

// Handler is a gateway that answers the hosts given, for an owner addressed by salutation (blank when none is set). The
// rate limit of a client counts within one Handler.
func (service *Service) Handler(allowedHosts []string, salutation string) http.Handler {
	return NewGateway(service.clients, allowedHosts, service.tools(salutation), time.Now)
}

// KeepPurging deletes the records past their retention, at once and then every PurgeInterval, until ctx is done.
func (service *Service) KeepPurging(ctx context.Context) {
	KeepPurging(ctx, service.clients, time.Now, PurgeInterval)
}
