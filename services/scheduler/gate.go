package scheduler

import (
	"context"
	"log/slog"

	domain "telebrain/domain/agent"
	"telebrain/domain/permission"
)

// webTitles are the read-only web tools a schedule may use besides the tools of the MCP server.
var webTitles = []string{"Fetching web content", "Searching the web"}

type titleSet map[string]struct{}

func newTitleSet(titles []string) titleSet {
	set := make(titleSet, len(titles)+len(webTitles))
	for _, title := range append(append([]string(nil), titles...), webTitles...) {
		set[title] = struct{}{}
	}
	return set
}

// gate decides the permission requests of an agent schedule: nobody is online to be asked, so the listed tools are
// allowed, a request of an unknown kind (an MCP tool that is not listed) is refused, and every other request is
// decided as a schedule trigger on a project that is writable or not.
type gate struct {
	allowed  titleSet
	writable bool
}

func newGate(allowed titleSet, writable bool) *gate {
	return &gate{allowed: allowed, writable: writable}
}

var _ domain.PermissionGate = (*gate)(nil)

// Allow implements domain.PermissionGate.
func (restriction *gate) Allow(ctx context.Context, ask domain.PermissionAsk) bool {
	if _, isAllowed := restriction.allowed[ask.Title]; isAllowed {
		slog.InfoContext(ctx, "a schedule calls an allowed tool", "title", ask.Title)
		return true
	}
	if ask.Kind == "" || ask.Kind == "other" {
		slog.WarnContext(ctx, "a schedule asked for an unknown tool, refused", "kind", ask.Kind, "title", ask.Title)
		return false
	}
	return permission.Permits(permission.Schedule, permission.ActionOf(ask.Kind), restriction.writable)
}
