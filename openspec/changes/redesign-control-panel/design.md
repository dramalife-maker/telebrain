## Context

主要介面為內嵌 src/settings/page.html，由 axum 的 loopback listener 提供；Tauri 視窗已使用 External URL。系統匣保留的 SettingsUrl 會在 setup 與正常模式更新。使用者已同意評估所提出的改善方向，並要求桌面與瀏覽器共用程式。

## Goals / Non-Goals

**Goals:** 保留八項工具與所有設定功能，改善設定操作、導覽、空白狀態、無障礙及窄視窗；加入明確的瀏覽器開啟入口。

**Non-Goals:** 不更換框架、不新增前端建置、不變更 API 或資料庫；不加入遠端存取、登入機制或虛構的子服務健康指標；不移除原生視窗。

## Decisions

### 共用 loopback 服務與瀏覽器入口

沿用 SettingsUrl 與 open crate，新增 TrayAction::OpenBrowser 及系統匣項目「在瀏覽器開啟」。每次點擊讀取當下 URL，在背景 thread 開啟預設瀏覽器，失敗以現有錯誤訊息框回報。相較另開一個 web process 或另做前端，此方案共用現有 listener 與資料，不產生額外服務。

### 響應式導覽與設定分組

保留深色及藍色強調，主要導覽加入品牌、工具群組；設定次導覽改為頁內橫向分頁。窄視窗主要導覽變為可水平捲動列，表單上下排列。以 CSS variables 統一顏色、邊框、圓角及字體；保留既有 DOM id 與 API 邏輯。Inbox 分成連線、摘要與保留、待辦目的地、白名單四組。

### 設定變更狀態與操作保護

以 collect() 的序列化快照比較目前值及最後成功讀取／儲存值。呈現未儲存、待套用、操作中與失敗狀態；儲存成功只記錄本次提交的快照，網路或驗證失敗保留內容。套用時若有未儲存變更，先儲存，成功後才 POST apply。套用回應不宣稱 Telegram 或 brain 已健康。關閉／重新整理透過 beforeunload 提醒；切換工具維持既有保留編輯內容行為。跨分頁更動先提醒重新整理，不覆寫本頁內容。

## Implementation Contract

- Browser launch: Windows 系統匣兩個入口共用同一 SettingsUrl，原生入口仍為 OpenSettings。setup 模式網址不得硬編碼。URL 尚未就緒時顯示提示；open 失敗顯示錯誤；新增動作不啟動第二個 runtime。
- Shared UI: 390、800、1280 CSS px 下，主要導覽、設定操作及表單均可達；橫向表格局部捲動。持續保留八項工具與 first-run 簡易模式。輸入密碼欄位使用共用樣式，動態欄位具備標籤。
- Settings: input/change 事件更新快照狀態；重複操作防止併發。儲存失敗不套用；套用失敗保留待套用狀態。網路失敗以頁內訊息顯示並恢復按鈕。beforeunload 只攔截尚未儲存變更。
- Accessibility: 導覽 aria-current、表單 label、錯誤 aria-invalid/aria-describedby、狀態 live region。排程抽屜開啟聚焦、Tab 不離開抽屜、關閉返回觸發元素。
- Verification: cargo test 驗證既有行為及瀏覽器入口；Node/Playwright 使用隔離的模擬 API 驗證視窗排版、設定狀態、失敗、重複提交、導覽保留值、空白狀態與標籤。Impeccable detect 與截圖檢查完成介面。
- Scope: 變更僅在共用頁面、tray 入口及其 main dispatch、說明文件與測試；未來遠端存取另行確認。

## Risks / Trade-offs

- 本機瀏覽器必須在程式運行時使用 → README 說明服務與視窗生命週期。
- 同時開多個介面可能覆寫設定 → BroadcastChannel 提醒本機其他分頁；API 尚無版本控制，跨來源網址之間仍以重新整理為操作約定。
- 套用可能改變 listener port → 成功後提供根據已儲存 MCP port 的重新連線入口；不把 apply 回應當成完整服務健康證明。
