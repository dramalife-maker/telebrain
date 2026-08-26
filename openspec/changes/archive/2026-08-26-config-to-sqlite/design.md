## Context

執行期設定今日由 `Config::load`／`Config::save` 讀寫 YAML；SQLite 已承載 projects、memories、sessions、agent_models。設定 UI 對操作者不提 YAML，但 API 仍以檔案為真相來源（含 `.bak`）。桌面／tray 預設路徑綁在 `config.yaml`。

本 change 把執行期設定遷入同一顆 DB，CLI／tray 只負責指出 DB 路徑。

## Goals / Non-Goals

**Goals:**

- SQLite 為執行期設定唯一來源：`app_settings`、`chat_allowed`、`agents`
- 啟動組裝記憶體 `Config` 後沿用既有驗證規則
- 設定 API 讀寫 Store；`source` 改為 `store`｜`template`
- 既有 YAML 一次性 import；之後不再讀寫 YAML
- tray／CLI 預設與參數改為 DB 路徑

**Non-Goals:**

- OS keychain／secret 加密 at-rest
- 長期 YAML↔SQLite 雙寫
- 把 DB 路徑存進 SQLite
- 重做設定 UI 版面（僅改後端契約與文案中的「檔案」語意）
- 合併 `agent_models` 與 `agents`

## Decisions

### Decision: 三表 schema（純量 + allowlist + agents）

採用討論結論：`app_settings`（`id=1` 單列）、`chat_allowed`（`user_ids_json`／`thread_ids_json`）、`agents`（`args_json` NULL = profile 預設）。

Alternatives: 單列 `config_json` blob（遷移快、部分更新與驗證較弱）；全正規化 user／thread 子表（General 的 NULL 語意麻煩）。

### Decision: CLI 位置參數改為資料庫路徑

`telebrain [db-path]`／`telebrain --tray [db-path]`。省略時：前景模式用 cwd 相對 `telebrain.db`；tray 用 `%APPDATA%\telebrain\telebrain.db`。

Alternatives: 另加 `--db` 並保留 YAML 參數（雙路徑易混淆）；固定唯一全域路徑不可覆寫（不利開發／多實例）。

### Decision: API `source` 使用 `store`｜`template`；移除 `database` 欄位

GET／PUT 的 `config` JSON 不再含 `database`。有完整可載入設定時 `source` 為 `store`；尚未初始化或損毀需重建時為 `template`。儲存以交易覆寫設定列，不再寫 `.bak`。

### Decision: YAML 一次性遷移

開啟目標 DB 並套用 schema 後：若 `app_settings` 尚無列，且同目錄（或 CLI 明確給定的舊路徑旁）存在可解析的 `config.yaml`，則 import 後寫入三表；成功後執行期不再讀該 YAML。Import 失敗則進 template／setup，並留下非空 `notice`（操作者可見字串仍不得提 YAML 檔名）。

### Decision: 單一 seam — Store 組裝 Config

`Store`（或薄 Settings 模組）負責 load／save／migrate；其餘模組只吃記憶體 `Config`。不保留長期 YAML adapter。

## Implementation Contract

**Behavior**

- 無有效設定列 → setup／template 流程（與今日缺檔等價）
- 儲存通過驗證 → 設定列原子更新；重啟後新值生效（既有 apply／restart 契約不變）
- bypass 開機值來自 `app_settings.permissions_bypass_default`
- secret 遮罩與 `__KEEP__` 保留語意不變

**Interface / data shape**

- 表：`app_settings`、`chat_allowed`、`agents`（欄位見討論稿；`thread_ids_json` NULL = 不限制 topic）
- `GET /settings/api/config`：`ok`、`source`（`store`｜`template`）、`notice`、`config`（無 `database`）
- CLI：位置參數 = DB 路徑

**Failure modes**

- 驗證失敗：不寫入；回傳既有 per-field errors
- Import 失敗：不寫入半套設定；回 template + notice
- DB 無法開啟：與今日無法載入設定同等級失敗／setup

**Acceptance criteria**

- Store round-trip 測試涵蓋純量、allowlist JSON（含 General `null`）、agents `args_json` NULL vs `[]`
- 設定 API 測試：`source` store／template、遮罩、無 `.bak`、無 `database` 欄位
- tray 預設路徑測試改指向 `telebrain.db`
- `cargo test` 相關模組通過

**Scope boundaries**

- In：schema、Store 讀寫、啟動載入、設定 API、CLI／tray 路徑、YAML import、規格與 README／範本調整
- Out：keychain、UI 大改、agent_models 重構

## Risks / Trade-offs

- [BREAKING CLI] 舊腳本傳 `config.yaml` → Mitigation：文件與 CHANGELOG 標明；可選偵測副檔名為 yaml 時嘗試當遷移來源並寫入同目錄 db（實作時若成本低可做，非必須）
- [半套 import] → Mitigation：單一交易寫入三表
- [操作者誤刪 DB] → Mitigation：與誤刪 yaml 同等；不做自動雲端備份

## Migration Plan

1. 使用者升級後以新 CLI 啟動（或 tray 預設 DB）
2. 若旁有舊 `config.yaml` 且 DB 尚無設定 → 自動 import
3. 確認設定頁／機器人行為後可自行刪除 YAML
4. Rollback：保留舊二進位 + YAML；新 DB 設定列可忽略

## Open Questions

（無 — 討論已收斂）
