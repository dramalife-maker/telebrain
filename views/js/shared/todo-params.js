// 待辦的參數表格（key／value）：控制台的待辦編輯與手機版共用。表格的狀態就在 DOM 上；不讀頁面狀態、不呼叫 API。
// 連接器定義的參數先列，key 固定；其他 key 的 key 可改名、可刪除。值清空等於刪除該 key。
//
// defs：[{ name, label, description, required, default, options: [{ value, label }] }]；values：{ key: value }。

function todoParamText(value) {
  return value == null ? '' : String(value);
}

function todoParamControl(def, current) {
  const choices = Array.isArray(def.options) ? def.options : [];
  let control;
  if (choices.length) {
    control = document.createElement('select');
    const blank = document.createElement('option');
    blank.value = '';
    blank.textContent = def.default == null ? '不指定' : '預設：' + String(def.default);
    control.appendChild(blank);
    for (const choice of choices) {
      const option = document.createElement('option');
      option.value = String(choice.value);
      option.textContent = String(choice.label);
      control.appendChild(option);
    }
    if (current !== '' && !choices.some(choice => String(choice.value) === current)) {
      const option = document.createElement('option');
      option.value = current;
      option.textContent = current;
      control.appendChild(option);
    }
    control.value = current;
  } else {
    control = document.createElement('input');
    control.type = 'text';
    control.value = current;
    control.placeholder = def.default == null ? '' : String(def.default);
    control.autocomplete = 'off';
  }
  control.dataset.param = def.name;
  control.setAttribute('aria-label', def.name);
  return control;
}

function todoParamCell(className, ...children) {
  const cell = document.createElement('td');
  cell.className = className;
  cell.append(...children);
  return cell;
}

// 連接器定義的一列：key 是固定文字，label 與 description 放在提示裡。
function todoParamFixedRow(def, current) {
  const row = document.createElement('tr');
  row.dataset.paramRow = '';
  row.dataset.fixed = '1';
  row.dataset.key = def.name;
  const key = document.createElement('code');
  key.textContent = def.name;
  key.title = [def.label, def.description].filter(Boolean).join('：');
  const parts = [key];
  if (def.required) {
    const star = document.createElement('span');
    star.className = 'todo-param-required';
    star.textContent = '*';
    parts.push(document.createTextNode(' '), star);
  }
  row.append(todoParamCell('k', ...parts), todoParamCell('v', todoParamControl(def, current)), todoParamCell('a'));
  return row;
}

// 其他 key 的一列：key 可編輯，垃圾桶刪除這一列。
function todoParamExtraRow(key, value) {
  const row = document.createElement('tr');
  row.dataset.paramRow = '';
  const keyInput = document.createElement('input');
  keyInput.type = 'text';
  keyInput.className = 'todo-param-key';
  keyInput.value = key;
  keyInput.autocomplete = 'off';
  keyInput.setAttribute('aria-label', '參數名稱');
  const control = todoParamControl({ name: key }, value);
  const remove = iconButton({ icon: 'trash', label: '刪除參數 ' + key, tone: 'danger' });
  remove.classList.add('todo-param-remove');
  // 刪除鈕只有 aria-label，不帶 data-tip（彈窗右緣會切掉提示）。
  delete remove.dataset.tip;
  keyInput.addEventListener('input', () => {
    const name = keyInput.value.trim();
    control.dataset.param = name;
    control.setAttribute('aria-label', name || '參數值');
    remove.setAttribute('aria-label', '刪除參數 ' + name);
  });
  row.append(todoParamCell('k', keyInput), todoParamCell('v', control), todoParamCell('a', remove));
  return row;
}

// todoParamRows 是表格目前的每一列；key 去掉前後空白，fixed 是連接器定義的列。
function todoParamRows(container) {
  return [...container.querySelectorAll('tr[data-param-row]')].map(row => {
    const fixed = row.dataset.fixed === '1';
    const control = row.querySelector('input[data-param], select[data-param]');
    return { row, fixed, key: fixed ? row.dataset.key : row.querySelector('.todo-param-key').value.trim(), value: control.value };
  });
}

// todoParamValues 是存檔後的 params：有 key 且值不是空的列。
function todoParamValues(container) {
  const values = {};
  for (const { key, value } of todoParamRows(container)) {
    if (key !== '' && value !== '') values[key] = value;
  }
  return values;
}

// todoParamError 是擋住存檔的原因：空白的 key 與重複的 key；沒有問題為空字串。
function todoParamError(container) {
  const seen = new Set();
  for (const { key } of todoParamRows(container)) {
    if (key === '') return '參數的 key 不能空白';
    if (seen.has(key)) return '參數的 key 重複：' + key;
    seen.add(key);
  }
  return '';
}

// todoParamPatch 是存檔要送的 params：只含和 stored 不同的 key，刪除或清空的 key 送空字串；沒有變更為 null。
function todoParamPatch(stored, container) {
  const before = stored && typeof stored === 'object' ? stored : {};
  const after = todoParamValues(container);
  const patch = {};
  for (const key of new Set([...Object.keys(before), ...Object.keys(after)])) {
    const was = todoParamText(before[key]);
    const is = todoParamText(after[key]);
    if (was !== is) patch[key] = is;
  }
  return Object.keys(patch).length ? patch : null;
}

function todoParamShowError(container, message) {
  const error = container.querySelector('.todo-params-error');
  if (!error) return;
  error.textContent = message;
  error.hidden = !message;
}

function todoParamRefreshJson(container) {
  const json = container.querySelector('.todo-params-json');
  if (json) json.textContent = JSON.stringify(todoParamValues(container), null, 2);
}

// renderTodoParamTable 重畫表格：先是 defs 的每個參數（值取自 values），再是 values 裡其他有值的 key。
function renderTodoParamTable(container, { defs = [], values = {}, onChange = () => {} } = {}) {
  const stored = values && typeof values === 'object' ? values : {};
  const body = document.createElement('tbody');
  const defined = new Set(defs.map(def => def.name));
  for (const def of defs) body.appendChild(todoParamFixedRow(def, todoParamText(stored[def.name])));
  for (const [key, value] of Object.entries(stored)) {
    if (!defined.has(key) && todoParamText(value) !== '') body.appendChild(todoParamExtraRow(key, todoParamText(value)));
  }

  const head = document.createElement('div');
  head.className = 'todo-params-head';
  const title = document.createElement('span');
  title.className = 'todo-editor-label';
  title.textContent = '參數';
  const toggle = iconButton({ icon: 'code', label: '看 JSON', withText: true });
  toggle.classList.add('todo-params-json-toggle', 'secondary');
  toggle.setAttribute('aria-expanded', 'false');
  head.append(title, toggle);

  const table = document.createElement('table');
  table.className = 'todo-params';
  const header = document.createElement('thead');
  const headerRow = document.createElement('tr');
  for (const text of ['key', 'value', '']) {
    const cell = document.createElement('th');
    cell.textContent = text;
    headerRow.appendChild(cell);
  }
  header.appendChild(headerRow);
  table.append(header, body);

  const add = iconButton({ icon: 'plus', label: '新增參數', withText: true });
  add.classList.add('todo-param-add', 'secondary');
  const json = document.createElement('pre');
  json.className = 'todo-params-json';
  json.hidden = true;
  const error = document.createElement('p');
  error.className = 'field-error todo-params-error';
  error.setAttribute('role', 'alert');
  error.hidden = true;
  container.replaceChildren(head, table, add, json, error);
  todoParamRefreshJson(container);

  const changed = () => {
    todoParamShowError(container, '');
    todoParamRefreshJson(container);
    onChange();
  };
  toggle.addEventListener('click', () => {
    json.hidden = !json.hidden;
    toggle.setAttribute('aria-expanded', String(!json.hidden));
    todoParamRefreshJson(container);
  });
  add.addEventListener('click', () => {
    const row = todoParamExtraRow('', '');
    body.appendChild(row);
    row.querySelector('.todo-param-key').focus();
    changed();
  });
  table.addEventListener('input', changed);
  table.addEventListener('change', changed);
  table.addEventListener('click', event => {
    const remove = event.target.closest('.todo-param-remove');
    if (!remove) return;
    remove.closest('tr').remove();
    add.focus();
    changed();
  });
}