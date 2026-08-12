## Context

telebrain 的設定完全靠手寫 `config.yaml`，`src/config.rs` 已有完整的 serde 結構（含 `McpConfig` 的 host/port）。程式內建 `rmcp` streamable HTTP server（axum），`src/main.rs` 啟動時會等 MCP port 就緒，port 被佔用時啟動失敗。發佈給一般使用者需要圖形化設定與即時驗證。相依脈絡：tray change（`add-windows-tray-mode`，parked）定義了常駐模式與錯誤對話框；brain-session-reload 已有 process 內重建 brain session 的先例。

## Goals / Non-Goals

**Goals:**

- 瀏覽器設定頁：讀取、編輯、驗證、寫回 `config.yaml`
- 設定缺失/無效或 port 被佔用時仍能進入設定頁（設定模式）
- 套用設定後 process 內重建完整 runtime，不需手動重開
- 只綁定 127.0.0.1

**Non-Goals:**

- 獨立桌面 app、前端 build 管線、多使用者/權限
- 取代 YAML 手改、保留 YAML 註解的寫回
- 修改 tray change 已定案的行為

## Decisions

### 設定頁由內建 server serve，單檔 HTML 內嵌

頁面是單一 HTML（vanilla JS，無框架），以 `include_str!` 編進 binary，不引進 npm/bundler。API 走同 origin 的 REST 端點。

- 否決 Tauri/Electron：多一層 process 管理與打包管線，對「改幾個欄位」的需求過重。
- 否決前端框架 + build step：repo 目前是純 Rust，為一個設定頁引進 JS toolchain 不成比例。

### 設定頁路由掛在 MCP server 同一 axum instance；異常時用 ephemeral port 起設定模式

正常路徑：設定頁路由（`GET /settings` 與 `/settings/api/*`）掛在既有 MCP server 的 axum instance，不另開 port——port 正是使用者要設定的東西，多開一個固定 port 只會多一個衝突點。

異常路徑（設定模式）：設定檔缺失/解析失敗、或 MCP port 被佔用時，改在 127.0.0.1 的 ephemeral port（`port 0`，OS 指派）啟動只含設定路由的 listener，實際 URL 寫入 log，tray 模式同時以對話框呈現。此時完整 runtime（Telegram polling、brain、scheduler）不啟動。

### 設定寫回會正規化 YAML，寫入前先備份

serde_yaml 寫回會遺失註解與格式。第一版接受正規化，但寫入前將原檔複製為 `config.yaml.bak`；UI 在儲存按鈕旁明示註解會遺失且有備份。保留註解的 YAML round-trip 編輯列入未來選項，不在本版。

### 套用設定在 process 內重建 runtime

「套用並重啟」把新設定寫回後，在同一 process 內執行現有收工序列（brain、backends、polling）再以新 Config 重建 `App`，沿用 brain-session-reload 證明可行的 process 內重建模式；不重啟 process本身。重建失敗時回報錯誤並回到設定模式，不殺 process。

### 只綁定 127.0.0.1，不做認證

單人本機工具，設定頁 listener 一律綁定 127.0.0.1（即使 `McpConfig.host` 設成其他值，設定模式 listener 也只綁 loopback）。不加 token/登入：能觸及 loopback 的本地 process 本就能直接讀寫 config 檔，認證是假防線。

### API 形狀

- `GET /settings`：設定頁 HTML
- `GET /settings/api/config`：目前設定（secret 欄位如 Telegram token 以遮罩回傳，有設定值時不回傳明文）
- `PUT /settings/api/config`：驗證並寫回（含 port 可用性檢查）；遮罩未動的 secret 欄位保留原值
- `POST /settings/api/check-port`：即時檢查指定 host/port 是否可綁定
- `POST /settings/api/apply`：套用目前設定檔並重建 runtime，回傳成功或失敗摘要

## Implementation Contract

**行為**

- 設定完整且 port 可用：正常啟動完整 runtime，設定頁掛在 MCP server 同 port 的 `/settings`。
- 設定缺失/無效或 port 被佔用：進入設定模式，ephemeral port 起設定 listener，URL 出現在 log（tray 模式另跳對話框），Telegram/brain/scheduler 不啟動。
- 設定模式儲存有效設定並套用：完整 runtime 在同一 process 內啟動，設定頁改掛到正式 MCP port。
- 套用後 runtime 重建失敗：錯誤摘要顯示在設定頁，process 存活並留在設定模式。

**介面**

- HTTP 端點如上「API 形狀」；設定模式 listener 綁 127.0.0.1:0。
- 檔案：寫回目標為啟動時決定的 config 路徑；寫入前產生同目錄 `.bak` 備份。
- Secret 遮罩：API 回傳以固定字串（如 `__KEEP__`）表示「已有值、未變更」，PUT 收到該值時保留原設定。

**失敗模式**

- 寫回驗證失敗（port 被佔、必填缺漏、型別錯誤）：HTTP 400，回傳逐欄位錯誤，不寫檔。
- 套用後 runtime 啟動失敗：回傳錯誤摘要，process 留在設定模式。
- 設定檔在 runtime 期間被手改：不重載，下次 apply 才生效。

**驗收方式**

- 單元測試：設定驗證（port 可用性、必填、secret 遮罩保留）、YAML 寫回含備份。
- 手動驗證：四條行為路徑各走一次（正常啟動、port 衝突進設定模式、設定模式修復後套用、套用失敗回到設定模式）。

**範圍邊界**

- In scope：`src/settings/mod.rs` 新模組、`src/main.rs` 兩段式啟動、`src/config.rs` 驗證與寫回、`src/mcp/server.rs` 路由掛載。
- Out of scope：tray 選單整合（tray change 落地後另議）、安裝包、保留註解的 YAML 寫回、認證。

## Risks / Trade-offs

- 註解遺失會讓依賴 `config.example.yaml` 風格註解的使用者困惑 → 寫入前備份 + UI 明示。
- Process 內重建 runtime 若有資源洩漏（舊 session 沒收乾淨）會累積 → 套用走既有收工序列，不新寫一套。
- 設定模式與正常模式的 listener 生命週期交錯（ephemeral → 正式 port 移交）容易出錯 → 狀態機只允許「設定模式 → 正常模式」單向轉換，反方向一律重開 process。
- 瀏覽器會記住遮罩後的表單值 → PUT 對遮罩 secret 的語意（`__KEEP__`）在 API 層強制處理，不依賴前端。
