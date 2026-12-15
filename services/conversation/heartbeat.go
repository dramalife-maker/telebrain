package conversation

import (
	"context"
	"sync"
	"time"

	domain "telebrain/domain/agent"
	heartbeatdomain "telebrain/domain/heartbeat"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
	"telebrain/services/heartbeat"
	"telebrain/services/mcp"
	reminders "telebrain/services/reminder"
	"telebrain/services/scheduler"
)

// HeartbeatSetup is what the heartbeat of a running brain needs; the zero value runs none.
type HeartbeatSetup struct {
	Settings settingsdomain.Repository
	// Handle is what the test trigger route reaches the running heartbeat through; it may be nil.
	Handle *heartbeat.Handle
	// Source and Notices run the preset checks; both may be nil, and then only the checklist runs.
	Source  heartbeatdomain.Source
	Notices heartbeatdomain.NoticeStore
	// Runs issues the MCP credential of each heartbeat run; nil leaves the runs with the credential of the brain.
	Runs HeartbeatRuns
	// Reminders knows what the other reminders sent lately; nil skips nothing.
	Reminders *reminders.Delivery
}

// HeartbeatRuns issues the credential of a background run; *mcp.RunRegistry implements it.
type HeartbeatRuns interface {
	BeginHeartbeat() (token string, end func())
	BeginBriefing() (token string, end func())
}

// heartbeatAccess is what the session of a heartbeat run is opened with: a credential offered HeartbeatTools only, or
// BriefingTools for the run of the daily briefing, and the gate of a background run, which refuses the checklist tools
// to the briefing. nil without a registry.
func (service *Service) heartbeatAccess(server domain.MCPServer, rules func(agentName, home string) *brain.HomeGate, note func(context.Context, string, string) string) func(context.Context, string, string, bool) ([]domain.MCPServer, domain.PermissionGate, string, func()) {
	if service.heartbeat.Runs == nil {
		return nil
	}
	return func(ctx context.Context, agentName, home string, briefing bool) ([]domain.MCPServer, domain.PermissionGate, string, func()) {
		begin, tools := service.heartbeat.Runs.BeginHeartbeat, mcp.HeartbeatTools()
		if briefing {
			begin, tools = service.heartbeat.Runs.BeginBriefing, mcp.BriefingTools()
		}
		token, end := begin()
		run := server
		run.Token = token
		gate := scheduler.NewRunGate(permissionTitles(tools), permissionTitles(append(mcp.HeartbeatTools(), "followup_complete")), server.Name, rules(agentName, home), service.audit)
		told := ""
		if note != nil {
			told = note(ctx, agentName, home) + "\n\n"
		}
		return []domain.MCPServer{run}, gate, told, end
	}
}

// startHeartbeat runs the heartbeat on the brain until the returned function is called, which also waits for it.
func (service *Service) startHeartbeat(ctx context.Context, runner *brain.Brain) (stop func()) {
	setup := service.heartbeat
	if setup.Settings == nil {
		return func() {}
	}
	beat := &heartbeat.Heartbeat{Settings: setup.Settings, Runner: runner, Workdir: string(service.workdir), Now: time.Now, Source: setup.Source, Notices: setup.Notices, Reminders: setup.Reminders}
	detach := func() {}
	if setup.Handle != nil {
		detach = setup.Handle.Attach(beat)
	}
	runCtx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Add(1)
	go func() {
		defer running.Done()
		beat.Run(runCtx)
	}()
	return func() {
		detach()
		cancel()
		running.Wait()
	}
}
