## Why

`connector-options-sample`（31038dac）在 AI 建議設定時，會自動呼叫判定為唯讀的選項來源 tool。pm2 的安全審查指出兩點：

- 依 MCP 規格，`destructiveHint` 沒有標示時預設為 true。現行規則卻把「沒標」當成「不會刪改資料」，判定偏寬。
- 名稱前綴沒有要求分隔字元，`getAndDelete`、`fetch_and_archive` 這類名稱也會被判成唯讀並自動呼叫。

## What Changes

- `readOnlyHint` 為 true 時，判定為唯讀，跟現在一樣。
- 沒有 `readOnlyHint` 時，名稱必須**同時**符合以下三點，才算唯讀：
  1. 以 `list`、`get`、`search`、`find`、`query`、`fetch` 開頭，後面緊接分隔字元（`_`、`-`、`.`）或大寫字母，或者名稱就只有這個字。
  2. 名稱拆成詞後，不含任何寫入動詞：`delete`、`remove`、`archive`、`update`、`create`、`set`、`write`、`send`、`move`、`sync`、`add`、`edit`、`put`、`post`、`patch`、`clear`、`reset`、`purge`、`drop`。
  3. `destructiveHint` 沒有標成 true。
- 不符合時不自動呼叫，`options_note` 照舊是「工具未標示唯讀，未試抓」，操作者可以自己按「抓取選項」。

## Non-Goals

- 不改手動「抓取選項」與同步時抓選項的行為。這些是操作者已經存下或明確點選的來源。

## Impact

- 影響規格：`todo-connector-params`（ADDED 一條，細化 `connector-options-sample` 的唯讀判定）。
- 影響程式：`domain/todosync` 的唯讀判定與其單元測試。
