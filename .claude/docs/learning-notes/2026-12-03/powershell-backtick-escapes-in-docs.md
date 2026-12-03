# 用 PowerShell 雙引號字串寫 Markdown，反引號會被當成跳脫字元

- 日期：2026-12-03
- 類型：pitfall

## 發生什麼

五號在 advice-discussion-own-session 用 PowerShell 雙引號字串改寫 AGENTS.md 的一段。PowerShell 的跳脫字元是反引號，所以 Markdown 的行內程式碼標記被吃掉了：

- `` `b `` 變成退格（0x08），`` `t `` 變成 tab（0x09），`` `r `` 變成 CR（0x0D）。
- 其他反引號加字母則只是少了反引號。

結果文件裡出現「is the usy of the thread API」「elay.Pop」這類壞字，整段的程式碼標記也全部消失。`git diff` 看起來只是幾個字不同，很容易漏看。

## 規則

- 要寫入含反引號的文字（Markdown、Go raw string），用 Write／Edit 工具，或 PowerShell 單引號 here-string `@'…'@`，不要用雙引號字串。
- 驗收文件改動時，掃一次控制字元：`[regex]::Matches($text,'[\x00-\x09\x0B-\x1F]').Count` 應為 0。
