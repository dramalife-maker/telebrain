package conversation

import (
	"context"

	"telebrain/domain/agent"
	"telebrain/domain/studio"
	"telebrain/services/brain"
	"telebrain/services/scheduler"
	studioservice "telebrain/services/studio"
)

// studioAgent is the configured agent every studio session uses.
const studioAgent = "claude-code"

// StudioStarter runs the studio manager of the running configuration; the returned function stops it.
type StudioStarter interface {
	Start(ctx context.Context, options studioservice.Options) (stop func())
}

// StudioSetup is what the running service needs for the studios: the manager they run in and the notices the brain is
// given; the zero value runs no studio.
type StudioSetup struct {
	Manager StudioStarter
	Notices brain.StudioNotices
}

// WithStudios sets the studios the service runs and returns service; call it before Start.
func (service *Service) WithStudios(setup StudioSetup) *Service {
	service.studios = setup
	return service
}

// startStudios runs the studio manager with the home, the rules and the tool server of the running configuration, and
// the brain as the one its notices go to; the returned function stops it.
func (service *Service) startStudios(ctx context.Context, server agent.MCPServer, home func(string) (string, error), rules func(agentName, home string) scheduler.RunRules, notifier studioservice.Notifier) (stop func()) {
	if service.studios.Manager == nil {
		return func() {}
	}
	server.Token = ""
	return service.studios.Manager.Start(ctx, studioservice.Options{
		AgentName: studioAgent, Home: home, Rules: rules, MCPServer: server, Notifier: notifier, Limits: studio.DefaultLimits, Tick: studioservice.DefaultTick,
	})
}
