<tl;dr>

- **何時要想起這則：** 準備 commit、或執行 `git commit -F` 寫入 commit message 檔時；前面的步驟（diff 檢查、驗收腳本）可能中途中止。
- **不要做：**
  - 沿用上一次的 commit message 檔，不重寫就直接 commit。
  - 前面步驟中止後，直接接著 commit，沒有重新確認訊息檔內容。
  - commit 後不看 `git log -1` 就結束。
- **要做：**
  - 在 `git commit -F` 的同一步驟前重寫訊息檔。
  - commit 後立刻執行 `git log -1`，確認訊息描述的是這次的變更。
  - 若訊息錯了且尚未推送，修正後再 commit；已推送則在下一個 commit 補註。
- **意圖：** commit 歷史必須描述它所附著的變更，錯誤訊息不可悄悄留在分支上。
- **自問：** 這個訊息檔是這一次 commit 前剛寫的嗎？

</tl;dr>

## 使用者為何希望這樣改（意圖）

擁有者要 commit 歷史準確，每個 commit 的訊息都能對應到它實際包含的變更。

## 問題描述

一次 commit 使用了過期的 commit message 檔。前面的步驟（tree diff 檢查）中途中止，新的訊息還沒寫入，後續流程沒有重寫訊息檔就執行了 commit。該 commit 已推送。

## 原因

訊息檔的寫入與 commit 不在同一步驟，中止的前置步驟讓流程跳過了寫入，但 commit 仍然執行。

## 解法

- 已推送的歷史不改寫；下一個 commit 附上更正說明。
- 之後每次 commit 前，在同一步驟重寫訊息檔。

## 避免方法

- 把寫訊息檔與 `git commit -F` 放在同一步驟。
- commit 後執行 `git log -1`，比對訊息與變更內容。
