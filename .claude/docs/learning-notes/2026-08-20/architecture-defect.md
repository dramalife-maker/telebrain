# 配置層與 API 層未耦合：多重事實來源問題

<tl;dr>
**何時要想起這則：**
設計新 API 或 handler，特別是涉及調用系統指令、工具、或外部程式時。在寫程式碼前，檢查是否已有專門管理該設定的層（如 `Config` struct）。

**不要做：**
- 在 API 層裡硬編預設值，同時有另一層（config）也管理相同或相關的設定
- 實作新功能時跳過「審視現有架構」的步驟，直接假設某個值的來源
- 重複定義同一個概念的預設值（例如 default command 既在 API handler 定義，也在 config 定義）

**要做：**
- 實作之前先 grep 或 codegraph 查找現有的「取得使用者設定」pattern（如 `effective_command()`、`Config::load()`）
- 把所有「使用者可能想改」的值都收斂到一個配置系統
- API 層依賴 config 層，不是獨立維護一份預設值

**意圖：**
避免「多重事實來源」（Multiple Sources of Truth）問題，確保使用者的配置在整個應用棧都被實際使用。

**自問：**
- 這個值在別的地方也有定義嗎？
- 我應該讀 config 還是 hardcode？
</tl;dr>

## 架構問題：Multiple Sources of Truth

系統中存在兩個獨立的「命令預設值」來源：

1. **Config 層**（`AgentConfig`）：
   - `command` 欄位允許使用者指定自訂命令路徑
   - `effective_command()` method 實現「使用者值 或 系統預設值」的邏輯

2. **API 層**（`src/settings/handlers.rs`）：
   - 硬編一份預設值映射（`"kiro" => "kiro-cli"`）
   - 完全無視 config 層的設定

結果：同一個概念（「執行 kiro 模型列表時用什麼命令」）有兩個互不相知的事實來源。

## 分層設計缺陷

在乾淨的分層架構中：

```
┌─────────────────────────────────────────┐
│  API Layer (handlers)                   │
│  - 負責：請求/回應、驗證、路由         │
│  - 不負責：決定「什麼是預設」           │
└──────────┬──────────────────────────────┘
           │ 依賴
           ▼
┌─────────────────────────────────────────┐
│  Config Layer (AgentConfig, Config)     │
│  - 負責：管理所有使用者可設定的值       │
│  - 提供：有預設值的 getter method        │
└─────────────────────────────────────────┘
```

但現在的實作是：

```
┌──────────────────────────┐
│  API Layer               │
│  hardcode: kiro => cli   │ ◄─ 事實來源 #1
└──────────────────────────┘

┌──────────────────────────┐
│  Config Layer            │
│  effective_command()     │ ◄─ 事實來源 #2
└──────────────────────────┘
```

## 根本原因：審查不足

- 實作 `/api/models` 時沒有充分了解現有配置系統的設計意圖
- 沒有尋找相似功能的既有實作（「別的 API 是怎麼取得 command 的？」）
- 認為「新 API」就應該有自己的一套預設值邏輯

## 修復方向

API 層應該成為配置層的「消費者」，而不是「另一個決策者」：

```rust
// ❌ 現在（架構缺陷）
fn get_models_handler(profile: &str) -> Result {
    let cmd = match profile {
        "kiro" => "kiro-cli",  // 硬編，無視 config
        _ => return Err(...),
    };
    profile.list_models(cmd).await
}

// ✅ 應該
fn get_models_handler(profile: &str) -> Result {
    let config = Config::load()?;
    let agent = config.agents.iter()
        .find(|a| a.enabled && a.profile == profile)?;
    let cmd = agent.effective_command();  // 信任 config 層
    profile.list_models(&cmd).await
}
```

## 相關檔案與影響

- `src/settings/handlers.rs` - API 層（問題所在）
- `src/config.rs` - Config 層（被忽視）
- `src/agents/profiles/*.rs` - 實際執行命令的地方（收不到正確的命令）
