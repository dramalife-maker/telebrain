# 設定頁只改共用儲存列，漏改各 tab 內的列表新增按鈕

<tl;dr>
**何時要想起：** 調整 app shell 內任一畫面的「主要操作／儲存／新增列」位置時；使用者要求「置頂可及、不必捲動」這類 UX 修正。

**不要做：**
- 只改共用 header 或某一個 tab，就宣告整頁／整區已修完
- 把「DOM 順序移到內容上方」當成「使用者不必捲動就能按到」
- 使用者點名「檢查其他頁面」時，只掃同名檔案或剛改過的那一屏

**要做：**
- 列出同一 shell 下所有 sibling：settings 各 tab、memory create、project create/edit 等
- 區分兩類操作：全頁級（儲存／套用並重啟）與區塊級（允許聊天「新增一列」、Agent 列表新增）
- 每個 tab／panel 單獨確認：長內容時主操作是否仍固定可見
- 改完一屏後用「還有哪些 tab／子區塊有同 pattern？」做第二輪掃描

**意圖（建議）：** 長清單或長表單裡，主要儲存與列表新增必須不捲動即可觸及；修一處 pattern 時要一次收齊同 app 內所有同類畫面。

**自問：** 若我只改 `.main-header`，聊天 tab 的「新增一列」還在列表底端嗎？其他 settings tab 有沒有類似的區塊級按鈕？
</tl;dr>

## 使用者為何希望這樣改（意圖）

桌面設定頁模型 catalog 很長，「儲存／套用並重啟」原本在頁底，使用者必須捲到底才能儲存。希望主操作固定在可及位置（置頂／凍結），不必為按一次儲存而捲過整份清單。後續又要求檢查其他頁面是否有相同問題，並指出聊天 tab 的「新增一列」仍留在允許聊天列表下方——代表「可及性」需求也適用於 tab 內的列表操作，不只是全頁儲存列。

## 問題描述

1. 使用者要求把 `src/settings/page.html` 的「儲存／套用並重啟」從頁底移到 sticky 右上。
2. Agent 將共用 `.actions` 移入 `.main-header`（標題左、按鈕右），全 settings 各 section 共用此 header。
3. 使用者要求檢查其他頁面；Agent 修正 memory create、project create/edit 的儲存按鈕位置，並回報 settings 已完成。
4. 使用者指出：「設定裡面的聊天 tab 你沒改」——聊天 tab「允許的聊天」區塊的「新增一列」仍在列表下方；Agent 曾把「已有共用儲存 header」誤當成「聊天 tab 已全部修完」，之後才補移列表新增按鈕，並一併處理 Agent tab 的類似按鈕。

## 錯誤原因

- **需求範圍縮小：** 將「儲存列置頂」理解成只動全頁級 `.actions`，未把各 tab 內「新增一列」等區塊級主操作納入同一 UX 目標。
- **完成定義過寬：** 共用 header 存在 ≠ 每個 tab 子區塊的可及性都已滿足。
- **Sibling 掃描不完整：** 「檢查其他頁面」時偏重其他 route（memory、project），未在同一 settings 殼內逐 tab 檢查列表＋按鈕 pattern。
- **未區分操作層級：** 全頁儲存與 tab 內列表新增是不同 DOM 節點，需分開驗證。

## 解決方法

1. **全頁級：** 將 `.actions`（儲存／套用並重啟）放入 `.main-header`，各 settings section 共用。
2. **區塊級：** 在聊天 tab 將「新增一列」移到「允許的聊天」列表上方（或與標題同一 sticky 列）；Agent tab 等若有同 pattern 一併調整。
3. **驗收：** 每個 tab 用長內容（多列允許聊天、長模型清單）手動確認：儲存與新增列皆無需捲至頁底即可點擊；必要時配合 viewport 高度鏈與 `.main-body` 捲動（見同日 `knowledge-gap.md`）。
4. **流程：** 改 UI 可及性時先列 checklist——shell 內所有 view／tab／子 panel 的「主操作」位置，逐項勾選。

## 避免方法

- ❌ 只改共用元件就標記整個 feature 完成
- ❌ 使用者說「其他頁面」時只查不同 route，不查同一頁內其他 tab
- ❌ 忽略 tab 內列表底部的「新增／儲存」按鈕
- ✅ 全頁儲存 + 各 tab 區塊級按鈕分開盤點、分開驗收
- ✅ 長內容情境下實際捲動，確認按鈕仍固定可見
- ✅ 改一 pattern 時列出 sibling 清單（settings tabs、create/edit 表單等）一次收齊

## 相關檔案

- `src/settings/page.html` — settings 各 tab DOM；共用 `.main-header` / `.actions`；聊天「允許的聊天」與 Agent tab 列表新增按鈕
- memory / project 相關 create、edit 頁面 — 同次「檢查其他頁面」一併調整的儲存按鈕位置
