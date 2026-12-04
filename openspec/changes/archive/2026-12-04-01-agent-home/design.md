## Context

agents 以名稱為主鍵；`sessions.agent` 以外鍵引用 `agents(name)`（ON UPDATE CASCADE、ON DELETE SET NULL），排程 `agent_type`、追蹤事項 `agent_type`、`inbox_advice_sessions.agent`、`app_settings` 的 `brain.agent` 以名稱文字引用、沒有外鍵。設定存檔 `saveProvidersAndAgents` 以名稱 upsert、刪除不在設定中的名稱，所以沒有真正的改名。

## Goals / Non-Goals

**Goals:** 不變的 agent 編號與家；記憶檔位置；可存取專案清單；改名保留身分；Agent 頁設定與檢視。

**Non-Goals:** session 工作目錄與權限（第二份）；排程與追蹤事項（第三份）；中央 skill 庫。

## Decisions

### agent 編號與重建

依 dev:dba：重建 agents 為

```sql
CREATE TABLE agents (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
  model TEXT, effort TEXT, good_at TEXT NOT NULL DEFAULT '', enabled INTEGER NOT NULL DEFAULT 1,
  home_dir TEXT NOT NULL DEFAULT '' CHECK (home_dir = '' OR home_dir GLOB '/*' OR home_dir GLOB '[A-Za-z]:[/\]*')
)
```

既有列的 id 取原 rowid，`sqlite_sequence` 隨之設定；AUTOINCREMENT 保證刪除後不重用。agents 被 `sessions.agent` 引用，`rebuildTable` 會拒絕，須比照 `forbidKiroKind`：先重建 sessions 移除該外鍵，重建 agents，再重建 sessions 補回外鍵並重建 `idx_sessions_conversation`。

### agent_projects

```sql
CREATE TABLE IF NOT EXISTS agent_projects (
  agent_id   INTEGER NOT NULL REFERENCES agents(id)   ON DELETE CASCADE,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  PRIMARY KEY (agent_id, project_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_agent_projects_project ON agent_projects (project_id);
```

在 agents 重建之後建立。搬移既有話題綁定：

```sql
INSERT OR IGNORE INTO agent_projects (agent_id, project_id)
SELECT a.id, s.project_id FROM sessions s
JOIN agents a ON a.name = s.agent JOIN projects p ON p.id = s.project_id
WHERE s.project_id IS NOT NULL AND s.agent IS NOT NULL;
```

agent 為 NULL 的 session（用預設大腦 agent）的配對併入目前 `brain.agent` 對應的 agent。

### 家的解析

- `home_dir` 空白：`<資料庫所在資料夾>\agents\<id>\`，需要時建立。
- 自訂：去頭尾空白後須為絕對路徑且資料夾存在；不存在時存檔被拒並回欄位錯誤。
- 記憶檔：`<家>\.brain\MEMORY.md`，讀取時不存在視為空內容；寫入時建立 `.brain` 資料夾。

### 改名

設定 API 的 agent 帶 `id`。存檔以 id 比對：新增（沒有 id）、更新（id 存在）、刪除（設定中缺少的 id）。名稱改變時，同一交易內更新 `agents.name`（sessions 由外鍵串聯）、`schedules.agent_type`、`followups.agent_type`、`inbox_advice_sessions.agent`、`app_settings` 的 `brain.agent`。存檔不得把設定中未帶的 `home_dir` 清空（依 dev:dba：upsert 排除 id 與未提供的 home_dir）。

### Agent 頁

- 「家」欄位：留空顯示預設路徑作為提示。
- 「可存取專案」：列出啟用中的專案勾選；存檔寫入 agent_projects。
- 「Skill」：列出家裡 `.claude/skills/*/SKILL.md` 與 `.agents/skills/*/SKILL.md` 的 name 與 description（frontmatter），不列全域；可新增、編輯、刪除，在右側抽屜編輯（版面見 `dist/proto/agent-e.html`）。
- 「記憶」：一列顯示 `MEMORY.md` 摘要與大小，點擊在右側抽屜編輯存檔（上限 64 KB）。
- 家是 git 工作樹且 `git check-ignore -q .brain/MEMORY.md` 判定未被忽略時，顯示「建議在 .gitignore 加上 .brain/」；找不到 git 時不提示。

API：`GET/PUT /settings/api/agents/{id}/memory`；`GET/POST /settings/api/agents/{id}/skills`（列表、新增）；`GET/PUT/DELETE /settings/api/agents/{id}/skills/{claude|agents}/{folder}`（讀取、儲存、刪除）；agent 列表回傳 `id`、`home_dir`、`home`（解析後路徑）、`default_home`、`projects`（專案 id 陣列）、`gitignore_warning`。

## Implementation Contract

**Behavior**：新增 agent 配發新編號；改名後編號、家、記憶檔、專案清單不變，排程與大腦設定仍指向它；Agent 頁可設定家與專案、看 skill、改記憶檔。

**Failure modes**：自訂家不存在 → 欄位錯誤不存檔；記憶檔超過 64 KB → 拒絕；讀 skill 清單時無法解析的 SKILL.md 以資料夾名稱列出。

**Acceptance criteria**：migration 測試（DBA 清單：id 等於原 rowid、sequence 正確、刪最大後新增取得新 id、agent_projects 配對正確且無重複、sessions.agent 外鍵仍在且改名串聯、foreign_key_check 為空、列數相符、Up 兩次無變化、home_dir 相對路徑被拒）；repository 測試（改名交易更新所有引用、刪除 agent 串聯刪除 agent_projects、未提供 home_dir 不被清空）；controller 測試（記憶檔讀寫與上限、skill 清單）；`scripts/test-views.cjs`（家欄位、專案勾選、skill 清單、記憶檔編輯、gitignore 提醒）。

**Scope**：In：資料表、存檔、家解析、記憶檔與 skill API、Agent 頁、`.gitignore` 的 `/agents/`。Out：session cwd 與權限、排程與追蹤事項欄位。

## Risks / Trade-offs

- [刪除再以同名新增會得到新編號與新家] → Agent 頁刪除確認文字說明。
- [本份上線後、第二份上線前，家與記憶檔已可設定但 session 尚未使用] → 依序派工，三份一起歸 v0.16.0。

## Migration Plan

單一 migration，依 DBA 順序：sessions 去外鍵重建 → agents 重建 → 建 agent_projects → 搬移配對 → sessions 補回外鍵重建；每步以 `pragma_table_info` 判斷是否已完成；執行前既有備份機制照常。無安全的降級路徑。
