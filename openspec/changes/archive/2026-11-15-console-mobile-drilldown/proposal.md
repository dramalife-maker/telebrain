## Why

`docs/design/console.md` §1 記為待辦：手機版的「清單 → 詳情」應改為「點進去／返回」，目前在窄螢幕只是把清單與詳情上下堆疊，選了項目後要往下捲很遠才看得到詳情，回到清單也要往上捲。手機版設計稿（`MobileInbox`、`MobileSettings` 等）目前為空，本變更依通用的點進去／返回慣例定案。

## What Changes

- 640px 以下：設定、排程、情境、收件匣一次只顯示一欄。未選項目時顯示清單；選了項目只顯示詳情，頂端有 `← <清單名稱>` 返回鈕，並新增一筆瀏覽紀錄，讓系統返回手勢與瀏覽器返回都能回到清單。
- 返回清單時恢復原本的捲動位置，焦點回到剛才開啟的那一項。
- 隱藏的那一欄從無障礙樹與鍵盤焦點移除。
- 641–799px 維持上下堆疊；800px 以上維持左右雙欄。
- 跨過 640px 調整視窗大小時保留目前選取。

## Non-Goals (optional)

- 滑動手勢返回、轉場動畫（scroll-snap 堆疊）。
- 總覽與行事曆（不是清單 → 詳情版面）。
- 變更桌面版版面或各頁內容。
- 後端修改。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `control-console-shell`: 清單 → 詳情版面在 640px 以下改為點進去／返回，並把適用範圍擴及排程與收件匣。

## Impact

- Affected specs: `control-console-shell`
- Affected code:
  - New: src/static/js/shell/drilldown.js（共用的窄螢幕點進去／返回控制）
  - Modified: src/static/js/shell/nav.js、src/static/js/shell/url.js（瀏覽紀錄與網址選取）
  - Modified: src/static/js/settings/readfirst.js 或 src/static/js/settings/state.js（設定分組選取）、src/static/js/schedule/list.js、src/static/js/data/nav.js、src/static/js/inbox/list.js（選取時通知 drilldown）
  - Modified: src/static/index.html、src/static/css/pages.css
  - Modified: scripts/test-control-panel.cjs
  - Modified: docs/design/console.md（移除 §1 待辦）、docs/design/frontend.md

