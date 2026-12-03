package contracttests

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: Telegram 文件附件
//
//	Scenario: 白名單使用者上傳文件 → 下載、命名、寫入 prompt；非白名單丟棄；沒有文字的照片與相簿
//	下載成 <訊息id>_photo.jpg，相簿合成一輪；下載失敗時 prompt 含失敗提示；成功時記錄 doc_downloads；設定保留時數可讀寫。
//
//	對應 telegram-document-upload 三條、doc-download-cleanup 的 Download Recording 與
//	Configurable Retention Period。Retention sweep（poll=1 天、無手動 API）略過，見 README。
func Test_Document_UploadStoresAndNotifies(t *testing.T) {
	verifies(t, "telegram-document-upload", "Document Attachment Ingestion")
	verifies(t, "telegram-document-upload", "Document Storage Location and Naming")
	verifies(t, "telegram-document-upload", "Attachment Notice in Agent Prompt")
	verifies(t, "doc-download-cleanup", "Download Recording")
	verifies(t, "doc-download-cleanup", "Configurable Retention Period")

	ctx, inst := startWith(t, harness.Options{OtherUserIDs: []int64{otherUserID}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})

	config := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	cfg := readObject(t, config, "config")
	brainObj := readObject(t, cfg, "brain")
	if hoursOr(brainObj, 0) != 168 {
		t.Fatalf("default retention = %v, want 168", brainObj["doc_download_retention_hours"])
	}

	file := inst.Bot.RegisterFile(t, "report.pdf", []byte("%PDF-1 contract"))
	messageID := inst.Bot.SendDocument(inst.ChatID, inst.UserID, 0, file, "幫我看")
	prompt := waitAgentPromptContaining(t, inst, docNoticePrefix)
	wantPath := storedAttachment(inst, strconv.FormatInt(messageID, 10)+"_report.pdf")
	if !strings.Contains(prompt, docNoticePrefix+wantPath+"]") {
		t.Fatalf("prompt missing notice for %s: %q", wantPath, prompt)
	}
	if !strings.Contains(prompt, "幫我看") {
		t.Fatalf("prompt missing caption: %q", prompt)
	}
	stored := waitStoredDocument(t, inst, messageID, "report.pdf")
	if content, err := os.ReadFile(stored); err != nil || string(content) != "%PDF-1 contract" {
		t.Fatalf("stored file %s = %q, %v", stored, content, err)
	}
	harness.Eventually(t, eventTimeout, "doc_downloads row", func() bool {
		return dbContains(inst, strconv.FormatInt(messageID, 10)+"_report.pdf") &&
			dbContains(inst, file.FileID)
	})

	// Non-allow-listed sender: no download / no new prompt notice.
	beforePrompts := len(inst.Agent.ListPrompts())
	beforeGets := len(inst.Bot.ListRequestsNamed("getFile"))
	outsider := int64(9999)
	bad := inst.Bot.RegisterFile(t, "secret.pdf", []byte("nope"))
	inst.Bot.SendDocument(inst.ChatID, outsider, 0, bad, "偷看")
	sleepBrief()
	if len(inst.Bot.ListRequestsNamed("getFile")) != beforeGets {
		t.Fatal("non-allowlisted document must not download")
	}
	if len(inst.Agent.ListPrompts()) != beforePrompts {
		t.Fatal("non-allowlisted document must not prompt agent")
	}

	// A photo without text starts a turn and is stored from its largest size.
	picture := inst.Bot.RegisterFile(t, "", []byte("jpeg contract"))
	photoID := inst.Bot.SendPhoto(inst.ChatID, inst.UserID, picture, "", "")
	photoName := strconv.FormatInt(photoID, 10) + "_photo.jpg"
	_ = waitAgentPromptContaining(t, inst, photoNoticePrefix+storedAttachment(inst, photoName)+photoNoticeSuffix)
	if content, err := os.ReadFile(filepath.Join(agentHome(inst, 1), ".brain", "temp", photoName)); err != nil || string(content) != "jpeg contract" {
		t.Fatalf("stored photo %s = %q, %v", photoName, content, err)
	}
	harness.Eventually(t, eventTimeout, "doc_downloads row of the photo", func() bool {
		return dbContains(inst, photoName) && dbContains(inst, picture.FileID)
	})

	// An album becomes one turn with every notice and the caption.
	beforePrompts = len(inst.Agent.ListPrompts())
	var albumIDs []int64
	for index, caption := range []string{"看這三張", "", ""} {
		member := inst.Bot.RegisterFile(t, "", []byte("album "+strconv.Itoa(index)))
		albumIDs = append(albumIDs, inst.Bot.SendPhoto(inst.ChatID, inst.UserID, member, caption, "album-1"))
	}
	want := ""
	for _, id := range albumIDs {
		want += photoNoticePrefix + storedAttachment(inst, strconv.FormatInt(id, 10)+"_photo.jpg") + photoNoticeSuffix + "\n"
	}
	_ = waitAgentPromptContaining(t, inst, want+"看這三張")
	sleepBrief()
	if turns := len(inst.Agent.ListPrompts()) - beforePrompts; turns != 1 {
		t.Fatalf("the album started %d turns", turns)
	}

	// Failed download notice.
	failFile := inst.Bot.RegisterFile(t, "broken.pdf", []byte("x"))
	failFile.FailDownload = true
	inst.Bot.SendDocument(inst.ChatID, inst.UserID, 0, failFile, "壞檔")
	failPrompt := waitAgentPromptContaining(t, inst, docFailNotice)
	if !strings.Contains(failPrompt, docFailNotice) {
		t.Fatalf("fail prompt = %q", failPrompt)
	}

	// No original file name → file_unique_id.
	nameless := inst.Bot.RegisterFile(t, "", []byte("raw"))
	nameless.FileName = ""
	msgID := inst.Bot.SendDocument(inst.ChatID, inst.UserID, 0, nameless, "")
	_ = waitAgentPromptContaining(t, inst, nameless.FileUniqueID)
	wantNameless := strconv.FormatInt(msgID, 10) + "_" + nameless.FileUniqueID
	harness.Eventually(t, eventTimeout, "nameless stored", func() bool {
		_, err := os.Stat(filepath.Join(agentHome(inst, 1), ".brain", "temp", wantNameless))
		return err == nil
	})

	raw := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	cfgBody := readObject(t, raw, "config")
	brainMap := readObject(t, cfgBody, "brain")
	brainMap["doc_download_retention_hours"] = 24
	saved := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", cfgBody)
	if saved.Status != http.StatusOK {
		t.Fatalf("PUT config: %s", saved.Body)
	}
	again := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	brainMap2 := readObject(t, readObject(t, again, "config"), "brain")
	if hoursOr(brainMap2, 0) != 24 {
		t.Fatalf("retention after save = %v", brainMap2["doc_download_retention_hours"])
	}
}

func hoursOr(brain map[string]any, fallback float64) float64 {
	if hours, ok := brain["doc_download_retention_hours"].(float64); ok {
		return hours
	}
	return fallback
}
