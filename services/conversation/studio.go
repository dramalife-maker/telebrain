package conversation

import (
	"context"

	"telebrain/domain/agent"
	"telebrain/domain/studio"
	"telebrain/services/brain"
	"telebrain/services/scheduler"
	studioservice "telebrain/services/studio"
)

// StudioStarter runs the studio manager of the running configuration; the returned function stops it.
type StudioStarter interface {
	Start(ctx context.Context, options studioservice.Options) (stop func())
}

// StudioSetup is what the running service needs for the studios: the manager they run in and the notices the brain is
// given; the zero value runs no studio.
type StudioSetup struct {
	Manager StudioStarter
	Notices brain.StudioNotices
	// HomeMessages keeps the owner's messages of the main conversation, which the coordinator hands to the studios;
	// nil keeps none.
	HomeMessages HomeMessageStore
}

// WithStudios sets the studios the service runs and returns service; call it before Start.
func (service *Service) WithStudios(setup StudioSetup) *Service {
	service.studios = setup
	return service
}

// projectLister lists the projects for the studios, nil when the service has no project use cases.
func (service *Service) projectLister() brain.ProjectLister {
	if service.projects.List == nil {
		return nil
	}
	return service.projects.List
}

// studioRules makes the gate of a studio session: its folder and the projects of its studio count, when the service has
// the project use cases.
func (service *Service) studioRules() func(folder string, projectIDs []int64) scheduler.RunRules {
	lister := service.projectLister()
	return func(folder string, projectIDs []int64) scheduler.RunRules {
		return brain.NewHomeGate(folder, projectIDs, lister, service.audit)
	}
}

// startStudios runs the studio manager with the data folder, the rules and the tool server of the running configuration,
// and the brain as the one its notices go to; the returned function stops it.
func (service *Service) startStudios(ctx context.Context, server agent.MCPServer, notifier studioservice.Notifier, claimHandover func(cited []int64) error, claimStop func(cited []int64) (func(), error)) (stop func()) {
	if service.studios.Manager == nil {
		return func() {}
	}
	server.Token = ""
	return service.studios.Manager.Start(ctx, studioservice.Options{
		DataDir: service.homes.DataDir(), Rules: service.studioRules(), Projects: service.projectLister(), MCPServer: server, Notifier: notifier, ClaimHandover: claimHandover, ClaimStop: claimStop, Limits: studio.DefaultLimits, Tick: studioservice.DefaultTick,
	})
}
