package agenthome_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"telebrain/application/agenthome/command"
	"telebrain/application/agenthome/query"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/controllers/agenthome"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	"telebrain/database/repository"
	domain "telebrain/domain/agenthome"
	settingsdomain "telebrain/domain/settings"
	homeservice "telebrain/services/agenthome"

	"pkg/rdbms"

	"github.com/gofiber/fiber/v3"
)

// byteOrderMark is the UTF-8 mark some editors put before the frontmatter.
const byteOrderMark = "\xef\xbb\xbf"

type fixture struct {
	app *fiber.App
	// data is the folder of the database.
	data string
}

// newFixture serves the agent routes over a temporary database with the stored agents: id 1 claude-code on its default
// home, and crm-devops (id 2) on custom, or on its default home when custom is blank.
func newFixture(t *testing.T, custom string) fixture {
	t.Helper()
	return newFixtureWithProvider(t, custom, 1)
}

// newFixtureWithProvider is newFixture with crm-devops on the provider of the id.
func newFixtureWithProvider(t *testing.T, custom string, providerID int64) fixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	data := t.TempDir()
	database := filepath.Join(data, "agents.db")
	db, err := rdbms.Open(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	settings := repository.NewSettingsRepository(db)
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.Token, config.Chat.GroupID, config.Chat.AdminID = "123456:TOKEN", 7, 7
	config.MCP.Token = "mcp-secret"
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{7: {UserIDs: []int64{7}}}
	config.Agents["crm-devops"] = settingsdomain.AgentConfig{ProviderID: providerID, Enabled: true, HomeDir: &custom}
	if err := settings.Save(ctx, config); err != nil {
		t.Fatal(err)
	}

	files := homeservice.Files{}
	agents := query.NewAgents(settings, domain.Homes{DatabasePath: database}, files)
	controller := agenthome.NewController(agents, command.NewSaveMemory(agents, files), command.NewManageSkills(agents, files))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/settings/api/agents", handler.ResponseHandler(controller.List))
	app.Get("/settings/api/agents/:id/memory", handler.ResponseHandler(controller.Memory))
	app.Put("/settings/api/agents/:id/memory", handler.BodyHandler(controller.SaveMemory))
	app.Get("/settings/api/agents/:id/skills", handler.ResponseHandler(controller.Skills))
	app.Post("/settings/api/agents/:id/skills", handler.BodyHandler(controller.CreateSkill))
	app.Get("/settings/api/agents/:id/skills/:root/:folder", handler.ResponseHandler(controller.Skill))
	app.Put("/settings/api/agents/:id/skills/:root/:folder", handler.BodyHandler(controller.SaveSkill))
	app.Delete("/settings/api/agents/:id/skills/:root/:folder", handler.ResponseHandler(controller.DeleteSkill))
	return fixture{app: app, data: data}
}

func (f fixture) call(t *testing.T, method, path, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, "/settings/api/agents"+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := f.app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func encode(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func memoryBody(t *testing.T, content string) string {
	t.Helper()
	return encode(t, map[string]string{"content": content})
}

// Feature: agent 記憶檔
//
//	Scenario: 沒有檔案時讀到空字串；存檔寫進 <家>\.brain\MEMORY.md 並建立資料夾（agent-home: Agent memory file）
//	  Given 用預設家的 agent 1
//	  When 讀、存、再讀
//	  Then 先是空字串，之後 <資料庫資料夾>\agents\1\.brain\MEMORY.md 是存入的文字
func Test_Controller_Memory_ReadAndSave(t *testing.T) {
	f := newFixture(t, "")
	_, before := f.call(t, http.MethodGet, "/1/memory", "")

	status, saved := f.call(t, http.MethodPut, "/1/memory", memoryBody(t, "# 記憶\n喜歡簡短\n"))
	_, after := f.call(t, http.MethodGet, "/1/memory", "")

	content, err := os.ReadFile(filepath.Join(f.data, "agents", "1", ".brain", "MEMORY.md"))
	if before != `{"ok":true,"content":""}` || status != http.StatusOK || saved != `{"ok":true}` ||
		err != nil || string(content) != "# 記憶\n喜歡簡短\n" || after != `{"ok":true,"content":"# 記憶\n喜歡簡短\n"}` {
		t.Fatalf("before %s, save %d %s, file %q %v, after %s", before, status, saved, content, err, after)
	}
}

// Feature: agent 記憶檔
//
//	Scenario: 超過 64 KB 拒絕、檔案不變（agent-home: Agent memory file）
//	  Given 已有記憶檔的 agent
//	  When 存 70 KB；另一次剛好 64 KB
//	  Then 前者 400、檔案不變；後者成功
//
// spectra-scenario: agent-home / Too large
func Test_Controller_SaveMemory_RefusesTooLarge(t *testing.T) {
	custom := t.TempDir()
	f := newFixture(t, custom)
	path := filepath.Join(custom, ".brain", "MEMORY.md")
	writeFile(t, path, "原本")

	status, body := f.call(t, http.MethodPut, "/2/memory", memoryBody(t, strings.Repeat("a", 70*1024)))
	unchanged, _ := os.ReadFile(path)
	limit, _ := f.call(t, http.MethodPut, "/2/memory", memoryBody(t, strings.Repeat("a", 64*1024)))

	if status != http.StatusBadRequest || !strings.Contains(body, "64 KB") || string(unchanged) != "原本" || limit != http.StatusOK {
		t.Fatalf("%d %s, file %q, at limit %d", status, body, unchanged, limit)
	}
}

// Feature: agent 記憶檔
//
//	Scenario: 沒有這個編號回 404；自訂的家不見了不重建（agent-home: Agent memory file）
//	  Given 自訂家已被刪掉的 agent 2
//	  When 讀編號 9、存編號 2
//	  Then 404；400 且資料夾沒有被建立
func Test_Controller_Memory_UnknownAgentAndMissingHome(t *testing.T) {
	custom := t.TempDir()
	f := newFixture(t, custom)
	if err := os.RemoveAll(custom); err != nil {
		t.Fatal(err)
	}

	unknown, _ := f.call(t, http.MethodGet, "/9/memory", "")
	status, body := f.call(t, http.MethodPut, "/2/memory", memoryBody(t, "x"))

	if _, err := os.Stat(custom); unknown != http.StatusNotFound || status != http.StatusBadRequest || !os.IsNotExist(err) {
		t.Fatalf("unknown %d, save %d %s, home %v", unknown, status, body, err)
	}
}

// Feature: agent 記憶檔
//
//	Scenario: .brain 連到家外時讀寫都拒絕，家外不變也不新增檔案；連到家裡別處照常（agent-home: Agent memory file）
//	  Given .brain 是指到家外的 junction（裡面有或沒有 MEMORY.md），與指到家裡資料夾的 junction
//	  When 讀與寫記憶
//	  Then 家外的兩種都回 400 且回應沒有家外內容；家裡的讀寫成功
func Test_Controller_Memory_StaysInsideTheHome(t *testing.T) {
	for name, test := range map[string]struct {
		hasFile, isInside bool
	}{"outside with a memory file": {hasFile: true}, "outside without one": {}, "inside the home": {hasFile: true, isInside: true}} {
		t.Run(name, func(t *testing.T) {
			custom := t.TempDir()
			target := t.TempDir()
			if test.isInside {
				target = filepath.Join(custom, "notes")
				if err := os.MkdirAll(target, 0o750); err != nil {
					t.Fatal(err)
				}
			}
			file := filepath.Join(target, "MEMORY.md")
			if test.hasFile {
				writeFile(t, file, "secret")
			}
			link(t, target, filepath.Join(custom, ".brain"))
			f := newFixture(t, custom)

			read, content := f.call(t, http.MethodGet, "/2/memory", "")
			written, answer := f.call(t, http.MethodPut, "/2/memory", memoryBody(t, "changed"))

			stored, err := os.ReadFile(file)
			if test.isInside {
				if read != http.StatusOK || written != http.StatusOK || string(stored) != "changed" {
					t.Fatalf("read %d %s, write %d %s, file %q", read, content, written, answer, stored)
				}
				return
			}
			isUnchanged := (test.hasFile && string(stored) == "secret") || (!test.hasFile && os.IsNotExist(err))
			if read != http.StatusBadRequest || written != http.StatusBadRequest || strings.Contains(content, "secret") || !isUnchanged {
				t.Fatalf("read %d %s, write %d %s, file %q %v", read, content, written, answer, stored, err)
			}
		})
	}
}

// Feature: agent 家裡的 skill
//
//	Scenario: 列出家裡兩個位置的 SKILL.md，讀不了 frontmatter 的用資料夾名稱，使用者層級的不列（agent-home: Agent page shows home skills）
//	  Given 家裡有 .claude 的 crm-update、.agents 的 report 與沒有 frontmatter 的 plain、沒有 SKILL.md 的資料夾；使用者目錄另有 skill
//	  When 取 skill 清單
//	  Then 依名稱是 crm-update、plain、report
//
// spectra-scenario: agent-home / Project skill listed
func Test_Controller_Skills_ListsHomeSkillsOnly(t *testing.T) {
	custom, profile := t.TempDir(), t.TempDir()
	t.Setenv("USERPROFILE", profile)
	t.Setenv("HOME", profile)
	writeFile(t, filepath.Join(profile, ".claude", "skills", "global", "SKILL.md"), "---\nname: global\n---\n")
	writeFile(t, filepath.Join(custom, ".claude", "skills", "crm", "SKILL.md"), byteOrderMark+"---\r\nname: crm-update\r\ndescription: >\r\n  更新 CRM\r\n  的版本\r\n---\r\n# x\r\n")
	writeFile(t, filepath.Join(custom, ".agents", "skills", "weekly", "SKILL.md"), "---\nname: report\ndescription: 週報\n---\n")
	writeFile(t, filepath.Join(custom, ".agents", "skills", "plain", "SKILL.md"), "# 沒有 frontmatter\n")
	writeFile(t, filepath.Join(custom, ".agents", "skills", "empty", "note.md"), "x")
	f := newFixture(t, custom)

	status, body := f.call(t, http.MethodGet, "/2/skills", "")
	_, none := f.call(t, http.MethodGet, "/1/skills", "")

	listed := func(root, folder, name, description string) string {
		dot := map[string]string{"claude": ".claude", "agents": ".agents"}[root]
		return `{"root":"` + root + `","folder":"` + folder + `","name":"` + name + `","description":"` + description + `","path":` +
			encode(t, filepath.Join(custom, dot, "skills", folder, "SKILL.md")) + `}`
	}
	want := `{"ok":true,"skills":[` + listed("claude", "crm", "crm-update", "更新 CRM 的版本") + `,` + listed("agents", "plain", "plain", "") + `,` +
		listed("agents", "weekly", "report", "週報") + `]}`
	if status != http.StatusOK || body != want || none != `{"ok":true,"skills":[]}` {
		t.Fatalf("%d %s, default home %s", status, body, none)
	}
}

// Feature: agent 清單
//
//	Scenario: 清單依編號帶家與可存取專案（agent-home: Agents have a stable id and a home）
//	  Given 預設家的 agent 1 與自訂家的 agent 2
//	  When 取清單
//	  Then 兩筆依編號，home 是解析後的路徑
func Test_Controller_List_ResolvesHomes(t *testing.T) {
	custom := t.TempDir()
	f := newFixture(t, custom)

	status, body := f.call(t, http.MethodGet, "", "")

	first, second := encode(t, filepath.Join(f.data, "agents", "1")), encode(t, filepath.Join(f.data, "agents", "2"))
	want := `{"ok":true,"agents":[{"id":1,"name":"claude-code","home_dir":"","home":` + first + `,"default_home":` + first +
		`,"projects":[],"gitignore_warning":false},{"id":2,"name":"crm-devops","home_dir":` + encode(t, custom) + `,"home":` + encode(t, custom) +
		`,"default_home":` + second + `,"projects":[],"gitignore_warning":false}]}`
	if status != http.StatusOK || body != want {
		t.Fatalf("%d %s", status, body)
	}
}

// listedWarnings is the gitignore warning of every listed agent by name.
func listedWarnings(t *testing.T, f fixture) map[string]bool {
	t.Helper()
	status, body := f.call(t, http.MethodGet, "", "")
	var listed struct {
		Agents []struct {
			Name             string `json:"name"`
			GitignoreWarning bool   `json:"gitignore_warning"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(body), &listed); err != nil || status != http.StatusOK {
		t.Fatalf("%d %s %v", status, body, err)
	}
	warnings := map[string]bool{}
	for _, agent := range listed.Agents {
		warnings[agent.Name] = agent.GitignoreWarning
	}
	return warnings
}

// Feature: 記憶資料夾未忽略提醒
//
//	Scenario: 家在 git 工作樹且 .brain/ 未忽略才提醒，找不到 git 不提醒，不改任何檔案（agent-home: Agent page warns about an unignored memory folder）
//	  Given 是 git 工作樹的自訂家，沒有 .gitignore；另一個不是工作樹的預設家
//	  When 取清單；PATH 沒有 git 時再取；加上忽略後再取
//	  Then 依序是只有工作樹提醒、不提醒、不提醒；提醒時家裡沒有多出檔案
//
// spectra-scenario: agent-home / Git home without ignore
func Test_Controller_List_WarnsAboutUnignoredMemory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	custom := t.TempDir()
	if output, err := exec.Command("git", "-C", custom, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, output)
	}
	f := newFixture(t, custom)

	unignored := listedWarnings(t, f)
	entries, err := os.ReadDir(custom)
	if err != nil {
		t.Fatal(err)
	}
	var withoutGit map[string]bool
	t.Run("without git", func(t *testing.T) {
		t.Setenv("PATH", "")
		withoutGit = listedWarnings(t, f)
	})
	writeFile(t, filepath.Join(custom, ".gitignore"), ".brain/\n")
	ignored := listedWarnings(t, f)

	if !unignored["crm-devops"] || unignored["claude-code"] || withoutGit["crm-devops"] || ignored["crm-devops"] || len(entries) != 1 {
		t.Fatalf("unignored %v, without git %v, ignored %v, entries %v", unignored, withoutGit, ignored, entries)
	}
}

func skillBody(t *testing.T, name, description, body string) string {
	t.Helper()
	return encode(t, map[string]string{"name": name, "description": description, "body": body})
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// Feature: agent 家裡的 skill 管理
//
//	Scenario: 新增寫出 frontmatter 與內容；codex 的 agent 放 .agents，其他放 .claude（agent-home: Agent home skills can be managed）
//	  Given claude-code 與 codex 的 agent
//	  When 各新增 crm-report，再讀回
//	  Then 檔案在各自的 skills 資料夾，內容是 name、description 加本文；讀回相同；再新增同名被拒
//
// spectra-scenario: agent-home / Create a skill
func Test_Controller_CreateSkill(t *testing.T) {
	for kind, test := range map[string]struct {
		providerID int64
		folder     string
		root       string
	}{"claude-code": {1, ".claude", "claude"}, "codex": {5, ".agents", "agents"}} {
		t.Run(kind, func(t *testing.T) {
			custom := t.TempDir()
			f := newFixtureWithProvider(t, custom, test.providerID)
			request := skillBody(t, "crm-report", "出 CRM 週報: 摘要", "# 步驟\n1. 收資料\n")

			status, created := f.call(t, http.MethodPost, "/2/skills", request)
			_, read := f.call(t, http.MethodGet, "/2/skills/"+test.root+"/crm-report", "")
			duplicate, message := f.call(t, http.MethodPost, "/2/skills", request)

			path := filepath.Join(custom, test.folder, "skills", "crm-report", "SKILL.md")
			listed := `{"root":"` + test.root + `","folder":"crm-report","name":"crm-report","description":"出 CRM 週報: 摘要","path":` + encode(t, path) + `}`
			content := readFile(t, path)
			if status != http.StatusOK || created != `{"ok":true,"skill":`+listed+`}` ||
				content != "---\nname: crm-report\ndescription: '出 CRM 週報: 摘要'\n---\n\n# 步驟\n1. 收資料\n" ||
				read != `{"ok":true,"skill":`+listed+`,"body":"# 步驟\n1. 收資料\n"}` ||
				duplicate != http.StatusBadRequest || !strings.Contains(message, "同名") {
				t.Fatalf("%d %s\nfile %q\nread %s\nduplicate %d %s", status, created, content, read, duplicate, message)
			}
		})
	}
}

// Feature: agent 家裡的 skill 管理
//
//	Scenario: 不合規則的名稱與超過 64 KB 的內容被拒，不寫任何檔案（agent-home: Agent home skills can be managed）
//	  Given 空的家
//	  When 以 ../x、CRM Report、底線、保留裝置名、65 字的名稱，與 70 KB 的內容新增
//	  Then 都回 400，家裡沒有任何東西
//
// spectra-scenario: agent-home / Invalid name refused
func Test_Controller_CreateSkill_RefusesBadNameAndSize(t *testing.T) {
	custom := t.TempDir()
	f := newFixture(t, custom)
	requests := map[string]string{"large": skillBody(t, "big", "", strings.Repeat("a", 70*1024))}
	for _, name := range []string{"../x", "CRM Report", "a_b", "", "con", strings.Repeat("a", 65)} {
		requests[name] = skillBody(t, name, "d", "b")
	}

	for label, request := range requests {
		if status, body := f.call(t, http.MethodPost, "/2/skills", request); status != http.StatusBadRequest {
			t.Errorf("%q: %d %s", label, status, body)
		}
	}

	entries, err := os.ReadDir(custom)
	if err != nil || len(entries) != 0 {
		t.Fatalf("entries %v %v", entries, err)
	}
}

// Feature: agent 家裡的 skill 管理
//
//	Scenario: 儲存保留 frontmatter 的其他欄位與資料夾裡的其他檔案；改名搬資料夾；改成已有的名稱被拒（agent-home: Agent home skills can be managed）
//	  Given crm-update（帶 allowed-tools 與一支腳本）與 crm-rollback
//	  When 改說明與內容儲存；再改名 crm-deploy；再改名 crm-rollback
//	  Then 前兩次成功且欄位與腳本都在，第三次 400、兩個資料夾不變
func Test_Controller_SaveSkill(t *testing.T) {
	custom := t.TempDir()
	skills := filepath.Join(custom, ".claude", "skills")
	writeFile(t, filepath.Join(skills, "crm-update", "SKILL.md"), "---\nname: crm-update\ndescription: 舊\nallowed-tools: Bash\n---\n舊內容\n")
	writeFile(t, filepath.Join(skills, "crm-update", "run.ps1"), "x")
	writeFile(t, filepath.Join(skills, "crm-rollback", "SKILL.md"), "---\nname: crm-rollback\n---\nr\n")
	f := newFixture(t, custom)

	saved, _ := f.call(t, http.MethodPut, "/2/skills/claude/crm-update", skillBody(t, "crm-update", "新", "新內容"))
	kept := readFile(t, filepath.Join(skills, "crm-update", "SKILL.md"))
	renamed, body := f.call(t, http.MethodPut, "/2/skills/claude/crm-update", skillBody(t, "crm-deploy", "新", "新內容"))
	taken, _ := f.call(t, http.MethodPut, "/2/skills/claude/crm-deploy", skillBody(t, "crm-rollback", "新", "蓋掉"))

	want := "---\nname: crm-update\ndescription: 新\nallowed-tools: Bash\n---\n\n新內容\n"
	_, formerErr := os.Stat(filepath.Join(skills, "crm-update"))
	if saved != http.StatusOK || kept != want || renamed != http.StatusOK || !strings.Contains(body, `"folder":"crm-deploy"`) ||
		!os.IsNotExist(formerErr) || readFile(t, filepath.Join(skills, "crm-deploy", "run.ps1")) != "x" ||
		taken != http.StatusBadRequest || readFile(t, filepath.Join(skills, "crm-rollback", "SKILL.md")) != "---\nname: crm-rollback\n---\nr\n" {
		t.Fatalf("saved %d %q, renamed %d %s %v, taken %d", saved, kept, renamed, body, formerErr, taken)
	}
}

// Feature: agent 家裡的 skill 管理
//
//	Scenario: 刪除移除整個 skill 資料夾（agent-home: Agent home skills can be managed）
//	  Given crm-rollback 與 crm-update
//	  When 刪除 crm-rollback，再刪一次
//	  Then 只剩 crm-update；第二次 404
//
// spectra-scenario: agent-home / Delete a skill
func Test_Controller_DeleteSkill(t *testing.T) {
	custom := t.TempDir()
	skills := filepath.Join(custom, ".claude", "skills")
	writeFile(t, filepath.Join(skills, "crm-rollback", "SKILL.md"), "r")
	writeFile(t, filepath.Join(skills, "crm-update", "SKILL.md"), "u")
	f := newFixture(t, custom)

	status, body := f.call(t, http.MethodDelete, "/2/skills/claude/crm-rollback", "")
	again, _ := f.call(t, http.MethodDelete, "/2/skills/claude/crm-rollback", "")

	entries, err := os.ReadDir(skills)
	if err != nil || status != http.StatusOK || body != `{"ok":true}` || again != http.StatusNotFound || len(entries) != 1 || entries[0].Name() != "crm-update" {
		t.Fatalf("%d %s, again %d, entries %v %v", status, body, again, entries, err)
	}
}

// Feature: agent 家裡的 skill 管理
//
//	Scenario: 路徑不能離開家裡的 skills 資料夾（agent-home: Agent home skills can be managed）
//	  Given 家裡有一個指到家外資料夾的 junction skill
//	  When 以 ..、編碼的斜線、不認得的位置讀寫刪；對 junction skill 讀、存、刪
//	  Then 都被拒，家外的檔案與家裡的檔案不變
func Test_Controller_Skill_StaysInsideTheHome(t *testing.T) {
	custom, outside := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(custom, ".claude", "keep.md"), "keep")
	writeFile(t, filepath.Join(custom, "SKILL.md"), "home")
	writeFile(t, filepath.Join(outside, "SKILL.md"), "outside")
	skills := filepath.Join(custom, ".claude", "skills")
	if err := os.MkdirAll(skills, 0o750); err != nil {
		t.Fatal(err)
	}
	link(t, outside, filepath.Join(skills, "linked"))
	f := newFixture(t, custom)
	request := skillBody(t, "linked", "d", "changed")

	// "claude/.." never reaches the skill routes: the path is cleaned to the skill list
	for _, path := range []string{"claude/..%2F..", "claude/..%5C..", "claude/.. ", "claude/linked.", "other/linked", "claude/linked"} {
		escaped := strings.ReplaceAll(path, " ", "%20")
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			body := ""
			if method == http.MethodPut {
				body = request
			}
			if status, answer := f.call(t, method, "/2/skills/"+escaped, body); status == http.StatusOK {
				t.Errorf("%s %s: %d %s", method, path, status, answer)
			}
		}
	}

	if readFile(t, filepath.Join(outside, "SKILL.md")) != "outside" || readFile(t, filepath.Join(custom, "SKILL.md")) != "home" ||
		readFile(t, filepath.Join(custom, ".claude", "keep.md")) != "keep" {
		t.Fatal("a file changed")
	}
}

// Feature: agent 家裡的 skill
//
//	Scenario: 清單不讀也不列連到家外的 skill（agent-home: Agent home skills can be managed）
//	  Given 家裡的 skill、指到家外資料夾的 junction skill，以及整個指到家外的 .agents\skills
//	  When 取 skill 清單
//	  Then 只有家裡的那一個，回應沒有家外檔案的任何內容
func Test_Controller_Skills_LeavesOutLinksOutOfTheHome(t *testing.T) {
	custom, outside, shared := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(custom, ".claude", "skills", "local", "SKILL.md"), "---\nname: local\n---\n")
	writeFile(t, filepath.Join(outside, "SKILL.md"), "---\nname: secret-name\ndescription: secret-description\n---\n")
	writeFile(t, filepath.Join(shared, "deep", "SKILL.md"), "---\nname: shared-name\ndescription: shared-description\n---\n")
	link(t, outside, filepath.Join(custom, ".claude", "skills", "linked"))
	if err := os.MkdirAll(filepath.Join(custom, ".agents"), 0o750); err != nil {
		t.Fatal(err)
	}
	link(t, shared, filepath.Join(custom, ".agents", "skills"))
	f := newFixture(t, custom)

	status, body := f.call(t, http.MethodGet, "/2/skills", "")

	want := `{"ok":true,"skills":[{"root":"claude","folder":"local","name":"local","description":"","path":` +
		encode(t, filepath.Join(custom, ".claude", "skills", "local", "SKILL.md")) + `}]}`
	if status != http.StatusOK || body != want {
		t.Fatalf("%d %s", status, body)
	}
}

// link makes path a junction (a symbolic link elsewhere than Windows) to target.
func link(t *testing.T, target, path string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		return
	}
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", path, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, output)
	}
}
