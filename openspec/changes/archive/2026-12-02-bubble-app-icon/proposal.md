## Why

擁有者 2026-12-02 決定換掉現在的章魚圖示（紫色、亮面細節，16 px 會糊，顏色也和控制台主色 `#2449D8` 不搭）。選定「泡泡寶寶 A2」：Q 版對話泡泡角色，頭頂是大腦皺褶；淺藍身體 `#DBEAFE`、主色 `#2449D8` 描邊與皺褶、白眼黑瞳、深藍嘴 `#1E3A8A`、淺藍腮紅 `#93C5FD`，只用控制台既有色。控制台配色（`views/css/tokens.css`）不變。

草稿在本 change 的 `source/`：`icon.svg`（大尺寸，64 單位）、`icon-small.svg`（16 px 簡化版，只留外形、一條皺褶與兩眼）、`blue.png`（擁有者看過的預覽）。

## What Changes

- 把兩份 SVG 移到 `assets/`（`icon.svg`、`icon-small.svg`）當原始檔進版控；可微調線條讓各尺寸對齊像素，但造型、配色、比例要和預覽一致。
- 由 SVG 產生新的 `assets/icon.ico`，含 16、20、24、32、40、48、64、128、256 px；24 px 以下用 `icon-small.svg`，其餘用 `icon.svg`。產生方式寫成可重跑的腳本或 make 目標（工具需在 Windows 可用、不要求另外安裝，或在 README 寫清楚）。
- 舊的 `assets/new.png`（章魚原稿）移除或換成新圖的 256 px PNG。
- 系統匣、exe 圖示資源（desktop-exe-icon 已接好，從 `assets/icon.ico` 產生）、Wails 視窗自動跟著換。

## Non-Goals

- 改控制台配色；控制台頁首放圖示（擁有者未要求）。

## Impact

- 影響規格：`go-desktop-shell`。
- 影響檔案：`assets/`、產生腳本或 `Makefile`、README／AGENTS.md（若有提到圖示）、`assets/assets_test.go`（若驗內容）。
