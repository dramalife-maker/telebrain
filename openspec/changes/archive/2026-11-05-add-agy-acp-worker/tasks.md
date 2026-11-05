## 1. Agent Profile 與核心型別

- [x] 1.1 建立 `src/agents/profiles/agy.rs` 實作 `AgyProfile`，落實 `ACP Adapter Command and Defaults for Antigravity`、`Session Mode Mapping and Bypass Permission Flags` 與 `Worker session with Antigravity supports prompt, mode, and permission asks`，在 `SessionMode::Bypass` 時自動注入 `--dangerously-skip-permissions` 旗標；以單元測試驗證 mode id 與 spawn args 行為；驗證 `cargo test --lib agents::profiles::agy`。
- [x] 1.2 實作 `parse_agy_models` 與 `AgyProfile::list_models`，落實 `Antigravity profile lists available models from CLI` 與 `Model Discovery and Effort Configuration`，解析 `agy models` 的 Tab 分隔輸出；以單元測試驗證模型 ID 與標籤解析；驗證 `cargo test --lib agents::profiles::agy::tests`。
- [x] 1.3 在 `AgentProfileName` 列舉新增 `Agy`（名稱為 `"agy"`），預設指令 `agy-acp` 與預設空參數，落實 `Antigravity CLI can be configured as an enabled worker`，更新 `src/agents/profiles/mod.rs`、`src/agents/resolve.rs` 與 `src/db/settings.rs`；以單元測試驗證設定檔與資料庫序列化/反序列化；驗證 `cargo test --lib config::tests` 與 `cargo test --lib db::settings::tests`。

## 2. 設定 API、Web 控制台與文件整合

- [x] 2.1 在 `src/settings/handlers.rs` 的 `KNOWN_PROFILES` 加入 `"agy"`，使 `GET /api/models?profile=agy` 能正確觸發 CLI 刷新與快取，落實 `Model list API is loopback REST` 與 `Settings API and Control Panel Integration`；以單元測試驗證未知與已知 profile 行為；驗證 `cargo test --lib settings::tests`。
- [x] 2.2 在 `src/settings/page.html` 的 Profile 下拉清單與 Model Catalog 區塊加入 `agy` 卡片，並同步更新 `README.md` 與 `config.example.yaml` 說明前置條件；驗證全專案 `cargo test --lib`、`cargo clippy --lib -- -D warnings` 與 `spectra analyze` 全數通過。
