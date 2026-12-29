// 手機版 Mini App 畫面測試：以假的 Telegram.WebApp 與假的 /mini/api 在 Chromium 跑真正的 views/mini 與 views/js/shared。
// 需要 Playwright 與 Chromium（同 scripts/test-views.cjs，PLAYWRIGHT_MODULE、CHROMIUM_EXECUTABLE 可指定）；UI_TEST_FILTER、UI_TEST_LIST、UI_TEST_FAIL_FAST 見 scripts/ui-check.cjs。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const { createRunner, pinTimezone } = require('./ui-check.cjs');

// 測試固定在台灣時區與繁體中文語系：Node 端的 Date 以 TEST_TIMEZONE 計算，瀏覽器 context 預設同一時區（openMini 可換）。
const TEST_TIMEZONE = 'Asia/Taipei';
pinTimezone(TEST_TIMEZONE);

const viewsDir = path.join(__dirname, '../views');
const ORIGIN = 'http://mini.test';
const NOW = new Date('2026-12-07T10:00:00+08:00');
const CONTENT_TYPES = { '.html': 'text/html', '.js': 'application/javascript', '.css': 'text/css' };
// 1x1 透明 PNG
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64');

function todoRow(fields) {
  const due = fields.due_at || null;
  return {
    id: 0, title: '', content: '', status: 'open', due_at: due, due_date: due ? due.slice(0, 10) : null, due_time: due && due.length > 10 ? due.slice(11, 16) : null,
    start_at: null, start_date: null, start_time: null, type: null, completed_at: null, source_type: null, source: null, params: null, ...fields,
  };
}

function initialState() {
  return {
    token: 'token-1',
    tokenSeq: 1,
    sessionExpiresInMs: 60 * 60 * 1000,
    refreshStatus: 200,
    sessionStatus: 200,
    rateLimited: false,
    patchStatus: 200,
    todos: [
      todoRow({ id: 1, title: '回覆 Ben 報價單', due_at: '2026-12-07 17:00' }),
      todoRow({ id: 2, title: '整理 Q4 預算表', due_at: '2026-12-10' }),
      todoRow({ id: 3, title: '年終簡報草稿', due_at: '2026-12-20' }),
      todoRow({ id: 4, title: '買咖啡' }),
      todoRow({ id: 5, title: '部署前檢查', due_at: '2026-12-11 14:00', content: '看 CI' }),
      todoRow({ id: 9, title: '寄出合約', status: 'done', completed_at: '2026-12-05 09:00:00+08:00' }),
    ],
    schedules: [{ kind: 'schedule', id: 31, title: 'v2.3 部署', date: '2026-12-11', time: '18:00' }],
    types: [{ id: 1, name: '工作', connector_id: null }, { id: 2, name: '生活', connector_id: null }],
    advice: [
      {
        id: 212, chat_title: 'ProjectX 開發群', thread_title: null, summary: 'ProjectX v2.3 週五部署', facts: ['部署：12/11（五）18:00', '凍結：main 分支'], next_step: '', questions: [],
        reply_draft: null, sent_at: '2026-12-05 06:02:00', todo_ref: null, expired: false, kind: 'fyi',
        memo: { title: 'ProjectX v2.3 部署時間', content: 'v2.3 於 12/11（五）18:00 部署', tag: 'ProjectX', expires_at: '2026-12-12' }, memo_tag: 'ProjectX', memories: [],
      },
      {
        id: 213, chat_title: '業務群', thread_title: null, summary: '回覆 Ben 報價單', facts: [], next_step: '本週內回覆', questions: ['要報哪個方案？'],
        reply_draft: '你好，報價 [請填入金額] 元', sent_at: '2026-12-05 03:40:00', todo_ref: null, expired: false, kind: 'action', memo: null, memo_tag: '', memories: [],
      },
      {
        id: 188, chat_title: '硬體群', thread_title: null, summary: 'v2.2 部署通知', facts: [], next_step: '', questions: [], reply_draft: null, sent_at: '2026-12-03 01:00:00',
        todo_ref: '#55', expired: false, kind: 'action', memo: null, memo_tag: '', memories: [],
      },
    ],
    images: { 213: [501] },
    thread: { messages: [], outbound: [], send: null, proposal: null, answers: null, reply_draft: null, busy: false },
    related: { memories: [{ id: 198, display_title: 'ProjectX 測試環境網址', reason: '同標籤', expired: false }], advice: [{ id: 213, summary: '回覆 Ben 報價單', reason: '同群組', status: '待處理' }] },
    memories: [{ id: 198, content: 'https://test.example.com' }],
    decisions: [],
    // 送出決定時依序回的失敗 { status, error }；用完就成功
    decisionFailures: [],
    calls: [],
  };
}

function json(route, body, status = 200) {
  return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
}

function inboxBody(state) {
  return { ok: true, last_digest_at: null, next_digest_at: null, pending_count: state.advice.filter(a => !a.todo_ref && !a.expired && a.kind !== 'track').length, candidates: [], advice: state.advice };
}

// fakeApi 是 /mini/api 的假伺服器；每個請求記在 state.calls（方法、路徑、本文、通行證）。
async function fakeApi(state, route) {
  const request = route.request();
  const url = new URL(request.url());
  const apiPath = url.pathname.slice('/mini/api'.length);
  const method = request.method();
  const body = request.postData() ? JSON.parse(request.postData()) : undefined;
  const auth = request.headers().authorization || '';
  state.calls.push({ method, path: apiPath + url.search, body, auth });

  if (apiPath === '/session') {
    if (state.sessionStatus !== 200) return json(route, { ok: false, error: '驗證失敗' }, state.sessionStatus);
    return json(route, { ok: true, token: state.token, expires_at: new Date(NOW.getTime() + state.sessionExpiresInMs).toISOString() });
  }
  if (auth !== 'Bearer ' + state.token) return json(route, { ok: false, error: '驗證失敗' }, 401);
  if (apiPath === '/session/refresh') {
    if (state.refreshStatus !== 200) return json(route, { ok: false, error: '驗證失敗' }, state.refreshStatus);
    state.token = 'token-' + (++state.tokenSeq);
    return json(route, { ok: true, token: state.token, expires_at: new Date(NOW.getTime() + 60 * 60 * 1000).toISOString() });
  }
  if (state.rateLimited) return json(route, { ok: false, error: '請求太頻繁，請稍後再試' }, 429);

  const todoId = (apiPath.match(/^\/todos\/(\d+)$/) || [])[1];
  if (method === 'GET' && apiPath.startsWith('/calendar')) {
    // 帶 span 的待辦照 span 給期間（測試自己算好），沒有截止日也列出；from/to 只用在 span 上。
    const from = url.searchParams.get('from');
    const to = url.searchParams.get('to');
    const spanned = t => t.span && t.status !== 'done' && t.status !== 'cancelled';
    const items = state.todos
      .filter(t => (spanned(t) ? t.span.span_start <= to && t.span.span_end >= from : t.due_date && t.status !== 'done' || t.due_date && t.status === 'done' && t.completed_at))
      .map(t => ({ ...t, kind: 'todo', title: t.title, date: t.due_date || (t.span && t.span.span_start), time: t.due_time, ...(spanned(t) ? t.span : {}) }));
    return json(route, { ok: true, today: state.today || '2026-12-07', skipped_schedules: 0, items: [...items, ...state.schedules] });
  }
  if (method === 'GET' && apiPath === '/todos') return json(route, { ok: true, today: state.today || '2026-12-07', timezone: 'Asia/Taipei', todos: state.todos.filter(t => t.status === 'open' || t.status === 'doing') });
  if (method === 'GET' && apiPath.startsWith('/todos/completed')) {
    if (state.completedDelay) await new Promise(resolve => setTimeout(resolve, state.completedDelay));
    const from = url.searchParams.get('from');
    const to = url.searchParams.get('to');
    const done = state.todos.filter(t => t.status === 'done').map(t => ({ ...t, completed_date: t.completed_at.slice(0, 10), completed_time: t.completed_at.slice(11, 16) }));
    return json(route, { ok: true, todos: done.filter(t => (!from || t.completed_date >= from) && (!to || t.completed_date <= to)) });
  }
  if (method === 'GET' && todoId) return json(route, { ok: true, todo: state.todos.find(t => t.id === Number(todoId)) });
  if (method === 'PATCH' && todoId) {
    if (state.patchDelay) await new Promise(resolve => setTimeout(resolve, state.patchDelay));
    if (state.patchStatus !== 200) return json(route, { ok: false, error: '寫入待辦失敗' }, state.patchStatus);
    const todo = state.todos.find(t => t.id === Number(todoId));
    const { params: patchedParams, ...fields } = body;
    Object.assign(todo, fields);
    if (patchedParams) {
      // 和伺服器一樣合併：空字串刪除該 key
      const merged = { ...(todo.params || {}) };
      for (const [key, value] of Object.entries(patchedParams)) { if (value === '') delete merged[key]; else merged[key] = value; }
      todo.params = merged;
    }
    if (body.status === 'done') todo.completed_at = '2026-12-07 10:00:00+08:00';
    if (body.due_at !== undefined) Object.assign(todo, todoRow({ due_at: body.due_at }), { id: todo.id, title: todo.title, status: todo.status });
    return json(route, { ok: true });
  }
  if (method === 'POST' && apiPath === '/todos') {
    const id = 100 + state.todos.length;
    state.todos.push(todoRow({ id, title: body.title, content: body.content || '', due_at: body.due_at || null }));
    return json(route, { ok: true, id });
  }
  if (method === 'GET' && apiPath === '/todo-types') return json(route, { ok: true, types: state.types });
  if (method === 'GET' && apiPath === '/todo-param-defs') {
    if (state.paramDefsStatus) return json(route, { ok: false, error: '外部同步未啟用' }, state.paramDefsStatus);
    return json(route, { ok: true, connectors: state.connectors || [], default_connector_id: null });
  }
  if (method === 'GET' && apiPath === '/inbox') return json(route, inboxBody(state));
  const advice = (apiPath.match(/^\/inbox\/advice\/(\d+)/) || [])[1];
  if (advice) {
    const id = Number(advice);
    const item = state.advice.find(a => a.id === id);
    const action = apiPath.replace(/^\/inbox\/advice\/\d+/, '');
    if (method === 'GET' && action === '') return json(route, { ok: true, images: (state.images[id] || []).map(message_id => ({ message_id })), ...(state.adviceDetail && state.adviceDetail[id]) });
    if (method === 'GET' && action.startsWith('/images/')) return route.fulfill({ status: 200, contentType: 'image/png', body: PNG });
    if (method === 'GET' && action === '/thread') return json(route, { ok: true, ...state.thread });
    if (method === 'GET' && action === '/related') return json(route, { ok: true, ...state.related });
    if (method === 'POST' && action === '/kind') {
      if (state.kindAnswer) return json(route, state.kindAnswer.body, state.kindAnswer.status);
      item.kind = body.kind;
      if (body.kind === 'track' && !item.tracking) item.tracking = { waiting_on: 'Ben', waiting_for: item.title || item.summary, due_date: null, since: '2026-12-07T10:00:00+08:00' };
      if (body.kind !== 'track') item.tracking = null;
      return json(route, { ok: true });
    }
    if (method === 'POST' && action === '/tracking') {
      const answer = (state.trackingAnswers || []).shift();
      if (answer) return json(route, answer.body, answer.status);
      item.tracking = { waiting_on: body.waiting_on, waiting_for: body.waiting_for, due_date: body.due_date || null, since: item.tracking.since };
      return json(route, { ok: true, tracking: item.tracking });
    }
    if (method === 'POST' && action === '/nudge') {
      const answer = (state.nudgeAnswers || []).shift() || { status: 200, body: { ok: true, draft: '（助理代問）想確認一下報價單的進度，謝謝！' } };
      if (answer.wait) await answer.wait;
      return json(route, answer.body, answer.status || 200);
    }
    if (method === 'POST' && action === '/memo') {
      if (item.kind === 'fyi') { state.advice = state.advice.filter(a => a.id !== id); state.dismissed = item; return json(route, { ok: true, memory_id: 231, dismissed: true }); }
      const memoryId = Math.max(231, ...item.memories.map(memory => memory.id)) + 1;
      item.memories.push({ id: memoryId, display_title: body.title });
      state.memories.push({ id: memoryId, title: body.title, display_title: body.title, content: body.content, tag: body.tag || null, expires_at: body.expires_at || null, expired: false });
      return json(route, { ok: true, memory_id: memoryId });
    }
    if (method === 'POST' && action === '/dismiss') { state.advice = state.advice.filter(a => a.id !== id); state.dismissed = item; return json(route, { ok: true }); }
    if (method === 'POST' && action === '/restore') { state.advice.unshift(state.dismissed); return json(route, { ok: true }); }
    if (method === 'POST' && action === '/accept') { item.todo_ref = '#58'; return json(route, { ok: true, ref: '58' }); }
    if (method === 'POST' && action === '/messages') {
      state.thread.messages.push({ id: state.thread.messages.length + 1, role: 'user', text: body.text, via: 'console', created_at: '2026-12-07 02:00:00' });
      state.thread.busy = true;
      return json(route, { ok: true, message_id: 888 }, 202);
    }
    if (method === 'POST' && action === '/send') {
      const answer = (state.sendAnswers || []).shift();
      if (answer) return json(route, answer.body, answer.status);
      state.thread.outbound = [...(state.thread.outbound || []), { id: state.thread.outbound.length + 1, origin: 'manual', origin_kind: body.origin_kind, text: body.text, status: 'sent', error: null, destination: item.chat_title, created_at: '2026-12-07 02:10:00' }];
      return json(route, { ok: true, message_id: 7001 });
    }
    if (method === 'POST' && action === '/session/reset') return json(route, { ok: true });
    if (method === 'POST' && action.startsWith('/proposal/')) { state.thread.proposal = null; return json(route, { ok: true }); }
  }
  if (method === 'GET' && apiPath === '/studio-decisions') return json(route, { decisions: state.decisions.map(entry => entry.decision) });
  const [, decisionId, answering] = apiPath.match(/^\/studio-decisions\/(\d+)(\/answer)?$/) || [];
  if (decisionId && method === (answering ? 'POST' : 'GET')) {
    const waiting = state.decisions.find(entry => entry.decision.id === Number(decisionId));
    if (!waiting) return json(route, { ok: false, error: '這項決定已經處理過了' }, 409);
    if (!answering) return json(route, waiting);
    const failure = state.decisionFailures.shift();
    if (failure) return json(route, { ok: false, error: failure.error }, failure.status);
    state.decisions = state.decisions.filter(entry => entry !== waiting);
    return json(route, { ok: true });
  }
  if (method === 'GET' && apiPath === '/memories/tags') return json(route, { ok: true, tags: ['ProjectX', '工作'] });
  if (method === 'GET' && apiPath === '/memories') return json(route, { ok: true, memories: state.memories });
  return json(route, { ok: false, error: '找不到' }, 404);
}

// openMini 開一個新頁面：假的 Telegram.WebApp（initData 空字串＝不是從 Telegram 打開）、假的 API、凍結在 2026-12-07 的時鐘；options.now 與 options.timezoneId 換時鐘與裝置時區（預設 TEST_TIMEZONE；環境變數 MINI_TZ 讓整套測試跑在指定的裝置時區）。
async function openMini(browser, options = {}) {
  const state = { ...initialState(), ...(options.state || {}) };
  const context = await browser.newContext({ viewport: { width: 390, height: 780 }, locale: 'zh-TW', timezoneId: options.timezoneId || process.env.MINI_TZ || TEST_TIMEZONE });
  const page = await context.newPage();
  const errors = [];
  const external = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => { if (process.env.DEBUG_PAGE_CONSOLE) console.log('PAGE:', message.type(), message.text()); });
  await context.clock.setFixedTime(options.now || NOW);
  await context.addInitScript(({ initData, scheme }) => {
    const tg = { backVisible: false, backHandler: null, events: {}, haptics: [], confirms: [], confirmAnswer: true, readyCalls: 0, expandCalls: 0 };
    window.__tg = tg;
    window.Telegram = {
      WebApp: {
        initData,
        colorScheme: scheme,
        ready() { tg.readyCalls++; },
        expand() { tg.expandCalls++; },
        onEvent(name, handler) { tg.events[name] = handler; },
        showConfirm(text, callback) { tg.confirms.push(text); callback(tg.confirmAnswer); },
        BackButton: { show() { tg.backVisible = true; }, hide() { tg.backVisible = false; }, onClick(handler) { tg.backHandler = handler; } },
        HapticFeedback: { notificationOccurred(type) { tg.haptics.push(type); } },
      },
    };
  }, { initData: options.initData === undefined ? 'query_id=fake&hash=fake' : options.initData, scheme: options.scheme || 'light' });
  await context.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.hostname === 'telegram.org') return route.fulfill({ contentType: 'application/javascript', body: '' });
    if (url.origin !== ORIGIN) {
      external.push(url.href);
      return route.abort();
    }
    if (url.pathname.startsWith('/mini/api/')) return fakeApi(state, route);
    let file = null;
    if (url.pathname === '/') file = path.join(viewsDir, 'mini/index.html');
    else if (url.pathname.startsWith('/mini/')) file = path.join(viewsDir, 'mini', url.pathname.slice('/mini/'.length));
    else if (url.pathname.startsWith('/shared/')) file = path.join(viewsDir, 'js/shared', url.pathname.slice('/shared/'.length));
    if (!file || !file.startsWith(viewsDir) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) return route.fulfill({ status: 404, body: 'Not Found' });
    return route.fulfill({ contentType: CONTENT_TYPES[path.extname(file)] || 'application/octet-stream', body: fs.readFileSync(file) });
  });
  return { context, page, state, errors, external };
}

const apiCalls = (state, method, prefix) => state.calls.filter(call => call.method === method && call.path.startsWith(prefix));

const { check, start, finish } = createRunner(__filename);

// shot 在設了 UI_REVIEW_DIR 時存一張截圖給人看；沒設就不做事。
async function shot(page, name) {
  if (process.env.UI_REVIEW_DIR) await page.screenshot({ path: path.join(process.env.UI_REVIEW_DIR, 'mini-' + name + '.png') });
}

async function goto(page, hash) {
  await page.goto(ORIGIN + '/' + (hash ? '#' + hash : ''));
}

(async () => {
  const browser = await start(() => chromium.launch({ headless: true, ...(process.env.CHROMIUM_EXECUTABLE ? { executablePath: process.env.CHROMIUM_EXECUTABLE } : {}) }));
  try {
    // spectra-scenario: mini-app-ui / Opened outside Telegram
    await check('mini opened outside Telegram shows the notice and sends no API request', async () => {
      const { context, page, state, errors } = await openMini(browser, { initData: '' });
      await goto(page, 'todo');
      await page.locator('#mini-fatal').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-fatal-text').innerText(), '請從 Telegram 打開');
      assert.equal(state.calls.length, 0, 'no API request');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Token is refreshed before expiry
    await check('mini refreshes the token when less than 10 minutes remain and keeps it out of the URL and storage', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: { sessionExpiresInMs: 9 * 60 * 1000 } });
      await goto(page, 'todo');
      await page.locator('#mini-body .row').first().waitFor();
      assert.equal(await page.evaluate(() => window.__tg.readyCalls + ':' + window.__tg.expandCalls), '1:1', 'ready() and expand() are called');
      await page.evaluate(() => miniEnsureFresh());
      assert.equal(apiCalls(state, 'POST', '/session/refresh').length >= 1, true, 'refresh was called');
      assert.equal(state.token, 'token-2');
      await page.evaluate(() => miniReloadCurrent());
      await page.waitForFunction(() => document.querySelectorAll('#mini-body .row').length > 0);
      const lastTodos = apiCalls(state, 'GET', '/todos').at(-1);
      assert.equal(lastTodos.auth, 'Bearer token-2', 'later requests use the new token');
      const leaks = await page.evaluate(() => [location.href, JSON.stringify(localStorage), JSON.stringify(sessionStorage), document.cookie].filter(text => text.includes('token-')));
      assert.deepEqual(leaks, []);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Session limit reached
    await check('mini asks to reopen when the refresh is refused', async () => {
      const { context, page, state } = await openMini(browser, { state: { sessionExpiresInMs: 9 * 60 * 1000, refreshStatus: 401 } });
      await goto(page, 'todo');
      await page.locator('#mini-fatal').waitFor({ state: 'visible' });
      assert.match(await page.locator('#mini-fatal').innerText(), /請關閉後重新打開 Mini App/);
      assert.equal(apiCalls(state, 'POST', '/session/refresh').length, 1);
      await context.close();
    });

    await check('mini shows the reopen notice when the session cannot be obtained', async () => {
      const { context, page } = await openMini(browser, { state: { sessionStatus: 401 } });
      await goto(page, 'todo');
      await page.locator('#mini-fatal').waitFor({ state: 'visible' });
      assert.match(await page.locator('#mini-fatal').innerText(), /請關閉後重新打開 Mini App/);
      await context.close();
    });

    await check('mini shows the rate limit notice for a 429 answer', async () => {
      const { context, page, state } = await openMini(browser);
      await goto(page, 'todo');
      await page.locator('#mini-body .row').first().waitFor();
      state.rateLimited = true;
      await page.evaluate(() => miniReloadCurrent());
      await page.locator('#mini-toast').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-toast-text').innerText(), '操作太頻繁，稍後再試');
      assert.equal(await page.locator('#mini-body .row').count() > 0, true, 'the data on screen stays');
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Selecting a day lists its items
    await check('mini calendar lists the items of the tapped day in time order, switches to week view and opens a todo', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      assert.equal(await page.locator('.calh b').innerText(), '2026 年 12 月');
      assert.deepEqual(apiCalls(state, 'GET', '/calendar').map(call => call.path), ['/calendar?from=2026-11-29&to=2027-01-02']);
      assert.equal(await page.locator('.grid .d[data-date="2026-12-11"] i').count(), 1, 'a dot on the day with items');
      assert.equal(await page.locator('.grid .d[data-date="2026-12-12"] i').count(), 0);
      await page.locator('.grid .d[data-date="2026-12-11"]').click();
      assert.equal(await page.locator('.sec-title').innerText(), '12/11（五）');
      assert.deepEqual(await page.locator('#mini-body .group .row').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim())), ['14:00 部署前檢查 未開始', '18:00 v2.3 部署 排程']);
      await shot(page, 'calendar');
      await page.locator('.seg button', { hasText: '週' }).click();
      await page.waitForFunction(() => document.querySelector('.calh b').textContent.includes('–'));
      assert.equal(await page.locator('.calh b').innerText(), '12/6 – 12/12', 'the week of the selected day');
      assert.equal(await page.locator('.grid .d').count(), 7);
      await page.locator('.seg button', { hasText: '月' }).click();
      await page.locator('.grid .d[data-date="2026-12-11"]').click();
      await page.locator('#mini-body .row', { hasText: '部署前檢查' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-sheet input[type=text]').inputValue(), '部署前檢查');
      assert.equal(await page.evaluate(() => window.__tg.backVisible), true, 'the BackButton is shown for the sheet');
      await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.equal(apiCalls(state, 'PATCH', '/todos/').length, 0, 'nothing changed, nothing sent');
      await page.locator('#mini-body .row', { hasText: '排程' }).click();
      assert.equal(await page.locator('#mini-sheet').isVisible(), false, 'schedules are read-only');
      assert.deepEqual(errors, []);
      await context.close();
    });

    const calendarTodos = () => [
      ...initialState().todos,
      todoRow({ id: 30, title: '部署報告', due_at: '2026-12-11 14:30', status: 'done', completed_at: '2026-12-06 09:30:00+08:00' }),
      todoRow({ id: 31, title: '無期限完成', status: 'done', completed_at: '2026-12-05 10:00:00+08:00' }),
      todoRow({ id: 32, title: '已取消的事', due_at: '2026-12-10 08:00', status: 'cancelled' }),
      todoRow({ id: 33, title: '十一月底完成', status: 'done', completed_at: '2026-11-30 12:00:00+08:00' }),
    ];
    const dayRows = (page, date) => page.locator('.grid .d[data-date="' + date + '"]').click()
      .then(() => page.locator('#mini-body .group .row').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim())));

    const statusTodos = () => [
      todoRow({ id: 41, title: '寄出合約', status: 'done', due_at: '2026-12-03 08:00', completed_at: '2026-12-03 09:30:00+08:00' }),
      todoRow({ id: 42, title: '整理預算表', status: 'open', due_at: '2026-12-03 10:00' }),
      todoRow({ id: 43, title: '備 release note', status: 'doing', due_at: '2026-12-03 11:00' }),
      todoRow({ id: 44, title: '回覆報價單', status: 'open', due_at: '2026-12-08 10:00' }),
      todoRow({ id: 45, title: '寫測試', status: 'doing', due_at: '2026-12-08 11:00' }),
      todoRow({ id: 46, title: '今天要做', status: 'open', due_at: '2026-12-06 15:00' }),
    ];
    const labelledRows = (page, date) => page.locator('.grid .d[data-date="' + date + '"]').click()
      .then(() => page.locator('#mini-body .group .row').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim())));

    // spectra-scenario: mini-app-ui / Todos show their status labels
    await check('mini calendar labels each todo with its status, a past due one as overdue and a schedule as a schedule', async () => {
      const { context, page, errors } = await openMini(browser, { state: { today: '2026-12-06', todos: statusTodos(), schedules: [{ kind: 'schedule', id: 31, title: 'v2.3 部署', date: '2026-12-03', time: '18:00' }] } });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      assert.deepEqual(await labelledRows(page, '2026-12-03'), ['09:30 ✓ 寄出合約 已完成', '10:00 整理預算表 逾期', '11:00 備 release note 逾期', '18:00 v2.3 部署 排程']);
      assert.deepEqual(await page.locator('#mini-body .group .row .pill').evaluateAll(pills => pills.map(pill => pill.dataset.status || '')), ['done', 'late', 'late', ''], 'the status of each row is on its label');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Future todos show not started or in progress
    await check('mini calendar labels a future todo not started or in progress and one due today is not overdue', async () => {
      const { context, page } = await openMini(browser, { state: { today: '2026-12-06', todos: statusTodos() } });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      assert.deepEqual(await labelledRows(page, '2026-12-08'), ['10:00 回覆報價單 未開始', '11:00 寫測試 進行中']);
      assert.deepEqual(await labelledRows(page, '2026-12-06'), ['15:00 今天要做 未開始'], 'due today is not before today');
      await context.close();
    });

    await check('mini calendar status labels have four different colours in the light and the dark theme', async () => {
      const colours = async scheme => {
        const { context, page } = await openMini(browser, { scheme, state: { today: '2026-12-06', todos: [...statusTodos(), todoRow({ id: 47, title: '三日前', status: 'open', due_at: '2026-12-08 12:00' })] } });
        await goto(page, 'cal');
        await page.locator('.grid .d').first().waitFor();
        await page.locator('.grid .d[data-date="2026-12-03"]').click();
        const done = await page.locator('.pill[data-status="done"]').evaluate(node => getComputedStyle(node).backgroundColor + '|' + getComputedStyle(node).color);
        const late = await page.locator('.pill[data-status="late"]').first().evaluate(node => getComputedStyle(node).backgroundColor + '|' + getComputedStyle(node).color);
        await page.locator('.grid .d[data-date="2026-12-08"]').click();
        const open = await page.locator('.pill[data-status="open"]').first().evaluate(node => getComputedStyle(node).backgroundColor + '|' + getComputedStyle(node).color);
        const doing = await page.locator('.pill[data-status="doing"]').first().evaluate(node => getComputedStyle(node).backgroundColor + '|' + getComputedStyle(node).color);
        if (scheme === 'dark') await shot(page, 'calendar-status-dark');
        await context.close();
        return [done, late, open, doing];
      };
      const light = await colours('light');
      const dark = await colours('dark');
      assert.equal(new Set(light).size, 4);
      assert.equal(new Set(dark).size, 4);
      assert.notDeepEqual(light, dark, 'the dark theme has its own colours');
    });

    // spectra-scenario: mini-app-ui / Done todo moves to its completion day
    await check('mini calendar puts a done todo on its completion day with a tick and not on its due day', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: { todos: calendarTodos() } });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      assert.deepEqual(apiCalls(state, 'GET', '/todos/completed').map(call => call.path), ['/todos/completed?from=2026-11-29&to=2027-01-02'], 'the same range as the calendar');
      assert.deepEqual(await dayRows(page, '2026-12-06'), ['09:30 ✓ 部署報告 已完成']);
      assert.equal(await page.locator('#mini-body .row.done-cal').count(), 1, 'faded');
      assert.deepEqual(await dayRows(page, '2026-12-11'), ['14:00 部署前檢查 未開始', '18:00 v2.3 部署 排程'], 'not on the due day');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Done todo without due date appears on its completion day
    await check('mini calendar lists a done todo without due date on its completion day and marks the day', async () => {
      const { context, page } = await openMini(browser, { state: { todos: calendarTodos() } });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      assert.equal(await page.locator('.grid .d[data-date="2026-12-05"] i').count(), 1, 'the day is marked');
      assert.deepEqual(await dayRows(page, '2026-12-05'), ['09:00 ✓ 寄出合約 已完成', '10:00 ✓ 無期限完成 已完成']);
      await page.locator('#mini-body .row', { hasText: '無期限完成' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.getByLabel('標題').inputValue(), '無期限完成', 'a done row still opens the edit sheet');
      await context.close();
    });

    const spanTodo = (fields, span) => todoRow({ ...fields, span: { open_end: false, overdue_from: null, ...span } });
    const progressTodos = () => [
      spanTodo({ id: 51, title: 'A 提前開始', status: 'doing', start_at: '2026-12-15 09:00', start_date: '2026-12-15', start_time: '09:00', due_at: '2026-12-18' }, { span_start: '2026-12-15', span_end: '2026-12-18', phase: 'in_progress' }),
      spanTodo({ id: 52, title: 'B 沒有截止', status: 'doing', start_at: '2026-12-14', start_date: '2026-12-14' }, { span_start: '2026-12-14', span_end: '2026-12-16', open_end: true, phase: 'in_progress' }),
      spanTodo({ id: 53, title: 'C 逾期進行', status: 'doing', start_at: '2026-12-10', start_date: '2026-12-10', due_at: '2026-12-13' }, { span_start: '2026-12-10', span_end: '2026-12-16', overdue_from: '2026-12-14', phase: 'in_progress' }),
      spanTodo({ id: 54, title: 'D 該開始了', status: 'open', start_at: '2026-12-15', start_date: '2026-12-15', due_at: '2026-12-18' }, { span_start: '2026-12-15', span_end: '2026-12-18', phase: 'should_start' }),
      spanTodo({ id: 55, title: 'E 早該開始', status: 'open', start_at: '2026-12-08', start_date: '2026-12-08', due_at: '2026-12-12' }, { span_start: '2026-12-08', span_end: '2026-12-16', overdue_from: '2026-12-13', phase: 'should_start' }),
      spanTodo({ id: 56, title: 'F 之後開始', status: 'open', start_at: '2026-12-17', start_date: '2026-12-17', due_at: '2026-12-19' }, { span_start: '2026-12-17', span_end: '2026-12-19', phase: 'planned' }),
    ];
    const progressRows = (page, heading) => page.locator('#mini-progress .sec-title', { hasText: heading }).locator('xpath=following-sibling::div[1]').locator('.row')
      .evaluateAll(rows => rows.map(row => [Number(row.dataset.id), row.innerText.replace(/\s+/g, ' ').trim(), !!row.querySelector('.late')]));

    // spectra-scenario: mini-app-ui / In-progress block counts the days
    // spectra-scenario: mini-app-ui / Should-start list
    await check('mini calendar shows today\'s in-progress todos with their day counts and the todos that should have started', async () => {
      const today = new Date('2026-12-16T10:00:00+08:00');
      const { context, page, state, errors } = await openMini(browser, { now: today, state: { today: '2026-12-16', todos: progressTodos(), schedules: [] } });
      await goto(page, 'cal');
      await page.locator('#mini-progress').waitFor();
      assert.deepEqual(await progressRows(page, '進行中'), [
        [53, 'C 逾期進行 第 7 天，逾期 3 天', true],
        [52, 'B 沒有截止 第 3 天，沒有截止日', false],
        [51, 'A 提前開始 第 2 天，還剩 2 天', false],
      ]);
      assert.deepEqual(await progressRows(page, '該開始了'), [
        [55, 'E 早該開始 12/8 預定開始，逾期 4 天', true],
        [54, 'D 該開始了 12/15 預定開始', false],
      ]);
      assert.equal(await page.locator('#mini-progress', { hasText: 'F 之後開始' }).count(), 0, 'a planned todo is not in the block');
      const block = await page.locator('#mini-progress').boundingBox();
      const grid = await page.locator('.cal').boundingBox();
      assert(block.y + block.height <= grid.y, 'the block is above the grid');
      await shot(page, 'calendar-progress');

      // 選到別的日子，區塊仍以今天為準
      await page.locator('.grid .d[data-date="2026-12-20"]').click();
      assert.equal(await page.locator('#mini-progress .row').count(), 5);

      // 換到下個月：今天不在格子裡時另外查今天
      await page.locator('.calh .nav[aria-label="下個月"]').click();
      await page.waitForFunction(() => document.querySelector('.calh b').textContent === '2027 年 1 月');
      assert(apiCalls(state, 'GET', '/calendar').some(call => call.path === '/calendar?from=2026-12-16&to=2026-12-16'), 'today is read on its own');
      assert.equal(await page.locator('#mini-progress .row').count(), 5);

      await page.locator('#mini-progress .row[data-id="52"]').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.getByLabel('標題').inputValue(), 'B 沒有截止', 'tapping a row opens its edit sheet');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Selected day lists covering todos
    await check('mini calendar lists a todo on every day of its span and marks only its start and due days', async () => {
      const { context, page } = await openMini(browser, { now: new Date('2026-12-16T10:00:00+08:00'), state: { today: '2026-12-16', todos: [progressTodos()[0]], schedules: [] } });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      for (const [date, marked] of [['2026-12-15', 1], ['2026-12-16', 0], ['2026-12-17', 0], ['2026-12-18', 1]]) {
        assert.equal(await page.locator('.grid .d[data-date="' + date + '"] i').count(), marked, date + ' marked ' + marked);
      }
      const listed = date => page.locator('.grid .d[data-date="' + date + '"]').click()
        .then(() => page.locator('#mini-body > .group .row').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim())));
      assert.deepEqual(await listed('2026-12-16'), ['全天 A 提前開始 進行中']);
      assert.deepEqual(await listed('2026-12-18'), ['全天 A 提前開始 進行中'], 'a due date without a time is all day');
      assert.deepEqual(await listed('2026-12-19'), ['這天沒有行程']);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / No block when nothing is in progress
    await check('mini calendar shows no in-progress block when nothing is in progress or should have started', async () => {
      const { context, page, errors } = await openMini(browser, { now: new Date('2026-12-16T10:00:00+08:00'), state: { today: '2026-12-16', todos: [progressTodos()[5]], schedules: [] } });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      assert.equal(await page.locator('#mini-progress').count(), 0);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Cancelled todo is hidden
    await check('mini calendar never lists a cancelled todo', async () => {
      const { context, page } = await openMini(browser, { state: { todos: calendarTodos() } });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      assert.deepEqual(await dayRows(page, '2026-12-10'), ['全天 整理 Q4 預算表 未開始']);
      assert.equal(await page.locator('#mini-body', { hasText: '已取消的事' }).count(), 0);
      await context.close();
    });

    await check('mini calendar loading does not change the completed list of the todos tab', async () => {
      const { context, page, state } = await openMini(browser, { state: { todos: calendarTodos() } });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      state.completedDelay = 400; // the November reload is slower than the click, as on a slow connection
      // 11-30 is a day of the previous month: tapping it moves the calendar to November and reloads, so wait for that day's row
      await page.locator('.grid .d[data-date="2026-11-30"]').click();
      await page.locator('#mini-body .row', { hasText: '十一月底完成' }).waitFor();
      assert.equal(await page.locator('.calh b').innerText(), '2026 年 11 月');
      assert.equal(await page.locator('.grid .d.sel').getAttribute('data-date'), '2026-11-30', 'the tapped day is selected');
      assert.deepEqual(await page.locator('#mini-body .group .row').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim())), ['12:00 ✓ 十一月底完成 已完成'], 'the calendar knows the older completion');
      await page.locator('.tabs [data-tab="todo"]').click();
      await page.locator('#mini-fab').waitFor({ state: 'visible' });
      await page.locator('.fold', { hasText: '已完成' }).click();
      await page.locator('#mini-body .row', { hasText: '寄出合約' }).waitFor();
      assert.equal(await page.locator('#mini-body .row', { hasText: '十一月底完成' }).count(), 0, 'outside the last 7 days');
      assert.equal(await page.locator('#mini-body .row', { hasText: '部署報告' }).count(), 1);
      await context.close();
    });
    // The phone can be in any time zone: the days of the lists follow the Taiwan date the server reports, whatever the device offset.
    // 2026-03-09 is the day after the clocks of America/Los_Angeles moved forward, where "a day earlier" is 23 hours of milliseconds.
    await check('mini todo dates are calendar days whatever the device time zone, also across a clock change', async () => {
      const now = new Date('2026-03-09T10:00:00+08:00');
      const todos = [
        todoRow({ id: 70, title: '昨天做完', status: 'done', completed_at: '2026-03-08 20:00:00+08:00' }),
        todoRow({ id: 71, title: '今天做完', status: 'done', completed_at: '2026-03-09 08:00:00+08:00' }),
        todoRow({ id: 72, title: '週日到期', due_at: '2026-03-15 09:00' }),
        todoRow({ id: 73, title: '下週到期', due_at: '2026-03-16' }),
      ];
      for (const timezoneId of ['America/Los_Angeles', 'Pacific/Auckland', 'Asia/Taipei']) {
        const { context, page, state, errors } = await openMini(browser, { now, timezoneId, state: { today: '2026-03-09', todos } });
        await goto(page, 'todo');
        await page.locator('#mini-body .row').first().waitFor();
        assert.deepEqual(await page.locator('.sec-title').allInnerTexts(), ['本週', '之後'], timezoneId + ': Sunday still belongs to this week');
        await page.locator('.fold', { hasText: '已完成' }).click();
        await page.locator('#mini-body .row', { hasText: '昨天做完' }).waitFor();
        assert.deepEqual(apiCalls(state, 'GET', '/todos/completed').map(call => call.path), ['/todos/completed?from=2026-03-03&to=2026-03-09'], timezoneId + ': seven calendar days');
        assert.deepEqual((await page.locator('.sec-title').allInnerTexts()).slice(-2), ['今天', '昨天'], timezoneId);
        await page.locator('.fold', { hasText: '顯示更早' }).click();
        await page.waitForFunction(() => document.querySelector('.fold:last-child') !== null);
        assert.equal(apiCalls(state, 'GET', '/todos/completed').at(-1).path, '/todos/completed?from=2026-02-24&to=2026-03-02', timezoneId + ': the previous seven days');
        assert.deepEqual(errors, []);
        await context.close();
      }
    });
    await check('mini calendar moves between months', async () => {
      const { context, page, state } = await openMini(browser);
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      await page.locator('.calh .nav[aria-label="下個月"]').click();
      await page.waitForFunction(() => document.querySelector('.calh b').textContent === '2027 年 1 月');
      assert.equal(apiCalls(state, 'GET', '/calendar').at(-1).path, '/calendar?from=2026-12-27&to=2027-02-06');
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Completing a todo
    await check('mini todos groups by due date and completes a todo with a PATCH', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'todo');
      await page.locator('#mini-body .row').first().waitFor();
      assert.deepEqual(await page.locator('.sec-title').allInnerTexts(), ['今天', '本週', '之後', '無期限']);
      assert.deepEqual(await page.locator('#mini-body .group').first().locator('.row').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim())), ['回覆 Ben 報價單 今天 17:00']);
      await page.locator('#mini-fab').waitFor({ state: 'visible' });
      await shot(page, 'todos');
      assert.equal(await page.locator('.fold').getAttribute('aria-expanded'), 'false', 'completed todos are folded');
      await page.getByLabel('完成：回覆 Ben 報價單').click();
      await page.waitForFunction(() => !document.body.innerText.includes('回覆 Ben 報價單'));
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/1').map(call => call.body), [{ status: 'done' }]);
      assert.equal(await page.evaluate(() => window.__tg.haptics.join()), 'success');
      await page.locator('.fold').click();
      await page.locator('#mini-body .row', { hasText: '寄出合約' }).waitFor();
      assert.equal(await page.locator('#mini-body .row', { hasText: '回覆 Ben 報價單' }).count(), 1, 'the completed todo is in the completed group');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Failed completion is reverted
    await check('mini todos puts a todo back and shows an error when completing fails', async () => {
      const { context, page } = await openMini(browser, { state: { patchStatus: 500 } });
      await goto(page, 'todo');
      await page.locator('#mini-body .row').first().waitFor();
      await page.getByLabel('完成：回覆 Ben 報價單').click();
      await page.locator('#mini-toast.err').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-toast-text').innerText(), '寫入待辦失敗');
      assert.equal(await page.locator('#mini-body .group').first().locator('.row', { hasText: '回覆 Ben 報價單' }).count(), 1, 'back in its group');
      assert.equal(await page.getByLabel('完成：回覆 Ben 報價單').count(), 1, 'not checked');
      assert.equal(await page.evaluate(() => window.__tg.haptics.length), 0);
      await context.close();
    });

    // today's group holds an open todo with a time and a todo in progress without one
    const doingTodos = () => [...initialState().todos, todoRow({ id: 6, title: '備 v2.3 release note', status: 'doing', due_at: '2026-12-07' })];
    const rowTexts = page => page.locator('#mini-body .group').first().locator('.row').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim()));

    // spectra-scenario: mini-app-ui / Todo in progress is marked and listed first
    await check('mini todos lists a todo in progress first with a half-filled circle and a label', async () => {
      const { context, page, errors } = await openMini(browser, { state: { todos: doingTodos() } });
      await goto(page, 'todo');
      await page.locator('#mini-body .row').first().waitFor();
      assert.deepEqual(await rowTexts(page), ['備 v2.3 release note 進行中 今天', '回覆 Ben 報價單 今天 17:00']);
      const first = page.locator('#mini-body .group').first().locator('.row').first();
      assert.equal(await first.locator('.chk.doing').count(), 1, 'a half-filled circle');
      assert.equal(await first.locator('.pill.doing').innerText(), '進行中');
      assert.equal(await page.locator('#mini-body .chk.doing').count(), 1, 'only the todo in progress');
      await shot(page, 'todos-doing');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini todos completes a todo in progress with the circle', async () => {
      const { context, page, state } = await openMini(browser, { state: { todos: doingTodos() } });
      await goto(page, 'todo');
      await page.getByLabel('完成：備 v2.3 release note').click();
      await page.waitForFunction(() => !document.body.innerText.includes('備 v2.3 release note'));
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/6').map(call => call.body), [{ status: 'done' }]);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Status changed from the sheet is saved at once
    await check('mini todo sheet saves a tapped status at once and keeps the sheet open', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: { todos: doingTodos(), patchDelay: 400 } });
      await goto(page, 'todo');
      await page.locator('#mini-body .row', { hasText: '回覆 Ben 報價單' }).locator('.t').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      const control = page.locator('#mini-status');
      assert.deepEqual(await control.locator('button').allInnerTexts(), ['未開始', '進行中', '已完成']);
      assert.equal(await control.locator('button[aria-pressed="true"]').innerText(), '未開始', 'the current status is selected');
      await control.getByRole('button', { name: '進行中' }).click();
      assert.equal(await control.locator('button[aria-pressed="true"]').innerText(), '進行中', 'the selection moves at once');
      await shot(page, 'todo-status-sheet');
      assert.equal(await control.locator('button:disabled').count(), 3, 'disabled while saving');
      await page.waitForFunction(() => document.querySelectorAll('#mini-status button:disabled').length === 0);
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/1').map(call => call.body), [{ status: 'doing' }], 'no save press needed');
      assert.equal(await page.locator('#mini-sheet').isVisible(), true, 'the sheet stays open');
      assert.equal(await page.locator('#mini-body .row', { hasText: '回覆 Ben 報價單' }).locator('.pill.doing').innerText(), '進行中', 'the list behind shows the label');
      assert.equal(await page.evaluate(() => window.__tg.haptics.length), 0, 'no haptic for in progress');
      await control.getByRole('button', { name: '已完成' }).click();
      await page.waitForFunction(() => document.querySelectorAll('#mini-status button:disabled').length === 0);
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/1').map(call => call.body).at(-1), { status: 'done' });
      assert.equal(await page.evaluate(() => window.__tg.haptics.join()), 'success');
      assert.equal(await control.locator('button[aria-pressed="true"]').innerText(), '已完成');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Failed status change reverts the control
    await check('mini todo sheet reverts the status control and shows an error when the change fails', async () => {
      const { context, page, state } = await openMini(browser, { state: { todos: doingTodos(), patchStatus: 500 } });
      await goto(page, 'todo');
      await page.locator('#mini-body .row', { hasText: '回覆 Ben 報價單' }).locator('.t').click();
      await page.locator('#mini-status').waitFor();
      await page.locator('#mini-status').getByRole('button', { name: '進行中' }).click();
      await page.locator('#mini-sheet .form-error').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-sheet .form-error').innerText(), '寫入待辦失敗');
      assert.equal(await page.locator('#mini-status button[aria-pressed="true"]').innerText(), '未開始');
      assert.equal(await page.locator('#mini-status button:disabled').count(), 0, 'usable again');
      assert.equal(await page.locator('#mini-body .row', { hasText: '回覆 Ben 報價單' }).locator('.pill.doing').count(), 0);
      assert.equal(apiCalls(state, 'PATCH', '/todos/1').length, 1);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / New todo has no status control
    await check('mini add sheet has no status control and a cancelled todo has none either', async () => {
      const cancelled = todoRow({ id: 7, title: '已取消的事', status: 'cancelled', due_at: '2026-12-11 09:00' });
      const { context, page } = await openMini(browser, { state: { todos: [...initialState().todos, cancelled] } });
      await goto(page, 'todo');
      await page.locator('#mini-fab').waitFor({ state: 'visible' });
      await page.locator('#mini-fab').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-status').count(), 0);
      await page.evaluate(() => miniCloseSheet());
      await page.evaluate(() => miniOpenTodo(7));
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.getByLabel('標題').inputValue(), '已取消的事');
      assert.equal(await page.locator('#mini-status').count(), 0, 'a cancelled todo has no status control');
      await context.close();
    });
    const doneRow = (id, title, completedAt) => todoRow({ id, title, status: 'done', completed_at: completedAt + '+08:00' });
    const weeksOfDone = () => [
      ...initialState().todos.filter(todo => todo.status !== 'done'),
      doneRow(20, '今天完成的', '2026-12-07 09:00:00'), doneRow(21, '昨天完成的', '2026-12-06 20:00:00'), doneRow(22, '上週五完成的', '2026-12-04 08:30:00'),
      doneRow(23, '更早的週六', '2026-11-28 10:00:00'), doneRow(24, '更早的週五', '2026-11-20 10:00:00'),
    ];
    const completedRequests = state => apiCalls(state, 'GET', '/todos/completed').map(call => call.path);

    // spectra-scenario: mini-app-ui / Completed todos are grouped by day for the last week
    // spectra-scenario: mini-app-ui / Show earlier appends the previous week
    await check('mini completed todos load the last 7 days grouped by day and append earlier weeks', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: { todos: weeksOfDone() } });
      await goto(page, 'todo');
      await page.locator('#mini-body .row').first().waitFor();
      assert.deepEqual(completedRequests(state), [], 'nothing is read while folded');
      await page.locator('.fold', { hasText: '已完成' }).click();
      await page.locator('#mini-body .row', { hasText: '上週五完成的' }).waitFor();
      assert.deepEqual(completedRequests(state), ['/todos/completed?from=2026-12-01&to=2026-12-07']);
      const titles = await page.locator('#mini-body .sec-title').allInnerTexts();
      assert.deepEqual(titles.slice(-3), ['今天', '昨天', '12/4（五）'], 'newest first');
      assert.equal(await page.locator('#mini-body .row', { hasText: '更早的週六' }).count(), 0);
      assert.equal(await page.locator('.fold', { hasText: '顯示更早' }).count(), 1);

      await page.locator('.fold', { hasText: '顯示更早' }).click();
      await page.locator('#mini-body .row', { hasText: '更早的週六' }).waitFor();
      assert.deepEqual(completedRequests(state).at(-1), '/todos/completed?from=2026-11-24&to=2026-11-30');
      assert.deepEqual((await page.locator('#mini-body .sec-title').allInnerTexts()).slice(-4), ['今天', '昨天', '12/4（五）', '11/28（六）'], 'appended below');
      assert.equal(await page.locator('#mini-body .row', { hasText: '更早的週五' }).count(), 0);

      await page.locator('.fold', { hasText: '顯示更早' }).click();
      await page.locator('#mini-body .row', { hasText: '更早的週五' }).waitFor();
      assert.deepEqual(completedRequests(state).at(-1), '/todos/completed?from=2026-11-17&to=2026-11-23');
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('mini todos adds, edits and cancels a todo from the sheet', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'todo');
      await page.locator('#mini-fab').waitFor({ state: 'visible' });
      await page.locator('#mini-fab').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      await page.locator('#mini-sheet-body .full', { hasText: '新增' }).click();
      assert.equal(await page.locator('.form-error').innerText(), '標題不能空白');
      await page.getByLabel('標題').fill('訂機票');
      await page.getByLabel('到期日').fill('2026-12-08');
      await page.getByLabel('類型').selectOption('2');
      await page.getByLabel('備註').fill('靠窗');
      await page.locator('#mini-sheet-body .full', { hasText: '新增' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.deepEqual(apiCalls(state, 'POST', '/todos').at(-1).body, { title: '訂機票', content: '靠窗', type_id: 2, due_at: '2026-12-08' });
      await page.locator('#mini-body .row', { hasText: '訂機票' }).waitFor();

      await page.locator('#mini-body .row', { hasText: '整理 Q4 預算表' }).locator('.t').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.getByLabel('到期日').inputValue(), '2026-12-10');
      await page.getByLabel('標題').fill('整理 Q4 預算表（定稿）');
      await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/2').map(call => call.body), [{ title: '整理 Q4 預算表（定稿）' }]);

      await page.locator('#mini-body .row', { hasText: '買咖啡' }).locator('.t').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      await page.evaluate(() => { window.__tg.confirmAnswer = false; });
      await page.locator('#mini-sheet-body .danger').click();
      assert.equal(await page.evaluate(() => window.__tg.confirms.length), 1, 'the cancel asks first');
      assert.equal(apiCalls(state, 'PATCH', '/todos/4').length, 0, 'declined: nothing sent');
      await page.evaluate(() => { window.__tg.confirmAnswer = true; });
      await page.locator('#mini-sheet-body .danger').click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/4').map(call => call.body), [{ status: 'cancelled' }]);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Edit sheet has no due time field
    await check('mini todo sheet has no time field and keeps the due time when the date is not changed', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'todo');
      await page.locator('#mini-body .row', { hasText: '回覆 Ben 報價單' }).locator('.t').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.getByLabel('到期日').inputValue(), '2026-12-07');
      assert.equal(await page.locator('#mini-sheet input[type=time]').count(), 0, 'no time input');
      assert.equal(await page.getByLabel('時間').count(), 0);
      await page.getByLabel('標題').fill('回覆 Ben 報價單（改）');
      await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/1').map(call => call.body), [{ title: '回覆 Ben 報價單（改）' }], 'no due_at, so the 17:00 stays');
      assert.equal(state.todos.find(todo => todo.id === 1).due_at, '2026-12-07 17:00');
      assert.match(await page.locator('#mini-body .row', { hasText: '回覆 Ben 報價單（改）' }).innerText(), /今天 17:00/, 'the list still shows the time');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini todo sheet sends the new date when it is changed and null when it is cleared', async () => {
      const { context, page, state } = await openMini(browser);
      await goto(page, 'todo');
      await page.locator('#mini-body .row', { hasText: '整理 Q4 預算表' }).locator('.t').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      await page.getByLabel('到期日').fill('2026-12-12');
      await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      await page.locator('#mini-body .row', { hasText: '整理 Q4 預算表' }).locator('.t').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.getByLabel('到期日').inputValue(), '2026-12-12');
      await page.getByLabel('到期日').fill('');
      await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/2').map(call => call.body), [{ due_at: '2026-12-12' }, { due_at: null }]);
      await context.close();
    });

    await check('mini add sheet sends no due_at without a date', async () => {
      const { context, page, state } = await openMini(browser);
      await goto(page, 'todo');
      await page.locator('#mini-fab').click();
      await page.getByLabel('標題').fill('沒有日期');
      await page.locator('#mini-sheet-body .full', { hasText: '新增' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.deepEqual(apiCalls(state, 'POST', '/todos').at(-1).body, { title: '沒有日期', content: '' });
      await context.close();
    });
    await check('mini inbox lists pending, added-to-todo and expired advice with their kind labels', async () => {
      const { context, page, errors } = await openMini(browser, { state: {} });
      await goto(page, 'inbox');
      await page.locator('#mini-body .row').first().waitFor();
      assert.deepEqual(await page.locator('.sec-title').allInnerTexts(), ['待處理 · 2', '已轉待辦 · 1']);
      assert.deepEqual(await page.locator('#mini-body .group').first().locator('.row').evaluateAll(rows => rows.map(row => row.querySelector('.pill').textContent)), ['知會', '待辦']);
      assert.equal(await page.locator('.tabs [data-tab="inbox"] .badge').innerText(), '2');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini inbox puts expired advice last', async () => {
      const state = initialState();
      state.advice.push({ ...state.advice[1], id: 300, summary: '過期的建議', expired: true });
      const { context, page } = await openMini(browser, { state: { advice: state.advice } });
      await goto(page, 'inbox');
      await page.locator('#mini-body .row').first().waitFor();
      assert.deepEqual(await page.locator('.sec-title').allInnerTexts(), ['待處理 · 2', '已轉待辦 · 1', '已過期 · 1']);
      assert.equal(await page.locator('#mini-body .row.old').count(), 1);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Informational memo saved from the phone
    await check('mini saves the memo of an informational advice, leaves the list and offers an undo', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'inbox');
      await page.locator('#mini-body .row[data-id="212"]').click();
      await page.locator('#mini-memo').waitFor();
      assert.equal(await page.locator('#mini-memo .mt').innerText(), 'ProjectX v2.3 部署時間');
      await page.locator('#mini-related').waitFor();
      await shot(page, 'detail');
      await page.locator('#mini-memo-save').click();
      await page.locator('#mini-toast-text', { hasText: '已記下' }).waitFor();
      assert.deepEqual(apiCalls(state, 'POST', '/inbox/advice/212/memo').map(call => call.body), [{ title: 'ProjectX v2.3 部署時間', content: 'v2.3 於 12/11（五）18:00 部署', tag: 'ProjectX', expires_at: '2026-12-12' }]);
      assert.equal(await page.locator('#mini-toast-text').innerText(), '已記下 M-231 · 卡片已收進已處理');
      assert.equal(await page.locator('#mini-detail').isVisible(), false, 'back on the list');
      assert.equal(await page.locator('#mini-body .row[data-id="212"]').count(), 0, 'gone from the list');
      assert.equal(await page.evaluate(() => window.__tg.haptics.join()), 'success');
      await page.locator('#mini-toast-undo').click();
      await page.locator('#mini-body .row[data-id="212"]').waitFor();
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/212/restore').length, 1);
      assert.deepEqual(errors, []);
      await context.close();
    });

    const savedFixture = more => {
      const state = initialState();
      const advice = state.advice.map(entry => entry.id === 213 ? { ...entry, memo: { title: 'ACME 採購窗口改為 Cathy', content: '窗口由 Ben 改為 Cathy', tag: 'ACME', expires_at: null }, memories: [{ id: 233, display_title: 'ACME 採購窗口改為 Cathy' }], ...more } : entry);
      return {
        advice,
        memories: [{ id: 233, title: 'ACME 採購窗口改為 Cathy', display_title: 'ACME 採購窗口改為 Cathy', content: '窗口由 Ben 改為 Cathy（cathy@acme.example）', tag: 'ACME', expires_at: null, expired: false }],
        related: { memories: [{ id: 233, display_title: 'ACME 採購窗口改為 Cathy', reason: '同標籤', expired: false }, { id: 17, display_title: 'ACME 舊窗口', reason: '同標籤', expired: true }], advice: [] },
      };
    };

    // spectra-scenario: mini-app-ui / Saved memory replaces the draft on the phone
    await check('mini shows the saved memory card instead of the draft and the memo button, and saves another one', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: savedFixture() });
      await goto(page, 'inbox/213');
      await page.locator('.saved .mt').waitFor();
      assert.equal(await page.locator('.saved').count(), 1);
      assert.equal(await page.locator('.saved .hd').innerText(), '已記下 M-233');
      assert.equal(await page.locator('.saved .mt').innerText(), 'ACME 採購窗口改為 Cathy');
      assert.equal(await page.locator('.saved .mc').innerText(), '窗口由 Ben 改為 Cathy（cathy@acme.example）');
      assert.deepEqual(await page.locator('.saved .chip').allInnerTexts(), ['# ACME', '永久']);
      assert.equal(await page.locator('#mini-memo').count(), 0, 'no draft card');
      assert.equal(await page.locator('#mini-memo-save').count(), 0, 'no 記下來 in the bottom bar');
      assert.equal(await page.locator('#mini-actions .p').innerText(), '加入待辦');
      assert.equal(await page.locator('.saved a').count(), 0, 'no link to the context page on the phone');
      await shot(page, 'saved');

      await page.locator('#mini-memo-more').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-sheet-title').innerText(), '再記一筆');
      assert.equal(await page.getByLabel('標題').inputValue(), 'ACME 採購窗口改為 Cathy', 'prefilled from the draft');
      assert.deepEqual(await page.locator('#mini-sheet .sim label').allInnerTexts(), ['新增一筆', '取代 M-17 ACME 舊窗口（已過期）'], 'the memory saved from this advice is not offered');
      await page.getByLabel('標題').fill('ACME 第二筆');
      await page.locator('#mini-sheet-body .full', { hasText: '記下來' }).click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      await page.locator('.saved[data-id="234"]').waitFor();
      assert.deepEqual(apiCalls(state, 'POST', '/inbox/advice/213/memo').map(call => call.body), [{ title: 'ACME 第二筆', content: '窗口由 Ben 改為 Cathy', tag: 'ACME', expires_at: '' }]);
      assert.deepEqual(await page.locator('.saved').evaluateAll(nodes => nodes.map(node => node.dataset.id)), ['233', '234']);
      assert.equal(await page.locator('.saved[data-id="233"] #mini-memo-more').count(), 0, 'only the last card offers another');
      assert.equal(await page.locator('.saved[data-id="234"] .mt').innerText(), 'ACME 第二筆');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini shows a deleted saved memory as deleted', async () => {
      const { context, page } = await openMini(browser, { state: { ...savedFixture(), memories: [] } });
      await goto(page, 'inbox/213');
      await page.locator('.saved .hd', { hasText: '這筆記憶已刪除' }).waitFor();
      assert.equal(await page.locator('.saved .hd').innerText(), '已記下 M-233（這筆記憶已刪除）');
      assert.equal(await page.locator('.saved .mt').count(), 0);
      await context.close();
    });
    // spectra-scenario: mini-app-ui / Bottom bar has both buttons
    // spectra-scenario: mini-app-ui / Mark as not needed on the phone
    await check('mini marks an advice as not needed from the row above the bottom bar', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'inbox/213');
      await page.locator('#mini-dismiss-row').waitFor();
      assert.deepEqual(await page.locator('#mini-dismiss-row button').allInnerTexts(), ['已處理', '不需要']);
      const widths = await page.locator('#mini-dismiss-row button').evaluateAll(nodes => nodes.map(node => Math.round(node.getBoundingClientRect().width)));
      assert.equal(widths[0], widths[1], 'the two buttons share the width');
      assert.equal(await page.locator('#mini-dismiss-row').evaluate(node => node.nextElementSibling.classList.contains('btnrow')), true, 'the row sits above the buttons');
      assert.equal(await page.locator('#mini-actions [aria-label="略過"]').count(), 0, 'no single dismiss button');
      await shot(page, 'dismiss-row');

      await page.locator('#mini-dismiss-not-needed').click();
      await page.locator('#mini-toast-text', { hasText: '已標為不需要' }).waitFor();
      assert.equal(await page.locator('#mini-toast-text').innerText(), '已標為不需要');
      assert.deepEqual(apiCalls(state, 'POST', '/inbox/advice/213/dismiss').map(call => call.body), [{ reason: 'not_needed' }]);
      assert.equal(state.advice.some(entry => entry.id === 213), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Kind label switches the bottom bar
    await check('mini kind label switches the primary action of the bottom bar', async () => {
      const { context, page, state } = await openMini(browser);
      await goto(page, 'inbox/212');
      await page.locator('#mini-actions').waitFor();
      assert.equal(await page.locator('#mini-actions .p').innerText(), '記下來');
      await page.locator('#mini-kind').click();
      await page.locator('#mini-kind-action').click();
      await page.waitForFunction(() => document.querySelector('#mini-actions .p').textContent === '加入待辦');
      assert.deepEqual(apiCalls(state, 'POST', '/inbox/advice/212/kind').map(call => call.body), [{ kind: 'action' }]);
      assert.equal(await page.locator('#mini-memo-save').innerText(), '記下來');
      await page.locator('#mini-accept').click();
      await page.locator('#mini-todo-ref').waitFor();
      assert.equal(await page.locator('#mini-todo-ref').innerText(), '已加入待辦 T-58');
      await context.close();
    });

    // 追蹤中的建議：開始等的時間是 12/4，凍結時鐘在 12/7，已等 3 天
    const trackedAdvice = (id, tracking, more) => ({
      id, chat_title: '業務群', thread_title: null, title: '等 Ben 的報價單', summary: 'Ben 說週五前給報價', facts: [], next_step: '', questions: [], reply_draft: null,
      sent_at: '2026-12-04 02:00:00', todo_ref: null, expired: false, kind: 'track', memo: null, memo_tag: '', memories: [],
      tracking: { waiting_on: '王小明', waiting_for: '報價單', due_date: null, since: '2026-12-04T10:00:00+08:00', ...tracking }, ...more,
    });
    const trackedState = more => {
      const state = initialState();
      return { advice: [...state.advice, trackedAdvice(301, { due_date: '2026-12-19' }), trackedAdvice(302, { waiting_on: '李四' })], ...more };
    };

    // spectra-scenario: mini-app-ui / Tracked Advice on the phone
    await check('mini lists tracked advice between pending and added-to-todo with whom it waits on, not counted as pending', async () => {
      const { context, page, errors } = await openMini(browser, { state: trackedState() });
      await goto(page, 'inbox');
      await page.locator('#mini-body .row').first().waitFor();
      assert.deepEqual(await page.locator('.sec-title').allInnerTexts(), ['待處理 · 2', '追蹤中 · 2', '已轉待辦 · 1']);
      const row = id => page.locator(`#mini-body .row[data-id="${id}"]`);
      assert.equal(await row(301).locator('.pill').innerText(), '追蹤');
      assert.equal(await row(301).locator('.sub.track').innerText(), '等 王小明 · 期限 12/19');
      assert.equal(await row(302).locator('.sub.track').innerText(), '等 李四 · 已等 3 天');
      assert.equal(await row(301).locator('.t > div').nth(1).evaluate(node => node.classList.contains('track')), true, 'the tracking line is the second line');
      assert.equal(await page.locator('.tabs [data-tab="inbox"] .badge').innerText(), '2');
      await shot(page, 'tracked-list');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini tracked detail shows the tracking with an edit sheet and a bottom bar with nudge and close', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: trackedState({ trackingAnswers: [{ status: 400, body: { ok: false, error: '等誰最多 40 字' } }] }) });
      await goto(page, 'inbox/301');
      await page.locator('#mini-tracking').waitFor();
      assert.deepEqual(await page.locator('#mini-tracking dt').allInnerTexts(), ['等誰', '等什麼', '期限']);
      assert.deepEqual(await page.locator('#mini-tracking dd').allInnerTexts(), ['王小明', '報價單', '12/19 · 已等 3 天']);
      assert.equal(await page.locator('#mini-actions .p').innerText(), '催');
      assert.equal(await page.locator('#mini-close').innerText(), '結案');
      assert.deepEqual(await page.locator('#mini-dismiss-row button').allInnerTexts(), ['不需要']);
      assert.equal(await page.locator('#mini-memo-save, #mini-accept').count(), 0, 'no 記下來 or 加入待辦');
      assert.equal(await page.locator('#mini-kind').innerText(), '追蹤 ⇄');
      await shot(page, 'tracked-detail');

      await page.locator('#mini-tracking-edit').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-sheet-title').innerText(), '編輯追蹤');
      assert.equal(await page.locator('#mini-tracking-waiting-on').inputValue(), '王小明');
      assert.equal(await page.locator('#mini-tracking-due-date').inputValue(), '2026-12-19');
      await page.locator('#mini-tracking-save').click();
      await page.locator('#mini-tracking-error').waitFor();
      assert.equal(await page.locator('#mini-tracking-error').innerText(), '等誰最多 40 字');
      await page.locator('#mini-tracking-waiting-on').fill('王大明');
      await page.locator('#mini-tracking-waiting-for').fill('新版報價單');
      await page.locator('#mini-tracking-clear-due').click();
      await page.locator('#mini-tracking-save').click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.deepEqual(apiCalls(state, 'POST', '/inbox/advice/301/tracking').map(call => call.body), [
        { waiting_on: '王小明', waiting_for: '報價單', due_date: '2026-12-19' },
        { waiting_on: '王大明', waiting_for: '新版報價單', due_date: null },
      ]);
      assert.deepEqual(await page.locator('#mini-tracking dd').allInnerTexts(), ['王大明', '新版報價單', '沒有期限 · 已等 3 天']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini nudge shows a busy state, fills the send sheet with the draft and sends only on confirm', async () => {
      let release;
      const send = { chat_id: -100777, chat_title: '業務群', thread_title: null, reply_to_text: '我週五前給你報價' };
      const fixtureState = trackedState({
        thread: { messages: [], outbound: [], send, proposal: null, answers: null, reply_draft: null, busy: false },
        nudgeAnswers: [
          { wait: new Promise(resolve => { release = resolve; }), body: { ok: true, draft: '（助理代問）想確認一下報價單的進度，謝謝！' } },
          { body: { ok: true, draft: '（助理代問）請看 https://example.com', refusal: '催促草稿沒通過檢查：含有連結' } },
        ],
      });
      const { context, page, state, errors } = await openMini(browser, { state: fixtureState });
      await goto(page, 'inbox/301');
      await page.locator('#mini-nudge').waitFor();
      await page.locator('#mini-nudge').click();
      await page.waitForFunction(() => document.getElementById('mini-nudge').disabled);
      assert.equal(await page.locator('#mini-nudge').innerText(), '擬稿中…');
      release();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-sheet-title').innerText(), '送出催促');
      assert.equal(await page.locator('#mini-send-text').inputValue(), '（助理代問）想確認一下報價單的進度，謝謝！');
      assert.equal(await page.locator('#mini-send-error').isHidden(), true);
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/301/send').length, 0, 'nothing is sent before the owner confirms');
      await page.locator('#mini-send-confirm').click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      const sent = apiCalls(state, 'POST', '/inbox/advice/301/send').map(call => call.body);
      assert.equal(sent.length, 1);
      assert.equal(sent[0].text, '（助理代問）想確認一下報價單的進度，謝謝！');
      assert.equal(sent[0].origin_kind, 'draft');

      await page.locator('#mini-nudge').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-send-text').inputValue(), '（助理代問）請看 https://example.com');
      assert.equal(await page.locator('#mini-send-error').innerText(), '催促草稿沒通過檢查：含有連結');
      await page.locator('#mini-scrim').click({ position: { x: 10, y: 10 } });
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      assert.equal(await page.locator('#mini-nudge-refusal').innerText(), '催促草稿沒通過檢查：含有連結');
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/301/nudge').length, 2);
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/301/send').length, 1);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini closes a tracked advice as handled with an undo', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: trackedState() });
      await goto(page, 'inbox/301');
      await page.locator('#mini-close').click();
      await page.locator('#mini-toast-text', { hasText: '已結案' }).waitFor();
      assert.deepEqual(apiCalls(state, 'POST', '/inbox/advice/301/dismiss').map(call => call.body), [{ reason: 'handled' }]);
      assert.equal(await page.locator('#mini-detail').isVisible(), false, 'back on the list');
      assert.equal(await page.locator('.tabs [data-tab="inbox"] .badge').innerText(), '2', 'closing a tracked advice leaves the pending count');
      await page.locator('#mini-toast-undo').click();
      await page.locator('#mini-body .row[data-id="301"]').waitFor();
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/301/restore').length, 1);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-tracking / Switching an Advice with a todo is refused
    await check('mini shows why an advice with a todo cannot be tracked and keeps its kind', async () => {
      const refused = { status: 400, body: { ok: false, error: '這則已轉待辦，請在待辦裡處理' } };
      const { context, page, state, errors } = await openMini(browser, { state: { kindAnswer: refused } });
      await goto(page, 'inbox/213');
      await page.locator('#mini-actions').waitFor();
      await page.locator('#mini-kind').click();
      await page.locator('#mini-kind-track').click();
      await page.locator('#mini-toast-text', { hasText: '這則已轉待辦，請在待辦裡處理' }).waitFor();
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/213/kind').length, 1);
      assert.equal(await page.locator('#mini-tracking').count(), 0);
      assert(!(await page.locator('#mini-kind').innerText()).includes('追蹤'));
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini kind label offers the other two kinds and switching to tracking shows the tracking and the nudge bar', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'inbox/213');
      await page.locator('#mini-actions').waitFor();
      await page.locator('#mini-kind').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.deepEqual(await page.locator('#mini-sheet-body button').allInnerTexts(), ['改成知會', '改成追蹤']);
      await page.locator('#mini-kind-track').click();
      await page.locator('#mini-tracking').waitFor();
      assert.deepEqual(apiCalls(state, 'POST', '/inbox/advice/213/kind').map(call => call.body), [{ kind: 'track' }]);
      assert.equal(await page.locator('#mini-kind').innerText(), '追蹤 ⇄');
      assert.deepEqual(await page.locator('#mini-tracking dd').allInnerTexts(), ['Ben', '回覆 Ben 報價單', '沒有期限 · 已等 0 天']);
      assert.equal(await page.locator('#mini-actions .p').innerText(), '催');
      assert.equal(await page.locator('.tabs [data-tab="inbox"] .badge').innerText(), '1', 'the tracked advice leaves the pending count');

      await page.locator('#mini-kind').click();
      assert.deepEqual(await page.locator('#mini-sheet-body button').allInnerTexts(), ['改成待辦', '改成知會']);
      await page.locator('#mini-kind-action').click();
      await page.waitForFunction(() => document.querySelector('#mini-actions .p').textContent === '加入待辦');
      assert.equal(await page.locator('#mini-tracking').count(), 0);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-proactive-advice / Two todos for one Advice
    // spectra-scenario: entity-id-prefix / Console and Mini App show the same id as the AI
    // spectra-scenario: entity-id-prefix / Several todos for one advice
    await check('mini lists every todo of an advice in the list and the detail', async () => {
      const { context, page, state } = await openMini(browser);
      state.advice.push({
        id: 214, chat_title: '客戶群', thread_title: null, summary: '拆成兩件', facts: [], next_step: '', questions: [], reply_draft: null,
        sent_at: '2026-12-05 02:00:00', todo_ref: '15', todo_ids: [12, 15], expired: false, kind: 'action', memo: null, memo_tag: '', memories: [],
      });
      await goto(page, 'inbox');
      const row = page.locator('#mini-body .row[data-id="214"]');
      await row.waitFor();
      assert.equal(await row.locator('.pill.todo').innerText(), 'T-12、T-15');
      await row.click();
      await page.locator('#mini-todo-ref').waitFor();
      assert.equal(await page.locator('#mini-todo-ref').innerText(), '已加入待辦 T-12、T-15');
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Edit a parameter on the phone
    // spectra-scenario: mini-app-ui / Remove an extra key on the phone
    await check('mini todo sheet edits parameters in a table: key above value, extra rows, blocking errors, kept rows on type change', async () => {
      const connectors = [{ id: 3, params: [
        { name: 'assignee', label: '指派人', description: '負責的人', required: true, default: null, options: [] },
        { name: 'project', label: '專案', description: '', required: false, default: null, options: [{ value: 'p-1', label: '工作' }, { value: 'p-2', label: '個人' }] },
      ] }];
      const { context, page, state, errors } = await openMini(browser, { state: {
        connectors,
        types: [{ id: 1, name: '工作', connector_id: 3 }, { id: 2, name: '生活', connector_id: null }],
        todos: [
          todoRow({ id: 1, title: '回覆 Ben 報價單', type: { id: 1, name: '工作' }, params: { ticket_url: 'x' } }),
          todoRow({ id: 2, title: '買咖啡', type: { id: 2, name: '生活' }, params: { ticket_url: 'https://notion.so/abc' } }),
        ],
      } });
      await goto(page, 'todo');
      const toggle = page.locator('.todo-params-fold-toggle');
      const open = async title => {
        await page.locator('#mini-body .row', { hasText: title }).locator('.t').click();
        await page.locator('#mini-sheet').waitFor({ state: 'visible' });
        await toggle.waitFor();
        if (await toggle.getAttribute('aria-expanded') !== 'true') await toggle.click();
        await page.locator('.todo-params-box tr[data-param-row]').first().waitFor();
      };
      const save = async () => {
        await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
        await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      };
      await open('回覆 Ben 報價單');
      // 在類型下面，每列 key 在上、value 在下；刪除鈕 44px、新增鈕滿寬
      const geometry = await page.evaluate(() => {
        const box = document.querySelector('.todo-params-box');
        const type = [...document.querySelectorAll('#mini-sheet label.f')].find(node => node.textContent.startsWith('類型')).getBoundingClientRect();
        const row = box.querySelector('tr[data-key="assignee"]');
        const key = row.querySelector('td.k').getBoundingClientRect();
        const value = row.querySelector('td.v').getBoundingClientRect();
        const remove = box.querySelector('.todo-param-remove').getBoundingClientRect();
        const add = box.querySelector('.todo-param-add').getBoundingClientRect();
        return { afterType: box.getBoundingClientRect().top >= type.bottom, keyAbove: key.bottom <= value.top + 1, sameLeft: Math.abs(key.left - value.left) < 2, remove: [remove.width, remove.height], addWidth: add.width, boxWidth: box.getBoundingClientRect().width, overflow: document.documentElement.scrollWidth <= innerWidth };
      });
      assert.equal(geometry.afterType, true);
      assert.equal(geometry.keyAbove, true);
      assert.equal(geometry.sameLeft, true);
      assert.deepEqual(geometry.remove, [44, 44]);
      assert.ok(Math.abs(geometry.addWidth - geometry.boxWidth) < 2, 'the add button fills the row');
      assert.equal(geometry.overflow, true);
      await shot(page, 'todo-params-sheet');
      assert.equal(await page.locator('.todo-params-box .todo-param-remove').getAttribute('data-tip'), null);
      assert.equal(await page.locator('.todo-params-box .todo-param-remove').getAttribute('title'), null);
      assert.equal(await page.locator('.todo-params-box tr[data-key="assignee"] code').getAttribute('title'), '指派人：負責的人');
      assert.deepEqual(await page.locator('.todo-params-box tr[data-key="project"] option').allTextContents(), ['不指定', '工作', '個人']);

      // 輸入 assignee 與選專案：只送變更的 key
      await page.locator('.todo-params-box input[data-param="assignee"]').fill('wynne');
      await page.locator('.todo-params-box select[data-param="project"]').selectOption('p-2');
      await save();
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/1').at(-1).body, { params: { assignee: 'wynne', project: 'p-2' } });

      // 刪除其他 key
      await open('回覆 Ben 報價單');
      await page.locator('.todo-params-box .todo-param-remove').click();
      await save();
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/1').at(-1).body, { params: { ticket_url: '' } });

      // 新增、重複與空白的 key 擋存檔
      await open('回覆 Ben 報價單');
      const sent = apiCalls(state, 'PATCH', '/todos/').length;
      await page.locator('.todo-params-box .todo-param-add').click();
      await page.locator('.todo-params-box tr[data-param-row]:last-child .todo-param-key').fill('assignee');
      await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
      assert.equal(await page.locator('.todo-params-box .todo-params-error').innerText(), '參數的 key 重複：assignee');
      await page.locator('.todo-params-box tr[data-param-row]:last-child .todo-param-key').fill('');
      await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
      assert.equal(await page.locator('.todo-params-box .todo-params-error').innerText(), '參數的 key 不能空白');
      assert.equal(apiCalls(state, 'PATCH', '/todos/').length, sent, 'nothing is sent');
      await page.locator('.todo-params-box tr[data-param-row]:last-child .todo-param-key').fill('note');
      await page.locator('.todo-params-box input[data-param="note"]').fill('急');
      await page.getByRole('button', { name: '看 JSON' }).click();
      assert.deepEqual(JSON.parse(await page.locator('.todo-params-box .todo-params-json').innerText()), { assignee: 'wynne', project: 'p-2', note: '急' });
      await save();
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/1').at(-1).body, { params: { note: '急' } });

      // 沒有連接器的類型仍列出已存的參數；換類型時連接器的 key 保留成一般列
      await open('買咖啡');
      assert.deepEqual(await page.locator('.todo-params-box tr[data-param-row]').evaluateAll(list => list.map(row => row.dataset.fixed === '1' ? row.dataset.key : 'extra:' + row.querySelector('.todo-param-key').value)), ['extra:ticket_url']);
      await page.locator('#mini-sheet label.f', { hasText: '類型' }).locator('select').selectOption('1');
      assert.deepEqual(await page.locator('.todo-params-box tr[data-param-row]').evaluateAll(list => list.map(row => row.dataset.fixed === '1' ? row.dataset.key : 'extra:' + row.querySelector('.todo-param-key').value)), ['assignee', 'project', 'extra:ticket_url']);
      await page.locator('.todo-params-box input[data-param="assignee"]').fill('wynne');
      await page.locator('#mini-sheet label.f', { hasText: '類型' }).locator('select').selectOption('2');
      assert.deepEqual(await page.locator('.todo-params-box tr[data-param-row]').evaluateAll(list => list.map(row => row.querySelector('.todo-param-key').value)), ['assignee', 'ticket_url']);
      await save();
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/2').at(-1).body, { params: { assignee: 'wynne' } });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini todo sheet still lists the stored parameters when the parameter definitions cannot be read', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: {
        paramDefsStatus: 409,
        todos: [todoRow({ id: 1, title: '回覆 Ben 報價單', params: { ticket_url: 'x' } })],
      } });
      await goto(page, 'todo');
      await page.locator('#mini-body .row', { hasText: '回覆 Ben 報價單' }).locator('.t').click();
      await page.locator('.todo-params-fold-toggle').click();
      await page.locator('.todo-params-box tr[data-param-row]').first().waitFor();
      assert.deepEqual(await page.locator('.todo-params-box .todo-param-key').evaluateAll(list => list.map(node => node.value)), ['ticket_url']);
      assert.equal(await page.locator('.todo-params-box .todo-param-add').isVisible(), true);
      assert.equal(apiCalls(state, 'GET', '/todo-param-defs').length, 1);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Note comes first and parameters are folded
    await check('mini todo sheet puts the note under the type and folds the parameters into 參數（N）', async () => {
      const connectors = [{ id: 3, params: [
        { name: 'assignee', label: '指派人', description: '', required: true, default: null, options: [] },
      ] }];
      const longNote = Array.from({ length: 14 }, (_, index) => '第 ' + (index + 1) + ' 行備註').join('\n');
      const { context, page, state, errors } = await openMini(browser, { state: {
        connectors,
        types: [{ id: 1, name: '工作', connector_id: 3 }, { id: 2, name: '生活', connector_id: null }],
        todos: [
          todoRow({ id: 1, title: '寫週報', type: { id: 2, name: '生活' }, content: longNote, params: { a: '1', b: '2', c: '3' } }),
          todoRow({ id: 2, title: '回覆 Ben 報價單', type: { id: 1, name: '工作' }, content: '短備註', params: {} }),
          todoRow({ id: 3, title: '整理檔案', type: { id: 1, name: '工作' }, content: '', params: { assignee: 'wynne' } }),
        ],
      } });
      await goto(page, 'todo');
      const toggle = page.locator('.todo-params-fold-toggle');
      const box = page.locator('.todo-params-box');
      const open = async title => {
        await page.locator('#mini-body .row', { hasText: title }).locator('.t').click();
        await page.locator('#mini-sheet').waitFor({ state: 'visible' });
        await toggle.waitFor();
      };

      await open('寫週報');
      const layout = await page.evaluate(() => {
        const fields = [...document.querySelectorAll('#mini-sheet-body > div > label.f')].map(node => node.firstElementChild.textContent);
        const note = document.querySelector('#mini-sheet-body textarea');
        const lineHeight = parseFloat(getComputedStyle(note).lineHeight) || parseFloat(getComputedStyle(note).fontSize) * 1.2;
        return { fields, rows: note.rows, noteHeight: note.clientHeight, noteScroll: note.scrollHeight, lineHeight };
      });
      assert.deepEqual(layout.fields, ['標題', '到期日', '類型', '備註']);
      assert.ok(layout.rows >= 6, 'the note shows at least 6 lines');
      assert.ok(layout.noteHeight >= layout.lineHeight * 6, 'the note is at least 6 lines tall');
      assert.ok(layout.noteScroll <= layout.noteHeight + 1, 'a long note grows instead of scrolling inside the field');
      const longer = Array.from({ length: 24 }, (_, index) => '更長的第 ' + (index + 1) + ' 行').join('\n');
      await page.locator('#mini-sheet-body textarea').fill(longer);
      assert.equal(await page.locator('#mini-sheet-body textarea').evaluate(node => node.scrollHeight <= node.clientHeight + 1), true, 'typing grows the note');
      assert.equal(await page.locator('#mini-sheet-body .todo-params-fold').count(), 1);
      assert.equal(await toggle.locator('.btn-label').innerText(), '參數（3）');
      assert.equal(await toggle.getAttribute('aria-expanded'), 'false');
      assert.equal(await toggle.locator('use').getAttribute('href'), '#i-chevron-right');
      assert.equal(await box.isVisible(), false);
      assert.equal(await page.locator('#mini-sheet-body .todo-params-fold').evaluate(node => node.previousElementSibling.textContent.startsWith('備註')), true);
      await toggle.click();
      assert.equal(await toggle.getAttribute('aria-expanded'), 'true');
      assert.equal(await toggle.locator('use').getAttribute('href'), '#i-chevron-down');
      assert.equal(await box.locator('tr[data-param-row]').count(), 3);
      await shot(page, 'todo-note-first-params-folded');

      // N 跟著新增與刪除的列走
      await box.locator('.todo-param-add').click();
      assert.equal(await toggle.locator('.btn-label').innerText(), '參數（4）');
      await box.locator('tr[data-param-row]:last-child .todo-param-remove').click();
      assert.equal(await toggle.locator('.btn-label').innerText(), '參數（3）');

      // 收合後 key 空白擋下存檔並展開區塊
      await box.locator('.todo-param-add').click();
      await toggle.click();
      assert.equal(await box.isVisible(), false);
      await page.locator('#mini-sheet-body .full', { hasText: '儲存' }).click();
      assert.equal(await box.isVisible(), true);
      assert.equal(await box.locator('.todo-params-error').innerText(), '參數的 key 不能空白');
      assert.deepEqual(apiCalls(state, 'PATCH', '/todos/1'), []);
      await page.evaluate(() => miniCloseSheet());

      // 必填的連接器參數空白時自動展開；填了就收合
      await open('回覆 Ben 報價單');
      assert.equal(await toggle.locator('.btn-label').innerText(), '參數（1）');
      assert.equal(await toggle.getAttribute('aria-expanded'), 'true');
      assert.equal(await box.locator('input[data-param="assignee"]').isVisible(), true);
      assert.equal(await toggle.locator('.todo-params-fold-warn').isVisible(), true);
      assert.equal(await toggle.locator('.todo-params-fold-warn').innerText(), '有必填未填');
      assert.equal(await box.locator('input[data-param="assignee"]').getAttribute('placeholder'), '必填');
      const red = () => box.locator('tr[data-key="assignee"]').evaluate(row => row.classList.contains('todo-param-empty') && getComputedStyle(row.querySelector('input')).outlineStyle !== 'none');
      assert.equal(await red(), true);
      await box.locator('input[data-param="assignee"]').fill('wynne');
      assert.equal(await red(), false);
      assert.equal(await toggle.locator('.todo-params-fold-warn').isVisible(), false);
      await page.evaluate(() => miniCloseSheet());
      await open('整理檔案');
      assert.equal(await toggle.getAttribute('aria-expanded'), 'false');
      assert.equal(await toggle.locator('.todo-params-fold-warn').isVisible(), false);
      assert.equal(await box.isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini todo sheet shows the advice source under the parameters, with a link back to the advice', async () => {
      const { context, page, errors } = await openMini(browser, { state: {
        types: [{ id: 2, name: '生活', connector_id: null }],
        adviceDetail: { 213: { title: 'Paul 要新版 mock', todo_ids: [1, 12] }, 214: { title: '回覆報價', todo_ids: [3] } },
        todos: [
          todoRow({ id: 1, title: '重編 mock', type: { id: 2, name: '生活' }, params: { a: '1' }, source_type: 'inbox_advice', source: { advice_id: 213 } }),
          todoRow({ id: 2, title: '買咖啡', type: { id: 2, name: '生活' } }),
          todoRow({ id: 3, title: '回報價單', type: { id: 2, name: '生活' }, source_type: 'inbox_advice', source: { advice_id: 214 } }),
        ],
      } });
      await goto(page, 'todo');
      await page.locator('#mini-body .row', { hasText: '重編 mock' }).locator('.t').click();
      await page.locator('.todo-source-link').waitFor();
      assert.equal(await page.locator('.todo-source').innerText(), '來源：收件匣建議 A-213 Paul 要新版 mock（另有待辦 T-12）');
      const order = await page.evaluate(() => [...document.querySelectorAll('#mini-sheet-body > div > *')].map(node => node.classList.contains('todo-params-fold') ? 'fold' : node.classList.contains('todo-source') ? 'source' : node.classList.contains('full') && node.textContent === '儲存' ? 'save' : ''));
      assert.deepEqual(order.filter(Boolean), ['fold', 'source', 'save']);
      await page.locator('.todo-params-fold-toggle').click();
      assert.equal(await page.locator('.todo-params-box .todo-param-add').evaluate(node => getComputedStyle(node).borderTopStyle), 'dashed');
      await page.evaluate(() => miniCloseSheet());
      await page.locator('#mini-body .row', { hasText: '買咖啡' }).locator('.t').click();
      await page.locator('.todo-params-fold-toggle').waitFor();
      assert.equal(await page.locator('.todo-source').count(), 0, 'a todo without an advice source has no source line');
      await page.evaluate(() => miniCloseSheet());
      await page.locator('#mini-body .row', { hasText: '回報價單' }).locator('.t').click();
      await page.locator('.todo-source-link').waitFor();
      assert.equal(await page.locator('.todo-source').innerText(), '來源：收件匣建議 A-214 回覆報價', 'no other todos, no suffix');
      await page.evaluate(() => miniCloseSheet());
      await page.locator('#mini-body .row', { hasText: '重編 mock' }).locator('.t').click();
      await page.locator('.todo-source-link').click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      await page.locator('#mini-detail').waitFor({ state: 'visible' });
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Back button closes the detail
    await check('mini back button closes the detail and then hides itself', async () => {
      const { context, page, errors } = await openMini(browser);
      await goto(page, 'inbox');
      await page.locator('#mini-body .row[data-id="213"]').click();
      await page.locator('#mini-detail').waitFor({ state: 'visible' });
      assert.equal(await page.evaluate(() => window.__tg.backVisible), true);
      assert.equal(await page.evaluate(() => location.hash), '#inbox/213');
      assert.equal(await page.locator('#mini-detail .draft mark').innerText(), '[請填入金額]');
      await page.evaluate(() => window.__tg.backHandler());
      await page.locator('#mini-detail').waitFor({ state: 'hidden' });
      assert.equal(await page.locator('#mini-body .row[data-id="213"]').isVisible(), true, 'the inbox list is shown');
      assert.equal(await page.evaluate(() => window.__tg.backVisible), false);
      assert.equal(await page.evaluate(() => location.hash), '#inbox');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini shows the photos of an advice as blob URLs fetched with the token, and expands related items', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'inbox/213');
      await page.locator('#mini-photos img').waitFor();
      assert.match(await page.locator('#mini-photos img').getAttribute('src'), /^blob:/);
      const imageCall = state.calls.find(call => call.path.includes('/images/501'));
      assert.equal(imageCall.auth.startsWith('Bearer token-'), true);
      assert.equal(state.calls.some(call => call.path.includes('token=')), false, 'no token in any URL');
      await page.locator('#mini-related').waitFor();
      await page.locator('#mini-related .ritem', { hasText: 'M-198' }).click();
      await page.locator('#mini-related .peek').first().waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-related .peek').first().innerText(), 'https://test.example.com');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('mini proposal box adopts the proposed update', async () => {
      const thread = { messages: [], proposal: { summary: '回覆 Ben 報價單（含運費）', reply_draft: '你好，報價 [請填入金額] 元，含運費', stale: false }, answers: null, reply_draft: null, busy: false };
      const { context, page, state, errors } = await openMini(browser, { state: { thread } });
      await goto(page, 'inbox/213');
      await page.locator('#mini-proposal').waitFor();
      assert.match(await page.locator('#mini-proposal').innerText(), /助理提議的更新[\s\S]*摘要[\s\S]*回覆草稿/);
      assert.equal(await page.locator('#mini-proposal mark').innerText(), '，含運費', 'the changed part of the draft is marked');
      await page.locator('#mini-proposal .full', { hasText: '採用提議' }).click();
      await page.locator('#mini-proposal').waitFor({ state: 'detached' });
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/213/proposal/adopt').length, 1);
      assert.equal(await page.locator('#mini-detail h2').innerText(), '回覆 Ben 報價單（含運費）');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Polling stops when the sheet closes
    await check('mini discussion sheet polls every 3 seconds, sends messages and stops polling when closed', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'inbox/213');
      await page.locator('#mini-actions').waitFor();
      const threadRequests = () => apiCalls(state, 'GET', '/inbox/advice/213/thread').length;
      await page.locator('#mini-actions [aria-label="討論"]').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.evaluate(() => window.__tg.backVisible), true);
      await page.locator('#mini-thread-input').fill('/');
      assert.equal(await page.locator('.cmds .cmd').innerText(), '/reset · 重開這則建議的討論 session');
      await shot(page, 'discussion');
      await page.locator('#mini-thread-input').fill('改成週五前回覆');
      await page.locator('#mini-sheet .chat-composer-send').click();
      await page.locator('#mini-thinking').waitFor({ state: 'visible' });
      assert.deepEqual(apiCalls(state, 'POST', '/inbox/advice/213/messages').map(call => call.body), [{ text: '改成週五前回覆' }]);
      assert.equal((await page.locator('.chat .b.me').innerText()).split('\n')[0], '改成週五前回覆');
      const before = threadRequests();
      await page.waitForTimeout(3600);
      assert.equal(threadRequests() > before, true, 'polling while open');
      await page.evaluate(() => window.__tg.backHandler());
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      const closedAt = threadRequests();
      await page.waitForTimeout(3600);
      assert.equal(threadRequests(), closedAt, 'no thread request after closing');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: agent-chat-composer / Four inputs use the composer
    // spectra-scenario: agent-chat-composer / Enter while choosing a character does not send
    await check('mini discussion input is a composer: Enter while composing does not send, Shift+Enter adds a line, Enter sends', async () => {
      const { context, page, state, errors } = await openMini(browser);
      await goto(page, 'inbox/213');
      await page.locator('#mini-actions [aria-label="討論"]').click();
      const input = page.locator('#mini-thread-input');
      const sent = () => apiCalls(state, 'POST', '/inbox/advice/213/messages').map(call => call.body);
      assert.equal(await input.evaluate(node => [node.tagName, Boolean(node.closest('.chat-composer')), node.type].join('|')), 'TEXTAREA|true|textarea');
      const bar = input.locator('xpath=ancestor::*[contains(@class,"chat-composer")][1]');

      await input.fill('ㄏㄠˇ');
      await input.evaluate(node => node.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', keyCode: 229, isComposing: true, bubbles: true, cancelable: true })));
      assert.equal(await input.inputValue(), 'ㄏㄠˇ', 'the character stays in the input');
      assert.deepEqual(sent(), [], 'Enter that confirms a character sends nothing');

      for (const width of [390, 1440]) {
        await page.setViewportSize({ width, height: 780 });
        await input.fill('第一行');
        const one = await page.evaluate(() => {
          const field = document.getElementById('mini-thread-input');
          const send = document.querySelector('#mini-sheet .chat-composer-send');
          const box = node => node.getBoundingClientRect();
          return { multiline: field.closest('.chat-composer').dataset.multiline || '', sameRow: box(send).top >= box(field).top - 1 && box(send).bottom <= box(field).bottom + 12, bar: box(field.closest('.chat-composer')).height };
        });
        assert.deepEqual([one.multiline, one.sameRow], ['', true], `one line shares the row at ${width}`);
        await input.press('Shift+Enter');
        await page.keyboard.type('第二行');
        const two = await page.evaluate(() => {
          const field = document.getElementById('mini-thread-input');
          const send = document.querySelector('#mini-sheet .chat-composer-send');
          const bar = field.closest('.chat-composer');
          return { multiline: bar.dataset.multiline, below: send.getBoundingClientRect().top >= field.getBoundingClientRect().bottom - 1, right: bar.getBoundingClientRect().right - send.getBoundingClientRect().right, overflow: document.documentElement.scrollWidth > innerWidth };
        });
        assert.equal(two.multiline, 'true');
        assert.equal(two.below, true, `the send button is under the text at ${width}`);
        assert(two.right < 16, `the send button is not at the right end at ${width}`);
        assert.equal(two.overflow, false);
        assert.equal(await input.inputValue(), '第一行\n第二行');
        assert.deepEqual(sent(), [], 'Shift+Enter sends nothing');
        await shot(page, `composer-${width}`);
        await input.fill('');
        assert.equal(await bar.getAttribute('data-multiline'), null, `emptying brings back one row at ${width}`);
      }

      await input.fill('改成週五前回覆');
      await input.press('Enter');
      for (let tries = 0; tries < 100 && sent().length < 1; tries++) await new Promise(resolve => setTimeout(resolve, 20));
      assert.deepEqual(sent(), [{ text: '改成週五前回覆' }]);
      await page.waitForFunction(() => document.getElementById('mini-thread-input').value === '');
      await input.fill('   ');
      await input.press('Enter');
      assert.equal(sent().length, 1, 'a blank Enter sends nothing');
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('mini discussion sheet resets the session with the /reset command', async () => {
      const { context, page, state } = await openMini(browser);
      await goto(page, 'inbox/213');
      await page.locator('#mini-actions [aria-label="討論"]').click();
      await page.locator('#mini-thread-input').fill('/reset');
      await page.locator('#mini-sheet .chat-composer-send').click();
      await page.locator('#mini-sheet .note').waitFor({ state: 'visible' });
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/213/session/reset').length, 1);
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/213/messages').length, 0, 'a command is not sent as a message');
      await context.close();
    });

    // spectra-scenario: inbox-proactive-advice / New Advice shows its title
    await check('mini advice shows its short title in the list and the detail heading and keeps the summary in the body', async () => {
      const { context, page, state, errors } = await openMini(browser);
      const advice = state.advice.find(entry => entry.id === 213);
      advice.title = 'Ben 要報價單';
      await goto(page, 'inbox');
      await page.locator('.ttl', { hasText: 'Ben 要報價單' }).waitFor();
      await goto(page, 'inbox/213');
      await page.locator('#mini-detail h2').waitFor();
      assert.equal(await page.locator('#mini-detail h2').innerText(), 'Ben 要報價單');
      assert.equal(await page.locator('#mini-detail p.summary').innerText(), advice.summary);
      assert.deepEqual(errors, []);
      await context.close();
    });
    // 建議一鍵代發：討論串帶 send 時才有按鈕
    const sendTarget = { chat_id: -100777, chat_title: '業務群', thread_title: null, reply_to_text: '麻煩給我一份報價單，謝謝' };

    // spectra-scenario: advice-send / Disabled by default
    await check('mini advice send buttons are not shown while the discussion has no send target', async () => {
      const { context, page } = await openMini(browser);
      await goto(page, 'inbox/213');
      await page.locator('#mini-actions').waitFor();
      await page.waitForTimeout(200);
      assert.equal(await page.locator('#mini-send, #mini-ask-0').count(), 0);
      await context.close();
    });

    // spectra-scenario: advice-send / Owner edits and sends a question
    // spectra-scenario: advice-send / Discussion lists a manual send
    // spectra-scenario: advice-send / Buttons shown without any switch
    await check('mini advice send: the owner edits a question in the bottom sheet, sends it once and the discussion lists it as sent by the owner', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: { thread: { ...initialState().thread, send: sendTarget } } });
      await goto(page, 'inbox/213');
      await page.locator('#mini-ask-0').waitFor();
      await page.locator('#mini-ask-0').click();
      await page.locator('#mini-sheet').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-sheet-title').innerText(), '代問這一題');
      const destination = await page.locator('#mini-sheet .dest').innerText();
      assert(destination.includes('你的帳號') && destination.includes('業務群') && destination.includes('chat id -100777') && destination.includes('麻煩給我一份報價單，謝謝'), destination);
      assert.equal(await page.locator('#mini-send-text').inputValue(), '要報哪個方案？');
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/213/send').length, 0, 'nothing is sent before the confirmation');
      await shot(page, 'send-sheet');

      await page.locator('#mini-send-text').fill('想確認一下，要報哪個方案呢？');
      await page.locator('#mini-send-confirm').click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      const sends = apiCalls(state, 'POST', '/inbox/advice/213/send');
      assert.equal(sends.length, 1);
      assert.deepEqual({ ...sends[0].body, idempotency_key: typeof sends[0].body.idempotency_key }, { text: '想確認一下，要報哪個方案呢？', origin_kind: 'question', question_index: 0, idempotency_key: 'string' });
      assert.equal(await page.locator('#mini-toast-text').innerText(), '已送出');
      assert.equal(await page.evaluate(() => window.__tg.haptics.length), 1);

      await page.locator('#mini-actions [aria-label="討論"]').click();
      await page.locator('.chat .b.own').waitFor();
      assert.equal(await page.locator('.chat .b.own .who').innerText(), '你代發');
      assert.match(await page.locator('.chat .b.own').innerText(), /想確認一下，要報哪個方案呢？/);
      assert.match(await page.locator('.chat .b.own small').innerText(), /已發到 業務群/);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: advice-send / Answered question has no ask button
    await check('mini advice send: an answered question has no ask button, also when the answer arrives later', async () => {
      const thread = { ...initialState().thread, send: sendTarget, answers: { '0': '方案 A' } };
      const { context, page, state, errors } = await openMini(browser, { state: { thread } });
      state.advice.find(entry => entry.id === 213).questions = ['要報哪個方案？', '交期要多久？'];
      await goto(page, 'inbox/213');
      await page.locator('#mini-ask-1').waitFor();
      assert.equal(await page.locator('#mini-ask-0').count(), 0, 'the answered question is not asked');
      assert.equal(await page.locator('ol.questions li').count(), 2, 'both questions are still listed');

      state.thread.answers = { '0': '方案 A', '1': '兩週' };
      await page.locator('#mini-actions [aria-label="討論"]').click();
      await page.waitForFunction(() => !document.getElementById('mini-ask-1'));
      assert.equal(await page.locator('#mini-ask-0').count(), 0);

      // a blank answer is not an answer
      state.thread.answers = { '0': '  ' };
      await page.waitForFunction(() => document.getElementById('mini-ask-0') && document.getElementById('mini-ask-1'), null, { timeout: 8000 });
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: advice-send / Draft with placeholder cannot be sent
    await check('mini advice send: a draft with an unfilled placeholder disables the send button and says how many', async () => {
      const { context, page, state } = await openMini(browser, { state: { thread: { ...initialState().thread, send: sendTarget } } });
      await goto(page, 'inbox/213');
      await page.locator('#mini-send').waitFor();
      assert.equal(await page.locator('#mini-send').isDisabled(), true);
      assert.equal(await page.locator('.card .note').innerText(), '有 1 處 [請填入…] 還沒填，填好才能送出');
      assert.equal(await page.locator('#mini-ask-0').isEnabled(), true);
      assert.equal(apiCalls(state, 'POST', '/inbox/advice/213/send').length, 0);
      await context.close();
    });

    await check('mini advice send: the sheet refuses a placeholder, shows the Telegram refusal with the text kept and sends the retry as a new attempt', async () => {
      const sendAnswers = [{ status: 429, body: { ok: false, error: 'Telegram 要求暫緩 120 秒再送' } }];
      const { context, page, state } = await openMini(browser, { state: { sendAnswers, thread: { ...initialState().thread, send: sendTarget } } });
      state.advice.find(entry => entry.id === 213).reply_draft = '你好，方案 A 報價 100 元';
      await goto(page, 'inbox/213');
      await page.locator('#mini-send').click();
      assert.equal(await page.locator('#mini-sheet-title').innerText(), '送出回覆');
      assert.equal(await page.locator('#mini-send-text').inputValue(), '你好，方案 A 報價 100 元');
      const confirm = page.locator('#mini-send-confirm');

      await page.locator('#mini-send-text').fill('報價 [請填入金額] 元');
      assert.equal(await confirm.isDisabled(), true);
      assert.match(await page.locator('#mini-send-problem').innerText(), /有 1 處 \[請填入…\] 還沒填/);
      await page.locator('#mini-send-text').fill('你好，方案 A 報價 120 元');
      await confirm.click();
      await page.locator('#mini-send-error').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-send-error').innerText(), 'Telegram 要求暫緩 120 秒再送');
      assert.equal(await page.locator('#mini-sheet').isVisible(), true, 'the sheet stays open');
      assert.equal(await page.locator('#mini-send-text').inputValue(), '你好，方案 A 報價 120 元', 'the text is kept');

      await confirm.click();
      await page.locator('#mini-sheet').waitFor({ state: 'hidden' });
      const sends = apiCalls(state, 'POST', '/inbox/advice/213/send');
      assert.equal(sends.length, 2);
      assert.notEqual(sends[0].body.idempotency_key, sends[1].body.idempotency_key, 'a retry after a refusal is a new attempt');
      assert.deepEqual(sends.map(call => call.body.origin_kind), ['draft', 'draft']);
      await context.close();
    });

    // spectra-scenario: advice-auto-ask / Card shows the automatic count
    // spectra-scenario: advice-auto-ask / Finished conversation stays in the inbox
    await check('mini auto ask: the heading shows the count and the discussion lists the automatic reply and the one not sent', async () => {
      const thread = { ...initialState().thread, outbound: [
        { id: 1, origin: 'auto', origin_kind: 'draft', text: '（助理代回）要報哪個方案呢？', status: 'sent', error: null, destination: '業務群', created_at: '2026-12-07 02:10:00' },
        { id: 2, origin: 'auto', origin_kind: 'draft', text: '電話 0912', status: 'rejected', error: '含 5 位以上的數字', destination: '業務群', created_at: '2026-12-07 02:20:00' },
      ] };
      const { context, page, state } = await openMini(browser, { state: { thread } });
      Object.assign(state.advice.find(entry => entry.id === 213), { auto_ask_count: 1, awaiting_owner: true });
      await goto(page, 'inbox');
      await page.locator('#mini-body .row[data-id="213"] .waiting').waitFor();
      assert.deepEqual(await page.locator('#mini-body .row .waiting').allInnerTexts(), ['對方已回覆，等你確認'], 'only the waiting advice is marked in the list');
      await goto(page, 'inbox/213');
      await page.locator('#mini-detail .pill.asked').waitFor();
      assert.equal(await page.locator('#mini-detail .pill.asked').innerText(), '已代回 1/3');
      assert.equal(await page.locator('#mini-detail .pill.waiting').innerText(), '對方已回覆，等你確認');
      await page.locator('#mini-actions [aria-label="討論"]').click();
      await page.locator('.chat .b.own').first().waitFor();
      const bubbles = await page.locator('.chat .b.own').evaluateAll(nodes => nodes.map(node => [node.querySelector('.who').textContent, node.dataset.status, node.querySelector('.send-error')?.textContent || '']));
      assert.deepEqual(bubbles, [['助理代回', 'sent', ''], ['助理代回', 'rejected', '未自動送出：含 5 位以上的數字']]);
      await context.close();
      const other = await openMini(browser);
      await goto(other.page, 'inbox/212');
      await other.page.locator('#mini-detail h2').waitFor();
      assert.equal(await other.page.locator('#mini-detail .pill.asked').count(), 0, 'no count without an automatic send');
      assert.equal(await other.page.locator('#mini-detail .pill.waiting').count(), 0, 'nothing waits on the other advice');
      await other.context.close();
    });
    await check('mini reloads the current tab when the page returns to the foreground', async () => {
      const { context, page, state } = await openMini(browser);
      await goto(page, 'todo');
      await page.locator('#mini-body .row').first().waitFor();
      const count = () => apiCalls(state, 'GET', '/todos').filter(call => call.path === '/todos').length;
      const before = count();
      await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
      await page.waitForTimeout(300);
      assert.equal(count(), before + 1);
      await context.close();
    });

    await check('mini follows the Telegram theme and keeps the tab in the URL hash', async () => {
      const { context, page } = await openMini(browser, { scheme: 'light' });
      await goto(page, 'cal');
      await page.locator('.grid .d').first().waitFor();
      assert.equal(await page.evaluate(() => document.documentElement.dataset.scheme), 'light');
      await page.evaluate(() => { window.Telegram.WebApp.colorScheme = 'dark'; window.__tg.events.themeChanged(); });
      assert.equal(await page.evaluate(() => document.documentElement.dataset.scheme), 'dark');
      await shot(page, 'calendar-dark');
      await page.locator('.tabs [data-tab="todo"]').click();
      await page.locator('#mini-fab').waitFor({ state: 'visible' });
      assert.equal(await page.evaluate(() => location.hash), '#todo');
      await page.reload();
      await page.locator('#mini-fab').waitFor({ state: 'visible' });
      assert.equal(await page.locator('.tabs [data-tab="todo"]').getAttribute('aria-current'), 'page', 'a reload returns to the same tab');
      await context.close();
    });

    const waitingDecision = (id, question, askedAt, studioName = '官網改版') => ({
      decision: { id, studio_id: 2, studio_name: studioName, task_id: id - 400, task_title: '換首頁大圖', question, asked_at: askedAt },
      options: [{ label: '店面外觀', desc: '橫的，要裁' }, { label: '產品近照', desc: '' }],
      task: '把首頁大圖換掉\n尺寸照舊',
      steps: [{ text: '找照片', mark: 'done' }, { text: '換上去', mark: 'doing' }, { text: '檢查手機版', mark: 'todo' }],
    });
    const twoDecisions = () => [waitingDecision(501, '首頁大圖要用哪一張？', '2026-12-07T07:00:00+08:00'), waitingDecision(502, '3 項重複要合併嗎？', '2026-12-07T09:55:00+08:00', '整理')];
    const listedDecisions = page => page.locator('#mini-body .row').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim()));
    const studioBadge = page => page.locator('.tabs [data-tab="studio"] .badge');
    const sendDecision = page => page.locator('#mini-decision .mainbtn button', { hasText: '送出決定' });
    const answers = state => apiCalls(state, 'POST', '/studio-decisions/').map(call => [call.path, call.body]);

    // spectra-scenario: mini-app-ui / Decide with an option
    // spectra-scenario: mini-app-ui / Selecting is not sending
    for (const scheme of ['light', 'dark']) {
      await check('mini studio tab lists the waiting decisions and sends an option only after 送出決定, ' + scheme, async () => {
        const { context, page, state, errors } = await openMini(browser, { scheme, state: { decisions: twoDecisions() } });
        await goto(page, 'studio');
        await page.locator('#mini-body .row').first().waitFor();
        assert.deepEqual(await listedDecisions(page), ['首頁大圖要用哪一張？ 官網改版 · 換首頁大圖 等了 3 小時', '3 項重複要合併嗎？ 整理 · 換首頁大圖 等了 5 分鐘']);
        assert.equal(await studioBadge(page).innerText(), '2');
        await shot(page, 'studio-list-' + scheme);

        await page.locator('#mini-body .row').first().click();
        await page.locator('#mini-decision').waitFor({ state: 'visible' });
        assert.equal(await page.locator('#mini-decision h2').innerText(), '首頁大圖要用哪一張？');
        assert.deepEqual(await page.locator('.option').evaluateAll(rows => rows.map(row => row.innerText.replace(/\s+/g, ' ').trim())), ['店面外觀 橫的，要裁', '產品近照']);
        assert.equal(await page.locator('#mini-decision details').evaluate(node => node.open), false, 'the task is folded');
        assert.equal(await page.evaluate(() => location.hash), '#studio/501');
        assert.equal(await sendDecision(page).isDisabled(), true, 'nothing is chosen yet');
        await page.getByLabel('產品近照').check();
        await shot(page, 'studio-decision-' + scheme);
        await page.evaluate(() => window.__tg.backHandler());
        await page.locator('#mini-decision').waitFor({ state: 'hidden' });
        assert.deepEqual(answers(state), [], 'choosing and leaving sends nothing');
        assert.equal(state.decisions.length, 2);

        await page.locator('#mini-body .row').first().click();
        await page.getByLabel('產品近照').check();
        await sendDecision(page).click();
        await page.locator('#mini-decision').waitFor({ state: 'hidden' });
        await page.waitForFunction(() => document.querySelectorAll('#mini-body .row').length === 1);
        assert.deepEqual(answers(state), [['/studio-decisions/501/answer', { option: 1 }]], 'sent once');
        assert.equal((await listedDecisions(page))[0].startsWith('3 項重複'), true);
        assert.equal(await studioBadge(page).innerText(), '1');
        assert.deepEqual(await page.evaluate(() => window.__tg.haptics), ['success']);
        assert.deepEqual(errors, []);
        await context.close();
      });
    }

    // spectra-scenario: mini-app-ui / Decide in own words
    await check('mini studio decision takes own words or an option, not both, and keeps them when sending fails', async () => {
      const { context, page, state, errors } = await openMini(browser, { state: { decisions: twoDecisions().slice(0, 1), decisionFailures: [{ status: 500, error: '回答失敗' }] } });
      await goto(page, 'studio/501');
      await page.locator('#mini-decision').waitFor({ state: 'visible' });
      const words = page.getByLabel('或自己寫');
      await words.fill('先看看');
      await page.getByLabel('產品近照').check();
      assert.equal(await words.inputValue(), '', 'an option clears the words');
      await words.fill('用店面外觀，但裁成直的');
      assert.equal(await page.locator('.option input:checked').count(), 0, 'words clear the option');
      await words.fill('   ');
      assert.equal(await sendDecision(page).isDisabled(), true, 'blank words are nothing');
      await words.fill('用店面外觀，但裁成直的');
      await sendDecision(page).click();
      await page.locator('#mini-toast').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-toast-text').innerText(), '回答失敗');
      assert.equal(await words.inputValue(), '用店面外觀，但裁成直的', 'the words stay');
      await sendDecision(page).click();
      await page.locator('#mini-body .empty').waitFor();
      assert.equal(await page.locator('#mini-body .empty').innerText(), '沒有在等你的決定');
      assert.equal(await studioBadge(page).count(), 0);
      assert.deepEqual(answers(state), Array(2).fill(['/studio-decisions/501/answer', { text: '用店面外觀，但裁成直的' }]));
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Someone answered first
    await check('mini studio says a decision was handled, on sending and on opening, and shows the list', async () => {
      const { context, page, state } = await openMini(browser, { state: { decisions: twoDecisions() } });
      await goto(page, 'studio/501');
      await page.getByLabel('店面外觀').check();
      state.decisions.shift();
      await sendDecision(page).click();
      await page.locator('#mini-decision').waitFor({ state: 'hidden' });
      assert.equal(await page.locator('#mini-toast-text').innerText(), '這項決定已經處理過了');
      await page.waitForFunction(() => document.querySelectorAll('#mini-body .row').length === 1);
      await page.evaluate(() => miniHideToast());
      state.decisions = [];
      await page.locator('#mini-body .row').click();
      await page.locator('#mini-toast').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-toast-text').innerText(), '這項決定已經處理過了');
      await page.locator('#mini-body .empty').waitFor();
      assert.equal(await page.locator('#mini-decision').isVisible(), false);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Notice button opens a decision
    await check('mini opens the place the notice button names and the BackButton leads to the list', async () => {
      const login = '#tgWebAppData=query_id%3Dfake&tgWebAppVersion=9.3';
      const { context, page, errors } = await openMini(browser, { state: { decisions: twoDecisions() } });
      await page.goto(ORIGIN + '/?open=studio/501' + login);
      await page.locator('#mini-decision').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#mini-decision h2').innerText(), '首頁大圖要用哪一張？');
      assert.equal(await page.locator('.tabs [data-tab="studio"]').getAttribute('aria-current'), 'page');
      assert.equal(await page.evaluate(() => window.__tg.backVisible), true);
      await page.evaluate(() => window.__tg.backHandler());
      await page.locator('#mini-decision').waitFor({ state: 'hidden' });
      assert.equal((await listedDecisions(page)).length, 2);
      assert.equal(await page.evaluate(() => window.__tg.backVisible), false);
      await page.locator('.tabs [data-tab="todo"]').click();
      await page.locator('#mini-fab').waitFor({ state: 'visible' });
      await page.reload();
      await page.locator('#mini-fab').waitFor({ state: 'visible' });
      assert.deepEqual(errors, [], 'a reload keeps the tab the owner went to');
      await context.close();

      const several = await openMini(browser, { state: { decisions: twoDecisions() } });
      await several.page.goto(ORIGIN + '/?open=studio' + login);
      await several.page.locator('#mini-body .row').nth(1).waitFor();
      assert.equal(await several.page.locator('#mini-decision').isVisible(), false);
      assert.equal(await several.page.evaluate(() => location.hash), '#studio');
      await several.context.close();
    });

    // spectra-scenario: mini-app-ui / Unknown open value
    await check('mini ignores an open value it does not know', async () => {
      for (const value of ['settings', 'studio/abc', 'studio/501/x', 'todo']) {
        const { context, page } = await openMini(browser, { state: { decisions: twoDecisions() } });
        await page.goto(ORIGIN + '/?open=' + value + '#tgWebAppData=x');
        await page.locator('#mini-body .row').first().waitFor();
        assert.equal(await page.locator('.tabs [data-tab="inbox"]').getAttribute('aria-current'), 'page', value);
        await context.close();
      }
    });

    await check('mini page has no inline script or style and loads only its own files', async () => {
      const { context, page, external } = await openMini(browser);
      await goto(page, 'inbox');
      await page.locator('#mini-body .row').first().waitFor();
      const inline = await page.evaluate(() => ({
        scripts: [...document.scripts].filter(script => !script.src).length,
        styles: document.querySelectorAll('style, [style]').length,
        handlers: [...document.querySelectorAll('*')].filter(node => [...node.attributes].some(attribute => attribute.name.startsWith('on'))).length,
      }));
      assert.deepEqual(inline, { scripts: 0, styles: 0, handlers: 0 });
      assert.deepEqual(external, []);
      await context.close();
    });
  } finally {
    if (browser) await browser.close();
    finish();
  }
})().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
