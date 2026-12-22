## ADDED Requirements

### Requirement: The brain finds inbox summaries by chat title and dates

`inbox_summary_list` SHALL also take `chat_title`, `since` and `until`, each optional, all of the given ones and `chat_id` having to hold. `chat_title`, trimmed, SHALL keep a chat when the sanitized chat title of any of its stored summaries contains it, ignoring case, and then every summary of that chat that the other arguments keep SHALL be listed; a blank `chat_title` SHALL not filter. `since` and `until` SHALL be Taiwan-time dates written `YYYY-MM-DD` or `YYYYMMDD`, inclusive, compared with the 8-digit date a `period_id` starts with (the date its period ended); with either given, a `period_id` that does not start with such a date SHALL NOT be listed. A date in another format SHALL be answered `錯誤：<name> 格式不對：<quoted text>。必須是 YYYY-MM-DD（台灣時間的日期）。` and `since` after `until` SHALL be answered `錯誤：since（<since>）晚於 until（<until>）。`, both without listing. `limit` SHALL apply after the filters. When more summaries are kept than listed, the answer SHALL end with the line `（共 <total> 筆符合，只列出最新 <listed> 筆；要看更早的請縮小日期範圍或調高 limit，最多 50。）`. When any filter is given and nothing is kept, the answer SHALL be `沒有符合條件的 inbox summary。` The tool description SHALL say how to answer what a group discussed in the past few days: list with `chat_title` and `since`, then read with `inbox_summary_get`.

#### Scenario: A quiet group is found by its title

- **GIVEN** group -200 titled `Design Team` has one summary of `20261210-0800-1230` and group -100 has 60 newer summaries
- **WHEN** the brain calls `inbox_summary_list` with `chat_title` ` design ` and `limit` 50
- **THEN** the answer lists only the summary of -200

#### Scenario: A renamed group is found by its old title

- **GIVEN** chat -300 has a summary titled `舊專案` and a newer one titled `新專案`
- **WHEN** the brain calls `inbox_summary_list` with `chat_title` `舊專案`
- **THEN** both summaries of -300 are listed, each with the title its file holds

#### Scenario: A group found by its title within dates

- **GIVEN** group `工作群` has summaries ending on 2026-12-18, 12-19, 12-20 and 12-22
- **WHEN** the brain calls `inbox_summary_list` with `chat_title` `工作`, `since` `2026-12-20`
- **THEN** the summaries of 12-22 and 12-20 are listed, newest first

#### Scenario: More summaries than the limit

- **GIVEN** 7 summaries match and `limit` is 2
- **WHEN** the brain calls `inbox_summary_list`
- **THEN** two lines are listed and a last line says `（共 7 筆符合，只列出最新 2 筆；要看更早的請縮小日期範圍或調高 limit，最多 50。）`

#### Scenario: A date in another format

- **WHEN** the brain calls `inbox_summary_list` with `since` `12/19`
- **THEN** the answer is `錯誤：since 格式不對："12/19"。必須是 YYYY-MM-DD（台灣時間的日期）。` and no summary is listed
