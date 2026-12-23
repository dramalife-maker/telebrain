// 設定 › 待辦類型：清單與操作都直接呼叫 /api/todo-types，不經儲存列與套用。
let todoTypes = null;
let todoTypeEditingId = null;
let todoTypeRefreshSeq = 0;

function todoTypeSummary() {
  if (todoTypes === null) return '';
  return todoTypes.length ? todoTypes.length + ' 個類型' : '尚未建立類型';
}

// todoTypeRequest 回 { ok: true, data }，失敗回 { ok: false, error: 給使用者看的訊息 }；fallback 同 requestJSON。
async function todoTypeRequest(method, path, body, fallback) {
  try {
    return { ok: true, data: await requestJSON(path, { method, body, fallback }) };
  } catch (err) {
    return { ok: false, error: err.message };
  }
}

async function refreshTodoTypes() {
  const seq = ++todoTypeRefreshSeq;
  const res = await fetch('/api/todo-types');
  if (!res.ok) throw new Error('無法讀取待辦類型');
  const data = await res.json();
  if (seq !== todoTypeRefreshSeq) return;
  todoTypes = Array.isArray(data.types) ? data.types : [];
  renderTodoTypes();
}

function setTodoTypeError(message) {
  const box = el('todo-type-error');
  if (!box) return;
  box.textContent = message || '';
  box.hidden = !message;
}

// label 是讀屏名稱（含對象），tip 是提示文字。
function todoTypeButton(className, tip, label, onClick, disabled, icon, tone) {
  const button = iconButton({ icon, label, tone });
  button.classList.add(className);
  button.dataset.tip = tip;
  button.disabled = !!disabled;
  button.addEventListener('click', onClick);
  return button;
}

function renderTodoTypes() {
  const list = el('todo-types-list');
  if (!list) return;
  list.replaceChildren();
  const types = todoTypes || [];
  if (todoTypes !== null && types.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'hint todo-type-empty';
    empty.textContent = '還沒有類型，從上面新增第一個。';
    list.appendChild(empty);
  }
  let editingInput = null;
  types.forEach((type, index) => {
    const row = document.createElement('div');
    row.className = 'todo-type-row';
    row.dataset.id = String(type.id);

    const editing = todoTypeEditingId === type.id;
    const name = document.createElement('span');
    name.className = 'todo-type-name';
    name.textContent = type.name;
    name.hidden = editing;
    row.appendChild(name);

    if (editing) {
      const input = document.createElement('input');
      input.type = 'text';
      input.className = 'todo-type-rename-input';
      input.value = type.name;
      input.setAttribute('aria-label', '類型名稱');
      const error = document.createElement('p');
      error.className = 'field-error todo-type-row-error';
      error.setAttribute('role', 'alert');
      error.hidden = true;
      const save = todoTypeButton('todo-type-rename-save', '確定', '確定改名', () => submitTodoTypeRename(type, input, error), false, 'check', 'accent');
      const cancel = todoTypeButton('todo-type-rename-cancel', '取消', '取消改名', () => cancelTodoTypeRename(), false, 'x', 'danger');
      input.addEventListener('keydown', event => {
        if (event.key === 'Enter') {
          event.preventDefault();
          submitTodoTypeRename(type, input, error);
        } else if (event.key === 'Escape') {
          event.preventDefault();
          cancelTodoTypeRename();
        }
      });
      row.append(input, save, cancel, error);
      editingInput = input;
    } else {
      const count = document.createElement('span');
      count.className = 'todo-type-count';
      count.textContent = (type.todo_count || 0) + ' 筆待辦';
      row.appendChild(count);
      row.append(
        todoTypeButton('todo-type-rename', '改名', '改名 ' + type.name, () => startTodoTypeRename(type), false, 'pencil'),
        todoTypeButton('todo-type-up', '上移', '上移 ' + type.name, () => moveTodoType(index, -1), index === 0, 'chevron-up'),
        todoTypeButton('todo-type-down', '下移', '下移 ' + type.name, () => moveTodoType(index, 1), index === types.length - 1, 'chevron-down'),
        todoTypeButton('todo-type-delete', '刪除', '刪除 ' + type.name, () => confirmDeleteTodoType(type), false, 'trash', 'danger')
      );
      const instruction = document.createElement('label');
      instruction.className = 'todo-type-instruction';
      const instructionText = document.createElement('span');
      instructionText.append('給', assistantNameNode(), '的說明');
      instruction.appendChild(instructionText);
      const area = document.createElement('textarea');
      area.maxLength = 1000;
      area.value = type.ai_instruction || '';
      setNamedAttribute(area, 'aria-label', '給{assistant}的說明 ' + type.name);
      area.addEventListener('blur', () => {
        const next = area.value;
        if (next === (type.ai_instruction || '')) return;
        todoTypeRequest('PATCH', '/api/todo-types/' + type.id, { ai_instruction: next })
          .then(result => {
            if (result.ok) type.ai_instruction = next;
          })
          .catch(() => {});
      });
      instruction.appendChild(area);
      row.appendChild(instruction);
    }
    list.appendChild(row);
  });
  if (editingInput) {
    editingInput.focus();
    editingInput.select();
  }
  if (typeof renderSettingsGroups === 'function') renderSettingsGroups();
  if (typeof filterSettingsGroups === 'function') filterSettingsGroups();
}

function startTodoTypeRename(type) {
  todoTypeEditingId = type.id;
  renderTodoTypes();
}

function cancelTodoTypeRename() {
  todoTypeEditingId = null;
  renderTodoTypes();
}

async function submitTodoTypeRename(type, input, errorBox) {
  const name = input.value;
  try {
    const result = await todoTypeRequest('PATCH', '/api/todo-types/' + type.id, { name }, '改名失敗');
    if (!result.ok) {
      errorBox.textContent = result.error;
      errorBox.hidden = false;
      return;
    }
  } catch (err) {
    errorBox.textContent = '網路錯誤，改名失敗';
    errorBox.hidden = false;
    return;
  }
  todoTypeEditingId = null;
  await refreshTodoTypes().catch(() => {});
}

async function submitNewTodoType() {
  const input = el('todo-type-new');
  const button = el('todo-type-add');
  if (!input || button.disabled) return;
  button.setAttribute('disabled', '');
  setTodoTypeError('');
  try {
    const result = await todoTypeRequest('POST', '/api/todo-types', { name: input.value }, '新增失敗');
    if (!result.ok) {
      setTodoTypeError(result.error);
      return;
    }
    input.value = '';
  } catch (err) {
    setTodoTypeError('網路錯誤，新增失敗');
    return;
  } finally {
    button.disabled = false;
  }
  await refreshTodoTypes().catch(() => {});
}

async function moveTodoType(index, delta) {
  const types = (todoTypes || []).slice();
  const target = index + delta;
  if (target < 0 || target >= types.length) return;
  [types[index], types[target]] = [types[target], types[index]];
  setTodoTypeError('');
  try {
    for (let position = 0; position < types.length; position++) {
      if (types[position].sort_order === position) continue;
      const result = await todoTypeRequest('PATCH', '/api/todo-types/' + types[position].id, { sort_order: position }, '調整順序失敗');
      if (!result.ok) {
        setTodoTypeError(result.error);
        break;
      }
    }
  } catch (err) {
    setTodoTypeError('網路錯誤，調整順序失敗');
  }
  await refreshTodoTypes().catch(() => {});
}

function confirmDeleteTodoType(type) {
  const count = type.todo_count || 0;
  openConfirmDialog({
    title: '刪除類型「' + type.name + '」？',
    body: count > 0 ? count + ' 筆待辦會變成無類型；待辦本身不會被刪除。' : '這個類型目前沒有待辦使用。',
    confirmLabel: '刪除',
    cancelLabel: '先不要',
    danger: true,
    onConfirm: () => { deleteTodoType(type); },
  });
}

async function deleteTodoType(type) {
  setTodoTypeError('');
  try {
    const result = await todoTypeRequest('DELETE', '/api/todo-types/' + type.id, undefined, '刪除失敗');
    if (!result.ok && result.status !== 404) {
      setTodoTypeError(result.error);
      return;
    }
  } catch (err) {
    setTodoTypeError('網路錯誤，刪除失敗');
    return;
  }
  if (todoTypeEditingId === type.id) todoTypeEditingId = null;
  await refreshTodoTypes().catch(() => {});
}

if (el('todo-type-add')) {
  el('todo-type-add').addEventListener('click', () => submitNewTodoType());
}
if (el('todo-type-new')) {
  el('todo-type-new').addEventListener('keydown', event => {
    if (event.key === 'Enter') {
      event.preventDefault();
      submitNewTodoType();
    }
  });
  el('todo-type-new').addEventListener('input', () => setTodoTypeError(''));
}
