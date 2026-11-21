# Windows 平台特性：GUI 應用 spawn 子行程的可見性問題

<tl;dr>
**何時要想起這則：**
在 Windows 上開發或測試桌面應用（特別是 Tauri），尤其是涉及調用外部 CLI/主控台程式時。

**不要做：**
- 假設子行程的可見性在所有平台都相同
- 只在 Linux/macOS 上驗證 GUI 應用與 CLI 工具的集成
- 不考慮「使用者看到的是什麼」就直接 ship 到 Windows 用戶

**要做：**
- 了解 Windows 進程創建的 creation flags（特別是 `CREATE_NO_WINDOW`、`CREATE_NEW_CONSOLE`）
- 在 Windows 上實際測試 GUI 應用 + CLI 工具的組合
- 查詢 `std::os::windows::process::CommandExt` 及相關平台 API

**意圖：**
對 Windows 進程管理機制建立正確的認知，知道「呼叫 CLI 不代表自動無頭」。

**自問：**
- 這個工作有 Windows 專用的平台 API 嗎？
- 我有在 Windows 上測試過嗎？
</tl;dr>

## Windows 進程創建的平台特性

在 Windows 上，`CreateProcess` API 接受 `dwCreationFlags` 參數，控制新行程的行為。常見的旗標：

| 旗標 | 效果 | 適用場景 |
|------|------|--------|
| 0（預設） | 新行程繼承父行程的主控台視窗 | 互動式命令列工具 |
| `CREATE_NO_WINDOW` (0x08000000) | 新行程沒有主控台視窗，背景運行 | GUI 應用內部調用的無頭 CLI |
| `CREATE_NEW_CONSOLE` | 新行程開啟一個新的主控台視窗 | 需要獨立主控台的工具 |

## 為什麼 GUI 應用會閃現視窗

Tauri（基於 Windows 原生 API）spawn 子行程時，Rust 標準庫的 `std::process::Command` 或 `tokio::process::Command` 預設不設置任何 creation flags。這導致新行程使用預設行為——即「繼承父行程的主控台設定」。

對於 GUI 應用（Tauri），技術上沒有主控台，但 Windows 仍會為子行程分配一個臨時主控台視窗，使用者就會看到這一閃。

## 解決方案：使用平台特定 API

Rust 提供了 `std::os::windows::process::CommandExt` trait，可以在 `#[cfg(windows)]` 下設置 creation flags：

```rust
#[cfg(windows)]
use std::os::windows::process::CommandExt;

#[cfg(windows)]
let cmd = tokio::process::Command::new("some-cli")
    .creation_flags(0x08000000) // CREATE_NO_WINDOW
    .spawn()?;
```

## 相關知識

- Rust 標準庫文檔：`std::os::windows::process::CommandExt`
- Windows API：`CreateProcess` dwCreationFlags 文檔
- Tauri 在 Windows 上的進程管理
