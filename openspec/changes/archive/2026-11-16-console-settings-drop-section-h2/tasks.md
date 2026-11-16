## 1. 移除重複的分組標題

- [x] 1.1 設定頁聊天、收件匣白名單、大腦、系統四個分組面板不再顯示開頭的 `h2`，首次設定卡片標題不變。驗證：`node scripts/test-control-panel.cjs` 全過（150 PASS），`git ls-files --eol` 顯示 `src/static/index.html` 為 LF。
