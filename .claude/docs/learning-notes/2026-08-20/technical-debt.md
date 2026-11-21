# Windows GUI 行程 spawn 主控台程式需加 CREATE_NO_WINDOW flag

<tl;dr>
**何時要想起這則：**
修改 `src/agents/profiles/` 內的模型列表功能，或任何在桌面 app（Tauri）內調用外部 CLI 工具的地方。

**不要做：**
- 直接用 `tokio::process::Command::new(command)` 呼叫 CLI 子程序而不考慮平台特性
- 假設所有開發環境行為都能代表 Windows 最終使用者體驗
- 在 code review 時看到 GUI 行程 spawn CLI 的程式碼但忽略掉沒有 `creation_flags` 設定的問題

**要做：**
- 建立共用的 `no_window_command()` helper（在 `src/agents/profile.rs`），用 `#[cfg(windows)]` 加上 `std::os::windows::process::CommandExt::creation_flags(CREATE_NO_WINDOW)`
- 在所有需要 spawn 主控台/CLI 子行程的地方都改用這個 helper
- Code review 時主動檢查：「這裡是桌面 app 嗎？有沒有 spawn 外部 CLI？有沒有加 flag？」

**意圖：**
使用者發現桌面 app 打開時閃現 cmd 視窗，希望 GUI 體驗乾淨、不要有作業系統層面的實作細節外洩給使用者。

**自問：**
- 我們是在 GUI 應用（Tauri）內呼叫 CLI 嗎？
- 這個 CLI 是主控台程式嗎？
</tl;dr>

## 問題描述

telebrain 桌面 app（Tauri GUI）在呼叫 `src/agents/profiles/kiro.rs`、`cursor.rs`、`codex.rs` 的 `list_models()` 時，用 `tokio::process::Command::new(command)` spawn 子行程去列模型清單，但這些 CLI 是主控台程式。在 Windows 上，GUI 子系統 spawn 主控台程式時，若沒有帶 `CREATE_NO_WINDOW` (0x08000000) creation flag，作業系統會短暫彈出一個 cmd.exe 視窗再消失。使用者會看到桌面 app 一開就閃一下黑視窗。

## 錯誤原因

實作 `list_models()`（來自 change: profile-model-list-cache）時，工程師只在 Unix/一般情境下驗證行為，沒考慮到 Windows GUI 行程 spawn console 程式的這個平台特性。

## 解決方法

在 `src/agents/profile.rs` 建立共用 helper：

```rust
#[cfg(windows)]
use std::os::windows::process::CommandExt;

fn no_window_command(command: &str) -> tokio::process::Command {
    let mut cmd = tokio::process::Command::new(command);
    #[cfg(windows)]
    {
        cmd.creation_flags(0x08000000); // CREATE_NO_WINDOW
    }
    cmd
}
```

三個 profile 的 `list_models()`（kiro.rs/cursor.rs/codex.rs）改用這個 helper 取代直接 `tokio::process::Command::new(command)`。

## 技術債處理

- 優先度：高（影響 Windows 使用者體驗）
- 分類：平台相關、工具集成
- 相關檔案：src/agents/profile.rs, src/agents/profiles/kiro.rs, src/agents/profiles/cursor.rs, src/agents/profiles/codex.rs
