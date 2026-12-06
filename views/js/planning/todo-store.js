// 桌面控制台讀回單筆待辦：資料層本身（記錄、清單、日曆項目）在 shared/todo-store.js。
// GET /api/todos/{id} 並寫進資料層；找不到時移除這筆並回傳 null，其他失敗丟出錯誤、記錄不變。
async function todoStoreReload(id) {
  const res = await fetch('/api/todos/' + encodeURIComponent(id));
  const body = await res.json().catch(() => ({}));
  if (res.status === 404) {
    todoStoreForget(id);
    return null;
  }
  if (!res.ok || !body.ok || !body.todo) throw new Error(body.error || '讀取待辦失敗');
  return todoStoreSet(body.todo);
}
