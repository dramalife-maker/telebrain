package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"telebrain/domain/coworker"
	"telebrain/domain/entityref"
	"telebrain/domain/memory"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// CoworkerRun is what the token of a coworker group session reaches: the global memories with one of Tags, and AskOwner,
// which is bound to the group, topic and asker of the running turn.
type CoworkerRun struct {
	Tags     []string
	AskOwner func(ctx context.Context, question string) string
}

// CoworkerTools are every tool a coworker group session is offered.
func CoworkerTools() []string {
	return []string{"memory_list", "memory_get", "memory_search", "datetime_now", "datetime_convert", "datetime_add", "ask_owner"}
}

// BeginCoworker issues the token of a coworker group session; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginCoworker(run CoworkerRun) (token string, end func()) {
	return registry.begin(Run{Coworker: &run})
}

// coworkerAskArguments are the arguments of ask_owner.
type coworkerAskArguments struct {
	Question string `json:"question"`
}

// coworkerServer offers the tools of CoworkerTools and no other. The memory tools take no chat or topic: any the agent
// passes is ignored.
func coworkerServer(version string, memories *MemoryTools, general *GeneralTools, run CoworkerRun) *sdkmcp.Server {
	server := &toolServer{server: sdkmcp.NewServer(&sdkmcp.Implementation{Name: ServerName, Version: version}, nil), allow: allowOnly(CoworkerTools())}
	if memories != nil {
		shared := coworkerMemories{tools: memories, tags: run.Tags}
		register(server, "memory_list", "列出這個群組可讀的長期記憶（#id [標籤] 標題）。", objectSchema(nil),
			func(ctx context.Context, _ struct{}) string { return shared.list(ctx) })
		register(server, "memory_get", fmt.Sprintf("依 id 讀長期記憶全文，一次最多 %d 筆。", maxReadIDs),
			objectSchema([]string{"ids"}, property{"ids", entityIDsSchema(entityref.Memory, "要讀的記憶編號（例如 M-9）。")}), shared.get)
		register(server, "memory_search", "以關鍵字搜尋這個群組可讀的長期記憶。",
			objectSchema([]string{"keyword"}, property{"keyword", stringSchema("標題或內容要包含的字。")}), shared.search)
	}
	registerDatetimeTools(server, general)
	if run.AskOwner != nil {
		register(server, "ask_owner", "記憶裡沒有答案或不確定時，把問題轉給擁有者回答。每次回覆最多用一次。",
			objectSchema([]string{"question"}, property{"question", stringSchema(fmt.Sprintf("要問擁有者的問題，1 到 %d 字。", coworker.MaxQuestionChars))}),
			func(ctx context.Context, arguments coworkerAskArguments) string {
				return run.AskOwner(ctx, arguments.Question)
			})
	}
	return server.server
}

// coworkerMemories reads the unexpired global memories whose tag is one of tags, or of any tag and none with anyTag;
// never a habit.
type coworkerMemories struct {
	tools *MemoryTools
	tags  []string
	// anyTag ignores tags.
	anyTag bool
}

func (shared coworkerMemories) readable(ctx context.Context) ([]memory.Memory, error) {
	memories, err := shared.tools.listActive.HandleWithoutHabits(ctx, memory.Scope{})
	return slices.DeleteFunc(memories, func(stored memory.Memory) bool {
		return !stored.IsGlobal() || (!shared.anyTag && !slices.Contains(shared.tags, stored.Tag))
	}), err
}

const coworkerReadFailed = "錯誤：讀不到記憶。"

func (shared coworkerMemories) list(ctx context.Context) string {
	memories, err := shared.readable(ctx)
	switch {
	case err != nil:
		return coworkerReadFailed
	case len(memories) == 0:
		return "目前沒有長期記憶。"
	default:
		return memoryLines(memories)
	}
}

func (shared coworkerMemories) get(ctx context.Context, arguments MemoryGetArguments) string {
	switch {
	case len(arguments.IDs) == 0:
		return "錯誤：ids 不能是空的。"
	case len(arguments.IDs) > maxReadIDs:
		return fmt.Sprintf("錯誤：一次最多讀 %d 筆。", maxReadIDs)
	}
	memories, err := shared.readable(ctx)
	if err != nil {
		return coworkerReadFailed
	}
	today := memory.Today(shared.tools.now())
	blocks := make([]string, 0, len(arguments.IDs))
	for _, id := range arguments.IDs {
		index := slices.IndexFunc(memories, func(one memory.Memory) bool { return one.ID == id })
		if index < 0 {
			blocks = append(blocks, memory.NotFoundText(id))
			continue
		}
		blocks = append(blocks, memoryBlock(memories[index], memories, today))
	}
	return strings.Join(blocks, "\n\n")
}

func (shared coworkerMemories) search(ctx context.Context, arguments MemorySearchArguments) string {
	keyword := strings.TrimSpace(arguments.Keyword)
	if keyword == "" {
		return "錯誤：keyword 不能是空的。"
	}
	memories, err := shared.readable(ctx)
	if err != nil {
		return coworkerReadFailed
	}
	var found []memory.Memory
	for _, stored := range slices.Backward(memories) {
		if len(found) < maxSearchResults && stored.Contains(keyword) {
			found = append(found, stored)
		}
	}
	if len(found) == 0 {
		return "沒有符合的記憶"
	}
	return memoryLines(found)
}
