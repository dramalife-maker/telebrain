package contracttests

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: agent-reply-channel — send_file project restriction
func Test_SendFile_OutsideProject_Rejected(t *testing.T) {
	verifies(t, "agent-reply-channel", "send_file accepts only files inside registered projects")

	ctx, inst := startWith(t, harness.Options{
		Projects: []harness.ProjectSpec{{Name: "alpha"}},
	})
	outside := filepath.Join(inst.Dir, "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := inst.NewMCPClient(ctx, t)
	got := inst.CallTool(ctx, t, client, "send_file", map[string]any{
		"chat_id": strconv.FormatInt(inst.ChatID, 10),
		"path":    outside,
	})
	if !strings.Contains(got, "錯誤：路徑不在任何已啟用的專案內") {
		t.Fatalf("outside send_file = %q", got)
	}
	if docs := inst.Bot.ListSentDocuments(inst.ChatID); len(docs) != 0 {
		t.Fatalf("must not sendDocument: %+v", docs)
	}
}

func Test_SendFile_InsideProject_Delivered(t *testing.T) {
	verifies(t, "agent-reply-channel", "send_file accepts only files inside registered projects")

	ctx, inst := startWith(t, harness.Options{
		Projects: []harness.ProjectSpec{{Name: "alpha"}},
	})
	inside := filepath.Join(projectPath(inst, "alpha"), "out.pdf")
	if err := os.WriteFile(inside, []byte("%PDF-contract-batch10"), 0o644); err != nil {
		t.Fatal(err)
	}
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{{
		Match: "send-file-please",
		Actions: []harness.Action{{
			Call: &harness.Call{
				Tool: "send_file",
				Args: map[string]any{
					"chat_id": "{{chat_id}}",
					"path":    inside,
					"caption": "報告",
				},
			},
		}},
	}, pingRule()}})
	inst.Bot.SendText(inst.ChatID, inst.UserID, "send-file-please")
	doc := inst.Bot.WaitSentDocument(t, inst.ChatID, eventTimeout)
	if doc.FileName != "out.pdf" || string(doc.Content) != "%PDF-contract-batch10" {
		t.Fatalf("sent document = %+v content=%q", doc, doc.Content)
	}
	if doc.Caption != "報告" {
		t.Fatalf("caption = %q", doc.Caption)
	}
	_ = ctx
}
