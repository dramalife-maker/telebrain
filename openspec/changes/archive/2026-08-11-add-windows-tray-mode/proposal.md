## Why

telebrain 是長駐型 Telegram gateway，但目前只能以 console 前景程式執行；要發佈給其他使用者時，關掉視窗就等於關掉程式，沒有適合一般使用者的常駐型態。需要一個收進系統匣、開機可自啟、從選單明確結束的 Windows 常駐模式，作為後續安裝包發佈的基礎。

## What Changes

- 新增 Windows 系統匣（tray）常駐模式：啟動後顯示 tray 圖示與選單（開啟設定檔、開啟 log 目錄、結束程式）
- 新增 `--tray` CLI flag 切換常駐模式；不帶 flag 時維持現行前景 console 模式，開發體驗不變
- tray 模式強制單一實例：重複啟動時新行程顯示「已在執行中」對話框後結束，不並存兩個 telebrain
- tray 選單選「結束」時執行 graceful shutdown（收 brain session、停 Telegram polling、關 MCP server），不是直接 kill process
- tray 模式無 console 視窗，tracing 輸出改寫入 log 檔；前景模式維持寫 stdout
- 新增「登入時自動啟動」能力（HKCU Run registry key，per-user，不需 admin 權限）

## Non-Goals

- 不做 Windows Service / SCM 整合；常駐語意就是 tray 程式，退出即真正結束
- 本 change 不含 MSI 安裝包與 cargo-dist 發佈管線，安裝包另立 change
- 不支援 macOS / Linux tray，首期只涵蓋 Windows
- 不做自動更新機制

## Capabilities

### New Capabilities

- `windows-tray-mode`: Windows 系統匣常駐模式，涵蓋 tray 圖示與選單、單一實例、graceful shutdown、檔案 log 輸出、登入時自動啟動

### Modified Capabilities

（無）

## Impact

- Affected specs: 新增 `windows-tray-mode`
- Affected code:
  - New: `src/tray/mod.rs`（tray 圖示、選單、事件迴圈、單一實例、自動啟動 registry 操作）
  - Modified: `src/main.rs`（CLI 參數解析、依模式分流啟動路徑、graceful shutdown 掛點）、`Cargo.toml`（新增 tray-icon、tao、tracing-appender、windows-sys 依賴）
  - Removed: （無）
