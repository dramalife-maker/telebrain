# /api/models 刷新時硬編預設命令，忽視使用者實際設定

<tl;dr>
**何時要想起這則：**
實作任何需要「呼叫外部命令」的 API 或功能，尤其是涉及使用者可自訂的 CLI 工具路徑時。

**不要做：**
- 假設命令名稱總是某個預設值（如 `"kiro-cli"`）或在系統 PATH 上
- 實作新功能時不檢查是否已有現成的「取得使用者設定 + 退回預設值」的 pattern
- 把命令名稱硬編在程式碼裡而不是讀取配置

**要做：**
- 先查詢 codebase 是否已有 `effective_command()` 或類似的「尊重使用者設定」helper
- 在呼叫外部命令前，從 config 讀取使用者指定的命令路徑；找不到才用預設值
- 搜尋 `AgentConfig` 或 `EffectiveCommand` 等相關類型，理解現有設定架構

**意圖：**
讓使用者的配置真的被應用程式實際使用，而不是被程式碼裡的另一份預設值蓋過去。

**自問：**
- 有沒有使用者可設定的欄位用來指定這個命令？
- 我是否先檢查過 config 了？
</tl;dr>

## 使用者為何希望這樣改

使用者明確配置了 `config.yaml`，把某些 profile 的 `command` 欄位指到自訂路徑（例如：不在 PATH 上的本地執行檔、或別名），卻發現「刷新模型清單」功能完全無視這個設定，反而用了程式碼裡硬編的預設命令名稱，導致 spawn 失敗、快取永遠空白。

## 問題描述

`src/settings/handlers.rs` 的 `GET /api/models?profile=X&refresh=1` endpoint 在呼叫 CLI 去抓模型清單時，一律用硬編的預設命令名稱：
- `"kiro" => "kiro-cli"`
- `"cursor" => "cursor"`
- `"codex" => "codex"`

完全沒有檢查使用者在 `config.yaml` 裡針對該 profile 實際設定的 `command` 欄位（即 `AgentConfig.effective_command()`）。

如果使用者的 CLI 執行檔不在系統 PATH 上（常見，特別是 Windows），或刻意把 command 指到自訂路徑，刷新就會 silently 失敗（spawn 找不到執行檔），快取永遠是空的。

結果是：桌面 app 的模型下拉選單只剩下「目前已選的值」可以選，看起來像是壞掉的功能。

## 錯誤原因

實作這支 API 時，工程師假設所有使用者的 CLI 命令都跟預設值一樣、都在 PATH 上，沒有考慮到 `AgentConfig` 本來就設計了 `command` 覆寫欄位（給使用者自訂命令路徑用）。沒有把兩邊的設計串起來。

## 解決方法

在 `get_models` handler 裡，於呼叫 `profile.list_models()` 之前，先從 `Config::load()` 讀取設定檔，在 `config.agents` 裡找出以下條件都符合的 agent：
- `enabled == true`
- `profile` 欄位對應到目前要刷新的 profile 名稱

若找到就用它的 `effective_command()`；找不到才退回硬編的預設命令名稱。

程式碼改寫後應該是：
```rust
// 先試著從 config 讀取
let command = Config::load()
    .ok()
    .and_then(|config| {
        config.agents.iter()
            .find(|a| a.enabled && a.profile == profile_name)
            .map(|a| a.effective_command())
    })
    .unwrap_or_else(|| get_default_command(profile_name).to_string());

profile.list_models(&command).await
```

## 標根本原因

設計層面：API 層和配置層沒有耦合；實作者沒有 review 既有的 config 結構就直接寫新 API。
