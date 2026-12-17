const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const staticDir = path.join(__dirname, '../views');
const source = fs.readFileSync(path.join(staticDir, 'index.html'), 'utf8');
const output = process.env.UI_REVIEW_DIR || fs.mkdtempSync(path.join(os.tmpdir(), 'telebrain-ui-'));
fs.mkdirSync(output, { recursive: true });
// kindProviderIds 是各 kind 預設 Provider 的 id；defaultProviders 是新資料庫的四個 Provider。
const kindProviderIds = { 'claude-code': 1, cursor: 2, agy: 3, codex: 5 };
const defaultProviders = () => [['claude-code', 'Claude Code'], ['cursor', 'Cursor'], ['agy', 'Antigravity'], ['codex', 'Codex']]
  .map(([kind, name]) => ({ id: kindProviderIds[kind], kind, name, command: '', args: null, env: {} }));
const config = {
  providers: defaultProviders(),
  chat: { platform: 'telegram', token: 'fixture-token', admin_id: 123, group_id: -456 },
  mcp: { host: '127.0.0.1', port: 8765 },
  brain: { agent: 'claude-code' },
  scheduler: { poll_interval_seconds: 30, max_lateness_minutes: 30 },
  agents: {},
};
const schedule = {
  id: 1, kind: 'static', title: '測試提醒', prompt: '測試內容',
  chat_id: '123', sphere: 'personal', status: 'active',
};

// createAgentButton 是所選分頁第一個 Provider 的建立 Agent 按鈕。
const createAgentButton = '#provider-launch .provider-item:not([hidden]) [data-p="create-agent"] >> nth=0';

// LIMIT_TEXTS are the limitations the console shows for each AI Provider; an empty text means none.
const LIMIT_TEXTS = {
  'claude-code': '',
  cursor: '收件匣的主動建議、分類、討論不能用，也不能用於 AI 建議外部同步設定',
  agy: '收件匣的主動建議、分類、討論不能用，也不能用於 AI 建議外部同步設定',
  codex: '可做收件匣分類與主動建議分析（注意聊天中的提示注入），不能用於建議討論與 AI 建議外部同步設定',
};

// brainList is the detection answer with the named profiles installed.
function brainList(installed) {
  return [['claude-code', 'claude-agent-acp', true], ['cursor', 'agent', false], ['agy', 'agy', false], ['codex', 'codex', true]]
    .map(([profile, command, inbox]) => ({ profile, command, installed: installed.includes(profile), inbox_supported: inbox }));
}

// namedAgents 是同名各一個啟用中的 claude-code agent。
const namedAgents = (...names) => Object.fromEntries(names.map(name => [name, { provider_id: 1, model: null, effort: null, enabled: true, good_at: '' }]));

// inboxServer 模擬使用者帳號登入與最近對話；全部是假資料，不連任何帳號。
// dialogsAfter：登入後要讀幾次才拿得到清單；refuse：各登入步驟的拒絕訊息；stored：已存的收件匣設定。
function inboxServer({ connected = false, configured = false, credentials = false, needPassword = false, brain = 'claude-code', dialogsAfter = 0, refuse = {}, stored = {} }) {
  const state = { connected, needPassword, dialogsAfter, refuse: { ...refuse }, dialogReads: 0, readsSinceLogin: 0 };
  state.config = {
    ...config,
    brain: { agent: brain },
    agents: { [brain]: { provider_id: kindProviderIds[brain], model: null, effort: null, enabled: true, good_at: '' } },
    inbox: { dm_whitelist: [], group_whitelist: [], advice_enabled: false, digest_times: ['12:30'], raw_retention_days: 30, summary_retention_days: 60, processed_retention_days: 7, user_client_configured: configured, ...stored },
  };
  state.write = route => {
    const url = new URL(route.request().url());
    const answer = (body, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
    const step = url.pathname.replace('/settings/api/user-client/', '');
    if (state.refuse[step]) return answer({ ok: false, error: state.refuse[step] }, 400);
    if (step === 'start') return answer({ ok: true, step: 'need_code' });
    if (step === 'code' && state.needPassword) return answer({ ok: true, step: 'need_password' });
    if (step === 'code' || step === 'password') {
      state.connected = true;
      state.readsSinceLogin = 0;
      return answer({ ok: true, step: 'authorized', connected: true });
    }
    return answer({ ok: true });
  };
  state.routes = async context => {
    await context.route('http://telebrain.test/settings/api/user-client/status', route => route.fulfill({ json: { ok: true, connected: state.connected, user_client_configured: state.connected, credentials_stored: state.connected || configured || credentials } }));
    await context.route('http://telebrain.test/settings/api/inbox/recent-dialogs', route => {
      state.dialogReads++;
      const ready = state.connected && state.readsSinceLogin++ >= state.dialogsAfter;
      return route.fulfill({ json: { ok: true, connected: state.connected, dialogs: ready ? [{ chat_id: 5, title: '小美', is_group: false }, { chat_id: -100, title: '家', is_group: true }, { chat_id: 6, title: null, is_group: false }] : [] } });
    });
  };
  return state;
}

async function openInboxStep(browser, inbox, url = 'http://telebrain.test/?view=settings&setup=inbox') {
  const fx = await fixture(browser, { config: inbox.config, write: inbox.write });
  await fx.context.addInitScript(() => { window.__INBOX_POLL_MS = 20; window.__INBOX_POLL_ATTEMPTS = 10; });
  await inbox.routes(fx.context);
  await fx.page.goto(url);
  if (url.includes('setup=inbox')) await fx.page.locator('#inbox-setup').waitFor();
  else await fx.page.locator('#tab-inbox-account').waitFor();
  return fx;
}

async function fillInboxAccount(page) {
  await page.locator('#inbox-setup-api-id').fill('12345');
  await page.locator('#inbox-setup-api-hash').fill(' hash-abc ');
  await page.locator('#inbox-setup-phone').fill(' +886900000000 ');
}

// settleLayout 等改變寬度後的事件處理與重排完成。
const settleLayout = page => page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
// expectCall 等 done 成立：頁面送出的請求是非同步的。
const expectCall = async done => {
  for (let tries = 0; tries < 100 && !done(); tries++) await new Promise(resolve => setTimeout(resolve, 20));
  assert(done(), 'the expected request was not sent');
};

// fitsNarrow 在三種寬度確認沒有水平溢出並存截圖。
async function fitsNarrow(page, name) {
  for (const width of [1440, 1024, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await settleLayout(page);
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name} overflows horizontally at ${width}`);
    assert.equal(await page.locator('#view-settings .drill-back').isVisible(), false, `${name} offers no way back to the hidden settings list at ${width}`);
    await page.screenshot({ path: path.join(output, `${name}-${width}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1280, height: 800 });
}

// inboxChoices 是兩段清單的 [chat id, 名稱, 是否勾選]。
const inboxChoices = page => page.evaluate(() => {
  const read = id => [...document.querySelectorAll('#' + id + ' label')].map(label => [label.querySelector('input').value, label.querySelector('.setup-option-name').textContent, label.querySelector('input').checked]);
  return { dms: read('inbox-setup-dms'), groups: read('inbox-setup-groups') };
});
// pendingChecklist 是各項都還沒完成的清單狀態。
// focusedPlace 是焦點位置：[清單 id, 待辦 id, 元素 class]；焦點不在待辦列時是 [元素 id 或標籤名]。
const focusedPlace = page => page.evaluate(() => {
  const active = document.activeElement;
  const row = active.closest('.todo-row[data-id]');
  if (!row) return [active.id || active.tagName];
  const field = ['todo-checkbox', 'status-cycle-btn', 'todo-content', 'todo-cancel-btn'].find(name => active.classList.contains(name));
  return [row.parentElement.id, row.dataset.id, field];
});
// rerender 讓 target 取得焦點後執行 trigger，等到 target 被重繪換掉或隱藏。
async function rerender(page, target, trigger) {
  await target.focus();
  const before = await target.elementHandle();
  await trigger();
  await page.waitForFunction(node => !node.isConnected || !node.getClientRects().length, before, { timeout: 5000 });
}
const pendingChecklist = { ok: true, running: true, brain_replied: false, brain_failure: null, brain_profile: 'claude-code', inbox_connected: false, project_count: 0, auto_start: false, dismissed: false };

// planning 假資料的 24 筆待辦，欄位齊全；patches 是 PATCH 改過的欄位（id → 欄位）。
function planningTodoRows(patches = new Map()) {
  return Array.from({ length: 24 }, (_, i) => {
    const row = fullTodo(i + 1, { title: '', content: '待辦 ' + (i + 1) + '：整理今日工作與確認後續安排', due_at: i === 23 ? null : '2026-11-06', due_date: i === 23 ? null : '2026-11-06' });
    const patch = patches.get(i + 1) || {};
    const done = patch.status === 'done';
    return { ...row, ...patch, completed_at: done ? '2026-11-06 12:00:00+08:00' : null };
  });
}

// 欄位齊全的待辦，樣子同 GET /api/todos/{id}。
function fullTodo(id, fields = {}) {
  return {
    id, title: '待辦 ' + id, content: '', status: 'open', due_at: null, due_date: null, due_time: null,
    start_at: null, start_date: null, start_time: null, type: null, completed_at: null, source_type: 'manual', source: null, params: null, ...fields,
  };
}

// 以本機時間表示的開始欄位；withTime 為 false 時只有日期。
function localStartFields(date, withTime = true) {
  const pad = number => String(number).padStart(2, '0');
  const day = `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
  const time = `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  return { start_at: withTime ? day + ' ' + time : day, start_date: day, start_time: withTime ? time : null };
}

// 有狀態的假後端：清單、已完成清單、月曆與單筆查詢都從同一份資料回答，PATCH 會改資料。
// 轉成進行中而沒有開始時，像真的後端一樣補上 startAt（null 為不補）；轉成已完成時補 completed_at。
// lists 為 false 時只回答單筆查詢與 PATCH，清單與月曆由測試自己提供；calls 收 PATCH 的 { path, method, body }。
async function serveTodos(context, initial, { startAt = '2026-11-06 14:05', completedAt = '2026-11-06 14:10:00+08:00', lists = true, calls = null } = {}) {
  const rows = new Map(initial.map(row => [row.id, fullTodo(row.id, row)]));
  const log = [];
  const dateOf = text => (text ? String(text).slice(0, 10) : null);
  const timeOf = text => (text && String(text).length > 10 ? String(text).slice(11, 16) : null);
  if (lists) {
    await context.route('**/api/todos', route => {
      if (route.request().method() !== 'GET') return route.fallback();
      log.push('GET list');
      return route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: [...rows.values()].filter(row => row.status === 'open' || row.status === 'doing') } });
    });
  }
  await context.route('**/api/todos/*', route => {
    const id = Number(new URL(route.request().url()).pathname.split('/').pop());
    const row = rows.get(id);
    if (!row) return route.fulfill({ status: 404, json: { ok: false, error: '找不到待辦' } });
    if (route.request().method() === 'PATCH') {
      const body = route.request().postDataJSON();
      log.push('PATCH ' + id + ' ' + JSON.stringify(body));
      if (calls) calls.push({ path: new URL(route.request().url()).pathname, method: 'PATCH', body });
      const next = { ...row };
      if (body.status) {
        next.status = body.status;
        if (body.status === 'doing' && !next.start_at && startAt) Object.assign(next, { start_at: startAt, start_date: dateOf(startAt), start_time: timeOf(startAt) });
        next.completed_at = body.status === 'done' ? completedAt : null;
      }
      if ('title' in body) next.title = body.title;
      rows.set(id, next);
      return route.fulfill({ json: { ok: true } });
    }
    log.push('GET ' + id);
    return route.fulfill({ json: { ok: true, todo: row } });
  });
  if (lists) {
    await context.route('**/api/todos/completed**', route => {
      log.push('GET completed');
      const done = [...rows.values()].filter(row => row.status === 'done').map(row => ({ ...row, completed_date: dateOf(row.completed_at), completed_time: timeOf(row.completed_at) }));
      return route.fulfill({ json: { ok: true, todos: done } });
    });
    await context.route('**/api/calendar**', route => {
      log.push('GET calendar');
      const items = [...rows.values()].filter(row => row.due_date && row.status !== 'cancelled').map(row => ({ ...row, kind: 'todo', date: row.due_date, time: row.due_time }));
      return route.fulfill({ json: { ok: true, today: '2026-11-06', skipped_schedules: 0, items } });
    });
  }
  return { rows, log };
}

// 回答 GET /api/todos/{id}：todos 裡的那一筆，沒有時 404。
function fulfillTodoDetail(route, todos) {
  const id = Number(new URL(route.request().url()).pathname.split('/').pop());
  const todo = todos.find(item => item.id === id);
  return todo ? route.fulfill({ json: { ok: true, todo } }) : route.fulfill({ status: 404, json: { ok: false, error: '找不到待辦' } });
}

async function fixture(browser, options = {}) {
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, ...(options.reducedMotion ? { reducedMotion: options.reducedMotion } : {}), ...(options.timezoneId ? { timezoneId: options.timezoneId } : {}) });
  const page = await context.newPage();
  const calls = [];
  const errors = [];
  const reads = [];
  const externalRequests = [];
  const dialogs = [];
  context.on('request', request => {
    const origin = new URL(request.url()).origin;
    if (!['http://telebrain.test', options.runningOrigin, options.secondOrigin].includes(origin)) externalRequests.push(request.url());
  });
  let serverPending = !!options.pendingApply;
  const todoPatches = new Map();
  page.on('pageerror', e => { console.error('PAGE ERROR:', e); errors.push(e.message); });
  if (process.env.DEBUG_PAGE_CONSOLE) page.on('console', m => console.log('PAGE CONSOLE:', m.type(), m.text()));
  page.on('dialog', dialog => { dialogs.push(dialog.message()); dialog.accept(); });
  await context.addInitScript(({ fallbackMs }) => {
    if (fallbackMs) window.__LIVE_FALLBACK_MS = fallbackMs;
    class MockEventSource {
      constructor(url) {
        this.url = url;
        this.readyState = 0;
        this.onopen = null;
        this.onerror = null;
        this._listeners = Object.create(null);
        window.__tbEventSource = this;
        this.readyState = 1;
        Promise.resolve().then(() => {
          if (typeof this.onopen === 'function') this.onopen(new Event('open'));
          this._emit('hello', '{}');
        });
      }
      addEventListener(type, fn) {
        (this._listeners[type] || (this._listeners[type] = [])).push(fn);
      }
      _emit(type, data) {
        const ev = { type, data };
        for (const fn of this._listeners[type] || []) fn(ev);
      }
      close() {
        this.readyState = 2;
      }
    }
    window.EventSource = MockEventSource;
  }, { fallbackMs: options.liveFallbackMs || 0 });
  if (options.probeMs) await context.addInitScript(ms => { window.__SETUP_PROBE_MS = ms; }, options.probeMs);
  const serve = async route => {
    const request = route.request();
    const url = new URL(request.url());
    // 執行中 origin 回的是已存的設定
    const running = url.origin === options.runningOrigin;
    if (url.pathname === '/settings' || url.pathname === '/') {
      return route.fulfill({ contentType: 'text/html', body: source });
    }
    if (url.pathname.startsWith('/static/')) {
      const relPath = url.pathname.slice('/static/'.length);
      const filePath = path.join(staticDir, relPath);
      if (!filePath.startsWith(staticDir) || !fs.existsSync(filePath) || fs.statSync(filePath).isDirectory()) {
        return route.fulfill({ status: 404, body: 'Not Found' });
      }
      const ext = path.extname(filePath);
      const contentType = ext === '.css' ? 'text/css' : ext === '.js' ? 'application/javascript' : ext === '.html' ? 'text/html' : 'application/octet-stream';
      return route.fulfill({
        status: 200,
        contentType,
        headers: { 'Cache-Control': 'no-cache' },
        body: fs.readFileSync(filePath),
      });
    }
    if (request.method() !== 'GET') {
      calls.push({ path: url.pathname, method: request.method(), body: request.postDataJSON() });
      if (options.write) {
        const origFulfill = route.fulfill.bind(route);
        route.fulfill = async response => {
          const status = (response && response.status) || 200;
          if (status >= 200 && status < 300) {
            if (url.pathname === '/settings/api/config') serverPending = true;
            if (url.pathname === '/settings/api/apply') serverPending = false;
          }
          return origFulfill(response);
        };
        return options.write(route, calls);
      }
      if (url.pathname === '/settings/api/config') serverPending = true;
      if (url.pathname === '/settings/api/apply') serverPending = false;
      const todoPatch = options.planning && request.method() === 'PATCH' && url.pathname.match(/^\/api\/todos\/(\d+)$/);
      if (todoPatch) todoPatches.set(Number(todoPatch[1]), { ...todoPatches.get(Number(todoPatch[1])), ...request.postDataJSON() });
      if (url.pathname.startsWith('/api/inbox/advice/') && url.pathname.endsWith('/messages')) {
        return route.fulfill({ status: 202, contentType: 'application/json', body: '{"ok":true,"message_id":888}' });
      }
      if (url.pathname === '/settings/api/setup/agents/check') {
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true,"passed":true,"reason":null}' });
      }
      return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
    }
    reads.push(url.pathname);
    let body = { ok: true };
    if (url.pathname === '/settings/api/config') {
      const stored = (running ? options.runningConfig : options.storedConfig?.()) || options.config || config;
      // 外部同步預設開啟；測關閉時在 config 帶 features.todo_sync: false
      const current = { features: { todo_sync: true }, ...(stored.providers ? stored : { ...stored, providers: defaultProviders() }) };
      const isTemplate = options.firstRun && !running && !options.storedConfig?.();
      body = { config: current, source: isTemplate ? 'template' : 'store', notice: isTemplate ? options.notice : undefined, defaults: { brain_briefing: '預設工作指示' }, secret_hints: { 'chat.token': 'a1B2', 'inbox.user_client_api_hash': 'h1H2' } };
    }
    if (url.pathname === '/api/onboarding') body = { ...pendingChecklist, running: !!options.onboarding, ...(options.onboarding?.() || {}) };
    if (url.pathname === '/settings/api/setup/agents') {
      if (options.brains) return options.brains(route);
      body = { ok: true, agents: brainList(['claude-code']) };
    }
    if (url.pathname === '/api/events') {
      return route.fulfill({
        status: 200,
        contentType: 'text/event-stream',
        body: 'event: hello\ndata: {}\n\n',
      });
    }
    if (url.pathname === '/api/status') body = { ok: true, mode: 'running', startup_complete: true, version: 'review fixture', uptime_seconds: 3600, settings_pending_apply: serverPending };
    // runningStatus 覆寫執行中 origin 的狀態；回 null 代表連不上
    if (url.pathname === '/api/status' && running && options.runningStatus) {
      const answer = options.runningStatus();
      if (answer === null) return route.abort();
      body = { ...body, ...answer };
    }
    if (url.pathname === '/api/status' && options.status && !running) body = options.status();
    if (url.pathname === '/api/changelog') {
      body = options.changelog || {
        ok: true,
        current_version: 'review fixture',
        releases: [
          {
            version: 'review fixture',
            date: '2026-11-19',
            sections: [{ title: '新增', items: ['含 <b>粗體</b> 與 `todo_ref` 的條目'] }],
          },
          {
            version: '0.8.1',
            date: '2026-11-16',
            sections: [{ title: '修正', items: ['舊版修正'] }],
          },
        ],
      };
    }
    if (url.pathname === '/api/brain') body = { ok: true, agent: 'cursor', model: 'cursor-model', source: 'session' };
    if (url.pathname === '/api/todos') body = { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: options.planning ? planningTodoRows(todoPatches).filter(row => row.status === 'open' || row.status === 'doing') : [] };
    const todoDetail = options.planning && url.pathname.match(/^\/api\/todos\/(\d+)$/);
    if (todoDetail) body = { ok: true, todo: planningTodoRows(todoPatches).find(row => row.id === Number(todoDetail[1])) };
    if (url.pathname === '/api/calendar') body = { ok: true, items: [], skipped_schedules: 0 };
    if (url.pathname === '/api/followups') body = { ok: true, followups: [] };
    if (url.pathname === '/api/heartbeat/today') body = { ok: true, delivered: 3, cap: 20, ...(options.heartbeatToday || {}) };
    if (url.pathname === '/api/heartbeat/checklist') body = { ok: true, content: options.heartbeatChecklist ?? '' };
    if (url.pathname === '/api/projects') body.projects = options.projects || [];
    if (url.pathname === '/api/memories') body.memories = options.memories || [];
    if (url.pathname === '/api/memories/tags') body.tags = options.memoryTags || [];
    if (/^\/api\/inbox\/advice\/\d+\/related$/.test(url.pathname)) Object.assign(body, { memories: [], advice: [] }, (options.related || {})[url.pathname]);
    if (url.pathname === '/api/sessions') body.sessions = options.sessions || [];
    if (options.readDelay && options.readDelay[url.pathname]) await new Promise(resolve => setTimeout(resolve, options.readDelay[url.pathname]));
    if (options.readStatus && options.readStatus[url.pathname]) {
      const [status, failure] = options.readStatus[url.pathname];
      return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(failure) });
    }
    if (url.pathname === '/api/schedules') {
      body.schedules = Array.isArray(options.schedules)
        ? options.schedules
        : (options.schedules ? [schedule] : []);
    }
    if (url.pathname === '/api/schedules/1') body.schedule = options.scheduleDetail || schedule;
    if (url.pathname === '/api/schedule-templates') body.templates = [];
    if (url.pathname === '/api/inbox') body = options.inbox || { ok: true, enabled: true, pending_count: 0, candidates: [], advice: [] };
    if (url.pathname === '/api/inbox/send-token') body = { ok: true, token: options.sendToken || 'send-token' };
    if (url.pathname.startsWith('/api/inbox/advice/') && url.pathname.endsWith('/thread')) {
      const threadData = (options.threads && options.threads[url.pathname]) || options.thread;
      body = threadData ? { ok: true, ...threadData } : {
        ok: true,
        messages: [],
        proposal: null,
        answers: {},
        reply_draft: '',
        busy: false
      };
    }
    if (url.pathname === '/api/models') body.models = options.models ? [{ id: 'fixture-model', label: '測試模型', source: 'fixture', enabled: true }] : [];
    if (url.pathname === '/settings/api/user-client/status') body = { ok: true, connected: !!options.userClientConnected, user_client_configured: !!options.userClientConfigured || !!options.userClientConnected, credentials_stored: !!options.userClientCredentials || !!options.userClientConfigured || !!options.userClientConnected, receive_active: !!options.userClientConnected };
    if (url.pathname === '/settings/api/inbox/recent-dialogs') body = { ok: true, connected: !!options.userClientConnected, dialogs: options.recentDialogs || [] };
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
  };
  await context.route('http://telebrain.test/**', serve);
  for (const origin of [options.runningOrigin, options.secondOrigin]) {
    if (origin) await context.route(origin + '/**', serve);
  }
  await page.goto('http://telebrain.test/settings');
  if (options.blank) await page.locator('#simple-setup').waitFor({ state: 'visible' });
  else await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
  await page.waitForTimeout(100);
  return { context, page, calls, errors, reads, externalRequests, dialogs };
}

async function modifyField(page, selector, value) {
  const input = page.locator(selector);
  const row = page.locator('.readfirst-row').filter({ has: input });
  if (await row.count() > 0) {
    const editBtn = row.locator('.readfirst-edit');
    if (await editBtn.isVisible()) {
      await editBtn.click();
    }
    if (typeof value === 'boolean') {
      await input.setChecked(value);
    } else if (await input.evaluate(e => e.tagName === 'SELECT')) {
      await input.selectOption(String(value));
    } else {
      await input.fill(String(value));
    }
    await row.locator('.readfirst-confirm').click();
  } else {
    if (typeof value === 'boolean') {
      await input.setChecked(value);
    } else {
      await input.fill(String(value));
    }
  }
}

const contextConfig = {
  ...config,
  chat: {
    ...config.chat,
    allowed: {
      '-456': { label: 'Home', user_ids: [123], require_mention: false },
      '-123': { label: '工作通知', user_ids: [123], require_mention: false },
      '-555': { label: 'Book club', user_ids: [123], require_mention: false },
    },
  },
};

const blankConfig = {
  providers: defaultProviders(),
  chat: { platform: 'telegram', token: '', admin_id: 0, group_id: 0, allowed: {} },
  mcp: { host: '127.0.0.1', port: 8765, token: '' },
  brain: { agent: 'claude-code' },
  scheduler: { poll_interval_seconds: 30, max_lateness_minutes: 30 },
  agents: {},
};
const setupToken = '123456789:AAFsecret_token-value_0123456789ab';
const setupChats = [
  { chat_id: 10000001, kind: 'private', title: 'Power', from_id: 10000001, from_name: 'Power', last_at: '2026-11-08T05:02:00Z' },
  { chat_id: -100200300, kind: 'supergroup', title: '家', from_id: 10000001, from_name: 'Power', last_at: '2026-11-08T05:01:00Z' },
];

// nextStep 等「下一步」可按再按下去。
async function nextStep(page) {
  await page.waitForFunction(() => !document.getElementById('setup-next').disabled);
  await page.locator('#setup-next').click();
}

// toTokenStep 與 toChatsStep 從第一步走到指定步驟。
async function toTokenStep(page) {
  await page.locator('#setup-brain-list input:checked').waitFor();
  await nextStep(page);
  await page.locator('#setup-step-1').waitFor();
}

async function toChatsStep(page, token = setupToken) {
  await toTokenStep(page);
  await page.locator('[id="f-chat.token"]').fill(token);
  await nextStep(page);
  await page.locator('#setup-step-2').waitFor();
}

// assertNoWayToAdvanced 確認精靈的這一步沒有進階設定的入口：沒有按鈕，按助理指示也不離開精靈。
async function assertNoWayToAdvanced(page, step) {
  assert.equal(await page.getByRole('button', { name: '進階設定' }).count(), 0, `${step} offers the advanced settings`);
  const shown = await visibleStepCards(page);
  await page.locator('#brain-indicator').evaluate(button => button.click());
  assert.equal(await page.locator('#view-settings nav.side').isVisible(), false, `${step}: the brain indicator opens the settings list`);
  assert.deepEqual(await visibleStepCards(page), shown, `${step}: the brain indicator moves the wizard`);
}

// startingStep 是啟動步驟畫面的狀態：步驟列目前的步驟、等待中的文字（沒有等待為 null）、是否顯示連不上的提示。
const startingStep = page => page.evaluate(() => {
  const visible = id => document.getElementById(id).getClientRects().length > 0;
  return {
    current: document.querySelector('#setup-starting-steps li[data-state="current"]')?.dataset.step ?? null,
    waiting: visible('setup-starting-waiting') ? document.getElementById('setup-starting-waiting').textContent.trim() : null,
    problem: visible('setup-starting-problem'),
  };
});

// toStartStep 偵測後選第 pick 個對話，走到啟動步驟。
async function toStartStep(page, pick) {
  await toChatsStep(page);
  await page.locator('#setup-detect').click();
  await page.locator('#setup-results input[type=radio]').nth(pick).check();
  await nextStep(page);
  await page.locator('#setup-step-start').waitFor();
}

const visibleStepCards = page => page.evaluate(() => ['setup-brain', 'setup-step-1', 'setup-step-2', 'setup-step-start'].filter(id => document.getElementById(id).getClientRects().length > 0));

// 首次設定：偵測接口回應由 state.detect 決定、儲存並啟動由 state.start 決定（沒給 mcp_port 就回送出的 port）；其餘寫入一律回 ok。
async function openSetup(browser, extra = {}) {
  const state = { detect: { status: 200, body: { ok: true, bot: { username: 'my_bot' }, chats: setupChats }, delay: 0, abort: false }, start: { status: 200, body: { ok: true }, delay: 0 },
    installed: ['claude-code'], detectionFails: false, checks: {} };
  const brains = route => route.fulfill(state.detectionFails
    ? { status: 500, contentType: 'application/json', body: '{"ok":false}' }
    : { contentType: 'application/json', body: JSON.stringify({ ok: true, agents: brainList(state.installed) }) });
  const write = async route => {
    const url = new URL(route.request().url());
    if (url.pathname === '/settings/api/setup/detect') {
      if (state.detect.delay) await new Promise(resolve => setTimeout(resolve, state.detect.delay));
      if (state.detect.abort) return route.abort();
      return route.fulfill({ status: state.detect.status, contentType: 'application/json', body: JSON.stringify(state.detect.body) });
    }
    if (url.pathname === '/settings/api/setup/agents/check') {
      const { profile } = route.request().postDataJSON();
      const answer = state.checks[profile] || { passed: true, reason: null };
      if (answer.delay) await new Promise(resolve => setTimeout(resolve, answer.delay));
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, passed: answer.passed, reason: answer.reason }) });
    }
    if (url.pathname === '/settings/api/setup/start') {
      if (state.start.delay) await new Promise(resolve => setTimeout(resolve, state.start.delay));
      const body = state.start.body.ok ? { mcp_port: route.request().postDataJSON().mcp.port, ...state.start.body } : state.start.body;
      return route.fulfill({ status: state.start.status, contentType: 'application/json', body: JSON.stringify(body) });
    }
    return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
  };
  if (extra.state) Object.assign(state, extra.state);
  const fx = await fixture(browser, { firstRun: true, blank: true, config: blankConfig, write, brains, ...extra });
  return { ...fx, state };
}

function contextData() {
  return {
    projects: [
      { id: 1, name: 'blog', path: 'D:\\workspace\\blog', aliases: ['部落格', 'site'], writable: false, enabled: true, description: '個人部落格' },
      { id: 2, name: '工作系統', path: 'D:\\work\\system', aliases: [], writable: true, enabled: false, description: '' },
    ],
    memories: [
      { id: 11, content: '稱呼我 Power', chat_id: null, message_thread_id: null, is_global: true, chat_label: null },
      { id: 12, content: '家裡的管理室在一樓', chat_id: '-456', message_thread_id: null, is_global: false, chat_label: 'Home' },
      { id: 13, content: '這個話題只談採買', chat_id: '-456', message_thread_id: '12', is_global: false, chat_label: 'Home' },
      { id: 14, content: '未登記聊天的備忘', chat_id: '-789', message_thread_id: null, is_global: false, chat_label: null },
    ],
    sessions: [
      { chat_id: '-456', thread_id: '12', agent: 'claude-code', project_name: 'blog', summary: '整理部落格草稿', updated_at: '2026-11-07 02:30:00' },
      { chat_id: '-456', thread_id: null, agent: 'cursor', project_name: null, summary: '討論週末行程', updated_at: '2026-11-06 12:00:00' },
      { chat_id: '-123', thread_id: null, agent: 'claude-code', project_name: '工作系統', summary: '健康檢查正常', updated_at: '2026-11-05 00:05:00' },
    ],
  };
}

function contextServer(extra = {}) {
  const data = { ...contextData(), ...(extra.data || {}) };
  const state = { data, failNext: null, nextId: 100 };
  const write = async route => {
    const request = route.request();
    const url = new URL(request.url());
    const method = request.method();
    const body = method === 'DELETE' ? null : request.postDataJSON();
    if (state.failNext) {
      const failure = state.failNext;
      state.failNext = null;
      return route.fulfill({ status: failure.status || 500, contentType: 'application/json', body: JSON.stringify({ ok: false, error: failure.error }) });
    }
    const reply = (more = {}) => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, ...more }) });
    const id = Number(url.pathname.split('/').pop());
    if (url.pathname === '/api/memories' && method === 'POST') {
      const chatId = body.chat_id || null;
      data.memories.push({ id: ++state.nextId, content: body.content, chat_id: chatId, message_thread_id: body.message_thread_id || null, is_global: !chatId, chat_label: null });
      return reply({ id: state.nextId });
    }
    if (url.pathname.startsWith('/api/memories/') && method === 'PUT') {
      const stored = data.memories.find(m => m.id === id);
      Object.assign(stored, body);
      if ('display_title' in stored) stored.display_title = stored.title || stored.content;
      return reply();
    }
    if (url.pathname.startsWith('/api/memories/') && method === 'DELETE') {
      data.memories.splice(data.memories.findIndex(m => m.id === id), 1);
      return reply();
    }
    if (url.pathname === '/api/projects' && method === 'POST') {
      data.projects.push({ id: ++state.nextId, ...body });
      return reply({ id: state.nextId });
    }
    if (url.pathname.startsWith('/api/projects/') && method === 'PUT') {
      Object.assign(data.projects.find(p => p.id === id), body);
      return reply();
    }
    if (url.pathname.startsWith('/api/projects/') && method === 'DELETE') {
      data.projects.splice(data.projects.findIndex(p => p.id === id), 1);
      return reply();
    }
    return reply();
  };
  return { state, options: { config: contextConfig, projects: data.projects, memories: data.memories, sessions: data.sessions, write, ...(extra.options || {}) } };
}

async function openContext(browser, section, extra = {}) {
  const server = contextServer(extra);
  const fx = await fixture(browser, server.options);
  await fx.page.goto('http://telebrain.test/?view=data' + (section ? '&section=' + encodeURIComponent(section) : ''));
  await fx.page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
  return { ...fx, server };
}

async function contextReady(page) {
  return page.waitForFunction(() => document.getElementById('context-detail')?.dataset.ready === 'true', null, { timeout: 4000 }).then(() => true, () => false);
}

async function gotoContext(page, section) {
  if (page.viewportSize().width <= 640) {
    await page.waitForFunction(() => {
      const v = document.getElementById('view-data');
      return v && v.getAttribute('data-drill') === 'detail';
    });
    const back = page.locator('#view-data .drill-back');
    await back.click();
    await page.waitForFunction(() => {
      const v = document.getElementById('view-data');
      return v && !v.hasAttribute('data-drill');
    });
  }
  await page.locator(`#context-nav [data-context="${section}"]`).click();
  await page.waitForFunction(s => document.querySelector('#context-nav [aria-current="true"]')?.dataset.context === s, section);
}
// hover 時逐一量測可見、未停用、背景不透明的 button 文字與背景對比（WCAG 相對亮度）。
async function scanHoverContrast(page, where, failures, minRatio = 4.5) {
  const handles = await page.$$('button');
  for (const handle of handles) {
    const usable = await handle.evaluate(el => {
      const rect = el.getBoundingClientRect();
      const style = getComputedStyle(el);
      return rect.width > 0 && rect.height > 0 && style.visibility !== 'hidden' && style.display !== 'none'
        && !el.disabled && el.getAttribute('aria-disabled') !== 'true' && !el.closest('[hidden], [inert]');
    });
    if (!usable) continue;
    await handle.evaluate(el => el.scrollIntoView({ block: 'center', inline: 'center' }));
    const box = await handle.boundingBox();
    if (!box) continue;
    const point = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
    const reachable = await handle.evaluate((el, pt) => {
      const top = document.elementFromPoint(pt.x, pt.y);
      return !!top && (top === el || el.contains(top));
    }, point);
    if (!reachable) continue;
    await page.mouse.move(point.x, point.y);
    const result = await handle.evaluate(el => {
      const canvas = document.createElement('canvas');
      canvas.width = canvas.height = 1;
      const ctx = canvas.getContext('2d', { willReadFrequently: true });
      const rgba = value => {
        ctx.clearRect(0, 0, 1, 1);
        ctx.fillStyle = '#000';
        ctx.fillStyle = value;
        ctx.fillRect(0, 0, 1, 1);
        const d = ctx.getImageData(0, 0, 1, 1).data;
        return { r: d[0], g: d[1], b: d[2], a: d[3] / 255 };
      };
      const own = rgba(getComputedStyle(el).backgroundColor);
      if (own.a === 0) return null;
      const chain = [];
      for (let node = el; node; node = node.parentElement) chain.unshift(rgba(getComputedStyle(node).backgroundColor));
      let base = { r: 255, g: 255, b: 255 };
      for (const layer of chain) {
        base = {
          r: layer.r * layer.a + base.r * (1 - layer.a),
          g: layer.g * layer.a + base.g * (1 - layer.a),
          b: layer.b * layer.a + base.b * (1 - layer.a),
        };
      }
      const fg = rgba(getComputedStyle(el).color);
      const fgOver = {
        r: fg.r * fg.a + base.r * (1 - fg.a),
        g: fg.g * fg.a + base.g * (1 - fg.a),
        b: fg.b * fg.a + base.b * (1 - fg.a),
      };
      const lum = c => {
        const f = v => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4); };
        return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
      };
      const [hi, lo] = [lum(fgOver), lum(base)].sort((a, b) => b - a);
      const label = el.id ? '#' + el.id : el.tagName.toLowerCase() + (el.classList.length ? '.' + [...el.classList].join('.') : '');
      return {
        label,
        text: (el.textContent || el.getAttribute('aria-label') || '').trim().slice(0, 24),
        ratio: (hi + 0.05) / (lo + 0.05),
        fg: `rgb(${Math.round(fgOver.r)},${Math.round(fgOver.g)},${Math.round(fgOver.b)})`,
        bg: `rgb(${Math.round(base.r)},${Math.round(base.g)},${Math.round(base.b)})`,
      };
    });
    await page.mouse.move(0, 0);
    if (result && result.ratio < minRatio) {
      const line = `${where}: ${result.label} "${result.text}" hover 對比 ${result.ratio.toFixed(2)}（文字 ${result.fg} / 背景 ${result.bg}）`;
      if (!failures.includes(line)) failures.push(line);
    }
  }
}

// 「儲存並套用」：按下後在確認視窗按「套用並重啟」；config 只在確認後才送出。
async function confirmSaveAndApply(page) {
  await page.locator('#save').click();
  await page.locator('#confirm-settings-apply').click();
}
async function saveAndApply(page) {
  await confirmSaveAndApply(page);
  await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
}
// openAgentHomes 開 Agent 區並模擬 agent 的家：清單、記憶檔、skill 與專案。writes 收對家的寫入（方法、路徑、本文）。
async function openAgentHomes(browser, { agents, brain, listed, write } = {}) {
  const stored = agents || {
    'crm-devops': { id: 7, provider_id: 1, model: 'sonnet', effort: 'medium', enabled: true, good_at: 'CRM 部署', home_dir: '', projects: [1] },
    test: { id: 8, provider_id: 1, model: null, effort: null, enabled: false, good_at: '', home_dir: '', projects: [] },
  };
  const info = (id, name, warning) => ({ id, name, home_dir: '', home: `E:\\data\\agents\\${id}`, default_home: `E:\\data\\agents\\${id}`, projects: [], gitignore_warning: warning });
  const skill = (folder, name, description) => ({ root: 'claude', folder, name, description, path: `E:\\data\\agents\\7\\.claude\\skills\\${folder}\\SKILL.md` });
  const state = {
    homes: listed || [info(7, 'crm-devops', true), info(8, 'test', false)],
    memory: '# 部署\n先在 STG 驗證\n每週三有 #PROD 提醒\n',
    skills: [skill('crm-update', 'crm-update', '更新 CRM')],
    body: '# 流程\n1. 讀變更單\n',
    writes: [],
    refuse: '',
  };
  const fx = await fixture(browser, { config: { ...config, brain: { agent: brain || Object.keys(stored)[0] }, agents: stored }, ...(write ? { write } : {}) });
  await fx.context.route(/\/settings\/api\/agents(\/.*)?$/, route => {
    const method = route.request().method();
    const [, id, kind, , folder] = new URL(route.request().url()).pathname.match(/\/agents(?:\/(\d+)\/(memory|skills)(?:\/(\w+)\/([^/]+))?)?$/);
    if (!id) return route.fulfill({ json: { ok: true, agents: state.homes } });
    if (method !== 'GET') {
      state.writes.push({ method, path: new URL(route.request().url()).pathname, body: route.request().postDataJSON() });
      if (state.refuse) return route.fulfill({ status: 400, json: { ok: false, errors: [{ field: 'general', message: state.refuse }] } });
    }
    if (kind === 'memory') {
      if (method === 'PUT') state.memory = route.request().postDataJSON().content;
      return route.fulfill({ json: method === 'PUT' ? { ok: true } : { ok: true, content: state.memory } });
    }
    const found = state.skills.find(item => item.folder === folder);
    if (method === 'DELETE') {
      state.skills = state.skills.filter(item => item !== found);
      return route.fulfill({ json: { ok: true } });
    }
    if (method === 'POST' || method === 'PUT') {
      const draft = route.request().postDataJSON();
      const next = skill(draft.name, draft.name, draft.description);
      state.skills = [...state.skills.filter(item => item !== found), next];
      state.body = draft.body;
      return route.fulfill({ json: { ok: true, skill: next } });
    }
    if (folder) return route.fulfill({ json: { ok: true, skill: found, body: state.body } });
    return route.fulfill({ json: { ok: true, skills: id === '7' ? state.skills : [] } });
  });
  await fx.context.route('**/api/projects', route => route.fulfill({
    json: { ok: true, projects: [{ id: 1, name: 'blog', enabled: true, writable: true }, { id: 2, name: '停用專案', enabled: false, writable: false }, { id: 3, name: 'crm', enabled: true, writable: false }] },
  }));
  await fx.page.locator('[data-tool="settings"]').click();
  await fx.page.locator('[data-section="agents"]').click();
  const item = name => fx.page.locator('#agent-list .agent-list-item', { has: fx.page.locator('.agent-list-name', { hasText: new RegExp(`^${name}$`) }) });
  const detail = fx.page.locator('#agent-rows .agent-item-row:not([hidden])');
  return { ...fx, state, item, detail, drawer: fx.page.locator('#agent-drawer') };
}

// editAgentField 打開選中 agent 的一個先讀後改欄位。
const editAgentField = (detail, label) => detail.locator('.agent-field', { has: detail.page().locator(`label:text-is("${label}")`) }).locator('.agent-edit-field').click();
const lastConfigCall = calls => calls.filter(c => c.path === '/settings/api/config').at(-1);
const memoryDrawer = page => page.locator('#memory-drawer');
const saveMemory = page => memoryDrawer(page).getByRole('button', { name: '儲存' }).click();
const closeMemory = page => memoryDrawer(page).getByRole('button', { name: '關閉' }).click();
const editMemory = (page, id) => page.locator(`#context-memories .ctx-memory[data-id="${id}"]`).getByRole('button', { name: '編輯記憶' }).click();
const memoryClosed = page => page.locator('#memory-drawer-overlay').waitFor({ state: 'hidden' });
// 取消確認框的「放棄」
const discardMemory = async page => { await closeMemory(page); await page.locator('#confirm-settings-apply').click(); };

async function check(name, body) {
  if (process.env.UI_TEST_FILTER && !name.includes(process.env.UI_TEST_FILTER)) return;
  await body();
  console.log(`PASS ${name}`);
}

(async () => {
  const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_EXECUTABLE ? { executablePath: process.env.CHROMIUM_EXECUTABLE } : {}) });
  try {
    // spectra-scenario: schedule-console / Create
    await check('schedule sentence create supports preview, edit, create, and mobile width', async () => {
      const testConfig = { ...config, chat: { ...config.chat, group_id: 123, allowed: { 123: { label: '主場' }, '-300': { label: '同事群', kind: 'coworker' } } }, agents: { 'claude-code': { enabled: true } } };
      const { context, page, calls } = await fixture(browser, { config: testConfig });
      await page.locator('nav.tools [data-tool="overview"]').click();
      assert.equal(await page.locator('#schedule-create-open').isVisible(), false);
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.locator('#schedule-create-open').click();
      assert.equal(await page.locator('#schedule-create-card').getAttribute('role'), 'dialog');
      await page.locator('#sc-sentence').fill('每週一早上九點提醒我寫週報');
      const screenshotRoot = path.join(output, 'schedule-nl-create');
      fs.mkdirSync(screenshotRoot, { recursive: true });
      await page.screenshot({ path: path.join(screenshotRoot, '1440-input.png'), fullPage: true });
      await page.setViewportSize({ width: 1024, height: 900 });
      await page.screenshot({ path: path.join(screenshotRoot, '1024-input.png'), fullPage: true });
      await page.setViewportSize({ width: 390, height: 844 });
      await page.screenshot({ path: path.join(screenshotRoot, '390-input.png'), fullPage: true });
      await page.setViewportSize({ width: 1440, height: 1000 });
      await context.route('**/api/schedules/draft', async route => {
        await new Promise(resolve => setTimeout(resolve, 350));
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, draft: { title: '寫週報', kind: 'static', prompt: '記得寫週報', is_recurring: true, cron: '0 9 * * 1', sphere: 'work', chat_id: '123', message_thread_id: null, agent_type: null, agent_model: null, next_run: '2026-11-16 01:00:00' } }) });
      });
      await page.locator('#sc-submit').click();
      await page.getByText(/助理正在整理/).waitFor();
      await page.screenshot({ path: path.join(screenshotRoot, '1440-waiting.png'), fullPage: true });
      await page.setViewportSize({ width: 1024, height: 900 });
      await page.screenshot({ path: path.join(screenshotRoot, '1024-waiting.png'), fullPage: true });
      await page.setViewportSize({ width: 390, height: 844 });
      await page.screenshot({ path: path.join(screenshotRoot, '390-waiting.png'), fullPage: true });
      await page.setViewportSize({ width: 1440, height: 1000 });
      await context.route('**/api/schedules/preview', route => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, next_run: '2026-11-16 02:30:00' }) }));
      let createdBody;
      const previewBodies = [];
      await context.route('**/api/schedules**', async route => {
        if (new URL(route.request().url()).pathname === '/api/schedules/preview') { previewBodies.push(route.request().postDataJSON()); return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, next_run: '2026-11-16 02:30:00' }) }); }
        if (route.request().method() === 'POST') { createdBody = route.request().postDataJSON(); return route.fulfill({ status: 201, contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: { id: 21 } }) }); }
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: [{ id: 21, title: '寫週報', kind: 'static', cron: '30 9 * * 1', is_recurring: true, status: 'active', chat_id: '123', prompt: '記得寫週報', sphere: 'work' }] }) });
      });
      await context.route('**/api/schedules/21', route => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: { id: 21, title: '寫週報', kind: 'static', cron: '30 9 * * 1', is_recurring: true, status: 'active', chat_id: '123', prompt: '記得寫週報', sphere: 'work' } }) }));
      await page.getByText('確認這個排程').waitFor();
      assert.deepEqual(await page.locator('#sc-chats button').allInnerTexts(), ['主場'], '同事群組不能當排程目標');
      assert.equal(await page.locator('#sc-next').innerText(), '2026-11-16 09:00');
      const createButtonStyles = await page.evaluate(() => {
        const selected = document.querySelector('.schedule-create-group [data-kind="static"]');
        const unselected = document.querySelector('.schedule-create-group [data-kind="agent"]');
        const addTime = document.querySelector('#sc-add-time');
        return {
          selectedBackground: getComputedStyle(selected).backgroundColor,
          unselectedBackground: getComputedStyle(unselected).backgroundColor,
          addTimeName: addTime.getAttribute('aria-label'),
          selectedFontSize: getComputedStyle(selected).fontSize,
          unselectedFontSize: getComputedStyle(unselected).fontSize,
        };
      });
      assert.notEqual(createButtonStyles.selectedBackground, createButtonStyles.unselectedBackground);
      assert.equal(createButtonStyles.addTimeName, '新增時間');
      assert.deepEqual([createButtonStyles.selectedFontSize, createButtonStyles.unselectedFontSize], ['13px', '13px']);
      await page.screenshot({ path: path.join(screenshotRoot, '1440-confirm.png'), fullPage: true });
      await page.setViewportSize({ width: 1024, height: 900 });
      await page.screenshot({ path: path.join(screenshotRoot, '1024-confirm.png'), fullPage: true });
      await page.setViewportSize({ width: 390, height: 844 });
      await page.screenshot({ path: path.join(screenshotRoot, '390-confirm.png'), fullPage: true });
      const width = await page.evaluate(() => ({ document: document.documentElement.scrollWidth, viewport: innerWidth }));
      assert.equal(width.document <= width.viewport, true, `水平溢位 ${JSON.stringify(width)}`);
      const times = page.locator('.sc-time');
      await times.first().fill('10:30');
      await page.waitForFunction(() => document.getElementById('sc-next')?.textContent === '2026-11-16 10:30');
      await page.waitForTimeout(350);
      assert.equal(previewBodies.at(-1).cron, '30 10 * * 1');
      await page.locator('#sc-add-time').click();
      await page.locator('.sc-time').nth(1).fill('18:31');
      await page.getByText('多個時間的分鐘必須相同').waitFor();
      assert.equal(await page.locator('#sc-create').isDisabled(), true);
      await page.locator('.sc-time').nth(1).fill('');
      await page.locator('#sc-repeat').selectOption('daily');
      await page.waitForTimeout(350);
      assert.equal(previewBodies.at(-1).cron, '30 10 * * *');
      await page.locator('#sc-repeat').selectOption('weekdays');
      await page.waitForTimeout(350);
      assert.equal(previewBodies.at(-1).cron, '30 10 * * 1-5');
      await page.locator('#sc-repeat').selectOption('weekly');
      await page.locator('#sc-days input[value="3"]').check();
      await page.locator('#sc-days input[value="5"]').check();
      await page.waitForTimeout(350);
      assert.equal(previewBodies.at(-1).cron, '30 10 * * 1,3,5');
      await page.locator('#sc-repeat').selectOption('monthly');
      await page.locator('#sc-day').fill('1');
      await page.waitForTimeout(350);
      assert.equal(previewBodies.at(-1).cron, '30 10 1 * *');
      await page.locator('#sc-repeat').selectOption('once');
      await page.locator('#sc-date').fill('2026-11-20');
      await page.locator('#sc-once-time').fill('09:00');
      await page.waitForTimeout(350);
      assert.equal(previewBodies.at(-1).cron, '2026-11-20 09:00');
      assert.equal(previewBodies.at(-1).is_recurring, false);
      await page.locator('#sc-repeat').selectOption('weekly');
      await page.waitForTimeout(350);
      await page.locator('#sc-create').click();
      await page.waitForFunction(() => document.querySelector('#schedule-list-items button[data-id="21"]')?.getAttribute('aria-current') === 'true');
      assert.equal(createdBody.title, '寫週報');
      assert.equal(createdBody.cron, '30 10 * * 1,3,5');
      assert.equal(Object.hasOwn(createdBody, 'agent_type'), false);
      assert.equal(Object.hasOwn(createdBody, 'project'), false);
      assert.equal(createdBody.agent_model, null);
      await page.locator('#schedule-field-chat').waitFor({ state: 'attached' });
      assert.deepEqual(await page.evaluate(() => [getChatOptions(null), getChatOptions('-300')].map(list => list.map(o => o.label))), [['主場'], ['主場', '同事群（同事群組）']]);
      await context.close();
    });

    await check('schedule draft error preserves sentence and cancel aborts request', async () => {
      const testConfig = { ...config, chat: { ...config.chat, group_id: 123, allowed: { 123: { label: '主場' } } } };
      const { context, page } = await fixture(browser, { config: testConfig });
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.locator('#schedule-create-open').click();
      await page.locator('#sc-sentence').fill('明天提醒我回覆郵件');
      await context.route('**/api/schedules/draft', route => route.fulfill({ status: 422, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '看不出時間' }) }));
      await page.locator('#sc-submit').click();
      await page.getByText('看不出時間').waitFor();
      assert.equal(await page.locator('#sc-sentence').inputValue(), '明天提醒我回覆郵件');
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#schedule-create-card').isVisible(), false);
      await page.locator('#schedule-create-open').click();
      await context.unroute('**/api/schedules/draft');
      await context.route('**/api/schedules/draft', async route => {
        await new Promise(resolve => setTimeout(resolve, 700));
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, draft: {} }) }).catch(() => {});
      });
      const requestFailed = page.waitForEvent('requestfailed', request => request.url().includes('/api/schedules/draft'));
      await page.locator('#sc-submit').click();
      await page.getByText(/助理正在整理/).waitFor();
      await page.locator('#sc-cancel').click();
      await requestFailed;
      assert.equal(await page.locator('#schedule-create-card').isVisible(), false);
      await context.close();
    });

    // spectra-scenario: schedule-console / Create fails
    await check('schedule advanced cron and create failure preserve edited fields', async () => {
      const testConfig = { ...config, chat: { ...config.chat, group_id: 123, allowed: { 123: { label: '主場' } } } };
      const { context, page } = await fixture(browser, { config: testConfig });
      let failedBody;
      await context.route('**/api/schedules**', route => {
        const request = route.request();
        const pathname = new URL(request.url()).pathname;
        if (pathname === '/api/schedules/draft') return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, draft: { title: '原標題', kind: 'agent', prompt: '原內容', is_recurring: true, cron: '*/15 * * * *', sphere: 'personal', chat_id: '123', message_thread_id: null, agent_type: null, agent_model: null, next_run: '2026-11-16 01:00:00' } }) });
        if (pathname === '/api/schedules/preview') return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, next_run: '2026-11-16 01:00:00' }) });
        if (request.method() === 'POST') {
          failedBody = request.postDataJSON();
          return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '建立驗證失敗' }) });
        }
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: [] }) });
      });
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.locator('#schedule-create-open').click();
      await page.locator('#sc-sentence').fill('每十五分鐘檢查一次');
      await page.locator('#sc-submit').click();
      await page.getByText('確認這個排程').waitFor();
      assert.equal(await page.locator('#sc-cron').inputValue(), '*/15 * * * *');
      await page.locator('#sc-title').fill('已修改標題');
      await page.locator('#sc-prompt').fill('已修改內容');
      await page.locator('#sc-cron').fill('0 10 * * *');
      await page.waitForTimeout(350);
      await page.locator('#sc-create').click();
      await page.getByText('建立驗證失敗').waitFor();
      assert.equal(await page.locator('#sc-title').inputValue(), '已修改標題');
      assert.equal(await page.locator('#sc-prompt').inputValue(), '已修改內容');
      assert.equal(await page.locator('#sc-cron').inputValue(), '0 10 * * *');
      assert.equal(failedBody.kind, 'agent');
      assert.equal(Object.hasOwn(failedBody, 'project'), false);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Edit and cancel
    // spectra-scenario: settings-web-ui / Replace the bot token
    // spectra-scenario: settings-web-ui / Keep the bot token
    await check('readfirst chat rows confirm cancel replace and open validation errors', async () => {
      const { context, page, calls } = await fixture(browser);
      const admin = page.locator('[id="f-chat.admin_id"]');
      const row = admin.locator('xpath=..').locator('xpath=..');
      assert(!await admin.isVisible(), 'admin id input starts hidden');
      const adminRow = page.locator('.readfirst-row').filter({ has: admin });
      await adminRow.locator('.readfirst-edit').click();
      await admin.fill('456');
      await adminRow.locator('.readfirst-cancel').click();
      assert.equal(await admin.inputValue(), '123');
      assert(!await page.locator('#settings-save-bar').isVisible());
      await adminRow.locator('.readfirst-edit').click();
      await admin.fill('456');
      await adminRow.locator('.readfirst-confirm').click();
      assert(!await admin.isVisible());
      assert.match(await adminRow.locator('.readfirst-value').textContent(), /456/);
      const tokenRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-chat.token"]') });
      assert.match(await tokenRow.locator('.readfirst-value').textContent(), /••••a1B2 · 已鎖定/);
      await saveAndApply(page);
      assert.equal(lastConfigCall(calls).body.chat.token, 'fixture-token', 'unchanged secret keeps its received placeholder');
      await tokenRow.locator('.readfirst-edit').click();
      assert.equal(await page.locator('[id="f-chat.token"]').getAttribute('type'), 'password');
      await page.locator('[id="f-chat.token"]').fill('new-token-1234');
      await tokenRow.locator('.readfirst-confirm').click();
      assert.match(await tokenRow.locator('.readfirst-value').textContent(), /新值（待儲存）/);
      await saveAndApply(page);
      assert.equal(lastConfigCall(calls).body.chat.token, 'new-token-1234');
      assert.match(await tokenRow.locator('.readfirst-value').textContent(), /••••1234 · 已鎖定/);
      assert.notEqual(await page.evaluate(() => document.activeElement?.tagName.toLowerCase()), 'body', 'focus not on body after save');
      await adminRow.locator('.readfirst-edit').click();
      await admin.fill('789');
      await adminRow.locator('.readfirst-confirm').click();
      await context.route('**/settings/api/config', route => route.fulfill({ status: 400, json: { ok: false, errors: [{ field: 'chat.admin_id', message: '管理員錯誤' }] } }));
      await confirmSaveAndApply(page);
      await page.locator('.validation-error').waitFor();
      assert(await admin.isVisible(), 'validation reopens field');
      assert.equal(await admin.inputValue(), '789');
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Unapplied brain change
    // spectra-scenario: settings-web-ui / Save bar follows unapplied changes
    // spectra-scenario: settings-web-ui / Cancel apply
    await check('readfirst unapplied bar tracks this tab and apply dialog guards requests and focus', async () => {
      const { context, page, calls } = await fixture(browser);
      assert.equal(await page.locator('#settings-pending-notice').count(), 0, 'sidebar no longer holds the apply notice');
      assert.equal(await page.locator('#apply').count(), 0);
      await modifyField(page, '[id="f-chat.admin_id"]', '456');
      await page.locator('#settings-save-bar').waitFor();
      assert.match(await page.locator('#settings-change-count').textContent(), /有 1 項變更尚未套用/);
      assert.equal((await page.locator('#settings-save-bar button').allTextContents()).join('|'), '放棄|儲存|儲存並套用');
      assert.equal(await page.locator('#settings-badge-chat').getAttribute('hidden'), null, 'menu marks the section');
      await page.locator('#save').click();
      const dialog = page.locator('#settings-apply-dialog');
      assert(await dialog.isVisible());
      assert.equal(await dialog.getAttribute('role'), 'alertdialog');
      assert.match(await dialog.textContent(), /Telegram 的新訊息會在啟動後處理.*最多等待 60 秒後中斷/);
      assert(await dialog.evaluate(e => e.contains(document.activeElement)));
      await page.keyboard.press('Shift+Tab');
      assert(await dialog.evaluate(e => e.contains(document.activeElement)));
      await page.keyboard.press('Escape');
      assert(!await dialog.isVisible());
      assert(await page.locator('#save').evaluate(e => e === document.activeElement));
      assert.deepEqual(calls.filter(c => c.path === '/settings/api/config' || c.path === '/settings/api/apply'), [], 'nothing is sent before the confirmation');
      await page.locator('#save').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => !document.getElementById('reconnect-notice').hidden);
      assert.deepEqual(calls.slice(-2).map(c => c.path), ['/settings/api/config', '/settings/api/apply']);
      assert.equal(calls.at(-2).body.chat.admin_id, 456);
      assert(await page.locator('#settings-save-bar').isHidden(), 'the bar goes away once applied');
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Pending bar after reload
    await check('readfirst unapplied bar shows for changes saved but not applied', async () => {
      const { context, page } = await fixture(browser, { pendingApply: true });
      await page.locator('#settings-save-bar').waitFor();
      assert.match(await page.locator('#settings-change-count').textContent(), /已儲存的變更尚未套用/);
      assert.equal((await page.locator('#settings-save-bar button:visible').allTextContents()).join('|'), '放棄|套用');
      await context.close();
    });
    await check('shared confirmation dialog supports custom title, escape restores focus, and alternative callback', async () => {
      const { context, page } = await fixture(browser);
      const btn = page.locator('#settings-search');
      await btn.focus();
      await page.evaluate(() => {
        window.__altCalled = false;
        window.__confirmCalled = false;
        openConfirmDialog({
          title: '刪除 agent「小幫手」？',
          body: '儲存後才會真正刪除。',
          confirmLabel: '刪除',
          danger: true,
          alternative: {
            label: '改為停用',
            onClick: () => { window.__altCalled = true; },
          },
          onConfirm: () => { window.__confirmCalled = true; },
        });
      });
      const dialog = page.locator('#settings-apply-dialog');
      assert(await dialog.isVisible(), 'dialog is visible');
      assert.equal(await dialog.getAttribute('role'), 'alertdialog');
      assert.equal(await page.locator('#settings-apply-title').textContent(), '刪除 agent「小幫手」？');
      const altBtn = page.locator('#alternative-settings-apply');
      assert(await altBtn.isVisible(), 'alternative button is visible');
      assert.equal(await altBtn.textContent(), '改為停用');
      const confirmBtn = page.locator('#confirm-settings-apply');
      assert(await confirmBtn.evaluate(e => e.classList.contains('danger')), 'confirm button has danger class');

      // Test Escape restores focus to triggering element
      await page.keyboard.press('Escape');
      assert(!await dialog.isVisible(), 'dialog closed after Escape');
      assert(await btn.evaluate(e => e === document.activeElement), 'focus returned to triggering element');

      // Reopen and test alternative click
      await btn.focus();
      await page.evaluate(() => {
        openConfirmDialog({
          title: '刪除 agent「小幫手」？',
          body: '儲存後才會真正刪除。',
          confirmLabel: '刪除',
          danger: true,
          alternative: {
            label: '改為停用',
            onClick: () => { window.__altCalled = true; },
          },
        });
      });
      await altBtn.click();
      assert(!await dialog.isVisible(), 'dialog closed after alternative click');
      assert.equal(await page.evaluate(() => window.__altCalled), true, 'alternative callback was called');
      await context.close();
    });

    await check('allowed chat list shows collapsed summary, cancel deletion keeps chat, confirm deletion removes from payload', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123, 456], thread_ids: [null, 42] },
          },
        },
      };
      const { context, page, calls } = await fixture(browser, { config: allowedConfig });
      await page.locator('[data-tool="settings"]').click();
      const row = page.locator('#allowed-rows .item-row').first();
      const summary = row.locator('.allowed-summary');
      assert(await summary.isVisible(), 'collapsed summary is visible');
      assert.match(await summary.textContent(), /工作群/);
      assert.match(await summary.textContent(), /-456/);
      assert.match(await summary.textContent(), /2 位使用者/);
      assert.match(await summary.textContent(), /null, 42/);

      // Cancel deletion
      await row.locator('.remove-row').first().click();
      const dialog = page.locator('#settings-apply-dialog');
      assert(await dialog.isVisible(), 'confirm dialog is visible on delete');
      assert.match(await page.locator('#settings-apply-title').textContent(), /工作群/);
      await page.keyboard.press('Escape');
      assert(!await dialog.isVisible(), 'dialog closed after cancel');
      assert.equal(await page.locator('#allowed-rows .item-row').count(), 1, 'row remains after cancel');
      assert.equal(await page.evaluate(() => settingsDirty()), false, 'no unsaved edits after cancelling delete');

      // Confirm deletion
      await row.locator('.remove-row').first().click();
      await page.locator('#confirm-settings-apply').click();
      assert.equal(await page.evaluate(() => settingsDirty()), true, 'dirty after confirm delete');
      await saveAndApply(page);
      const lastSave = calls.find(c => c.path === '/settings/api/config');
      assert.deepEqual(lastSave?.body?.chat?.allowed, {}, 'payload does not contain deleted chat');
      await context.close();
    });

    // spectra-scenario: coworker-bot / Habit tag cannot be allowed
    await check('allowed chats: a coworker group picks its readable memory tags, habit is disabled and the summary says so', async () => {
      const allowedConfig = {
        ...config,
        chat: { ...config.chat, allowed: {
          '-456': { label: '主場群組', user_ids: [123], require_mention: false, kind: 'trusted' },
          '-300': { label: 'B 專案群', user_ids: [5], require_mention: true, kind: 'coworker', memory_tags: ['規格'] },
        } },
      };
      const { context, page, calls, errors } = await fixture(browser, { config: allowedConfig, memoryTags: ['B 專案', '規格', '習慣'] });
      await page.locator('[data-tool="settings"]').click();
      const rows = page.locator('#allowed-rows .item-row');
      const row = id => rows.filter({ has: page.locator('.allowed-summary-chat-id', { hasText: id }) });
      assert.equal(await row('-456').locator('.allowed-summary-kind').textContent(), '信任');
      assert.equal(await row('-300').locator('.allowed-summary-kind').textContent(), '同事群組');
      assert.deepEqual(await row('-300').locator('.allowed-summary-tags span').allTextContents(), ['規格']);
      assert.equal(await page.evaluate(() => settingsDirty()), false, 'loading is no change');

      const group = row('-300');
      await group.locator('.edit-row').click();
      assert.equal(await group.getByRole('radio', { name: '同事群組' }).getAttribute('aria-checked'), 'true');
      assert.match(await group.locator('.allowed-editor').innerText(), /同事群組一律要 @Bot 才回答/);
      assert.equal(await group.locator('[data-f=mention]').isVisible(), false);
      await group.locator('.allowed-tags button').first().waitFor();
      const chips = () => group.locator('.allowed-tags button').evaluateAll(nodes => nodes.map(node => [node.textContent, node.getAttribute('aria-pressed'), node.disabled]));
      assert.deepEqual(await chips(), [['B 專案', 'false', false], ['規格', 'true', false], ['習慣', 'false', true]]);
      await group.getByRole('button', { name: 'B 專案', exact: true }).click();
      assert.equal(await page.evaluate(() => settingsDirty()), true);

      const home = row('-456');
      await home.locator('.edit-row').click();
      assert.equal(await home.locator('.allowed-tags').isVisible(), false, 'a trusted chat has no tags');
      await page.locator('#save-only').click();
      await page.waitForFunction(() => document.getElementById('settings-change-count').textContent.startsWith('已儲存的變更尚未套用'));
      let saved = calls.filter(call => call.path === '/settings/api/config').at(-1).body.chat.allowed;
      assert.deepEqual(saved['-300'], { user_ids: [5], require_mention: true, label: 'B 專案群', kind: 'coworker', memory_tags: ['規格', 'B 專案'] });
      assert.deepEqual(saved['-456'], { user_ids: [123], require_mention: false, label: '主場群組', kind: 'trusted' });

      await group.getByRole('radio', { name: '信任聊天' }).click();
      assert.equal(await group.locator('[data-f=mention]').isVisible(), true);
      await page.locator('#save-only').click();
      await page.waitForFunction(() => settingsChanges().length === 0);
      saved = calls.filter(call => call.path === '/settings/api/config').at(-1).body.chat.allowed;
      assert.deepEqual(saved['-300'], { user_ids: [5], require_mention: true, label: 'B 專案群', kind: 'trusted' });
      assert.deepEqual(errors, []);
      await context.close();
    });

    // externalPage opens the external AI connections page over fake client APIs; gateway is the stored settings block.
    const externalPage = async ({ gateway, clients = [], status = () => ({}) }) => {
      const state = { clients };
      const stored = { ...config, mcp_gateway: gateway };
      const fx = await fixture(browser, {
        config: stored,
        status: () => ({ ok: true, mode: 'running', startup_complete: true, version: 'review fixture', uptime_seconds: 60, settings_pending_apply: false, mcp_gateway: status() }),
        write: route => {
          const url = new URL(route.request().url());
          const body = url.pathname.startsWith('/settings/api/mcp-clients') && route.request().method() === 'POST'
            ? { ok: true, id: 9, token: 'telebrain-ext-' + 'f1'.repeat(32) }
            : { ok: true };
          return route.fulfill({ json: body });
        },
      });
      // the test origin is not a secure context, which the console on 127.0.0.1 is: the clipboard is stood in for
      await fx.context.addInitScript(() => Object.defineProperty(navigator, 'clipboard', { value: { writeText: async text => { window.__copied = text; } } }));      await fx.context.route('http://telebrain.test/settings/api/mcp-clients**', route => route.request().method() === 'GET'
        ? route.fulfill({ json: { ok: true, clients: state.clients, available_tools: [], lockdown_at: state.lockdownAt || null } })
        : route.fallback());
      await fx.page.goto('http://telebrain.test/?view=settings&section=external-ai');
      await fx.page.waitForFunction(() => savedBaseline !== null);
      await fx.page.locator('[data-section-panel="external-ai"]').waitFor();
      return { ...fx, state };
    };
    const clientCalls = calls => calls.filter(call => call.path.startsWith('/settings/api/mcp-clients')).map(call => [call.method, call.path, call.body]);
    const gatewayReady = { enabled: true, port: 8768, allowed_hosts: ['box.tail1.ts.net'] };
    const allTools = ['datetime_now', 'memory_get', 'memory_list', 'memory_search', 'mytodo_add', 'mytodo_completed', 'mytodo_get', 'mytodo_list'];

    // spectra-scenario: external-mcp-gateway / Invalid gateway settings are rejected
    // spectra-scenario: external-mcp-gateway / Setup checklist saves the host
    await check('external AI page: the setup checklist saves the pasted host and turns the entrance on', async () => {
      const { context, page, calls, errors } = await externalPage({ gateway: { enabled: false, port: 8768, allowed_hosts: [] } });
      assert.equal(await page.locator('#external-setup').isVisible(), true);
      assert.equal(await page.locator('.external-status').isVisible(), false);
      assert.equal(await page.locator('#external-command').innerText(), 'tailscale funnel --bg 8768');
      await page.screenshot({ path: path.join(output, 'external-ai-setup.png') });
      assert.equal(await page.locator('#external-empty').isVisible(), true);
      assert.equal(await page.locator('.external-connect:visible').count(), 1);
      const titleButton = page.locator('.external-title .external-connect');
      assert.deepEqual(await titleButton.evaluate(node => [node.classList.contains('btn-icon'), node.textContent.trim(), node.getAttribute('aria-label'), node.dataset.tip, node.dataset.tipAlign, node.querySelector('use').getAttribute('href')]),
        [true, '', '連接一個 AI', '連接一個 AI', 'end', '#i-plus']);
      assert.equal((await page.locator('#external-empty .external-connect').innerText()).trim(), '連接一個 AI', 'the empty state keeps its labelled button');

      await page.locator('#external-setup-url').fill('not a url');
      await page.locator('#external-setup-done').click();
      assert.match(await page.locator('#external-setup-error').innerText(), /看不出網址/);
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), false);

      await page.locator('#external-setup-url').fill('https://box.tail1.ts.net/ (Funnel on)');
      await page.locator('#external-setup-done').click();
      await page.locator('#cancel-settings-apply').click();
      assert.equal(await page.evaluate(() => settingsDirty()), false, 'declining leaves nothing changed');

      await page.locator('#external-setup-done').click();
      assert.match(await page.locator('#settings-apply-groups').innerText(), /外部 AI 連線/);
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('external-setup').hidden);
      assert.deepEqual(calls.filter(call => call.path === '/settings/api/config').at(-1).body.mcp_gateway, { enabled: true, port: 8768, allowed_hosts: ['box.tail1.ts.net'] });
      assert(calls.some(call => call.path === '/settings/api/apply'));
      assert.equal(await page.locator('#external-url').innerText(), 'https://box.tail1.ts.net/mcp');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: external-mcp-gateway / Choices map to tools
    await check('external AI page: the three steps create a client with the chosen tools and show the key once', async () => {
      const { context, page, calls, errors } = await externalPage({ gateway: gatewayReady, status: () => ({ enabled: true, running: true, address: '127.0.0.1:8768', error: '' }) });
      await page.locator('#external-empty .external-connect').click();
      await page.locator('.external-tile', { hasText: 'Muse' }).click();
      await page.getByRole('button', { name: '下一步' }).click();
      assert.equal(await page.locator('#external-dialog-title').innerText(), 'Muse 可以看到什麼？');
      assert.equal(await page.locator('#external-can-memory').isChecked(), true);
      assert.equal(await page.locator('#external-can-todos').isChecked(), true);
      assert.equal(await page.locator('#external-can-add').isChecked(), false);
      assert.match(await page.locator('#external-dialog').innerText(), /只能看，不能改或刪；從收件匣轉來的待辦，內文也會一起給。/);
      assert.doesNotMatch(await page.locator('#external-dialog').innerText(), /標籤/);      await page.screenshot({ path: path.join(output, 'external-ai-step2.png') });

      await page.getByRole('button', { name: '產生鑰匙' }).click();

      await page.locator('#external-key').waitFor();
      const [method, target, body] = clientCalls(calls)[0];
      assert.deepEqual([method, target, body.name, Object.keys(body).sort()], ['POST', '/settings/api/mcp-clients', 'Muse', ['name', 'tools']]);
      assert.deepEqual([...body.tools].sort(), allTools.filter(tool => tool !== 'mytodo_add'));
      const key = 'telebrain-ext-' + 'f1'.repeat(32);
      assert.equal(await page.locator('#external-key').innerText(), key);
      assert.equal(await page.locator('#external-key-url').innerText(), 'https://box.tail1.ts.net/mcp');
      assert.match(await page.locator('#external-dialog').innerText(), /不要貼在對話裡/);
      await page.getByRole('button', { name: '複製鑰匙' }).click();
      await page.getByRole('button', { name: '已複製' }).waitFor();
      assert.equal(await page.evaluate(() => window.__copied), key);
      await page.screenshot({ path: path.join(output, 'external-ai-step3.png') });
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#external-dialog').isVisible(), true, 'the key is not lost by Escape');
      await page.getByRole('button', { name: '完成' }).click();
      assert.equal(await page.locator('#external-dialog').isVisible(), false);
      assert.equal(await page.evaluate(value => document.documentElement.outerHTML.includes(value), key), false, 'the key leaves the page');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: external-mcp-gateway / Token is shown once
    await check('external AI page: cards tell what each AI can see, and pause, edit, rotate and remove it', async () => {
      const used = new Date(Date.now() - 10 * 60000).toISOString();
      const clients = [
        { id: 1, name: 'Claude', enabled: true, tools: allTools, token_hint: 'a1b2c3', created_at: used, last_used_at: used },
        { id: 2, name: '家裡的助手', enabled: false, tools: ['datetime_now', 'memory_list'], token_hint: 'd4e5f6', created_at: used, last_used_at: null },
      ];
      let gatewayState = { enabled: true, running: true, address: '127.0.0.1:8768', error: '' };
      const { context, page, calls, errors } = await externalPage({ gateway: gatewayReady, clients, status: () => gatewayState });
      await page.waitForFunction(() => document.getElementById('external-state-title').textContent === '外部 AI 可以連進來');
      const cards = page.locator('.external-ai-card');
      assert.equal(await cards.count(), 2);
      assert.deepEqual(await cards.nth(0).locator('.external-can li').allInnerTexts(), ['看得到你的記憶', '看得到你的待辦清單', '可以幫你新增待辦']);
      assert.equal(await cards.nth(0).locator('.external-when').innerText(), '10 分鐘前用過');
      assert.equal(await cards.nth(1).locator('.external-when').innerText(), '還沒用過');
      assert.equal(await cards.nth(1).locator('.external-pill').innerText(), '已暫停');
      assert.equal(await cards.nth(1).locator('.external-avatar').innerText(), '家');
      assert.doesNotMatch(await page.locator('[data-section-panel="external-ai"] .external-lead').innerText(), /token|MCP|port|host/i);
      await page.screenshot({ path: path.join(output, 'external-ai-page.png'), fullPage: true });

      await page.getByRole('switch', { name: '暫停 Claude' }).click();
      await page.waitForFunction(() => document.querySelectorAll('.external-ai-card').length === 2);
      assert.deepEqual(clientCalls(calls).at(-1), ['PATCH', '/settings/api/mcp-clients/1', { enabled: false }]);

      const more = () => cards.nth(0).getByRole('button', { name: '更多' });
      await more().click();
      await page.screenshot({ path: path.join(output, 'external-ai-menu.png') });
      await page.getByRole('button', { name: '修改它能看什麼' }).click();
      assert.equal(await page.locator('#external-progress').isVisible(), false);
      await page.locator('#external-can-add').uncheck();

      await page.getByRole('button', { name: '儲存', exact: true }).last().click();
      await page.waitForFunction(() => !document.getElementById('external-dialog').open);
      const [method, target, body] = clientCalls(calls).at(-1);
      assert.deepEqual([method, target, Object.keys(body)], ['PATCH', '/settings/api/mcp-clients/1', ['tools']]);
      assert.deepEqual([...body.tools].sort(), allTools.filter(tool => tool !== 'mytodo_add'));

      await more().click();
      await page.getByRole('button', { name: '換一把新鑰匙' }).click();
      await page.locator('#confirm-settings-apply').click();
      await page.locator('#external-key').waitFor();
      assert.deepEqual(clientCalls(calls).at(-1).slice(0, 2), ['POST', '/settings/api/mcp-clients/1/rotate']);
      await page.getByRole('button', { name: '完成' }).click();

      await more().click();
      await page.getByRole('button', { name: '移除這個 AI' }).click();
      assert.match(await page.locator('#settings-apply-description').innerText(), /使用紀錄也會一併刪除/);
      await page.locator('#cancel-settings-apply').click();
      assert.equal(clientCalls(calls).some(call => call[0] === 'DELETE'), false);
      await more().click();
      await page.getByRole('button', { name: '移除這個 AI' }).click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('external-error').hidden);
      await expectCall(() => clientCalls(calls).some(call => call[0] === 'DELETE' && call[1] === '/settings/api/mcp-clients/1'));

      gatewayState = { enabled: true, running: false, address: '', error: 'listen tcp 127.0.0.1:8768: bind: address already in use' };
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#external-state-title').innerText(), '外部 AI 目前連不進來');
      assert.match(await page.locator('#external-state-note').innerText(), /啟動失敗：listen tcp/);

      await page.getByRole('switch', { name: '允許外部 AI 連線' }).click();
      await page.locator('#cancel-settings-apply').click();
      assert.equal(await page.getByRole('switch', { name: '允許外部 AI 連線' }).isChecked(), true);
      assert.equal(await page.evaluate(() => settingsDirty()), false);
      await page.locator('.external-advanced summary').click();
      assert.equal(await page.getByLabel('網址主機').inputValue(), 'box.tail1.ts.net');
      await page.setViewportSize({ width: 390, height: 844 });
      await settleLayout(page);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'the page overflows horizontally at 390');
      await page.screenshot({ path: path.join(output, 'external-ai-390.png'), fullPage: true });
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: external-mcp-gateway / Rotating Muse's key
    await check('external AI page: rotating a key gives the steps of that AI, and a new host is warned', async () => {
      const client = (id, name) => ({ id, name, enabled: true, tools: ['datetime_now'], token_hint: 'a1b2c3', created_at: new Date().toISOString(), last_used_at: null });
      const { context, page, errors } = await externalPage({ gateway: gatewayReady, clients: [client(1, 'muse'), client(2, 'Claude'), client(3, '家裡的助手')] });
      const rotate = async index => {
        await page.locator('.external-ai-card').nth(index).getByRole('button', { name: '更多' }).click();
        await page.getByRole('button', { name: '換一把新鑰匙' }).click();
        await page.locator('#confirm-settings-apply').click();
        await page.locator('#external-key').waitFor();
        const text = await page.locator('#external-dialog').innerText();
        const shown = { text, key: await page.locator('#external-key').innerText(), address: await page.locator('#external-key-url').count() };
        await page.getByRole('button', { name: '完成' }).click();
        return shown;
      };

      const muse = await rotate(0);
      assert.match(muse.text, /找到原本這條連線，選「重新連接」/);
      assert.match(muse.text, /網址不用改/);
      assert.deepEqual([muse.key, muse.address], ['telebrain-ext-' + 'f1'.repeat(32), 0]);
      const claude = await rotate(1);
      assert.match(claude.text, /刪掉這條連線/);
      assert.match(claude.text, /網址不變/);
      assert.equal(claude.address, 1);
      const other = await rotate(2);
      assert.match(other.text, /連線設定把鑰匙換成新的/);
      assert.equal(other.address, 0);

      await page.locator('.external-advanced summary').click();
      const warning = page.locator('#external-host-warning');
      assert.equal(await warning.isVisible(), false);
      await page.getByLabel('網址主機').fill('box.tail1.ts.net\nsecond.ts.net');
      assert.equal(await warning.isVisible(), false, 'the address in use stays');
      await page.getByLabel('網址主機').fill('new.tail1.ts.net');
      assert.match(await warning.innerText(), /已連接的 AI 都要重新設定連線.*Muse 要建一條新連線/s);
      await page.getByLabel('網址主機').fill('box.tail1.ts.net');
      assert.equal(await warning.isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: external-ai-lockdown / Hint is visible
    await check('external AI page: the lockdown banner restores or dismisses, and the command is explained', async () => {
      const paused = '2026-12-13T02:05:00Z';
      const locked = [
        { id: 1, name: 'Claude', enabled: false, tools: ['datetime_now'], token_hint: 'a1b2c3', created_at: paused, last_used_at: null, lockdown_at: paused },
        { id: 2, name: 'muse', enabled: false, tools: ['datetime_now'], token_hint: 'd4e5f6', created_at: paused, last_used_at: null, lockdown_at: null },
      ];
      const { context, page, calls, state, errors } = await externalPage({ gateway: gatewayReady });
      const banner = page.locator('#external-lockdown');
      assert.equal(await page.locator('#external-lockdown-hint').innerText(), '緊急時在 Telegram 傳 /lockdown，所有外部 AI 立刻暫停。');
      assert.equal(await banner.isVisible(), false);

      state.clients = locked;
      state.lockdownAt = paused;
      await page.evaluate(() => loadExternalClients());
      assert.equal(await page.locator('#external-lockdown-text').innerText(), '已用 /lockdown 緊急暫停（最近一次 2026-12-13 10:05）');
      assert.deepEqual(await page.locator('.external-pill').allInnerTexts(), ['緊急暫停', '已暫停']);
      await page.screenshot({ path: path.join(output, 'external-ai-lockdown.png'), fullPage: true });

      state.clients = [{ ...locked[0], enabled: true, lockdown_at: null }, locked[1]];
      state.lockdownAt = null;
      await page.getByRole('button', { name: '恢復剛才暫停的 AI' }).click();
      await banner.waitFor({ state: 'hidden' });
      assert.deepEqual(clientCalls(calls).at(-1).slice(0, 2), ['POST', '/settings/api/mcp-clients/lockdown/restore']);

      state.lockdownAt = paused;
      await page.evaluate(() => loadExternalClients());
      state.lockdownAt = null;
      await page.getByRole('button', { name: '知道了' }).click();
      await banner.waitFor({ state: 'hidden' });
      assert.deepEqual(clientCalls(calls).at(-1).slice(0, 2), ['POST', '/settings/api/mcp-clients/lockdown/dismiss']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: coworker-bot / Feature off ignores the group
    await check('coworker bot: the experimental switch is off by default and saved with the settings', async () => {
      const { context, page, calls } = await fixture(browser, { config });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="features"]').click();
      const toggle = page.locator('[id="f-features.coworker_bot"]');
      assert.equal(await toggle.isChecked(), false);
      assert.match(await page.locator('[data-section-panel="features"]').innerText(), /同事群組 Bot（實驗性）/);
      await toggle.check();
      await page.locator('#save-only').click();
      await page.waitForFunction(() => document.getElementById('settings-change-count').textContent.startsWith('已儲存的變更尚未套用'));
      assert.equal(calls.filter(call => call.path === '/settings/api/config').at(-1).body.features.coworker_bot, true);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Add a watched group without a wizard
    // spectra-scenario: settings-web-ui / Ticked chat keeps its title as label
    // spectra-scenario: inbox-capture / Pick from recent dialogs
    await check('inbox watched chats are ticked in place, saved at once, and failures restore the ticks', async () => {
      const whitelistConfig = {
        ...config,
        inbox: {
          ...config.inbox,
          dm_whitelist: [{ chat_id: 111, label: '小美' }],
          group_whitelist: [{ chat_id: 222, label: '工作組' }],
        },
      };
      const recentDialogs = [
        { chat_id: 333, title: '讀書會', is_group: true },
        { chat_id: 444, title: '阿明', is_group: false },
        { chat_id: 111, title: '小美', is_group: false },
      ];
      const { context, page, calls } = await fixture(browser, { config: whitelistConfig, userClientConnected: true, recentDialogs });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="inbox"]').click();
      assert.equal(await page.locator('#tab-inbox-dm').getAttribute('aria-selected'), 'true');
      assert.equal(await page.locator('#settings-effect').textContent(), '立即生效');
      await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="444"]').waitFor();
      const rows = async slot => page.locator(slot + ' .inbox-watch-row').evaluateAll(nodes => nodes.map(n => [n.dataset.chatId, n.querySelector('.inbox-watch-name').textContent, n.querySelector('input').checked]));
      assert.deepEqual(await rows('#inbox-watch-dms'), [['111', '小美', true], ['444', '阿明', false]]);
      assert.deepEqual(await rows('#inbox-watch-groups'), [['222', '工作組', true], ['333', '讀書會', false]]);
      assert.equal(await page.locator('#inbox-watch-count').textContent(), '已勾選 1 個');
      await page.locator('#tab-inbox-group').click();

      // other fields that are still unsaved stay unsaved
      await page.evaluate(() => { setVal('f-inbox.raw_retention_days', 99); updateSettingsState(); });
      assert.equal(await page.evaluate(() => settingsChanges().join(',')), 'inbox.raw_retention_days');

      await page.locator('#inbox-watch-search').fill('讀書');
      assert.deepEqual(await page.locator('#inbox-watch-groups .inbox-watch-row').evaluateAll(nodes => nodes.map(n => n.dataset.chatId)), ['333']);
      await page.locator('#inbox-watch-groups .inbox-watch-row[data-chat-id="333"] input').check();
      await page.waitForFunction(() => document.getElementById('inbox-watch-count').textContent === '已勾選 2 個');
      assert.equal(await page.locator('#tab-inbox-group').innerText(), '群組 2', 'the tab label follows the tick');
      await page.waitForFunction(() => settingsChanges().length === 1);
      const saves = () => calls.filter(c => c.path === '/settings/api/setup/inbox');
      assert.deepEqual(saves().at(-1).body, { dm_whitelist: [{ chat_id: 111, label: '小美' }], group_whitelist: [{ chat_id: 222, label: '工作組' }, { chat_id: 333, label: '讀書會' }], advice_enabled: false });
      assert.equal(await page.evaluate(() => settingsChanges().join(',')), 'inbox.raw_retention_days', 'saving chats leaves the other unsaved edit alone');
      assert.equal(calls.filter(c => c.path === '/settings/api/config').length, 0, 'ticking does not go through the settings save');
      assert.equal(await page.locator('#tab-inbox-group').getAttribute('aria-selected'), 'true', 'the page stays on the groups');

      // the advice switch saves at once too
      await page.locator('#inbox-watch-search').fill('');
      await page.locator('#tab-inbox-digest').click();
      await page.locator('[id="f-inbox.advice_enabled"]').check();
      await page.waitForFunction(() => document.querySelector('[id="f-inbox.advice_enabled"]').checked);
      await page.waitForFunction(count => count === 2, saves().length);
      assert.equal(saves().at(-1).body.advice_enabled, true);

      // quick ticks end in one consistent state
      await context.route('**/settings/api/setup/inbox', async route => {
        calls.push({ path: '/settings/api/setup/inbox', method: 'PUT', body: route.request().postDataJSON() });
        await new Promise(resolve => setTimeout(resolve, 150));
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
      });
      const before = saves().length;
      await page.locator('#tab-inbox-dm').click();
      await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="444"] input').check();
      await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="111"] input').uncheck();
      await page.waitForFunction(count => count >= 2, saves().length - before).catch(() => {});
      await page.waitForTimeout(500);
      assert.deepEqual(saves().at(-1).body.dm_whitelist, [{ chat_id: 444, label: '阿明' }], 'the last request carries both ticks');
      assert(saves().length - before <= 2, 'quick ticks are queued, not sent one request each at the same time');

      // a refused save puts the ticks back
      await context.route('**/settings/api/setup/inbox', route => route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"資料庫忙碌"}' }));
      await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="111"] input').click();
      await page.locator('#inbox-watch-error').waitFor();
      assert.match(await page.locator('#inbox-watch-error').textContent(), /沒有儲存：資料庫忙碌/);
      assert.equal(await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="111"] input').isChecked(), false, 'the refused tick is undone');
      assert.equal(await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="444"] input').isChecked(), true);
      await context.close();
    });

    const searchWatchConfig = {
      ...config,
      inbox: { ...config.inbox, dm_whitelist: [{ chat_id: 111, label: '小美' }], group_whitelist: [{ chat_id: -100123, label: '客戶群' }] },
    };
    const searchRecentDialogs = [
      { chat_id: 333, title: '讀書會', is_group: true },
      { chat_id: 444, title: '阿明', is_group: false },
      { chat_id: 111, title: '小美', is_group: false },
    ];

    // 開啟收件匣的「群組」分頁；search 決定 search-dialogs 的回應，searches 記下送出的搜尋文字。
    async function openInboxWatchSearch(search) {
      const fx = await fixture(browser, { config: searchWatchConfig, userClientConnected: true, recentDialogs: searchRecentDialogs });
      fx.searches = [];
      await fx.context.route('**/settings/api/inbox/search-dialogs**', route => {
        const q = new URL(route.request().url()).searchParams.get('q');
        fx.searches.push(q);
        return search(route, q);
      });
      await fx.page.locator('[data-tool="settings"]').click();
      await fx.page.locator('[data-section="inbox"]').click();
      await fx.page.locator('#tab-inbox-group').click();
      await fx.page.locator('#inbox-watch-groups .inbox-watch-row[data-chat-id="333"]').waitFor();
      fx.saves = () => fx.calls.filter(call => call.path === '/settings/api/setup/inbox');
      return fx;
    }
    const foundOldGroup = (route, q) => route.fulfill({ json: { ok: true, connected: true, dialogs: q === '舊同事' ? [{ chat_id: -100555, title: '舊同事群', is_group: true }] : [] } });
    const foundNothing = route => route.fulfill({ json: { ok: true, connected: true, dialogs: [] } });
    const watchRows = (page, slot) => page.locator(slot + ' .inbox-watch-row').evaluateAll(nodes => nodes.map(n => [n.dataset.chatId, n.querySelector('.inbox-watch-name').textContent, n.querySelector('input').checked]));

    // spectra-scenario: inbox-capture / Watched chat outside the recent dialogs stays listed first
    await check('inbox watched chats come first, even when they are not among the recent dialogs', async () => {
      const { context, page } = await openInboxWatchSearch(foundNothing);
      assert.deepEqual(await watchRows(page, '#inbox-watch-groups'), [['-100123', '客戶群', true], ['333', '讀書會', false]]);
      assert.deepEqual(await watchRows(page, '#inbox-watch-dms'), [['111', '小美', true], ['444', '阿明', false]]);
      await context.close();
    });

    // spectra-scenario: inbox-capture / Search reaches beyond the recent dialogs
    await check('inbox search asks the account only when nothing listed matches, and a found group can be ticked', async () => {
      const fx = await openInboxWatchSearch(foundOldGroup);
      const { page } = fx;
      await page.locator('#inbox-watch-search').fill('讀書');
      await page.waitForTimeout(700);
      assert.deepEqual(fx.searches, [], 'a listed match needs no account search');

      await page.locator('#inbox-watch-search').fill('舊同事');
      await page.locator('#inbox-watch-groups .inbox-watch-row[data-chat-id="-100555"]').waitFor();
      assert.deepEqual(fx.searches, ['舊同事']);
      assert.equal(await page.locator('#inbox-watch-manual').isHidden(), true);
      await page.locator('#inbox-watch-groups .inbox-watch-row[data-chat-id="-100555"] input').check();
      await page.waitForFunction(() => document.getElementById('inbox-watch-count').textContent === '已勾選 2 個');
      assert.equal(await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="-100555"]').count(), 0, 'a found group is not a direct chat');
      await page.waitForFunction(count => count >= 1, fx.saves().length);
      assert.deepEqual(fx.saves().at(-1).body.group_whitelist, [{ chat_id: -100123, label: '客戶群' }, { chat_id: -100555, label: '舊同事群' }]);
      await fx.context.close();
    });

    await check('inbox search shows a searching hint, sends only the last of quick keystrokes and reports a failed search', async () => {
      let release;
      const gate = new Promise(resolve => { release = resolve; });
      const fx = await openInboxWatchSearch(async route => {
        await gate;
        return route.fulfill({ status: 502, json: { ok: false, error: 'Telegram 要求等待 30 秒後再試' } });
      });
      const { page } = fx;
      await page.locator('#inbox-watch-search').pressSequentially('zzq', { delay: 30 });
      await page.waitForFunction(() => document.getElementById('inbox-watch-search-status').textContent.includes('正在搜尋'));
      release();
      await page.waitForFunction(() => document.getElementById('inbox-watch-search-status').textContent.includes('搜尋帳號的對話失敗'));
      assert.deepEqual(fx.searches, ['zzq'], 'quick keystrokes send one request');
      assert.match(await page.locator('#inbox-watch-search-status').textContent(), /30 秒/);
      assert.equal(await page.locator('#inbox-manual-open').isVisible(), true, 'a failed search still lets the operator add by chat id');
      await fx.context.close();
    });

    // spectra-scenario: inbox-capture / Manual chat id when search finds nothing
    await check('inbox adds a chat by id when the search finds nothing, saved at once and restored when the save fails', async () => {
      const fx = await openInboxWatchSearch(foundNothing);
      const { page } = fx;
      await page.locator('#inbox-watch-search').fill('-100999');
      await page.locator('#inbox-manual-open').waitFor({ state: 'visible' });
      assert.deepEqual(fx.searches, ['-100999']);
      await page.locator('#inbox-manual-open').click();
      assert.equal(await page.locator('#inbox-manual-id').inputValue(), '-100999');
      assert.equal(await page.locator('input[name="inbox-manual-kind"][value="group"]').isChecked(), true, 'the kind is preset to the current tab');
      await page.locator('#inbox-manual-label').fill('新客戶群');
      await page.locator('#inbox-manual-add').click();
      await page.locator('#inbox-watch-groups .inbox-watch-row[data-chat-id="-100999"]').waitFor();
      await page.waitForFunction(count => count >= 1, fx.saves().length);
      assert.deepEqual(fx.saves().at(-1).body.group_whitelist, [{ chat_id: -100123, label: '客戶群' }, { chat_id: -100999, label: '新客戶群' }]);
      assert.deepEqual(await watchRows(page, '#inbox-watch-groups'), [['-100123', '客戶群', true], ['-100999', '新客戶群', true], ['333', '讀書會', false]]);
      assert.equal(await page.locator('#inbox-watch-search').inputValue(), '');
      assert.equal(await page.locator('#inbox-watch-manual').isHidden(), true);

      await fx.context.route('**/settings/api/setup/inbox', route => route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"資料庫忙碌"}' }));
      await page.locator('#inbox-watch-search').fill('555');
      await page.locator('#inbox-manual-open').waitFor({ state: 'visible' });
      await page.locator('#inbox-manual-open').click();
      await page.locator('#inbox-manual-add').click();
      await page.locator('#inbox-watch-error').waitFor();
      assert.match(await page.locator('#inbox-watch-error').textContent(), /沒有儲存：資料庫忙碌/);
      assert.equal(await page.locator('#inbox-watch-groups .inbox-watch-row[data-chat-id="555"]').count() + await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="555"]').count(), 0, 'the refused chat is taken back');
      await fx.context.close();
    });

    // spectra-scenario: settings-web-ui / Tabs list one kind each
    await check('inbox tabs list direct chats and groups apart, with counts, a shared search and a preset kind', async () => {
      const fx = await openInboxWatchSearch(foundNothing);
      const { page } = fx;
      const tabs = page.locator('[data-inbox-tab]');
      assert.deepEqual(await tabs.allInnerTexts(), ['私訊 1', '群組 1', '摘要與保留', '帳號連線']);
      assert.equal(await page.locator('#inbox-watch-dms').isVisible(), false, 'the group tab lists no direct chats');
      assert.equal(await page.locator('#inbox-watch-groups').isVisible(), true);

      await page.locator('#tab-inbox-dm').click();
      assert.equal(await page.locator('#inbox-watch-dms').isVisible(), true);
      assert.equal(await page.locator('#inbox-watch-groups').isVisible(), false, 'the direct chat tab lists no groups');
      assert.equal(await page.locator('.inbox-watch-toolbar').isVisible(), true);

      await page.locator('#inbox-watch-search').fill('沒有這個');
      await page.locator('#inbox-manual-open').waitFor({ state: 'visible' });
      await page.locator('#inbox-manual-open').click();
      const kind = () => page.locator('input[name="inbox-manual-kind"]:checked').inputValue();
      assert.equal(await kind(), 'dm', 'preset on the direct chat tab');
      await page.locator('#tab-inbox-group').click();
      assert.equal(await page.locator('#inbox-watch-search').inputValue(), '沒有這個', 'the search text is shared');
      assert.equal(await kind(), 'group', 'preset follows the tab');
      await fx.context.close();
    });

    // spectra-scenario: settings-web-ui / Advice switch on the digest tab
    await check('inbox advice switch sits on the digest tab, saves at once with the watched chats and reports a failed save', async () => {
      const fx = await openInboxWatchSearch(foundNothing);
      const { page } = fx;
      await page.locator('#tab-inbox-digest').click();
      const card = page.locator('[data-inbox-tab-panel="digest"] .settings-card').first();
      assert.match(await card.innerText(), /主動建議[\s\S]*立即生效/);
      const toggle = page.locator('[id="f-inbox.advice_enabled"]');
      await toggle.check();
      await page.waitForFunction(count => count >= 1, fx.saves().length);
      assert.deepEqual(fx.saves().at(-1).body, { dm_whitelist: [{ chat_id: 111, label: '小美' }], group_whitelist: [{ chat_id: -100123, label: '客戶群' }], advice_enabled: true });
      assert.equal(fx.calls.filter(call => call.path === '/settings/api/config').length, 0, 'no save and apply');
      await page.waitForFunction(() => !settingsDirty());

      await fx.context.route('**/settings/api/setup/inbox', route => route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"資料庫忙碌"}' }));
      await toggle.uncheck();
      await page.locator('#inbox-advice-error').waitFor({ state: 'visible' });
      assert.match(await page.locator('#inbox-advice-error').textContent(), /沒有儲存：資料庫忙碌/);
      assert.equal(await toggle.isChecked(), true, 'the refused change is undone');
      await fx.context.close();
    });
    // spectra-scenario: inbox-capture / Invalid chat id
    await check('inbox chat id form refuses what is not an integer, zero and a chat that is already watched', async () => {
      const fx = await openInboxWatchSearch(foundNothing);
      const { page } = fx;
      await page.locator('#inbox-watch-search').fill('沒有這個');
      await page.locator('#inbox-manual-open').waitFor({ state: 'visible' });
      await page.locator('#inbox-manual-open').click();
      const before = fx.saves().length;
      for (const [value, pattern] of [['abc', /整數/], ['12.5', /整數/], ['0', /整數/], ['111', /已經在監聽清單/]]) {
        await page.locator('#inbox-manual-id').fill(value);
        await page.locator('#inbox-manual-add').click();
        await page.locator('#inbox-manual-error').waitFor({ state: 'visible' });
        assert.match(await page.locator('#inbox-manual-error').textContent(), pattern, value);
      }
      await page.waitForTimeout(200);
      assert.equal(fx.saves().length, before, 'nothing is saved');
      assert.equal(await page.locator('#inbox-watch-count').textContent(), '已勾選 1 個');
      await page.locator('#inbox-manual-cancel').click();
      assert.equal(await page.locator('#inbox-manual-form').isHidden(), true);
      await fx.context.close();
    });

    await check('inbox dialogs are not fetched outside the inbox section and quick refreshes show no duplicates', async () => {
      let recentCallCount = 0;
      const { context, page } = await fixture(browser, { userClientConnected: true });
      await context.route('**/settings/api/inbox/recent-dialogs', async route => {
        recentCallCount++;
        await new Promise(r => setTimeout(r, 120));
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({ ok: true, connected: true, dialogs: [{ chat_id: 501, title: '對話一', is_group: false }, { chat_id: 502, title: '對話二', is_group: false }] }),
        });
      });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="inbox"]').click();
      await page.locator('#inbox-watch-refresh').click();
      await page.locator('#inbox-watch-refresh').click();
      await page.waitForTimeout(450);
      const ids = await page.locator('#inbox-watch-dms .inbox-watch-row').evaluateAll(nodes => nodes.map(n => n.dataset.chatId));
      assert.deepEqual(ids, ['501', '502']);
      const countBefore = recentCallCount;
      await page.locator('[data-section="brain"]').click();
      await page.waitForTimeout(150);
      assert.equal(recentCallCount, countBefore, 'recent dialogs are not fetched while another section is open');
      await context.close();
    });

    // spectra-scenario: home-thread-picker / Pick a detected topic
    // spectra-scenario: home-thread-picker / New topic appears while open
    // spectra-scenario: home-thread-picker / Clear the home topic
    await check('home topic picker lists detected topics, keeps the choice while it refreshes and only fills the field', async () => {
      const { context, page, calls, errors } = await fixture(browser, { config: { ...config, chat: { ...config.chat, home_thread_id: 7 } } });
      let threads = [{ thread_id: 99, name: '報價', last_seen_at: '2026-12-03T09:30:00+08:00' }, { thread_id: null, name: null, last_seen_at: null }, { thread_id: 42, name: null, last_seen_at: null }];
      let fetched = 0;
      await context.route('**/settings/api/chat/home-threads', route => { fetched++; return route.fulfill({ json: { ok: true, threads } }); });
      const dialog = page.getByRole('dialog', { name: '選擇主場話題' });
      const labels = () => dialog.locator('.home-topic-option').allInnerTexts();
      const chosen = () => dialog.locator('input[name="home-topic"]:checked').inputValue();
      const field = page.locator('[id="f-chat.home_thread_id"]');
      const pick = page.getByRole('button', { name: '選擇', exact: true });

      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="chat"]').click();
      await pick.click();
      await dialog.getByLabel('報價（99）').waitFor();
      assert.deepEqual(await labels(), ['不使用話題', '報價（99）', '話題 42', '話題 7'], 'the topic of the field is listed even when the API does not return it');
      assert.equal(await chosen(), '7', 'the topic of the field is selected');
      assert.match(await dialog.innerText(), /看不到想要的話題？到那個話題傳一則訊息（或 @bot），清單會自動出現。/);

      await dialog.getByLabel('報價（99）').check();
      threads = [{ thread_id: 120, name: '日報', last_seen_at: '2026-12-03T09:31:00+08:00' }, ...threads];
      await dialog.getByLabel('日報（120）').waitFor({ timeout: 6000 });
      assert.equal(await chosen(), '99', 'the refresh keeps the selection');
      await dialog.getByRole('button', { name: '使用' }).click();
      await dialog.waitFor({ state: 'hidden' });
      assert.equal(await field.inputValue(), '99');
      assert.equal(await page.evaluate(() => settingsChanges().join(',')), 'chat.home_thread_id', 'only the field changes');
      assert.equal(calls.filter(call => call.path === '/settings/api/config').length, 0, 'nothing is saved yet');
      const after = fetched;
      await page.waitForTimeout(2600);
      assert.equal(fetched, after, 'a closed dialog stops fetching');

      await pick.click();
      await dialog.getByLabel('不使用話題').check();
      await dialog.getByRole('button', { name: '取消' }).click();
      assert.equal(await field.inputValue(), '99', 'cancel changes nothing');
      await pick.click();
      await dialog.getByLabel('不使用話題').check();
      await page.keyboard.press('Escape');
      await dialog.waitFor({ state: 'hidden' });
      assert.equal(await field.inputValue(), '99', 'Escape changes nothing');
      assert.equal(await pick.evaluate(node => node === document.activeElement), true, 'focus returns to the button');

      await pick.click();
      await dialog.getByLabel('不使用話題').check();
      await dialog.getByRole('button', { name: '使用' }).click();
      assert.equal(await field.inputValue(), '');
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('inbox, settings and automation side lists use the grey list style of the context tool', async () => {
      const inbox = { ok: true, enabled: true, pending_count: 3, candidates: [{ id: 42, label: '候選42', expired: false }, { id: 43, label: '候選43', expired: false }], advice: [{ id: 10, summary: '建議10', expired: false }] };
      const { context, page } = await fixture(browser, { inbox, schedules: true });
      const nav = 'rgb(239, 239, 236)', hover = 'rgb(233, 233, 229)', surface = 'rgb(255, 255, 255)';
      const look = selector => page.locator(selector).first().evaluate(node => {
        const style = getComputedStyle(node), box = node.getBoundingClientRect(), list = node.closest('nav').getBoundingClientRect();
        return {
          background: style.backgroundColor, color: style.color, weight: style.fontWeight, radius: style.borderTopLeftRadius,
          leftLine: style.borderLeftStyle === 'none' ? 0 : parseFloat(style.borderLeftWidth),
          insetLeft: Math.round(box.left - list.left), insetRight: Math.round(list.right - box.right),
        };
      });
      const backgroundOf = selector => page.locator(selector).evaluate(node => getComputedStyle(node).backgroundColor);
      // 按鈕背景色有過場，等到位再斷言
      const becomes = (selector, value, message) => page.waitForFunction(([css, expected]) => getComputedStyle(document.querySelector(css)).backgroundColor === expected, [selector, value], { timeout: 3000 })
        .catch(async () => assert.equal(await page.locator(selector).first().evaluate(node => getComputedStyle(node).backgroundColor), value, message));
      const assertList = async (listSelector, selected, other) => {
        assert.equal(await backgroundOf(listSelector), nav, listSelector + ' background');
        await page.mouse.move(0, 0);
        await becomes(selected, surface, selected + ' is white');
        await becomes(other, 'rgba(0, 0, 0, 0)', other + ' is transparent');
        const chosen = await look(selected), plain = await look(other);
        assert.equal(chosen.background, surface, selected + ' is white');
        assert.equal(chosen.leftLine, 0, selected + ' has no left line');
        assert.equal(chosen.radius, '6px');
        assert.equal(chosen.weight, '600');
        assert.equal(chosen.color, 'rgb(24, 24, 27)');
        assert.equal(plain.background, 'rgba(0, 0, 0, 0)', other + ' is transparent');
        assert.equal(plain.leftLine, 0);
        for (const item of [chosen, plain]) assert.ok(item.insetLeft === 8 && item.insetRight >= 8 && item.insetRight <= 9, `${listSelector} inset ${item.insetLeft}/${item.insetRight}`);
        await page.locator(other).first().hover();
        await becomes(other, hover, other + ' hover');
        await page.locator(selected).first().hover();
        await page.waitForTimeout(250);
        assert.equal(await page.locator(selected).first().evaluate(node => getComputedStyle(node).backgroundColor), surface, 'hovering the selected item keeps it white');
      };

      for (const [width, height] of [[1874, 930], [390, 844]]) {
        await page.setViewportSize({ width, height });
        await page.goto('http://telebrain.test/?view=inbox');
        await page.locator('.inbox-item[aria-current="true"]').waitFor({ state: 'attached' });
        if (width > 640) {
          await assertList('#inbox-nav', '.inbox-item[aria-current="true"]', '.inbox-item[aria-current="false"]');
        } else {
          assert.equal(await backgroundOf('#inbox-nav'), nav, 'narrow inbox list');
        }
        await page.screenshot({ path: path.join(output, `side-list-inbox-${width}.png`) });

        await page.goto('http://telebrain.test/?view=settings&section=chat');
        await page.locator('#view-settings nav.side [data-section="chat"].active').waitFor({ state: 'attached' });
        if (width > 640) {
          await assertList('#view-settings nav.side', '#view-settings nav.side [data-section].active', '#view-settings nav.side [data-section="brain"]');
        } else {
          assert.equal(await backgroundOf('#view-settings nav.side'), nav, 'narrow settings list');
          await page.locator('#view-settings .drill-back').click();
          await page.locator('#view-settings nav.side').waitFor({ state: 'visible' });
          await becomes('#view-settings nav.side [data-section="chat"]', surface, 'narrow settings selected item');
        }
        await page.screenshot({ path: path.join(output, `side-list-settings-${width}.png`) });

        await page.goto('http://telebrain.test/?view=schedule');
        await page.locator('.schedule-item-btn[aria-current="true"]').first().waitFor({ state: 'attached' });
        if (width > 640) {
          await assertList('#automation-side', '#automation-side [data-automation].active', '#automation-side [data-automation="followups"]');
          assert.equal(await backgroundOf('#schedule-nav'), surface, 'the schedule list stays white');
          assert.equal(await backgroundOf('.schedule-item-btn[aria-current="true"]'), 'rgb(238, 242, 255)', 'its selected item keeps its style');
          assert.equal((await look('.schedule-item-btn[aria-current="true"]')).leftLine, 3);
        } else {
          assert.equal(await backgroundOf('#automation-side'), nav, 'narrow automation list');
        }
        await page.screenshot({ path: path.join(output, `side-list-automation-${width}.png`) });
      }

      await page.setViewportSize({ width: 1874, height: 930 });
      await page.goto('http://telebrain.test/?view=data');
      await page.locator('#context-nav').waitFor();
      assert.equal(await backgroundOf('#context-nav'), nav, 'the context list is unchanged');
      await page.screenshot({ path: path.join(output, 'side-list-context-1874.png') });
      await context.close();
    });
    await check('inbox heading shows whether the account is connected, only in the inbox section', async () => {
      const { context, page, errors } = await fixture(browser, { userClientConnected: true });
      const badge = page.locator('#inbox-heading-account');
      const shown = async () => ({ visible: await badge.isVisible(), text: await badge.textContent(), state: await badge.getAttribute('data-account') });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="inbox"]').click();
      await badge.waitFor({ state: 'visible' });
      assert.deepEqual(await shown(), { visible: true, text: '帳號已連線', state: 'connected' });

      await page.locator('[data-section="brain"]').click();
      assert.equal(await badge.isVisible(), false, 'another section does not show it');
      await page.evaluate(() => refreshUserClientStatus());
      assert.equal(await badge.isVisible(), false, 'a status read keeps it hidden outside the inbox');
      await page.locator('[data-section="inbox"]').click();
      await badge.waitFor({ state: 'visible' });

      let status = { ok: true, connected: false, user_client_configured: false, credentials_stored: true };
      await context.route('**/settings/api/user-client/status', route => route.fulfill({ json: status }));
      await page.evaluate(() => refreshUserClientStatus());
      assert.deepEqual(await shown(), { visible: true, text: '帳號已斷線', state: 'lost' });
      status = { ok: true, connected: false, user_client_configured: false, credentials_stored: false };
      await page.evaluate(() => refreshUserClientStatus());
      assert.deepEqual(await shown(), { visible: true, text: '尚未連接帳號', state: 'none' });
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: settings-web-ui / Re-login after the session expired
    // spectra-scenario: settings-web-ui / Chat picker requires a connected account
    await check('inbox account tab shows connected, disconnected with stored credentials, or not connected', async () => {
      const { context, page } = await fixture(browser, { userClientConnected: false, userClientConfigured: false });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="inbox"]').click();
      await page.locator('#tab-inbox-dm').waitFor();
      assert.equal(await page.locator('#inbox-watch-offline').isVisible(), true, 'direct chats ask for a connection first');
      await page.locator('#tab-inbox-group').click();
      assert.equal(await page.locator('#inbox-watch-to-account').isVisible(), true, 'groups ask for a connection too');
      assert.equal(await page.locator('#inbox-watch-groups').isVisible(), false);
      await page.locator('#inbox-watch-to-account').click();
      assert.equal(await page.locator('#user-client-account-value').textContent(), '尚未連接個人帳號');
      assert.equal(await page.locator('#user-client-account-btn').textContent(), '連接帳號');
      assert.equal(await page.locator('#inbox-change-key').isHidden(), true);
      assert.equal(await page.locator('#inbox-disconnected-note').isHidden(), true);
      assert.equal(await page.locator('#inbox-connect-overlay').isHidden(), true);

      await context.route('**/settings/api/user-client/status', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, connected: false, user_client_configured: false, credentials_stored: true }),
      }));
      await page.evaluate(() => refreshUserClientStatus());
      assert.equal(await page.locator('#user-client-account-value').textContent(), '個人帳號已斷線，收件匣暫停收訊');
      assert.equal(await page.locator('#user-client-account-btn').textContent(), '重新登入');
      assert.equal(await page.locator('#inbox-disconnected-note').isVisible(), true, 'the section says the account is disconnected');
      assert.equal(await page.locator('#inbox-disconnected-relogin').isVisible(), true);
      assert.equal(await page.locator('#inbox-change-key').isVisible(), true);

      await context.route('**/settings/api/user-client/status', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, connected: true, user_client_configured: true, credentials_stored: true, receive_active: true }),
      }));
      await page.evaluate(() => refreshUserClientStatus());
      assert.equal(await page.locator('#user-client-account-value').textContent(), '已連線');
      assert.equal(await page.locator('#user-client-account-btn').textContent(), '重新登入');
      assert.equal(await page.locator('#inbox-disconnected-note').isHidden(), true);
      await context.close();
    });
    // spectra-scenario: settings-web-ui / Search by skill
    // spectra-scenario: settings-web-ui / Disable instead of delete
    await check('agent list supports search, expand, disable, delete alternative, add, and session effect', async () => {
      const { context, page, calls } = await fixture(browser, {
        config: {
          ...config,
          agents: {
            '審查': { provider_id: 1, model: 'claude-3-7-sonnet', effort: 'high', enabled: true, good_at: 'code review' },
            '翻譯': { provider_id: 4, model: null, effort: null, enabled: true, good_at: '中英翻譯' },
          }
        }
      });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="agents"]').click();

      // 1. Effect notice
      assert.equal(await page.locator('#settings-effect').textContent(), '重啟後生效');
      assert.equal(await page.locator('#settings-effect-note').textContent(), '套用後，下次開啟工作階段才用新設定');

      // 2. Search by skill
      const search = page.locator('#agent-search');
      await search.fill('review');
      const items = page.locator('#agent-list .agent-list-item');
      const shown = page.locator('#agent-rows .agent-item-row:not([hidden])');
      assert(await items.filter({ hasText: '審查' }).isVisible());
      assert(!await items.filter({ hasText: '翻譯' }).isVisible());
      await search.fill('');
      assert(await items.filter({ hasText: '翻譯' }).isVisible());

      // 3. Select an agent
      assert.equal(await items.filter({ hasText: '審查' }).getAttribute('aria-current'), 'true');
      await items.filter({ hasText: '翻譯' }).click();
      assert.equal(await shown.locator('.agent-name').textContent(), '翻譯');
      await items.filter({ hasText: '審查' }).click();
      assert.equal(await shown.locator('.agent-name').textContent(), '審查');

      // 4. Disable agent
      const toggleBtn = shown.locator('.agent-toggle-btn');
      const dot = items.filter({ hasText: '審查' }).locator('.agent-dot');
      assert.equal(await toggleBtn.getAttribute('aria-label'), '停用');
      await toggleBtn.click();
      assert.equal(await toggleBtn.getAttribute('aria-label'), '啟用');
      assert.equal(await dot.getAttribute('data-enabled'), 'false');
      assert.match(await page.locator('#settings-change-count').textContent(), /^有 1 項變更尚未套用/);

      // Re-enable
      await toggleBtn.click();
      assert.equal(await toggleBtn.getAttribute('aria-label'), '停用');
      assert.equal(await dot.getAttribute('data-enabled'), 'true');
      assert(await page.locator('#settings-save-bar').isHidden());
      // 5. Delete dialog, cancel and alternative
      await items.filter({ hasText: '翻譯' }).click();
      const translateRow = shown;
      const deleteBtn = translateRow.locator('.agent-delete-btn');
      await deleteBtn.click();

      const overlay = page.locator('#settings-apply-overlay');
      assert(await overlay.isVisible());
      assert.equal(await page.locator('#settings-apply-title').textContent(), '刪除 agent「翻譯」？');

      // Cancel delete
      await page.locator('#cancel-settings-apply').click();
      assert(!await overlay.isVisible());
      assert(await translateRow.isVisible());
      assert(await page.locator('#settings-save-bar').isHidden());

      // Delete with alternative "改為停用"
      await deleteBtn.click();
      assert(await overlay.isVisible());
      await page.locator('#alternative-settings-apply').click();
      assert(!await overlay.isVisible());
      assert(await translateRow.isVisible());
      assert.equal(await translateRow.locator('.agent-toggle-btn').getAttribute('aria-label'), '啟用');
      assert.match(await page.locator('#settings-change-count').textContent(), /^有 1 項變更尚未套用/);

      // 6. Add new agent
      await page.locator('#add-agent').click();
      const firstRow = page.locator('#agent-rows .item-row').first();
      assert(await firstRow.locator('[data-f="name"]').evaluate(e => e === document.activeElement), 'the new agent takes the focus');
      await firstRow.locator('[data-f="name"]').fill('助手');
      await firstRow.locator('[data-f="good_at"]').fill('整理筆記');

      // Save
      await saveAndApply(page);
      const lastCall = lastConfigCall(calls).body;
      assert.equal(lastCall.agents['助手'].good_at, '整理筆記');
      assert.equal(lastCall.agents['助手'].enabled, true);
      assert.equal(lastCall.agents['翻譯'].enabled, false);

      await context.close();
    });

    await check('keyboard delete agent confirms and restores focus without dropping to body', async () => {
      const { context, page } = await fixture(browser, {
        config: {
          ...config,
          agents: {
            '翻譯': { provider_id: 4, model: null, effort: null, enabled: true, good_at: '中英翻譯' },
          }
        }
      });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="agents"]').click();

      const translateRow = page.locator('#agent-rows .item-row', { hasText: '翻譯' });
      const deleteBtn = translateRow.locator('.agent-delete-btn');

      // 1. Esc test: focus returns to deleteBtn
      await deleteBtn.focus();
      await page.keyboard.press('Enter');
      const overlay = page.locator('#settings-apply-overlay');
      assert(await overlay.isVisible());
      await page.keyboard.press('Escape');
      assert(!await overlay.isVisible());
      assert(await deleteBtn.evaluate(e => e === document.activeElement), 'Esc restores focus to trigger');

      // 2. Alternative "改為停用" test: focus returns to deleteBtn
      await deleteBtn.focus();
      await page.keyboard.press('Enter');
      assert(await overlay.isVisible());
      await page.locator('#alternative-settings-apply').click();
      assert(!await overlay.isVisible());
      assert(await deleteBtn.evaluate(e => e === document.activeElement), 'alternative restores focus to trigger');

      // 3. Confirm delete test: row is removed, focus does NOT drop to body
      await deleteBtn.focus();
      await page.keyboard.press('Enter');
      assert(await overlay.isVisible());
      const confirmBtn = page.locator('#confirm-settings-apply');
      await confirmBtn.focus();
      await page.keyboard.press('Enter');
      assert(!await overlay.isVisible());
      assert.equal(await page.locator('#agent-rows .item-row', { hasText: '翻譯' }).count(), 0);
      const activeTag = await page.evaluate(() => document.activeElement ? document.activeElement.tagName.toLowerCase() : null);
      assert.notEqual(activeTag, 'body', 'focus should not drop to body after deleting row');

      await context.close();
    });

    // spectra-scenario: agent-home / Open a skill in the drawer
    // spectra-scenario: agent-home / Edit memory from the console
    // spectra-scenario: agent-home / Project skill listed
    // spectra-scenario: agent-home / Git home without ignore
    await check('agent home: list, five sections, and the drawer for a skill and the memory', async () => {
      const { context, page, state, item, detail, drawer, errors } = await openAgentHomes(browser);
      assert.equal(await item('crm-devops').getAttribute('aria-current'), 'true');
      assert.equal(await item('crm-devops').locator('.agent-badge').innerText(), '助理使用中');
      assert.equal(await item('test').locator('.agent-badge').isVisible(), false);
      assert.equal(await item('test').locator('.agent-list-sub').innerText(), '已停用');
      assert.deepEqual(await detail.locator('.agent-card h4').evaluateAll(nodes => nodes.map(node => node.firstChild.textContent)), ['身分', '模型', '工作環境', '記憶', 'Skill']);
      await detail.locator('.agent-pick[data-skill="claude/crm-update"]').waitFor();
      await detail.locator('.agent-memory .agent-pick').waitFor();
      assert.equal(await detail.locator('.agent-sub').innerText(), 'CRM 部署 · 編號 7');
      assert.equal(await detail.locator('[data-show="model"]').innerText(), 'sonnet · medium');
      assert.equal(await detail.locator('[data-show="home_dir"]').innerText(), 'E:\\data\\agents\\7');
      assert.match(await detail.locator('.agent-gitignore').innerText(), /建議在 \.gitignore 加上 \.brain\//);
      assert.equal(await detail.locator('.agent-memory .agent-pick span').innerText(), '部署；先在 STG 驗證；每週三有 #PROD 提醒');
      assert.equal(await drawer.isVisible(), false);
      assert(await page.locator('#settings-save-bar').isHidden(), 'loading the details changes nothing');
      await page.screenshot({ path: path.join(output, 'agent-home-1440.png'), fullPage: true });

      await detail.locator('.agent-pick[data-skill="claude/crm-update"]').click();
      await page.waitForFunction(() => !document.getElementById('agent-drawer-body').disabled);
      assert.equal(await page.locator('#agent-drawer-title').innerText(), 'crm-update');
      assert.equal(await page.locator('#agent-drawer-path').innerText(), 'E:\\data\\agents\\7\\.claude\\skills\\crm-update\\SKILL.md');
      assert.equal(await page.locator('#agent-skill-name').inputValue(), 'crm-update');
      assert.equal(await page.locator('#agent-skill-description').inputValue(), '更新 CRM');
      assert.equal(await page.locator('#agent-drawer-body').inputValue(), '# 流程\n1. 讀變更單\n');
      assert.equal(await page.locator('#agent-drawer-save').isDisabled(), true);
      assert.equal(await page.locator('#agent-drawer-dirty').isVisible(), false);
      await page.screenshot({ path: path.join(output, 'agent-drawer-1440.png') });
      await page.keyboard.press('Escape');
      assert.equal(await drawer.isVisible(), false);
      await page.waitForFunction(() => document.activeElement?.dataset.skill === 'claude/crm-update');

      await detail.locator('.agent-memory .agent-pick').click();
      await page.waitForFunction(() => !document.getElementById('agent-drawer-body').disabled);
      assert.equal(await page.locator('#agent-drawer-fields').isVisible(), false);
      assert.equal(await page.locator('#agent-skill-delete').isVisible(), false);
      assert.equal(await page.locator('#agent-drawer-path').innerText(), 'E:\\data\\agents\\7\\.brain\\MEMORY.md');
      await page.locator('#agent-drawer-body').fill('喜歡簡短的回覆');
      assert.equal(await page.locator('#agent-drawer-dirty').isVisible(), true);
      assert.equal(await page.locator('#agent-drawer-size').innerText(), '21 B');
      await page.locator('#agent-drawer-save').click();
      await page.locator('#agent-drawer-status', { hasText: '已儲存' }).waitFor();
      assert.equal(await page.locator('#agent-drawer-dirty').isVisible(), false);
      assert.deepEqual(state.writes, [{ method: 'PUT', path: '/settings/api/agents/7/memory', body: { content: '喜歡簡短的回覆' } }]);
      await page.locator('#agent-drawer-close').click();
      await detail.locator('.agent-memory .agent-pick span', { hasText: '喜歡簡短的回覆' }).waitFor();
      assert(await page.locator('#settings-save-bar').isHidden(), 'the memory is not part of the settings');

      await page.setViewportSize({ width: 390, height: 844 });
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'agent page overflows at 390');
      await page.screenshot({ path: path.join(output, 'agent-home-390.png'), fullPage: true });
      await page.setViewportSize({ width: 1440, height: 1000 });

      await item('test').click();
      await detail.locator('.agent-skill-list .agent-empty', { hasText: '家裡沒有 skill' }).waitFor();
      assert.equal(await detail.locator('.agent-gitignore').isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: agent-home / Unsaved changes on close
    await check('agent home: closing the drawer with unsaved changes asks first', async () => {
      const { context, page, state, detail, drawer } = await openAgentHomes(browser);
      await detail.locator('.agent-memory .agent-pick').click();
      await page.waitForFunction(() => !document.getElementById('agent-drawer-body').disabled);
      const body = page.locator('#agent-drawer-body');
      await body.fill('改到一半');
      await page.locator('#agent-drawer-close').click();
      assert.equal(await page.locator('#settings-apply-title').innerText(), '放棄未儲存的變更？');
      await page.locator('#cancel-settings-apply').click();
      assert.equal(await drawer.isVisible(), true);
      assert.equal(await body.inputValue(), '改到一半');
      assert.equal(await page.evaluate(() => document.querySelector('.shell').inert), true, 'the page stays blocked behind the drawer');
      await page.locator('#agent-drawer-revert').click();
      assert.equal(await body.inputValue(), state.memory);
      assert.equal(await page.locator('#agent-drawer-dirty').isVisible(), false);
      await body.fill('又改了');
      await body.press('Escape');
      await page.locator('#confirm-settings-apply').click();
      assert.equal(await drawer.isVisible(), false);
      assert.equal(await page.evaluate(() => document.querySelector('.shell').inert), false);
      assert.deepEqual(state.writes, []);
      await context.close();
    });

    // spectra-scenario: agent-home / Create a skill
    // spectra-scenario: agent-home / Delete a skill
    await check('agent home: add a skill, see why a save is refused, and delete after confirming', async () => {
      const { context, page, state, detail, drawer } = await openAgentHomes(browser);
      await detail.locator('.agent-pick[data-skill="claude/crm-update"]').waitFor();
      await detail.locator('.agent-skill-add').click();
      assert.equal(await page.locator('#agent-drawer-title').innerText(), '新增 skill');
      assert.equal(await page.locator('#agent-skill-delete').isVisible(), false);
      await page.locator('#agent-skill-name').fill('CRM Report');
      await page.locator('#agent-skill-description').fill('出週報');
      await page.locator('#agent-drawer-body').fill('# 週報');
      state.refuse = '名稱只能用小寫字母、數字與連字號';
      await page.locator('#agent-drawer-save').click();
      await page.locator('#agent-drawer-error', { hasText: state.refuse }).waitFor();
      state.refuse = '';
      await page.locator('#agent-skill-name').fill('crm-report');
      await page.locator('#agent-drawer-save').click();
      await page.locator('#agent-drawer-status', { hasText: '已儲存' }).waitFor();
      assert.deepEqual(state.writes.at(-1), { method: 'POST', path: '/settings/api/agents/7/skills', body: { name: 'crm-report', description: '出週報', body: '# 週報' } });
      assert.equal(await page.locator('#agent-drawer-title').innerText(), 'crm-report');
      assert.equal(await page.locator('#agent-drawer-error').isVisible(), false);

      await page.locator('#agent-drawer-body').fill('# 週報 v2');
      await page.locator('#agent-drawer-save').click();
      await page.locator('#agent-drawer-status', { hasText: '已儲存' }).waitFor();
      assert.equal(state.writes.at(-1).path, '/settings/api/agents/7/skills/claude/crm-report');
      assert.equal(state.writes.at(-1).method, 'PUT');

      await page.locator('#agent-skill-delete').click();
      assert.equal(await page.locator('#settings-apply-title').innerText(), '刪除 skill「crm-report」？');
      await page.locator('#cancel-settings-apply').click();
      assert.equal(state.writes.at(-1).method, 'PUT', 'cancel deletes nothing');
      await page.locator('#agent-skill-delete').click();
      await page.locator('#confirm-settings-apply').click();
      await drawer.waitFor({ state: 'hidden' });
      assert.deepEqual([state.writes.at(-1).method, state.writes.at(-1).path], ['DELETE', '/settings/api/agents/7/skills/claude/crm-report']);
      assert.equal(await detail.locator('.agent-pick[data-skill="claude/crm-report"]').count(), 0);
      assert.equal(await detail.locator('.agent-pick[data-skill="claude/crm-update"]').count(), 1);
      await context.close();
    });

    // spectra-scenario: agent-home / Select projects
    // spectra-scenario: console-icon-buttons / Tooltip on focus
    await check('icon buttons: iconButton keeps a name, shows a tip on focus and falls back to text', async () => {
      const { context, page } = await fixture(browser);
      const warnings = [];
      page.on('console', message => { if (message.type() === 'warning') warnings.push(message.text()); });
      await page.evaluate(() => {
        const box = document.createElement('div');
        box.id = 'icon-probe';
        box.style.cssText = 'position:fixed;left:200px;top:200px;z-index:999;background:#fff';
        box.append(
          iconButton({ icon: 'pencil', label: '修改' }),
          iconButton({ icon: 'trash', label: '刪除', tone: 'danger' }),
          iconButton({ icon: 'save', label: '儲存', withText: true }),
          iconButton({ icon: 'no-such-icon', label: '看得到的字' }));
        document.body.append(box);
      });
      const probe = page.locator('#icon-probe button');
      const edit = probe.nth(0);
      assert.equal(await page.getByRole('button', { name: '修改', exact: true }).and(edit).count(), 1);
      assert.equal(await edit.textContent(), '');
      assert.equal(await edit.locator('svg.icon use').getAttribute('href'), '#i-pencil');
      assert.deepEqual(await edit.boundingBox().then(box => [box.width, box.height]), [32, 32]);
      const tip = locator => locator.evaluate(node => getComputedStyle(node, '::after').content);
      assert.equal(await tip(edit), 'none');
      await edit.focus();
      await page.keyboard.press('Tab');
      await page.keyboard.press('Shift+Tab');
      assert.equal(await tip(edit), '"修改"', 'keyboard focus shows the tip');
      assert.equal(await probe.nth(1).evaluate(node => getComputedStyle(node).color), 'rgb(180, 35, 24)');
      assert.equal(await probe.nth(2).textContent(), '儲存');
      assert.equal(await probe.nth(2).locator('svg.icon').count(), 1);
      assert.equal(await probe.nth(3).textContent(), '看得到的字');
      assert.equal(await probe.nth(3).locator('svg').count(), 0);
      assert(warnings.some(text => text.includes('no-such-icon')), 'a missing icon is warned about');
      const missing = await page.evaluate(() => [...document.querySelectorAll('use')].map(use => use.getAttribute('href')).filter(href => !document.querySelector('symbol' + href)));
      assert.deepEqual(missing, [], 'every use points at a symbol of the set');
      await context.close();
    });

    // spectra-scenario: console-icon-buttons / Top bar icons
    await check('icon buttons: the shell draws top bar, back and close actions from the set', async () => {
      const { context, page } = await fixture(browser);
      const items = await page.locator('nav.tools button').evaluateAll(nodes => nodes.map(node => [node.textContent.trim(), node.querySelector('svg.icon use')?.getAttribute('href')]));
      assert.deepEqual(items, [['總覽', '#i-home'], ['行事曆', '#i-calendar'], ['收件匣', '#i-inbox'], ['自動化', '#i-clock'], ['情境', '#i-folder'], ['設定', '#i-gear']]);
      const described = selector => page.locator(selector).evaluateAll(nodes => nodes.map(node => [node.textContent.trim(), node.getAttribute('aria-label'), node.dataset.tip, node.querySelector('svg.icon use')?.getAttribute('href')]));
      const backShape = name => ['', name, name, '#i-chevron-left'];
      assert.deepEqual(await described('.drill-back'), ['收件匣', '情境', '排程', '自動化', '自動化', '自動化', '設定'].map(backShape));
      assert.equal(await page.locator('.drill-back:visible').count(), 0, 'back stays hidden on a wide window');
      for (const id of ['#changelog-close', '#todo-sync-close', '#agent-drawer-close']) assert.deepEqual(await described(id), [['', '關閉', '關閉', '#i-x']], id);
      assert.deepEqual(await described('#service-retry-btn'), [['', '立即重試', '立即重試', '#i-refresh']]);
      assert.deepEqual(await described('#quick-add-btn'), [['新增待辦', null, undefined, '#i-plus']]);
      assert.equal(await page.locator('.todo-context-arrow svg.icon use').getAttribute('href'), '#i-chevron-right');
      await page.setViewportSize({ width: 390, height: 844 });
      await page.locator('nav.tools [data-tool="data"]').click();
      await page.waitForFunction(() => document.getElementById('view-data').getAttribute('data-drill') === 'detail');
      const back = page.locator('#view-data .drill-back');
      assert.equal(await back.isVisible(), true);
      await back.click();
      await page.waitForFunction(() => !document.getElementById('view-data').hasAttribute('data-drill'));
      assert.equal(await back.isVisible(), false);
      await context.close();
    });

    await check('icon buttons: overview and calendar use icons for month steps and row cancel', async () => {
      const { context, page } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');
      const cancel = page.locator('#view-overview .todo-row .todo-cancel-btn').first();
      await cancel.waitFor({ state: 'attached' });
      assert.deepEqual(await cancel.evaluate(node => [node.textContent, node.getAttribute('aria-label'), node.classList.contains('btn-icon'), getComputedStyle(node).color]), ['', '取消', true, 'rgb(180, 35, 24)']);
      await page.locator('nav.tools [data-tool="calendar"]').click();
      for (const [id, name, icon] of [['#calendar-prev', '上個月', '#i-chevron-left'], ['#calendar-next', '下個月', '#i-chevron-right']]) {
        assert.deepEqual(await page.locator(id).evaluate(node => [node.textContent, node.getAttribute('aria-label'), node.dataset.tip, node.querySelector('use').getAttribute('href')]), ['', name, name, icon]);
      }
      assert.equal(await page.locator('#calendar-today').textContent(), '今天');
      await context.close();
    });

    // spectra-scenario: console-icon-buttons / Save bar keeps text
    await check('icon buttons: automation actions and the save bar keep their names and colors', async () => {
      const { context, page } = await fixture(browser);
      const shape = selector => page.locator(selector).evaluate(node => [node.textContent.trim(), node.getAttribute('aria-label'), node.querySelector('use')?.getAttribute('href'), getComputedStyle(node).color]);
      const red = 'rgb(180, 35, 24)';
      for (const [discard, save, apply] of [['#discard-settings', '#save-only', '#save'], ['#heartbeat-discard', '#heartbeat-save-only', '#heartbeat-save']]) {
        assert.deepEqual(await shape(discard), ['放棄', null, '#i-undo', red]);
        assert.deepEqual((await shape(save)).slice(0, 3), ['儲存', null, '#i-save']);
        assert.deepEqual((await shape(apply)).slice(0, 3), ['儲存並套用', null, '#i-apply']);
      }
      assert.deepEqual((await shape('#todo-sync-run')).slice(0, 3), ['', '立即同步', '#i-refresh']);
      assert.deepEqual((await shape('#todo-sync-add')).slice(0, 3), ['', '新增外部同步', '#i-plus']);
      assert.deepEqual((await shape('#schedule-create-open')).slice(0, 3), ['新增排程', null, '#i-plus']);
      await context.close();
    });

    // spectra-scenario: console-icon-buttons / Row actions become icons
    // spectra-scenario: console-icon-buttons / Delete is red before hover
    // spectra-scenario: console-icon-buttons / Existing button reference still holds
    // spectra-scenario: console-icon-buttons / Action colors / toggle color
    await check('icon buttons: the agent page toggles by color and skill rows edit and delete', async () => {
      const { context, page, state, item, detail } = await openAgentHomes(browser);
      const shape = locator => locator.evaluate(node => [node.textContent, node.getAttribute('aria-label'), node.querySelector('use').getAttribute('href'), getComputedStyle(node).color]);
      const [red, green, neutral] = ['rgb(180, 35, 24)', 'rgb(21, 128, 61)', 'rgb(82, 82, 91)'];
      const toggle = detail.locator('.agent-toggle-btn');
      assert.deepEqual(await shape(toggle), ['', '停用', '#i-power', red]);
      assert.deepEqual(await shape(detail.locator('.agent-delete-btn')), ['', '刪除 agent', '#i-trash', red]);
      assert.deepEqual(await shape(detail.locator('.agent-edit-field').first()), ['', '修改', '#i-pencil', neutral]);
      assert.deepEqual(await shape(detail.locator('.agent-skill-add')), ['', '新增 skill', '#i-plus', neutral]);
      await item('test').click();
      assert.deepEqual(await shape(toggle), ['', '啟用', '#i-power', green]);
      await toggle.click();
      assert.deepEqual(await shape(toggle), ['', '停用', '#i-power', red]);

      // 切回來會重讀一次清單；舊的列做記號，等重畫出來的列
      await page.locator('#agent-rows .agent-skill-row').first().evaluate(node => { node.dataset.stale = '1'; });
      await item('crm-devops').click();
      const line = detail.locator('.agent-skill-row:not([data-stale])').first();
      await line.waitFor();
      assert.deepEqual(await shape(line.getByRole('button', { name: '編輯', exact: true })), ['', '編輯', '#i-pencil', neutral]);
      const remove = line.getByRole('button', { name: '刪除', exact: true });
      assert.deepEqual(await shape(remove), ['', '刪除', '#i-trash', red]);
      await line.getByRole('button', { name: '編輯', exact: true }).click();
      await page.locator('#agent-drawer-title', { hasText: 'crm-update' }).waitFor();
      await page.locator('#agent-drawer-close').click();
      await remove.click();
      assert.equal(await page.locator('#settings-apply-title').textContent(), '刪除 skill「crm-update」？');
      await page.locator('#cancel-settings-apply').click();
      assert.deepEqual(state.writes, [], 'cancelling deletes nothing');
      await remove.click();
      await page.locator('#confirm-settings-apply').click();
      await detail.locator('.agent-skill-list .agent-empty', { hasText: '家裡沒有 skill' }).waitFor();
      assert.deepEqual(state.writes.map(write => [write.method, write.path]), [['DELETE', '/settings/api/agents/7/skills/claude/crm-update']]);
      await context.close();
    });

    // spectra-scenario: console-icon-buttons / No glyph icons remain
    // spectra-scenario: console-icon-buttons / Delete is red before hover
    // spectra-scenario: console-icon-buttons / Icon-only buttons keep their name / Existing button reference still holds
    await check('icon buttons: no glyph icons remain and destructive buttons are red on every page', async () => {
      const agents = { 'crm-devops': { id: 7, provider_id: 1, model: null, effort: null, enabled: true, good_at: '', home_dir: '', projects: [] } };
      const { context, page } = await fixture(browser, { planning: true, config: { ...config, agents, chat: { ...config.chat, allowed: { 123: { label: '主場', user_ids: [1] } } } } });
      const problems = new Set();
      const scan = async where => {
        for (const problem of await page.evaluate(() => {
          const glyph = /[＋←→▸▶▾↑↓]/;
          const found = [];
          for (const node of document.querySelectorAll('button, summary, a')) {
            const pseudo = ['::before', '::after'].map(part => getComputedStyle(node, part).content).join(' ');
            if (glyph.test(node.textContent) || glyph.test(pseudo)) found.push('glyph: ' + node.textContent.trim());
          }
          for (const node of document.querySelectorAll('button')) {
            const name = (node.getAttribute('aria-label') || node.textContent).trim();
            // 狀態選項與右鍵選單項目不是動作按鈕
            if (node.dataset.status || node.closest('[role="menu"]') || node.id === 'confirm-settings-apply') continue;
            if (/^(刪除|移除|取消|放棄|停用)/.test(name) && !node.disabled && getComputedStyle(node).color !== 'rgb(180, 35, 24)') found.push('not red: ' + name + ' #' + node.id + ' .' + node.className);
            if (node.classList.contains('btn-icon') && (!node.getAttribute('aria-label') || !node.dataset.tip)) found.push('no name or tip: .' + node.className + ' #' + node.id);
          }
          return found;
        })) problems.add(where + ' ' + problem);
      };
      for (const tool of ['overview', 'calendar', 'inbox', 'schedule', 'data']) {
        await page.locator(`nav.tools [data-tool="${tool}"]`).click();
        await page.waitForTimeout(200);
        await scan(tool);
      }
      await page.locator('nav.tools [data-tool="settings"]').click();
      for (const section of await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(node => node.dataset.section))) {
        await page.locator(`#view-settings nav.side [data-section="${section}"]`).click();
        await page.waitForTimeout(100);
        await scan('settings/' + section);
      }
      assert.deepEqual([...problems], []);
      await context.close();
    });

    await check('list search: settings and context use the same search box', async () => {
      const { context, page } = await openContext(browser, '');
      const describe = id => page.locator(id).evaluate(node => {
        const style = getComputedStyle(node);
        const label = document.querySelector(`label[for="${node.id}"]`);
        return {
          className: node.className, head: node.parentElement.className, labelClass: label.className,
          look: [style.fontSize, style.paddingTop, style.paddingLeft, style.borderTopColor, style.borderRadius, style.backgroundColor, node.offsetHeight],
        };
      });
      const data = await describe('#context-search');
      await page.locator('nav.tools [data-tool="settings"]').click();
      const settings = await describe('#settings-search');
      assert.deepEqual(settings, data);
      assert.deepEqual([settings.className, settings.head, settings.labelClass], ['list-search', 'list-head', 'visually-hidden']);
      assert.equal(await page.locator('#settings-search').getAttribute('placeholder'), '搜尋設定');
      assert.equal(await page.getByRole('searchbox', { name: '搜尋設定' }).count(), 1);
      await page.screenshot({ path: path.join(output, 'list-search-settings.png') });
      await page.locator('nav.tools [data-tool="data"]').click();
      await page.screenshot({ path: path.join(output, 'list-search-context.png') });
      await context.close();
    });

    await check('inbox digest times are two lines, or one when only one is known', async () => {
      for (const [last, next, want] of [
        ['2026-11-13T13:00:00Z', '2026-11-14T13:00:00Z', ['上次摘要 ', '下一次 ']],
        ['2026-11-13T13:00:00Z', null, ['上次摘要 ']],
        [null, '2026-11-14T13:00:00Z', ['下一次 ']],
        [null, null, []],
      ]) {
        const { context, page } = await fixture(browser, { inbox: { ok: true, enabled: true, last_digest_at: last, next_digest_at: next, pending_count: 0, candidates: [], advice: [] } });
        await page.goto('http://telebrain.test/?view=inbox');
        await page.waitForFunction(() => document.querySelector('#inbox-list-items').childElementCount > 0);
        const lines = await page.locator('#inbox-digest-line > div').evaluateAll(nodes => nodes.map(node => [node.textContent, Math.round(node.getBoundingClientRect().top)]));
        assert.equal(lines.length, want.length, JSON.stringify(lines));
        lines.forEach(([text], index) => assert(text.startsWith(want[index]) && !text.includes('·'), text));
        if (lines.length === 2) assert(lines[1][1] > lines[0][1], 'the second line sits below the first');
        await context.close();
      }
    });

    // 套用送出後的頁面：status() 決定服務此刻回報什麼，apply 決定套用請求的結果。
    async function applied(browser, apply) {
      let reported = { mode: 'running', startup_complete: true, settings_pending_apply: true };
      const { context, page } = await fixture(browser);
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, version: 'fixture', uptime_seconds: 5, ...reported } }));
      if (apply) await context.route('**/settings/api/apply', apply);
      await modifyField(page, '[id="f-chat.admin_id"]', '456');
      await confirmSaveAndApply(page);
      await page.locator('#reconnect-notice').waitFor({ state: 'visible' });
      const notices = () => page.evaluate(() => [document.getElementById('banner').className, document.getElementById('banner').textContent, !document.getElementById('reconnect-notice').hidden]);
      return { context, page, notices, report: next => { reported = { ...reported, ...next }; } };
    }

    // spectra-scenario: settings-web-ui / Notice clears after restart
    await check('apply notice: clears once the service is back, then says so for a few seconds', async () => {
      for (const apply of [null, route => route.abort()]) {
        const { context, page, notices, report } = await applied(browser, apply);
        const sent = await notices();
        assert.match(sent[1], apply ? /連線中斷/ : /設定已交付套用/);
        await page.waitForTimeout(1500);
        assert.deepEqual(await notices(), sent, 'kept while the settings are pending');
        report({ settings_pending_apply: false, startup_complete: false });
        await page.waitForTimeout(1500);
        assert.deepEqual(await notices(), sent, 'kept until startup completes');
        report({ startup_complete: true });
        await page.waitForFunction(() => document.getElementById('banner').textContent === '設定已套用');
        const shownAt = Date.now();
        assert.deepEqual(await notices(), ['info', '設定已套用', false]);
        await page.waitForFunction(() => document.getElementById('banner').textContent === '', null, { timeout: 8000 });
        const lasted = Date.now() - shownAt;
        assert(lasted > 3000 && lasted < 6000, `shown for about 4 seconds, got ${lasted}ms`);
        await context.close();
      }
    });

    // spectra-scenario: settings-web-ui / Recovery fails
    await check('apply notice: becomes an error when the service falls back to setup', async () => {
      const { context, page, notices, report } = await applied(browser);
      report({ mode: 'setup', reason: 'listen on 127.0.0.1:8765', settings_pending_apply: false, startup_complete: false });
      await page.waitForFunction(() => document.getElementById('banner').className === 'error');
      const [, text] = await notices();
      assert.match(text, /套用失敗.*listen on 127\.0\.0\.1:8765/);
      await page.waitForTimeout(1500);
      assert.equal((await notices())[1], text);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Later notice is kept
    await check('apply notice: a later notice is left alone', async () => {
      const { context, page, notices, report } = await applied(browser);
      await page.evaluate(() => showBanner('error', '管理員 ID 錯誤'));
      report({ settings_pending_apply: false });
      await page.locator('#reconnect-notice').waitFor({ state: 'hidden' });
      assert.deepEqual(await notices(), ['error', '管理員 ID 錯誤', false]);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Save without restart
    // spectra-scenario: settings-web-ui / Apply pending changes later
    await check('save bar: 儲存 only saves, and 套用 later only applies', async () => {
      const agents = { 'crm-devops': { id: 7, provider_id: 1, model: null, effort: null, enabled: true, good_at: '', home_dir: '', projects: [] } };
      const { context, page, calls, detail } = await openAgentHomes(browser, { agents });
      const sent = () => calls.map(c => c.path).filter(p => p === '/settings/api/config' || p === '/settings/api/apply');
      const labels = async () => (await page.locator('#settings-save-bar button:visible').allTextContents()).join('|');
      await editAgentField(detail, '擅長');
      await detail.locator('[data-f="good_at"]').fill('整理筆記');
      assert.equal(await labels(), '放棄|儲存|儲存並套用');
      await page.locator('#save-only').click();
      await page.waitForFunction(() => document.getElementById('save-only').hidden);
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), false, 'no dialog');
      assert.deepEqual(sent(), ['/settings/api/config']);
      assert.equal(lastConfigCall(calls).body.agents['crm-devops'].good_at, '整理筆記');
      assert.equal(await labels(), '放棄|套用');
      assert.match(await page.locator('#settings-change-count').textContent(), /已儲存的變更尚未套用：Agent/);
      assert.match(await page.locator('#banner').textContent(), /按「套用」使用新設定/);
      assert.equal(await page.locator('#heartbeat-save').textContent(), '套用');
      assert.equal(await page.locator('#heartbeat-save-only').getAttribute('hidden'), '');

      await detail.locator('[data-f="good_at"]').fill('整理筆記與週報');
      assert.equal(await labels(), '放棄|儲存|儲存並套用', 'an unsaved edit brings 儲存 back');
      await page.locator('#save-only').click();
      await page.waitForFunction(() => document.getElementById('save-only').hidden);

      await page.locator('#save').click();
      assert.equal(await page.locator('#settings-apply-title').textContent(), '套用並重啟 bot？');
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
      assert.deepEqual(sent(), ['/settings/api/config', '/settings/api/config', '/settings/api/apply']);
      await context.close();
    });

    await check('agent home: projects and home are saved with the settings, disabled projects stay', async () => {
      const agents = { 'crm-devops': { id: 7, provider_id: 1, model: null, effort: null, enabled: true, good_at: '', home_dir: '', projects: [2] } };
      const { context, page, calls, detail } = await openAgentHomes(browser, { agents });
      await detail.locator('.agent-chip').first().waitFor();
      assert.deepEqual(await detail.locator('.agent-chip').evaluateAll(nodes => nodes.map(node => node.textContent)), ['blog可寫', 'crm唯讀'], 'only enabled projects are offered');
      await detail.locator('.agent-chip input[aria-label="crm"]').check();
      await detail.locator('.agent-chip input[aria-label="blog"]').check();
      await editAgentField(detail, '家');
      assert.equal(await detail.locator('[data-f="home_dir"]').getAttribute('placeholder'), 'E:\\data\\agents\\7');
      await detail.locator('[data-f="home_dir"]').fill('E:\\workspace\\crm-tools');
      await saveAndApply(page);
      const saved = lastConfigCall(calls).body.agents['crm-devops'];
      assert.deepEqual([saved.id, saved.home_dir, saved.projects], [7, 'E:\\workspace\\crm-tools', [1, 2, 3]]);
      await context.close();
    });

    await check('agent home: renaming keeps the id and moves the brain, deleting warns, a new agent adopts its id', async () => {
      const { context, page, calls, state, item, detail } = await openAgentHomes(browser, { brain: 'test' });
      await item('test').click();
      await editAgentField(detail, '名稱');
      await detail.locator('[data-f="name"]').fill('測試助手');
      assert.equal(await item('測試助手').locator('.agent-badge').isVisible(), true);
      await detail.locator('.agent-delete-btn').click();
      assert.match(await page.locator('#settings-apply-description').textContent(), /同名重建會是新的 agent 與新的家/);
      await page.locator('#cancel-settings-apply').click();

      await page.locator('#add-agent').click();
      await detail.locator('[data-f="name"]').fill('助手');
      await detail.locator('.agent-memory .agent-empty', { hasText: '儲存後' }).waitFor();
      assert.equal(await detail.locator('.agent-skill-add').isDisabled(), true);
      state.homes = [state.homes[0], { ...state.homes[1], name: '測試助手' }, { ...state.homes[1], id: 9, name: '助手' }];
      await saveAndApply(page);
      const first = lastConfigCall(calls).body;
      assert.deepEqual([first.agents['測試助手'].id, first.agents['助手'].id, first.brain.agent], [8, 0, '測試助手']);
      await detail.locator('.agent-memory .agent-pick').waitFor();

      await detail.locator('[data-f="good_at"]').fill('整理筆記');
      await saveAndApply(page);
      assert.equal(lastConfigCall(calls).body.agents['助手'].id, 9);
      await context.close();
    });

    await check('agent home: a refused home selects the agent and marks the field', async () => {
      const write = route => route.fulfill({ status: 400, json: { ok: false, errors: [{ field: 'agents.test.home_dir', message: '家必須是已存在資料夾的絕對路徑' }] } });
      const { context, page, item, detail } = await openAgentHomes(browser, { write });
      await item('test').click();
      await editAgentField(detail, '家');
      await detail.locator('[data-f="home_dir"]').fill('E:\\gone');
      await item('crm-devops').click();
      await confirmSaveAndApply(page);
      await detail.locator('.field-error').waitFor();
      assert.equal(await item('test').getAttribute('aria-current'), 'true');
      assert.equal(await detail.locator('[data-f="home_dir"]').isVisible(), true);
      assert.equal(await detail.locator('[data-f="home_dir"]').getAttribute('aria-invalid'), 'true');
      assert.equal(await detail.locator('.field-error').textContent(), '家必須是已存在資料夾的絕對路徑');
      await context.close();
    });
    await check('agent search filter is retained after discard refills form and when adding new agent', async () => {
      const { context, page } = await fixture(browser, {
        config: {
          ...config,
          agents: {
            '審查': { provider_id: 1, model: 'claude-3-7-sonnet', effort: 'high', enabled: true, good_at: 'code review' },
            '翻譯': { provider_id: 4, model: null, effort: null, enabled: true, good_at: '中英翻譯' },
          }
        }
      });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="agents"]').click();

      // 1. Search "審查"
      const search = page.locator('#agent-search');
      await search.fill('審查');
      const rows = page.locator('#agent-list .agent-list-item');
      assert(await rows.filter({ hasText: '審查' }).isVisible());
      assert(!await rows.filter({ hasText: '翻譯' }).isVisible());

      // 2. Make an edit to trigger dirty state and show save bar
      const reviewRow = rows.filter({ hasText: '審查' });
      await reviewRow.click();
      await page.locator('#agent-rows .agent-item-row:not([hidden]) .agent-toggle-btn').click();
      assert(await page.locator('#settings-save-bar').isVisible());

      // 3. Discard: calls fillForm, which refills agents
      await page.locator('#discard-settings').click();
      assert(!await page.locator('#settings-save-bar').isVisible());

      // 4. Verify only matching row is visible (翻譯 should still be hidden!)
      assert(await rows.filter({ hasText: '審查' }).isVisible(), '審查 row visible after discard');
      assert(!await rows.filter({ hasText: '翻譯' }).isVisible(), '翻譯 row still hidden by search after discard');

      await context.close();
    });

    await check('completion checklist shows a failed brain turn with only the login steps and ticks live', async () => {
      let checklist = { brain_failure: 'authentication required', brain_profile: 'codex' };
      const saved = { ...config, chat: { ...config.chat, admin_id: 123, group_id: 123 }, mcp: { host: '127.0.0.1', port: 8766 } };
      const { context, page, errors } = await fixture(browser, { runningOrigin: 'http://telebrain.test:8766', runningConfig: saved, onboarding: () => checklist });
      await page.goto('http://telebrain.test:8766/?view=settings&setup=done');
      const list = page.locator('#setup-done-checklist');
      const required = list.locator('[data-item="brain"]');
      await required.waitFor();
      assert.equal(await page.locator('#setup-done-title').innerText(), '還差一步');
      assert.equal(await page.locator('#setup-done-card-title').innerText(), '設定完成，但助理還沒回覆成功');
      assert.equal(await page.locator('#setup-done-port').isVisible(), false);
      assert.equal(await required.getAttribute('data-state'), 'failed');
      assert.match(await required.innerText(), /authentication required/);
      assert.deepEqual(await required.locator('[data-guide="login"] code').allTextContents(), await page.evaluate(() => BRAIN_GUIDES.codex.login.map(s => s.command)));
      assert.equal(await required.locator('[data-guide="install"], details').count(), 0);
      assert.deepEqual(await list.locator('[data-item]').evaluateAll(items => items.map(i => [i.dataset.item, i.dataset.state, i.querySelector('.checklist-tag').textContent, i.querySelector('button[data-open]')?.textContent || ''])),
        [['brain', 'failed', '必做', ''], ['inbox', 'todo', '選做', '去設定'], ['project', 'todo', '選做', '去設定'], ['autostart', 'todo', '選做', '']]);
      assert.match(await list.locator('[data-item="autostart"]').innerText(), /系統匣[\s\S]*右鍵[\s\S]*登入時自動啟動/);

      checklist = { brain_replied: true, brain_profile: 'codex', auto_start: true };
      await page.evaluate(() => window.__emitLiveEvent('onboarding'));
      await list.locator('[data-item="brain"][data-state="done"]').waitFor();
      assert.equal(await page.locator('#setup-done-title').innerText(), '到 Telegram 跟它打個招呼');
      assert.equal(await list.locator('[data-item="brain"] [data-guide]').count(), 0);
      assert.equal(await list.locator('[data-item="autostart"]').getAttribute('data-state'), 'done');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('completion checklist asks for a message in the home chat until the brain replies', async () => {
      const saved = { ...config, chat: { ...config.chat, admin_id: 123, group_id: 123 } };
      const { context, page, errors } = await fixture(browser, { config: saved, onboarding: () => ({}) });
      await page.goto('http://telebrain.test/?view=settings&setup=done');
      const required = page.locator('#setup-done-checklist [data-item="brain"]');
      await required.waitFor();
      assert.equal(await required.getAttribute('data-state'), 'todo');
      assert.match(await required.innerText(), /在「和 bot 的私訊」傳一句話/);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: setup-wizard / Dismissed checklist
    await check('overview checklist opens the matching settings and stays dismissed after reload', async () => {
      let checklist = {};
      let dismissed = false;
      const { context, page, calls, errors } = await fixture(browser, {
        onboarding: () => ({ ...checklist, dismissed }),
        write: route => {
          if (new URL(route.request().url()).pathname === '/api/onboarding/dismiss') dismissed = true;
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        },
      });
      await page.locator('[data-tool="overview"]').click();
      const card = page.locator('#overview-checklist');
      await card.waitFor();
      await card.locator('[data-item="inbox"] button[data-open]').click();
      assert.equal(await page.locator('[data-section-panel="inbox"]').isVisible(), true);
      await page.locator('[data-tool="overview"]').click();
      await card.locator('[data-item="project"] button[data-open]').click();
      await page.locator('#context-new-project').waitFor();
      assert.equal(await page.locator('#view-data').isVisible(), true);

      // 全部完成時不顯示
      checklist = { brain_replied: true, inbox_connected: true, project_count: 1, auto_start: true };
      await page.locator('[data-tool="overview"]').click();
      await page.evaluate(() => window.__emitLiveEvent('onboarding'));
      await card.waitFor({ state: 'hidden' });
      checklist = { brain_replied: true };
      await page.evaluate(() => window.__emitLiveEvent('onboarding'));
      await card.waitFor();
      assert.equal(await card.locator('[data-item="brain"]').getAttribute('data-state'), 'done');

      await page.locator('#overview-checklist-dismiss').click();
      await card.waitFor({ state: 'hidden' });
      assert.deepEqual(calls.filter(call => call.path === '/api/onboarding/dismiss').map(call => call.method), ['POST']);
      await page.reload();
      await page.locator('[data-tool="overview"]').click();
      await page.waitForTimeout(200);
      assert.equal(await card.isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: setup-wizard / Dismissal is shared across browsers
    await check('overview checklist dismissed on the server stays hidden in a browser with empty storage', async () => {
      let reported = 0;
      const { context, page, errors } = await fixture(browser, { onboarding: () => { reported += 1; return { dismissed: true }; } });
      await page.evaluate(() => localStorage.clear());
      await page.reload();
      await page.locator('[data-tool="overview"]').click();
      await page.waitForTimeout(200);
      assert.equal(reported > 0, true);
      assert.equal(await page.locator('#overview-checklist').isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview checklist follows the server over a marker an earlier version left in the browser', async () => {
      const { context, page, errors } = await fixture(browser, { onboarding: () => ({}) });
      await page.evaluate(() => localStorage.setItem('telebrain.checklist.dismissed', '1'));
      await page.reload();
      await page.locator('[data-tool="overview"]').click();
      await page.locator('#overview-checklist').waitFor();
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview checklist stays with the reason when dismissing fails', async () => {
      let outcome = 'refused';
      let dismissed = false;
      const { context, page, errors } = await fixture(browser, {
        onboarding: () => ({ dismissed }),
        write: route => {
          if (outcome === 'unreachable') return route.abort();
          if (outcome === 'refused') return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"收起清單失敗"}' });
          dismissed = true;
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        },
      });
      await page.locator('[data-tool="overview"]').click();
      const card = page.locator('#overview-checklist');
      const button = page.locator('#overview-checklist-dismiss');
      const failure = page.locator('#overview-checklist-error');
      await card.waitFor();
      assert.equal(await failure.isVisible(), false);

      await button.click();
      await failure.waitFor();
      assert.match(await failure.innerText(), /收起清單失敗/);
      assert.equal(await card.isVisible(), true);
      assert.equal(await button.isEnabled(), true);

      outcome = 'unreachable';
      await button.click();
      await page.waitForFunction(() => !document.querySelector('#overview-checklist-error').textContent.includes('收起清單失敗'));
      await failure.waitFor();
      assert.equal(await card.isVisible(), true);
      assert.equal(await button.isEnabled(), true);

      outcome = 'accepted';
      await button.click();
      await card.waitFor({ state: 'hidden' });
      assert.equal(await failure.evaluate(node => node.hidden), true);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview checklist stays dismissed when an answer read before the dismissal arrives later', async () => {
      const { context, page, errors } = await fixture(browser, { onboarding: () => ({}) });
      await page.locator('[data-tool="overview"]').click();
      const card = page.locator('#overview-checklist');
      await card.waitFor();
      let release;
      const released = new Promise(resolve => { release = resolve; });
      let held;
      const holding = new Promise(resolve => { held = resolve; });
      await page.route('**/api/onboarding', async route => {
        held();
        await released;
        await route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, running: true, brain_replied: true, brain_failure: null, brain_profile: 'claude-code', inbox_connected: false, project_count: 0, auto_start: false, dismissed: false }) });
      });
      await page.evaluate(() => window.__emitLiveEvent('onboarding'));
      await holding;

      await page.locator('#overview-checklist-dismiss').click();
      await card.waitFor({ state: 'hidden' });
      const answered = page.waitForResponse('**/api/onboarding');
      release();
      await answered;
      await page.waitForTimeout(200);

      assert.equal(await card.isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview has no checklist outside running mode', async () => {
      const { context, page, reads } = await fixture(browser);
      await page.locator('[data-tool="overview"]').click();
      await page.waitForTimeout(200);
      assert.equal(reads.includes('/api/onboarding'), true);
      assert.equal(await page.locator('#overview-checklist').isVisible(), false);
      await context.close();
    });

    await check('brain section chooses from the configured agents and links to AI Provider', async () => {
      const agents = {
        'claude-code': { provider_id: 1, model: null, effort: null, enabled: true, good_at: '' },
        sleeper: { provider_id: 5, model: null, effort: null, enabled: false, good_at: '' },
      };
      const { context, page, errors } = await fixture(browser, { config: { ...config, brain: { agent: 'ghost' }, agents } });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#view-settings [data-section="brain"]').click();
      const select = page.locator('[id="f-brain.agent"]');
      const options = () => select.locator('option').evaluateAll(nodes => nodes.map(o => [o.value, o.textContent]));
      assert.equal(await select.evaluate(e => e.tagName), 'SELECT');
      assert.equal(await select.inputValue(), 'ghost');
      assert.deepEqual(await options(), [['claude-code', 'claude-code（Claude Code）'], ['sleeper', 'sleeper（Codex，停用）'], ['ghost', 'ghost（未設定）']]);
      assert.equal(await page.locator('.readfirst-row').filter({ has: select }).locator('.readfirst-value').innerText(), 'ghost（未設定）');
      assert.equal(await page.locator('#settings-save-bar').isVisible(), false, 'showing the stored agent is not a change');
      assert.equal(await page.locator('[data-section-panel="brain"] [data-brain], [data-section-panel="brain"] input[type=radio]').count(), 0);

      await modifyField(page, '[id="f-brain.agent"]', 'claude-code');
      assert.equal(await page.evaluate(() => collect().brain.agent), 'claude-code');
      assert.deepEqual((await options()).map(o => o[0]), ['claude-code', 'sleeper']);

      await page.locator('#brain-to-providers').click();
      assert.equal(await page.locator('#provider-panel').isVisible(), true);
      await page.locator('[data-model-profile-tab="agy"]').click();
      await page.locator(createAgentButton).click();
      await page.locator('#view-settings [data-section="brain"]').click();
      assert.deepEqual((await options()).map(o => o[0]).sort(), ['agy', 'claude-code', 'sleeper']);
      assert.equal(await select.inputValue(), 'claude-code');
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: inbox-analysis-agent / An agent that cannot analyse is not selectable
    // spectra-scenario: inbox-analysis-agent / A stored unsupported agent stays shown
    // spectra-scenario: inbox-analysis-agent / Unknown support does not block
    await check('inbox analysis agent dropdown disables agents that cannot analyse the inbox and keeps the stored one shown', async () => {
      const agent = providerId => ({ provider_id: providerId, model: null, effort: null, enabled: true, good_at: '' });
      const withInbox = analysisAgent => ({
        ...config,
        brain: { agent: 'main' },
        agents: { main: agent(1), 'agy-bot': agent(3) },
        inbox: { dm_whitelist: [], group_whitelist: [], advice_enabled: false, digest_times: ['12:30'], raw_retention_days: 30, summary_retention_days: 60, processed_retention_days: 7, user_client_configured: false, analysis_agent: analysisAgent },
      });
      const open = async fixtureOptions => {
        const fx = await fixture(browser, fixtureOptions);
        await fx.page.locator('[data-tool="settings"]').click();
        await fx.page.locator('#view-settings [data-section="inbox"]').click();
        const select = fx.page.locator('[id="f-inbox.analysis_agent"]');
        await fx.page.waitForFunction(() => document.getElementById('f-inbox.analysis_agent').options.length > 1);
        const options = () => select.locator('option').evaluateAll(nodes => nodes.map(node => [node.value, node.textContent, node.disabled]));
        return { ...fx, select, options };
      };

      const stored = await open({ config: withInbox('') });
      await stored.page.waitForFunction(() => document.getElementById('f-inbox.analysis_agent').options[2]?.disabled);
      assert.deepEqual(await stored.options(), [['', '跟助理相同', false], ['main', 'main（Claude Code）', false], ['agy-bot', 'agy-bot（Antigravity） — 不能分析收件匣', true]]);
      assert.equal(await stored.select.inputValue(), '', 'the default follows the assistant');
      assert.deepEqual(await stored.page.locator('[id="f-brain.agent"] option').evaluateAll(nodes => nodes.map(node => [node.value, node.textContent, node.disabled])), [['main', 'main（Claude Code）', false], ['agy-bot', 'agy-bot（Antigravity）', false]], 'the brain dropdown is untouched');
      assert.deepEqual(stored.errors, []);
      await stored.context.close();

      const keeps = await open({ config: withInbox('agy-bot') });
      await keeps.page.waitForFunction(() => document.getElementById('f-inbox.analysis_agent').options[2]?.disabled);
      assert.equal(await keeps.select.inputValue(), 'agy-bot');
      assert.equal(await keeps.page.evaluate(() => document.getElementById('f-inbox.analysis_agent').selectedOptions[0].textContent), 'agy-bot（Antigravity） — 不能分析收件匣');
      assert.equal(await keeps.page.locator('#settings-save-bar').isVisible(), false, 'showing the stored agent is not a change');
      assert.equal(await keeps.page.evaluate(() => settingsDirty()), false);
      await keeps.context.close();

      for (const [name, brains] of [['the request fails', route => route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false}' })], ['the kind is not listed', route => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, agents: brainList(['claude-code']).filter(item => item.profile !== 'agy') }) })]]) {
        const unknown = await open({ config: withInbox(''), brains });
        const answered = unknown.page.waitForResponse(response => response.url().endsWith('/settings/api/setup/agents'));
        await unknown.page.evaluate(() => loadAnalysisKindSupport());
        await answered;
        assert.deepEqual((await unknown.options()).map(item => item[2]), [false, false, false], name);
        await unknown.context.close();
      }
    });

    await check('inbox analysis agent dropdown follows a renamed agent and a changed provider', async () => {
      const agent = providerId => ({ provider_id: providerId, model: null, effort: null, enabled: true, good_at: '' });
      const { context, page, errors } = await fixture(browser, { config: {
        ...config,
        brain: { agent: 'main' },
        agents: { main: agent(1), helper: agent(1) },
        inbox: { dm_whitelist: [], group_whitelist: [], advice_enabled: false, digest_times: ['12:30'], raw_retention_days: 30, summary_retention_days: 60, processed_retention_days: 7, user_client_configured: false, analysis_agent: 'helper' },
      } });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#view-settings [data-section="inbox"]').click();
      const select = page.locator('[id="f-inbox.analysis_agent"]');
      await page.waitForFunction(() => document.getElementById('f-inbox.analysis_agent').options.length > 2);
      assert.equal(await select.inputValue(), 'helper');

      await page.evaluate(() => { document.querySelectorAll('#agent-rows [data-f="name"]')[1].dispatchEvent(new Event('focus')); });
      await page.evaluate(() => { const input = document.querySelectorAll('#agent-rows [data-f="name"]')[1]; input.value = '助手二號'; input.dispatchEvent(new Event('input', { bubbles: true })); });
      assert.equal(await select.inputValue(), '助手二號');
      assert.deepEqual(await select.locator('option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'main', '助手二號']);

      await page.evaluate(() => {
        const provider = document.querySelectorAll('#agent-rows [data-f="provider"]')[1];
        provider.value = '3';
        provider.dispatchEvent(new Event('change', { bubbles: true }));
      });
      assert.deepEqual(await select.locator('option').evaluateAll(nodes => nodes.map(node => node.disabled)), [false, false, true]);
      assert.equal(await select.inputValue(), '助手二號');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('setup mode caused by a port conflict names the port and switches to a free one', async () => {
      const status = () => ({ ok: true, mode: 'setup', reason: 'listen on 127.0.0.1:8765', occupied_port: 8765, version: 'fixture', uptime_seconds: 5, settings_pending_apply: false });
      let answer = { status: 409, body: { ok: false, error: '8765 到 8865 的 port 都被占用，請關掉占用它們的程式後再試' } };
      const write = route => route.fulfill({ status: answer.status, contentType: 'application/json', body: JSON.stringify(answer.body) });
      const { context, page, calls, errors } = await fixture(browser, { status, write, runningOrigin: 'http://telebrain.test:8766', probeMs: 30 });
      await page.goto('http://telebrain.test/?view=settings');
      const card = page.locator('#port-conflict');
      await card.waitFor();
      assert.equal(await page.locator('#port-conflict-title').innerText(), 'Port 8765 被其他程式占用');
      assert.equal(await page.locator('#form').isVisible(), false);
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), false);
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 900 });
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `port conflict overflows at ${width}`);
        await page.screenshot({ path: path.join(output, `port-conflict-${width}.png`), fullPage: true });
      }
      await page.setViewportSize({ width: 1280, height: 800 });

      await page.locator('#use-free-port').click();
      await page.locator('#port-conflict-message').filter({ hasText: '都被占用' }).waitFor();
      assert.equal(await page.locator('#use-free-port').isDisabled(), false, 'the switch can be retried');

      answer = { status: 200, body: { ok: true, port: 8766 } };
      await page.locator('#use-free-port').click();
      await page.waitForURL(url => url.port === '8766' && url.searchParams.get('view') === 'overview');
      assert.deepEqual(calls.map(c => `${c.method} ${c.path}`), ['POST /settings/api/setup/use-free-port', 'POST /settings/api/setup/use-free-port']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('port conflict page gives way to the advanced settings and other setup reasons keep them', async () => {
      let occupied = 8765;
      const status = () => ({ ok: true, mode: 'setup', reason: '設定尚未完成', occupied_port: occupied, version: 'fixture', uptime_seconds: 5, settings_pending_apply: false });
      const { context, page, errors } = await fixture(browser, { status });
      await page.goto('http://telebrain.test/?view=settings');
      await page.locator('#port-conflict').waitFor();
      await page.locator('#port-conflict-advanced').click();
      assert.equal(await page.locator('#port-conflict').isVisible(), false);
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), true);
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#port-conflict').isVisible(), false, 'it stays closed');

      occupied = null;
      await page.reload();
      await page.locator('#view-settings nav.side').waitFor();
      await page.waitForTimeout(150);
      assert.equal(await page.locator('#port-conflict').isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('inbox step logs in, waits for the recent dialogs and saves only what it watches', async () => {
      const inbox = inboxServer({ dialogsAfter: 2 });
      const { context, page, calls, errors } = await openInboxStep(browser, inbox);
      assert.deepEqual(await page.locator('#inbox-setup-steps li').evaluateAll(items => items.map(i => [i.dataset.step, i.dataset.state])),
        [['provider', 'done'], ['token', 'done'], ['chats', 'done'], ['start', 'done'], ['inbox', 'current']]);
      const guide = page.locator('#inbox-setup-guide li');
      assert(await guide.count() >= 3 && await guide.count() <= 5, 'three to five instructions');
      assert.equal(await page.locator('#inbox-setup a[href="https://my.telegram.org"]').first().getAttribute('rel'), 'noopener noreferrer');
      assert.equal(await page.locator('#inbox-setup a[href="https://core.telegram.org/api/obtaining_api_id"]').count(), 1);

      await fitsNarrow(page, 'inbox-login');
      await fillInboxAccount(page);
      await page.locator('#inbox-setup-send').click();
      await page.locator('#inbox-setup-code').fill(' 12345 ');
      await page.locator('#inbox-setup-sign-in').click();
      await page.locator('#inbox-setup-dialog-status').filter({ hasText: '正在取得最近對話' }).waitFor();
      assert.equal(await page.locator('#inbox-setup-save').isDisabled(), true, 'nothing is saved while the dialogs load');
      await page.locator('#inbox-setup-dms input[type=checkbox]').first().waitFor();
      assert.deepEqual(await inboxChoices(page), { dms: [['5', '小美', false], ['6', '6', false]], groups: [['-100', '家', false]] });
      assert(inbox.dialogReads >= 3, 'the step waited for the list');
      await page.locator('#inbox-setup-dms input[value="5"]').check();
      await page.locator('#inbox-setup-dms input[value="6"]').check();
      await page.locator('#inbox-setup-groups input[value="-100"]').check();
      await fitsNarrow(page, 'inbox-pick');
      assert.equal(await page.locator('#inbox-setup-advice').isVisible(), true);
      assert.equal(await page.locator('#inbox-setup-advice').isChecked(), true);
      await page.locator('#inbox-setup-save').click();

      await page.locator('#setup-done-next').waitFor();
      assert.deepEqual(calls.map(c => `${c.method} ${c.path}`), ['POST /settings/api/user-client/start', 'POST /settings/api/user-client/code', 'PUT /settings/api/setup/inbox']);
      assert.deepEqual(calls.map(c => c.body), [
        { api_id: 12345, api_hash: 'hash-abc', phone: '+886900000000' }, { code: '12345' },
        { dm_whitelist: [{ chat_id: 5, label: '小美' }, { chat_id: 6 }], group_whitelist: [{ chat_id: -100, label: '家' }], advice_enabled: true },
      ]);
      assert.equal(new URL(page.url()).searchParams.get('setup'), 'done');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('inbox step asks for the two-step verification password before listing dialogs', async () => {
      const inbox = inboxServer({ needPassword: true });
      const { context, page, calls, errors } = await openInboxStep(browser, inbox);
      await fillInboxAccount(page);
      await page.locator('#inbox-setup-send').click();
      await page.locator('#inbox-setup-code').fill('12345');
      await page.locator('#inbox-setup-sign-in').click();
      await page.locator('#inbox-setup-password').waitFor();
      assert.equal(inbox.dialogReads, 0);
      assert.equal(await page.locator('#inbox-setup-save').isVisible(), false);
      await page.locator('#inbox-setup-password').fill(' cloud secret ');
      await page.locator('#inbox-setup-unlock').click();
      await page.locator('#inbox-setup-dms input[value="5"]').waitFor();
      assert.deepEqual(calls.at(-1), { path: '/settings/api/user-client/password', method: 'POST', body: { password: ' cloud secret ' } });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('inbox step keeps the input when a login step is refused', async () => {
      const inbox = inboxServer({ refuse: { start: '連線 Telegram 失敗：timeout', code: '驗證碼無效' } });
      const { context, page, errors } = await openInboxStep(browser, inbox);
      await fillInboxAccount(page);
      await page.locator('#inbox-setup-send').click();
      await page.locator('#inbox-setup-error').filter({ hasText: '連線 Telegram 失敗' }).waitFor();
      assert.equal(await page.locator('#inbox-setup-phone').inputValue(), ' +886900000000 ');
      inbox.refuse.start = '';
      await page.locator('#inbox-setup-send').click();
      await page.locator('#inbox-setup-code').fill('000');
      await page.locator('#inbox-setup-sign-in').click();
      await page.locator('#inbox-setup-error').filter({ hasText: '驗證碼無效' }).waitFor();
      assert.equal(await page.locator('#inbox-setup-code').inputValue(), '000');
      await page.locator('#inbox-setup-restart').click();
      assert.equal(await page.locator('#inbox-setup-phone').isVisible(), true);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('inbox step hides the advice switch for a brain that cannot read inbox content', async () => {
      const inbox = inboxServer({ connected: true, brain: 'agy', stored: { advice_enabled: true } });
      const { context, page, calls, errors } = await openInboxStep(browser, inbox);
      await page.locator('#inbox-setup-dms input[value="5"]').check();
      assert.equal(await page.locator('#inbox-setup-advice').isVisible(), false);
      await page.locator('#inbox-setup-save').click();
      await page.locator('#setup-done-next').waitFor();
      assert.equal(calls.at(-1).body.advice_enabled, false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('skipping the inbox step writes nothing', async () => {
      const inbox = inboxServer({});
      const { context, page, calls, errors } = await openInboxStep(browser, inbox);
      await fillInboxAccount(page);
      await page.locator('#inbox-setup-skip').click();
      await page.locator('#setup-done-next').waitFor();
      assert.deepEqual(calls, []);
      assert.equal(await page.locator('#inbox-setup').isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('inbox step reports dialogs that never arrive and keeps the current whitelist', async () => {
      const inbox = inboxServer({ connected: true, dialogsAfter: 1000, stored: { dm_whitelist: [{ chat_id: 77, label: '舊朋友' }] } });
      const { context, page, calls, errors } = await openInboxStep(browser, inbox);
      await page.locator('#inbox-setup-retry').waitFor();
      assert.match(await page.locator('#inbox-setup-dialog-status').innerText(), /還拿不到最近對話/);
      assert.deepEqual(await inboxChoices(page), { dms: [['77', '舊朋友', true]], groups: [] });
      const reads = inbox.dialogReads;
      inbox.dialogsAfter = 0;
      await page.locator('#inbox-setup-retry').click();
      await page.locator('#inbox-setup-dms input[value="5"]').waitFor();
      assert(inbox.dialogReads > reads);
      await page.locator('#inbox-setup-save').click();
      await page.locator('#setup-done-next').waitFor();
      assert.deepEqual(calls.at(-1).body.dm_whitelist, [{ chat_id: 77, label: '舊朋友' }]);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('inbox step does not save when the current whitelist cannot be read', async () => {
      const inbox = inboxServer({ connected: true });
      const { context, page, calls } = await openInboxStep(browser, inbox);
      await page.locator('#inbox-setup-dms input[value="5"]').waitFor();
      await context.route('http://telebrain.test/settings/api/config', route => route.fulfill({ status: 500, body: '{}' }));
      await page.evaluate(() => openInboxSetup({ origin: 'wizard' }));
      await page.locator('#inbox-setup-dialog-status').filter({ hasText: '讀不到目前的白名單' }).waitFor();
      assert.equal(await page.locator('#inbox-setup-save').isDisabled(), true);
      assert.deepEqual(calls, []);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Re-login after the session expired
    // spectra-scenario: settings-web-ui / Re-login skips stored credentials
    // spectra-scenario: settings-web-ui / Masked api_hash keeps prior value on login start
    await check('inbox reconnect dialog skips the API key, closes after login and keeps the watched chats', async () => {
      const inbox = inboxServer({
        credentials: true,
        stored: { dm_whitelist: [{ chat_id: 5, label: '小美' }, { chat_id: 77, label: '舊朋友' }], group_whitelist: [{ chat_id: -100, label: '家' }], user_client_api_id: 12345, user_client_api_hash: '__MASK__' },
      });
      const { context, page, calls, errors } = await openInboxStep(browser, inbox, 'http://telebrain.test/?view=settings&section=inbox');
      await page.locator('#inbox-disconnected-note').waitFor();
      assert.match(await page.locator('#inbox-disconnected-note').textContent(), /個人帳號已斷線，收件匣暫停收訊/);
      await page.locator('#inbox-disconnected-relogin').click();
      assert.equal(await page.locator('#inbox-connect-overlay').isVisible(), true);
      assert.equal(await page.locator('#inbox-connect-title').textContent(), '重新登入 Telegram');
      await page.locator('#inbox-setup-phone').waitFor();
      assert.equal(await page.locator('#inbox-setup-credentials').isVisible(), false, 'no credential fields are asked');
      assert.equal(await page.locator('#inbox-setup-guide').isVisible(), false);
      assert.deepEqual(await page.locator('#inbox-connect-steps li:visible').allTextContents(), ['手機號碼', '驗證碼']);
      assert.equal(await page.locator('#inbox-setup-skip').innerText(), '取消');
      await page.locator('#inbox-setup-phone').fill('+886900000000');
      await page.locator('#inbox-setup-send').click();
      await page.locator('#inbox-setup-code').fill('12345');
      await page.locator('#inbox-setup-sign-in').click();
      await page.locator('#inbox-connect-overlay').waitFor({ state: 'hidden' });
      assert.deepEqual(calls.map(c => `${c.method} ${c.path}`), ['POST /settings/api/user-client/start', 'POST /settings/api/user-client/code'], 'the whitelist is not written again');
      assert.deepEqual(calls[0].body, { api_id: 12345, api_hash: '__MASK__', phone: '+886900000000' });
      await page.locator('#banner.info').filter({ hasText: '已重新登入' }).waitFor();
      assert.equal(await page.locator('#inbox-disconnected-note').isHidden(), true);
      assert.equal(await page.locator('#user-client-account-value').textContent(), '已連線');
      await page.locator('#tab-inbox-dm').click();
      await page.locator('#inbox-watch-dms .inbox-watch-row[data-chat-id="77"]').waitFor();
      assert.equal(await page.locator('#inbox-watch-count').textContent(), '已勾選 2 個');

      // 更換 API 金鑰 reveals the credential fields and starts them empty
      await page.locator('#tab-inbox-account').click();
      await page.locator('#inbox-change-key').click();
      await page.locator('#inbox-setup-api-id').waitFor();
      assert.equal(await page.locator('#inbox-setup-credentials').isVisible(), true);
      assert.equal(await page.locator('#inbox-setup-api-hash').inputValue(), '');
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#inbox-connect-overlay').isHidden(), true, 'Escape cancels the dialog');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: setup-wizard / Reopen after skipping
    await check('inbox connect dialog logs in, picks chats, saves them and closes', async () => {
      const inbox = inboxServer({});
      const { context, page, calls, errors } = await openInboxStep(browser, inbox, 'http://telebrain.test/?view=settings&section=inbox');
      await page.locator('#tab-inbox-account').click();
      assert.equal(await page.locator('#user-client-account-btn').textContent(), '連接帳號');
      await page.locator('#user-client-account-btn').click();
      assert.equal(await page.locator('#inbox-connect-title').textContent(), '連接 Telegram 個人帳號');
      await page.locator('#inbox-setup-api-id').waitFor();
      assert.deepEqual(await page.locator('#inbox-connect-steps li:visible').allTextContents(), ['取得 API 金鑰', '驗證碼', '選對話']);
      assert.equal(await page.locator('#inbox-connect-steps li[aria-current="step"]').textContent(), '取得 API 金鑰');
      assert.equal(await page.locator('#inbox-setup-credentials').isVisible(), true);
      assert.equal(await page.locator('#inbox-setup').isVisible(), false, 'the page-wide step is not used');
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#inbox-connect-overlay').isHidden(), true);
      assert.equal(calls.length, 0, 'cancelling writes nothing');

      await page.locator('#user-client-account-btn').click();
      await fillInboxAccount(page);
      await page.locator('#inbox-setup-send').click();
      await page.locator('#inbox-connect-steps li[aria-current="step"]').filter({ hasText: '驗證碼' }).waitFor();
      await page.locator('#inbox-setup-code').fill('12345');
      await page.locator('#inbox-setup-sign-in').click();
      await page.locator('#inbox-setup-dms input[value="5"]').waitFor();
      assert.equal(await page.locator('#inbox-connect-steps li[aria-current="step"]').textContent(), '選對話');
      await page.locator('#inbox-setup-dms input[value="5"]').check();
      await page.locator('#inbox-setup-groups input[value="-100"]').check();
      await page.locator('#inbox-setup-save').click();
      await page.locator('#inbox-connect-overlay').waitFor({ state: 'hidden' });
      await page.locator('#banner.info').filter({ hasText: '立即生效' }).waitFor();
      assert.deepEqual(calls.at(-1).body, { dm_whitelist: [{ chat_id: 5, label: '小美' }], group_whitelist: [{ chat_id: -100, label: '家' }], advice_enabled: true });
      assert.equal(await page.evaluate(() => settingsDirty()), false, 'the saved chats are the new baseline');
      await page.locator('#tab-inbox-group').click();
      await page.locator('#inbox-watch-groups .inbox-watch-row[data-chat-id="-100"]').waitFor();
      assert.equal(await page.locator('#inbox-watch-groups .inbox-watch-row[data-chat-id="-100"] input').isChecked(), true);
      assert.equal(await page.locator('#inbox-watch-count').textContent(), '已勾選 1 個');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Wizard inbox step
    await check('wizard inbox step embeds the connection in its card without a dialog', async () => {
      const inbox = inboxServer({});
      const { context, page, errors } = await openInboxStep(browser, inbox);
      assert.equal(await page.locator('#inbox-connect-overlay').isHidden(), true, 'no dialog is opened');
      assert.equal(await page.locator('#inbox-setup #inbox-connect').count(), 1, 'the connection sits inside the step');
      assert.deepEqual(await page.locator('#inbox-connect-steps li').allTextContents(), ['取得 API 金鑰', '驗證碼', '選對話']);
      assert.equal(await page.locator('#inbox-connect-steps li[aria-current="step"]').textContent(), '取得 API 金鑰');
      assert.equal(await page.locator('#inbox-setup-credentials').isVisible(), true, 'the credential fields are in the card');
      assert.equal(await page.locator('#inbox-setup-skip').innerText(), '跳過');
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: settings-web-ui / AI Provider section is distinct from Agent
    await check('AI Provider tabs show install state, instructions, limits and run the handshake', async () => {
      let installed = ['claude-code'];
      const brains = route => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, agents: brainList(installed) }) });
      const { context, page, calls, errors } = await fixture(browser, { models: true, brains });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#view-settings [data-section="models"]').click();
      assert.equal(await page.locator('#view-settings [data-section="models"] .settings-group-label').innerText(), 'AI Provider');
      assert.equal(await page.locator('#settings-detail-title').innerText(), 'AI Provider');
      assert.deepEqual(await page.locator('[data-model-profile-tab]').evaluateAll(nodes => nodes.map(n => [n.dataset.modelProfileTab, n.firstChild.textContent.trim()])),
        [['claude-code', 'Claude Code'], ['cursor', 'Cursor'], ['agy', 'Antigravity'], ['codex', 'Codex']]);
      // spectra-scenario: go-agent-backends / Wizard and AI Provider section
      assert.equal(await page.locator('[data-model-profile="kiro"], [data-model-profile-tab="kiro"], [data-refresh-profile="kiro"]').count(), 0);
      assert.doesNotMatch(await page.locator('[data-section-panel="models"]').innerText(), /kiro/i);
      assert.equal(await page.evaluate(() => 'kiro' in BRAIN_GUIDES), false);
      const state = page.locator('#provider-installed');
      await page.waitForFunction(() => document.getElementById('provider-installed').dataset.installed === 'true');
      const guide = page.locator('#provider-guide');
      const commands = part => page.evaluate(([profile, key]) => BRAIN_GUIDES[profile][key].filter(s => s.command).map(s => s.command), ['claude-code', part]);

      // 已安裝：沒有安裝步驟，登入步驟收合
      assert.equal(await state.innerText(), '已安裝');
      assert.equal(await guide.locator('[data-guide="install"]').count(), 0);
      assert.equal(await guide.locator('details[data-guide="login"]').evaluate(e => e.open), false);
      assert.deepEqual(await guide.locator('details[data-guide="login"] code').allTextContents(), await commands('login'));
      assert.equal(await page.locator('#provider-limit').innerText(), '限制：無。');
      assert.equal(await page.locator('#provider-missing-note').isVisible(), false);
      assert.equal(calls.filter(c => c.path === '/settings/api/setup/agents/check').length, 0, 'opening a tab starts no CLI');

      await page.locator('#provider-recheck').click();
      await page.locator('#provider-check[data-state="passed"]').waitFor();
      assert.deepEqual(calls.filter(c => c.path === '/settings/api/setup/agents/check').map(c => c.body), [{ profile: 'claude-code' }]);

      // 其他分頁各自的限制
      for (const profile of ['cursor', 'agy', 'codex']) {
        await page.locator(`[data-model-profile-tab="${profile}"]`).click();
        assert.equal(await page.locator('#provider-limit').innerText(), `限制：${LIMIT_TEXTS[profile]}。`, profile);
      }

      // 未安裝：安裝與登入步驟都展開，附限制與提示
      await page.locator('[data-model-profile-tab="agy"]').click();
      assert.equal(await state.innerText(), '未安裝');
      assert.equal(await page.locator('#provider-check').isVisible(), false, 'the claude-code handshake result is not shown on agy');
      assert.equal(await guide.locator('[data-guide="install"]').isVisible(), true);
      assert.equal(await guide.locator('details').count(), 0);
      assert.deepEqual(await guide.locator('[data-guide="install"] code, [data-guide="login"] code').allTextContents(),
        await page.evaluate(() => [...BRAIN_GUIDES.agy.install, ...BRAIN_GUIDES.agy.login].filter(s => s.command).map(s => s.command)));
      assert.equal(await page.locator('#provider-limit').innerText(), `限制：${LIMIT_TEXTS.agy}。`);
      assert.match(await page.locator('#provider-missing-note').innerText(), /裝好前無法執行/);
      await page.locator('#provider-recheck').click();
      await page.locator('#provider-check[data-state="missing"]').waitFor();
      assert.equal(calls.filter(c => c.path === '/settings/api/setup/agents/check').length, 1, 'a missing provider gets no handshake');
      assert.equal(await page.locator('.model-catalog-card[data-model-profile="agy"]').isVisible(), true);

      // 重新檢查會重新偵測安裝狀態
      installed = ['claude-code', 'agy'];
      await page.locator('#provider-recheck').click();
      await page.locator('#provider-check[data-state="passed"]').waitFor();
      assert.equal(await state.innerText(), '已安裝');
      assert.equal(await guide.locator('[data-guide="install"]').count(), 0);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('creating an agent from an AI Provider adds an unsaved, named row and leaves the brain alone', async () => {
      const agents = {
        codex: { provider_id: 5, model: null, effort: null, enabled: true, good_at: '' },
        'claude-code': { provider_id: 1, model: null, effort: null, enabled: true, good_at: '' },
      };
      const { context, page, errors } = await fixture(browser, { config: { ...config, brain: { agent: 'codex' }, agents } });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#view-settings [data-section="models"]').click();
      await page.locator(createAgentButton).click();

      assert.equal(await page.locator('[data-section-panel="agents"]').isVisible(), true);
      const added = page.locator('#agent-rows .agent-item-row').first();
      assert.equal(await added.locator('[data-f="name"]').inputValue(), 'claude-code-2');
      assert.equal(await added.locator('[data-f="provider"]').inputValue(), '1');
      assert.equal(await added.locator('[data-f="name"]').isVisible(), true);
      assert.equal(await added.locator('[data-f="name"]').evaluate(e => e === document.activeElement), true);
      assert.equal(await added.locator('label', { hasText: 'AI Provider' }).count(), 1);
      assert.equal(await added.locator('label', { hasText: 'Profile' }).count(), 0);
      assert.equal(await page.locator('#settings-save-bar').isVisible(), true);
      assert.match(await page.locator('#agent-created-note').innerText(), /claude-code-2.*還沒儲存.*助理沒有變/);
      await page.locator('#view-settings [data-section="brain"]').click();
      assert.equal(await page.locator('#agent-created-note').isVisible(), false, 'the note stays in the Agent section');
      assert.equal(await page.locator('#banner').isVisible(), false);
      await page.locator('#view-settings [data-section="agents"]').click();
      assert.equal(await page.locator('#agent-created-note').isVisible(), true);
      assert.deepEqual(await page.evaluate(() => { const c = collect(); return [c.brain.agent, c.agents['claude-code-2']]; }),
        ['codex', { model: null, effort: null, enabled: true, provider_id: 1, good_at: '', id: 0 }]);

      await page.locator('#view-settings [data-section="models"]').click();
      await page.locator(createAgentButton).click();
      assert.equal(await page.locator('#agent-rows .agent-item-row').first().locator('[data-f="name"]').inputValue(), 'claude-code-3');
      await page.locator('#view-settings [data-section="models"]').click();
      await page.locator('[data-model-profile-tab="agy"]').click();
      await page.locator(createAgentButton).click();
      assert.equal(await page.locator('#agent-rows .agent-item-row').first().locator('[data-f="name"]').inputValue(), 'agy');
      await page.locator('#discard-settings').click();
      assert.equal(await page.locator('#agent-created-note').isVisible(), false, 'discarding drops the note with the row');
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: setup-wizard / Add a config folder variable
    await check('AI Provider tab edits environment variables and keeps their values masked', async () => {
      const providers = defaultProviders();
      providers[0].env = { ANTHROPIC_API_KEY: '__KEEP__', OLD_FLAG: '__KEEP__' };
      const agents = namedAgents('claude-code');
      const stored = { ...config, chat: { ...config.chat, allowed: { 123: { user_ids: [123] } } }, providers, agents };
      const { context, page, calls, errors } = await fixture(browser, { config: stored });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#view-settings [data-section="models"]').click();
      const block = page.locator('#provider-launch .provider-item:not([hidden])');
      assert.equal(await block.count(), 1);
      assert.equal(await block.locator('.provider-item-title').innerText(), 'Claude Code');
      const rows = () => block.locator('.provider-env-row').evaluateAll(nodes => nodes.map(node => [node.querySelector('[data-e=name]').value, node.querySelector('[data-e=value]').value, node.querySelector('[data-e=value]').type]));
      assert.deepEqual(await rows(), [['ANTHROPIC_API_KEY', '__KEEP__', 'password'], ['OLD_FLAG', '__KEEP__', 'password']]);
      assert.equal(await block.locator('[data-p=command]').inputValue(), '');
      assert.equal(await block.locator('[data-p=default-args]').isChecked(), true);
      assert.equal(await block.locator('[data-p=args]').isVisible(), false);
      assert.equal(await page.locator('#settings-save-bar').isVisible(), false, 'showing the providers is not a change');

      assert.deepEqual(await block.locator('[data-p=add-env]').evaluate(node => [node.innerText.trim(), node.querySelector('use')?.getAttribute('href')]), ['新增環境變數', '#i-plus']);
      await block.locator('.provider-env-row').nth(1).locator('[data-e=remove]').click();
      await block.locator('[data-p=add-env]').click();
      const added = block.locator('.provider-env-row').nth(1);
      assert.equal(await added.locator('[data-e=name]').evaluate(e => e === document.activeElement), true);
      await added.locator('[data-e=name]').fill('CLAUDE_CONFIG_DIR');
      await added.locator('[data-e=value]').fill('D:\\claude-work');
      assert.equal(await page.locator('#settings-badge-models').isVisible(), true);
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 900 });
        await settleLayout(page);
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `provider editor overflows at ${width}`);
        await page.screenshot({ path: path.join(output, `provider-launch-${width}.png`), fullPage: true });
      }
      await page.setViewportSize({ width: 1280, height: 800 });

      await saveAndApply(page);
      const saved = calls.filter(c => c.path === '/settings/api/config').at(-1).body;
      assert.deepEqual(saved.providers[0], { id: 1, kind: 'claude-code', name: 'Claude Code', command: '', args: null, env: { ANTHROPIC_API_KEY: '__KEEP__', CLAUDE_CONFIG_DIR: 'D:\\claude-work' } });
      assert.deepEqual(saved.providers.slice(1), providers.slice(1));
      assert.deepEqual(await rows(), [['ANTHROPIC_API_KEY', '__KEEP__', 'password'], ['CLAUDE_CONFIG_DIR', '__KEEP__', 'password']], 'a saved value is shown masked');
      assert.equal(await page.locator('#settings-save-bar').isVisible(), false);
      assert.equal(await page.locator('#settings-badge-models').isHidden(), true, 'the saved change is applied');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('AI Provider launch settings keep default, empty and custom args apart', async () => {
      const providers = defaultProviders();
      providers[1].args = [];
      providers[3].command = 'codex-work';
      providers[3].args = ['acp', ' spaced ', ''];
      const stored = { ...config, chat: { ...config.chat, allowed: { 123: { user_ids: [123] } } }, providers, agents: namedAgents('claude-code') };
      const { context, page, errors } = await fixture(browser, { config: stored });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#view-settings [data-section="models"]').click();
      const collected = () => page.evaluate(() => collect().providers.map(provider => [provider.name, provider.command, provider.args]));
      assert.deepEqual((await collected()).slice(0, 4), [['Claude Code', '', null], ['Cursor', '', []], ['Antigravity', '', null], ['Codex', 'codex-work', ['acp', ' spaced ', '']]], 'untouched args are sent back as stored');
      await page.locator('[data-model-profile-tab="cursor"]').click();
      const block = page.locator('#provider-launch .provider-item:not([hidden])');
      assert.equal(await block.locator('[data-p=default-args]').isChecked(), false);
      assert.equal(await block.locator('[data-p=args]').inputValue(), '');

      await block.locator('[data-p=default-args]').check();
      assert.deepEqual((await collected())[1], ['Cursor', '', null]);
      await block.locator('[data-p=default-args]').uncheck();
      await block.locator('[data-p=args]').fill('acp\n\n--model auto\n');
      await block.locator('[data-p=command]').fill('  D:\\tools\\agent.cmd  ');
      assert.deepEqual((await collected())[1], ['Cursor', 'D:\\tools\\agent.cmd', ['acp', '--model auto']]);
      await page.locator('#discard-settings').click();
      assert.deepEqual((await collected())[1], ['Cursor', '', []]);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('AI Provider tab refuses to save two variables with one name', async () => {
      const stored = { ...config, chat: { ...config.chat, allowed: { 123: { user_ids: [123] } } }, agents: namedAgents('claude-code') };
      const { context, page, calls, errors } = await fixture(browser, { config: stored });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#view-settings [data-section="models"]').click();
      await page.locator('[data-model-profile-tab="codex"]').click();
      const block = page.locator('#provider-launch .provider-item:not([hidden])');
      for (const [index, name] of ['CODEX_HOME', 'codex_home'].entries()) {
        await block.locator('[data-p=add-env]').click();
        await block.locator('.provider-env-row').nth(index).locator('[data-e=name]').fill(name);
        await block.locator('.provider-env-row').nth(index).locator('[data-e=value]').fill('value-' + index);
      }
      await page.locator('[data-model-profile-tab="claude-code"]').click();
      await page.locator('#view-settings [data-section="chat"]').click();

      await page.locator('#save').click();
      await page.locator('#banner.error').filter({ hasText: 'Codex 的環境變數「codex_home」重複了' }).waitFor();
      assert.deepEqual(calls.filter(c => c.path === '/settings/api/config'), []);
      assert.equal(await page.locator('[data-section-panel="models"]').isVisible(), true);
      assert.equal(await block.locator('.provider-env-row').count(), 2, 'the tab with the repeated name is shown');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: setup-wizard / Agent picks a provider
    await check('agent editor chooses a provider by name and each provider of a kind can create an agent', async () => {
      const providers = [...defaultProviders(), { id: 6, kind: 'claude-code', name: 'Claude Code (2)', command: 'claude-work', args: null, env: {} }];
      const stored = { ...config, chat: { ...config.chat, allowed: { 123: { user_ids: [123] } } }, providers, agents: namedAgents('claude-code') };
      const { context, page, calls, errors } = await fixture(browser, { config: stored });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#view-settings [data-section="agents"]').click();
      const row = page.locator('#agent-rows .agent-item-row').first();
      await editAgentField(row, 'AI Provider');
      const select = row.locator('[data-f=provider]');
      assert.deepEqual(await select.locator('option').evaluateAll(nodes => nodes.map(o => [o.value, o.textContent])),
        [['1', 'Claude Code'], ['2', 'Cursor'], ['3', 'Antigravity'], ['5', 'Codex'], ['6', 'Claude Code (2)']]);
      await select.selectOption('6');
      assert.equal(await row.locator('[data-show="provider"]').textContent(), 'Claude Code (2)');
      await saveAndApply(page);
      assert.equal(calls.filter(c => c.path === '/settings/api/config').at(-1).body.agents['claude-code'].provider_id, 6);

      await page.locator('#view-settings [data-section="models"]').click();
      const shown = page.locator('#provider-launch .provider-item:not([hidden])');
      assert.deepEqual(await shown.locator('.provider-item-title').allInnerTexts(), ['Claude Code', 'Claude Code (2)']);
      assert.match(await page.locator('#provider-default-note').innerText(), /以「Claude Code」為準/);
      await shown.nth(1).locator('[data-p=create-agent]').click();
      assert.deepEqual(await page.evaluate(() => collect().agents['claude-code-2']), { model: null, effort: null, enabled: true, provider_id: 6, good_at: '', id: 0 });
      assert.match(await page.locator('#agent-created-note').innerText(), /使用 Claude Code \(2\) 的 Agent「claude-code-2」/);
      await page.locator('#view-settings [data-section="models"]').click();
      await page.locator('[data-model-profile-tab="agy"]').click();
      assert.equal(await page.locator('#provider-default-note').isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('setup wizard saves the brain on the default provider of the chosen kind', async () => {
      const providers = [...defaultProviders(), { id: 6, kind: 'claude-code', name: 'Claude Code (2)', command: 'claude-work', args: null, env: {} }];
      const preset = await openSetup(browser, { config: { ...blankConfig, providers, brain: { agent: 'main' }, agents: { main: { provider_id: 6, model: null, effort: null, enabled: true, good_at: '' } } } });
      await preset.page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      assert.equal(await preset.page.evaluate(() => collect().agents.main.provider_id), 6, 'showing the stored brain changes nothing');
      await preset.page.locator('#setup-brain-list input[value="cursor"]').check();
      assert.deepEqual(await preset.page.evaluate(() => { const c = collect(); return [c.brain.agent, c.agents.cursor.provider_id, c.agents.main.provider_id]; }), ['cursor', 2, 6]);
      await preset.page.locator('#setup-brain-list input[value="claude-code"]').check();
      assert.deepEqual(await preset.page.evaluate(() => { const c = collect(); return [c.brain.agent, c.agents.main.provider_id, c.providers.length]; }), ['main', 1, 5]);
      await preset.context.close();
    });

    await check('inbox step reads the brain kind from the provider of the brain agent', async () => {
      for (const [providerId, offered] of [[1, true], [5, true], [3, false]]) {
        const inbox = inboxServer({ connected: true });
        inbox.config.brain = { agent: 'main' };
        inbox.config.agents = { main: { provider_id: providerId, model: null, effort: null, enabled: true, good_at: '' } };
        const { context, page, errors } = await openInboxStep(browser, inbox);
        await page.locator('#inbox-setup-dms input[value="5"]').waitFor();
        assert.equal(await page.locator('#inbox-setup-advice').isVisible(), offered, `provider ${providerId}`);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });
    // spectra-scenario: settings-web-ui / Opening Models section loads Claude Code list automatically
    // spectra-scenario: settings-web-ui / CLI-backed profile shows its cached list
    // spectra-scenario: settings-web-ui / Refresh button shows loading state
    await check('models section displays profile tabs, default enabled filter, search, refresh, toggle flash, and error retention', async () => {
      const requests = [];
      const { context, page } = await fixture(browser);

      let agyModels = [
        { id: 'agy-enabled', label: '啟用模型', source: 'cli', enabled: true },
        { id: 'agy-disabled', label: '停用模型', source: 'cli', enabled: false },
      ];
      let agyShouldFail = false;
      let holdRefresh = null;

      await context.route('**/api/models*', async route => {
        const url = new URL(route.request().url());
        const profile = url.searchParams.get('profile');
        const refresh = url.searchParams.get('refresh');
        requests.push({ profile, refresh });
        if (refresh === '1' && holdRefresh) await holdRefresh;

        if (profile === 'claude-code') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({ ok: true, models: [{ id: 'claude-haiku', label: 'Haiku', source: 'seed', enabled: true }] })
          });
        }
        if (profile === 'agy') {
          if (agyShouldFail) {
            return route.fulfill({
              contentType: 'application/json',
              body: JSON.stringify({ ok: false, error: '自訂指令失敗' })
            });
          }
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({ ok: true, models: agyModels })
          });
        }
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({ ok: true, models: [] })
        });
      });

      let togglePayload = null;
      await context.route('**/api/models/toggle', async route => {
        togglePayload = JSON.parse(route.request().postData());
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({ ok: true })
        });
      });

      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="models"]').click();

      // 1. Claude Code loads automatically, agy is fetched only when its tab is shown
      await page.waitForSelector('.models-tablist');
      assert(requests.some(r => r.profile === 'claude-code' && !r.refresh), 'claude-code fetched without refresh');
      assert(!requests.some(r => r.profile === 'agy'), 'agy not fetched before its tab is shown');
      assert.equal(requests.filter(r => r.profile === 'claude-code').length, 1, 'claude-code fetched once');

      // 2. Select agy tab: the cached list appears without pressing refresh, and no refresh=1 request is made
      const agyTab = page.locator('[data-model-profile-tab="agy"]');
      await agyTab.click();
      const agyCard = page.locator('.model-catalog-card[data-model-profile="agy"]');
      assert(!await agyCard.isHidden());
      await agyCard.locator('.model-item-row').filter({ hasText: 'agy-enabled' }).waitFor();
      assert(requests.some(r => r.profile === 'agy' && !r.refresh), 'agy cache requested without refresh');
      assert(!requests.some(r => r.profile === 'agy' && r.refresh), 'no refresh=1 request for agy yet');
      await agyTab.click();
      await page.locator('[data-model-profile-tab="claude-code"]').click();
      await agyTab.click();
      assert.equal(requests.filter(r => r.profile === 'agy').length, 1, 'agy cache requested once, not on every tab switch');
      for (const profile of ['cursor', 'codex']) {
        await page.locator('[data-model-profile-tab="' + profile + '"]').click();
        const card = page.locator('.model-catalog-card[data-model-profile="' + profile + '"]');
        await card.locator('.model-catalog-empty').filter({ hasText: '目前沒有模型' }).waitFor();
        assert(requests.some(r => r.profile === profile && !r.refresh), profile + ' cache requested without refresh');
        assert(!requests.some(r => r.profile === profile && r.refresh), profile + ' not refreshed');
      }
      await agyTab.click();

      // 3. Refresh agy models: the control is disabled and shows a loading state until the request completes
      const refreshBtn = agyCard.locator('[data-refresh-profile="agy"]');
      let releaseRefresh;
      holdRefresh = new Promise(resolve => { releaseRefresh = resolve; });
      await refreshBtn.click();
      await page.waitForFunction(() => document.querySelector('[data-refresh-profile="agy"]').disabled);
      assert.equal(await refreshBtn.getAttribute('aria-label'), '刷新中…');
      assert(requests.some(r => r.profile === 'agy' && r.refresh === '1'), 'agy refresh requested');
      releaseRefresh();
      await page.waitForFunction(() => !document.querySelector('[data-refresh-profile="agy"]').disabled);
      holdRefresh = null;

      // 4. Default: only enabled model is listed
      await agyCard.locator('.model-item-row').filter({ hasText: 'agy-enabled' }).waitFor();
      assert(await agyCard.locator('.model-item-row').filter({ hasText: 'agy-enabled' }).isVisible());
      assert(!await agyCard.locator('.model-item-row').filter({ hasText: 'agy-disabled' }).isVisible());
      assert.equal((await agyTab.textContent()).trim(), 'Antigravity', 'the tab shows no model count');
      assert.match(await agyCard.locator('.model-summary').textContent(), /1 \/ 2/);

      // 5. Show all toggle
      const showAllBtn = agyCard.locator('.model-show-all');
      await showAllBtn.click();
      assert(await agyCard.locator('.model-item-row').filter({ hasText: 'agy-enabled' }).isVisible());
      const disabledRow = agyCard.locator('.model-item-row').filter({ hasText: 'agy-disabled' });
      assert(await disabledRow.isVisible());
      assert.match(await disabledRow.textContent(), /停用/);

      // 6. Search
      await showAllBtn.click(); // turn off show all
      assert(!await disabledRow.isVisible());
      const searchInput = agyCard.locator('.model-search');
      await searchInput.fill('disabled');
      assert(await disabledRow.isVisible());
      assert(!await agyCard.locator('.model-item-row').filter({ hasText: 'agy-enabled' }).isVisible());
      await searchInput.fill('');

      // 7. Toggle model and flash "已生效"
      await showAllBtn.click(); // turn on show all
      const checkbox = disabledRow.locator('input[type="checkbox"]');
      await checkbox.click();
      await disabledRow.locator('.model-flash').waitFor({ state: 'visible' });
      assert.deepEqual(togglePayload, { profile: 'agy', model_id: 'agy-disabled', enabled: true });
      assert(await disabledRow.locator('.model-flash').isVisible());
      assert.equal(await disabledRow.locator('.model-flash').textContent(), '已生效');
      assert.equal((await agyTab.textContent()).trim(), 'Antigravity', 'the tab shows no model count');
      assert.match(await agyCard.locator('.model-summary').textContent(), /2 \/ 2/);

      // 8. Failed refresh keeps previous list and displays error
      agyShouldFail = true;
      await refreshBtn.click();
      await agyCard.locator('.model-catalog-error').waitFor({ state: 'visible' });
      assert(await disabledRow.isVisible(), 'previous list retained on failure');
      assert(await agyCard.locator('.model-catalog-error').isVisible());
      assert.match(await agyCard.locator('.model-catalog-error').textContent(), /自訂指令失敗/);

      // 9. Second refresh succeeds: error block is cleared/hidden and list updates
      agyShouldFail = false;
      agyModels = [
        { id: 'agy-new', label: '新模型', source: 'cli', enabled: true },
      ];
      await refreshBtn.click();
      await agyCard.locator('.model-item-row').filter({ hasText: 'agy-new' }).waitFor();
      assert(!await agyCard.locator('.model-catalog-error').isVisible(), 'error hidden on successful refresh');
      assert.equal(await agyCard.locator('.model-catalog-error').textContent(), '');

      // 10. Failed toggle restores checkbox and shows error
      let toggleShouldFail = true;
      await context.route('**/api/models/toggle', async route => {
        if (toggleShouldFail) {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({ ok: false, error: '勾選模型失敗' })
          });
        }
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({ ok: true })
        });
      });
      const newRow = agyCard.locator('.model-item-row').filter({ hasText: 'agy-new' });
      const newCheckbox = newRow.locator('input[type="checkbox"]');
      assert.equal(await newCheckbox.isChecked(), true);
      await newCheckbox.click();
      await agyCard.locator('.model-catalog-error').waitFor({ state: 'visible' });
      assert.equal(await newCheckbox.isChecked(), true, 'checkbox restored to true on toggle failure');
      assert.match(await agyCard.locator('.model-catalog-error').textContent(), /勾選模型失敗/);

      await context.close();
    });

    // spectra-scenario: settings-web-ui / Tab labels carry no count
    await check('models tab labels show only the profile name while the summary shows enabled / total', async () => {
      const { context, page } = await fixture(browser);
      const models = Array.from({ length: 13 }, (_, i) => ({ id: 'claude-m' + i, label: 'M' + i, source: 'seed', enabled: true }));
      await context.route('**/api/models*', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, models }),
      }));

      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="models"]').click();
      const card = page.locator('.model-catalog-card[data-model-profile="claude-code"]');
      await card.locator('.model-item-row').first().waitFor();

      assert.equal((await page.locator('[data-model-profile-tab="claude-code"]').textContent()).trim(), 'Claude Code');
      assert.equal(await page.locator('.models-tab-count').count(), 0, 'no count element in any tab');
      assert.match(await card.locator('.model-summary').textContent(), /已啟用 13 \/ 13/);

      await context.close();
    });

    // spectra-scenario: control-console-shell / Empty due date
    // spectra-scenario: control-console-shell / Filled field keeps the browser format
    // spectra-scenario: control-console-shell / Script-created field
    await check('empty date and time fields show Chinese placeholders and keep the browser format when filled', async () => {
      const { context, page } = await fixture(browser);
      const shown = (selector, pseudo) => page.locator(selector).evaluate((node, name) => getComputedStyle(node, name).content, pseudo);

      // 待辦編輯器的期限日期：空白顯示「年/月/日」
      assert.equal(await shown('#todo-editor-due-date', '::before'), '"年/月/日"');
      assert.equal(await shown('#todo-editor-start', '::before'), '"年/月/日 --:--"');

      // 有值：提示隱藏、瀏覽器格式顯示；清空後提示回來（程式寫入 value 也要同步）
      await page.locator('#todo-editor-due-date').evaluate(node => { node.value = '2026-12-05'; });
      assert.notEqual(await shown('#todo-editor-due-date', '::before'), '"年/月/日"');
      await page.locator('#todo-editor-due-date').evaluate(node => { node.value = ''; });
      assert.equal(await shown('#todo-editor-due-date', '::before'), '"年/月/日"');

      // 腳本建立的欄位：排程規則編輯器（日期空白、時間 09:00）與動態加入的 datetime-local
      await page.evaluate(() => {
        const host = document.createElement('div');
        host.id = 'placeholder-probe';
        document.body.append(host);
        renderScheduleRuleEditor(host, { prefix: 'probe', cron: '0 9 * * *', is_recurring: true });
        const dateTime = document.createElement('input');
        dateTime.type = 'datetime-local';
        dateTime.id = 'probe-datetime';
        host.append(dateTime);
      });
      assert.equal(await shown('#probe-date', '::before'), '"年/月/日"');
      assert.equal(await shown('#probe-datetime', '::before'), '"年/月/日 --:--"');
      assert.notEqual(await shown('#probe-once-time', '::before'), '"--:--"', 'rule time field keeps its value');
      await page.locator('#probe-once-time').evaluate(node => { node.value = ''; });
      assert.equal(await shown('#probe-once-time', '::before'), '"--:--"');
      assert.equal(await page.locator('#probe-once-time').evaluate(node => node.value), '', 'value unchanged');

      await page.locator('#placeholder-probe').screenshot({ path: path.join(output, 'date-placeholder.png') });

      // 使用者輸入與聚焦
      await page.locator('#probe-repeat').selectOption('once');
      await page.locator('#probe-date').fill('2026-12-05');
      assert.notEqual(await shown('#probe-date', '::before'), '"年/月/日"');
      assert.equal(await page.locator('#probe-date').evaluate(node => node.value), '2026-12-05');
      await page.locator('#probe-datetime').focus();
      assert.notEqual(await shown('#probe-datetime', '::before'), '"年/月/日 --:--"', 'focused field shows the browser format');
      await page.locator('#probe-datetime').evaluate(node => node.blur());
      assert.equal(await shown('#probe-datetime', '::before'), '"年/月/日 --:--"');

      await context.close();
    });

    // spectra-scenario: settings-web-ui / Count changes across groups
    await check('readfirst save bar counts fields across groups and discards or saves all', async () => {
      const { context, page, calls } = await fixture(browser);
      assert.equal(await page.locator('#settings-save-bar').count(), 1, 'detail column includes a conditional save bar');
      assert(!await page.locator('#settings-save-bar').isVisible());
      await modifyField(page, '[id="f-chat.admin_id"]', '456');
      await page.locator('[data-section="system"]').click();
      await modifyField(page, '[id="f-mcp.port"]', '9876');
      assert.match(await page.locator('#settings-change-count').textContent(), /^有 2 項變更尚未套用/);
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').textContent(), '未套用');
      assert.equal(await page.locator('[data-section="system"] .settings-badge').textContent(), '未套用');
      await page.locator('#discard-settings').click();
      assert.equal(await page.locator('[id="f-chat.admin_id"]').inputValue(), '123');
      assert.equal(await page.locator('[id="f-mcp.port"]').inputValue(), '8765');
      assert(!await page.locator('#settings-save-bar').isVisible());
      await modifyField(page, '[id="f-mcp.port"]', '9876');
      await saveAndApply(page);
      assert.equal(lastConfigCall(calls).body.mcp.port, 9876);
      assert.equal(lastConfigCall(calls).body.chat.admin_id, 123);
      await context.close();
    });

    await check('logs section has no second title under the section heading and keeps its notice and text', async () => {
      const { context, page } = await fixture(browser);
      await page.goto('http://telebrain.test/?view=settings&section=logs');
      await page.locator('#view-logs').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#settings-detail-title').textContent(), '日誌');
      assert.equal(await page.locator('#settings-effect').textContent(), '立即生效');
      assert.equal(await page.locator('#view-logs > h1').count(), 0);
      assert.equal(await page.locator('#view-logs h1, #view-logs h2').count(), 0);
      assert.equal(await page.locator('#log-notice').count(), 1);
      assert.equal(await page.locator('#log-text').isVisible(), true);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Search a field
    await check('readfirst groups have summaries, ordered headings, search, and effects', async () => {
      const { context, page, errors } = await fixture(browser, {
        config: {
          ...config,
          chat: { ...config.chat, allowed: { '-456': { label: '主要群組' } } },
          agents: { '審查員': { provider_id: 1, model: null, effort: null, enabled: true, good_at: 'code review' } },
        }
      });
      assert.deepEqual(await page.locator('.settings-group-heading').allTextContents(), ['AI', 'Telegram', '待辦', '系統']);
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['ai-overview', 'models', 'agents', 'brain', 'external-ai', 'chat', 'inbox', 'miniapp', 'todo-types', 'system', 'scheduler', 'logs', 'features', 'updates']);
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]').allInnerTexts().then(texts => texts.map(text => text.split('\n')[0].replace(/\s*未套用\s*$/, ''))), ['AI 總覽', 'AI Provider', 'Agent', '助理', '外部 AI 連線', '聊天', '收件匣', '手機 Mini App', '待辦類型', '連線與連接埠', '排程器', '日誌', '實驗功能', '更新']);
      assert.match(await page.locator('[data-section="chat"] .settings-summary').textContent(), /主場 -456/);
      assert.match(await page.locator('[data-section="system"] .settings-summary').textContent(), /127\.0\.0\.1:8765/);
      assert.match(await page.locator('[data-section="scheduler"] .settings-summary').textContent(), /秒輪詢 · 台灣時間/);

      // Search field name
      await page.locator('#settings-search').fill('摘要時間');
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['inbox']);
      await page.locator('[data-section="inbox"]').click();
      assert(await page.locator('[id="f-inbox.digest_times"]').evaluate(e => e.closest('.row').classList.contains('search-match')));

      // Search allowed chat label
      await page.locator('#settings-search').fill('主要群組');
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['chat']);

      // Search agent name
      await page.locator('#settings-search').fill('審查員');
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['agents']);

      // Search agent good_at
      await page.locator('#settings-search').fill('review');
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['agents']);

      await page.locator('#settings-search').fill('');
      assert.equal(await page.locator('#view-settings nav.side [data-section]:visible').count(), 14);
      await page.locator('[data-section="models"]').click();
      assert.equal(await page.locator('#settings-effect').textContent(), '重啟後生效');
      assert.equal(await page.locator('#settings-effect-note').textContent(), '模型勾選即時生效；啟動設定要儲存並套用');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Digest times editable in UI
    await check('readfirst inbox digest rows cover text edits and the account tab has no credential rows', async () => {
      const { context, page, calls } = await fixture(browser);
      await page.locator('[data-section="inbox"]').click();
      await page.locator('#tab-inbox-digest').click();

      const digestRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-inbox.digest_times"]') });
      await digestRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-inbox.digest_times"]').fill('09:00, 18:00');
      await digestRow.locator('.readfirst-confirm').click();
      assert.equal(await digestRow.locator('.readfirst-value').textContent(), '09:00, 18:00');

      assert.equal(await page.locator('[id^="f-inbox.todo_"]').count(), 0, 'no todo destination field');
      assert.equal(await page.locator('#todo-mcp-fields').count(), 0, 'no todo destination fields box');
      assert.equal(await page.getByText('待辦目的地').count(), 0, 'no todo destination heading');

      // credentials and the watched chats are not rows of the settings form
      assert.equal(await page.locator('.readfirst-row').filter({ has: page.locator('[id="f-uc.api_id"]') }).count(), 0);
      assert.equal(await page.locator('.readfirst-row').filter({ has: page.locator('[id="f-uc.api_hash"]') }).count(), 0);
      assert.equal(await page.locator('.readfirst-row').filter({ has: page.locator('#dm-whitelist-rows') }).count(), 0);

      await saveAndApply(page);
      const lastCall = lastConfigCall(calls).body;
      assert.deepEqual(lastCall.inbox.digest_times, ['09:00', '18:00']);
      assert.deepEqual(Object.keys(lastCall.inbox).filter(key => key.startsWith('todo_')), [], 'the saved settings carry no todo destination key');

      await context.close();
    });
    // spectra-scenario: settings-web-ui / Overview reflects install state
    await check('AI overview shows install state of each provider and links to its section', async () => {
      const brains = route => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, agents: brainList(['claude-code']) }) });
      const { context, page, errors } = await fixture(browser, { models: true, brains });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="ai-overview"]').click();
      await page.waitForFunction(() => document.querySelector('#ai-providers-list [data-provider-id="1"] .ai-install-badge')?.dataset.installed === 'true');
      const rows = await page.locator('#ai-providers-list li').evaluateAll(nodes => nodes.map(n => [n.querySelector('.ai-provider-name').textContent, n.querySelector('.ai-install-badge').textContent]));
      assert.deepEqual(rows.slice(0, 2), [['Claude Code', '已安裝'], ['Cursor', '未安裝']]);
      assert.equal(await page.locator('#settings-effect').textContent(), '立即生效');
      assert.match(await page.locator('#ai-brain-agent').textContent(), /cursor|claude-code/);
      await page.locator('[data-goto-section="models"]').first().click();
      assert.equal(await page.locator('[data-section-panel="models"]').isVisible(), true);
      assert.equal(new URL(page.url()).searchParams.get('section'), 'models');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Unapplied brain change
    await check('changing the salutation marks the brain menu item and shows the bar', async () => {
      const { context, page } = await fixture(browser);
      await page.locator('[data-section="brain"]').click();
      assert.equal(await page.locator('#settings-save-bar').isHidden(), true);
      assert.equal(await page.locator('#settings-badge-brain').isHidden(), true);
      await modifyField(page, '[id="f-brain.operator_salutation"]', '老闆');
      assert.equal(await page.locator('#settings-badge-brain').isHidden(), false);
      assert.equal((await page.locator('#settings-save-bar button').allTextContents()).join('|'), '放棄|儲存|儲存並套用');
      assert.equal(await page.locator('#settings-effect').textContent(), '重啟後生效');
      await page.locator('#discard-settings').click();
      assert.equal(await page.locator('#settings-badge-brain').isHidden(), true);
      await context.close();
    });

    await check('each settings section states when its changes take effect', async () => {
      const { context, page } = await fixture(browser);
      const expected = { 'ai-overview': '立即生效', models: '重啟後生效', agents: '重啟後生效', brain: '重啟後生效', chat: '重啟後生效', 'todo-types': '立即生效', system: '重啟後生效', scheduler: '重啟後生效', logs: '立即生效' };
      for (const [section, label] of Object.entries(expected)) {
        await page.locator(`[data-section="${section}"]`).click();
        assert.equal(await page.locator('#settings-effect').textContent(), label, section);
      }
      await page.locator('[data-section="inbox"]').click();
      assert.equal(await page.locator('#settings-effect').textContent(), '立即生效');
      await page.locator('#tab-inbox-digest').click();
      assert.equal(await page.locator('#settings-effect').textContent(), '重啟後生效');
      await context.close();
    });

    await check('settings checkboxes sit at the right of their row', async () => {
      const { context, page } = await fixture(browser, { userClientConnected: true, recentDialogs: [] });
      let seen = 0;
      const misplaced = [];
      for (const section of ['chat', 'inbox', 'brain', 'system', 'scheduler']) {
        await page.locator(`[data-section="${section}"]`).click();
        const result = await page.evaluate(() => {
          const inputs = [...document.querySelectorAll('#view-settings .row input[type="checkbox"]')].filter(input => input.offsetParent !== null);
          return { seen: inputs.length, left: inputs.filter(input => input.getBoundingClientRect().right < input.closest('.row').getBoundingClientRect().left + input.closest('.row').getBoundingClientRect().width / 2).map(input => input.id) };
        });
        seen += result.seen;
        misplaced.push(...result.left);
      }
      assert(seen > 0, 'at least one checkbox row is checked');
      assert.deepEqual(misplaced, []);
      await context.close();
    });
    // spectra-scenario: settings-web-ui / Heartbeat moved
    // spectra-scenario: settings-web-ui / Stored values are shown
    // spectra-scenario: settings-web-ui / Brain section opens the briefing editor
    await check('brain briefing dialog, system rows and the heartbeat in the automation tool save together', async () => {
      const { context, page, calls } = await fixture(browser, {
        config: {
          ...config,
          brain: { ...config.brain, briefing: '第一行\n第二行\n第三行\n第四行\n第五行' },
          heartbeat: { enabled: true, interval_minutes: 15, active_hours: '09:00-22:00' },
        }
      });

      // 1. Brain section: the briefing opens in its own editor
      await page.locator('[data-section="brain"]').click();
      assert.equal(await page.locator('[id="f-brain.briefing"]').isVisible(), false, 'briefing text stays closed until asked for');
      await page.locator('#brain-briefing-open').click();
      assert.equal(await page.locator('[id="f-brain.briefing"]').inputValue(), '第一行\n第二行\n第三行\n第四行\n第五行');
      await page.locator('#load-brain-briefing-default').click();
      assert.equal(await page.locator('[id="f-brain.briefing"]').inputValue(), '預設工作指示');
      await page.locator('#brain-briefing-close').click();
      assert.equal(await page.locator('#brain-briefing-overlay').isVisible(), false);
      assert.equal(await page.locator('#settings-badge-brain').isHidden(), false, 'marked as unapplied after loading defaults');
      assert.match(await page.locator('#settings-change-count').textContent(), /有 1 項變更尚未套用/);

      // The brain section holds no heartbeat field
      assert.equal(await page.locator('[data-section-panel="brain"] [id^="f-heartbeat"]').count(), 0);
      assert.equal(await page.locator('#brain-current').innerText(), 'cursor / cursor-model');

      // 2. System section
      await page.locator('[data-section="system"]').click();
      const portRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-mcp.port"]') });
      assert.equal(await portRow.locator('.readfirst-value').textContent(), '8765');
      await portRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-mcp.port"]').fill('9999');
      await portRow.locator('.readfirst-confirm').click();
      assert.equal(await portRow.locator('.readfirst-value').textContent(), '9999');

      // 3. The heartbeat is a section of the automation tool
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.locator('#automation-side [data-automation="heartbeat"]').click();
      assert.equal(await page.locator('#automation-summary-heartbeat').textContent(), '每 15 分鐘');
      assert.equal(await page.locator('[id="f-heartbeat.enabled"]').isChecked(), true);
      assert.equal(await page.locator('[id="f-heartbeat.interval_minutes"]').inputValue(), '15');
      assert.equal(await page.locator('[id="f-heartbeat.active_hours"]').inputValue(), '09:00-22:00');
      assert.equal(await page.locator('#automation-heartbeat .settings-effect').textContent(), '重啟後生效');
      assert.equal(await page.locator('#heartbeat-save-bar').isVisible(), true, 'the unapplied changes show here too');
      await page.locator('[id="f-heartbeat.interval_minutes"]').fill('20');
      assert.equal(await page.locator('#automation-summary-heartbeat').textContent(), '每 20 分鐘');
      assert.equal(await page.locator('#automation-badge-heartbeat').isHidden(), false);

      // Save all and check payload
      await page.locator('#heartbeat-save').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('heartbeat-save-bar').hidden);
      const lastCall = lastConfigCall(calls).body;
      assert.equal(lastCall.brain.briefing, '預設工作指示');
      assert.equal(lastCall.mcp.port, 9999);
      assert.equal(lastCall.heartbeat.interval_minutes, 20);

      await context.close();
    });

    // spectra-scenario: settings-web-ui / Enabling the heartbeat persists
    // spectra-scenario: settings-web-ui / Malformed active hours are reported
    await check('heartbeat section saves the toggle and reports malformed active hours without applying', async () => {
      let refuse = true;
      const { context, page, calls, errors } = await fixture(browser, {
        config: { ...config, heartbeat: { enabled: false, interval_minutes: 30, active_hours: '' } },
        write: route => {
          if (refuse && route.request().url().endsWith('/config')) return route.fulfill({ status: 422, contentType: 'application/json', body: '{"ok":false,"errors":[{"field":"heartbeat.active_hours","message":"活躍時段格式不正確"}]}' });
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        },
      });
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.locator('#automation-side [data-automation="heartbeat"]').click();
      assert.equal(await page.locator('[id="f-heartbeat.enabled"]').isChecked(), false);
      await page.locator('[id="f-heartbeat.enabled"]').check();
      await page.locator('[id="f-heartbeat.active_hours"]').fill('25:00-26:00');
      await page.locator('#heartbeat-save').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => !document.getElementById('heartbeat-save').disabled);
      assert.equal(await page.locator('[id="f-heartbeat.active_hours"]').getAttribute('aria-invalid'), 'true');
      assert.equal(calls.filter(c => c.path === '/settings/api/apply').length, 0, 'nothing is applied after a field error');
      refuse = false;
      await page.locator('[id="f-heartbeat.active_hours"]').fill('08:00-23:00');
      await page.locator('#heartbeat-save').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('heartbeat-save-bar').hidden);
      assert.deepEqual([lastConfigCall(calls).body.heartbeat.enabled, lastConfigCall(calls).body.heartbeat.active_hours], [true, '08:00-23:00']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: heartbeat / Existing installation is not switched on
    // spectra-scenario: heartbeat / Prompt turns on the defaults
    await check('heartbeat upgrade prompt shows for an existing installation and turns on the default checks without saving', async () => {
      const { context, page, calls } = await fixture(browser, {
        config: { ...config, heartbeat: { enabled: false, interval_minutes: 60, active_hours: '20:00-23:00' } },
      });
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.locator('#automation-side [data-automation="heartbeat"]').click();

      assert.equal(await page.locator('#heartbeat-upgrade').isVisible(), true, 'the prompt is shown');
      assert.equal(await page.locator('[id="f-heartbeat.enabled"]').isChecked(), false, 'the stored switch is not changed');
      assert.deepEqual(await page.locator('.heartbeat-check input').evaluateAll(inputs => inputs.map(input => input.id.replace('f-heartbeat.check_', ''))), ['due', 'inbox', 'stuck', 'briefing'], 'four checks, no calendar preview');
      for (const name of ['due', 'inbox', 'stuck', 'briefing']) assert.equal(await page.locator(`[id="f-heartbeat.check_${name}"]`).isChecked(), false);
      assert.equal(await page.locator('[id="f-heartbeat.active_hours"]').inputValue(), '20:00-23:00');
      assert.equal(lastConfigCall(calls), undefined, 'nothing was saved by showing the prompt');

      await page.locator('#heartbeat-upgrade-on').click();
      assert.equal(await page.locator('#heartbeat-upgrade').isHidden(), true);
      assert.deepEqual(await page.evaluate(() => ['f-heartbeat.enabled', 'f-heartbeat.check_due', 'f-heartbeat.check_inbox', 'f-heartbeat.check_stuck', 'f-heartbeat.check_briefing'].map(id => document.getElementById(id).checked)), [true, true, true, false, true]);
      assert.equal(lastConfigCall(calls), undefined, 'turning them on only edits the form');
      assert.equal(await page.locator('#heartbeat-save-bar').isVisible(), true);

      await page.locator('#heartbeat-save').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('heartbeat-save-bar').hidden);
      const saved = lastConfigCall(calls).body.heartbeat;
      assert.deepEqual([saved.enabled, saved.check_due, saved.check_inbox, saved.check_stuck, saved.check_preview, saved.check_briefing, saved.interval_minutes, saved.active_hours], [true, true, true, false, undefined, true, 60, '20:00-23:00']);
      await context.close();
    });

    // spectra-scenario: heartbeat / Heartbeat defaults and settings section
    await check('heartbeat upgrade prompt: not now is remembered, defaults on or any check on hide it', async () => {
      const off = { ...config, heartbeat: { enabled: true, interval_minutes: 30, active_hours: '08:00-21:00' } };
      const { context, page } = await fixture(browser, { config: off });
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.locator('#automation-side [data-automation="heartbeat"]').click();
      assert.equal(await page.locator('#heartbeat-upgrade').isVisible(), true, 'enabled but every check off');
      await page.locator('[id="f-heartbeat.check_stuck"]').check();
      assert.equal(await page.locator('#heartbeat-upgrade').isHidden(), true, 'one check on hides it');
      await page.locator('[id="f-heartbeat.check_stuck"]').uncheck();
      assert.equal(await page.locator('#heartbeat-upgrade').isVisible(), true);

      await page.locator('#heartbeat-upgrade-later').click();
      assert.equal(await page.locator('#heartbeat-upgrade').isHidden(), true);
      await page.reload();
      await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.locator('#automation-side [data-automation="heartbeat"]').click();
      assert.equal(await page.locator('#heartbeat-upgrade').isHidden(), true, 'not now is remembered by the browser');
      await context.close();

      const fresh = await fixture(browser, { config: { ...config, heartbeat: { enabled: true, interval_minutes: 30, active_hours: '08:00-21:00', check_due: true, check_inbox: true, check_stuck: false, check_briefing: true } } });
      await fresh.page.locator('nav.tools [data-tool="schedule"]').click();
      await fresh.page.locator('#automation-side [data-automation="heartbeat"]').click();
      assert.equal(await fresh.page.locator('#heartbeat-upgrade').isHidden(), true, 'a new installation has the defaults on');
      assert.deepEqual(await fresh.page.evaluate(() => ['due', 'inbox', 'stuck', 'briefing'].map(name => document.getElementById('f-heartbeat.check_' + name).checked)), [true, true, false, true]);
      await fresh.context.close();
    });

    const heartbeatPage = async (checklist) => {
      const opened = await fixture(browser, {
        config: { ...config, heartbeat: { enabled: true, interval_minutes: 30, active_hours: '08:00-21:00', check_due: true } },
        heartbeatToday: { delivered: 5 },
        heartbeatChecklist: checklist,
      });
      await opened.page.locator('nav.tools [data-tool="schedule"]').click();
      await opened.page.locator('#automation-side [data-automation="heartbeat"]').click();
      await opened.page.waitForFunction(() => document.getElementById('heartbeat-checklist-count').textContent !== '…');
      return opened;
    };
    const openChecklist = async (page) => {
      await page.getByRole('button', { name: '編輯自訂項目' }).click();
      await page.waitForFunction(() => document.activeElement.id === 'heartbeat-checklist');
    };
    const drawerHidden = page => page.locator('#heartbeat-drawer-overlay').isHidden();
    const focusOnEdit = page => page.waitForFunction(() => document.activeElement.id === 'heartbeat-checklist-edit');

    // spectra-scenario: heartbeat / Heartbeat defaults and settings section
    // spectra-scenario: heartbeat / Edit and save in the drawer
    await check('heartbeat checklist: a summary row opens a drawer that saves apart from the settings', async () => {
      const { context, page, calls, errors } = await heartbeatPage('- [ ] 每週五寫週報\n\n- check mail\n');
      await page.waitForFunction(() => document.getElementById('heartbeat-today').textContent.includes('5/20'));
      assert.equal(await page.locator('#heartbeat-today').textContent(), '今天已發 5/20 則');
      assert.equal(await page.locator('#heartbeat-today-bar').evaluate(node => node.style.width), '25%');
      assert.equal(await page.locator('#heartbeat-checklist-count').textContent(), '2 條');
      assert.equal(await page.locator('#heartbeat-checklist').isVisible(), false, 'no inline text box');

      const edit = page.getByRole('button', { name: '編輯自訂項目' });
      assert.deepEqual(await edit.evaluate(node => [node.classList.contains('btn-icon'), node.querySelector('use').getAttribute('href'), node.textContent.trim(), node.dataset.tip]), [true, '#i-pencil', '', '編輯自訂項目']);
      await openChecklist(page);
      const drawerButton = name => page.locator('#heartbeat-drawer').getByRole('button', { name }).evaluate(node => [node.className, node.querySelector('use').getAttribute('href'), node.textContent.trim()]);
      assert.deepEqual(await drawerButton('關閉'), ['dialog-close-icon btn-icon', '#i-x', '']);
      assert.deepEqual(await drawerButton('儲存'), ['btn-icon-text', '#i-save', '儲存']);
      assert.match(await page.locator('#heartbeat-drawer').innerText(), /自訂項目[\s\S]*HEARTBEAT\.md[\s\S]*每次心跳都會交給助手判斷/);
      const box = page.locator('#heartbeat-checklist');
      assert.equal(await box.inputValue(), '- [ ] 每週五寫週報\n\n- check mail\n');
      assert.match(await box.evaluate(node => getComputedStyle(node).fontFamily), /mono|Consolas/i);
      assert.equal(await page.locator('#heartbeat-drawer-dirty').isHidden(), true);
      assert.equal(await page.locator('#heartbeat-checklist-save').isDisabled(), true, 'nothing to save yet');
      const side = await page.locator('#heartbeat-drawer').boundingBox();
      assert.equal(Math.round(side.x + side.width), page.viewportSize().width, 'the drawer sits on the right');

      const edited = '- [ ] 每週五寫週報\n\n- check mail\n- 第三條\n';
      await box.fill(edited);
      assert.equal(await page.locator('#heartbeat-drawer-dirty').isVisible(), true);
      assert.equal(await page.locator('#heartbeat-save-bar').isHidden(), true, 'the checklist is not part of the settings form');
      await page.locator('#heartbeat-drawer').getByRole('button', { name: '儲存' }).click();
      await page.locator('#heartbeat-drawer-overlay').waitFor({ state: 'hidden' });
      await focusOnEdit(page);
      assert.equal(await page.locator('#heartbeat-checklist-count').textContent(), '3 條');
      assert.equal(await page.locator('#heartbeat-checklist-state').textContent(), '已儲存');
      const put = calls.filter(call => call.path === '/api/heartbeat/checklist' && call.method === 'PUT');
      assert.deepEqual(put.map(call => call.body), [{ content: edited }]);
      assert.equal(lastConfigCall(calls), undefined);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: heartbeat / Closing with unsaved changes asks first
    await check('heartbeat checklist: closing with unsaved changes asks first, by Esc, the backdrop and the close button', async () => {
      const { context, page, calls, errors } = await heartbeatPage('');
      assert.equal(await page.locator('#heartbeat-checklist-count').textContent(), '尚未設定');
      await openChecklist(page);
      await page.keyboard.press('Escape');
      assert.equal(await drawerHidden(page), true, 'an untouched drawer closes at once');
      await focusOnEdit(page);

      const asked = page.locator('#settings-apply-overlay');
      for (const close of [() => page.keyboard.press('Escape'), () => page.mouse.click(10, 300), () => page.locator('#heartbeat-drawer').getByRole('button', { name: '關閉' }).click()]) {
        await openChecklist(page);
        await page.locator('#heartbeat-checklist').fill('- 打到一半');
        await close();
        assert.equal(await asked.isVisible(), true);
        assert.match(await asked.innerText(), /放棄未儲存的修改？/);
        await page.locator('#cancel-settings-apply').click();
        assert.equal(await drawerHidden(page), false);
        assert.equal(await page.locator('#heartbeat-checklist').inputValue(), '- 打到一半');
        await close();
        await page.locator('#confirm-settings-apply').click();
        assert.equal(await drawerHidden(page), true);
        await focusOnEdit(page);
      }
      assert.equal(await page.locator('#heartbeat-checklist-count').textContent(), '尚未設定');
      assert.equal(calls.some(call => call.method === 'PUT'), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('heartbeat checklist: a failed save keeps the drawer, and a failed read cannot be saved over', async () => {
      const { context, page } = await heartbeatPage('- 原本的');
      let failing = 'PUT';
      await page.route('**/api/heartbeat/checklist', route => route.request().method() === failing
        ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '磁碟寫入失敗' }) })
        : route.fallback());
      await openChecklist(page);
      await page.locator('#heartbeat-checklist').fill('- 改過');
      await page.locator('#heartbeat-drawer').getByRole('button', { name: '儲存' }).click();
      await page.locator('#heartbeat-drawer-error', { hasText: '磁碟寫入失敗' }).waitFor();
      assert.equal(await drawerHidden(page), false);
      assert.equal(await page.locator('#heartbeat-checklist').inputValue(), '- 改過');
      assert.equal(await page.locator('#heartbeat-checklist-save').isEnabled(), true);
      assert.equal(await page.locator('#heartbeat-checklist-count').textContent(), '1 條');
      await page.locator('#heartbeat-drawer').getByRole('button', { name: '關閉' }).click();
      await page.locator('#confirm-settings-apply').click();

      failing = 'GET';
      await page.getByRole('button', { name: '編輯自訂項目' }).click();
      await page.locator('#heartbeat-drawer-error', { hasText: '磁碟寫入失敗' }).waitFor();
      assert.equal(await page.locator('#heartbeat-checklist').isDisabled(), true);
      assert.equal(await page.locator('#heartbeat-checklist-save').isDisabled(), true);
      await page.locator('#heartbeat-drawer').getByRole('button', { name: '關閉' }).click();
      assert.equal(await drawerHidden(page), true);
      await context.close();
    });
    // spectra-scenario: settings-web-ui / Empty briefing save clears stored template
    await check('an emptied briefing is saved as null', async () => {
      const { context, page, calls } = await fixture(browser, { config: { ...config, brain: { ...config.brain, briefing: '舊的工作指示' } } });
      await page.locator('[data-section="brain"]').click();
      await page.locator('#brain-briefing-open').click();
      await page.locator('[id="f-brain.briefing"]').fill('');
      await page.locator('#brain-briefing-close').click();
      await saveAndApply(page);
      assert.equal(lastConfigCall(calls).body.brain.briefing, null);
      await context.close();
    });
    await check('review snapshots preserve overview and calendar layout', async () => {
      const { context, page } = await fixture(browser, { planning: true, reducedMotion: 'reduce' });
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'setup', reason: '設定尚未完成', version: 'fixture', uptime_seconds: 3600 } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items: [
        { kind: 'schedule', id: 1, title: '本週排程', date: '2026-11-06', time: '09:00' },
      ], skipped_schedules: 0 } }));
      for (const [width, height] of [[1440, 900], [1024, 768], [390, 844]]) {
        await page.setViewportSize({ width, height });
        for (const view of ['overview', 'calendar']) {
          await page.goto(`http://telebrain.test/?view=${view}`);
          await page.waitForFunction(view => view === 'overview'
            ? document.getElementById('overview-week-days').children.length === 7
            : document.querySelectorAll('#calendar-grid .cal-cell').length === 35, view);
          if (view === 'overview') await page.locator('.overview-schedule-item').waitFor();
          await page.screenshot({ path: path.join(output, `review-${view}-${width}x${height}.png`), animations: 'disabled', caret: 'hide' });
        }
      }
      await context.close();
    });

    // spectra-scenario: daily-planning / Rows follow the month
    // spectra-scenario: daily-planning / Rows follow the month / row count
    await check('calendar month grid has one row for each week of the month', async () => {
      const requests = [];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/calendar**', route => {
        const url = new URL(route.request().url());
        requests.push([url.searchParams.get('from'), url.searchParams.get('to')]);
        return route.fulfill({ json: { ok: true, items: [], skipped_schedules: 0 } });
      });
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=calendar');
      await page.locator('#calendar-grid .cal-cell').first().waitFor();
      let shown = [2026, 11];
      const goto = async (year, month) => {
        const steps = (year - shown[0]) * 12 + month - shown[1];
        for (let i = 0; i < Math.abs(steps); i++) await page.locator(steps > 0 ? '#calendar-next' : '#calendar-prev').click();
        shown = [year, month];
        await page.waitForFunction(label => document.getElementById('calendar-month-label').textContent.includes(label), `${month} 月`);
        await page.waitForLoadState('networkidle');
      };
      const measure = () => page.evaluate(() => {
        const grid = document.getElementById('calendar-grid');
        const cells = [...grid.querySelectorAll('.cal-cell')];
        const heights = cells.map(cell => cell.getBoundingClientRect().height);
        return {
          count: cells.length, first: cells[0].getAttribute('aria-label'), last: cells.at(-1).getAttribute('aria-label'),
          rows: new Set(cells.map(cell => Math.round(cell.getBoundingClientRect().top))).size,
          height: heights[0], even: Math.max(...heights) - Math.min(...heights) < 1,
          filled: grid.getBoundingClientRect().bottom - cells.at(-1).getBoundingClientRect().bottom < 1,
        };
      });
      const heights = {};
      for (const [year, month, rows, first, last] of [
        [2026, 12, 5, '2026-11-29', '2027-01-02'],
        [2026, 8, 6, '2026-07-26', '2026-09-05'],
        [2026, 2, 4, '2026-02-01', '2026-02-28'],
      ]) {
        await goto(year, month);
        const shape = await measure();
        assert.deepEqual([shape.rows, shape.count, shape.first, shape.last, shape.even, shape.filled], [rows, rows * 7, first, last, true, true], `${year}-${month}`);
        assert(requests.some(range => range[0] === first && range[1] === last), `${year}-${month} asks for the shown days: ${JSON.stringify(requests.at(-1))}`);
        heights[rows] = shape.height;
        await page.screenshot({ path: path.join(output, `calendar-${rows}-weeks.png`) });
      }
      assert(heights[4] > heights[5] && heights[5] > heights[6], 'fewer rows give taller cells: ' + JSON.stringify(heights));
      await page.setViewportSize({ width: 390, height: 844 });
      assert.equal((await measure()).rows, 4);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      await context.close();
    });

    // spectra-scenario: daily-planning / Overdue doing todo
    await check('review 1: selected past day retains open and doing overdue todos', async () => {
      const { context, page } = await fixture(browser);
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-06', todos: [
        { id: 901, content: '週一未開始', status: 'open', due_date: '2026-11-02' },
        { id: 902, content: '週一進行中', status: 'doing', due_date: '2026-11-02' },
      ] } }));
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-overdue-list .todo-row[data-id="901"]').waitFor();
      await page.locator('#overview-week-days [aria-label="2026-11-02"]').click();
      assert.equal(await page.locator('#overview-day-list .todo-row[data-id="901"]').count(), 1, 'Monday open todo remains in selected day');
      const doing = page.locator('#overview-day-list .todo-row[data-id="902"]');
      assert(await doing.evaluate(e => e.classList.contains('is-overdue')));
      assert.match(await doing.textContent(), /◐/);
      assert(!await page.locator('#overview-day-empty').isVisible());
      assert(!await page.locator('#overview-col-overdue').isVisible());
      await context.close();
    });

    for (const today of ['2026-11-06', '2026-11-01']) {
      await check(`review 2: overview requests its own week after calendar month change (${today})`, async () => {
        const { context, page } = await fixture(browser);
        const monday = today === '2026-11-06' ? '2026-11-02' : '2026-10-26';
        const sunday = today === '2026-11-06' ? '2026-11-08' : '2026-11-01';
        const requests = [];
        const start = new Date(monday + 'T00:00:00');
        const items = Array.from({ length: 7 }, (_, i) => ({ kind: 'schedule', id: i + 1, title: '本週排程 ' + i, time: '09:00', date: new Date(start.getFullYear(), start.getMonth(), start.getDate() + i).toLocaleDateString('sv-SE') }));
        await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today, todos: [] } }));
        await context.route('**/api/calendar**', route => {
          const url = new URL(route.request().url());
          const from = url.searchParams.get('from');
          const to = url.searchParams.get('to');
          requests.push({ from, to });
          return route.fulfill({ json: { ok: true, items: items.filter(i => i.date >= from && i.date <= to) } });
        });
        await page.goto('http://telebrain.test/?view=calendar');
        await page.locator('#calendar-grid .cal-cell').first().waitFor();
        await page.locator('#calendar-next').click();
        await page.waitForFunction(() => document.getElementById('calendar-month-label').textContent.includes('12 月'));
        await page.locator('[data-tool="overview"]').click();
        await page.waitForFunction(() => document.getElementById('overview-week-days').children.length === 7);
        assert.deepEqual(requests.at(-1), { from: monday, to: sunday }, 'overview must fetch exactly Monday through Sunday');
        for (const item of items) {
          assert.match(await page.locator(`#overview-week-days [aria-label="${item.date}"]`).textContent(), /本週排程/);
        }
        assert.match(await page.locator('#overview-day-schedules').textContent(), /本週排程/);
        const calendarResponse = page.waitForResponse(response => response.url().includes('/api/calendar?'));
        await page.locator('[data-tool="calendar"]').click();
        await calendarResponse;
        await page.waitForFunction(() => document.getElementById('calendar-month-label').textContent.includes('12 月'));
        assert.equal(requests.at(-1).from, '2026-11-29', 'calendar keeps its own month');
        await context.close();
      });
    }

    await check('review 3: late failed undo gets its own error lifetime', async () => {
      const { context, page } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-day-list .todo-row').first().waitFor();
      await page.clock.install();
      await page.clock.pauseAt(new Date());
      let failUndo;
      const gate = new Promise(resolve => { failUndo = resolve; });
      await context.route('**/api/todos/1', async route => {
        if (route.request().method() === 'PATCH' && route.request().postDataJSON().status === 'open') {
          await gate;
          return route.fulfill({ status: 500, json: { ok: false, error: '復原伺服器錯誤' } });
        }
        return route.fallback();
      });
      await page.locator('#overview-day-list [data-id="1"] .todo-checkbox').check();
      await page.locator('#todo-toast').waitFor();
      await page.clock.runFor(5000);
      assert(await page.locator('#todo-toast').isVisible(), 'notice remains visible at 5 seconds');
      await page.locator('#todo-toast-undo').click();
      assert(await page.locator('#todo-toast-undo').isDisabled(), 'undo is disabled while pending');
      await page.clock.runFor(2000);
      failUndo();
      await page.waitForFunction(() => document.getElementById('todo-toast-text').textContent === '復原伺服器錯誤');
      assert(await page.locator('#todo-toast').isVisible(), 'error remains visible past original 6-second deadline');
      await page.clock.runFor(5000);
      assert(await page.locator('#todo-toast').isVisible(), 'error gets at least 5 seconds');
      await page.clock.runFor(1100);
      assert(!await page.locator('#todo-toast').isVisible());
      await context.close();
    });

    for (const fails of [false, true]) {
      await check(`review 3: older undo ${fails ? 'failure' : 'completion'} preserves newer notice`, async () => {
        const { context, page } = await fixture(browser, { planning: true });
        await page.goto('http://telebrain.test/?view=overview');
        await page.locator('#overview-day-list .todo-row').first().waitFor();
        let release;
        const gate = new Promise(resolve => { release = resolve; });
        await context.route('**/api/todos/1', async route => {
          if (route.request().method() !== 'PATCH') return route.fallback();
          if (route.request().postDataJSON().status !== 'open') return route.fallback();
          await gate;
          if (fails) return route.fulfill({ status: 500, json: { ok: false, error: 'A 復原失敗' } });
          return route.fallback();
        });
        await page.locator('#overview-day-list [data-id="1"] .todo-checkbox').check();
        await page.locator('#todo-toast').waitFor();
        await page.locator('#todo-toast-undo').click();
        await page.locator('#overview-day-list [data-id="2"] .todo-checkbox').check();
        await page.waitForFunction(() => document.getElementById('todo-toast-text').textContent.includes('待辦 2：'));
        const newerText = await page.locator('#todo-toast-text').textContent();
        release();
        await page.waitForTimeout(100);
        assert(await page.locator('#todo-toast').isVisible(), 'B remains visible after A settles');
        assert.equal(await page.locator('#todo-toast-text').textContent(), newerText, 'A cannot overwrite B');
        await context.close();
      });
    }

    for (const entry of ['quick', 'overview', 'calendar']) {
      await check(`review 4: ${entry} add ignores duplicate Enter during slow POST`, async () => {
        const { context, page } = await fixture(browser);
        await page.goto(`http://telebrain.test/?view=${entry === 'calendar' ? 'calendar' : 'overview'}`);
        await page.locator(entry === 'calendar' ? '#calendar-inline-add' : '#overview-inline-add').waitFor();
        let release;
        const gate = new Promise(resolve => { release = resolve; });
        let posts = 0;
        await context.route('**/api/todos', async route => {
          if (route.request().method() !== 'POST') return route.fallback();
          posts++;
          await gate;
          return route.fulfill({ json: { ok: true, id: 999 } });
        });
        if (entry === 'quick') await page.locator('#quick-add-btn').click();
        const selector = entry === 'quick' ? '#qa-title' : `#${entry}-inline-add`;
        await page.locator(selector).fill('只新增一次');
        await page.locator(selector).evaluate((input, ctrlKey) => {
          input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey, bubbles: true }));
          input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey, bubbles: true }));
        }, entry === 'quick');
        await page.waitForTimeout(100);
        assert.equal(posts, 1, 'two Enter presses must produce only one POST');
        release();
        await page.waitForFunction(selector => document.querySelector(selector).value === '', selector);
        await page.locator('#todo-toast').waitFor();
        await context.close();
      });
    }

    await check('review 6: setup banner and schedule use established palette', async () => {
      const { context, page } = await fixture(browser);
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'setup', reason: '設定尚未完成' } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items: [ { kind: 'schedule', id: 1, title: '排程', date: '2026-11-06' } ] } }));
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('.overview-schedule-item').waitFor();
      const banner = page.locator('#status-reason-banner');
      const colors = await banner.evaluate(e => {
        const s = getComputedStyle(e);
        return { background: s.backgroundColor, color: s.color, border: s.borderTopColor };
      });
      assert.deepEqual(colors, { background: 'rgb(254, 242, 242)', color: 'rgb(153, 27, 27)', border: 'rgb(180, 35, 24)' });
      const item = page.locator('.overview-schedule-item');
      assert.equal(await item.evaluate(e => getComputedStyle(e).backgroundColor), 'rgb(255, 255, 255)');
      await item.hover();
      assert.equal(await item.evaluate(e => getComputedStyle(e).backgroundColor), 'rgb(244, 244, 245)');
      await context.close();
    });

    await check('regression: calendar items fit actual cell height without shrinking', async () => {
      const { context, page, errors } = await fixture(browser);
      const items = Array.from({ length: 42 }, (_, day) => {
        const date = new Date(2026, 10, 1 + day).toLocaleDateString('sv-SE');
        return Array.from({ length: 5 }, (_, i) => ({ kind: 'todo', id: day * 5 + i + 1, title: '行事曆項目 ' + (i + 1), date, status: 'open' }));
      }).flat();
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items, skipped_schedules: 0 } }));
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=calendar');
      await page.waitForFunction(() => document.querySelectorAll('#calendar-grid .cal-bar').length > 0);
      for (const [width, height] of [[1440, 900], [1024, 768], [390, 844], [1440, 900]]) {
        await page.setViewportSize({ width, height });
        await page.waitForTimeout(100);
        const cells = await page.locator('#calendar-grid .cal-cell').evaluateAll(nodes => nodes.map(cell => {
          const rect = cell.getBoundingClientRect();
          return {
            date: cell.getAttribute('aria-label'), top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right,
            rows: [...cell.querySelectorAll('.cal-bar:not([hidden]), .cal-more:not([hidden])')].map(row => {
              const r = row.getBoundingClientRect();
              return { height: r.height, top: r.top, bottom: r.bottom, left: r.left, right: r.right, text: row.textContent };
            }),
            bars: cell.querySelectorAll('.cal-bar:not([hidden])').length,
            more: cell.querySelector('.cal-more:not([hidden])')?.textContent,
          };
        }));
        assert.equal(cells.length, 35); // 2026-11 跨五週
        for (const cell of cells) {
          if (width >= 960) assert(cell.top >= 0 && cell.bottom <= height, 'every week fits: ' + JSON.stringify(cell));
          for (const row of cell.rows) {
            assert(row.height >= 18, `${width}x${height}: item height >= 18px: ${JSON.stringify(row)}`);
            assert(row.top >= cell.top && row.bottom <= cell.bottom, 'item stays inside date cell: ' + JSON.stringify({ cell, row }));
            assert(row.left >= cell.left && row.right <= cell.right, 'item stays within date cell width: ' + JSON.stringify({ cell, row }));
          }
          const total = items.filter(item => item.date === cell.date).length;
          if (total > cell.bars) assert.equal(cell.more, `還有 ${total - cell.bars} 項`);
        }
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no document overflow');
        await page.screenshot({ path: path.join(output, `regression-calendar-${width}x${height}.png`) });
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('regression: brain status labels retain HEAD font size and color', async () => {
      const { context, page, errors } = await fixture(browser);
      await page.locator('[data-section="brain"]').click();
      const labels = page.locator('.brain-current-status dt');
      const actual = await labels.evaluateAll(nodes => nodes.map(node => {
        const style = getComputedStyle(node);
        return { fontSize: style.fontSize, color: style.color };
      }));
      const { execFileSync } = require('node:child_process');
      let headCss;
      try {
        headCss = execFileSync('git', ['show', 'HEAD:views/css/pages.css'], { cwd: path.join(__dirname, '..'), encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
      } catch (_) {
        headCss = fs.readFileSync(path.join(staticDir, 'css/pages.css'), 'utf8');
      }
      await page.route('**/static/css/pages.css', route => route.fulfill({ contentType: 'text/css', body: headCss }));
      await page.reload();
      await page.locator('[data-section="brain"]').click();
      const expected = await labels.evaluateAll(nodes => nodes.map(node => {
        const style = getComputedStyle(node);
        return { fontSize: style.fontSize, color: style.color };
      }));
      assert(expected.length > 0);
      console.log('Brain status styles:', JSON.stringify({ actual, expected }));
      assert.deepEqual(actual, expected, 'brain dt font size and color must match HEAD');
      await page.unroute('**/static/css/pages.css');
      await page.reload();
      await page.locator('[data-section="brain"]').click();
      await page.screenshot({ path: path.join(output, 'regression-settings-brain.png') });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('console top navigation and page actions stay visible while detail scrolls', async () => {
      const { context, page, errors } = await fixture(browser);
      assert(await page.locator('.shell > .top-bar > nav.tools').count(), 'navigation belongs to top bar');
      assert.equal(await page.locator('#brain-indicator').innerText(), '助理 cursor · cursor-model');

      // Clean state: the save bar is hidden
      assert.equal(await page.locator('#save').isVisible(), false);

      // An unapplied edit shows the bar
      await modifyField(page, '[id="f-chat.admin_id"]', '789');

      for (const width of [1440, 1024, 700]) {
        await page.setViewportSize({ width, height: 900 });
        await page.locator('[data-section="system"]').click();
        const header = await page.locator('.top-bar').boundingBox();
        const left = await page.locator('#view-settings nav.side').boundingBox();

        if (width >= 800) {
          // Condition 2: save bar is sticky and visible at multiple scroll positions (top, middle, bottom)
          for (const scrollTarget of [0, 0.5, 1]) {
            await page.locator('#view-settings .main-body').evaluate((e, target) => {
              e.scrollTop = e.scrollHeight * target;
            }, scrollTarget);
            const saveBar = await page.locator('#settings-save-bar').boundingBox();
            assert(saveBar, `save bar visible at scroll position ${scrollTarget}`);
            assert(saveBar.y >= header.y + header.height && saveBar.y + saveBar.height <= 900 + 1, `save bar stays visible in right column viewport at ${width}px, scroll ${scrollTarget}`);
          }
        } else {
          // Originally "scrolled to System bottom still sees save"
          await page.evaluate(() => {
            const scroller = document.querySelector('#view-settings .main.list-detail');
            scroller.scrollTop = scroller.scrollHeight;
          });
          const saveBar = await page.locator('#settings-save-bar').boundingBox();
          assert(saveBar, `save bar visible at scroll position bottom for ${width}px`);
          assert(saveBar.y >= header.y + header.height && saveBar.y + saveBar.height <= 900 + 1, `save bar stays visible at ${width}px when scrolled to bottom`);
        }

        assert.equal((await page.locator('.top-bar').boundingBox()).y, header.y);
        if (width >= 800) assert.equal((await page.locator('#view-settings nav.side').boundingBox()).y, left.y);

        // The save button stays inside the viewport and is at least 44px wide
        const saveBox = await page.locator('#save').boundingBox();
        assert(saveBox, `save is visible at ${width}px`);
        assert(saveBox.x >= 0 && saveBox.x + saveBox.width <= width + 1, `save clipped horizontally at ${width}px: x=${saveBox.x}, w=${saveBox.width}`);
        assert(saveBox.y >= 0 && saveBox.y + saveBox.height <= 901, `save clipped vertically at ${width}px: y=${saveBox.y}, h=${saveBox.height}`);
        assert(saveBox.width >= 44, `save width ${saveBox.width}px < 44px at ${width}px`);
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      }
      await page.setViewportSize({ width: 700, height: 900 });
      await page.locator('[data-tool="data"]').click();
      const list = await page.locator('#view-data .list-detail-list').boundingBox();
      const body = await page.locator('#view-data .list-detail-body').boundingBox();
      assert(list.y + list.height <= body.y + 1, 'narrow list is above detail');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('console pending status survives reload, respects edits and recovers from failures', async () => {
      const { context, page } = await fixture(browser, { pendingApply: true });
      await page.reload();
      await page.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用');
      const tokenRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-chat.token"]') });
      await tokenRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-chat.token"]').fill('edited-token');
      await tokenRow.locator('.readfirst-confirm').click();
      assert.equal(await page.locator('#shell-settings').innerText(), '有未儲存變更');
      await page.locator('[data-tool="overview"]').click();
      await page.locator('#shell-settings').click();
      assert(await page.locator('#view-settings').isVisible());
      assert.equal(await page.locator('[id="f-chat.token"]').inputValue(), 'edited-token');
      await tokenRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-chat.token"]').fill('fixture-token');
      await tokenRow.locator('.readfirst-confirm').click();
      await context.route('**/api/status', route => route.abort());
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#shell-runtime').innerText(), '無法連線');
      assert.equal(await page.locator('#shell-settings').innerText(), '已儲存待套用');
      await context.unroute('**/api/status');
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'setup', version: '0.9.3', uptime_seconds: 60, settings_pending_apply: false } }));
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#shell-runtime').innerText(), '設定模式');
      assert(!await page.locator('#shell-settings').isVisible());
      await context.close();
    });

    await check('console runtime label follows uptime examples', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      const cases = [[0, '不到 1 分鐘'], [59, '不到 1 分鐘'], [60, '1 分'], [720, '12 分'], [3600, '1 小時 0 分'], [15120, '4 小時 12 分'], [86400, '1 天 0 小時'], [273600, '3 天 4 小時']];
      for (const [seconds, text] of cases) {
        await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'running', version: '0.9.3', uptime_seconds: seconds, settings_pending_apply: false } }));
        await page.evaluate(() => refreshStatus());
        assert.equal(await page.locator('#runtime-info').innerText(), 'v0.9.3 · 已運行 ' + text);
        await context.unroute('**/api/status');
      }
      assert.equal(await page.locator('[role="status"] footer').count(), 0);
      await context.route('**/api/status', route => route.abort());
      await page.evaluate(() => refreshStatus());
      assert.match(await page.locator('#runtime-info').innerText(), /v0.9.3/);
      await page.locator('[data-tool="schedule"]').click();
      assert(!await page.locator('#page-actions').evaluate(e => e.inert));
      await context.close();
    });

    await check('changelog dialog opens with current version expanded', async () => {
      const { context, page } = await fixture(browser);
      await page.waitForSelector('#runtime-info:not([hidden])');
      await page.locator('#runtime-info').click();
      await page.waitForSelector('#changelog-overlay:not([hidden])');
      await page.waitForSelector('#changelog-body details');
      assert.equal(await page.locator('#changelog-title').innerText(), '更新紀錄');
      const details = page.locator('#changelog-body details');
      assert.equal(await details.count(), 2);
      assert.equal(await details.nth(0).evaluate(el => el.open), true);
      assert.equal(await details.nth(1).evaluate(el => el.open), false);
      assert.match(await details.nth(0).locator('summary').innerText(), /vreview fixture · 2026-11-19/);
      await page.locator('#changelog-close').click();
      assert.equal(await page.locator('#changelog-overlay').isVisible(), false);
      assert.equal(await page.evaluate(() => document.activeElement && document.activeElement.id), 'runtime-info');
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Close icon
    await check('connector dialog and changelog dialog close controls are the same icon with the name 關閉', async () => {
      const { context, page } = await fixture(browser);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-editor').waitFor({ state: 'visible' });
      await page.waitForSelector('#runtime-info:not([hidden])');
      const inspect = async id => {
        await page.keyboard.press('Shift');
        return page.locator('#' + id).evaluate(node => {
        const box = node.getBoundingClientRect();
        node.focus();
        const focusStyle = getComputedStyle(node);
        return {
          text: node.innerText.trim(), name: node.getAttribute('aria-label'), svg: node.querySelectorAll('svg').length,
          className: node.className, width: box.width, height: box.height,
          outline: focusStyle.outlineStyle + ' ' + focusStyle.outlineWidth,
        };
        });
      };
      const connector = await inspect('todo-sync-close');
      await page.locator('#todo-sync-close').click();
      await page.locator('#todo-sync-editor').waitFor({ state: 'hidden' });
      await page.locator('#runtime-info').click();
      await page.locator('#changelog-overlay').waitFor({ state: 'visible' });
      const changelog = await inspect('changelog-close');
      for (const item of [connector, changelog]) {
        assert.equal(item.text, '');
        assert.equal(item.name, '關閉');
        assert.equal(item.svg, 1);
        assert.ok(item.width >= 32 && item.height >= 32, `${item.width}x${item.height}`);
        assert.match(item.outline, /^solid [1-9]/);
      }
      assert.equal(connector.className, changelog.className);
      assert.equal(connector.width, changelog.width);
      await context.close();
    });

    await check('changelog content can be focused with Tab and scrolled with the keyboard', async () => {
      const items = Array.from({ length: 40 }, (_, index) => '第 ' + (index + 1) + ' 項更新說明');
      const { context, page } = await fixture(browser, { changelog: { ok: true, current_version: '1.0.0', releases: [{ version: '1.0.0', date: '2026-12-03', sections: [{ title: 'Changed', items }] }] } });
      await page.setViewportSize({ width: 1280, height: 600 });
      await page.waitForSelector('#runtime-info:not([hidden])');
      await page.locator('#runtime-info').click();
      await page.locator('.changelog-release').waitFor();
      await page.keyboard.press('Tab');
      assert.equal(await page.evaluate(() => document.activeElement.id), 'changelog-body', 'Tab from the close button reaches the content');
      assert.equal(await page.getByRole('region', { name: '更新內容' }).count(), 1);
      await page.keyboard.press('PageDown');
      await page.waitForFunction(() => document.getElementById('changelog-body').scrollTop > 0);
      await context.close();
    });
    await check('changelog item markup stays text and backticks become code', async () => {
      const { context, page } = await fixture(browser);
      await page.waitForSelector('#runtime-info:not([hidden])');
      await page.locator('#runtime-info').click();
      await page.waitForSelector('#changelog-overlay:not([hidden])');
      await page.waitForSelector('#changelog-body li');
      const item = page.locator('#changelog-body li').first();
      assert.match(await item.innerText(), /<b>粗體<\/b>/);
      assert.equal(await item.locator('code').innerText(), 'todo_ref');
      assert.equal(await item.locator('b').count(), 0);
      await context.close();
    });

    await check('changelog load failure shows message', async () => {
      const { context, page } = await fixture(browser);
      await context.route('**/api/changelog', route => route.abort());
      await page.waitForSelector('#runtime-info:not([hidden])');
      await page.locator('#runtime-info').click();
      await page.waitForFunction(() => document.getElementById('changelog-body')?.textContent === '無法載入更新紀錄');
      assert.equal(await page.locator('#changelog-body').innerText(), '無法載入更新紀錄');
      await context.close();
    });

    await check('changelog unseen dot after upgrade clears when opened', async () => {
      const { context, page } = await fixture(browser, {
        changelog: {
          ok: true,
          current_version: '0.9.0',
          releases: [
            { version: '0.9.0', date: '2026-11-19', sections: [{ title: '新增', items: ['新功能'] }] },
            { version: '0.8.1', date: '2026-11-16', sections: [{ title: '修正', items: ['舊修正'] }] },
          ],
        },
      });
      await page.evaluate(() => localStorage.setItem('telebrain.changelog.seenVersion', '0.8.1'));
      await context.route('**/api/status', route => route.fulfill({
        json: { ok: true, mode: 'running', version: '0.9.0', uptime_seconds: 60, settings_pending_apply: false },
      }));
      await page.evaluate(() => refreshStatus());
      await page.waitForFunction(() => document.getElementById('runtime-info')?.dataset.unseen === '1');
      assert.match(await page.locator('#runtime-info').getAttribute('aria-label'), /更新紀錄/);
      assert.match(await page.locator('#runtime-info').getAttribute('aria-label'), /新/);
      await page.locator('#runtime-info').click();
      await page.waitForSelector('#changelog-dialog');
      assert.equal(await page.locator('#runtime-info').getAttribute('data-unseen'), '0');
      assert.equal(await page.evaluate(() => localStorage.getItem('telebrain.changelog.seenVersion')), '0.9.0');
      await page.reload();
      await page.waitForSelector('#runtime-info:not([hidden])');
      assert.equal(await page.locator('#runtime-info').getAttribute('data-unseen'), '0');
      await context.close();
    });

    await check('changelog dialog screenshots at 1440 and 390', async () => {
      const shotDir = process.env.CHANGELOG_SHOT_DIR || path.join(os.tmpdir(), 'telebrain-changelog-shots');
      fs.mkdirSync(shotDir, { recursive: true });
      for (const [width, height, name] of [[1440, 900, 'changelog-1440.png'], [390, 844, 'changelog-390.png']]) {
        const { context, page, errors } = await fixture(browser, {
          changelog: {
            ok: true,
            current_version: '0.9.0',
            releases: [
              { version: '0.9.0', date: '2026-11-19', sections: [{ title: '新增', items: ['控制台更新紀錄', '含 `todo_ref` 的條目'] }] },
              { version: '0.8.1', date: '2026-11-16', sections: [{ title: '修正', items: ['舊版修正'] }] },
            ],
          },
        });
        await page.setViewportSize({ width, height });
        await page.evaluate(() => localStorage.setItem('telebrain.changelog.seenVersion', '0.8.1'));
        await context.route('**/api/status', route => route.fulfill({
          json: { ok: true, mode: 'running', version: '0.9.0', uptime_seconds: 3600, settings_pending_apply: false },
        }));
        await page.evaluate(() => refreshStatus());
        await page.waitForSelector('#runtime-info:not([hidden])');
        await page.locator('#runtime-info').click();
        await page.waitForSelector('#changelog-dialog');
        const dest = path.join(shotDir, name);
        await page.screenshot({ path: dest, fullPage: false });
        assert.equal(fs.existsSync(dest), true);
        assert.equal(errors.length, 0);
        console.log('SHOT', dest);
        await context.close();
      }
    });

    await check('console initial failure, brain examples and cross-tab pending state', async () => {
      const { context, page, externalRequests } = await fixture(browser, { write: route => route.fulfill(route.request().url().endsWith('/apply') ? { status: 500, contentType: 'application/json', body: '{"ok":false,"error":"套用失敗"}' } : { contentType: 'application/json', body: '{"ok":true}' }) });
      await context.route('**/api/status', route => route.abort());
      await page.reload();
      await page.evaluate(() => window.__emitLiveEvent('status'));
      await page.waitForFunction(() => document.getElementById('shell-runtime').textContent === '無法連線');
      assert(!await page.locator('#runtime-info').isVisible());
      await context.unroute('**/api/status');
      await page.evaluate(() => window.__emitLiveEvent('status'));
      for (const [agent, model, expected] of [['claude-code', 'sonnet-4.5', '助理 claude-code · sonnet-4.5'], ['cursor', null, '助理 cursor · 預設模型'], [null, null, '助理未就緒']]) {
        await context.route('**/api/brain', route => route.fulfill({ json: { ok: true, agent, model } }));
        await page.evaluate(() => refreshBrain());
        assert.equal(await page.locator('#brain-indicator').innerText(), expected);
        await context.unroute('**/api/brain');
      }
      const other = await context.newPage();
      await other.goto('http://telebrain.test/?view=schedule');
      await other.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      await modifyField(page, '[id="f-chat.admin_id"]', '456');
      await confirmSaveAndApply(page);
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      await other.evaluate(() => window.__emitLiveEvent('status'));
      await other.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用', { timeout: 6000 });
      assert.deepEqual(externalRequests, [], 'requests must stay on the panel origin');
      await other.emulateMedia({ reducedMotion: 'reduce' });
      assert.equal(await other.locator('nav.tools button').first().evaluate(e => getComputedStyle(e).transitionDuration), '0s');
      await context.close();
    });

    await check('overview week strip starts on Monday, shows counts and previews, switches selected day, and links to calendar', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');

      const weekDays = page.locator('#overview-week-days button.week-day');
      await weekDays.first().waitFor({ state: 'visible' });
      assert.equal(await weekDays.count(), 7, 'must show 7 days');

      const firstDay = weekDays.first();
      assert.equal(await firstDay.getAttribute('data-date'), '2026-11-02');
      assert.match(await firstDay.textContent(), /週一/);

      const lastDay = weekDays.last();
      assert.equal(await lastDay.getAttribute('data-date'), '2026-11-08');
      assert.match(await lastDay.textContent(), /週日/);

      const todayBtn = page.locator('#overview-week-days button[data-date="2026-11-06"]');
      assert.match(await todayBtn.textContent(), /今天/);
      assert.equal(await todayBtn.getAttribute('aria-pressed'), 'true');

      const backToday = page.locator('#overview-back-today');
      assert(!await backToday.isVisible(), 'back to today hidden when viewing today');

      const wedBtn = page.locator('#overview-week-days button[data-date="2026-11-04"]');
      await wedBtn.click();
      assert.equal(await wedBtn.getAttribute('aria-pressed'), 'true');
      assert.equal(await todayBtn.getAttribute('aria-pressed'), 'false');
      assert(await backToday.isVisible(), 'back to today visible when another day is selected');

      await backToday.click();
      assert.equal(await todayBtn.getAttribute('aria-pressed'), 'true');
      assert(!await backToday.isVisible(), 'back to today hidden after returning');

      const calLink = page.locator('#overview-goto-calendar');
      assert(await calLink.isVisible());
      await calLink.click();
      assert.equal(await page.locator('#view-calendar').isVisible(), true, 'clicking link navigates to calendar');

      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / See what was finished
    // spectra-scenario: daily-planning / Completing moves the todo into the group
    // spectra-scenario: daily-planning / Reopen from the group
    await check('overview shows the selected day completed group, moves a checked todo into it, and reopens from the group', async () => {
      const openTodo = { id: 7, title: '買牛奶', content: '', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' };
      const completed = [
        { id: 501, title: '<b>寫完報告</b>', content: '細節', status: 'done', due_at: '2026-11-06', due_date: '2026-11-06', completed_at: '2026-11-06 01:00:00', completed_date: '2026-11-06', completed_time: '09:00' },
        { id: 502, title: '回信', content: '', status: 'done', due_at: '2026-11-05', due_date: '2026-11-05', completed_at: '2026-11-06 02:00:00', completed_date: '2026-11-06', completed_time: '10:00' },
      ];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todos/completed**', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, todos: completed } });
      });
      await context.route('**/api/todos', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: [openTodo] } });
      });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-day-list .todo-row[data-id="7"]').waitFor();
      const group = page.locator('#overview-completed');
      await group.waitFor({ state: 'visible' });
      assert.equal(await page.locator('#overview-completed-toggle').getAttribute('aria-expanded'), 'true');
      assert.match(await page.locator('#overview-completed-toggle').textContent(), /^已完成 2/);
      assert.equal(await page.locator('#overview-completed-list').isHidden(), false);
      assert.match(await page.locator('#overview-week-days button[data-date="2026-11-06"]').textContent(), /✓ 2/);
      assert.doesNotMatch(await page.locator('#overview-week-days button[data-date="2026-11-02"]').textContent(), /✓/);

      const report = page.locator('#overview-completed-list .todo-row[data-id="501"]');
      await report.waitFor({ state: 'visible' });
      assert.equal(await report.locator('.todo-content').textContent(), '<b>寫完報告</b>');
      assert.equal(await report.locator('b').count(), 0);
      assert.equal(await report.locator('.overview-completed-time').textContent(), '09:00');
      assert.equal(await report.locator('.todo-content').evaluate(el => getComputedStyle(el).textDecorationLine), 'line-through');
      await context.close();

      const fresh = await fixture(browser, { planning: true });
      await serveTodos(fresh.context, [openTodo]);
      await fresh.page.goto('http://telebrain.test/?view=overview');
      await fresh.page.locator('#overview-day-list .todo-row[data-id="7"]').waitFor();
      assert.equal(await fresh.page.locator('#overview-completed').isHidden(), true);
      await fresh.page.locator('#overview-day-list .todo-row[data-id="7"] .todo-checkbox').check();
      await fresh.page.locator('#todo-toast').waitFor();
      assert.equal(await fresh.page.locator('#overview-day-list .todo-row[data-id="7"]').count(), 0);
      assert.match(await fresh.page.locator('#overview-completed-toggle').textContent(), /^已完成 1/);
      assert.match(await fresh.page.locator('#todo-toast-text').textContent(), /已完成/);
      await fresh.context.close();

      const again = await fixture(browser, { planning: true });
      const reopened = await serveTodos(again.context, [{ id: 7, title: '買牛奶', status: 'done', due_at: '2026-11-06', due_date: '2026-11-06', completed_at: '2026-11-06 09:00:00+08:00' }]);
      await again.page.goto('http://telebrain.test/?view=overview');
      await again.page.locator('#overview-completed-list .todo-row[data-id="7"] .todo-checkbox').uncheck();
      await again.page.locator('#overview-day-list .todo-row[data-id="7"]').waitFor();
      assert.deepEqual(reopened.log.filter(entry => entry.startsWith('PATCH')), ['PATCH 7 {"status":"open"}']);
      assert.equal(await again.page.locator('#overview-completed').isHidden(), true);
      await again.context.close();
    });

    await check('completed and undated sections start expanded, stay as the user left them across dates, and the calendar undated group starts open', async () => {
      const { context, page } = await fixture(browser, { planning: true });
      await serveTodos(context, [
        { id: 7, title: '買牛奶', status: 'done', due_at: '2026-11-06', due_date: '2026-11-06', completed_at: '2026-11-06 09:00:00+08:00' },
        { id: 8, title: '昨天做完', status: 'done', due_at: '2026-11-05', due_date: '2026-11-05', completed_at: '2026-11-05 09:00:00+08:00' },
        { id: 9, title: '沒有日期', status: 'open' },
      ]);
      await page.goto('http://telebrain.test/?view=overview');
      const completed = page.locator('#overview-completed-toggle');
      const undated = page.locator('#overview-undated-toggle');
      const expanded = async () => [await completed.getAttribute('aria-expanded'), await undated.getAttribute('aria-expanded')];
      await page.locator('#overview-completed-list .todo-row[data-id="7"]').waitFor();
      await page.locator('#overview-undated-list .todo-row[data-id="9"]').waitFor();
      assert.deepEqual(await expanded(), ['true', 'true']);
      await page.locator('#overview-week-days button[data-date="2026-11-05"]').click();
      await page.locator('#overview-completed-list .todo-row[data-id="8"]').waitFor();
      assert.deepEqual(await expanded(), ['true', 'true']);

      await completed.click();
      await undated.click();
      assert.deepEqual(await expanded(), ['false', 'false']);
      await page.locator('#overview-week-days button[data-date="2026-11-06"]').click();
      await page.waitForFunction(() => /^已完成 1/.test(document.getElementById('overview-completed-toggle').textContent));
      assert.deepEqual(await expanded(), ['false', 'false'], 'another date does not reopen what the user closed');
      assert.equal(await page.locator('#overview-completed-list').isHidden(), true);

      await page.goto('http://telebrain.test/?view=calendar');
      const group = page.locator('#calendar-undated-group');
      await page.locator('#calendar-undated .todo-row[data-id="9"]').waitFor();
      assert.equal(await group.evaluate(node => node.open), true);
      await page.locator('#calendar-grid [aria-label="2026-11-10"]').click();
      assert.equal(await group.evaluate(node => node.open), true);
      await group.locator('summary').click();
      await page.locator('#calendar-grid [aria-label="2026-11-12"]').click();
      assert.equal(await group.evaluate(node => node.open), false, 'redrawing does not reopen it');
      await context.close();
    });
    // spectra-scenario: daily-planning / Failed status change
    await check('overview keeps the previous status and shows the error when a status change fails', async () => {
      const { context, page } = await fixture(browser);
      await serveTodos(context, [{ id: 7, title: '買牛奶', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' }]);
      await context.route('**/api/todos/7', route => (route.request().method() === 'PATCH' ? route.fulfill({ status: 500, json: { ok: false, error: '資料庫忙碌' } }) : route.fallback()));
      await page.goto('http://telebrain.test/?view=overview');
      const checkbox = page.locator('#overview-day-list .todo-row[data-id="7"] .todo-checkbox');
      await checkbox.check({ force: true, noWaitAfter: true }).catch(() => {});
      await page.locator('#overview-todos-error').waitFor();
      assert.equal(await page.locator('#overview-todos-error').textContent(), '資料庫忙碌');
      assert.equal(await checkbox.isChecked(), false);
      assert.equal(await page.locator('#overview-day-list .todo-row[data-id="7"]').count(), 1);
      await context.close();
    });

    // spectra-scenario: daily-planning / Unchecking a started todo resumes it
    await check('overview unchecking a todo that started an hour ago sends doing, shows ◐ and keeps the start', async () => {
      const started = localStartFields(new Date(Date.now() - 3600 * 1000));
      const { context, page, errors } = await fixture(browser);
      const server = await serveTodos(context, [{ id: 7, title: '買牛奶', status: 'done', due_at: '2026-11-06', due_date: '2026-11-06', completed_at: '2026-11-06 09:00:00+08:00', ...started }]);
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-completed-list .todo-row[data-id="7"] .todo-checkbox').uncheck();
      const row = page.locator('#overview-day-list .todo-row[data-id="7"]');
      await row.waitFor();
      assert.deepEqual(server.log.filter(entry => entry.startsWith('PATCH')), ['PATCH 7 {"status":"doing"}']);
      assert.equal(await row.locator('.todo-status-symbol').textContent(), '◐');
      const [, month, day] = started.start_date.split('-').map(Number);
      assert.equal(await row.locator('.todo-start-label').textContent(), `${month}/${day} ${started.start_time} 開始`);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Unchecking a todo without a past start reopens it
    await check('overview unchecking a todo without a start or with a start tomorrow sends open', async () => {
      const tomorrow = localStartFields(new Date(Date.now() + 24 * 3600 * 1000));
      const tomorrowDate = localStartFields(new Date(Date.now() + 24 * 3600 * 1000), false);
      const { context, page, errors } = await fixture(browser);
      const done = { status: 'done', due_at: '2026-11-06', due_date: '2026-11-06', completed_at: '2026-11-06 09:00:00+08:00' };
      const server = await serveTodos(context, [
        { id: 8, title: '沒有開始', ...done },
        { id: 9, title: '明天開始', ...done, ...tomorrow },
        { id: 10, title: '明天開始只有日期', ...done, ...tomorrowDate },
      ]);
      await page.goto('http://telebrain.test/?view=overview');
      for (const id of [8, 9, 10]) {
        await page.locator(`#overview-completed-list .todo-row[data-id="${id}"] .todo-checkbox`).uncheck();
        await page.locator(`#overview-day-list .todo-row[data-id="${id}"]`).waitFor();
        assert.equal(await page.locator(`#overview-day-list .todo-row[data-id="${id}"] .todo-status-symbol`).count(), 0);
      }
      assert.deepEqual(server.log.filter(entry => entry.startsWith('PATCH')), ['PATCH 8 {"status":"open"}', 'PATCH 9 {"status":"open"}', 'PATCH 10 {"status":"open"}']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Unchecking a started todo resumes it
    await check('overview unchecking a todo whose start is today without a time sends doing', async () => {
      const { context, page, errors } = await fixture(browser);
      const server = await serveTodos(context, [{ id: 11, title: '今天開始只有日期', status: 'done', due_at: '2026-11-06', due_date: '2026-11-06', completed_at: '2026-11-06 09:00:00+08:00', ...localStartFields(new Date(), false) }]);
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-completed-list .todo-row[data-id="11"] .todo-checkbox').uncheck();
      await page.locator('#overview-day-list .todo-row[data-id="11"] .todo-status-symbol').waitFor();
      assert.deepEqual(server.log.filter(entry => entry.startsWith('PATCH')), ['PATCH 11 {"status":"doing"}']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview completed row aligns checkbox with title and completed time within 2px', async () => {
      const openTodo = { id: 7, title: '買牛奶', content: '', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' };
      const completed = [
        { id: 501, title: '寫完報告', content: '細節', status: 'done', due_at: '2026-11-06', due_date: '2026-11-06', completed_at: '2026-11-06 01:00:00', completed_date: '2026-11-06', completed_time: '09:00' },
      ];
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos/completed**', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, todos: completed } });
      });
      await context.route('**/api/todos', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: [openTodo] } });
      });
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=overview');

      const normalRow = page.locator('#overview-day-list .todo-row[data-id="7"]');
      await normalRow.waitFor({ state: 'visible' });
      const normalCheckbox = normalRow.locator('.todo-checkbox');
      const normalCbBox = await normalCheckbox.boundingBox();

      const groupToggle = page.locator('#overview-completed-toggle');
      await groupToggle.waitFor({ state: 'visible' });

      const completedRow = page.locator('#overview-completed-list .todo-row[data-id="501"]');
      await completedRow.waitFor({ state: 'visible' });
      const completedCheckbox = completedRow.locator('.todo-checkbox');
      const completedTitle = completedRow.locator('.todo-content');
      const completedTime = completedRow.locator('.overview-completed-time');

      const cbBox = await completedCheckbox.boundingBox();
      const titleBox = await completedTitle.boundingBox();
      const timeBox = await completedTime.boundingBox();

      assert.ok(cbBox && titleBox && timeBox && normalCbBox, 'all elements have bounding boxes');

      const screenshot1440 = path.join(output, 'overview-completed-align-1440.png');
      await page.screenshot({ path: screenshot1440, fullPage: true });
      console.log('SCREENSHOT_1440:', screenshot1440);

      assert.equal(Math.round(cbBox.x), Math.round(normalCbBox.x), 'completed checkbox left aligns with normal todo checkbox');

      const cbCenterY = cbBox.y + cbBox.height / 2;
      const titleCenterY = titleBox.y + titleBox.height / 2;
      const timeCenterY = timeBox.y + timeBox.height / 2;
      const diffTitleY = Math.abs(cbCenterY - titleCenterY);
      const diffTimeY = Math.abs(cbCenterY - timeCenterY);
      assert.ok(diffTitleY <= 2, `checkbox and title vertical centers align within 2px (diff: ${diffTitleY})`);
      assert.ok(diffTimeY <= 2, `checkbox and completed time vertical centers align within 2px (diff: ${diffTimeY})`);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('general todo rows on overview and calendar align control with first line of title', async () => {
      const longTitle = '這是一個非常非常非常非常非常非常非常非常非常長而且必定會在欄位寬度內自動換行的待辦事項標題測試文字，用來驗證多行標題時勾選框是否對齊第一行';
      const openTodos = [
        { id: 1, title: '買牛奶', content: '', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' },
        { id: 2, title: longTitle, content: '', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' },
      ];
      const calItems = [
        { kind: 'todo', id: 1, title: '買牛奶', status: 'open', date: '2026-11-06' },
        { kind: 'todo', id: 2, title: longTitle, status: 'open', date: '2026-11-06' },
      ];
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos**', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: openTodos } });
      });
      await context.route('**/api/calendar**', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, items: calItems, skipped_schedules: 0 } });
      });
      await page.setViewportSize({ width: 1440, height: 900 });

      // 1. Overview
      await page.goto('http://telebrain.test/?view=overview');
      const overviewRow1 = page.locator('#overview-day-list .todo-row[data-id="1"]');
      await overviewRow1.waitFor({ state: 'visible' });
      const overviewRow2 = page.locator('#overview-day-list .todo-row[data-id="2"]');
      await overviewRow2.waitFor({ state: 'visible' });

      const overviewShot = path.join(output, 'todo-row-align-overview-1440.png');
      await page.screenshot({ path: overviewShot, fullPage: true });
      console.log('SCREENSHOT_OVERVIEW_1440:', overviewShot);

      const ovAlign1 = await overviewRow1.evaluate(row => {
        const cb = row.querySelector('.todo-checkbox');
        const titleBtn = row.querySelector('.todo-content');
        const cbBox = cb.getBoundingClientRect();
        const range = document.createRange();
        range.selectNodeContents(titleBtn.firstChild);
        const firstLine = range.getClientRects()[0];
        const cbCenterY = cbBox.y + cbBox.height / 2;
        const lineCenterY = firstLine.y + firstLine.height / 2;
        return { diff: Math.abs(cbCenterY - lineCenterY), cbCenterY, lineCenterY };
      });
      assert.ok(ovAlign1.diff <= 2, `overview single-line todo checkbox and first line align within 2px (diff: ${ovAlign1.diff})`);

      const ovAlign2 = await overviewRow2.evaluate(row => {
        const cb = row.querySelector('.todo-checkbox');
        const titleBtn = row.querySelector('.todo-content');
        const cbBox = cb.getBoundingClientRect();
        const range = document.createRange();
        range.selectNodeContents(titleBtn.firstChild);
        const rects = range.getClientRects();
        const firstLine = rects[0];
        const lastLine = rects[rects.length - 1];
        const cbCenterY = cbBox.y + cbBox.height / 2;
        const lineCenterY = firstLine.y + firstLine.height / 2;
        return {
          lines: rects.length,
          diff: Math.abs(cbCenterY - lineCenterY),
          cbCenterY,
          firstLineCenterY: lineCenterY,
          lastLineCenterY: lastLine.y + lastLine.height / 2,
        };
      });
      assert.ok(ovAlign2.lines > 1, 'overview long todo wraps to multiple lines');
      assert.ok(ovAlign2.diff <= 2, `overview multi-line todo checkbox aligns with first line within 2px (diff: ${ovAlign2.diff})`);

      // 2. Calendar
      await page.goto('http://telebrain.test/?view=calendar');
      const calRow1 = page.locator('#calendar-day-detail .todo-row[data-id="1"]');
      await calRow1.waitFor({ state: 'visible' });
      const calRow2 = page.locator('#calendar-day-detail .todo-row[data-id="2"]');
      await calRow2.waitFor({ state: 'visible' });

      const calShot = path.join(output, 'todo-row-align-calendar-1440.png');
      await page.screenshot({ path: calShot, fullPage: true });
      console.log('SCREENSHOT_CALENDAR_1440:', calShot);

      const calAlign1 = await calRow1.evaluate(row => {
        const btn = row.querySelector('.status-cycle-btn');
        const titleBtn = row.querySelector('.todo-content');
        const btnBox = btn.getBoundingClientRect();
        const range = document.createRange();
        range.selectNodeContents(titleBtn.firstChild);
        const firstLine = range.getClientRects()[0];
        const btnCenterY = btnBox.y + btnBox.height / 2;
        const lineCenterY = firstLine.y + firstLine.height / 2;
        return { diff: Math.abs(btnCenterY - lineCenterY), btnCenterY, lineCenterY };
      });
      assert.ok(calAlign1.diff <= 2, `calendar single-line todo status button and first line align within 2px (diff: ${calAlign1.diff})`);

      const calAlign2 = await calRow2.evaluate(row => {
        const btn = row.querySelector('.status-cycle-btn');
        const titleBtn = row.querySelector('.todo-content');
        const btnBox = btn.getBoundingClientRect();
        const range = document.createRange();
        range.selectNodeContents(titleBtn.firstChild);
        const rects = range.getClientRects();
        const firstLine = rects[0];
        const btnCenterY = btnBox.y + btnBox.height / 2;
        const lineCenterY = firstLine.y + firstLine.height / 2;
        return {
          lines: rects.length,
          diff: Math.abs(btnCenterY - lineCenterY),
          btnCenterY,
          firstLineCenterY: lineCenterY,
        };
      });
      assert.ok(calAlign2.lines > 1, 'calendar long todo wraps to multiple lines');
      assert.ok(calAlign2.diff <= 2, `calendar multi-line todo status button aligns with first line within 2px (diff: ${calAlign2.diff})`);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('calendar day detail title and id gap matches the same overview todo', async () => {
      const todos = [
        {
          id: 1,
          title: '買牛奶',
          content: '',
          status: 'open',
          due_at: '2026-11-06',
          due_date: '2026-11-06',
          type: { id: 1, name: '生活' },
          start_date: '2026-11-05',
          start_time: '09:00'
        },
        {
          id: 2,
          title: '買牛奶',
          content: '',
          status: 'open',
          due_at: null,
          due_date: null,
          type: { id: 1, name: '生活' }
        }
      ];
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos**', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        const url = new URL(route.request().url());
        if (url.pathname.endsWith('/completed')) return route.fulfill({ json: { ok: true, todos: [] } });
        return route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos } });
      });
      await context.route('**/api/calendar**', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, items: [], skipped_schedules: 0 } });
      });
      await page.setViewportSize({ width: 1440, height: 900 });
      const titleIdGap = row => row.evaluate(node => {
        const title = node.querySelector('.todo-content');
        const idLabel = node.querySelector('.todo-id-label');
        return idLabel.getBoundingClientRect().left - title.getBoundingClientRect().right;
      });

      await page.goto('http://telebrain.test/?view=overview');
      const overviewRow = page.locator('#overview-day-list .todo-row[data-id="1"]');
      await overviewRow.waitFor({ state: 'visible' });
      const overviewGap = await titleIdGap(overviewRow);
      const overviewUndated = page.locator('#overview-undated-list .todo-row[data-id="2"]');
      await overviewUndated.waitFor({ state: 'visible' });
      const overviewUndatedGap = await titleIdGap(overviewUndated);

      await page.goto('http://telebrain.test/?view=calendar');
      const calendarRow = page.locator('#calendar-day-detail .todo-row[data-id="1"]');
      await calendarRow.waitFor({ state: 'visible' });
      const shot = path.join(os.tmpdir(), 'telebrain-calendar-todo-id-gap-1440.png');
      await page.screenshot({ path: shot, fullPage: true });
      console.log('SCREENSHOT_CALENDAR_ID_GAP_1440:', shot);
      const calendarGap = await titleIdGap(calendarRow);
      assert.ok(calendarGap > 0, `calendar title-to-id gap is ${calendarGap}`);
      assert.ok(Math.abs(calendarGap - overviewGap) <= 1, `calendar gap ${calendarGap} vs overview ${overviewGap}`);

      const calendarUndated = page.locator('#calendar-undated .todo-row[data-id="2"]');
      await calendarUndated.waitFor({ state: 'visible' });
      const calendarUndatedGap = await titleIdGap(calendarUndated);
      assert.ok(calendarUndatedGap > 0, `undated title-to-id gap is ${calendarUndatedGap}`);
      assert.ok(Math.abs(calendarUndatedGap - overviewUndatedGap) <= 1, `undated gap ${calendarUndatedGap} vs overview ${overviewUndatedGap}`);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview back-to-today keeps its space so the calendar link does not shift', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-week-days button.week-day').first().waitFor({ state: 'visible' });

      const backToday = page.locator('#overview-back-today');
      const calLink = page.locator('#overview-goto-calendar');
      const shotDir = process.env.BACK_TODAY_SHOT_DIR;
      if (shotDir) fs.mkdirSync(shotDir, { recursive: true });

      const todayX = (await calLink.boundingBox()).x;
      assert.equal(await backToday.evaluate(e => getComputedStyle(e).visibility), 'hidden', 'back to today visibility hidden when viewing today');
      await calLink.focus();
      await page.keyboard.press('Shift+Tab');
      assert.notEqual(await page.evaluate(() => document.activeElement.id), 'overview-back-today', 'Tab must skip hidden back to today');
      if (shotDir) await page.screenshot({ path: path.join(shotDir, '1440-today-selected.png') });

      await page.locator('#overview-week-days button[data-date="2026-11-04"]').click();
      assert.equal(await backToday.evaluate(e => getComputedStyle(e).visibility), 'visible', 'back to today visible when another day is selected');
      assert.equal((await calLink.boundingBox()).x, todayX, 'calendar link x must not change between today and another day');
      await calLink.focus();
      await page.keyboard.press('Shift+Tab');
      assert.equal(await page.evaluate(() => document.activeElement.id), 'overview-back-today', 'Tab reaches visible back to today');
      if (shotDir) await page.screenshot({ path: path.join(shotDir, '1440-other-day-selected.png') });

      await page.keyboard.press('Enter');
      assert.equal(await page.locator('#overview-week-days button[data-date="2026-11-06"]').getAttribute('aria-pressed'), 'true', 'back to today selects today');
      assert.equal((await calLink.boundingBox()).x, todayX, 'calendar link x must not change after returning to today');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview back-to-today is in initial HTML without hidden attribute and keeps the calendar link x before scripts run', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-week-days button.week-day').first().waitFor({ state: 'visible' });
      const renderedX = (await page.locator('#overview-goto-calendar').boundingBox()).x;

      const staticContext = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 1440, height: 900 } });
      await staticContext.route('http://telebrain.test/**', async route => {
        const url = new URL(route.request().url());
        if (url.pathname === '/') return route.fulfill({ contentType: 'text/html', body: source.replace('data-tool-panel="overview" hidden>', 'data-tool-panel="overview">') });
        const filePath = path.join(staticDir, url.pathname.slice('/static/'.length));
        if (!url.pathname.startsWith('/static/') || !filePath.startsWith(staticDir) || !fs.existsSync(filePath)) return route.fulfill({ status: 404, body: 'Not Found' });
        return route.fulfill({ contentType: filePath.endsWith('.css') ? 'text/css' : 'application/octet-stream', body: fs.readFileSync(filePath) });
      });
      const staticPage = await staticContext.newPage();
      await staticPage.goto('http://telebrain.test/?view=overview');
      const back = staticPage.locator('#overview-back-today');
      assert.equal(await back.evaluate(e => e.hasAttribute('hidden')), false, 'initial HTML must not carry hidden attribute');
      assert.equal(await back.evaluate(e => getComputedStyle(e).visibility), 'hidden', 'initial back to today visibility hidden');
      assert.equal((await staticPage.locator('#overview-goto-calendar').boundingBox()).x, renderedX, 'calendar link x before scripts must equal x after render');

      assert.deepEqual(errors, []);
      await staticContext.close();
      await context.close();
    });

    await check('overview columns group overdue, selected day, and undated with inline add and status controls', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', async route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 201, content: '逾期進行中待辦', status: 'doing', due_at: '2026-11-05', due_date: '2026-11-05' },
                { id: 202, content: '今日進行中待辦', status: 'doing', due_at: '2026-11-06', due_date: '2026-11-06' },
                { id: 203, content: '今日待辦', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' },
                { id: 204, content: '奇怪日期的待辦', status: 'open', due_at: '下週二下午', due_date: null }
              ]
            })
          });
        }
        calls.push({ path: '/api/todos', method: route.request().method(), body: route.request().postDataJSON() });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true,"id":301}' });
      });

      await page.goto('http://telebrain.test/?view=overview');

      const overdueCol = page.locator('#overview-col-overdue');
      await overdueCol.waitFor({ state: 'visible' });
      assert(await overdueCol.isVisible(), 'overdue column is visible on today');
      const overdueRow = overdueCol.locator('.todo-row[data-id="201"]');
      assert(await overdueRow.isVisible());
      assert.match(await overdueRow.textContent(), /◐/);
      assert.match(await overdueRow.textContent(), /逾期進行中待辦/);

      const dayCol = page.locator('#overview-col-day');
      const row202 = dayCol.locator('.todo-row[data-id="202"]');
      assert.match(await row202.textContent(), /◐/);
      assert.match(await row202.textContent(), /今日進行中待辦/);

      const undatedCol = page.locator('#overview-col-undated');
      const undatedToggle = page.locator('#overview-undated-toggle');
      assert.equal(await undatedToggle.getAttribute('aria-expanded'), 'true');
      const row204 = undatedCol.locator('.todo-row[data-id="204"]');
      assert(await row204.isVisible());
      assert.match(await row204.textContent(), /下週二下午/);

      const inlineInput = page.locator('#overview-inline-add');
      await inlineInput.fill('測試頁內 Enter 新增');
      await inlineInput.press('Enter');
      await page.waitForFunction(() => document.getElementById('overview-inline-add').value === '');
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos',
        method: 'POST',
        body: { title: '測試頁內 Enter 新增', due_at: '2026-11-06' }
      });

      const wedBtn = page.locator('#overview-week-days button[data-date="2026-11-04"]');
      await wedBtn.click();
      assert(!await overdueCol.isVisible(), 'overdue column is hidden when not viewing today');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview displays setup reason banner at top when mode is setup with reason', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/status', route => {
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            mode: 'setup',
            reason: '資料庫升級中需要設定',
            version: '0.9.3',
            uptime_seconds: 120,
            settings_pending_apply: false
          })
        });
      });

      await page.goto('http://telebrain.test/?view=overview');
      const banner = page.locator('#status-reason-banner');
      await banner.waitFor({ state: 'visible' });
      assert.match(await banner.textContent(), /資料庫升級中需要設定/);
      assert.equal(await page.locator('.overview-status').count(), 0, 'overview-status is removed');

      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Bars show status
    await check('calendar displays status bars for open, doing, done, overdue, schedules, and legend', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/calendar**', async route => {
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            today: '2026-11-06',
            skipped_schedules: 0,
            items: [
              { kind: 'todo', id: 11, title: '未開始任務', content: '未開始任務', status: 'open', date: '2026-11-06' },
              { kind: 'todo', id: 12, title: '進行中任務', content: '進行中任務', status: 'doing', date: '2026-11-06' },
              { kind: 'todo', id: 13, title: '已完成任務', content: '已完成任務', status: 'done', date: '2026-11-07' },
              { kind: 'todo', id: 14, title: '第四項待辦', content: '第四項待辦', status: 'open', date: '2026-11-06' },
              { kind: 'todo', id: 15, title: '逾期待辦', content: '逾期待辦', status: 'open', date: '2026-11-05' },
              { kind: 'schedule', id: 1, title: '每日提醒', time: '09:00', date: '2026-11-06' }
            ]
          })
        });
      });
      await context.route('**/api/todos/completed**', route => route.fulfill({
        json: { ok: true, todos: [{ id: 13, title: '已完成任務', content: '已完成任務', status: 'done', completed_at: '2026-11-06 09:00:00+08:00', completed_date: '2026-11-06', completed_time: '09:00' }] },
      }));

      await page.goto('http://telebrain.test/?view=calendar');

      const legend = page.locator('#calendar-legend');
      await legend.waitFor({ state: 'visible' });
      assert.match(await legend.textContent(), /○.*未開始/);
      assert.match(await legend.textContent(), /◐.*進行中/);
      assert.match(await legend.textContent(), /✓.*已完成/);
      assert.match(await legend.textContent(), /逾期/);
      assert.match(await legend.textContent(), /◷.*排程/);

      const cellToday = page.locator('#calendar-grid button[aria-label="2026-11-06"]');
      await cellToday.waitFor({ state: 'visible' });

      const bars = cellToday.locator('.cal-bar');
      assert.equal(await bars.count(), 3, 'displays max 3 bars');
      assert(await cellToday.locator('.cal-more').isVisible(), 'shows 還有 N 項');
      const visibleBars = await cellToday.locator('.cal-bar:not([hidden])').count();
      assert.equal(await cellToday.locator('.cal-more').textContent(), `還有 ${5 - visibleBars} 項`);

      const cellOverdue = page.locator('#calendar-grid button[aria-label="2026-11-05"]');
      const overdueBar = cellOverdue.locator('.cal-bar.overdue, .cal-bar[data-status="overdue"]');
      assert.equal(await overdueBar.count(), 1);
      assert.match(await cellOverdue.textContent(), /逾期待辦/);

      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Bar spans from start to due
    // spectra-scenario: daily-planning / Bar continues into the next week
    // spectra-scenario: daily-planning / Should-start bar is gray and labelled
    // spectra-scenario: daily-planning / Planned bar has no label
    // spectra-scenario: daily-planning / Open-ended bar stops at today
    // spectra-scenario: daily-planning / Overdue part is red
    // spectra-scenario: daily-planning / Side column lists covering todos
    await check('calendar draws todo spans as bars across dates and lists covering todos beside the month', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      let todos = [];
      let items = [];
      let completed = [];
      const todo = (id, title, status, start, due) => fullTodo(id, { title, status, start_at: start, start_date: start, due_at: due, due_date: due });
      const span = (row, span_start, span_end, phase, extra = {}) => ({
        ...row, kind: 'todo', date: row.due_date || span_start, time: null,
        span_start, span_end, open_end: false, overdue_from: null, phase, ...extra,
      });
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-12-16', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: completed } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, today: '2026-12-16', skipped_schedules: 0, items } }));
      await page.setViewportSize({ width: 1440, height: 1000 });
      const segments = id => page.locator(`#calendar-grid .cal-span[data-id="${id}"]`).evaluateAll(bars => bars.map(bar => ({
        date: bar.closest('.cal-cell').getAttribute('aria-label'),
        status: bar.dataset.status,
        start: bar.classList.contains('span-start'),
        end: bar.classList.contains('span-end'),
        prev: bar.classList.contains('joins-prev'),
        next: bar.classList.contains('joins-next'),
        openEnd: bar.classList.contains('open-end'),
        label: bar.querySelector('.cal-span-label')?.textContent || null,
        left: bar.getBoundingClientRect().left,
        right: bar.getBoundingClientRect().right,
      })));
      const show = async () => {
        await page.goto('http://telebrain.test/?view=calendar');
        await page.locator('#calendar-grid .cal-cell[aria-label="2026-12-16"]').waitFor();
        await page.waitForFunction(() => document.querySelectorAll('#calendar-grid .cal-span').length > 0);
      };

      const early = todo(21, '提前開始', 'doing', '2026-12-15', '2026-12-18');
      const openEnded = todo(25, '沒有截止', 'doing', '2026-12-14', null);
      const late = todo(26, '逾期進行', 'doing', '2026-12-10', '2026-12-13');
      todos = [early, openEnded, late];
      items = [
        span(early, '2026-12-15', '2026-12-18', 'in_progress'),
        span(openEnded, '2026-12-14', '2026-12-16', 'in_progress', { open_end: true }),
        span(late, '2026-12-10', '2026-12-16', 'in_progress', { overdue_from: '2026-12-14' }),
      ];
      await show();

      // 一條進行中長條從 12/15 到 12/18，截止日那格沒有另一個項目
      const earlyBars = await segments(21);
      assert.deepEqual(earlyBars.map(bar => bar.date), ['2026-12-15', '2026-12-16', '2026-12-17', '2026-12-18']);
      assert(earlyBars.every(bar => bar.status === 'doing'), JSON.stringify(earlyBars));
      assert.deepEqual(earlyBars.map(bar => [bar.start, bar.end, bar.prev, bar.next]), [
        [true, false, false, true], [false, false, true, true], [false, false, true, true], [false, true, true, false],
      ]);
      assert.deepEqual(earlyBars.filter(bar => bar.label).map(bar => bar.date), ['2026-12-15']);
      assert.match(earlyBars[0].label, /◐ 提前開始/);
      for (let i = 1; i < earlyBars.length; i++) {
        assert(Math.abs(earlyBars[i].left - earlyBars[i - 1].right) <= 1, 'segments join: ' + JSON.stringify(earlyBars));
      }
      assert.equal(await page.locator('#calendar-grid .cal-bar:not(.cal-span)[data-id="21"]').count(), 0);

      // 沒有截止日的畫到今天，右端開放
      const openBars = await segments(25);
      assert.deepEqual(openBars.map(bar => bar.date), ['2026-12-14', '2026-12-15', '2026-12-16']);
      assert.equal(openBars.at(-1).openEnd, true);
      assert(openBars.slice(0, -1).every(bar => !bar.openEnd));

      // 逾期的延伸到今天，逾期那段是逾期色
      const lateBars = await segments(26);
      assert.deepEqual(lateBars.map(bar => [bar.date, bar.status]), [
        ['2026-12-10', 'doing'], ['2026-12-11', 'doing'], ['2026-12-12', 'doing'],
        ['2026-12-13', 'doing'], ['2026-12-14', 'overdue'], ['2026-12-15', 'overdue'], ['2026-12-16', 'overdue'],
      ]);
      assert.deepEqual(lateBars.filter(bar => bar.label).map(bar => bar.date), ['2026-12-10', '2026-12-13']);

      // 側欄列出期間涵蓋那天的待辦與期間
      await page.locator('#calendar-grid .cal-cell[aria-label="2026-12-16"]').click();
      await page.locator('#calendar-day-detail .todo-row[data-id="21"]').waitFor();
      assert.deepEqual((await page.locator('#calendar-day-detail .todo-row[data-id]').evaluateAll(rows => rows.map(row => Number(row.dataset.id)))).sort(), [21, 25, 26]);
      assert.match(await page.locator('#calendar-day-detail .todo-row[data-id="21"] .todo-meta').textContent(), /12\/15–12\/18/);
      assert.match(await page.locator('#calendar-day-detail .todo-row[data-id="25"] .todo-meta').textContent(), /12\/14 起/);
      assert.equal(await page.locator('#calendar-undated .todo-row[data-id="25"]').count(), 0, 'a started todo without a due date is not undated');
      await page.screenshot({ path: path.join(output, 'calendar-spans-in-progress.png') });

      const crossing = todo(22, '跨週進行', 'doing', '2026-12-17', '2026-12-22');
      const shouldStart = todo(23, '該開始的', 'open', '2026-12-15', '2026-12-18');
      const planned = todo(24, '之後開始', 'open', '2026-12-17', '2026-12-19');
      const done = { ...todo(27, '已完成的', 'done', '2026-12-10', '2026-12-18'), completed_at: '2026-12-16 09:00:00+08:00', completed_date: '2026-12-16', completed_time: '09:00' };
      todos = [crossing, shouldStart, planned];
      completed = [done];
      items = [
        span(crossing, '2026-12-17', '2026-12-22', 'in_progress'),
        span(shouldStart, '2026-12-15', '2026-12-18', 'should_start'),
        span(planned, '2026-12-17', '2026-12-19', 'planned'),
        span(done, '2026-12-18', '2026-12-18', 'due_only'),
      ];
      await show();

      // 跨週的長條在兩列各一段，接續處是平的
      const crossingBars = await segments(22);
      assert.deepEqual(crossingBars.map(bar => bar.date), ['2026-12-17', '2026-12-18', '2026-12-19', '2026-12-20', '2026-12-21', '2026-12-22']);
      assert.deepEqual(crossingBars.map(bar => [bar.start, bar.end, bar.prev, bar.next]), [
        [true, false, false, true], [false, false, true, true], [false, false, true, false],
        [false, false, false, true], [false, false, true, true], [false, true, true, false],
      ]);
      assert.deepEqual(crossingBars.filter(bar => bar.label).map(bar => bar.date), ['2026-12-17', '2026-12-20']);

      // 該開始了：灰色並標示；預定之後開始：灰色不標示
      const shouldBars = await segments(23);
      assert(shouldBars.every(bar => bar.status === 'open'), JSON.stringify(shouldBars));
      assert.match(shouldBars[0].label, /○ 該開始的 該開始了/);
      const plannedBars = await segments(24);
      assert.deepEqual(plannedBars.map(bar => bar.date), ['2026-12-17', '2026-12-18', '2026-12-19']);
      assert(plannedBars.every(bar => bar.status === 'open'), JSON.stringify(plannedBars));
      assert.doesNotMatch(plannedBars[0].label, /該開始了/);

      // 已完成的沒有長條，放在完成日
      assert.equal(await page.locator('#calendar-grid .cal-span[data-id="27"]').count(), 0);
      assert.equal(await page.locator('#calendar-grid .cal-cell[aria-label="2026-12-16"] .cal-bar[data-id="27"]').count(), 1);
      assert.equal(await page.locator('#calendar-grid .cal-cell[aria-label="2026-12-18"] .cal-bar[data-id="27"]').count(), 0);

      // 期間跨過的格子把長條算進數量
      const cell = page.locator('#calendar-grid .cal-cell[aria-label="2026-12-18"]');
      const visible = await cell.locator('.cal-bar:not([hidden])').count();
      const more = cell.locator('.cal-more');
      const hidden = await more.isVisible() ? Number((await more.textContent()).match(/\d+/)[0]) : 0;
      assert.equal(visible + hidden, 3, 'three spans cross 12/18');
      await page.screenshot({ path: path.join(output, 'calendar-spans-planned.png') });

      assert.deepEqual(errors, []);
      await context.close();
    });

    // 12 月月曆（今天 2026-12-16），長條由 bars 給：[id, 標題, 開始, 結束, phase, 其他期間欄位]
    const spanCalendar = async (viewport, bars) => {
      const fx = await fixture(browser, { planning: true });
      const todos = bars.map(([id, title, start, end, phase, extra = {}]) => fullTodo(id, {
        title, status: phase === 'in_progress' ? 'doing' : 'open', start_at: start, start_date: start,
        due_at: extra.open_end ? null : end, due_date: extra.open_end ? null : end,
      }));
      const items = bars.map(([id, , start, end, phase, extra = {}], index) => ({
        ...todos[index], id, kind: 'todo', date: end, time: null, span_start: start, span_end: end, open_end: false, overdue_from: null, phase, ...extra,
      }));
      await fx.context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await fx.context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-12-16', timezone: 'Asia/Taipei', todos } }));
      await fx.context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: [] } }));
      await fx.context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, today: '2026-12-16', skipped_schedules: 0, items } }));
      await fx.page.setViewportSize(viewport);
      await fx.page.goto('http://telebrain.test/?view=calendar');
      await fx.page.waitForFunction(() => document.querySelectorAll('#calendar-grid .cal-span').length > 0);
      return fx;
    };

    // spectra-scenario: daily-planning / Pressing a date under a bar title selects that date
    await check('calendar date under the title of an earlier bar is selected by pressing its middle', async () => {
      const long = '很長很長很長很長很長很長很長很長很長很長的標題';
      const { context, page, errors } = await spanCalendar({ width: 1440, height: 1000 }, [1, 2, 3].map(id => [700 + id, long + id, '2026-12-13', '2026-12-16', 'in_progress']));
      for (const date of ['2026-12-15', '2026-12-16']) {
        const box = await page.locator(`#calendar-grid .cal-cell[aria-label="${date}"]`).boundingBox();
        await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
        assert.equal(await page.locator('#calendar-grid .cal-cell.selected').getAttribute('aria-label'), date);
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Bars are not cut within a week
    await check('calendar bars of a week are shown on all of their dates or on none, clear of the further count', async () => {
      // 12/18、12/19 只有兩條整週長條（放得下就不需要「還有 n 項」），其餘日子更多條
      const bars = [
        [701, '逾期的工作', '2026-12-10', '2026-12-16', 'in_progress', { overdue_from: '2026-12-14' }],
        [702, '整週都在做的事情，標題很長很長很長很長很長', '2026-12-13', '2026-12-19', 'in_progress'],
        [703, '該開始的工作', '2026-12-13', '2026-12-19', 'should_start'],
        [704, '沒有截止日', '2026-12-14', '2026-12-16', 'in_progress', { open_end: true }],
        [705, '之後開始', '2026-12-15', '2026-12-17', 'planned'],
        [706, '週中進行', '2026-12-16', '2026-12-17', 'in_progress'],
      ];
      for (const [width, height] of [[1280, 720], [1440, 1000]]) {
        const { context, page, errors } = await spanCalendar({ width, height }, bars);
        const readWeek = () => page.evaluate(() => {
          const cells = [...document.querySelectorAll('#calendar-grid .cal-cell')];
          const first = cells.findIndex(cell => cell.getAttribute('aria-label') === '2026-12-13');
          return cells.slice(first, first + 7).map(cell => {
            const more = cell.querySelector('.cal-more:not([hidden])');
            const moreBox = more && more.getBoundingClientRect();
            const overlapped = !!moreBox && [...document.querySelectorAll('#calendar-grid .cal-bar:not([hidden]) .cal-span-label')].some(label => {
              const box = label.getBoundingClientRect();
              return box.left < moreBox.right && box.right > moreBox.left && box.top < moreBox.bottom - 1 && box.bottom > moreBox.top + 1;
            });
            return {
              date: cell.getAttribute('aria-label'),
              spans: [...cell.querySelectorAll('.cal-span')].map(bar => [bar.dataset.id, !bar.hidden]),
              shown: cell.querySelectorAll('.cal-bar:not([hidden])').length,
              more: more ? Number(more.textContent.match(/\d+/)[0]) : 0,
              overlapped,
            };
          });
        });
        const covering = date => bars.filter(([, , start, end]) => start <= date && date <= end).length;
        const assertWeek = (week, size) => {
          const shownOf = new Map();
          for (const cell of week) {
            for (const [id, visible] of cell.spans) (shownOf.get(id) || shownOf.set(id, new Set()).get(id)).add(visible);
            assert.equal(cell.shown + cell.more, covering(cell.date), `${size} ${cell.date}: shown plus the further count ${JSON.stringify(week)}`);
            assert(cell.shown <= 3, `${size} ${cell.date}: at most three items`);
            assert.equal(cell.overlapped, false, `${size} ${cell.date}: a bar title runs into the further count`);
          }
          for (const [id, states] of shownOf) assert.equal(states.size, 1, `${size}: bar ${id} is cut within the week ${JSON.stringify(week)}`);
        };
        assertWeek(await readWeek(), `${width}x${height}`);
        await page.screenshot({ path: path.join(output, `calendar-bars-week-${width}x${height}.png`) });
        // 視窗改變大小後重算
        const other = width === 1280 ? { width: 1440, height: 1000 } : { width: 1280, height: 720 };
        await page.setViewportSize(other);
        await page.waitForTimeout(200);
        assertWeek(await readWeek(), `${width}x${height} resized to ${other.width}x${other.height}`);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });
    await check('calendar drops a reload that answers after the month changed, its items and its error', async () => {
      for (const failing of [false, true]) {
        const { context, page, errors } = await fixture(browser, { planning: true });
        const todos = [fullTodo(801, { title: '十二月的事', status: 'open', due_at: '2026-12-16', due_date: '2026-12-16' }), fullTodo(802, { title: '一月的事', status: 'open', due_at: '2027-01-05', due_date: '2027-01-05' })];
        const item = todo => ({ ...todo, kind: 'todo', date: todo.due_date, time: null, span_start: todo.due_date, span_end: todo.due_date, open_end: false, overdue_from: null, phase: 'planned' });
        let hold = false;
        let release = null;
        await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
        await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-12-16', timezone: 'Asia/Taipei', todos } }));
        await context.route('**/api/todos/*', route => route.request().method() === 'GET' ? fulfillTodoDetail(route, todos) : route.fulfill({ json: { ok: true } }));
        await context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: [] } }));
        await context.route('**/api/calendar**', async route => {
          const items = [item(todos[new URL(route.request().url()).searchParams.get('from') < '2026-12-15' ? 0 : 1])];
          if (hold) {
            hold = false;
            await new Promise(resolve => { release = resolve; });
            if (failing) return route.fulfill({ status: 500, json: { ok: false, error: '舊月份讀不到' } });
          }
          return route.fulfill({ json: { ok: true, today: '2026-12-16', skipped_schedules: 0, items } });
        });
        await page.goto('http://telebrain.test/?view=calendar');
        const bar = (date, id) => page.locator(`#calendar-grid .cal-cell[aria-label="${date}"] .cal-bar[data-id="${id}"]`);
        await bar('2026-12-16', 801).waitFor();
        hold = true;
        await page.locator('#calendar-day-detail .todo-row[data-id="801"] .status-cycle-btn').click();
        while (!release) await page.waitForTimeout(20);
        await page.locator('#calendar-next').click();
        await bar('2027-01-05', 802).waitFor();
        const answered = page.waitForResponse(response => response.url().includes('/api/calendar'));
        release();
        await answered;
        await page.waitForTimeout(200);
        assert.equal(await bar('2027-01-05', 802).count(), 1, `failing=${failing}: the new month keeps its items`);
        assert.equal(await page.locator('#calendar-error').isHidden(), true, `failing=${failing}: no error of the old month`);
        assert.deepEqual(errors.filter(error => !error.includes('500')), []);
        await context.close();
      }
    });
    // spectra-scenario: daily-planning / Finished early
    // spectra-scenario: daily-planning / Done without a due date
    // spectra-scenario: daily-planning / Same as the Overview
    await check('calendar places done todos on their completion date, lists the same ones as the overview, and moves a todo when it is completed', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      const done = (id, title, due) => ({
        id, title, status: 'done', completed_at: '2026-11-06 10:00:00+08:00',
        due_at: due, due_date: due,
      });
      await serveTodos(context, [
        done(601, '提早完成', '2026-11-07'),
        done(602, '沒有期限就完成', null),
        done(603, '逾期後完成', '2026-11-02'),
        { id: 606, title: '明天到期', due_at: '2026-11-07', due_date: '2026-11-07' },
        { id: 607, title: '還沒排日期' },
      ]);
      const dayIds = async () => (await page.locator('#calendar-day-detail .todo-row[data-id]').evaluateAll(rows => rows.map(row => Number(row.dataset.id)))).sort();
      const cell = date => page.locator(`#calendar-grid button[aria-label="${date}"]`);
      const barIds = async date => cell(date).locator('.cal-bar[data-kind="todo"]').evaluateAll(bars => bars.map(bar => Number(bar.dataset.id)).sort());

      await page.goto('http://telebrain.test/?view=calendar');
      await cell('2026-11-06').waitFor();
      await page.locator('#calendar-day-detail .todo-row[data-id="601"]').waitFor();

      // 完成日當天：提早完成、沒有期限的都在；未完成與已完成各自的位置
      assert.deepEqual(await dayIds(), [601, 602, 603]);
      assert.deepEqual(await barIds('2026-11-06'), [601, 602, 603]);
      assert.equal(await page.locator('#calendar-day-detail .todo-row[data-id="601"] .status-cycle-btn').textContent(), '✓ 已完成');
      assert.deepEqual(await barIds('2026-11-07'), [606], 'done todos are not on their due date, open ones are');
      assert.deepEqual(await barIds('2026-11-02'), [], 'a todo completed after its due date is not on the due date');
      await cell('2026-11-07').click();
      assert.deepEqual(await dayIds(), [606]);
      await cell('2026-11-02').click();
      assert.deepEqual(await dayIds(), []);

      // 未排日期清單不含已完成
      assert.deepEqual(await page.locator('#calendar-undated .todo-row[data-id]').evaluateAll(rows => rows.map(row => Number(row.dataset.id))), [607]);
      assert.equal(await page.locator('#calendar-undated-count').textContent(), '1');

      // 與總覽同一天列出同樣的已完成待辦
      await cell('2026-11-06').click();
      const calendarDone = await dayIds();
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-completed-list .todo-row[data-id="601"]').waitFor();
      const overviewDone = (await page.locator('#overview-completed-list .todo-row[data-id]').evaluateAll(rows => rows.map(row => Number(row.dataset.id)))).sort();
      assert.deepEqual(overviewDone, calendarDone);

      // 從行事曆把明天到期的待辦完成：移到完成當天，月格與側欄數量一致
      await page.goto('http://telebrain.test/?view=calendar');
      await cell('2026-11-07').click();
      const status = page.locator('#calendar-day-detail .todo-row[data-id="606"] .status-cycle-btn');
      await status.click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="606"] .status-cycle-btn').textContent.includes('◐'));
      await status.click();
      await page.locator('#calendar-day-detail .todo-row[data-id="606"]').waitFor({ state: 'detached' });
      assert.deepEqual(await barIds('2026-11-07'), []);
      await cell('2026-11-06').click();
      assert.deepEqual(await dayIds(), [601, 602, 603, 606]);
      const shownBars = await cell('2026-11-06').locator('.cal-bar:not([hidden])').count();
      const more = cell('2026-11-06').locator('.cal-more');
      const hiddenCount = await more.isVisible() ? Number((await more.textContent()).match(/\d+/)[0]) : 0;
      assert.equal(shownBars + hiddenCount, 4, 'month cell and side column list the same number of todos');

      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Cycle status
    // spectra-scenario: daily-planning / Open a schedule from the calendar
    await check('calendar status control cycles open doing done open, inline add posts, and schedule opens drawer', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true, schedules: true });
      await serveTodos(context, [
        { id: 501, title: '', content: '可切換狀態待辦', due_at: '2026-11-06', due_date: '2026-11-06' },
        { id: 502, title: '', content: '未排日期項目' },
      ], { lists: false, startAt: null, calls });
      await context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: [] } }));
      await context.route('**/api/calendar**', async route => {
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            today: '2026-11-06',
            skipped_schedules: 0,
            items: [
              { kind: 'todo', id: 501, title: '可切換狀態待辦', content: '可切換狀態待辦', status: 'open', date: '2026-11-06' },
              { kind: 'schedule', id: 1, title: '每日晨會', time: '09:00', date: '2026-11-06' }
            ]
          })
        });
      });
      await context.route('**/api/todos', async route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 501, content: '可切換狀態待辦', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' },
                { id: 502, content: '未排日期項目', status: 'open', due_at: null, due_date: null }
              ]
            })
          });
        }
        calls.push({ path: route.request().url().replace('http://telebrain.test', ''), method: route.request().method(), body: route.request().postDataJSON() });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true,"id":503}' });
      });

      await page.goto('http://telebrain.test/?view=calendar');

      const statusBtn = page.locator('#calendar-day-detail .todo-row[data-id="501"] .status-cycle-btn');
      await statusBtn.waitFor({ state: 'visible' });
      assert.match(await statusBtn.textContent(), /○.*未開始/);

      // Cycle 1: open -> doing
      await statusBtn.click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="501"] .status-cycle-btn').textContent.includes('◐'));
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos/501',
        method: 'PATCH',
        body: { status: 'doing' }
      });

      // Cycle 2: doing -> done
      await statusBtn.click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="501"] .status-cycle-btn').textContent.includes('✓'));
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos/501',
        method: 'PATCH',
        body: { status: 'done' }
      });

      // Cycle 3: done -> open
      await statusBtn.click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="501"] .status-cycle-btn').textContent.includes('○'));
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos/501',
        method: 'PATCH',
        body: { status: 'open' }
      });

      // Test failure preserves status
      await context.route('**/api/todos/501', route => {
        return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"狀態變更失敗"}' });
      });
      await statusBtn.click();
      const err = page.locator('#calendar-error');
      await err.waitFor({ state: 'visible' });
      assert.match(await err.textContent(), /狀態變更失敗/);
      assert.match(await statusBtn.textContent(), /○.*未開始/);
      await context.unroute('**/api/todos/501');

      // Test inline add on calendar
      const inlineAdd = page.locator('#calendar-inline-add');
      await inlineAdd.fill('行事曆頁內待辦');
      await inlineAdd.press('Enter');
      await page.waitForFunction(() => document.getElementById('calendar-inline-add').value === '');
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos',
        method: 'POST',
        body: { title: '行事曆頁內待辦', due_at: '2026-11-06' }
      });

      // Test clicking schedule opens schedule detail
      const schBtn = page.locator('#calendar-day-detail .schedule-row, #calendar-day-detail button:has-text("開啟"), #calendar-day-detail button:has-text("詳情")').first();
      await schBtn.click();
      await page.waitForFunction(() => document.querySelector('nav.tools [data-tool="schedule"]')?.classList.contains('active'));
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '測試提醒');
      assert.equal(page.url().includes('view=schedule'), true);

      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Narrow window
    await check('planning keeps a large calendar beside independently scrolling day items', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      for (const [width, height] of [[1440, 900], [1024, 768], [1440, 600], [390, 844], [780, 600]]) {
        await page.setViewportSize({ width, height });
        for (const tool of ['calendar']) {
          await page.locator(`[data-tool="${tool}"]`).click();
          const grid = page.locator('#calendar-grid');
          const list = page.locator('#calendar-day-detail');
          await page.waitForFunction(() => document.getElementById('calendar-grid').querySelectorAll('.cal-cell').length === 35);
          const calendar = await grid.boundingBox();
          const items = await list.boundingBox();
          assert(calendar.height >= 6 * 44, 'date cells must remain usable');
          if (width >= 960) {
            assert(items.x >= calendar.x + calendar.width, 'day items must be right of calendar');
            if (height >= 768) assert(calendar.y + calendar.height <= height, 'all weeks must fit in viewport: ' + JSON.stringify({ tool, width, height, calendar }));
            const pane = list.locator('xpath=..');
            assert(await pane.evaluate(e => e.scrollHeight > e.clientHeight), 'long day list must scroll independently');
            await pane.evaluate(e => { e.scrollTop = e.scrollHeight; });
            assert.equal((await grid.boundingBox()).y, calendar.y, 'scrolling items must leave calendar in place');
            await pane.evaluate(e => { e.scrollTop = 0; });
          } else assert(items.y >= calendar.y + calendar.height, 'narrow layout must put items below calendar');
          assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no document overflow');
          await page.screenshot({ path: path.join(output, `planning-${tool}-${width}x${height}.png`) });
        }
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('todo rows show display title, type and start, and quick add splits the first line', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      const posts = [];
      const todos = [
        {
          id: 7,
          title: '報價單',
          content: '記得附上運費',
          status: 'open',
          type: { id: 1, name: '工作' },
          start_at: '2026-11-20 14:00',
          start_date: '2026-11-20',
          start_time: '14:00',
          due_at: '2026-11-06',
          due_date: '2026-11-06'
        },
        {
          id: 8,
          title: '',
          content: '買牛奶',
          status: 'open',
          due_at: '2026-11-06',
          due_date: '2026-11-06',
          start_date: '2026-11-21'
        }
      ];
      await context.route('**/api/todos', async route => {
        if (route.request().method() === 'POST') {
          posts.push(route.request().postDataJSON());
          return route.fulfill({ json: { ok: true, id: 900 } });
        }
        return route.fulfill({
          json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos }
        });
      });
      await page.goto('http://telebrain.test/?view=overview');
      const titled = page.locator('#overview-day-list .todo-row[data-id="7"]');
      const legacy = page.locator('#overview-day-list .todo-row[data-id="8"]');
      await titled.waitFor();
      assert.equal(await titled.locator('.todo-content').textContent(), '報價單');
      assert.equal(await titled.locator('.todo-type-label').textContent(), '工作');
      assert.equal(await titled.locator('.todo-start-label').textContent(), '11/20 14:00 開始');
      assert.equal(await titled.locator('.todo-body-indicator').textContent(), '內文');
      assert.equal(await legacy.locator('.todo-content').textContent(), '買牛奶');
      assert.equal(await legacy.locator('.todo-start-label').textContent(), '11/21 開始');
      const preview = page.locator('#overview-week-days [data-date="2026-11-06"] .week-day-preview');
      assert.equal(await preview.textContent(), '報價單');

      await page.locator('#quick-add-btn').click();
      await page.locator('#qa-title').fill('報價單');
      await page.locator('#qa-content').fill('記得附上運費');
      await page.keyboard.press('Control+Enter');
      await page.waitForFunction(() => document.getElementById('todo-toast-text')?.textContent.includes('報價單'));
      assert.equal(posts.at(-1).title, '報價單');
      assert.equal(posts.at(-1).content, '記得附上運費');
      assert.equal(await page.locator('#todo-toast-text').textContent(), '已新增「報價單」');

      await page.locator('#overview-inline-add').fill('行內標題');
      await page.locator('#overview-inline-add').press('Enter');
      await page.waitForFunction(() => document.getElementById('overview-inline-add').value === '');
      assert.equal(posts.at(-1).title, '行內標題');
      assert.equal(posts.at(-1).content, undefined);

      await page.goto('http://telebrain.test/?view=calendar');
      const calRow = page.locator('#calendar-day-detail .todo-row[data-id="7"]');
      await calRow.waitFor();
      assert.equal(await calRow.locator('.todo-content').textContent(), '報價單');
      assert.equal(await calRow.locator('.todo-type-label').textContent(), '工作');
      assert.equal(await calRow.locator('.todo-start-label').textContent(), '11/20 14:00 開始');
      const calLegacy = page.locator('#calendar-day-detail .todo-row[data-id="8"]');
      assert.equal(await calLegacy.locator('.todo-content').textContent(), '買牛奶');
      const undatedPeek = page.locator('#calendar-undated .todo-row[data-id="8"]');
      assert.equal(await undatedPeek.count(), 0, '有期限的舊待辦不該出現在未排日期');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Edit title and type
    // spectra-scenario: daily-planning / Clear the due date
    // spectra-scenario: daily-planning / Server rejects start after due
    // spectra-scenario: daily-planning / Discard confirmation
    // spectra-scenario: daily-planning / Status control does not open the editor
    // spectra-scenario: daily-planning / Source line
    await check('todo editor sends only changed fields and keeps status controls separate', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      const patches = [];
      let types = [{ id: 1, name: '工作' }, { id: 2, name: '生活' }];
      const todos = [
        {
          id: 7, title: '報價單', content: '記得附上運費', status: 'open', type: null,
          due_at: '2026-11-18', due_date: '2026-11-18',
          source_type: 'inbox_advice', source: { advice_id: 56 },
          completed_at: '2026-11-06 01:00:00'
        },
        {
          id: 8, title: '', content: '買牛奶', status: 'open',
          due_at: '2026-11-06', due_date: '2026-11-06'
        }
      ];
      await context.route('**/api/todos', async route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos } });
      });
      await context.route('**/api/todos/*', async route => {
        if (route.request().method() === 'GET') return fulfillTodoDetail(route, todos);
        if (route.request().method() !== 'PATCH') return route.fallback();
        const body = route.request().postDataJSON();
        patches.push(body);
        if (body && body.title === '會被拒絕') {
          return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '開始不可晚於期限' }) });
        }
        // 後端記住狀態，單筆查詢讀回來的就是改過的
        const stored = todos.find(item => item.id === Number(new URL(route.request().url()).pathname.split('/').pop()));
        if (stored && body.status) {
          stored.status = body.status;
          if (body.status === 'done') stored.completed_at = '2026-11-06 14:10:00+08:00';
        }
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
      });
      await context.route('**/api/todo-types', route => route.fulfill({ json: { ok: true, types } }));
      await context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: [] } }));

      await page.goto('http://telebrain.test/?view=overview');
      const legacy = page.locator('#overview-day-list .todo-row[data-id="8"] .todo-content');
      await legacy.waitFor();
      await legacy.click();
      const dialog = page.locator('#todo-editor-dialog');
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-editor-heading').textContent(), '編輯待辦');
      assert.equal(await page.locator('#todo-editor-source').count() === 0 || await page.locator('#todo-editor-source').isHidden(), true, 'empty source is omitted');
      assert.equal(patches.length, 0, 'opening the editor does not change status');
      assert.equal(await page.evaluate(() => document.getElementById('todo-editor-dialog').contains(document.activeElement)), true);
      await page.locator('#todo-editor-cancel').click();
      await dialog.waitFor({ state: 'hidden' });
      assert.equal(patches.length, 0, 'clean cancel sends nothing');

      const beforeStatus = patches.length;
      await page.locator('#overview-day-list .todo-row[data-id="8"] .todo-checkbox').click();
      await page.waitForFunction(() => document.querySelector('#todo-toast') && !document.querySelector('#todo-toast').hidden);
      assert.equal(await dialog.isVisible(), false, 'status control does not open the editor');
      assert.deepEqual(patches.at(-1), { status: 'done' });
      assert.equal(patches.length, beforeStatus + 1);

      await page.goto('http://telebrain.test/?view=calendar');
      await page.locator('#calendar-grid button[aria-label="2026-11-18"]').click();
      const titleBtn = page.locator('#calendar-day-detail .todo-row[data-id="7"] .todo-content');
      await titleBtn.click();
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-editor-source').textContent(), '收件匣建議 A-56');
      assert.equal(await page.locator('#todo-editor-status-line').isHidden(), true, 'an open todo has no status line');
      assert.equal(await page.locator('#todo-editor-status [data-status="open"]').getAttribute('aria-pressed'), 'true');
      await page.waitForFunction(() => [...document.querySelectorAll('#todo-editor-type option')].some(option => option.textContent === '工作'));
      const optionText = await page.locator('#todo-editor-type option').allTextContents();
      assert.deepEqual(optionText, ['無類型', '工作', '生活']);
      await page.locator('#todo-editor-title-input').fill('報價單（新版）');
      await page.locator('#todo-editor-type').selectOption('1');
      const beforeSave = patches.length;
      await page.locator('#todo-editor-save').click();
      await dialog.waitFor({ state: 'hidden' });
      assert.deepEqual(patches.slice(beforeSave), [{ title: '報價單（新版）', type_id: 1 }]);
      assert.equal(await page.evaluate(() => document.activeElement && document.activeElement.classList.contains('todo-content')), true);

      await titleBtn.click();
      await dialog.waitFor({ state: 'visible' });
      await page.locator('#todo-editor-due-date').evaluate(el => { el.value = ''; });
      await page.locator('#todo-editor-save').click();
      await dialog.waitFor({ state: 'hidden' });
      assert.deepEqual(patches.at(-1), { due_at: null });

      await titleBtn.click();
      await dialog.waitFor({ state: 'visible' });
      await page.locator('#todo-editor-title-input').fill('會被拒絕');
      await page.locator('#todo-editor-save').click();
      await page.locator('#todo-editor-error').waitFor({ state: 'visible' });
      assert.equal(await dialog.isVisible(), true);
      assert.equal(await page.locator('#todo-editor-error').textContent(), '開始不可晚於期限');
      assert.equal(await page.locator('#todo-editor-title-input').inputValue(), '會被拒絕');
      await page.locator('#todo-editor-title-input').fill('報價單');
      await page.locator('#todo-editor-cancel').click();
      await dialog.waitFor({ state: 'hidden' });

      await titleBtn.click();
      await dialog.waitFor({ state: 'visible' });
      await page.locator('#todo-editor-title-input').fill('改了又放棄');
      await page.keyboard.press('Escape');
      await page.locator('#settings-apply-title').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#settings-apply-title').textContent(), '放棄修改？');
      const beforeDiscard = patches.length;
      await page.locator('#confirm-settings-apply').click();
      await dialog.waitFor({ state: 'hidden' });
      assert.equal(patches.length, beforeDiscard, 'discard sends nothing');

      await titleBtn.click();
      await dialog.waitFor({ state: 'visible' });
      await page.locator('#todo-editor-title-input').fill('');
      await page.locator('#todo-editor-content').fill('有改內文');
      const beforeBlank = patches.length;
      await page.locator('#todo-editor-save').click();
      assert.equal(await dialog.isVisible(), true);
      assert.equal(await page.locator('#todo-editor-title-error').isVisible(), true);
      assert.equal(patches.length, beforeBlank);
      await page.locator('#todo-editor-title-input').fill('報價單');
      await page.locator('#todo-editor-content').fill('記得附上運費');
      await page.locator('#todo-editor-cancel').click();
      await dialog.waitFor({ state: 'hidden' });

      await titleBtn.click();
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-editor-start').inputValue(), '', 'a todo without a start shows an empty start field');
      await page.locator('#todo-editor-start').fill('2026-11-18T09:00');
      await page.locator('#todo-editor-start').fill('');
      const beforeClean = patches.length;
      await page.locator('#todo-editor-save').click();
      await dialog.waitFor({ state: 'hidden' });
      assert.equal(patches.length, beforeClean, 'no changes sends nothing');

      await page.locator('#calendar-day-detail .todo-row[data-id="7"] .status-cycle-btn').click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="7"] .status-cycle-btn').textContent.includes('◐'));
      assert.equal(await dialog.isVisible(), false, 'calendar status control does not open the editor');
      assert.deepEqual(patches.at(-1), { status: 'doing' });

      types = [];
      await page.reload();
      await page.locator('#calendar-grid button[aria-label="2026-11-18"]').click();
      await page.locator('#calendar-day-detail .todo-row[data-id="7"] .todo-content').click();
      await dialog.waitFor({ state: 'visible' });
      await page.locator('#todo-editor-type-link').waitFor({ state: 'visible' });
      assert.deepEqual(await page.locator('#todo-editor-type option').allTextContents(), ['無類型']);
      const typeLink = page.locator('#todo-editor-type-link');
      assert.equal(await typeLink.isVisible(), true);
      assert.match(await typeLink.getAttribute('href'), /view=settings/);
      assert.match(await typeLink.getAttribute('href'), /section=todo-types/);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('todo store keeps one complete record per id, lists by condition and reloads from the server', async () => {
      const full = (id, fields) => ({
        id, title: '標題 ' + id, content: '', status: 'open', due_at: null, due_date: null, due_time: null,
        start_at: null, start_date: null, start_time: null, type: null, completed_at: null, source_type: 'manual', source: null, params: null, ...fields,
      });
      const server = {
        1: full(1, { status: 'doing', due_at: '2026-11-06 10:00', due_date: '2026-11-06', due_time: '10:00', start_at: '2026-11-06 09:00', start_date: '2026-11-06', start_time: '09:00' }),
        2: full(2, { status: 'done', completed_at: '2026-11-06 09:30:00+08:00' }),
        3: full(3, { status: 'open', due_at: '2026-11-07', due_date: '2026-11-07' }),
      };
      const failing = new Set();
      const { context, page, errors } = await fixture(browser);
      await context.route(/\/api\/todos\/\d+$/, route => {
        const id = Number(new URL(route.request().url()).pathname.split('/').pop());
        if (failing.has(id)) return route.fulfill({ status: 500, json: { ok: false, error: '壞掉了' } });
        return server[id] ? route.fulfill({ json: { ok: true, todo: server[id] } }) : route.fulfill({ status: 404, json: { ok: false, error: '找不到待辦' } });
      });
      await page.evaluate(() => { planningToday = '2026-11-06'; });
      const read = fn => page.evaluate(fn);

      // 寫入後取得的欄位完整；日曆來的資料只覆蓋它有的欄位
      await page.evaluate(rows => {
        todoStoreReplaceListed([rows[1], rows[3]]);
        todoStoreFill({ id: 1, title: '月曆標題', due_time: '11:00' });
      }, [null, server[1], null, server[3]]);
      assert.deepEqual(await read(() => todoRecord(1)), { ...server[1], title: '月曆標題', due_time: '11:00' });
      assert.deepEqual(await read(() => todoStoreListed().map(todo => todo.id)), [1, 3]);
      assert.deepEqual(await read(() => todoStoreDueOn('2026-11-06').map(todo => todo.id)), [1]);
      assert.deepEqual(await read(() => todoStoreActive().map(todo => todo.id)), [1, 3]);

      // reload 更新欄位，回傳新記錄；先前拿到的記錄不變
      const before = await page.evaluate(() => { window.snapshot = todoRecord(1); return window.snapshot; });
      server[1] = { ...server[1], title: '伺服器標題', start_at: null, start_date: null, start_time: null };
      const reloaded = await page.evaluate(() => todoStoreReload(1));
      assert.deepEqual(reloaded, server[1]);
      assert.deepEqual(await read(() => todoRecord(1)), server[1]);
      assert.equal(await read(() => window.snapshot === todoRecord(1)), false);
      assert.deepEqual(await read(() => window.snapshot), before);

      // 讀到已完成的進已完成清單，完成日期與時間由 completed_at 換算；改回未完成就回到未完成清單
      await page.evaluate(() => { todoStoreReplaceCompleted([]); });
      await page.evaluate(() => todoStoreReload(2));
      assert.deepEqual(await read(() => todoStoreCompletedOn('2026-11-06').map(todo => [todo.id, todo.completed_time])), [[2, '09:30']]);
      assert.deepEqual(await read(() => todoStoreListed().map(todo => todo.id)), [1, 3]);
      server[2] = { ...server[2], status: 'open', completed_at: null };
      await page.evaluate(() => todoStoreReload(2));
      assert.deepEqual(await read(() => todoStoreCompletedOn('2026-11-06').map(todo => todo.id)), []);
      assert.deepEqual(await read(() => todoStoreActive().map(todo => todo.id)), [1, 3, 2]);
      assert.equal(await read(() => todoRecord(2).completed_date), undefined);

      // 讀取失敗丟出錯誤、記錄不變；404 移除這筆
      failing.add(3);
      const failure = await page.evaluate(() => todoStoreReload(3).then(() => '', error => error.message));
      assert.equal(failure, '壞掉了');
      assert.deepEqual(await read(() => todoRecord(3)), server[3]);
      delete server[3];
      failing.delete(3);
      assert.equal(await page.evaluate(() => todoStoreReload(3)), null);
      assert.equal(await read(() => todoRecord(3)), null);
      assert.deepEqual(await read(() => todoStoreListed().map(todo => todo.id)), [1, 2]);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Start appears when a todo becomes doing
    await check('overview shows the start the server filled in when a todo becomes doing', async () => {
      const { context, page, errors } = await fixture(browser);
      const server = await serveTodos(context, [{ id: 1, title: '寫報告', due_at: '2026-11-06', due_date: '2026-11-06' }]);
      await page.goto('http://telebrain.test/?view=overview');
      const row = page.locator('#overview-day-list .todo-row[data-id="1"]');
      await row.waitFor();
      assert.equal(await row.locator('.todo-start-label').count(), 0);
      const navigations = await page.evaluate(() => performance.getEntriesByType('navigation').length);

      await row.click({ button: 'right' });
      await page.locator('#todo-context-menu [data-status="doing"]').click();
      await row.locator('.todo-start-label').waitFor();

      assert.equal(await row.locator('.todo-start-label').textContent(), '11/6 14:05 開始');
      assert.equal(await page.evaluate(() => performance.getEntriesByType('navigation').length), navigations, 'the page was not reloaded');
      assert.deepEqual(server.log.slice(-2), ['PATCH 1 {"status":"doing"}', 'GET 1']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Reopened todo moves to the active list at once
    await check('overview moves a reopened todo from the completed area to the active list in one render', async () => {
      const { context, page, errors } = await fixture(browser);
      const server = await serveTodos(context, [{ id: 2, title: '已做完', status: 'done', due_at: '2026-11-06', due_date: '2026-11-06', completed_at: '2026-11-06 09:00:00+08:00' }]);
      await page.goto('http://telebrain.test/?view=overview');
      const completedRow = page.locator('#overview-completed-list .todo-row[data-id="2"]');
      await completedRow.waitFor();
      const listReads = server.log.filter(entry => entry === 'GET list').length;
      await page.evaluate(() => {
        window.__seen = [];
        const watch = () => window.__seen.push([
          !!document.querySelector('#overview-day-list .todo-row[data-id="2"]'),
          !!document.querySelector('#overview-completed-list .todo-row[data-id="2"]'),
        ]);
        new MutationObserver(watch).observe(document.getElementById('view-overview'), { childList: true, subtree: true });
      });

      await completedRow.click({ button: 'right' });
      await page.locator('#todo-context-menu [data-status="open"]').click();
      await page.locator('#overview-day-list .todo-row[data-id="2"]').waitFor();

      const seen = await page.evaluate(() => window.__seen);
      assert.equal(seen.length > 0, true);
      assert.equal(seen.some(([active, completed]) => !active && !completed), false, 'the todo was never missing from both lists: ' + JSON.stringify(seen));
      assert.deepEqual(seen.at(-1), [true, false]);
      assert.equal(server.log.filter(entry => entry === 'GET list').length, listReads, 'no list was read again');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Same todo matches across views
    await check('a todo renamed in the editor shows the new title in the overview and the calendar', async () => {
      const { context, page, errors } = await fixture(browser);
      const server = await serveTodos(context, [{ id: 3, title: '舊標題', due_at: '2026-11-06', due_date: '2026-11-06' }]);
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-day-list .todo-row[data-id="3"] .todo-content').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });
      await page.locator('#todo-editor-title-input').fill('新標題');
      await page.locator('#todo-editor-save').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });
      await page.waitForFunction(() => document.querySelector('#overview-day-list .todo-row[data-id="3"] .todo-content').textContent === '新標題');

      await page.locator('[data-tool="calendar"]').click();
      await page.locator('#calendar-grid button[aria-label="2026-11-06"]').click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="3"] .todo-content')?.textContent === '新標題');
      assert.equal(await page.locator('#calendar-grid .cal-bar[data-id="3"]').textContent(), '○ 新標題');
      assert.equal(await page.evaluate(() => todoRecord(3).title), '新標題');
      assert.equal(server.log.filter(entry => entry.startsWith('PATCH')).length, 1);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Edit a done todo from the context menu
    await check('todo editor shows the stored start of a done todo opened from the context menu', async () => {
      const stored = {
        id: 5, title: '寫報告', content: '內文', status: 'done', type: null, params: null,
        start_at: '2026-11-05 09:30', start_date: '2026-11-05', start_time: '09:30', due_at: '2026-11-06', due_date: '2026-11-06', due_time: null,
        source_type: 'manual', source: null, completed_at: '2026-11-06 09:00:00+08:00',
      };
      // 清單與月曆只帶部分欄位，標題也和單筆查詢的不同
      const listed = { id: 5, title: '清單上的標題', content: '', status: 'done', completed_date: '2026-11-06', completed_time: '09:00' };
      for (const [view, entry] of [['overview', 'menu'], ['overview', 'title'], ['calendar', 'menu']]) {
        const { context, page, errors } = await fixture(browser, { planning: true });
        const loads = [];
        await context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: [listed] } }));
        await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, skipped_schedules: 0, items: [{ kind: 'todo', id: 5, date: '2026-11-06', time: null, title: listed.title, status: 'done' }] } }));
        await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: [] } }));
        await context.route('**/api/todos/5', route => { loads.push(route.request().method()); return fulfillTodoDetail(route, [stored]); });
        await page.goto(`http://telebrain.test/?view=${view}`);
        let target;
        if (view === 'overview') {
          target = page.locator('#overview-completed-list .todo-row[data-id="5"]');
        } else {
          await page.locator('#calendar-grid button[aria-label="2026-11-06"]').click();
          target = page.locator('#calendar-grid .cal-bar[data-kind="todo"][data-id="5"]');
        }
        await target.waitFor();
        if (entry === 'title') {
          await target.locator('.todo-content').click();
        } else {
          await target.click({ button: 'right' });
          await page.locator('#todo-context-menu [data-action="edit"]').click();
        }
        await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });

        const shown = {};
        for (const field of ['title-input', 'content', 'start', 'due-date']) shown[field] = await page.locator('#todo-editor-' + field).inputValue();
        assert.deepEqual(shown, { 'title-input': '寫報告', content: '內文', start: '2026-11-05T09:30', 'due-date': '2026-11-06' }, `${view} ${entry}`);
        assert.equal(await page.locator('#todo-editor-source').textContent(), '控制台', `${view} ${entry}`);
        assert.equal(await page.locator('#todo-editor-status-line').textContent(), '✓ 11/6 09:00 完成・從開始到完成 23 小時 30 分', `${view} ${entry}`);
        assert.deepEqual(loads, ['GET'], `${view} ${entry}`);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });

    // spectra-scenario: daily-planning / Saving an unrelated field keeps the start
    await check('todo editor saving only the title sends only the title', async () => {
      const stored = { id: 7, title: '報價單', content: '內文', status: 'open', type: { id: 1, name: '工作' }, params: { a: 'b' }, start_at: '2026-11-05 09:30', start_date: '2026-11-05', start_time: '09:30', due_at: '2026-11-06', due_date: '2026-11-06' };
      const patches = [];
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todo-types', route => route.fulfill({ json: { ok: true, types: [{ id: 1, name: '工作' }] } }));
      await context.route('**/api/todos/7', route => {
        if (route.request().method() === 'GET') return fulfillTodoDetail(route, [stored]);
        patches.push(route.request().postDataJSON());
        return route.fulfill({ json: { ok: true } });
      });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-day-list .todo-row[data-id="7"] .todo-content').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });
      await page.waitForFunction(() => document.getElementById('todo-editor-type').value === '1');
      await page.locator('#todo-editor-title-input').fill('報價單（新版）');
      await page.locator('#todo-editor-save').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });

      assert.deepEqual(patches, [{ title: '報價單（新版）' }]);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Doing todo shows when it started
    // spectra-scenario: daily-planning / Done todo shows when it was completed
    // spectra-scenario: daily-planning / Change status in the editor
    // spectra-scenario: daily-planning / Unchanged due date keeps its time
    // spectra-scenario: daily-planning / Status line hides while another status is selected
    await check('todo editor status control and status line follow the stored status, and save sends only what changed', async () => {
      const todos = [
        {
          id: 20, title: '整理月報', content: '', status: 'doing', type: null, params: null,
          start_at: '2026-12-02 09:30', start_date: '2026-12-02', start_time: '09:30',
          due_at: '2026-12-05 18:00', due_date: '2026-12-05', due_time: '18:00', source_type: 'manual', source: null, completed_at: null,
        },
        {
          id: 21, title: '還投影機', content: '', status: 'open', type: null, params: null,
          start_at: null, start_date: null, start_time: null,
          due_at: '2026-12-05', due_date: '2026-12-05', due_time: null, source_type: 'manual', source: null, completed_at: null,
        },
      ];
      const patches = [];
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.clock.install({ time: new Date('2026-12-02T11:40:00+08:00') });
      await context.route('**/api/todos', route => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: { ok: true, today: '2026-12-05', timezone: 'Asia/Taipei', todos } });
      });
      await context.route('**/api/todos/*', route => {
        if (route.request().method() === 'GET') return fulfillTodoDetail(route, todos);
        const body = route.request().postDataJSON();
        patches.push(body);
        const stored = todos.find(item => item.id === Number(new URL(route.request().url()).pathname.split('/').pop()));
        if (body.status === 'doing' && !stored.start_at) {
          Object.assign(stored, { status: 'doing', start_at: '2026-12-02 11:41', start_date: '2026-12-02', start_time: '11:41' });
        }
        return route.fulfill({ json: { ok: true } });
      });
      await context.route('**/api/todo-types', route => route.fulfill({ json: { ok: true, types: [] } }));
      await page.goto('http://telebrain.test/?view=overview');
      const dialog = page.locator('#todo-editor-dialog');
      const statusLine = page.locator('#todo-editor-status-line');
      const pressed = status => page.locator(`#todo-editor-status [data-status="${status}"]`).getAttribute('aria-pressed');

      // 進行中：選中「進行中」，狀態行顯示開始時間與已進行時長，每分鐘更新
      await page.locator('#overview-day-list .todo-row[data-id="20"] .todo-content').click();
      await dialog.waitFor({ state: 'visible' });
      assert.deepEqual(await page.locator('#todo-editor-status button').allTextContents(), ['未開始', '進行中', '完成', '取消']);
      assert.equal(await pressed('doing'), 'true');
      assert.equal(await statusLine.textContent(), '◐ 12/2 09:30 開始・已進行 2 小時 10 分');
      assert.equal(await page.locator('#todo-editor-start').inputValue(), '2026-12-02T09:30');
      assert.equal(await page.locator('#todo-editor-due-date').inputValue(), '2026-12-05');
      assert.equal(await page.locator('.todo-editor-hint').textContent(), '改成「進行中」時，若沒填開始，會自動填入當下時間。');
      await page.clock.runFor(60000);
      assert.equal(await statusLine.textContent(), '◐ 12/2 09:30 開始・已進行 2 小時 11 分');

      // 選了和已存狀態不同的狀態時，狀態行隱藏
      await page.locator('#todo-editor-status [data-status="done"]').click();
      assert.equal(await pressed('done'), 'true');
      assert.equal(await statusLine.isHidden(), true);
      await page.locator('#todo-editor-status [data-status="doing"]').click();
      assert.equal(await statusLine.isVisible(), true);

      // 只改標題：不送狀態、開始、期限（期限保留 18:00）
      await page.locator('#todo-editor-title-input').fill('整理月報（新版）');
      await page.locator('#todo-editor-save').click();
      await dialog.waitFor({ state: 'hidden' });
      assert.deepEqual(patches, [{ title: '整理月報（新版）' }]);

      // 改狀態：只送 status；重開後顯示後端補上的開始
      await page.locator('#overview-day-list .todo-row[data-id="21"] .todo-content').click();
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await pressed('open'), 'true');
      assert.equal(await statusLine.isHidden(), true);
      assert.equal(await page.locator('#todo-editor-start').inputValue(), '');
      await page.locator('#todo-editor-status [data-status="doing"]').click();
      await page.locator('#todo-editor-save').click();
      await dialog.waitFor({ state: 'hidden' });
      assert.deepEqual(patches.at(-1), { status: 'doing' });
      await page.locator('#overview-day-list .todo-row[data-id="21"] .todo-content').click();
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await pressed('doing'), 'true');
      assert.equal(await page.locator('#todo-editor-start').inputValue(), '2026-12-02T11:41');
      assert.match(await statusLine.textContent(), /^◐ 12\/2 11:41 開始・已進行 /);
      await page.locator('#todo-editor-cancel').click();
      await dialog.waitFor({ state: 'hidden' });

      // 完成：狀態行顯示完成時間與開始到完成的時長；缺時間時省略時長或整行
      const lines = await page.evaluate(() => [
        todoStatusLine({ status: 'done', start_at: '2026-12-02 12:45', completed_at: '2026-12-02 14:05:00+08:00' }, 0),
        todoStatusLine({ status: 'done', start_at: null, completed_at: '2026-12-02 14:05:00+08:00' }, 0),
        todoStatusLine({ status: 'done', start_at: '2026-12-02 12:45', completed_at: null }, 0),
        todoStatusLine({ status: 'doing', start_at: null }, 0),
        todoStatusLine({ status: 'open', start_at: '2026-12-02 12:45' }, 0),
        todoStatusLine({ status: 'doing', start_at: '2026-12-02' }, Date.parse('2026-12-03T09:00:00+08:00')),
      ]);
      assert.deepEqual(lines, [
        { kind: 'done', text: '✓ 12/2 14:05 完成・從開始到完成 1 小時 20 分' },
        { kind: 'done', text: '✓ 12/2 14:05 完成' },
        null,
        null,
        null,
        { kind: 'doing', text: '◐ 12/2 00:00 開始・已進行 1 天 9 小時' },
      ]);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('todo editor stays closed and shows the reason when the todo cannot be loaded', async () => {
      for (const [view, errorId] of [['overview', 'overview-todos-error'], ['calendar', 'calendar-error']]) {
        let outcome = 'missing';
        const { context, page, errors } = await fixture(browser, { planning: true });
        await context.route('**/api/todos/7', route => {
          if (outcome === 'unreachable') return route.abort();
          if (outcome === 'missing') return route.fulfill({ status: 404, json: { ok: false, error: '找不到待辦' } });
          return fulfillTodoDetail(route, planningTodoRows());
        });
        await page.goto(`http://telebrain.test/?view=${view}`);
        if (view === 'calendar') await page.locator('#calendar-grid button[aria-label="2026-11-06"]').click();
        const title = page.locator(`#${view === 'overview' ? 'overview-day-list' : 'calendar-day-detail'} .todo-row[data-id="7"] .todo-content`);
        const dialog = page.locator('#todo-editor-dialog');
        const failure = page.locator('#' + errorId);

        await title.click();
        await failure.waitFor();
        assert.equal(await failure.textContent(), '無法開啟待辦：找不到待辦', view);
        assert.equal(await dialog.isVisible(), false, view);

        outcome = 'unreachable';
        await title.click();
        await page.waitForFunction(id => !document.getElementById(id).textContent.includes('找不到待辦'), errorId);
        assert.match(await failure.textContent(), /^無法開啟待辦：/, view);
        assert.equal(await dialog.isVisible(), false, view);

        outcome = 'found';
        await title.click();
        await dialog.waitFor({ state: 'visible' });
        assert.equal(await failure.evaluate(node => node.hidden), true, view);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });

    await check('todo editor opens once, for the latest choice, while the todo is still loading', async () => {
      const loads = [];
      const holds = {};
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route(/\/api\/todos\/\d+$/, async route => {
        const id = Number(new URL(route.request().url()).pathname.split('/').pop());
        loads.push(id);
        await new Promise(resolve => { holds[id] = resolve; });
        await fulfillTodoDetail(route, planningTodoRows());
      });
      await page.goto('http://telebrain.test/?view=overview');
      const title = id => page.locator(`#overview-day-list .todo-row[data-id="${id}"] .todo-content`);
      const dialog = page.locator('#todo-editor-dialog');
      const answer = async id => {
        const answered = page.waitForResponse(response => response.url().endsWith('/api/todos/' + id));
        holds[id]();
        await answered;
        await page.waitForTimeout(100);
      };

      await title(7).click();
      await title(7).click();
      await page.waitForTimeout(100);
      assert.deepEqual(loads, [7], 'a second click on the loading todo sends nothing');
      assert.equal(await dialog.isVisible(), false);

      await title(8).click();
      await page.waitForTimeout(100);
      await answer(8);
      await answer(7);
      assert.equal(await dialog.isVisible(), true);
      assert.match(await page.locator('#todo-editor-content').inputValue(), /^待辦 8：/, 'the late answer of the earlier choice is dropped');
      await page.locator('#todo-editor-cancel').click();
      await dialog.waitFor({ state: 'hidden' });

      await title(9).click();
      await page.waitForTimeout(100);
      await page.locator('[data-tool="calendar"]').click();
      await answer(9);
      assert.equal(await dialog.isVisible(), false, 'leaving the page drops the pending editor');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('todo editor dialog style matches settings row inputs, date time row wraps on 390px without overflow', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 1440, height: 900 });
      let releaseTypes;
      const typesHeld = new Promise(resolve => { releaseTypes = resolve; });
      await context.route('**/api/todo-types', async route => {
        await typesHeld;
        return route.fulfill({ json: { ok: true, types: [] } });
      });
      await page.goto('http://telebrain.test/?view=overview');
      const item = page.locator('#overview-day-list .todo-row[data-id="8"] .todo-content');
      await item.waitFor();
      await item.click();
      const dialog = page.locator('#todo-editor-dialog');
      await dialog.waitFor({ state: 'visible' });
      // 位置要在類型清單回來之後量：沒有類型時多出的設定連結會讓置中的視窗位移
      releaseTypes();
      await page.locator('#todo-editor-type-link').waitFor();

      const styleComparison = await page.evaluate(() => {
        const rowInput = document.querySelector('.row input:not([type=checkbox])');
        const expected = window.getComputedStyle(rowInput);
        const contentInput = document.querySelector('#todo-editor-content');
        const actual = window.getComputedStyle(contentInput);
        const titleInput = document.querySelector('#todo-editor-title-input');
        const focusedActual = window.getComputedStyle(titleInput);
        return {
          expectedBorderColor: expected.borderTopColor,
          actualBorderColor: actual.borderTopColor,
          focusedBorderColor: focusedActual.borderTopColor,
          expectedBg: expected.backgroundColor,
          actualBg: actual.backgroundColor,
          expectedRadius: expected.borderRadius,
          actualRadius: actual.borderRadius,
        };
      });

      assert.equal(styleComparison.actualBorderColor, styleComparison.expectedBorderColor, 'border-color matches settings row input');
      assert.equal(styleComparison.actualBg, styleComparison.expectedBg, 'background matches settings row input');
      assert.equal(styleComparison.actualRadius, styleComparison.expectedRadius, 'border-radius matches settings row input');

      const startBox = await page.locator('#todo-editor-start').boundingBox();
      const dueDateBox = await page.locator('#todo-editor-due-date').boundingBox();
      assert.ok(startBox && dueDateBox, 'start and due date exist');
      assert.equal(Math.round(startBox.y), Math.round(dueDateBox.y), 'start and due date are on the same row at 1440px');

      const screenshot1440 = path.join(output, 'todo-editor-1440.png');
      await page.screenshot({ path: screenshot1440 });
      console.log('SCREENSHOT_1440:', screenshot1440);

      await page.setViewportSize({ width: 390, height: 844 });
      await page.waitForTimeout(100);

      const startBoxMobile = await page.locator('#todo-editor-start').boundingBox();
      const dueDateBoxMobile = await page.locator('#todo-editor-due-date').boundingBox();
      assert.ok(dueDateBoxMobile.y > startBoxMobile.y, 'start and due date stack vertically at 390px');

      const dialogBoxMobile = await dialog.boundingBox();
      assert.ok(dialogBoxMobile.width <= 390, 'dialog does not exceed viewport width at 390px');
      const dialogScrollWidth = await dialog.evaluate(el => el.scrollWidth <= el.clientWidth + 1);
      assert.ok(dialogScrollWidth, 'dialog does not horizontally overflow at 390px');

      const screenshot390 = path.join(output, 'todo-editor-390.png');
      await page.screenshot({ path: screenshot390 });
      console.log('SCREENSHOT_390:', screenshot390);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('todo context menu covers status, types submenu, keyboard, cancel with undo, viewport positioning, and schedules exclusion', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      const patches = [];
      let types = [{ id: 1, name: '工作' }, { id: 2, name: '生活' }];
      await context.route('**/api/todo-types', route => route.fulfill({ json: { ok: true, types } }));
      await context.route('**/api/calendar**', route => route.fulfill({
        json: {
          ok: true,
          items: [{ kind: 'schedule', id: 10, date: '2026-11-06', title: '固定會議', time: '14:00' }],
          skipped_schedules: 0
        }
      }));
      await context.route('**/api/todos/*', async route => {
        if (route.request().method() === 'PATCH') {
          const body = route.request().postDataJSON();
          const url = route.request().url();
          patches.push({ url, body });
          return route.fulfill({ json: { ok: true } });
        }
        return route.fallback();
      });

      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=calendar');
      await page.locator('#calendar-grid button[aria-label="2026-11-06"]').click();

      const todo7Row = page.locator('#calendar-day-detail .todo-row[data-id="7"]');
      await todo7Row.waitFor();
      const menu = page.locator('#todo-context-menu');

      const scheduleRow = page.locator('#calendar-day-detail .schedule-row').first();
      await scheduleRow.waitFor();
      await scheduleRow.click({ button: 'right' });
      assert.equal(await menu.isVisible(), false, 'schedule item does not open context menu');

      await todo7Row.click({ button: 'right' });
      await menu.waitFor({ state: 'visible', timeout: 5000 });
      assert.equal(await menu.getAttribute('role'), 'menu');

      const openRadio = menu.locator('[role="menuitemradio"][data-status="open"]');
      assert.equal(await openRadio.getAttribute('aria-checked'), 'true');
      const doingRadio = menu.locator('[role="menuitemradio"][data-status="doing"]');
      assert.equal(await doingRadio.getAttribute('aria-checked'), 'false');

      await doingRadio.click();
      await menu.waitFor({ state: 'hidden' });
      assert.equal(patches.length, 1);
      assert.deepEqual(patches[0].body, { status: 'doing' });

      await todo7Row.click({ button: 'right' });
      await menu.waitFor({ state: 'visible' });
      const typeMenuBtn = menu.locator('[data-action="type-menu"]');
      await typeMenuBtn.click();
      const submenu = page.locator('#todo-context-type-submenu');
      await submenu.waitFor({ state: 'visible' });
      assert.equal(await submenu.getAttribute('role'), 'menu');

      const workTypeBtn = submenu.locator('[role="menuitemradio"]:has-text("工作")');
      await workTypeBtn.click();
      await menu.waitFor({ state: 'hidden' });
      assert.equal(patches.length, 2);
      assert.deepEqual(patches[1].body, { type_id: 1 });

      const titleBtn = todo7Row.locator('.todo-content');
      await titleBtn.focus();
      await page.keyboard.press('Shift+F10');
      await menu.waitFor({ state: 'visible' });
      const firstItemFocused = await page.evaluate(() => {
        const first = document.querySelector('#todo-context-menu [role^="menuitem"]');
        return document.activeElement === first;
      });
      assert.ok(firstItemFocused, 'first menu item is focused on keyboard open');
      await page.keyboard.press('Escape');
      await menu.waitFor({ state: 'hidden' });
      const titleRefocused = await page.evaluate(() => {
        const title = document.querySelector('#calendar-day-detail .todo-row[data-id="7"] .todo-content');
        return document.activeElement === title;
      });
      assert.ok(titleRefocused, 'focus returns to todo title on Escape');

      await todo7Row.click({ button: 'right' });
      await menu.waitFor({ state: 'visible' });
      const cancelItem = menu.locator('[data-action="cancel"]');
      await cancelItem.click();
      await menu.waitFor({ state: 'hidden' });
      assert.equal(patches.length, 3);
      assert.deepEqual(patches[2].body, { status: 'cancelled' });
      const toast = page.locator('#todo-toast');
      await toast.waitFor({ state: 'visible' });
      assert.match(await toast.textContent(), /已取消/);

      await page.evaluate(() => {
        const row = document.querySelector('#calendar-day-detail .todo-row[data-id="8"]') || document.querySelector('.todo-row');
        const ev = new MouseEvent('contextmenu', {
          bubbles: true, cancelable: true, clientX: 1420, clientY: 880
        });
        row.dispatchEvent(ev);
      });
      await menu.waitFor({ state: 'visible' });
      const menuBox = await menu.boundingBox();
      assert.ok(menuBox.x + menuBox.width <= 1440, 'menu right edge is inside viewport');
      assert.ok(menuBox.y + menuBox.height <= 900, 'menu bottom edge is inside viewport');
      assert.ok(menuBox.x >= 0 && menuBox.y >= 0, 'menu top-left is inside viewport');

      await page.keyboard.press('Escape');
      await menu.waitFor({ state: 'hidden' });

      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Type change response re-renders the list
    await check('todo focus stays on the title when the type change answer re-renders the list', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      let release;
      const held = new Promise(resolve => { release = resolve; });
      await context.route('**/api/todo-types', route => route.fulfill({ json: { ok: true, types: [{ id: 1, name: '工作' }] } }));
      await context.route('**/api/todos/*', async route => {
        if (route.request().method() !== 'PATCH') return route.fallback();
        await held;
        return route.fulfill({ json: { ok: true } });
      });
      await page.goto('http://telebrain.test/?view=calendar');
      await page.locator('#calendar-grid button[aria-label="2026-11-06"]').click();
      const row = page.locator('#calendar-day-detail .todo-row[data-id="7"]');
      await row.click({ button: 'right' });
      const menu = page.locator('#todo-context-menu');
      await menu.locator('[data-action="type-menu"]').click();
      await page.locator('#todo-context-type-submenu [role="menuitemradio"]:has-text("工作")').click();
      await menu.waitFor({ state: 'hidden' });
      await rerender(page, row.locator('.todo-content'), release);
      assert.deepEqual(await focusedPlace(page), ['calendar-day-detail', '7', 'todo-content']);
      await page.keyboard.press('Shift+F10');
      await menu.waitFor({ state: 'visible', timeout: 5000 });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('todo focus stays on the same row control across a live re-render', async () => {
      for (const [view, list, id, control] of [
        ['calendar', 'calendar-day-detail', '7', 'status-cycle-btn'],
        ['calendar', 'calendar-day-detail', '8', 'todo-cancel-btn'],
        ['calendar', 'calendar-undated', '24', 'todo-content'],
        ['overview', 'overview-day-list', '7', 'todo-checkbox'],
        ['overview', 'overview-day-list', '8', 'todo-cancel-btn'],
        ['overview', 'overview-undated-list', '24', 'todo-content'],
      ]) {
        const { context, page, errors } = await fixture(browser, { planning: true });
        await page.goto(`http://telebrain.test/?view=${view}`);
        if (view === 'calendar') await page.locator('#calendar-grid button[aria-label="2026-11-06"]').click();
        await rerender(page, page.locator(`#${list} .todo-row[data-id="${id}"] .${control}`), () => page.evaluate(() => window.__emitLiveEvent('todos')));
        assert.deepEqual(await focusedPlace(page), [list, id, control], `${view} ${list} ${control}`);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });

    // spectra-scenario: daily-planning / Focused todo disappears
    await check('todo focus moves to the list when a re-render removes the focused todo', async () => {
      for (const [view, list, id] of [['calendar', 'calendar-day-detail', 7], ['calendar', 'calendar-undated', 24], ['overview', 'overview-day-list', 7], ['overview', 'overview-undated-list', 24]]) {
        const { context, page, errors } = await fixture(browser, { planning: true });
        await page.goto(`http://telebrain.test/?view=${view}`);
        if (view === 'calendar') await page.locator('#calendar-grid button[aria-label="2026-11-06"]').click();
        const todo = (number, due) => ({ id: number, title: '', content: '待辦 ' + number, status: 'open', due_date: due });
        await rerender(page, page.locator(`#${list} .todo-row[data-id="${id}"] .todo-content`), async () => {
          await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: [todo(1, '2026-11-06'), todo(2, null)] } }));
          await page.evaluate(() => window.__emitLiveEvent('todos'));
        });
        assert.deepEqual(await focusedPlace(page), [list], `${view} ${list}`);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });

    await check('todo focus follows a todo to another list, or goes to a visible list when its column closes', async () => {
      const todos = [
        { id: 201, content: '逾期待辦', status: 'open', due_date: '2026-11-05' },
        { id: 203, content: '今日待辦', status: 'open', due_date: '2026-11-06' },
      ];
      for (const [list, id, expanded, want] of [
        ['overview-overdue-list', '201', false, ['overview-day-list']],
        ['overview-day-list', '203', true, ['overview-completed-list', '203', 'todo-checkbox']],
      ]) {
        const { context, page, errors } = await fixture(browser, { planning: true });
        await serveTodos(context, todos.map(todo => ({ ...todo, title: '', due_at: todo.due_date })), { lists: false });
        await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos } }));
        await context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: expanded ? [{ id: 900, content: '做完的', status: 'done', completed_date: '2026-11-06' }] : [] } }));
        await page.goto('http://telebrain.test/?view=overview');
        if (!expanded) await page.evaluate(() => { overviewCompletedExpanded = false; });
        await rerender(page, page.locator(`#${list} .todo-row[data-id="${id}"] .todo-checkbox`), () => page.keyboard.press('Space'));
        assert.deepEqual(await focusedPlace(page), want, list);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });

    await check('todo context menu status items show checkmark on the right via after pseudo-element with text on the left', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');
      const row = page.locator('#overview-day-list .todo-row[data-id="7"]');
      await row.waitFor({ state: 'visible' });
      await row.click({ button: 'right' });
      const menu = page.locator('#todo-context-menu');
      await menu.waitFor({ state: 'visible' });

      const checkedItem = menu.locator('[data-action="status"][role="menuitemradio"][aria-checked="true"]');
      await checkedItem.waitFor({ state: 'visible' });

      const details = await checkedItem.evaluate(el => {
        const itemRect = el.getBoundingClientRect();
        const afterStyle = window.getComputedStyle(el, '::after');
        const beforeStyle = window.getComputedStyle(el, '::before');
        const range = document.createRange();
        range.selectNodeContents(el.firstChild);
        const textRect = range.getBoundingClientRect();
        return {
          afterContent: afterStyle.content,
          beforeContent: beforeStyle.content,
          itemLeft: itemRect.left,
          itemRight: itemRect.right,
          itemWidth: itemRect.width,
          textLeft: textRect.left,
          textRight: textRect.right,
          marginLeft: afterStyle.marginLeft,
        };
      });

      // 1. ::after 內容為 ✓
      assert.match(details.afterContent, /✓/, '::after content contains checkmark');
      // 2. 原本左側 ::before 打勾已移除 (content 為 none 或不含 ✓)
      assert.doesNotMatch(details.beforeContent, /✓/, '::before does not contain checkmark');
      // 3. 文字在左：文字左緣靠近選單項目左緣 (留有 padding 16px 左右)
      assert.ok(details.textLeft >= details.itemLeft, 'text starts after item left');
      assert.ok(details.textLeft < details.itemLeft + 24, 'text is on the left side of item');
      // 4. 文字結束於右緣之前（不是被推到右側）
      assert.ok(details.textRight < details.itemRight - 20, 'text ends well before item right edge');
      // 5. margin-left: auto 把 ::after 推到右側
      assert.ok(details.marginLeft === 'auto' || parseFloat(details.marginLeft) > 0, '::after margin-left is auto or pushes to right');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('page actions do not show add todo control and quick add defaults to selected date', async () => {
      const { context, page, calls } = await fixture(browser, { planning: true });
      for (const tool of ['overview', 'calendar']) {
        await page.goto(`http://telebrain.test/?view=${tool}`);
        assert.equal(await page.locator('#add-todo-action').count(), 0, 'add-todo-action is not in document');
        assert.equal(await page.locator(`#${tool}-add-todo`).count(), 0, `${tool}-add-todo form is not in document`);
        assert(!await page.locator('#page-actions').isVisible(), 'page actions hidden on overview and calendar');

        const testDate = tool === 'overview' ? '2026-11-04' : '2026-11-10';
        const dateRoot = tool === 'overview' ? '#overview-week-days' : '#calendar-grid';
        await page.locator(`${dateRoot} [aria-label="${testDate}"]`).click();
        await page.locator('#quick-add-btn').click();
        assert(await page.locator('#quick-add-card').isVisible());
        assert.equal(await page.locator('#qa-due').inputValue(), testDate);
        await page.locator('#qa-cancel').click();
      }
      assert.equal(await page.locator('#calendar-undated-group').evaluate(e => e.open), true);
      assert.match(await page.locator('#calendar-undated-group summary').textContent(), /1/);
      await context.close();
    });

    await check('planning submits the selected date and keeps keyboard access to undated items', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 390, height: 844 });
      for (const tool of ['overview', 'calendar']) {
        await page.goto(`http://telebrain.test/?view=${tool}`);
        const testDate = tool === 'overview' ? '2026-11-04' : '2026-11-10';
        const gridSel = tool === 'overview' ? '#overview-week-days' : '#calendar-grid';
        await page.locator(`${gridSel} [aria-label="${testDate}"]`).click();
        await page.locator('#quick-add-btn').click();
        await page.locator('#qa-title').fill('新增日期測試');
        await page.locator('#qa-submit').click();
        await page.waitForFunction(() => !document.getElementById('quick-add-card') || document.getElementById('quick-add-card').hidden);
        assert.deepEqual(calls.at(-1).body, { title: '新增日期測試', content: '', status: 'open', due_at: testDate });
      }
      const undated = page.locator('#calendar-undated-group summary');
      await undated.focus();
      await page.keyboard.press('Enter');
      assert(await page.locator('#calendar-undated .todo-row').isHidden());
      await page.keyboard.press('Enter');
      assert(await page.locator('#calendar-undated .todo-row').isVisible());
      await page.locator('#calendar-undated-group').scrollIntoViewIfNeeded();
      assert(await page.locator('#calendar-undated .todo-row').evaluate(e => e.getBoundingClientRect().bottom <= innerHeight + 1), 'undated item must fit after scrolling: ' + JSON.stringify(await page.locator('#calendar-undated .todo-row').boundingBox()));
      await page.screenshot({ path: path.join(output, 'planning-calendar-mobile-details.png') });
      assert.deepEqual(errors, []);
      await context.close();
    });

    // 快速新增表單：開在 overview，記下 POST /api/todos 的內容
    const openQuickForm = async (answer = { status: 201, json: { ok: true, id: 301 } }) => {
      const opened = await fixture(browser, { planning: true });
      const posts = [];
      await opened.context.route('**/api/todos', route => {
        if (route.request().method() !== 'POST') return route.fallback();
        posts.push(route.request().postDataJSON());
        return route.fulfill(answer);
      });
      await opened.context.route('**/api/todo-types', route => route.fulfill({ json: { ok: true, types: [{ id: 1, name: '工作', connector_id: 5 }, { id: 2, name: '雜事', connector_id: null }] } }));
      await opened.context.route('**/api/todo-connectors', route => route.fulfill({ json: { ok: true, connectors: [{ id: 5, name: 'Notion', enabled: true, params: [{ key: 'project', label: '專案', required: false }] }] } }));
      await opened.page.goto('http://telebrain.test/?view=overview');
      await opened.page.locator('#overview-inline-add').waitFor();
      await opened.page.locator('#quick-add-btn').click();
      await opened.page.locator('#qa-type option[value="1"]').waitFor({ state: 'attached' });
      return { ...opened, posts };
    };

    // spectra-scenario: daily-planning / Form submits all fields
    await check('quick add form: layout, defaults and every field is posted', async () => {
      const { context, page, posts, errors } = await openQuickForm();
      // the card closes before the new todo is read back and the toast shows after that: a late answer keeps them apart
      await context.route('**/api/todos/301', async route => {
        await new Promise(resolve => setTimeout(resolve, 500));
        await route.fallback();
      });
      assert.deepEqual(await page.locator('#quick-add-card input, #quick-add-card select, #quick-add-card textarea, #qa-status button').evaluateAll(nodes => nodes.map(node => node.id || node.textContent)),
        ['qa-title', '未開始', '進行中', 'qa-type', 'qa-start', 'qa-due', 'qa-content']);
      assert.equal(await page.locator('#qa-title').evaluate(node => node === document.activeElement), true);
      assert.deepEqual(await page.locator('#qa-type option').allTextContents(), ['一般', '工作', '雜事']);
      assert.deepEqual([await page.locator('#qa-status [aria-pressed="true"]').textContent(), await page.locator('#qa-type').inputValue(), await page.locator('#qa-start').inputValue(), await page.locator('#qa-due').inputValue(), await page.locator('#qa-content').getAttribute('rows')],
        ['未開始', '', '', '2026-11-06', '10']);
      assert.equal(await page.locator('#qa-submit').isDisabled(), true, 'no title, no submit');

      await page.locator('#qa-title').fill('報價單');
      await page.locator('#qa-status [data-status="doing"]').click();
      await page.locator('#qa-type').selectOption('2');
      await page.locator('#qa-start').fill('2026-11-05T09:30');
      await page.locator('#qa-content').fill('記得附上運費');
      await page.locator('#qa-content').press('Control+Enter');
      await page.waitForFunction(() => document.getElementById('quick-add-card').hidden);
      assert.deepEqual(posts, [{ title: '報價單', content: '記得附上運費', status: 'doing', type_id: 2, start_at: '2026-11-05 09:30', due_at: '2026-11-06' }]);
      await page.waitForFunction(() => document.getElementById('todo-toast-text').textContent !== '');
      assert.equal(await page.locator('#todo-toast-text').textContent(), '已新增「報價單」');
      assert.equal(await page.locator('#todo-editor-overlay').isVisible(), false, 'a type without params opens no editor');

      await page.locator('#quick-add-btn').click();
      assert.deepEqual([await page.locator('#qa-title').inputValue(), await page.locator('#qa-content').inputValue(), await page.locator('#qa-start').inputValue(), await page.locator('#qa-status [aria-pressed="true"]').textContent(), await page.locator('#qa-type').inputValue()],
        ['', '', '', '未開始', ''], 'a posted draft is cleared');
      await page.locator('#qa-title').fill('沒有期限');
      await page.locator('#qa-due').fill('');
      await page.locator('#qa-title').press('Meta+Enter');
      await page.waitForFunction(() => document.getElementById('quick-add-card').hidden);
      assert.deepEqual(posts.at(-1), { title: '沒有期限', content: '', status: 'open' });
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: daily-planning / Enter does not submit
    await check('quick add form: Enter does not submit and Escape keeps the draft', async () => {
      const { context, page, posts } = await openQuickForm();
      await page.locator('#qa-title').fill('買貓砂');
      await page.locator('#qa-title').press('Enter');
      await page.locator('#qa-content').click();
      await page.keyboard.type('第一行');
      await page.keyboard.press('Enter');
      await page.keyboard.type('第二行');
      await page.locator('#qa-due').fill('2026-11-09');
      await page.locator('#qa-status [data-status="doing"]').click();
      await page.waitForTimeout(100);
      assert.equal(posts.length, 0);
      assert.equal(await page.locator('#qa-content').inputValue(), '第一行\n第二行');

      await page.locator('#qa-title').press('Escape');
      assert.equal(await page.locator('#quick-add-card').isVisible(), false);
      await page.locator('#quick-add-btn').click();
      assert.deepEqual([await page.locator('#qa-title').inputValue(), await page.locator('#qa-content').inputValue(), await page.locator('#qa-due').inputValue(), await page.locator('#qa-status [aria-pressed="true"]').textContent()],
        ['買貓砂', '第一行\n第二行', '2026-11-09', '進行中']);
      await context.close();
    });

    // spectra-scenario: daily-planning / Failure keeps the draft
    await check('quick add form: a refused todo keeps the card and shows the error', async () => {
      const { context, page } = await openQuickForm({ status: 400, json: { ok: false, error: '新增待辦失敗測試' } });
      await page.locator('#qa-title').fill('這筆會失敗');
      await page.locator('#qa-content').fill('內文');
      await page.locator('#qa-submit').click();
      await page.locator('#qa-error').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#qa-error').textContent(), '新增待辦失敗測試');
      assert.equal(await page.locator('#quick-add-card').isVisible(), true);
      assert.deepEqual([await page.locator('#qa-title').inputValue(), await page.locator('#qa-content').inputValue()], ['這筆會失敗', '內文']);
      await context.close();
    });

    // spectra-scenario: daily-planning / Type with params opens the editor
    await check('quick add form: a type with params opens the editor of the new todo', async () => {
      const { context, page } = await openQuickForm();
      await context.route('**/api/todos/301', route => route.fulfill({ json: { ok: true, todo: { id: 301, title: '要填參數', content: '', status: 'open', type: { id: 1, name: '工作' } } } }));
      await page.locator('#qa-title').fill('要填參數');
      await page.locator('#qa-type').selectOption('1');
      await page.locator('#qa-submit').click();
      await page.locator('#todo-editor-overlay').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-editor-title-input').inputValue(), '要填參數');
      await context.close();
    });

    await check('undoable todo actions show toast for 6 seconds, restore doing on undo, and report failure', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true });
      await serveTodos(context, [
        { id: 101, title: '', content: '進行中任務', status: 'doing', due_at: '2026-11-06', due_date: '2026-11-06' },
        { id: 102, title: '', content: '第二筆待辦', due_at: '2026-11-06', due_date: '2026-11-06' },
      ], { lists: false, startAt: null, calls });
      await context.route('**/api/todos', async route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 101, content: '進行中任務', status: 'doing', due_at: '2026-11-06', due_date: '2026-11-06' },
                { id: 102, content: '第二筆待辦', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' }
              ]
            })
          });
        }
        calls.push({ path: '/api/todos', method: route.request().method(), body: route.request().postDataJSON() });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true,"id":301}' });
      });

      await page.goto('http://telebrain.test/?view=overview');
      const toast = page.locator('#todo-toast');
      const toastText = page.locator('#todo-toast-text');
      const undoBtn = page.locator('#todo-toast-undo');

      assert(!await toast.isVisible(), 'toast initially hidden');

      const completeBtn = page.locator('#view-overview .todo-row[data-id="101"] input[type="checkbox"]');
      await completeBtn.click();
      await toast.waitFor({ state: 'visible' });

      assert(await toast.isVisible(), 'toast appears after completing');
      assert.equal(await toastText.textContent(), '已完成「進行中任務」');
      assert(await undoBtn.isVisible(), 'undo button is visible');

      await undoBtn.click();
      await toast.waitFor({ state: 'hidden' });
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos/101',
        method: 'PATCH',
        body: { status: 'doing' }
      });
      assert(!await toast.isVisible(), 'toast closes after successful undo');

      await completeBtn.click();
      await toast.waitFor({ state: 'visible' });
      assert(await toast.isVisible());

      await context.route('**/api/todos/101', route => {
        return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"伺服器錯誤"}' });
      });

      await undoBtn.click();
      await page.waitForFunction(() => document.getElementById('todo-toast').classList.contains('is-error'));
      assert(await toast.isVisible(), 'toast remains visible on undo error');
      assert(await toast.evaluate(e => e.classList.contains('is-error') || e.textContent.includes('伺服器錯誤')), 'shows error on failure');

      await context.unroute('**/api/todos/101');
      const cancelRowBtn = page.locator('#view-overview .todo-row[data-id="102"]').getByRole('button', { name: '取消', exact: true });
      await page.clock.install();
      await page.clock.pauseAt(new Date());
      await cancelRowBtn.click();
      await toast.waitFor({ state: 'visible' });
      await page.waitForFunction(() => document.getElementById('todo-toast-text').textContent === '已取消「第二筆待辦」');
      assert(await toast.isVisible(), 'toast shows on cancel');
      await page.clock.runFor(5000);
      assert(await toast.isVisible(), 'toast remains visible at ~5s');
      await page.clock.runFor(2000);
      assert(!await toast.isVisible(), 'toast auto-hides after ~6s');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview todo row at 390 width keeps checkbox and title on the same line with checkbox on left', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 201, content: '逾期待辦任務測試標題', status: 'open', due_at: '2026-11-05', due_date: '2026-11-05' },
                { id: 202, content: '今天待辦任務測試標題', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' }
              ]
            })
          });
        }
        return route.continue();
      });
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto('http://telebrain.test/?view=overview');

      const row = page.locator('#overview-col-day .todo-row[data-id="202"]');
      await row.waitFor({ state: 'visible' });
      const cb = row.locator('.todo-checkbox');
      const title = row.locator('.todo-content');

      const cbBox = await cb.boundingBox();
      const titleBox = await title.boundingBox();
      assert(cbBox && titleBox, 'checkbox and title bounding boxes must exist');
      assert(cbBox.x < titleBox.x, `checkbox (x=${cbBox.x}) must be to the left of title (x=${titleBox.x})`);
      assert(Math.abs(cbBox.y - titleBox.y) < 12, `checkbox (y=${cbBox.y}) and title (y=${titleBox.y}) top must be close (diff=${Math.abs(cbBox.y - titleBox.y)})`);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('cancel button transition is disabled under prefers-reduced-motion: reduce', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.emulateMedia({ reducedMotion: 'reduce' });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-col-day .todo-row').first().waitFor({ state: 'visible' });
      const cancelBtn = page.locator('.todo-cancel-btn').first();
      const duration = await cancelBtn.evaluate(el => window.getComputedStyle(el).transitionDuration);
      assert(duration === '0s', `cancel button transition duration should be 0s with reduced motion, got ${duration}`);
      assert.deepEqual(errors, []);
      await context.close();
    });

    for (const [view, title] of [['overview', '總覽'], ['calendar', '行事曆']]) {
      await check(`${view} page h1 is visually hidden and page-description is absent`, async () => {
        for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
          const { context, page, errors } = await fixture(browser, { planning: true });
          await page.setViewportSize(viewport);
          await page.goto(`http://telebrain.test/?view=${view}`);
          await page.locator(`#view-${view}`).waitFor({ state: 'visible' });
          const h1 = page.locator(`#view-${view} > h1`);
          assert.equal(await h1.count(), 1, 'h1 stays in the document');
          assert.equal((await h1.textContent()).trim(), title);
          assert(await h1.evaluate(el => el.classList.contains('visually-hidden')), 'h1 has visually-hidden class');
          const box = await h1.evaluate(el => { const r = el.getBoundingClientRect(); return { w: r.width, h: r.height }; });
          assert(box.w <= 1 && box.h <= 1, `h1 box must be at most 1px, got ${box.w}x${box.h}`);
          assert.equal(await page.locator(`#view-${view} .page-description`).count(), 0, 'page-description must be absent');
          const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
          assert(overflow <= 0, `no horizontal overflow at ${viewport.width}px, got ${overflow}`);
          assert.deepEqual(errors, []);
          await context.close();
        }
      });
    }

    await check('overview heading and day column title put the weekday first for today and other days', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-week-days button.week-day').first().waitFor({ state: 'visible' });
      const dayLabel = () => page.locator('#overview-day-title').evaluate(el => el.firstChild.textContent);
      assert.equal(await page.locator('#overview-heading').textContent(), '週五，11 月 6 日');
      assert.equal(await dayLabel(), '今天');
      await page.locator('#overview-week-days [aria-label="2026-11-07"]').click();
      assert.equal(await page.locator('#overview-heading').textContent(), '週六，11 月 7 日');
      assert.equal(await dayLabel(), '週六 11/7');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('calendar toolbar buttons sit left next to the month label', async () => {
      for (const width of [1440, 390]) {
        const { context, page, errors } = await fixture(browser, { planning: true });
        await page.setViewportSize({ width, height: 900 });
        await page.goto('http://telebrain.test/?view=calendar');
        await page.locator('#calendar-prev').waitFor({ state: 'visible' });
        const box = id => page.locator(id).evaluate(el => { const r = el.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top }; });
        const label = await page.locator('#calendar-month-label').evaluate(el => { const range = document.createRange(); range.selectNodeContents(el); return { right: range.getBoundingClientRect().right }; });
        const prev = await box('#calendar-prev');
        const today = await box('#calendar-today');
        const next = await box('#calendar-next');
        assert(prev.left >= label.right && prev.left - label.right <= 24, `prev button sits right after the month label at ${width}px, gap ${prev.left - label.right}`);
        assert(prev.right <= today.left && today.right <= next.left, 'buttons keep prev, today, next order');
        assert(width > 640 ? next.right < width / 2 : next.right <= width, `buttons stay left at ${width}px, next.right ${next.right}`);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });

    await check('calendar legend sits above the month grid and aligns right', async () => {
      for (const width of [1440, 390]) {
        const { context, page, errors } = await fixture(browser, { planning: true });
        await page.setViewportSize({ width, height: 900 });
        await page.goto('http://telebrain.test/?view=calendar');
        await page.locator('#calendar-legend').waitFor({ state: 'visible' });
        const geo = await page.evaluate(() => {
          const rect = id => { const r = document.getElementById(id).getBoundingClientRect(); return { top: r.top, bottom: r.bottom, left: r.left, right: r.right }; };
          const items = [...document.querySelectorAll('#calendar-legend .legend-item')].map(e => e.getBoundingClientRect().right);
          return { legend: rect('calendar-legend'), grid: rect('calendar-grid'), toolbar: document.querySelector('.planning-calendar .cal-toolbar').getBoundingClientRect().bottom, lastRight: Math.max(...items) };
        });
        assert(geo.legend.bottom <= geo.grid.top, `legend sits above the grid at ${width}px`);
        assert(geo.legend.top >= geo.toolbar, `legend sits below the toolbar at ${width}px`);
        assert(geo.legend.right - geo.lastRight <= 1, `legend items end at the right edge at ${width}px, gap ${geo.legend.right - geo.lastRight}`);
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `no horizontal overflow at ${width}px`);
        assert.deepEqual(errors, []);
        await context.close();
      }
    });

    await check('overview undated column shows undated with arrow and count, and undatedPeek when collapsed', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 201, content: '未排待辦一', status: 'open', due_at: null, due_date: null },
                { id: 202, content: '未排待辦二', status: 'open', due_at: null, due_date: null },
                { id: 203, content: '未排待辦三', status: 'open', due_at: null, due_date: null },
                { id: 204, content: '未排待辦四', status: 'open', due_at: null, due_date: null }
              ]
            })
          });
        }
        return route.continue();
      });
      await page.goto('http://telebrain.test/?view=overview');
      const toggle = page.locator('#overview-undated-toggle');
      await toggle.waitFor({ state: 'visible' });
      await toggle.click();
      const toggleText = await toggle.textContent();
      assert(!toggleText.includes('·'), `toggle should not format as '0 · ▸', got ${toggleText}`);
      assert.match(toggleText, /未排日期/);
      assert.equal(await page.locator('#overview-undated-arrow use').getAttribute('href'), '#i-chevron-right');
      const count = page.locator('#overview-undated-count');
      assert.equal((await count.textContent()).trim(), '4');

      const peek = page.locator('#overview-undated-preview');
      assert(await peek.isVisible(), 'undatedPeek must be visible when collapsed');
      assert.equal(await peek.textContent(), '未排待辦一、未排待辦二、未排待辦三…');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview and calendar have scroll padding at 390 width so content scrolls clear of quick add button', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 390, height: 844 });
      for (const view of ['overview', 'calendar']) {
        await page.goto(`http://telebrain.test/?view=${view}`);
        const container = page.locator(`#view-${view}`);
        await container.waitFor({ state: 'visible' });
        const paddingBottom = await container.evaluate(el => parseInt(window.getComputedStyle(el).paddingBottom, 10));
        assert(paddingBottom >= 80, `view-${view} padding-bottom at 390px should be >= 80px, got ${paddingBottom}px`);
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('calendar grid last week fits within 1440x900 viewport without cut off', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=calendar');
      await page.locator('#calendar-grid .cal-cell').first().waitFor({ state: 'visible' });

      const lastCell = page.locator('#calendar-grid .cal-cell').last();
      const lastCellBox = await lastCell.boundingBox();
      assert(lastCellBox, 'last calendar cell bounding box must exist');
      const cellBottom = lastCellBox.y + lastCellBox.height;
      assert(cellBottom <= 900, `calendar last week cell bottom (${cellBottom}) must be inside 1440x900 viewport (<= 900)`);

      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / First load shows Chat section
    // spectra-scenario: settings-web-ui / Old whitelist link opens the inbox
    await check('shell restores URL sections, legacy views and first-run routing', async () => {
      const { context, page, errors } = await fixture(browser, contextServer().options);
      const rows = [
        ['/', 'overview', null], ['/settings', 'settings', 'chat'],
        ['/?view=status', 'overview', null], ['/?view=logs', 'settings', 'logs'],
        ['/?view=memory', 'data', 'memories'], ['/?view=project', 'data', 'project-1'],
        ['/?view=session', 'data', 'sessions'], ['/?view=template', 'schedule', null],
        ['/?view=data', 'data', 'memories'],
        ['/?view=data&section=memory', 'data', 'memories'], ['/?view=data&section=session', 'data', 'sessions'],
        ['/?view=data&section=nope', 'data', 'memories'], ['/?view=data&section=project-999', 'data', 'memories'],
        ['/?view=data&section=project-2', 'data', 'project-2'], ['/?view=data&section=global', 'data', 'global'],
        ['/?view=data&section=chat--456', 'data', 'chat--456'], ['/?view=data&section=chat-999', 'data', 'memories'],
        ['/?view=nope', 'overview', null],
        ['/settings?section=whitelist', 'settings', 'inbox'], ['/settings?section=heartbeat', 'settings', 'chat'],
        ['/settings?view=nope', 'settings', 'chat'],
      ];
      for (const [url, tool, section] of rows) {
        await page.goto('http://telebrain.test' + url);
        await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
        assert(await page.locator(`[data-tool-panel="${tool}"]`).isVisible(), url);
        assert.equal(new URL(page.url()).searchParams.get('view'), tool);
        if (tool === 'data') {
          assert(await contextReady(page), `${url} renders the context page`);
          assert.equal(await page.locator('#context-nav [aria-current="true"]').getAttribute('data-context'), section, url);
        }
        assert.equal(new URL(page.url()).searchParams.get('section'), section, url);
        if (section && tool === 'settings') assert(await page.locator(`[data-section-panel="${section}"]`).isVisible());
      }
      const bare = await fixture(browser);
      await bare.page.goto('http://telebrain.test/?view=project');
      await bare.page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      assert(await contextReady(bare.page), 'legacy project view renders without projects');
      assert.equal(new URL(bare.page.url()).searchParams.get('section'), 'memories');
      await bare.context.close();
      await page.locator('#brain-indicator').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      await page.reload();
      await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      const historyLength = await page.evaluate(() => history.length);
      await page.locator('[data-tool="data"]').click();
      assert(await contextReady(page), 'context page renders after tool switch');
      await page.locator('#context-nav [data-context="global"]').click();
      assert.equal(await page.evaluate(() => history.length), historyLength);
      assert.equal(new URL(page.url()).searchParams.get('section'), 'global');
      assert.deepEqual(errors, []);
      await context.close();
      const first = await fixture(browser, { firstRun: true });
      await first.page.goto('http://telebrain.test/');
      await first.page.waitForSelector('#view-settings.simple-setup');
      assert(await first.page.locator('#simple-setup').isVisible());
      await first.page.goto('http://telebrain.test/?view=schedule');
      await first.page.waitForSelector('#view-settings.simple-setup');
      assert.equal(await first.page.locator('#view-schedule').isVisible(), false);
      assert.equal(new URL(first.page.url()).searchParams.get('view'), 'settings');
      await first.context.close();
    });

    await check('top navigation labels the data tool as context', async () => {
      const { context, page } = await fixture(browser);
      assert.deepEqual(await page.locator('nav.tools [data-tool]').allInnerTexts(), ['總覽', '行事曆', '收件匣', '自動化', '情境', '設定']);
      await context.close();
    });

    await check('context list groups overview, global, projects and chats with search', async () => {
      const { context, page, errors } = await openContext(browser, 'memories');
      assert(await contextReady(page), 'context page renders');
      const groups = await page.locator('#context-nav .context-group').evaluateAll(nodes => nodes.map(n => ({
        group: n.dataset.group,
        title: n.querySelector('.context-group-name').textContent,
        items: [...n.querySelectorAll('.context-item')].map(b => b.dataset.context),
      })));
      assert.deepEqual(groups, [
        { group: 'overview', title: '總覽', items: ['memories', 'sessions'] },
        { group: 'global', title: '全域', items: ['global'] },
        { group: 'projects', title: '專案', items: ['project-1', 'project-2'] },
        { group: 'chats', title: '聊天', items: ['chat--789', 'chat--555', 'chat--456', 'chat--123'] },
      ]);
      assert.equal(await page.locator('#context-nav .context-group[data-group="projects"] #context-add-project').getAttribute('aria-label'), '新增');
      assert.deepEqual(await page.locator('#context-add-project').evaluate(node => [node.textContent, node.dataset.tip, node.querySelector('use').getAttribute('href'), window.getComputedStyle(node).color]), ['', '新增', '#i-plus', 'rgb(82, 82, 91)']);
      assert.equal(await page.locator('#context-nav .context-group:not([data-group="projects"]) #context-add-project').count(), 0);
      const item = key => page.locator(`#context-nav [data-context="${key}"]`);
      assert.deepEqual(await item('project-1').locator('.context-badge').allInnerTexts(), []);
      assert.deepEqual(await item('project-2').locator('.context-badge').allInnerTexts(), ['可寫', '停用']);
      assert.equal(await item('chat--456').locator('.context-name').innerText(), 'Home');
      assert.equal(await item('chat--456').locator('.context-meta').innerText(), '2 則記憶 · 2 段對話');
      assert.equal(await item('chat--789').locator('.context-name').innerText(), '-789');
      assert.equal(await item('chat--789').locator('.context-meta').innerText(), '1 則記憶 · 0 段對話');
      assert.equal(await item('chat--555').locator('.context-meta').innerText(), '0 則記憶 · 0 段對話');
      assert.equal(await item('chat--123').locator('.context-meta').innerText(), '0 則記憶 · 1 段對話');
      assert.equal(await item('memories').locator('.context-meta').innerText(), '4');
      assert.equal(await item('sessions').locator('.context-meta').innerText(), '3');
      assert.equal(await item('global').locator('.context-meta').innerText(), '1');
      assert.equal(await item('memories').getAttribute('aria-current'), 'true');
      assert.equal(await page.locator('#context-nav [aria-current]').count(), 1);

      const visible = group => page.locator(`#context-nav .context-group[data-group="${group}"] .context-item`).evaluateAll(nodes => nodes.map(n => n.dataset.context));
      await page.locator('#context-search').fill('工作');
      assert.deepEqual(await visible('projects'), ['project-2']);
      assert.deepEqual(await visible('chats'), ['chat--123']);
      assert.deepEqual(await visible('overview'), ['memories', 'sessions']);
      assert.deepEqual(await visible('global'), ['global']);
      await page.locator('#context-search').fill('HOME');
      assert.deepEqual(await visible('projects'), []);
      assert.deepEqual(await visible('chats'), ['chat--456']);
      assert.match(await page.locator('#context-nav .context-group[data-group="projects"] .context-empty').innerText(), /沒有符合「HOME」的項目/);
      await page.locator('#context-search').fill('');
      assert.equal((await visible('chats')).length, 4);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('context page keeps the existing unavailable notices', async () => {
      const { context, page } = await openContext(browser, 'memories', { options: { readStatus: { '/api/memories': [503, { ok: false, error: '服務未就緒，無法管理記憶' }] } } });
      assert(await contextReady(page), 'context page renders');
      assert.match(await page.locator('#context-detail').innerText(), /服務未就緒，無法管理記憶/);
      assert.equal(await page.locator('#context-memory-add').count(), 0);
      await context.close();
    });

    await check('project context edits settings immediately and keeps input on failure', async () => {
      const { context, page, calls, server, dialogs } = await openContext(browser, 'project-1');
      assert(await contextReady(page), 'context page renders');
      assert.equal(await page.locator('#context-title').innerText(), 'blog');
      assert.equal(await page.locator('#context-sub').innerText(), 'D:\\workspace\\blog');
      assert.equal(await page.locator('#context-project').isVisible(), true);
      assert.equal(await page.locator('#context-memories').count(), 0, 'project context has no memory section');
      const row = field => page.locator(`#context-project .ctx-row[data-field="${field}"]`);
      assert.equal(await row('description').locator('.ctx-value').innerText(), '個人部落格');
      assert.equal(await row('aliases').locator('.ctx-value').innerText(), '部落格, site');
      assert.equal(await row('description').locator('.ctx-editor').isVisible(), false);

      await row('description').locator('.ctx-edit').click();
      await row('description').locator('[data-ctx-input]').fill('技術筆記與隨筆');
      await row('description').locator('.ctx-save').click();
      await row('description').locator('.ctx-status').filter({ hasText: '已生效' }).waitFor();
      const put = calls.filter(c => c.method === 'PUT' && c.path === '/api/projects/1');
      assert.equal(put.length, 1);
      assert.deepEqual(put[0].body, { name: 'blog', path: 'D:\\workspace\\blog', writable: false, enabled: true, description: '技術筆記與隨筆', aliases: ['部落格', 'site'] });
      assert.equal(await page.locator('#context-project [data-field="system_prompt"]').count(), 0, 'a project has no system prompt');
      assert.equal(await row('description').locator('.ctx-value').innerText(), '技術筆記與隨筆');
      assert.equal(await row('description').locator('.ctx-editor').isVisible(), false);

      await row('aliases').locator('.ctx-edit').click();
      await row('aliases').locator('[data-ctx-input]').fill('  a, b ,, c');
      await row('aliases').locator('.ctx-save').click();
      await row('aliases').locator('.ctx-status').filter({ hasText: '已生效' }).waitFor();
      assert.deepEqual(calls.filter(c => c.path === '/api/projects/1').at(-1).body.aliases, ['a', 'b', 'c']);

      server.state.failNext = { status: 400, error: '路徑不存在' };
      const before = calls.length;
      await row('path').locator('.ctx-edit').click();
      await row('path').locator('[data-ctx-input]').fill('D:\\missing');
      await row('path').locator('.ctx-save').click();
      await row('path').locator('.ctx-error').filter({ hasText: '路徑不存在' }).waitFor();
      assert.equal(calls.length, before + 1);
      assert.equal(await row('path').locator('[data-ctx-input]').inputValue(), 'D:\\missing');
      assert.equal(await row('path').locator('.ctx-editor').isVisible(), true);
      assert.equal(await row('path').locator('.ctx-value').innerText(), 'D:\\workspace\\blog');
      await row('path').locator('.ctx-save').click();
      await row('path').locator('.ctx-status').filter({ hasText: '已生效' }).waitFor();
      assert.equal(await row('path').locator('.ctx-error').count(), 0);
      assert.equal(await page.locator('#context-sub').innerText(), 'D:\\missing');

      await row('name').locator('.ctx-edit').click();
      await row('name').locator('[data-ctx-input]').fill('notes');
      await row('name').locator('.ctx-cancel').click();
      assert.equal(await row('name').locator('.ctx-value').innerText(), 'blog');
      assert.equal(await row('name').locator('.ctx-editor').isVisible(), false);

      await page.locator('#context-project-enabled').uncheck();
      await page.locator('#context-project-enabled-status').filter({ hasText: '已生效' }).waitFor();
      assert.equal(calls.filter(c => c.path === '/api/projects/1').at(-1).body.enabled, false);
      assert.deepEqual(await page.locator('#context-nav [data-context="project-1"] .context-badge').allInnerTexts(), ['停用']);
      assert.deepEqual(dialogs, []);
      await context.close();
    });

    await check('project delete asks in the shared dialog and keeps the project on cancel', async () => {
      const { context, page, calls, dialogs } = await openContext(browser, 'project-1');
      assert(await contextReady(page), 'context page renders');
      await page.locator('#context-delete-project').click();
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), true);
      assert.equal(await page.locator('#settings-apply-title').innerText(), '刪除專案『blog』？');
      await page.locator('#cancel-settings-apply').click();
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), false);
      assert.equal(calls.filter(c => c.method === 'DELETE').length, 0);
      assert.equal(await page.locator('#context-nav [data-context="project-1"]').count(), 1);
      assert.equal(await page.locator('#context-title').innerText(), 'blog');
      await page.locator('#context-delete-project').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.querySelector('#context-nav [aria-current="true"]')?.dataset.context === 'memories');
      assert.deepEqual(calls.filter(c => c.method === 'DELETE').map(c => c.path), ['/api/projects/1']);
      assert.equal(await page.locator('#context-nav [data-context="project-1"]').count(), 0);
      assert.deepEqual(dialogs, []);
      await context.close();
    });

    await check('project creation keeps its fields and confirms writable before sending', async () => {
      const { context, page, calls, server } = await openContext(browser, 'memories');
      assert(await contextReady(page), 'context page renders');
      await page.locator('#context-add-project').click();
      assert.equal(await page.locator('#context-new-project').isVisible(), true);
      assert.equal(await page.locator('#context-memories').count(), 0);
      await page.locator('#project-new-name').fill('docs');
      await page.locator('#project-new-path').fill('D:\\workspace\\docs');
      await page.locator('#project-new-aliases').fill('文件, wiki');
      await page.locator('#project-new-writable').check();
      await page.locator('#project-add').click();
      assert.equal(await page.locator('#settings-apply-title').innerText(), '允許 agent 修改『docs』？');
      assert.match(await page.locator('#settings-apply-description').innerText(), /D:\\workspace\\docs/);
      await page.locator('#cancel-settings-apply').click();
      assert.equal(calls.filter(c => c.method === 'POST').length, 0, 'cancelled writable create sends nothing');
      assert.equal(await page.locator('#project-new-name').inputValue(), 'docs');
      server.state.failNext = { status: 400, error: '名稱已存在' };
      await page.locator('#project-add').click();
      await page.locator('#confirm-settings-apply').click();
      await page.locator('#project-form-error').filter({ hasText: '名稱已存在' }).waitFor();
      assert.equal(calls.filter(c => c.method === 'POST').length, 1);
      assert.equal(await page.locator('#project-new-name').inputValue(), 'docs');
      assert.equal(await page.locator('#project-new-writable').isChecked(), true);
      await page.locator('#project-add').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => /^project-\d+$/.test(document.querySelector('#context-nav [aria-current="true"]')?.dataset.context || '') && document.getElementById('context-title')?.textContent === 'docs');
      const post = calls.filter(c => c.method === 'POST' && c.path === '/api/projects').at(-1);
      assert.deepEqual(post.body, { name: 'docs', path: 'D:\\workspace\\docs', description: '', aliases: ['文件', 'wiki'], writable: true, enabled: true });
      assert.deepEqual(await page.locator('#context-nav [aria-current="true"] .context-badge').allInnerTexts(), ['可寫']);
      assert.equal(await page.locator('#context-new-project').isVisible(), false);
      assert.equal(await page.locator('#project-new-name').inputValue(), '', 'form is cleared after creating');

      await page.locator('#context-add-project').click();
      await page.locator('#project-new-name').fill('notes');
      await page.locator('#project-new-path').fill('D:\\workspace\\notes');
      await page.locator('#project-add').click();
      await page.waitForFunction(() => document.getElementById('context-title')?.textContent === 'notes');
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), false, 'read-only create needs no confirmation');
      assert.equal(calls.filter(c => c.method === 'POST' && c.path === '/api/projects').at(-1).body.writable, false);
      await page.locator('#context-add-project').click();
      await page.locator('#project-new-cancel').click();
      assert.equal(await page.locator('#context-new-project').isVisible(), false);
      assert.equal(await page.locator('#context-title').innerText(), 'notes');
      await context.close();
    });

    await check('writable needs confirmation naming the project and path before it is sent', async () => {
      const { context, page, calls, dialogs } = await openContext(browser, 'project-1');
      assert(await contextReady(page), 'context page renders');
      const toggle = page.locator('#context-writable-toggle');
      assert.equal(await toggle.innerText(), '開啟可寫…');
      // spectra-scenario: console-icon-buttons / Action colors
      const style = () => toggle.evaluate(node => [node.classList.contains('tone-success'), getComputedStyle(node).color, getComputedStyle(node).borderTopColor]);
      assert.deepEqual(await style(), [false, 'rgb(154, 52, 18)', 'rgb(253, 186, 116)'], 'turning write access on uses the warning style');
      assert.match(await page.locator('#context-writable').innerText(), /agent 可以在這個資料夾裡新增、修改、刪除檔案，也能執行指令/);
      await toggle.click();
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), true);
      assert.equal(await page.locator('#settings-apply-title').innerText(), '允許 agent 修改『blog』？');
      assert.match(await page.locator('#settings-apply-description').innerText(), /D:\\workspace\\blog/);
      await page.locator('#cancel-settings-apply').click();
      assert.equal(calls.filter(c => c.method === 'PUT').length, 0, 'cancel sends nothing');
      assert.deepEqual(await page.locator('#context-nav [data-context="project-1"] .context-badge').allInnerTexts(), []);
      assert.equal(await page.locator('#context-writable').getAttribute('data-writable'), 'false');

      await toggle.click();
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), false);
      assert.equal(await page.evaluate(() => document.activeElement.id), 'context-writable-toggle', 'Escape returns focus to the control');
      assert.equal(calls.filter(c => c.method === 'PUT').length, 0);

      await toggle.click();
      await page.locator('#confirm-settings-apply').click();
      await page.locator('#context-writable-status').filter({ hasText: '已生效' }).waitFor();
      const on = calls.filter(c => c.method === 'PUT' && c.path === '/api/projects/1');
      assert.equal(on.length, 1);
      assert.equal(on[0].body.writable, true);
      assert.deepEqual(await page.locator('#context-nav [data-context="project-1"] .context-badge').allInnerTexts(), ['可寫']);
      assert.equal(await page.locator('#context-writable').getAttribute('data-writable'), 'true');
      assert.equal(await toggle.innerText(), '關閉可寫');
      assert.deepEqual((await style()).slice(0, 2), [false, 'rgb(180, 35, 24)'], 'turning write access off uses the danger color');

      await toggle.click();
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), false, 'turning off needs no confirmation');
      await page.locator('#context-writable-status').filter({ hasText: '已生效' }).waitFor();
      await page.waitForFunction(() => document.getElementById('context-writable').dataset.writable === 'false');
      const off = calls.filter(c => c.method === 'PUT' && c.path === '/api/projects/1');
      assert.equal(off.length, 2);
      assert.equal(off[1].body.writable, false);
      assert.deepEqual(await page.locator('#context-nav [data-context="project-1"] .context-badge').allInnerTexts(), []);
      assert.deepEqual(dialogs, []);
      await context.close();
    });

    await check('memories follow the context and new ones take its scope', async () => {
      const { context, page, calls, server, dialogs } = await openContext(browser, 'chat--456');
      assert(await contextReady(page), 'context page renders');
      assert.equal(await page.locator('#context-title').innerText(), 'Home');
      const cards = () => page.locator('#context-memories .ctx-memory').evaluateAll(nodes => nodes.map(n => n.dataset.id));
      assert.deepEqual(await cards(), ['12', '13']);
      assert.equal(await page.locator('#context-memories .ctx-memory[data-id="12"] .ctx-thread').count(), 0);
      assert.equal(await page.locator('#context-memories .ctx-memory[data-id="13"] .ctx-thread').innerText(), 'thread 12');

      await page.locator('#context-memory-add').click();
      assert.equal(await memoryDrawer(page).locator('.ctx-scope-chat').count(), 0, 'chat context has a fixed scope');
      await memoryDrawer(page).locator('.ctx-memory-input').fill('新的家用備忘');
      await saveMemory(page);
      await page.locator('#context-memories .ctx-memory', { hasText: '新的家用備忘' }).waitFor();
      assert.deepEqual(calls.filter(c => c.method === 'POST' && c.path === '/api/memories').at(-1).body, { content: '新的家用備忘', chat_id: '-456' });

      await gotoContext(page, 'global');
      assert.deepEqual(await cards(), ['11']);
      await page.locator('#context-memory-add').click();
      await memoryDrawer(page).locator('.ctx-memory-input').fill('全域新記憶');
      await saveMemory(page);
      await page.locator('#context-memories .ctx-memory', { hasText: '全域新記憶' }).waitFor();
      assert.deepEqual(calls.filter(c => c.method === 'POST' && c.path === '/api/memories').at(-1).body, { content: '全域新記憶' });

      server.state.failNext = { status: 400, error: '此範圍記憶筆數已達上限' };
      await page.locator('#context-memory-add').click();
      await memoryDrawer(page).locator('.ctx-memory-input').fill('失敗也要保留');
      await saveMemory(page);
      await memoryDrawer(page).locator('.ctx-error').filter({ hasText: '此範圍記憶筆數已達上限' }).waitFor();
      assert.equal(await memoryDrawer(page).locator('.ctx-memory-input').inputValue(), '失敗也要保留');
      await discardMemory(page);
      await memoryClosed(page);
      assert.deepEqual(dialogs, []);
      await context.close();
    });

    await check('all-memories overview shows each context, jumps to it and keeps scope choice', async () => {
      const { context, page, calls } = await openContext(browser, 'memories');
      assert(await contextReady(page), 'context page renders');
      assert.equal(await page.locator('#context-title').innerText(), '所有記憶');
      const links = await page.locator('#context-memories .ctx-memory').evaluateAll(nodes => nodes.map(n => [n.dataset.id, n.querySelector('.ctx-scope-link').textContent, n.querySelector('.ctx-scope-link').dataset.context]));
      assert.deepEqual(links, [
        ['11', '全域', 'global'],
        ['12', '聊天 · Home', 'chat--456'],
        ['13', '聊天 · Home', 'chat--456'],
        ['14', '聊天 · -789', 'chat--789'],
      ]);
      assert.equal(await page.locator('#context-memories .ctx-memory[data-id="13"] .ctx-thread').innerText(), 'thread 12');

      await page.locator('#context-memory-add').click();
      assert.equal(await memoryDrawer(page).locator('.ctx-scope-global').isChecked(), true);
      await memoryDrawer(page).locator('.ctx-memory-input').fill('指定聊天');
      await memoryDrawer(page).locator('.ctx-scope-global').uncheck();
      await saveMemory(page);
      assert.equal(await memoryDrawer(page).locator('.ctx-error').innerText(), '非全域時請填 chat_id');
      assert.equal(calls.filter(c => c.method === 'POST').length, 0);
      await memoryDrawer(page).locator('.ctx-scope-chat').fill('-789');
      await memoryDrawer(page).locator('.ctx-scope-thread').fill('5');
      await saveMemory(page);
      await page.locator('#context-memories .ctx-memory', { hasText: '指定聊天' }).waitFor();
      assert.deepEqual(calls.filter(c => c.method === 'POST').at(-1).body, { content: '指定聊天', chat_id: '-789', message_thread_id: '5' });

      await page.locator('#context-memories .ctx-memory[data-id="12"] .ctx-scope-link').click();
      await page.waitForFunction(() => document.querySelector('#context-nav [aria-current="true"]')?.dataset.context === 'chat--456');
      assert.equal(await page.locator('#context-title').innerText(), 'Home');
      assert.equal(new URL(page.url()).searchParams.get('section'), 'chat--456');
      await context.close();
    });

    await check('memories edit read-first and delete through the shared dialog', async () => {
      const { context, page, calls, dialogs } = await openContext(browser, 'global');
      assert(await contextReady(page), 'context page renders');
      const card = page.locator('#context-memories .ctx-memory[data-id="11"]');
      assert.equal(await card.locator('.ctx-memory-body').innerText(), '稱呼我 Power');
      assert.equal(await card.locator('.ctx-memory-input').count(), 0);
      await editMemory(page, 11);
      assert.equal(await memoryDrawer(page).locator('.ctx-memory-input').inputValue(), '稱呼我 Power');
      assert.equal(await card.locator('.ctx-memory-input').count(), 0, 'the list does not expand');
      await memoryDrawer(page).locator('.ctx-memory-input').fill('稱呼我 Boss');
      await discardMemory(page);
      assert.equal(await card.locator('.ctx-memory-body').innerText(), '稱呼我 Power');
      await editMemory(page, 11);
      await memoryDrawer(page).locator('.ctx-memory-input').fill('稱呼我 Boss');
      await saveMemory(page);
      await page.locator('#context-memories .ctx-memory[data-id="11"] .ctx-memory-body', { hasText: '稱呼我 Boss' }).waitFor();
      assert.deepEqual(calls.filter(c => c.method === 'PUT' && c.path === '/api/memories/11').map(c => c.body), [{ content: '稱呼我 Boss' }]);

      await page.locator('#context-memories .ctx-memory[data-id="11"] .ctx-memory-delete').click();
      assert.equal(await page.locator('#settings-apply-title').innerText(), '刪除這則記憶？');
      assert.match(await page.locator('#settings-apply-description').innerText(), /稱呼我 Boss/);
      await page.locator('#cancel-settings-apply').click();
      assert.equal(calls.filter(c => c.method === 'DELETE').length, 0);
      assert.equal(await page.locator('#context-memories .ctx-memory[data-id="11"]').count(), 1);
      await page.locator('#context-memories .ctx-memory[data-id="11"] .ctx-memory-delete').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => !document.querySelector('#context-memories .ctx-memory[data-id="11"]'));
      assert.deepEqual(calls.filter(c => c.method === 'DELETE').map(c => c.path), ['/api/memories/11']);
      assert.deepEqual(dialogs, []);
      await context.close();
    });

    const detailedMemory = (id, more) => {
      const row = { id, content: '內容 ' + id, title: null, tag: null, expires_at: null, expired: false, source_advice_id: null, chat_id: null, message_thread_id: null, is_global: true, chat_label: null, ...more };
      return { ...row, display_title: row.title || row.content };
    };
    const detailedMemories = () => [
      detailedMemory(3, { content: '稱呼我老闆' }),
      detailedMemory(17, { title: '舊版部署時間', tag: 'ProjectX', expires_at: '2000-12-04', expired: true }),
      detailedMemory(40, { title: '例會地點', tag: '部門', content: '三樓會議室' }),
      detailedMemory(198, { title: '測試環境網址', tag: 'ProjectX', source_advice_id: 999 }),
      detailedMemory(231, { title: 'v2.3 部署時間', content: '週五 18:00 部署', tag: 'ProjectX', expires_at: '2999-12-12', source_advice_id: 212 }),
    ];
    const adviceListing = { ok: true, enabled: true, pending_count: 0, candidates: [], advice: [{ id: 212, status: 'sent', suggestion: { summary: '部署公告' } }] };
    const memoryIds = locator => locator.locator('.ctx-memory').evaluateAll(nodes => nodes.map(node => node.dataset.id));

    // spectra-scenario: explicit-long-term-memory / Memory list groups by tag with expired collapsed
    await check('memory list groups by tag with expired collapsed, searches and links live advice', async () => {
      const { context, page, errors } = await openContext(browser, 'memories', { data: { memories: detailedMemories() }, options: { inbox: adviceListing } });
      assert(await contextReady(page), 'context page renders');
      const section = page.locator('#context-memories');
      const groups = () => section.locator('.ctx-memory-group').evaluateAll(nodes => nodes.map(node => [node.dataset.tag, [...node.querySelectorAll('.ctx-memory')].map(card => card.dataset.id)]));
      assert.deepEqual(await groups(), [['ProjectX', ['198', '231']], ['部門', ['40']], ['', ['3']]]);
      const expired = section.locator('details.ctx-memory-expired');
      assert.equal(await expired.getAttribute('open'), null, 'expired memories start collapsed');
      assert.match(await expired.locator('summary').innerText(), /已過期 · 1/);
      assert.deepEqual(await memoryIds(expired), ['17']);
      const card = id => section.locator(`.ctx-memory[data-id="${id}"]`);
      assert.equal(await card(231).locator('.ctx-memory-body').innerText(), 'v2.3 部署時間');
      assert.equal(await card(231).locator('.ctx-memory-expiry').innerText(), '到 2999/12/12');
      assert.equal(await card(198).locator('.ctx-memory-expiry').innerText(), '永久');
      assert.equal(await card(231).locator('.ctx-memory-source').innerText(), '建議 A-212');
      assert.equal(await card(198).locator('.ctx-memory-source').count(), 0, 'no link to an advice that is gone');

      const search = page.locator('#context-memory-search');
      await search.fill('18:00');
      assert.deepEqual(await memoryIds(section), ['231'], 'the content is searched');
      await search.fill('部署時間');
      assert.deepEqual(await memoryIds(section), ['231', '17'], 'titles are searched, expired included');
      await search.fill('projectx');
      assert.deepEqual(await memoryIds(section), [], 'tags are not searched');
      await search.fill('');
      await page.locator('#context-memory-tag').selectOption({ label: '部門' });
      assert.deepEqual(await memoryIds(section), ['40']);
      await page.locator('#context-memory-tag').selectOption({ label: '（無標籤）' });
      assert.deepEqual(await memoryIds(section), ['3']);
      await page.locator('#context-memory-tag').selectOption({ label: '全部標籤' });

      await card(231).locator('.ctx-memory-source').click();
      await page.waitForFunction(() => new URL(location.href).searchParams.get('view') === 'inbox');
      assert.equal(new URL(page.url()).searchParams.get('section'), 'advice-212');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: habit-learning / Scoped habit applies only to its chat
    await check('habit memories show where they apply, and a scoped one can be widened to every chat', async () => {
      const habits = [
        detailedMemory(50, { title: '打卡不用建卡', tag: '習慣', habit_chat_id: null, habit_chat_label: null }),
        detailedMemory(51, { title: '報價要處理', tag: '習慣', habit_chat_id: -100222, habit_chat_label: '客戶群 X' }),
        detailedMemory(52, { title: '一般記憶', tag: 'ProjectX', habit_chat_id: null, habit_chat_label: null }),
      ];
      const { context, page, calls, errors } = await openContext(browser, 'memories', { data: { memories: habits } });
      assert(await contextReady(page), 'context page renders');
      const card = id => page.locator(`#context-memories .ctx-memory[data-id="${id}"]`);
      assert.equal(await card(50).locator('.ctx-memory-habit').innerText(), '適用：全部');
      assert.equal(await card(51).locator('.ctx-memory-habit').innerText(), '適用：客戶群 X');
      assert.equal(await card(52).locator('.ctx-memory-habit').count(), 0);

      await editMemory(page, 50);
      assert.equal(await memoryDrawer(page).locator('.ctx-habit-clear').count(), 0, 'nothing to widen');
      await closeMemory(page);
      await editMemory(page, 51);
      assert.match(await memoryDrawer(page).innerText(), /改為適用全部聊天（目前：客戶群 X）/);
      await memoryDrawer(page).locator('.ctx-habit-clear').check();
      await saveMemory(page);
      await memoryClosed(page);
      assert.deepEqual(calls.filter(c => c.method === 'PUT').map(c => c.body), [{ clear_habit_chat: true }]);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: explicit-long-term-memory / Owner extends an expiry in place
    await check('owner extends a memory expiry in place', async () => {
      const { context, page, calls, errors } = await openContext(browser, 'memories', { data: { memories: detailedMemories() } });
      assert(await contextReady(page), 'context page renders');
      await editMemory(page, 231);
      const card = memoryDrawer(page);
      assert.equal(await card.locator('.ctx-memory-title').inputValue(), 'v2.3 部署時間');
      assert.equal(await card.locator('.ctx-memory-tag').inputValue(), 'ProjectX');
      assert.equal(await card.locator('.ctx-memory-input').inputValue(), '週五 18:00 部署');
      assert.deepEqual(await card.locator('datalist option').evaluateAll(nodes => nodes.map(node => node.value)), ['ProjectX', '部門']);
      const expires = card.locator('.ctx-memory-expires');
      await card.getByRole('button', { name: '+1 週' }).click();
      assert.equal(await expires.inputValue(), '2999-12-19');
      await card.getByRole('button', { name: '+1 月' }).click();
      assert.equal(await expires.inputValue(), '3000-01-19');
      await card.getByRole('button', { name: '永久' }).click();
      assert.equal(await expires.inputValue(), '');
      await expires.fill('2999-01-31');
      await card.getByRole('button', { name: '+1 月' }).click();
      assert.equal(await expires.inputValue(), '2999-02-28', 'a month later stays inside that month');
      await card.getByRole('button', { name: '+1 週' }).click();
      await saveMemory(page);
      await page.locator('#context-memories .ctx-memory[data-id="231"] .ctx-memory-expiry', { hasText: '到 2999/3/7' }).waitFor();
      assert.deepEqual(calls.filter(c => c.method === 'PUT').map(c => c.body), [{ expires_at: '2999-03-07' }]);

      const undated = memoryDrawer(page);
      await editMemory(page, 198);
      await undated.getByRole('button', { name: '+1 週' }).click();
      const inAWeek = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Taipei', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date(Date.now() + 7 * 86400000));
      assert.equal(await undated.locator('.ctx-memory-expires').inputValue(), inAWeek, 'without an expiry the week counts from today');
      await discardMemory(page);
      await editMemory(page, 198);
      await saveMemory(page);
      await memoryClosed(page);
      assert.equal(calls.filter(c => c.method === 'PUT').length, 1, 'saving nothing just closes the drawer');

      await page.locator('#context-memory-add').click();
      const draft = memoryDrawer(page);
      await draft.locator('.ctx-memory-title').fill('新標題');
      await draft.locator('.ctx-memory-tag').fill('部門');
      await draft.locator('.ctx-memory-input').fill('新內容');
      await draft.locator('.ctx-memory-expires').fill('2999-05-05');
      await saveMemory(page);
      await page.locator('#context-memories .ctx-memory', { hasText: '新內容' }).waitFor();
      assert.deepEqual(calls.filter(c => c.method === 'POST').at(-1).body, { content: '新內容', title: '新標題', tag: '部門', expires_at: '2999-05-05' });
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: control-console-shell / Edit a memory in the drawer
    // spectra-scenario: control-console-shell / Add a memory with the same drawer
    await check('memory drawer: edit and add on the right with icon buttons and focus going back to the opener', async () => {
      const { context, page, calls, errors } = await openContext(browser, 'memories', { data: { memories: [detailedMemory(40, { title: '部署時間', content: '週五部署', tag: '部門' })] } });
      assert(await contextReady(page), 'context page renders');
      const edit = page.getByRole('button', { name: '編輯記憶' });
      assert.deepEqual(await edit.evaluate(node => [node.classList.contains('btn-icon'), node.querySelector('use').getAttribute('href'), node.textContent.trim(), node.dataset.tip]), [true, '#i-pencil', '', '編輯記憶']);
      const height = () => page.locator('#context-memories').evaluate(node => node.scrollHeight);
      const before = await height();
      await edit.click();
      await page.waitForFunction(() => document.activeElement.matches('#memory-drawer .ctx-memory-title'));
      assert.equal(await height(), before, 'the list stays as it was');
      const side = await memoryDrawer(page).boundingBox();
      assert.equal(Math.round(side.x + side.width), page.viewportSize().width, 'the drawer sits on the right');
      const button = name => memoryDrawer(page).getByRole('button', { name, exact: true }).evaluate(node => [node.classList.contains('btn-icon') ? 'icon' : 'text', node.querySelector('use').getAttribute('href'), node.textContent.trim()]);
      assert.deepEqual(await button('關閉'), ['icon', '#i-x', '']);
      assert.deepEqual(await button('儲存'), ['text', '#i-save', '儲存']);
      assert.deepEqual(await button('刪除'), ['text', '#i-trash', '刪除']);
      assert.equal(await page.locator('#memory-drawer-dirty').isHidden(), true);
      await memoryDrawer(page).locator('.ctx-memory-title').fill('v2.3 部署時間');
      assert.equal(await page.locator('#memory-drawer-dirty').isVisible(), true);
      await saveMemory(page);
      await memoryClosed(page);
      await page.locator('#context-memories .ctx-memory[data-id="40"] .ctx-memory-body', { hasText: 'v2.3 部署時間' }).waitFor();
      await page.waitForFunction(() => document.activeElement.matches('.ctx-memory[data-id="40"] .ctx-memory-edit'));
      assert.deepEqual(calls.filter(c => c.method === 'PUT').map(c => c.body), [{ title: 'v2.3 部署時間' }]);

      await page.locator('#context-memory-add').click();
      assert.equal(await memoryDrawer(page).getByRole('button', { name: '刪除', exact: true }).count(), 0, 'nothing to delete yet');
      assert.equal(await page.locator('#context-memories .ctx-memory-input').count(), 0, 'no inline editor');
      await memoryDrawer(page).locator('.ctx-memory-input').fill('抽屜新增');
      await saveMemory(page);
      await memoryClosed(page);
      await page.locator('#context-memories .ctx-memory', { hasText: '抽屜新增' }).waitFor();
      await page.waitForFunction(() => document.activeElement.id === 'context-memory-add');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: control-console-shell / Unsaved changes ask before closing
    await check('memory drawer: unsaved changes ask first, long content cannot be saved and delete confirms', async () => {
      const { context, page, calls, errors } = await openContext(browser, 'memories', { data: { memories: [detailedMemory(40, { title: '部署時間', content: '週五部署' })] } });
      assert(await contextReady(page), 'context page renders');
      const asked = page.locator('#settings-apply-overlay');
      const content = memoryDrawer(page).locator('.ctx-memory-input');
      for (const close of [() => page.keyboard.press('Escape'), () => page.mouse.click(10, 300), () => closeMemory(page)]) {
        await editMemory(page, 40);
        await content.fill('改到一半');
        await close();
        assert.match(await asked.innerText(), /放棄未儲存的修改？/);
        await page.locator('#cancel-settings-apply').click();
        assert.equal(await content.inputValue(), '改到一半');
        await close();
        await page.locator('#confirm-settings-apply').click();
        await memoryClosed(page);
        await page.waitForFunction(() => document.activeElement.matches('.ctx-memory[data-id="40"] .ctx-memory-edit'));
      }

      await editMemory(page, 40);
      const count = memoryDrawer(page).locator('.ctx-memory-count');
      const save = memoryDrawer(page).getByRole('button', { name: '儲存' });
      assert.equal(await count.innerText(), '4 / 1200');
      await content.fill('字'.repeat(1200));
      assert.equal(await count.innerText(), '1200 / 1200');
      assert.equal(await save.isEnabled(), true);
      await content.fill('字'.repeat(1201));
      assert.equal(await count.innerText(), '1201 / 1200');
      assert.equal(await save.isDisabled(), true);
      assert.equal(await count.evaluate(node => node.classList.contains('over')), true);
      await discardMemory(page);

      await editMemory(page, 40);
      await memoryDrawer(page).getByRole('button', { name: '刪除', exact: true }).click();
      assert.equal(await page.locator('#settings-apply-title').innerText(), '刪除這則記憶？');
      await page.locator('#cancel-settings-apply').click();
      assert.equal(await page.locator('#memory-drawer-overlay').isVisible(), true);
      await memoryDrawer(page).getByRole('button', { name: '刪除', exact: true }).click();
      await page.locator('#confirm-settings-apply').click();
      await memoryClosed(page);
      await page.waitForFunction(() => !document.querySelector('#context-memories .ctx-memory[data-id="40"]'));
      assert.deepEqual(calls.filter(c => c.method !== 'GET').map(c => c.method + ' ' + c.path), ['DELETE /api/memories/40']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('deleting the only memory of an unlisted chat falls back to all memories', async () => {
      const { context, page, calls, errors } = await openContext(browser, 'chat--789');
      assert(await contextReady(page), 'context page renders');
      assert.equal(await page.locator('#context-title').innerText(), '-789');
      await page.locator('#context-memories .ctx-memory[data-id="14"] .ctx-memory-delete').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.querySelector('#context-nav [aria-current="true"]')?.dataset.context === 'memories');
      assert.deepEqual(calls.filter(c => c.method === 'DELETE').map(c => c.path), ['/api/memories/14']);
      assert.equal(await page.locator('#context-title').innerText(), '所有記憶');
      assert.equal(new URL(page.url()).searchParams.get('section'), 'memories');
      assert.equal(await page.locator('#context-nav [data-context="chat--789"]').count(), 0);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('project saves refuse to overwrite a writable change made elsewhere', async () => {
      const notice = '專案權限已在別處變更，已重新載入，請再試一次';
      const toReadOnly = await openContext(browser, 'project-2');
      assert(await contextReady(toReadOnly.page), 'context page renders');
      assert.equal(await toReadOnly.page.locator('#context-writable').getAttribute('data-writable'), 'true');
      toReadOnly.server.state.data.projects.find(p => p.id === 2).writable = false;
      const row = toReadOnly.page.locator('#context-project .ctx-row[data-field="description"]');
      await row.locator('.ctx-edit').click();
      await row.locator('[data-ctx-input]').fill('新的說明');
      await row.locator('.ctx-save').click();
      await toReadOnly.page.locator('#context-project .ctx-error', { hasText: notice }).waitFor();
      assert.equal(toReadOnly.calls.filter(c => c.method === 'PUT').length, 0, 'no PUT is sent');
      assert.equal(await toReadOnly.page.locator('#context-writable').getAttribute('data-writable'), 'false');
      assert.deepEqual(await toReadOnly.page.locator('#context-nav [data-context="project-2"] .context-badge').allInnerTexts(), ['停用']);
      await row.locator('.ctx-edit').click();
      await row.locator('[data-ctx-input]').fill('新的說明');
      await row.locator('.ctx-save').click();
      await row.locator('.ctx-status').filter({ hasText: '已生效' }).waitFor();
      const retry = toReadOnly.calls.filter(c => c.method === 'PUT');
      assert.equal(retry.length, 1);
      assert.equal(retry[0].body.writable, false);
      assert.equal(retry[0].body.description, '新的說明');
      await toReadOnly.context.close();

      const toWritable = await openContext(browser, 'project-1');
      assert(await contextReady(toWritable.page), 'context page renders');
      assert.equal(await toWritable.page.locator('#context-writable').getAttribute('data-writable'), 'false');
      toWritable.server.state.data.projects.find(p => p.id === 1).writable = true;
      await toWritable.page.locator('#context-project-enabled').uncheck();
      await toWritable.page.locator('#context-project .ctx-error', { hasText: notice }).waitFor();
      assert.equal(toWritable.calls.filter(c => c.method === 'PUT').length, 0, 'no PUT is sent');
      assert.equal(await toWritable.page.locator('#context-writable').getAttribute('data-writable'), 'true');
      assert.equal(await toWritable.page.locator('#context-project-enabled').isChecked(), true);
      await toWritable.context.close();

      const explicit = await openContext(browser, 'project-1');
      assert(await contextReady(explicit.page), 'context page renders');
      explicit.server.state.data.projects.find(p => p.id === 1).description = '別處改過的說明';
      await explicit.page.locator('#context-writable-toggle').click();
      await explicit.page.locator('#confirm-settings-apply').click();
      await explicit.page.locator('#context-writable-status').filter({ hasText: '已生效' }).waitFor();
      const sent = explicit.calls.filter(c => c.method === 'PUT');
      assert.equal(sent.length, 1);
      assert.equal(sent[0].body.writable, true);
      assert.equal(sent[0].body.description, '別處改過的說明');
      await explicit.context.close();
    });

    await check('a context picked while the page reloads is kept', async () => {
      const readDelay = {};
      const { context, page, errors } = await openContext(browser, 'memories', { options: { readDelay } });
      assert(await contextReady(page), 'context page renders');
      await page.locator('[data-tool="overview"]').click();
      readDelay['/api/memories'] = 800;
      await page.locator('[data-tool="data"]').click();
      await page.locator('#context-nav [data-context="global"]').click();
      assert.equal(await page.locator('#context-nav [aria-current="true"]').getAttribute('data-context'), 'global');
      assert(await contextReady(page), 'reload finishes');
      assert.equal(await page.locator('#context-nav [aria-current="true"]').getAttribute('data-context'), 'global');
      assert.equal(await page.locator('#context-title').innerText(), '全域');
      assert.equal(new URL(page.url()).searchParams.get('section'), 'global');
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('sessions filter by context and show local time', async () => {
      const header = ['Chat', 'Thread', 'Agent', '摘要', '更新時間'];
      const rowsOf = page => page.locator('#context-sessions tbody tr').evaluateAll(nodes => nodes.map(n => [...n.children].map(td => td.textContent)));
      const taipei = await openContext(browser, 'chat--456', { options: { timezoneId: 'Asia/Taipei' } });
      assert(await contextReady(taipei.page), 'context page renders');
      assert.deepEqual(await taipei.page.locator('#context-sessions thead th').allInnerTexts(), header);
      assert.deepEqual(await rowsOf(taipei.page), [
        ['Home', '12', 'claude-code', '整理部落格草稿', '2026-11-07 10:30'],
        ['Home', '—', 'cursor', '討論週末行程', '2026-11-06 20:00'],
      ]);
      assert.equal(await taipei.page.locator('#context-sessions').count(), 1);
      await gotoContext(taipei.page, 'sessions');
      assert.equal(await taipei.page.locator('#context-title').innerText(), '所有對話紀錄');
      assert.equal(await taipei.page.locator('#context-sessions tbody tr').count(), 3);
      assert.equal(await taipei.page.locator('#context-memories').count(), 0);
      assert.deepEqual((await rowsOf(taipei.page))[2], ['工作通知', '—', 'claude-code', '健康檢查正常', '2026-11-05 08:05']);
      await gotoContext(taipei.page, 'global');
      assert.equal(await taipei.page.locator('#context-sessions').count(), 0);
      await gotoContext(taipei.page, 'project-2');
      assert.equal(await taipei.page.locator('#context-sessions').count(), 0, 'a project page has no sessions');
      await taipei.context.close();

      const la = await openContext(browser, 'chat--456', { options: { timezoneId: 'America/Los_Angeles' } });
      assert(await contextReady(la.page), 'context page renders');
      assert.deepEqual((await rowsOf(la.page)).map(r => r[4]), ['2026-11-06 18:30', '2026-11-06 04:00']);
      await la.context.close();

      const empty = await openContext(browser, 'sessions', { data: { sessions: [], memories: [], projects: [] } });
      assert(await contextReady(empty.page), 'context page renders');
      assert.match(await empty.page.locator('#context-detail').innerText(), /尚無對話紀錄/);
      await empty.context.close();
    });

    await check('context pages stay inside the viewport at desktop, tablet and narrow widths', async () => {
      const longName = 'monorepo-with-a-very-long-name-that-should-not-push-the-layout-sideways';
      const data = contextData();
      data.projects[0].path = 'D:\\workspace\\github\\very-long-organization-name\\monorepo-with-a-long-name\\packages\\' + longName;
      data.memories[0].content = longName + longName;
      const { context, page, errors } = await openContext(browser, 'memories', { data });
      assert(await contextReady(page), 'context page renders');
      for (const width of [1440, 1024, 390]) {
        await page.setViewportSize({ width, height: 900 });
        for (const section of ['memories', 'sessions', 'global', 'project-1', 'project-2', 'chat--456']) {
          await gotoContext(page, section);
          assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${section} overflows horizontally at ${width}`);
          const overflow = await page.locator('#context-detail').evaluate(node => node.scrollWidth - node.clientWidth);
          assert(overflow <= 1, `${section} detail overflows by ${overflow}px at ${width}`);
          await page.screenshot({ path: path.join(output, `context-${section}-${width}.png`), fullPage: true });
        }
        await gotoContext(page, 'project-1');
        await page.locator('#context-writable-toggle').click();
        const dialog = await page.locator('#settings-apply-dialog').boundingBox();
        assert(dialog.x >= 0 && dialog.x + dialog.width <= width + 1, `writable dialog clipped at ${width}`);
        const description = await page.locator('#settings-apply-description').evaluate(node => node.scrollWidth - node.clientWidth);
        assert(description <= 1, `dialog text overflows at ${width}`);
        await page.locator('#cancel-settings-apply').click();
      }
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('brain settings distinguish current session from editable defaults', async () => {
      const { context, page, calls, errors } = await fixture(browser, { config: { ...config, agents: namedAgents('claude-code', 'local-choice') } });
      await page.locator('#brain-indicator').click();
      assert.equal(await page.locator('#brain-current').count(), 1);
      assert.equal(await page.locator('label[for="f-brain.agent"]').innerText(), '預設 Agent');
      await page.waitForFunction(() => document.getElementById('brain-current').textContent === 'cursor / cursor-model');
      assert.equal(await page.locator('[id="f-brain.agent"]').inputValue(), 'claude-code');
      assert.equal(await page.evaluate(() => settingsDirty()), false);
      let snapshot = { ok: true, agent: 'agy', model: null, source: 'session' };
      let fail = false;
      await context.route('**/api/brain', route => fail ? route.abort() : route.fulfill({
        contentType: 'application/json', body: JSON.stringify(snapshot),
      }));
      await page.evaluate(async () => { await refreshBrain(); });
      assert.equal(await page.locator('#brain-current').innerText(), 'agy / 預設模型');
      assert.equal(await page.evaluate(() => settingsDirty()), false);
      await modifyField(page, '[id="f-brain.agent"]', 'local-choice');
      snapshot = { ok: true, agent: 'cursor', model: 'next-model', source: 'session' };
      await page.evaluate(async () => { await refreshBrain(); });
      assert.equal(await page.locator('#brain-current').innerText(), 'cursor / next-model');
      assert.equal(await page.locator('[id="f-brain.agent"]').inputValue(), 'local-choice');
      assert.equal(await page.evaluate(() => settingsDirty()), true);
      fail = true;
      await page.evaluate(() => refreshBrain());
      assert.equal(await page.locator('#brain-current').innerText(), '助理未就緒');
      fail = false;
      snapshot = { ok: true, agent: null, model: null, source: null };
      await page.evaluate(() => refreshBrain());
      assert.equal(await page.locator('#brain-current').innerText(), '助理未就緒');
      snapshot = { ok: true, agent: 'agy', model: 'claude-haiku-5.5', source: 'session' };
      await page.evaluate(() => refreshBrain());
      assert.equal(await page.locator('#brain-current').innerText(), 'agy / claude-haiku-5.5');
      await saveAndApply(page);
      assert.equal(lastConfigCall(calls).body.brain.agent, 'local-choice');
      assert.equal(Object.hasOwn(lastConfigCall(calls).body.brain, 'current'), false);
      await page.setViewportSize({ width: 390, height: 844 });
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      await page.screenshot({ path: path.join(output, 'brain-current-390.png'), fullPage: true });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('live events: no fixed 3-second status polling while connected', async () => {
      const { context, page, reads } = await fixture(browser);
      await page.waitForFunction(() => document.getElementById('shell-runtime')?.textContent === '運行中');
      const before = reads.filter(p => p === '/api/status').length;
      await page.waitForTimeout(3500);
      const after = reads.filter(p => p === '/api/status').length;
      assert.equal(after, before, 'connected stream must not poll /api/status every 3s');
      await context.close();
    });

    await check('live events: inbox topic refreshes badge count', async () => {
      const inbox = { ok: true, enabled: true, pending_count: 0, candidates: [], advice: [] };
      const { context, page } = await fixture(browser, { inbox });
      await page.waitForFunction(() => document.getElementById('inbox-badge')?.hidden === true);
      inbox.pending_count = 3;
      await page.evaluate(() => window.__emitLiveEvent('inbox'));
      await page.waitForFunction(() => document.getElementById('inbox-badge')?.textContent === '3');
      assert.equal(await page.locator('#inbox-badge').innerText(), '3');
      await context.close();
    });

    await check('live events: todos topic refreshes overview list', async () => {
      const liveTodos = [];
      const { context, page } = await fixture(browser);
      await context.route('http://telebrain.test/api/todos**', route => {
        const url = new URL(route.request().url());
        if (url.pathname === '/api/todos/completed') {
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, todos: [] }) });
        }
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            today: '2026-11-06',
            timezone: 'Asia/Taipei',
            todos: liveTodos,
          }),
        });
      });
      await page.goto('http://telebrain.test/?view=overview');
      await page.waitForSelector('#view-overview');
      liveTodos.push({
        id: 99, title: '', content: '事件推送待辦', status: 'open',
        due_at: '2026-11-06', due_date: '2026-11-06'
      });
      await page.evaluate(() => window.__emitLiveEvent('todos'));
      await page.waitForFunction(() => document.body.innerText.includes('事件推送待辦'));
      assert.match(await page.locator('#view-overview').innerText(), /事件推送待辦/);
      await context.close();
    });

    await check('live events: schedules topic refreshes schedule list', async () => {
      const schedules = [];
      const { context, page } = await fixture(browser, { schedules });
      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForSelector('#schedule-list-empty, #schedule-list-items');
      schedules.push(schedule);
      await page.evaluate(() => window.__emitLiveEvent('schedules'));
      await page.waitForSelector('#schedule-list-items button.schedule-item');
      assert.match(await page.locator('#schedule-list-items').innerText(), /測試提醒/);
      await context.close();
    });

    await check('live events: open todo editor keeps typed values on todos event', async () => {
      const { context, page } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');
      const titleBtn = page.locator('#overview-day-list .todo-row .todo-content').first();
      await titleBtn.waitFor();
      await titleBtn.click();
      const dialog = page.locator('#todo-editor-dialog');
      await dialog.waitFor({ state: 'visible' });
      await page.locator('#todo-editor-title-input').fill('編輯中勿覆蓋');
      await page.evaluate(() => window.__emitLiveEvent('todos'));
      await page.waitForTimeout(200);
      assert.equal(await page.locator('#todo-editor-title-input').inputValue(), '編輯中勿覆蓋');
      assert.equal(await dialog.isVisible(), true);
      await context.close();
    });

    await check('live events: disconnect shows banner, fallback polls, reconnect refreshes and stops', async () => {
      const { context, page, reads } = await fixture(browser, { liveFallbackMs: 200 });
      await page.waitForFunction(() => document.getElementById('shell-runtime')?.textContent === '運行中');
      await page.evaluate(() => window.__liveDisconnect());
      await page.waitForFunction(() => document.getElementById('shell-runtime')?.textContent === '連線中斷，重新連線中…');
      assert.equal(await page.evaluate(() => window.__liveFallbackActive()), true);
      const before = reads.filter(p => p === '/api/status').length;
      await page.waitForTimeout(500);
      const mid = reads.filter(p => p === '/api/status').length;
      assert(mid > before, 'fallback poll should refetch while disconnected');
      await page.evaluate(() => window.__liveReconnect());
      await page.waitForFunction(() => document.getElementById('shell-runtime')?.textContent === '運行中');
      assert.equal(await page.evaluate(() => window.__liveFallbackActive()), false);
      const afterReconnect = reads.filter(p => p === '/api/status').length;
      await page.waitForTimeout(500);
      assert.equal(
        reads.filter(p => p === '/api/status').length,
        afterReconnect,
        'fallback poll must stop after reconnect'
      );
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Logs polling follows the section
    await check('shell polling recovers and logs stop on leaving their section', async () => {
      const { context, page, reads } = await fixture(browser);
      await page.locator('[data-tool="schedule"]').click();
      await page.waitForFunction(() => document.getElementById('brain-indicator').textContent.includes('cursor-model'));
      assert.match(await page.locator('#shell-status').innerText(), /運行中/);
      assert.equal(await page.locator('#save').isVisible(), false);
      await page.evaluate(() => {
        window.runtimeAnnouncements = 0;
        new MutationObserver(() => window.runtimeAnnouncements++)
          .observe(document.getElementById('shell-runtime'), { childList: true });
      });
      await page.waitForTimeout(500);
      assert.equal(await page.evaluate(() => window.runtimeAnnouncements), 0);
      await context.route('**/api/status', route => route.fulfill({ status: 500, body: '{}' }));
      await context.route('**/api/brain', route => route.abort());
      await page.evaluate(() => {
        window.__emitLiveEvent('status');
        window.__emitLiveEvent('brain');
      });
      await page.waitForFunction(() => document.getElementById('shell-runtime').textContent === '無法連線');
      assert.match(await page.locator('#brain-indicator').innerText(), /助理未就緒/);
      assert(await page.locator('#view-schedule').isVisible());
      await context.unroute('**/api/status');
      await context.unroute('**/api/brain');
      await page.evaluate(() => {
        window.__emitLiveEvent('status');
        window.__emitLiveEvent('brain');
      });
      await page.waitForFunction(() => document.getElementById('brain-indicator').textContent.includes('cursor-model'));
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="logs"]').click();
      await page.waitForFunction(() => document.getElementById('log-text').textContent === '');
      await page.waitForTimeout(100);
      assert(reads.includes('/api/logs'));
      await page.locator('[data-section="chat"]').click();
      const count = reads.filter(p => p === '/api/logs').length;
      await page.evaluate(() => window.__emitLiveEvent('logs'));
      await page.waitForTimeout(100);
      assert.equal(reads.filter(p => p === '/api/logs').length, count);
      await context.close();
    });

    await check('settings remain usable at desktop, tablet and narrow widths', async () => {
      const { context, page, errors } = await fixture(browser);
      assert.equal(await page.locator('nav.tools [data-tool]').count(), 6);
      assert.equal(await page.locator('#save').isVisible(), false);
      for (const width of [1440, 1024, 390]) {
        await page.setViewportSize({ width, height: 800 });
        for (const selector of ['#brain-indicator', '#shell-status']) {
          const box = await page.locator(selector).boundingBox();
          assert(box.x >= 0 && box.x + box.width <= width + 1, `${selector} clipped at ${width}px`);
          assert(box.width >= 44, `${selector} unusably narrow at ${width}px`);
        }
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `horizontal overflow at ${width}`);
        await page.screenshot({ path: path.join(output, `settings-${width}.png`), fullPage: true });
      }
      await page.setViewportSize({ width: 1280, height: 800 });
      assert.deepEqual(await page.locator('nav.tools [data-tool]').evaluateAll(nodes => nodes.map(e => e.dataset.tool)), ['overview', 'calendar', 'inbox', 'schedule', 'data', 'settings']);
      assert.deepEqual(await page.locator('#view-settings [data-section]').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['ai-overview', 'models', 'agents', 'brain', 'external-ai', 'chat', 'inbox', 'miniapp', 'todo-types', 'system', 'scheduler', 'logs', 'features', 'updates']);
      for (const section of ['ai-overview', 'models', 'agents', 'brain', 'external-ai', 'chat', 'inbox', 'miniapp', 'todo-types', 'system', 'scheduler', 'logs', 'features', 'updates']) {
        await page.locator(`[data-section="${section}"]`).click();
        await page.waitForTimeout(100);
        const missing = await page.locator('input:visible,textarea:visible,select:visible').evaluateAll(nodes => nodes.filter(e => !e.labels?.length && !e.getAttribute('aria-label') && !e.getAttribute('aria-labelledby')).map(e => e.id));
        assert.deepEqual(missing, [], `unlabelled fields in ${section}`);
        await page.screenshot({ path: path.join(output, `${section}-1280.png`), fullPage: true });
      }
      for (const [tool, context, region] of [['data', 'global', '#context-nav'], ['data', 'memories', '#context-detail'], ['data', 'sessions', '#context-detail'], ['schedule', null, '#view-schedule']]) {
        await page.locator(`[data-tool="${tool}"]`).click();
        if (context) {
          await page.locator(`#context-nav [data-context="${context}"]`).click();
          assert(await contextReady(page), `${context} renders`);
        }
        await page.waitForTimeout(100);
        assert.match(await page.locator(region).innerText(), /尚無|還沒有|目前沒有/);
        assert.equal(await page.locator(`[data-tool="${tool}"]`).getAttribute('aria-current'), 'page');
      }
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="system"]').click();
      const before = await page.locator('.top-bar').boundingBox();
      await page.locator('#view-settings .main-body').evaluate(e => { e.scrollTop = e.scrollHeight; });
      assert.deepEqual(await page.locator('.top-bar').boundingBox(), before);
      assert.deepEqual(errors, []);
      await context.close();
    });
    if (process.argv.includes('--layout')) return;

    await check('setup token step checks the format as it is typed and blocks the next step', async () => {
      const { context, page, calls, errors } = await openSetup(browser);
      assert.equal(await page.locator('#simple-setup h1').innerText(), '把 telebrain 接上你的 Telegram');
      await toTokenStep(page);
      const token = page.locator('[id="f-chat.token"]');
      const hint = page.locator('#setup-token-hint');
      assert.equal(await hint.innerText(), '貼上後就能進行下一步。');
      assert.equal(await page.locator('#setup-next').isDisabled(), true);
      assert.equal(await token.getAttribute('aria-describedby'), 'setup-token-hint');
      await token.fill('abc');
      assert.equal(await hint.innerText(), '格式看起來不對，應該是「數字:英數字」，請整串複製。');
      assert.equal(await hint.evaluate(e => getComputedStyle(e).color), 'rgb(180, 35, 24)');
      assert.equal(await page.locator('#setup-next').isDisabled(), true);
      await token.fill(setupToken);
      assert.equal(await hint.innerText(), '格式正確。');
      assert.equal(await hint.evaluate(e => getComputedStyle(e).color), 'rgb(21, 128, 61)');
      assert.equal(await page.locator('#setup-next').isDisabled(), false);
      assert.equal(calls.filter(c => c.path === '/settings/api/setup/detect').length, 0, 'typing does not call Telegram');
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('setup detection lists chats and picking one fills the ids read-only', async () => {
      const { context, page, calls, state, errors } = await openSetup(browser);
      state.detect.delay = 300;
      await toChatsStep(page);
      await page.locator('#setup-detect').click();
      assert.equal(await page.locator('#setup-detect').innerText(), '偵測中…');
      assert.equal(await page.locator('#setup-detect').isDisabled(), true);
      await page.locator('#setup-results').waitFor();
      const posts = calls.filter(c => c.path === '/settings/api/setup/detect');
      assert.equal(posts.length, 1);
      assert.deepEqual(posts[0].body, { token: setupToken });
      assert.equal(await page.locator('#setup-detect').innerText(), '重新偵測');
      assert.equal(await page.locator('#setup-results legend').innerText(), '偵測到 2 個對話，選要當主場的那個');
      const options = await page.locator('#setup-results label').evaluateAll(nodes => nodes.map(n => n.innerText.split('\n').map(s => s.trim()).filter(Boolean)));
      assert.deepEqual(options, [
        ['Power（你的私訊）', '私訊 · 管理員 ID 10000001'],
        ['家', '群組 · ID -100200300 · 由 Power 傳送，會一併填入管理員'],
      ]);
      assert.equal(await page.locator('#setup-ids').isVisible(), false, 'ids stay hidden until a chat is picked');
      const admin = page.locator('[id="f-chat.admin_id"]');
      const group = page.locator('[id="f-chat.group_id"]');

      await page.locator('#setup-results input[type=radio]').nth(0).check();
      assert.equal(await admin.inputValue(), '10000001');
      assert.equal(await group.inputValue(), '');
      assert.equal(await admin.evaluate(e => e.readOnly), true);
      assert.equal(await group.evaluate(e => e.readOnly), true);
      assert.equal(await page.locator('#setup-next').isDisabled(), false);

      await page.locator('#setup-results input[type=radio]').nth(1).check();
      assert.equal(await admin.inputValue(), '10000001');
      assert.equal(await group.inputValue(), '-100200300');
      assert.equal(await page.locator('#setup-ids').isVisible(), true);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('changing the token drops detection results made for the previous token', async () => {
      const otherToken = '987654321:BBGsecret_other-token_9876543210zz';
      const { context, page, calls, state, errors } = await openSetup(browser);
      const token = page.locator('[id="f-chat.token"]');
      await toChatsStep(page);
      await page.locator('#setup-detect').click();
      await page.locator('#setup-results input[type=radio]').nth(1).check();
      assert.equal(await page.locator('#setup-next').isDisabled(), false);
      await page.locator('#setup-back').click();
      await token.fill(otherToken);
      assert.equal(await page.locator('#setup-results').count(), 0, 'results are dropped');
      assert.equal(await page.locator('[id="f-chat.admin_id"]').inputValue(), '');
      assert.equal(await page.locator('[id="f-chat.group_id"]').inputValue(), '');
      await nextStep(page);
      assert.equal(await page.locator('#setup-next').isDisabled(), true, 'cannot go on with the old pick');
      assert.equal(await page.locator('#setup-detect').innerText(), '偵測');

      state.detect.delay = 500;
      calls.length = 0;
      await page.locator('#setup-detect').click();
      assert.deepEqual(calls.filter(c => c.path === '/settings/api/setup/detect').map(c => c.body), [{ token: otherToken }]);
      await page.locator('#setup-back').click();
      await token.fill(setupToken);
      await page.waitForFunction(() => !document.getElementById('setup-detect').disabled);
      await nextStep(page);
      assert.equal(await page.locator('#setup-results').count(), 0, 'a response for the previous token is discarded');
      assert.equal(await page.locator('#setup-detect-message').isHidden(), true);
      assert.equal(await page.locator('[id="f-chat.admin_id"]').inputValue(), '');
      assert.equal(await page.locator('#setup-next').isDisabled(), true);
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('setup detection reports empty results and failures in step two', async () => {
      const { context, page, state, errors } = await openSetup(browser);
      await toChatsStep(page);
      state.detect.body = { ok: true, bot: { username: 'my_bot' }, chats: [] };
      await page.locator('#setup-detect').click();
      await page.locator('#setup-detect-message').filter({ hasText: '還沒收到任何訊息' }).waitFor();
      assert.match(await page.locator('#setup-detect-message').innerText(), /再按一次「偵測」/);
      assert.equal(await page.locator('#setup-detect').innerText(), '偵測');
      assert.equal(await page.locator('#setup-results').count(), 0);

      state.detect.status = 400;
      state.detect.body = { ok: false, error: 'Bot token 無效，請到 @BotFather 確認' };
      await page.locator('#setup-detect').click();
      await page.locator('#setup-detect-message').filter({ hasText: 'Bot token 無效，請到 @BotFather 確認' }).waitFor();
      assert.equal(await page.locator('#setup-detect-message').getAttribute('role'), 'alert');
      assert.equal(await page.locator('[id="f-chat.token"]').inputValue(), setupToken, 'input is kept');

      state.detect.status = 409;
      state.detect.body = { ok: false, error: 'bot 正在執行，偵測只在首次設定時可用' };
      await page.locator('#setup-detect').click();
      await page.locator('#setup-detect-message').filter({ hasText: 'bot 正在執行' }).waitFor();

      state.detect.abort = true;
      await page.locator('#setup-detect').click();
      await page.locator('#setup-detect-message').filter({ hasText: '無法連線' }).waitFor();
      assert.equal(await page.locator('#setup-detect').isDisabled(), false, 'detection can be retried');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('setup manual entry unlocks the ids and an empty home group uses the admin id', async () => {
      const { context, page } = await openSetup(browser);
      const admin = page.locator('[id="f-chat.admin_id"]');
      const group = page.locator('[id="f-chat.group_id"]');
      await toChatsStep(page);
      assert.equal(await page.locator('#setup-manual').innerText(), '我想手動填寫');
      await page.locator('#setup-manual').click();
      assert.equal(await page.locator('#setup-manual').innerText(), '改用偵測');
      assert.equal(await page.locator('#setup-ids').isVisible(), true);
      assert.equal(await admin.evaluate(e => e.readOnly), false);
      assert.equal(await group.evaluate(e => e.readOnly), false);
      await admin.fill('42');
      assert.equal(await page.locator('#setup-next').isDisabled(), false);
      assert.deepEqual(await page.evaluate(() => { const c = collect().chat; return { group_id: c.group_id, admin_id: c.admin_id, allowed: c.allowed }; }), { group_id: 42, admin_id: 42, allowed: { 42: { user_ids: [42], require_mention: false } } });
      await group.fill('-100123');
      assert.deepEqual(await page.evaluate(() => { const c = collect().chat; return { group_id: c.group_id, allowed: c.allowed }; }), { group_id: -100123, allowed: { '-100123': { user_ids: [42], require_mention: false } } });
      await admin.fill('-5');
      assert.equal(await page.locator('#setup-next').isDisabled(), true, 'admin id must be digits');
      await admin.fill('42');
      await group.fill('');
      await page.locator('#setup-manual').click();
      assert.equal(await page.locator('#setup-ids').isVisible(), false);
      assert.equal(await admin.inputValue(), '', 'leaving manual entry clears typed ids');
      await context.close();
    });

    // spectra-scenario: go-inbox-advice / Setup reports limited inbox support
    await check('setup brain step lists the four brains, shakes hands with the preselected one and guides a missing one', async () => {
      const { context, page, calls, state, errors } = await openSetup(browser, { state: { installed: ['claude-code', 'agy', 'codex'] } });
      const step = page.locator('#setup-brain');
      await page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      assert.deepEqual(await page.locator('#setup-brain-list [data-brain]').evaluateAll(nodes => nodes.map(n => [n.dataset.brain, n.querySelector('.setup-brain-state').textContent])),
        [['claude-code', '已安裝'], ['cursor', '未安裝'], ['agy', '已安裝'], ['codex', '已安裝']]);
      // spectra-scenario: go-agent-backends / Wizard and AI Provider section
      assert.doesNotMatch(await step.innerText(), /kiro/i);
      assert.deepEqual(await page.locator('#setup-brain-list [data-brain]').evaluateAll(nodes => nodes.map(n => [n.dataset.brain, n.querySelector('.setup-brain-limit')?.textContent || ''])), Object.entries(LIMIT_TEXTS));
      assert.equal(await page.locator('#setup-brain-list input[value="claude-code"]').isChecked(), true);
      assert.deepEqual(calls.filter(c => c.path === '/settings/api/setup/agents/check').map(c => c.body), [{ profile: 'claude-code' }]);
      assert.match(await page.locator('#setup-brain-status').innerText(), /握手成功/);
      assert.equal(await page.locator('#setup-brain-guide').isVisible(), false);
      assert.equal(await page.locator('#setup-brain-recheck').isVisible(), false);
      assert.equal(await step.locator('input:not([type=radio]), select, textarea').count(), 0, 'the step asks for no model or effort');
      assert.ok(await page.evaluate(() => document.getElementById('setup-brain').compareDocumentPosition(document.getElementById('setup-step-1')) & Node.DOCUMENT_POSITION_FOLLOWING), 'the brain step comes before the bot token step');

      await page.locator('#setup-brain-list input[value="cursor"]').check();
      const guide = page.locator('#setup-brain-guide');
      await guide.waitFor();
      assert.deepEqual(await guide.locator('code').allInnerTexts(), ["irm 'https://cursor.com/install?win32=true' | iex", 'agent --version', 'agent login']);
      assert.equal(await guide.locator('a[href="https://cursor.com/docs/cli/installation"]').getAttribute('rel'), 'noopener noreferrer');
      assert.equal(await guide.locator('img').count(), 0);
      assert.match(await guide.innerText(), /重新開啟/);
      assert.match(await page.locator('#setup-brain-status').innerText(), /找不到指令 agent/);
      assert.equal(calls.filter(c => c.path === '/settings/api/setup/agents/check').length, 1, 'a missing brain gets no handshake');
      await page.evaluate(() => {
        window.__copied = [];
        Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async text => { window.__copied.push(text); } } });
      });
      await guide.locator('button[aria-label="複製"]').first().click();
      await guide.locator('button[aria-label="已複製"]').waitFor();
      assert.deepEqual(await page.evaluate(() => window.__copied), ["irm 'https://cursor.com/install?win32=true' | iex"]);

      state.installed = ['claude-code', 'cursor', 'agy', 'codex'];
      await page.locator('#setup-brain-recheck').click();
      await page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      assert.equal(await page.locator('#setup-brain-list input[value="cursor"]').isChecked(), true, 'the choice survives a re-check');
      assert.equal(await guide.isVisible(), false);
      assert.deepEqual(calls.filter(c => c.path === '/settings/api/setup/agents/check').map(c => c.body.profile), ['claude-code', 'cursor']);

      const guides = await page.evaluate(() => Object.entries(BRAIN_GUIDES).map(([profile, g]) => [profile, g.install.length + g.login.length, g.links.every(l => l.url.startsWith('https://')) && g.links.length > 0, g.login.some(s => s.command) && g.install.some(s => s.command)]));
      assert.deepEqual(guides.map(g => g[0]), ['claude-code', 'cursor', 'agy', 'codex']);
      for (const [profile, steps, hasLinks, hasCommand] of guides) {
        assert.ok(steps >= 3 && steps <= 5, profile + ' has ' + steps + ' steps');
        assert.ok(hasLinks && hasCommand, profile + ' links its official page and gives a command');
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('setup brain handshake failure shows the reason, does not block, and the chosen brain is saved', async () => {
      const { context, page, calls, state, errors } = await openSetup(browser, { state: { installed: ['claude-code', 'codex'], checks: { codex: { passed: false, reason: '握手失敗：codex --version: exit status 1' } } } });
      await page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      await page.locator('#setup-brain-list input[value="codex"]').check();
      await page.locator('#setup-brain-status[data-state="failed"]').waitFor();
      assert.match(await page.locator('#setup-brain-status').innerText(), /exit status 1.*仍可繼續/);
      assert.deepEqual(await page.locator('#setup-brain-guide code').allInnerTexts(), ['powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"', 'codex login', 'codex login status']);
      assert.equal(await page.locator('#setup-brain-recheck').isVisible(), true);

      await toStartStep(page, 0);
      await page.locator('#setup-start').click();
      await page.locator('#setup-starting').waitFor();
      const saved = calls.find(c => c.path === '/settings/api/setup/start').body;
      assert.equal(saved.brain.agent, 'codex');
      assert.equal(saved.brain.model, null);
      assert.equal(saved.brain.effort, null);
      assert.deepEqual(saved.agents.codex, { model: null, effort: null, enabled: true, provider_id: 5, good_at: '' });
      assert.deepEqual(errors, []);
      await context.close();

      const preset = await openSetup(browser, { config: { ...blankConfig, brain: { agent: 'main', model: 'opus', effort: 'high' }, agents: { main: { provider_id: 1, model: 'opus', effort: 'high', enabled: false, good_at: 'x' } } } });
      await preset.page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      await preset.page.locator('#setup-brain-list input[value="cursor"]').check();
      await preset.page.locator('#setup-brain-list input[value="claude-code"]').check();
      const chosen = await preset.page.evaluate(() => { const c = collect(); return { brain: [c.brain.agent, c.brain.model, c.brain.effort], main: c.agents.main }; });
      assert.deepEqual(chosen.brain, ['main', null, null], 'the agent of the profile is reused with no model or effort');
      assert.deepEqual(chosen.main, { model: null, effort: null, enabled: true, provider_id: 1, good_at: 'x' });
      await preset.context.close();
    });

    await check('setup brain ignores the answer of an earlier choice and offers a re-check when detection fails', async () => {
      const slow = await openSetup(browser, { state: { installed: ['claude-code', 'agy'], checks: { agy: { passed: false, reason: '握手逾時：agy', delay: 400 } } } });
      await slow.page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      await slow.page.locator('#setup-brain-list input[value="agy"]').check();
      await slow.page.locator('#setup-brain-status[data-state="running"]').waitFor();
      const answered = slow.page.waitForResponse(response => response.url().endsWith('/settings/api/setup/agents/check') && response.request().postDataJSON().profile === 'agy');
      await slow.page.locator('#setup-brain-list input[value="claude-code"]').check();
      await answered;
      await slow.page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      await slow.page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
      assert.equal(await slow.page.locator('#setup-brain-status').getAttribute('data-state'), 'passed', 'the late agy answer is dropped');
      assert.equal(await slow.page.locator('#setup-brain-guide').isVisible(), false);
      await slow.context.close();

      const broken = await openSetup(browser, { state: { detectionFails: true } });
      await broken.page.locator('#setup-brain-status[data-state="failed"]').waitFor();
      assert.match(await broken.page.locator('#setup-brain-status').innerText(), /無法檢查.*仍可繼續/);
      await nextStep(broken.page);
      await broken.page.locator('#setup-step-1').waitFor();
      await broken.page.locator('#setup-back').click();
      broken.state.detectionFails = false;
      await broken.page.locator('#setup-brain-recheck').click();
      await broken.page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      assert.equal(await broken.page.locator('#setup-brain-list [data-brain]').count(), 4);
      await broken.context.close();
    });
    // spectra-scenario: setup-wizard / Private chat as home
    await check('setup save and start sends one start request without a dialog and waits for the running console', async () => {
      const { context, page, calls, state, errors } = await openSetup(browser);
      await toStartStep(page, 1);
      assert.deepEqual(await page.locator('#setup-summary > div').evaluateAll(rows => rows.map(r => [r.querySelector('dt').textContent, r.querySelector('dd').textContent])),
        [['助理', 'Claude Code'], ['Bot', '@my_bot'], ['主場', '家'], ['管理員 ID', '10000001']]);
      state.start.body = { ok: false, error: '無法啟動' };
      await page.locator('#setup-start').click();
      await page.locator('#banner.error').waitFor();
      assert.match(await page.locator('#banner').innerText(), /啟動失敗：無法啟動/);
      assert.equal(await page.locator('#setup-done').isVisible(), false);
      assert.equal(await page.locator('#setup-starting').isVisible(), false);
      assert.deepEqual(await visibleStepCards(page), ['setup-step-start']);
      assert.equal(await page.locator('#setup-start').isDisabled(), false, 'start can be retried');
      assert.equal(await page.locator('[id="f-chat.token"]').inputValue(), setupToken);

      assert.deepEqual(calls.filter(c => c.path.startsWith('/settings/api/') && !['/settings/api/setup/detect', '/settings/api/setup/agents/check'].includes(c.path)).map(c => `${c.method} ${c.path}`), ['POST /settings/api/setup/start'], 'nothing else writes the settings');
      assert.deepEqual(calls.find(c => c.path === '/settings/api/setup/start').body.chat, { platform: 'telegram', token: setupToken, admin_id: 10000001, group_id: -100200300, home_thread_id: null, allowed: { '-100200300': { user_ids: [10000001], require_mention: false } } });

      state.start.body = { ok: true };
      state.start.delay = 300;
      calls.length = 0;
      await page.locator('#setup-start').click();
      assert.equal(await page.locator('#setup-start').innerText(), '啟動中…');
      await page.locator('#setup-starting').waitFor();
      assert.deepEqual(calls.map(c => `${c.method} ${c.path}`), ['POST /settings/api/setup/start']);
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), false, 'no apply confirmation in first-run');
      // 執行中的控制台還沒回應：停在啟動步驟
      assert.deepEqual(await startingStep(page), { current: 'start', waiting: '啟動中…', problem: false });
      assert.equal(await page.locator('#setup-done').isVisible(), false);
      assert.deepEqual(await visibleStepCards(page), []);
      assert.equal(await page.locator('#setup-start').isVisible(), false);
      assert.equal(await page.locator('[data-tool="overview"]').isDisabled(), true);
      assert.deepEqual(errors, []);
      await context.close();

      const dm = await openSetup(browser);
      await toStartStep(dm.page, 0);
      assert.match(await dm.page.locator('#setup-summary').innerText(), /和 bot 的私訊/);
      await dm.page.locator('#setup-start').click();
      await dm.page.locator('#setup-starting').waitFor();
      assert.deepEqual(dm.calls.find(c => c.path === '/settings/api/setup/start').body.chat.allowed, { 10000001: { user_ids: [10000001], require_mention: false } });
      assert.equal(dm.calls.find(c => c.path === '/settings/api/setup/start').body.chat.group_id, 10000001);
      await dm.context.close();
    });

    await check('setup moves to the running console and shows the actual port when the server picked another', async () => {
      const saved = { ...config, mcp: { host: '127.0.0.1', port: 8766 } };
      let stored = null;
      const { context, page, calls, errors } = await openSetup(browser, { state: { start: { status: 200, body: { ok: true, mcp_port: 8766 }, delay: 0 } }, runningOrigin: 'http://telebrain.test:8766', runningConfig: saved, storedConfig: () => stored, probeMs: 30 });
      await toStartStep(page, 0);
      stored = saved;
      await page.locator('#setup-start').click();
      await page.waitForURL(url => url.port === '8766' && url.searchParams.get('setup') === 'inbox');
      await page.locator('#inbox-setup').waitFor();
      assert.equal(new URL(page.url()).searchParams.get('from_port'), '8765');
      await page.locator('#inbox-setup-skip').click();
      await page.locator('#setup-done-next').waitFor();
      assert.equal(new URL(page.url()).searchParams.get('setup'), 'done');
      assert.equal(new URL(page.url()).searchParams.get('from_port'), '8765');
      assert.equal(await page.locator('#setup-done-url').innerText(), 'http://telebrain.test:8766');
      assert.equal(await page.locator('#setup-done-port').innerText(), '8765 被其他程式占用，已改用 8766。之後請用上面的網址。');
      assert.equal(await page.locator('#setup-done-card-title').innerText(), '設定完成');
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), false);
      assert.deepEqual(calls.filter(c => c.path === '/settings/api/setup/start').length, 1);
      assert.equal((await context.cookies()).filter(c => c.name === 'telebrain_setup').length, 0, 'finished setup keeps no progress');

      await page.reload();
      await page.locator('#setup-done-next').waitFor();
      await page.locator('#setup-go-overview').click();
      await page.locator('#view-overview').waitFor();
      assert.equal(new URL(page.url()).searchParams.get('setup'), null);
      await page.locator('[data-tool="settings"]').click();
      assert.equal(await page.locator('#setup-done').isVisible(), false);
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), true);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('save and start follows the new port and stays on the start step until startup completes', async () => {
      const saved = { ...config, mcp: { host: '127.0.0.1', port: 8766 } };
      let stored = null;
      let complete = false;
      let polls = 0;
      const { context, page, errors } = await openSetup(browser, { state: { start: { status: 200, body: { ok: true, mcp_port: 8766 }, delay: 0 } }, runningOrigin: 'http://telebrain.test:8766', runningConfig: saved, storedConfig: () => stored, probeMs: 30,
        runningStatus: () => { polls++; return { startup_complete: complete }; } });
      await toStartStep(page, 0);
      stored = saved;
      await page.locator('#setup-start').click();
      await page.waitForURL(url => url.port === '8766' && url.searchParams.get('setup') === 'starting');
      await page.locator('#setup-starting').waitFor();
      // 狀態回報 running 但啟動未完成：問了好幾次仍停在啟動步驟
      const before = polls;
      await page.waitForFunction(() => !!document.getElementById('setup-starting'));
      for (let waited = 0; polls < before + 5 && waited < 100; waited++) await page.waitForTimeout(30);
      assert(polls >= before + 5, `the status was asked ${polls - before} more times`);
      assert.deepEqual(await startingStep(page), { current: 'start', waiting: '啟動中…', problem: false });
      assert.equal(await page.locator('#inbox-setup').isVisible(), false);
      assert.equal(await page.locator('#form').isVisible(), false);
      await page.screenshot({ path: path.join(output, 'setup-starting-1280.png'), fullPage: true });
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), false);
      assert.equal(await page.locator('[data-tool="overview"]').isDisabled(), true);
      await page.evaluate(() => window.__emitLiveEvent('settings'));
      await page.waitForTimeout(100);
      assert.equal(new URL(page.url()).searchParams.get('setup'), 'starting');
      assert.equal(await page.locator('#setup-starting').isVisible(), true);

      complete = true;
      await page.locator('#inbox-setup').waitFor();
      assert.equal(new URL(page.url()).searchParams.get('setup'), 'inbox');
      assert.equal(new URL(page.url()).searchParams.get('from_port'), '8765');
      assert.equal(await page.locator('#setup-starting').isVisible(), false);
      assert.equal(await page.locator('[data-tool="overview"]').isDisabled(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('a failed start stays on the start step with the reason', async () => {
      const { context, page, state, errors } = await openSetup(browser);
      await toStartStep(page, 0);
      state.start = { status: 200, body: { ok: false, error: 'bot token 驗證失敗：getMe: 401 Unauthorized' }, delay: 400 };
      await page.locator('#setup-start').click();
      assert.equal(await page.locator('#setup-start').innerText(), '啟動中…');
      assert.equal(await page.locator('#banner.error').count(), 0, 'no verdict yet');
      await page.locator('#banner.error').waitFor();
      assert.equal(await page.locator('#banner').innerText(), '啟動失敗：bot token 驗證失敗：getMe: 401 Unauthorized');
      assert.deepEqual(await visibleStepCards(page), ['setup-step-start']);
      assert.equal(await page.locator('#setup-start').innerText(), '儲存並啟動');
      assert.equal(await page.locator('#setup-starting').isVisible(), false);
      assert.equal(new URL(page.url()).origin, 'http://telebrain.test');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: setup-wizard / Resume after closing
    await check('a refused start returns to the start step with the reason after a reload and keeps everything but the token', async () => {
      const { context, page, calls, state, errors } = await openSetup(browser, { state: { installed: ['claude-code', 'codex'] } });
      await page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      await page.locator('#setup-brain-list input[value="codex"]').check();
      await toStartStep(page, 1);
      const summary = () => page.locator('#setup-summary > div').evaluateAll(rows => rows.map(r => [r.querySelector('dt').textContent, r.querySelector('dd').textContent]));
      const before = await summary();
      const reason = '主場聊天檢查失敗（確認聊天 ID 正確）：getChat: Bad Request: chat not found';
      state.start.body = { ok: false, error: reason };
      await page.locator('#setup-start').click();
      await page.locator('#banner.error').waitFor();
      const cookies = (await context.cookies()).filter(c => c.name === 'telebrain_setup');
      assert.equal(decodeURIComponent(cookies[0].value).includes(setupToken.split(':')[1]), false, 'the token is not stored');

      for (const round of ['first reload', 'second reload']) {
        await page.reload();
        await page.locator('#setup-resume').waitFor();
        await page.locator('#banner.error').waitFor();
        assert.deepEqual(await visibleStepCards(page), ['setup-step-start'], round);
        assert.equal(await page.locator('#banner').innerText(), '啟動失敗：' + reason, round);
        assert.deepEqual(await summary(), before, round);
        assert.deepEqual(await page.evaluate(() => { const c = collect(); return [c.brain.agent, c.chat.admin_id, c.chat.group_id, c.chat.token]; }), ['codex', 10000001, -100200300, ''], round);
        assert.equal(await page.locator('#setup-start').isDisabled(), true, 'the token must be pasted again');
        assert.match(await page.locator('#setup-resume').innerText(), /bot token 不會存在瀏覽器.*按「Bot」旁的「修改」重新貼上/);
      }
      await page.screenshot({ path: path.join(output, 'setup-refused-reload-1280.png'), fullPage: true });

      await page.locator('#setup-summary [data-edit="token"]').click();
      await page.locator('[id="f-chat.token"]').fill(setupToken);
      await nextStep(page);
      await nextStep(page);
      assert.deepEqual(await summary(), before);
      state.start.body = { ok: true };
      calls.length = 0;
      await page.locator('#setup-start').click();
      await page.locator('#setup-starting').waitFor();
      assert.equal(calls[0].body.chat.token, setupToken);
      assert.equal((await context.cookies()).filter(c => c.name === 'telebrain_setup').length, 0);
      assert.deepEqual(errors, []);
      await context.close();

      // 離開啟動步驟之後重新整理：照一般續填停在 bot token 步驟，不再顯示舊原因
      const moved = await openSetup(browser);
      await toStartStep(moved.page, 0);
      moved.state.start.body = { ok: false, error: reason };
      await moved.page.locator('#setup-start').click();
      await moved.page.locator('#banner.error').waitFor();
      await moved.page.locator('#setup-back').click();
      await moved.page.reload();
      await moved.page.locator('#setup-resume').waitFor();
      assert.deepEqual(await visibleStepCards(moved.page), ['setup-step-1']);
      assert.equal(await moved.page.locator('#banner.error').count(), 0);
      assert.deepEqual(moved.errors, []);
      await moved.context.close();
    });

    await check('a console that never answers after the apply says where to look', async () => {
      const { context, page, errors } = await openSetup(browser, { probeMs: 10 });
      await toStartStep(page, 0);
      await page.locator('#setup-start').click();
      await page.locator('#setup-starting-problem').waitFor();
      assert.match(await page.locator('#setup-starting-problem').innerText(), /連不上 telebrain，請看系統匣的訊息或日誌。/);
      assert.equal(new URL(await page.locator('#setup-starting-link').getAttribute('href')).origin, 'http://telebrain.test:8765');
      assert.deepEqual(await startingStep(page), { current: 'start', waiting: null, problem: true });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('the start step reports a console that stops answering and goes on when it returns', async () => {
      let answer = { startup_complete: false };
      const { context, page, errors } = await openSetup(browser, { runningOrigin: 'http://telebrain.test:8766', runningConfig: config, probeMs: 20, runningStatus: () => answer });
      await page.goto('http://telebrain.test:8766/?view=settings&setup=starting');
      await page.locator('#setup-starting').waitFor();
      assert.deepEqual(await startingStep(page), { current: 'start', waiting: '啟動中…', problem: false });
      answer = null;
      await page.locator('#setup-starting-problem').waitFor();
      assert.deepEqual(await startingStep(page), { current: 'start', waiting: '啟動中…', problem: true });
      answer = { startup_complete: false };
      await page.locator('#setup-starting-problem').waitFor({ state: 'hidden' });
      answer = { startup_complete: true };
      await page.locator('#inbox-setup').waitFor();
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('setup wizard hides the first-run notice and keeps the unreadable-settings one', async () => {
      const fresh = await openSetup(browser, { notice: '尚未建立設定，填好後按儲存即可' });
      assert.equal(await fresh.page.locator('#banner').isVisible(), false);
      await fresh.context.close();
      const broken = await openSetup(browser, { notice: '設定讀不到，填好後按儲存會建立新的設定' });
      assert.match(await broken.page.locator('#banner').innerText(), /設定讀不到/);
      await broken.context.close();
    });

    // spectra-scenario: setup-wizard / Steps in order
    await check('setup wizard shows one step at a time under the step bar', async () => {
      const { context, page, errors } = await openSetup(browser);
      await page.locator('#setup-brain-list input:checked').waitFor();
      assert.deepEqual(await page.locator('#setup-steps li').evaluateAll(items => items.map(i => [i.dataset.step, i.textContent, i.dataset.state])),
        [['provider', '1. 選擇 AI Provider', 'current'], ['token', '2. Bot token', 'todo'], ['chats', '3. 找聊天', 'todo'], ['start', '4. 啟動', 'todo'], ['inbox', '5. 收件匣', 'todo']]);
      assert.deepEqual(await visibleStepCards(page), ['setup-brain']);
      assert.equal(await page.locator('#setup-back').isVisible(), false);
      assert.equal(await page.locator('#setup-start').isVisible(), false);
      await assertNoWayToAdvanced(page, 'provider');

      await nextStep(page);
      assert.deepEqual(await visibleStepCards(page), ['setup-step-1']);
      assert.equal(await page.locator('#setup-next').isDisabled(), true, 'the token comes first');
      await page.locator('[id="f-chat.token"]').fill('not-a-token');
      assert.equal(await page.locator('#setup-next').isDisabled(), true);
      await assertNoWayToAdvanced(page, 'token');
      await page.locator('[id="f-chat.token"]').fill(setupToken);
      await nextStep(page);
      assert.deepEqual(await visibleStepCards(page), ['setup-step-2']);
      await assertNoWayToAdvanced(page, 'chats');
      await page.locator('#setup-detect').click();
      await page.locator('#setup-results input[type=radio]').nth(1).check();
      await nextStep(page);
      assert.deepEqual(await visibleStepCards(page), ['setup-step-start']);
      await assertNoWayToAdvanced(page, 'start');
      assert.equal(await page.locator('#setup-next').isVisible(), false);
      assert.deepEqual(await page.locator('#setup-steps li').evaluateAll(items => items.map(i => i.dataset.state)), ['done', 'done', 'done', 'current', 'todo']);
      await page.locator('#setup-summary [data-edit="provider"]').click();
      assert.deepEqual(await visibleStepCards(page), ['setup-brain']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('the top tabs are disabled while the wizard is open and no view leads out of it', async () => {
      const { context, page, errors } = await openSetup(browser);
      await page.locator('#setup-brain-list input:checked').waitFor();
      const tabs = () => page.locator('nav.tools [data-tool]').evaluateAll(buttons => buttons.map(b => [b.disabled, b.title, getComputedStyle(b).opacity]));
      const locked = await tabs();
      assert.equal(locked.length, 6);
      for (const [disabled, title, opacity] of locked) {
        assert.equal(disabled, true);
        assert.equal(title, '完成設定後可用');
        assert(Number(opacity) < 1, 'a disabled tab looks greyed out');
      }
      assert.deepEqual(await page.locator('#brain-indicator').evaluate(b => [b.disabled, b.title]), [true, '完成設定後可用']);

      const assertInWizard = async where => {
        await page.locator('#setup-brain').waitFor();
        assert.deepEqual(await visibleStepCards(page), ['setup-brain'], where);
        assert.equal(await page.locator('[data-tool-panel]:visible').evaluateAll(panels => panels.map(p => p.dataset.toolPanel).join()), 'settings', where);
        assert.equal(new URL(page.url()).searchParams.get('view'), 'settings', where);
      };
      for (const tool of ['overview', 'calendar', 'inbox', 'schedule', 'data']) {
        await page.locator(`[data-tool="${tool}"]`).evaluate(button => button.click());
        await page.evaluate(name => showTool(name), tool);
        await assertInWizard(`after asking for ${tool}`);
      }
      for (const query of ['?view=overview', '?view=calendar', '?view=inbox&section=advice-1', '?view=schedule', '?view=data&section=memories', '?view=settings&section=brain', '?view=status', '?view=logs']) {
        await page.goto('http://telebrain.test/' + query);
        await page.locator('#setup-brain-list input:checked').waitFor();
        await assertInWizard(query);
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('a tab pressed before the settings arrive still ends in the wizard', async () => {
      const { context, page, errors } = await openSetup(browser);
      let release;
      const gate = new Promise(resolve => { release = resolve; });
      await context.route('http://telebrain.test/settings/api/config', async route => {
        await gate;
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ config: blankConfig, source: 'template' }) });
      });
      await page.goto('http://telebrain.test/?view=settings');
      await page.locator('[data-tool="calendar"]').click();
      assert.equal(await page.locator('#view-calendar').isVisible(), true, 'the settings have not arrived yet');
      release();
      await page.locator('#setup-brain-list input:checked').waitFor();
      assert.deepEqual(await visibleStepCards(page), ['setup-brain']);
      assert.equal(await page.locator('#view-calendar').isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('the top tabs work once the first setup is saved', async () => {
      const { context, page, errors } = await fixture(browser);
      const tabs = await page.locator('nav.tools [data-tool]').evaluateAll(buttons => buttons.map(b => [b.disabled, b.title]));
      assert.deepEqual(tabs, Array(6).fill([false, '']));
      assert.deepEqual(await page.locator('#brain-indicator').evaluate(b => [b.disabled, b.title]), [false, '']);
      await page.locator('[data-tool="calendar"]').click();
      await page.locator('#view-calendar').waitFor();
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('leaving the AI Provider step with a provider that is not installed asks first', async () => {
      const { context, page, errors } = await openSetup(browser);
      await page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      await page.locator('#setup-brain-list input[value="agy"]').check();
      await page.locator('#setup-next').click();
      const dialog = page.locator('#settings-apply-overlay');
      await dialog.waitFor();
      assert.equal(await page.locator('#settings-apply-title').innerText(), 'Antigravity 還沒安裝');
      assert.match(await page.locator('#settings-apply-description').innerText(), /啟動後助理無法回覆/);
      await page.locator('#cancel-settings-apply').click();
      assert.equal(await dialog.isVisible(), false);
      assert.deepEqual(await visibleStepCards(page), ['setup-brain']);
      await page.locator('#setup-next').click();
      await page.locator('#confirm-settings-apply').click();
      assert.deepEqual(await visibleStepCards(page), ['setup-step-1']);
      assert.equal(await page.evaluate(() => collect().brain.agent), 'agy');

      await page.locator('#setup-back').click();
      await page.locator('#setup-brain-list input[value="claude-code"]').check();
      await nextStep(page);
      assert.equal(await dialog.isVisible(), false, 'an installed provider is not asked about');
      assert.deepEqual(await visibleStepCards(page), ['setup-step-1']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('setup resumes after the page is opened again on another port without keeping the token', async () => {
      const first = await openSetup(browser, { state: { installed: ['claude-code', 'codex'] } });
      await first.page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      await first.page.locator('#setup-brain-list input[value="codex"]').check();
      await toChatsStep(first.page);
      await first.page.locator('#setup-detect').click();
      await first.page.locator('#setup-results input[type=radio]').nth(1).check();
      const cookies = (await first.context.cookies()).filter(c => c.name === 'telebrain_setup');
      assert.equal(cookies.length, 1);
      const saved = decodeURIComponent(cookies[0].value);
      assert.equal(saved.includes(setupToken) || saved.includes(setupToken.split(':')[1]), false, 'the token is not stored');
      assert.equal(await first.page.evaluate(token => JSON.stringify({ ...localStorage }).includes(token) || JSON.stringify({ ...sessionStorage }).includes(token), setupToken), false);
      await first.context.close();

      // 重開後設定模式在另一個 port
      const reopened = await openSetup(browser, { state: { installed: ['claude-code', 'codex'] }, secondOrigin: 'http://telebrain.test:50123' });
      await reopened.context.addCookies(cookies);
      await reopened.page.goto('http://telebrain.test:50123/?view=settings');
      await reopened.page.locator('#setup-resume').waitFor();
      assert.deepEqual(await visibleStepCards(reopened.page), ['setup-step-1']);
      assert.equal(await reopened.page.locator('[id="f-chat.token"]').inputValue(), '');
      assert.match(await reopened.page.locator('#setup-resume').innerText(), /AI Provider 與聊天都還在/);
      assert.equal(await reopened.page.evaluate(() => collect().brain.agent), 'codex');
      await reopened.page.locator('[id="f-chat.token"]').fill(setupToken);
      await nextStep(reopened.page);
      assert.equal(await reopened.page.locator('#setup-results input[type=radio]').isChecked(), true);
      assert.deepEqual(await reopened.page.evaluate(() => { const c = collect().chat; return [c.admin_id, c.group_id]; }), [10000001, -100200300]);
      await nextStep(reopened.page);
      assert.match(await reopened.page.locator('#setup-summary').innerText(), /Codex[\s\S]*@my_bot[\s\S]*家/);

      await reopened.page.locator('#setup-back').click();
      await reopened.page.locator('#setup-back').click();
      await reopened.page.locator('#setup-restart').click();
      await reopened.page.locator('#setup-brain-list input:checked').waitFor();
      assert.deepEqual(await visibleStepCards(reopened.page), ['setup-brain']);
      assert.equal(await reopened.page.locator('#setup-resume').isVisible(), false);
      assert.equal((await reopened.context.cookies()).filter(c => c.name === 'telebrain_setup').length, 0);
      assert.deepEqual(reopened.errors, []);
      await reopened.context.close();
    });

    await check('a settings event does not pull the open wizard back to the normal settings page', async () => {
      let stored = null;
      const { context, page, reads, errors } = await openSetup(browser, { storedConfig: () => stored });
      await toTokenStep(page);
      await page.waitForTimeout(150);
      const before = reads.filter(path => path === '/settings/api/config').length;
      stored = config;
      await page.evaluate(() => window.__emitLiveEvent('settings'));
      await page.waitForTimeout(200);
      assert.equal(reads.filter(path => path === '/settings/api/config').length, before);
      assert.deepEqual(await visibleStepCards(page), ['setup-step-1']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('setup spinner animates only without reduced motion and the page fits narrow widths', async () => {
      const spin = async reducedMotion => {
        const fx = await openSetup(browser, reducedMotion ? { reducedMotion: 'reduce' } : {});
        await toStartStep(fx.page, 0);
        fx.state.start.delay = 1500;
        await fx.page.locator('#setup-start').click();
        await fx.page.locator('#setup-spinner').waitFor();
        const name = await fx.page.locator('#setup-spinner').evaluate(e => getComputedStyle(e).animationName);
        await fx.context.close();
        return name;
      };
      assert.notEqual(await spin(false), 'none');
      assert.equal(await spin(true), 'none');

      const { context, page, errors } = await openSetup(browser);
      const fits = async step => {
        for (const width of [1440, 1024, 390]) {
          await page.setViewportSize({ width, height: 900 });
          await settleLayout(page);
          assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${step} overflows horizontally at ${width}`);
          assert.equal(await page.locator('#view-settings .drill-back').isVisible(), false, `${step} offers no way back to the hidden settings list at ${width}`);
          const card = await page.locator('#form .setup-card:visible').boundingBox();
          assert(card, `${step} has a card at ${width}px`);
          assert(card.x >= 0 && card.x + card.width <= width + 1, `${step} card clipped at ${width}`);
          assert(card.width <= 620 + 1, `${step} card wider than 620 at ${width}`);
          await page.screenshot({ path: path.join(output, `setup-${step}-${width}.png`), fullPage: true });
        }
        await page.setViewportSize({ width: 1280, height: 800 });
      };
      await page.locator('#setup-brain-status[data-state="passed"]').waitFor();
      await fits('provider');
      await toTokenStep(page);
      await page.locator('[id="f-chat.token"]').fill(setupToken);
      await fits('token');
      await nextStep(page);
      await page.locator('#setup-detect').click();
      await page.locator('#setup-results input[type=radio]').nth(1).check();
      await fits('chats');
      await nextStep(page);
      await fits('start');
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('existing settings never show the setup steps', async () => {
      const { context, page } = await fixture(browser);
      assert.equal(await page.locator('#simple-setup').isVisible(), false);
      assert.equal(await page.locator('#setup-steps').isVisible(), false);
      assert.equal(await page.locator('#setup-token-hint').isVisible(), false);
      assert.equal(await page.locator('#setup-detect').isVisible(), false);
      assert.equal(await page.locator('#setup-start').isVisible(), false);
      assert.equal(await page.locator('#setup-done').isVisible(), false);
      assert(await page.locator('#view-settings nav.side').isVisible());
      assert.equal(await page.locator('[id="f-chat.token"]').inputValue(), 'fixture-token');
      assert.equal(await page.locator('[id="f-chat.token"]').getAttribute('aria-describedby'), null);
      await context.close();
    });
    await check('first-run setup retains its simple form', async () => {
      const { context, page } = await fixture(browser, { firstRun: true, config: { ...config, agents: namedAgents('claude-code', 'temporary-agent') } });
      assert(await page.locator('#simple-setup').isVisible());
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), false);
      await page.locator('#setup-brain-list input:checked').waitFor();
      assert.equal(await page.locator('#view-settings input:not([type=radio]):visible').count(), 0, 'the first step asks for no typed field');
      assert.equal(await page.locator('#setup-brain-list input[type=radio]:visible').count(), 4, 'first-run offers the four brains');
      await context.close();
    });
    await check('cancelling a brain change keeps the stored agent and leaves nothing to save', async () => {
      const { context, page } = await fixture(browser, { config: { ...config, agents: namedAgents('claude-code', 'temporary-agent') } });
      await page.locator('[data-section="brain"]').click();
      const agentInput = page.locator('[id="f-brain.agent"]');
      const agentRow = page.locator('.readfirst-row').filter({ has: agentInput });
      const origVal = await agentRow.locator('.readfirst-value').innerText();
      await agentRow.locator('.readfirst-edit').click();
      await agentInput.selectOption('temporary-agent');
      await agentRow.locator('.readfirst-cancel').click();
      assert.equal(await agentRow.locator('.readfirst-value').innerText(), origVal);
      assert(await page.locator('#settings-save-bar').isHidden(), 'save bar hidden after cancel');
      assert.equal(await page.locator('[data-section="brain"] .settings-badge').isHidden(), true);

      await context.close();
    });

    await check('brain indicator opens the brain section and a changed brain is marked unapplied until 儲存並套用', async () => {
      const { context, page, calls } = await fixture(browser, { config: { ...config, agents: namedAgents('claude-code', 'custom-agent') } });
      await page.locator('#brain-indicator').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      await modifyField(page, '[id="f-brain.agent"]', 'custom-agent');
      assert.equal(await page.locator('[data-section="brain"] .settings-badge').innerText(), '未套用');
      await saveAndApply(page);
      assert.deepEqual(calls.map(c => c.path), ['/settings/api/config', '/settings/api/apply']);
      assert.equal(await page.locator('[data-section="brain"] .settings-badge').isHidden(), true);
      await context.close();
    });

    await check('populated model catalog has accessible toggles', async () => {
      const { context, page } = await fixture(browser, { models: true });
      await page.locator('[data-section="models"]').click();
      await page.waitForSelector('[data-toggle-model]');
      const missing = await page.locator('[data-toggle-model]').evaluateAll(nodes => nodes.filter(e => !e.labels?.length && !e.getAttribute('aria-label')).length);
      assert.equal(missing, 0);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Switching sections does not save
    await check('programmatic defaults mark settings dirty and navigation preserves edits', async () => {
      const { context, page } = await fixture(browser);
      await page.locator('[data-section="brain"]').click();
      await page.locator('#brain-briefing-open').click();
      await page.locator('#load-brain-briefing-default').click();
      await page.locator('#brain-briefing-close').click();
      assert.match(await page.locator('#settings-change-count').innerText(), /尚未套用/);
      assert.equal(await page.locator('[data-section="brain"] .settings-badge').innerText(), '未套用');
      await page.locator('[data-tool="overview"]').click();
      await page.locator('[data-tool="settings"]').click();
      assert(await page.locator('[data-section-panel="chat"]').isVisible());
      await page.locator('[data-section="brain"]').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      assert.equal(await page.locator('[id="f-brain.briefing"]').inputValue(), '預設工作指示');
      await context.close();
    });

    await check('other tabs receive save notification without losing local edits', async () => {
      const { context, page } = await fixture(browser);
      const second = await context.newPage();
      await second.goto('http://telebrain.test/settings');
      await second.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      await modifyField(second, '[id="f-chat.admin_id"]', '999');
      await modifyField(page, '[id="f-chat.admin_id"]', '124');
      await confirmSaveAndApply(page);
      await second.waitForFunction(() => !document.getElementById('settings-conflict').hidden);
      assert.equal(await second.locator('[id="f-chat.admin_id"]').inputValue(), '999');
      await context.close();
    });

    await check('reload protects the form while waiting for configuration', async () => {
      const { context, page } = await fixture(browser);
      let release;
      const gate = new Promise(resolve => { release = resolve; });
      await context.route('http://telebrain.test/settings/api/config', async route => {
        await gate;
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ config, source: 'store' }) });
      });
      await page.evaluate(() => { document.getElementById('settings-conflict').hidden = false; });
      await page.locator('#reload-settings').click();
      assert(await page.locator('#save').isDisabled());
      assert(await page.locator('#form').evaluate(e => e.inert));
      release();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.equal(await page.locator('#form').evaluate(e => e.inert), false);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Unapplied marker
    await check('save and apply run in order and edits made while saving stay unapplied', async () => {
      let release;
      const gate = new Promise(resolve => { release = resolve; });
      const { context, page, calls, errors } = await fixture(browser, { write: async (route, requests) => {
        if (requests.length === 1) await gate;
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
      } });
      await modifyField(page, '[id="f-chat.admin_id"]', '124');
      assert.match(await page.locator('#settings-change-count').innerText(), /尚未套用/);
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').innerText(), '未套用');
      assert(await page.evaluate(() => { const e = new Event('beforeunload', { cancelable: true }); dispatchEvent(e); return e.defaultPrevented; }));
      await confirmSaveAndApply(page);
      await page.waitForFunction(() => document.getElementById('save').disabled);
      await modifyField(page, '[id="f-chat.admin_id"]', '125');
      release();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.deepEqual(calls.map(c => c.method), ['PUT', 'POST']);
      assert.equal(calls[0].body.chat.admin_id, 124);
      assert.equal(calls[1].path, '/settings/api/apply');
      assert(await page.locator('#reconnect-link').isVisible());
      assert.match(await page.locator('#settings-change-count').innerText(), /尚未套用/, 'the edit made during the save is still unapplied');
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').innerText(), '未套用');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('validation, network and apply errors preserve edits and recover controls', async () => {
      let failure = 'validation';
      const { context, page, calls, errors } = await fixture(browser, { pendingApply: true, write: route => {
        if (failure === 'network') return route.abort();
        if (failure === 'validation') return route.fulfill({ status: 422, contentType: 'application/json', body: '{"ok":false,"errors":[{"field":"chat.admin_id","message":"管理員 ID 無效"}]}' });
        if (route.request().url().endsWith('/apply')) return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"套用測試失敗"}' });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
      } });
      await modifyField(page, '[id="f-chat.admin_id"]', '124');
      await confirmSaveAndApply(page);
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.equal(calls.length, 1);
      assert.equal(await page.locator('[id="f-chat.admin_id"]').getAttribute('aria-invalid'), 'true');
      failure = 'network';
      await confirmSaveAndApply(page);
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.match(await page.locator('#banner').innerText(), /連線|網路|失敗/);
      assert.equal(await page.locator('[id="f-chat.admin_id"]').inputValue(), '124');
      failure = 'apply';
      await confirmSaveAndApply(page);
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.match(await page.locator('#banner').innerText(), /套用測試失敗/);
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').innerText(), '未套用');
      assert.equal(await page.locator('#settings-save-bar').isVisible(), true, 'the saved change is still unapplied');
      await page.locator('[data-tool="overview"]').click();
      assert.match(await page.locator('#shell-settings').innerText(), /待套用/);
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-tool="overview"]').click();
      await page.locator('[data-tool="settings"]').click();
      assert.equal(await page.locator('[id="f-chat.admin_id"]').inputValue(), '124');
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('schedule detail is accessible and keeps shell interactive', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.locator('[data-tool="schedule"]').click();
      await page.waitForFunction(() => document.querySelectorAll('#schedule-list-items .schedule-item').length > 0);
      for (const selector of ['nav.tools', '.top-bar', '#shell-status']) {
        assert(!await page.locator(selector).evaluate(e => e.inert));
      }
      assert(await page.locator('#schedule-detail').isVisible());
      assert.equal(await page.locator('#schedule-detail-title').innerText(), '測試提醒');
      await page.locator('#schedule-field-title .schedule-btn-edit').click();
      await page.locator('#schedule-field-title input').fill('測試提醒（更新）');
      await page.locator('#schedule-field-title .schedule-btn-confirm').click();
      let putPayload = null;
      await context.route('**/api/schedules/*', async route => {
        if (route.request().method() === 'PUT') {
          putPayload = route.request().postDataJSON();
          await route.fulfill({ json: { ok: true, schedule: { ...putPayload, id: 1 } } });
        } else {
          await route.continue();
        }
      });
      await page.locator('#schedule-btn-save').click();
      await page.waitForFunction(() => document.getElementById('schedule-save-bar').hidden);
      assert.equal(putPayload?.title, '測試提醒（更新）');
      assert.equal(await page.locator('#schedule-detail-title').innerText(), '測試提醒（更新）');
      await context.close();
    });

    await check('system settings have no time zone field and a save sends none', async () => {
      const { context, page } = await fixture(browser);
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="system"]').click();
      assert.equal(await page.locator('[id="f-scheduler.timezone"]').count(), 0, 'no time zone input');
      assert.doesNotMatch(await page.locator('#view-settings').innerText(), /scheduler\.timezone/, 'no hint names the removed setting');
      await page.locator('[data-section="chat"]').click();
      await modifyField(page, '[id="f-chat.admin_id"]', '9999');
      const [request] = await Promise.all([
        page.waitForRequest(candidate => candidate.method() === 'PUT' && candidate.url().includes('/settings/api/config')),
        confirmSaveAndApply(page),
      ]);
      const sent = request.postDataJSON();
      assert.deepEqual(Object.keys(sent.scheduler).sort(), ['max_lateness_minutes', 'poll_interval_seconds'], 'the saved scheduler settings carry no timezone');
      await context.close();
    });
    await check('console status text contrast and status pills follow tokens', async () => {
      const { context, page } = await fixture(browser);
      await page.locator('[data-tool="settings"]').click();
      await modifyField(page, '[id="f-chat.admin_id"]', '9999');
      const dot = await page.locator('[data-section="chat"] .settings-badge').evaluate(e => { const s = getComputedStyle(e); return { width: s.width, height: s.height, background: s.backgroundColor }; });
      assert.deepEqual([dot.width, dot.height], ['8px', '8px'], 'the unapplied marker in the menu is a dot');
      assert.notEqual(dot.background, 'rgba(0, 0, 0, 0)');

      await page.evaluate(() => {
        document.documentElement.style.setProperty('--dirty-bg', 'rgb(230, 230, 230)');
        document.documentElement.style.setProperty('--pending-bg', 'rgb(240, 240, 240)');
      });
      const pill = async () => { await page.waitForTimeout(250); return page.locator('#shell-settings').evaluate(e => getComputedStyle(e).backgroundColor); };
      assert.equal(await pill(), 'rgb(230, 230, 230)', 'the unsaved pill follows --dirty-bg');
      await page.evaluate(() => { document.getElementById('shell-settings').dataset.state = 'pending'; });
      assert.equal(await pill(), 'rgb(240, 240, 240)', 'the saved-but-unapplied pill follows --pending-bg');
      await context.close();
    });

    await check('model selects in brain, agent rows and schedule detail use monospace font', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="brain"]').click();
      const brainFont = await page.locator('[id="f-brain.model"]').evaluate(e => getComputedStyle(e).fontFamily);
      assert.match(brainFont, /JetBrains Mono/, 'Brain model select resolves to monospace font');

      await page.locator('[data-section="agents"]').click();
      await page.locator('#add-agent').click();
      const agentFont = await page.locator('#agent-rows [data-f="model"]').first().evaluate(e => getComputedStyle(e).fontFamily);
      assert.match(agentFont, /JetBrains Mono/, 'Agent row model select resolves to monospace font');

      const agentSchedule = {
        id: 'agent-sched', kind: 'agent', title: 'Agent 排程', prompt: '執行任務',
        agent_type: 'researcher', agent_model: 'claude-sonnet',
        chat_id: '123', sphere: 'work', status: 'active', cron: '0 9 * * *',
      };
      await context.route('**/api/schedules**', async route => {
        const url = route.request().url();
        if (route.request().method() === 'GET') {
          if (url.includes('/api/schedules/')) {
            return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: agentSchedule }) });
          }
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: [agentSchedule] }) });
        }
        return route.continue();
      });

      await page.locator('[data-tool="schedule"]').click();
      await page.waitForFunction(() => document.querySelectorAll('#schedule-list-items .schedule-item').length > 0);
      await page.locator('#schedule-field-model .schedule-btn-edit').click();
      await page.locator('#select-schedule-model').waitFor({ state: 'visible' });
      const scheduleFont = await page.locator('#select-schedule-model').evaluate(e => getComputedStyle(e).fontFamily);
      assert.match(scheduleFont, /JetBrains Mono/, 'Schedule detail model select resolves to monospace font');
      await context.close();
    });

    await check('scrolling respects reduced motion when adding todo', async () => {
      const { context: reduceContext, page: reducePage } = await fixture(browser, { reducedMotion: 'reduce' });
      await reducePage.locator('[data-tool="overview"]').click();
      await reducePage.evaluate(() => {
        window.scrollCalls = [];
        const orig = Element.prototype.scrollIntoView;
        Element.prototype.scrollIntoView = function(opts) {
          window.scrollCalls.push(opts);
          return orig.apply(this, arguments);
        };
      });
      await reducePage.locator('#quick-add-btn').click();
      const reduceCalls = await reducePage.evaluate(() => window.scrollCalls);
      assert.equal(reduceCalls.length, 1);
      assert.equal(reduceCalls[0].behavior, 'auto', 'reduced motion scroll behavior is auto');
      await reduceContext.close();

      const { context: defaultContext, page: defaultPage } = await fixture(browser, { reducedMotion: 'no-preference' });
      await defaultPage.locator('[data-tool="overview"]').click();
      await defaultPage.evaluate(() => {
        window.scrollCalls = [];
        const orig = Element.prototype.scrollIntoView;
        Element.prototype.scrollIntoView = function(opts) {
          window.scrollCalls.push(opts);
          return orig.apply(this, arguments);
        };
      });
      await defaultPage.locator('#quick-add-btn').click();
      const defaultCalls = await defaultPage.evaluate(() => window.scrollCalls);
      assert.equal(defaultCalls.length, 1);
      assert.equal(defaultCalls[0].behavior, 'smooth', 'no-preference scroll behavior is smooth');
      await defaultContext.close();
    });

    await check('thread_ids [null] survives save unchanged and displays null', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123], thread_ids: [null] },
          },
        },
      };
      const { context, page, calls } = await fixture(browser, { config: allowedConfig });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#allowed-rows .edit-row').first().click();
      const threadsInput = page.locator('#allowed-rows [data-f="threads"]').first();
      assert.equal(await threadsInput.inputValue(), 'null', 'thread_ids [null] displays as null');

      const labelInput = page.locator('#allowed-rows [data-f="label"]').first();
      await labelInput.fill('工作群-編輯');
      await saveAndApply(page);
      const lastSave = calls.find(c => c.path === '/settings/api/config');
      assert.deepEqual(lastSave?.body?.chat?.allowed?.['-456']?.thread_ids, [null], 'thread_ids [null] preserved on save');
      await context.close();
    });

    await check('removing allowlist row immediately marks settings dirty', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123], thread_ids: [null] },
          },
        },
      };
      const { context, page } = await fixture(browser, { config: allowedConfig });
      await page.locator('[data-tool="settings"]').click();
      assert(await page.locator('#settings-save-bar').isHidden());
      assert(await page.locator('[data-section="chat"] .settings-badge').isHidden());
      assert(await page.locator('#shell-settings').isHidden());

      await page.locator('#allowed-rows .remove-row').first().click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForTimeout(100);
      assert.match(await page.locator('#settings-change-count').innerText(), /尚未套用/);
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').innerText(), '未套用');
      assert.equal(await page.locator('#shell-settings').innerText(), '有未儲存變更');
      assert(await page.locator('#shell-settings').isVisible());
      await context.close();
    });

    await check('parseThreadList strictly parses literal null and retains invalid segments', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123], thread_ids: [null] },
          },
        },
      };
      const { context, page } = await fixture(browser, { config: allowedConfig, pendingApply: true });
      await page.locator('[data-tool="settings"]').click();

      const results = await page.evaluate(() => {
        return [
          { input: '', actual: parseThreadList('') },
          { input: '   ', actual: parseThreadList('   ') },
          { input: 'null', actual: parseThreadList('null') },
          { input: 'null, 42', actual: parseThreadList('null, 42') },
          { input: '34,', actual: parseThreadList('34,') },
          { input: '12a, 34', actual: parseThreadList('12a, 34') },
          { input: '1.5', actual: parseThreadList('1.5') },
          { input: 'NULL', actual: parseThreadList('NULL') },
          { input: ',', actual: parseThreadList(',') },
        ];
      });

      assert.deepEqual(results[0].actual, null);
      assert.deepEqual(results[1].actual, null);
      assert.deepEqual(results[2].actual, [null]);
      assert.deepEqual(results[3].actual, [null, 42]);
      assert.deepEqual(results[4].actual, [34], '34, should produce [34]');
      assert.deepEqual(results[5].actual, ['12a', 34], '12a, 34 should produce ["12a", 34]');
      assert.deepEqual(results[6].actual, ['1.5'], '1.5 should produce ["1.5"]');
      assert.deepEqual(results[7].actual, ['NULL'], 'NULL should produce ["NULL"]');
      assert.deepEqual(results[8].actual, [], ', should produce []');

      await page.locator('#allowed-rows .edit-row').first().click();
      const threadsInput = page.locator('#allowed-rows [data-f="threads"]').first();
      await threadsInput.fill('12a, 34');
      const isDirty = await page.evaluate(() => settingsDirty());
      assert.equal(isDirty, true, 'settingsDirty() is true when invalid segment is entered');

      await context.close();
    });

    await check('invalid topic text blocks saving and applying, marks field, and allows correction', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123], thread_ids: [null] },
          },
        },
      };
      const { context, page, calls } = await fixture(browser, { config: allowedConfig, pendingApply: true });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#allowed-rows .edit-row').first().click();
      const threadsInput = page.locator('#allowed-rows [data-f="threads"]').first();

      // Enter invalid topic text
      await threadsInput.fill('12a, 34');

      // Test Save
      await page.locator('#save').click();
      await page.waitForTimeout(100);

      // Verify no PUT was sent
      const saveCalls = calls.filter(c => c.path === '/settings/api/config');
      assert.equal(saveCalls.length, 0, 'No PUT request sent when topic list is invalid on Save');

      // Verify aria-invalid, error message, focus, entered text retained
      assert.equal(await threadsInput.getAttribute('aria-invalid'), 'true');
      const errorMsg = page.locator('.validation-error');
      assert.equal(await errorMsg.count(), 1);
      assert.equal(await errorMsg.first().innerText(), '話題 ID 只能是整數或 null，以逗號分隔');
      assert(await threadsInput.evaluate(e => e === document.activeElement), 'Invalid input should have focus');
      assert.equal(await threadsInput.inputValue(), '12a, 34', 'Entered text retained');

      // Test Apply with another section active
      await page.locator('[data-section="brain"]').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());

      await page.locator('#save').click();
      await page.waitForTimeout(100);

      // Verify chat section is shown and no apply request sent
      assert(await page.locator('[data-section-panel="chat"]').isVisible(), 'Chat section should be made visible');
      const applyCalls = calls.filter(c => c.path === '/settings/api/apply');
      assert.equal(applyCalls.length, 0, 'No Apply request sent when topic list is invalid on Apply');
      assert.equal(calls.filter(c => c.path === '/settings/api/config').length, 0, 'No PUT request sent on Apply');
      assert(await threadsInput.evaluate(e => e === document.activeElement), 'Invalid input receives focus on Apply');

      // Correct the input to '34,'
      await threadsInput.fill('34,');
      await saveAndApply(page);

      const afterCorrectSave = calls.find(c => c.path === '/settings/api/config');
      assert.deepEqual(afterCorrectSave?.body?.chat?.allowed?.['-456']?.thread_ids, [34], 'Corrected 34, saves as [34]');
      assert.equal(await threadsInput.getAttribute('aria-invalid'), null, 'aria-invalid cleared after save');
      assert.equal(await page.locator('.validation-error').count(), 0, 'Validation error cleared');

      await context.close();
    });

    await check('plain-language schedule rule and time formatting', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.goto('http://telebrain.test/?view=schedule');

      const cases = [
        [{ is_recurring: true, cron: '0 7 * * *' }, '每天 07:00'],
        [{ is_recurring: true, cron: '0 7 * * 1-5' }, '週一至五 07:00'],
        [{ is_recurring: true, cron: '30 9 * * 1,3,5' }, '每週一、三、五 09:30'],
        [{ is_recurring: true, cron: '0 20 * * 0' }, '每週日 20:00'],
        [{ is_recurring: true, cron: '0 6 * * 6,0' }, '每週六、日 06:00'],
        [{ is_recurring: true, cron: '0 9,18 * * *' }, '每天 09:00、18:00'],
        [{ is_recurring: true, cron: '0 8 1 * *' }, '每月 1 日 08:00'],
        [{ is_recurring: true, cron: '*/15 * * * *' }, '*/15 * * * *'],
        [{ is_recurring: false, cron: '2026-11-10 09:00' }, '一次 · 2026-11-10 09:00'],
      ];

      for (const [sched, expected] of cases) {
        const actual = await page.evaluate(s => window.scheduleRuleText(s), sched);
        assert.equal(actual, expected, `Rule text for cron "${sched.cron}"`);
      }

      const time1 = await page.evaluate(() => window.scheduleTimeText('2026-11-09 04:30:00', 'Asia/Taipei'));
      assert.equal(time1, '2026-11-09 12:30', 'UTC to Asia/Taipei conversion');

      const time2 = await page.evaluate(() => window.scheduleTimeText('2026-11-09 16:00:00', 'Asia/Taipei'));
      assert.equal(time2, '2026-11-10 00:00', 'UTC day boundary rollover in Asia/Taipei');

      const invalidTz = await page.evaluate(() => window.scheduleTimeText('2026-11-09 04:30:00', 'Invalid/Timezone'));
      assert.match(invalidTz, /^2026-11-09 \d{2}:\d{2}$/, 'invalid timezone falls back without throwing');

      const emptyTime = await page.evaluate(() => window.scheduleTimeText(null, 'Asia/Taipei'));
      assert.equal(emptyTime, '', 'null time returns empty string');

      await context.close();
    });

    // spectra-scenario: schedule-console / One row
    await check('schedule filters stay on one row at 1874 wide', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.setViewportSize({ width: 1874, height: 900 });
      const rows = Array.from({ length: 12 }, (_, index) => ({ id: index + 1, title: `排程 ${index + 1}`, is_recurring: true, cron: '0 9 * * *', status: 'active', paused_at: null, last_result: 'ok', next_run: '2026-11-10 01:00:00', kind: 'static' }));
      await context.route('**/api/schedules?status=all', route => route.fulfill({ json: { ok: true, schedules: rows } }));
      await context.route('**/api/schedules/*', route => route.fulfill({ json: { ok: true, schedule: rows[0] } }));
      await page.goto('http://telebrain.test/?view=schedule');
      const tabs = page.locator('#schedule-list-filters [role="tab"]');
      await tabs.first().waitFor({ state: 'visible' });
      await page.waitForFunction(() => document.querySelector('#schedule-list-filters [role="tab"]').textContent.replace(/\s/g, '') === '全部12');
      const boxes = await tabs.evaluateAll(nodes => nodes.map(node => ({ top: node.offsetTop, right: node.getBoundingClientRect().right })));
      const container = await page.locator('#schedule-list-filters').evaluate(node => ({ right: node.getBoundingClientRect().right }));
      assert.equal(boxes.length, 5);
      assert.deepEqual([...new Set(boxes.map(box => box.top))].length, 1, 'all five filters share a row');
      assert.ok(boxes.at(-1).right <= container.right + 0.5, 'the last filter is not cut off');
      await context.close();
    });
    // spectra-scenario: schedule-console / Filter counts
    // spectra-scenario: schedule-console / Paused failure counts as paused
    // spectra-scenario: schedule-console / Empty filter
    await check('schedule list with status filters', async () => {
      const { context, page } = await fixture(browser);
      const mockSchedules = [
        { id: 1, title: '啟用中排程', is_recurring: true, cron: '0 7 * * 1-5', status: 'active', paused_at: null, last_result: 'ok', next_run: '2026-11-09 23:00:00', kind: 'agent', agent_type: 'claude-code' },
        { id: 2, title: '暫停且失敗排程', is_recurring: true, cron: '0 9 * * *', status: 'active', paused_at: '2026-11-08 10:00:00', last_result: 'failed', next_run: '2026-11-10 01:00:00', kind: 'static' },
        { id: 3, title: '失敗排程', is_recurring: true, cron: '0 20 * * 0', status: 'active', paused_at: null, last_result: 'failed', last_error: '執行逾時', next_run: '2026-11-15 12:00:00', kind: 'agent', agent_type: 'codex' },
        { id: 4, title: '已結束排程', is_recurring: false, cron: '2026-11-01 09:00', status: 'done', paused_at: null, last_result: 'ok', next_run: null, kind: 'static' },
      ];

      await context.route('**/api/schedules?status=all', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, schedules: mockSchedules })
      }));
      await context.route('**/api/schedules/*', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, schedule: mockSchedules[0] })
      }));

      await page.goto('http://telebrain.test/?view=schedule');

      // 1. Filter counts
      const tabs = page.locator('#schedule-list-filters [role="tab"]');
      await tabs.first().waitFor({ state: 'visible' });
      const tabTexts = await tabs.allInnerTexts();
      assert.deepEqual(tabTexts, ['全部 4', '啟用 1', '暫停 1', '失敗 1', '結束 1']);
      assert.deepEqual(await tabs.evaluateAll(nodes => nodes.map(node => node.getAttribute('aria-label'))), ['全部 4', '啟用中 1', '已暫停 1', '上次失敗 1', '已結束 1']);
      assert.deepEqual(await tabs.evaluateAll(nodes => nodes.map(node => node.querySelector('span.schedule-filter-count')?.textContent)), ['4', '1', '1', '1', '1']);
      assert.equal(await page.locator('#schedule-total-count').innerText(), '4 個');

      // 2. Default selected tab is 全部 and has 4 rows
      const items = page.locator('#schedule-list-items button');
      assert.equal(await items.count(), 4);

      // 3. Paused failure counts as paused: select 失敗
      await page.locator('#schedule-list-filters [role="tab"]:has-text("失敗")').click();
      const failedItems = page.locator('#schedule-list-items button');
      assert.equal(await failedItems.count(), 1);
      assert.match(await failedItems.first().innerText(), /失敗排程/);
      assert.doesNotMatch(await failedItems.first().innerText(), /暫停且失敗排程/);

      // 4. Empty filter scenario
      await context.route('**/api/schedules?status=all', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          ok: true,
          schedules: [mockSchedules[0]] // only 1 active schedule
        })
      }));
      await page.evaluate(() => window.refreshSchedules());
      await page.locator('#schedule-list-filters [role="tab"]:has-text("暫停")').click();
      const emptyMsg = page.locator('#schedule-list-empty');
      assert.equal(await emptyMsg.isVisible(), true);
      assert.equal(await emptyMsg.innerText(), '沒有「已暫停」的排程。');
      await context.route('**/api/schedules?status=all', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, schedules: [] })
      }));
      await page.evaluate(() => window.refreshSchedules());
      await page.locator('#schedule-list-filters [role="tab"]').first().click();
      assert.equal(await emptyMsg.innerText(), '沒有「全部」的排程。');
      const emptyStyle = await emptyMsg.evaluate(node => ({
        padding: getComputedStyle(node).padding,
        color: getComputedStyle(node).color,
        withinList: node.getBoundingClientRect().left >= document.querySelector('#schedule-nav').getBoundingClientRect().left,
      }));
      assert.equal(emptyStyle.padding, '20px');
      assert.equal(emptyStyle.color, 'rgb(82, 82, 91)');
      assert.equal(emptyStyle.withinList, true);
      const emptyScreenshotRoot = path.join(output, 'schedule-nl-create');
      fs.mkdirSync(emptyScreenshotRoot, { recursive: true });
      await page.setViewportSize({ width: 1440, height: 1000 });
      await page.screenshot({ path: path.join(emptyScreenshotRoot, '1440-empty-list.png'), fullPage: true });

      await context.close();
    });

    // spectra-scenario: schedule-console / Edit and save the title
    // spectra-scenario: schedule-console / Save failure keeps edits
    // spectra-scenario: schedule-console / Blank prompt
    // spectra-scenario: schedule-console / Switching with unsaved edits
    // spectra-scenario: schedule-console / Change the rule
    // spectra-scenario: schedule-console / Switch to a reminder
    await check('schedule detail summary and read-first fields', async () => {
      const { context, page } = await fixture(browser);
      const longPrompt = '這是一段非常長的排程 Prompt 說明文字，長度需要超過八十個字元以觸發介面上的收合與展開全文功能。當文字超過八十個字時，詳情介面預設會將 Prompt 區塊高度限制在 5.1em 並隱藏溢出內容，並顯示「展開全文」按鈕供使用者點擊展開檢視完整內容。';
      const mockSchedules = [
        {
          id: 1, title: '晨報', kind: 'agent', is_recurring: true, cron: '0 7 * * 1-5',
          status: 'active', paused_at: null, last_run_at: null, last_result: null, last_error: null,
          chat_id: '123', message_thread_id: null, sphere: 'personal', prompt: longPrompt,
          agent_type: 'claude-code', agent_model: null
        },
        {
          id: 2, title: '失敗排程', kind: 'static', is_recurring: true, cron: '0 20 * * 0',
          status: 'active', paused_at: null, last_run_at: '2026-11-08 12:00:00', last_result: 'failed',
          last_error: 'agent timeout', chat_id: '123', message_thread_id: null, sphere: 'work',
          prompt: '週日晚間備份檢查', agent_type: null, agent_model: null
        },
        {
          id: 3, title: '已結束排程', kind: 'static', is_recurring: true, cron: '0 9 * * 1',
          status: 'done', paused_at: null, last_run_at: null, last_result: null, last_error: null,
          chat_id: '123', message_thread_id: null, sphere: 'personal', prompt: '已完成',
          agent_type: null, agent_model: null
        }
      ];

      const putCalls = [];
      await context.route('**/api/schedules/preview', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({ ok: true, next_run: '2026-11-14 23:00:00' })
      }));
      await context.route('**/api/schedules?status=all', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: mockSchedules })
      }));
      await context.route('**/api/schedules?status=done', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: [mockSchedules[2]] })
      }));
      await context.route('**/api/schedules/1', route => {
        if (route.request().method() === 'PUT') {
          const body = route.request().postDataJSON();
          putCalls.push(body);
          if (body.title === '失敗標題') {
            return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ ok: false, error: 'chat_id 不在允許清單' }) });
          }
          mockSchedules[0].title = body.title;
          if (body.cron) mockSchedules[0].cron = body.cron;
          if (body.is_recurring !== undefined) mockSchedules[0].is_recurring = body.is_recurring;
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true }) });
        }
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: mockSchedules[0] }) });
      });
      await context.route('**/api/schedules/2', route => {
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: mockSchedules[1] }) });
      });
      await context.route('**/api/schedules/3', route => {
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: mockSchedules[2] }) });
      });

      await page.goto('http://telebrain.test/?view=schedule');

      // Visual style assertions: edit button, filter tab, item button, long prompt collapse
      const filterTab = page.locator('#schedule-list-filters [role="tab"]').first();
      await filterTab.waitFor({ state: 'visible' });
      assert.equal(await filterTab.evaluate(el => window.getComputedStyle(el).borderRadius), '999px', 'Tab border-radius is 999px');
      assert.equal(await filterTab.evaluate(el => window.getComputedStyle(el).padding), '4px 10px', 'Tab padding is 4px 10px');

      const itemBtn = page.locator('.schedule-item-btn').first();
      assert.equal(await itemBtn.evaluate(el => window.getComputedStyle(el).padding), '12px 20px 12px 17px', 'Item button padding is 12px 20px 12px 17px');
      assert.equal(await itemBtn.evaluate(el => window.getComputedStyle(el).borderRadius), '0px', 'Item button border-radius is 0px');

      const deleteBtn = page.locator('#schedule-action-delete');
      await deleteBtn.waitFor({ state: 'visible' });
      assert.deepEqual(await deleteBtn.evaluate(node => [node.textContent, node.querySelector('use').getAttribute('href'), window.getComputedStyle(node).color]), ['刪除…', '#i-trash', 'rgb(180, 35, 24)'], 'delete is red before hover');
      const editBtn = page.locator('#schedule-field-title .schedule-btn-edit');
      await editBtn.waitFor({ state: 'visible' });
      const editBtnColor = await editBtn.evaluate(el => window.getComputedStyle(el).color);
      const editBtnBg = await editBtn.evaluate(el => window.getComputedStyle(el).backgroundColor);
      assert.notEqual(editBtnColor, editBtnBg, 'Edit button text color is not the same as background');
      assert.equal(editBtnColor, 'rgb(82, 82, 91)', 'Edit button icon uses the neutral color');

      const promptVal = page.locator('#schedule-field-prompt .schedule-field-value');
      const toggleBtn = page.locator('#schedule-prompt-toggle');
      assert.equal(await toggleBtn.getAttribute('aria-label'), '展開全文');
      const collapsedMaxH = await promptVal.evaluate(el => window.getComputedStyle(el).maxHeight);
      const collapsedOverflow = await promptVal.evaluate(el => window.getComputedStyle(el).overflow);
      assert.notEqual(collapsedMaxH, 'none', 'Collapsed prompt max-height is not none');
      assert.equal(collapsedOverflow, 'hidden', 'Collapsed prompt overflow is hidden');

      await toggleBtn.click();
      assert.equal(await toggleBtn.getAttribute('aria-label'), '收合');
      const expandedMaxH = await promptVal.evaluate(el => window.getComputedStyle(el).maxHeight);
      assert.equal(expandedMaxH, 'none', 'Expanded prompt max-height is none');

      await toggleBtn.click();
      assert.equal(await toggleBtn.getAttribute('aria-label'), '展開全文');
      assert.notEqual(await promptVal.evaluate(el => window.getComputedStyle(el).maxHeight), 'none');

      assert.equal(await page.locator('#schedule-field-model').count(), 1);
      assert.doesNotMatch(await page.locator('#schedule-fields-card').innerText(), /專案/);

      // 1. Never run scenario
      const neverRunEl = page.locator('#schedule-detail-last-run');
      await neverRunEl.waitFor({ state: 'visible' });
      assert.match(await neverRunEl.innerText(), /尚未執行/);

      // 2. Failed run shows the error scenario
      await page.locator('#schedule-list-items button[data-id="2"]').click();
      const alertEl = page.locator('#schedule-detail [role="alert"]');
      await alertEl.waitFor({ state: 'visible' });
      assert.match(await alertEl.innerText(), /agent timeout/);
      assert.match(await page.locator('#schedule-detail-last-run').innerText(), /失敗/);

      // Switch back to schedule 1
      await page.locator('#schedule-list-items button[data-id="1"]').click();

      // 3. Edit and save the title scenario
      const titleRow = page.locator('#schedule-field-title');
      await titleRow.locator('button[aria-label="修改"]').click();
      const cancelBtn = titleRow.locator('.schedule-btn-cancel');
      const confirmBtn = titleRow.locator('.schedule-btn-confirm');
      assert.equal(await cancelBtn.evaluate(el => window.getComputedStyle(el).color), 'rgb(180, 35, 24)', 'cancel uses the danger color');
      assert.equal(await confirmBtn.evaluate(el => window.getComputedStyle(el).color), 'rgb(36, 73, 216)', 'confirm uses the accent color');

      const titleInput = titleRow.locator('input');
      await titleInput.fill('早安晨報');
      await titleRow.locator('button[aria-label="確定"]').click();

      // Unsaved badge and save bar
      assert.equal(await titleRow.locator('.schedule-unsaved-badge').isVisible(), true);
      const saveBar = page.locator('#schedule-save-bar');
      assert.equal(await saveBar.isVisible(), true);
      assert.match(await saveBar.innerText(), /1 項未儲存。儲存後下次執行就會套用，不需重啟。/);
      const discardBtn = saveBar.locator('#schedule-btn-discard');
      const saveBtn = saveBar.locator('#schedule-btn-save');
      assert.equal(await discardBtn.evaluate(el => window.getComputedStyle(el).color), 'rgb(180, 35, 24)', 'discard uses the danger color');
      assert.equal(await saveBtn.evaluate(el => window.getComputedStyle(el).color), 'rgb(255, 255, 255)');
      assert.equal(await saveBtn.evaluate(el => window.getComputedStyle(el).backgroundColor), 'rgb(24, 24, 27)');

      await saveBar.locator('button:has-text("儲存")').click();
      await page.waitForFunction(() => document.getElementById('schedule-save-bar').hidden);
      assert.equal(putCalls.length, 1);
      assert.equal(putCalls[0].title, '早安晨報');
      assert.equal(await page.locator('#schedule-detail-title').innerText(), '早安晨報');

      // 4. Save failure keeps edits scenario
      await titleRow.locator('button[aria-label="修改"]').click();
      await titleRow.locator('input').fill('失敗標題');
      await titleRow.locator('button[aria-label="確定"]').click();
      await saveBar.locator('button:has-text("儲存")').click();
      const saveErr = page.locator('#schedule-save-error');
      await saveErr.waitFor({ state: 'visible' });
      assert.match(await saveErr.innerText(), /chat_id 不在允許清單/);
      assert.equal(await saveBar.isVisible(), true);

      // Discard edits
      await saveBar.locator('button:has-text("捨棄")').click();
      assert.equal(await saveBar.isVisible(), false);

      // 5. Blank prompt scenario
      const promptRow = page.locator('#schedule-field-prompt');
      await promptRow.locator('button[aria-label="修改"]').click();
      await promptRow.locator('textarea').fill('   ');
      await promptRow.locator('button[aria-label="確定"]').click();
      await saveBar.locator('button:has-text("儲存")').click();
      assert.equal(putCalls.length, 2, 'No request sent on blank prompt'); // Only previous 2 calls
      const promptErr = promptRow.locator('.field-error');
      assert.equal(await promptErr.isVisible(), true);
      assert.match(await promptErr.innerText(), /不可為空/);

      // Restore prompt
      await saveBar.locator('button:has-text("捨棄")').click();

      // 6. Switching with unsaved edits scenario
      await titleRow.locator('button[aria-label="修改"]').click();
      await titleRow.locator('input').fill('未存標題');
      await titleRow.locator('button[aria-label="確定"]').click();
      assert.equal(await saveBar.isVisible(), true);

      // Try selecting schedule 2 -> confirm dialog opens
      await page.locator('#schedule-list-items button[data-id="2"]').click();
      const confirmDialog = page.locator('#settings-apply-overlay');
      await confirmDialog.waitFor({ state: 'visible' });
      await page.locator('#cancel-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('settings-apply-overlay').hidden);

      // Schedule 1 stays selected with unsaved edit
      assert.equal(await page.locator('#schedule-list-items button[data-id="1"]').getAttribute('aria-current'), 'true');
      assert.equal(await saveBar.isVisible(), true);

      // Discard unsaved title edit
      await saveBar.locator('button:has-text("捨棄")').click();
      assert.equal(await saveBar.isVisible(), false);

      // 7. Change the rule scenario
      const ruleRow = page.locator('#schedule-field-rule');
      await ruleRow.locator('button[aria-label="修改"]').click();
      await ruleRow.locator('.rule-repeat-select').selectOption('daily');
      const timeInput = ruleRow.locator('.sc-time').first();
      await timeInput.fill('07:00');
      await ruleRow.locator('button[aria-label="確定"]').click();
      await saveBar.locator('button:has-text("儲存")').click();
      await page.waitForFunction(() => document.getElementById('schedule-save-bar').hidden);
      const rulePut = putCalls[putCalls.length - 1];
      assert.equal(rulePut.cron, '0 7 * * *');
      assert.equal(rulePut.is_recurring, true);
      assert.match(await page.locator('#schedule-detail-next-run').innerText(), /07:00/);

      // 8. Switch to a reminder scenario
      const kindRow = page.locator('#schedule-field-kind');
      await kindRow.locator('button[aria-label="修改"]').click();
      await kindRow.locator('.schedule-radio-btn[data-val="static"]').click();
      await kindRow.locator('button[aria-label="確定"]').click();
      await saveBar.locator('button:has-text("儲存")').click();
      await page.waitForFunction(() => document.getElementById('schedule-save-bar').hidden);
      const reminderPut = putCalls[putCalls.length - 1];
      assert.equal(reminderPut.agent, undefined);
      assert.equal(await page.locator('#schedule-field-agent').count(), 0);
      assert.equal(await page.locator('#schedule-field-model').count(), 0);
      assert.equal(await page.locator('#schedule-field-project').count(), 0);

      // 9. Done schedule cannot edit rule
      await page.locator('#schedule-list-filters [role="tab"]:has-text("結束")').click();
      await page.locator('#schedule-list-items button[data-id="3"]').click();
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '已結束排程');
      assert.equal(await page.locator('#schedule-field-rule button[aria-label="修改"]').count(), 0);

      await context.close();
    });

    await check('schedule model follows the agent and resets on incompatible agent change', async () => {
      const { context, page } = await fixture(browser);
      const mockConfig = {
        providers: defaultProviders(),
        chat: { platform: 'telegram', token: 'token', admin_id: 123, allowed: {} },
        agents: {
          'helper': { provider_id: 1, model: 'sonnet' },
          'coder': { provider_id: 5, model: 'gpt-5' }
        }
      };

      const mockSchedules = [
        {
          id: 1, title: '助理任務', kind: 'agent', is_recurring: true, cron: '0 7 * * *',
          status: 'active', paused_at: null, last_run_at: null, last_result: null, last_error: null,
          chat_id: '123', message_thread_id: null, sphere: 'personal', prompt: '每日問候',
          agent_type: 'helper', agent_model: null
        },
        {
          id: 2, title: '寫扣任務', kind: 'agent', is_recurring: true, cron: '0 9 * * *',
          status: 'active', paused_at: null, last_run_at: null, last_result: null, last_error: null,
          chat_id: '123', message_thread_id: null, sphere: 'work', prompt: '檢查 PR',
          agent_type: 'coder', agent_model: 'gpt-5'
        }
      ];

      let savedPayload = null;
      await context.route('**/settings/api/config', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({ ok: true, config: mockConfig })
      }));
      await context.route('**/api/schedules?status=all', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: mockSchedules })
      }));
      await context.route('**/api/schedules/1', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: mockSchedules[0] })
      }));
      await context.route('**/api/schedules/2', route => {
        if (route.request().method() === 'PUT') {
          savedPayload = route.request().postDataJSON();
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true }) });
        }
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: mockSchedules[1] }) });
      });

      await context.route('**/api/models?profile=claude-code', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({
          ok: true, models: [
            { id: 'sonnet', label: 'Claude Sonnet', enabled: true },
            { id: 'opus', label: 'Claude Opus', enabled: true }
          ]
        })
      }));
      await context.route('**/api/models?profile=codex', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({
          ok: true, models: [
            { id: 'gpt-5', label: 'GPT-5', enabled: true },
            { id: 'gpt-4', label: 'GPT-4', enabled: true }
          ]
        })
      }));

      await page.goto('http://telebrain.test/?view=schedule');

      // 1. Follow the agent: schedule 1 has null agent_model and agent model 'sonnet'
      const modelVal = page.locator('#schedule-field-model .schedule-field-value');
      await modelVal.waitFor({ state: 'visible' });
      assert.equal(await modelVal.innerText(), '跟隨 Agent 預設（sonnet）');

      // 2. Incompatible model resets: select schedule 2 (uses gpt-5 on coder)
      await page.locator('#schedule-list-items button[data-id="2"]').click();
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '寫扣任務');
      assert.equal(await page.locator('#schedule-field-model .schedule-field-value').innerText(), 'gpt-5');

      // the models offered are those of the kind of the agent's provider
      const modelRow = page.locator('#schedule-field-model');
      await modelRow.locator('button[aria-label="修改"]').click();
      await modelRow.locator('option[value="gpt-4"]').waitFor({ state: 'attached', timeout: 5000 });
      assert.equal(await modelRow.locator('option[value="opus"]').count(), 0);
      await modelRow.locator('button[aria-label="取消"]').click();

      // Change Agent to 'helper' (which uses claude-code profile, excluding gpt-5)
      const agentRow = page.locator('#schedule-field-agent');
      await agentRow.locator('button[aria-label="修改"]').click();
      await agentRow.locator('select').selectOption('helper');
      await agentRow.locator('button[aria-label="確定"]').click();

      // Verify model resets to follow option and displays reset hint
      const hint = page.locator('#schedule-model-reset-hint');
      await hint.waitFor({ state: 'visible' });
      assert.equal(await hint.innerText(), '模型已改回跟隨 Agent 預設');
      assert.match(await page.locator('#schedule-field-model .schedule-field-value').innerText(), /^跟隨 Agent 預設（sonnet）/);

      // Save and assert PUT payload has agent_model: null
      await page.locator('#schedule-save-bar button:has-text("儲存")').click();
      await page.waitForFunction(() => document.getElementById('schedule-save-bar').hidden);
      assert.equal(savedPayload.agent.agent_type, 'helper');
      assert.equal(savedPayload.agent.agent_model, null);
      assert.equal(Object.hasOwn(savedPayload.agent, 'project_id'), false);

      await context.close();
    });

    await check('pause, resume and delete from schedule detail', async () => {
      const { context, page } = await fixture(browser);
      const mockSchedules = [
        {
          id: 1, title: '活躍排程', kind: 'static', is_recurring: true, cron: '0 7 * * *',
          status: 'active', paused_at: null, last_run_at: null, last_result: null, last_error: null,
          chat_id: '123', message_thread_id: null, sphere: 'personal', prompt: '每日問候'
        },
        {
          id: 2, title: '過期一次性排程', kind: 'static', is_recurring: false, cron: '2026-11-01 09:00',
          status: 'active', paused_at: '2026-11-02 10:00:00', last_run_at: null, last_result: null, last_error: null,
          chat_id: '123', message_thread_id: null, sphere: 'work', prompt: '過期提醒'
        },
        {
          id: 3, title: '第三項排程', kind: 'static', is_recurring: true, cron: '0 12 * * *',
          status: 'active', paused_at: null, last_run_at: null, last_result: null, last_error: null,
          chat_id: '123', message_thread_id: null, sphere: 'personal', prompt: '中午提醒'
        }
      ];

      const calls = [];
      await context.route('**/api/schedules/preview', route => route.fulfill({
        contentType: 'application/json', body: JSON.stringify({ ok: true, next_run: '2026-12-01 10:00:00' })
      }));
      await context.route('**/api/schedules**', route => {
        const url = route.request().url();
        if (url.includes('status=')) {
          return route.fulfill({
            contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: mockSchedules })
          });
        }
        const id = Number(url.match(/\/api\/schedules\/(\d+)/)?.[1]);
        const s = mockSchedules.find(m => m.id === id);
        if (url.endsWith('/pause')) {
          calls.push({ method: 'POST', path: `/api/schedules/${id}/pause` });
          if (s) s.paused_at = '2026-11-09 10:00:00';
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true }) });
        }
        if (url.endsWith('/resume')) {
          calls.push({ method: 'POST', path: `/api/schedules/${id}/resume` });
          if (id === 2 && s && s.cron === '2026-11-01 09:00') {
            return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '這個一次性排程的時間已過，請先修改時間' }) });
          }
          if (s) s.paused_at = null;
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true }) });
        }
        if (route.request().method() === 'DELETE') {
          calls.push({ method: 'DELETE', path: `/api/schedules/${id}` });
          const idx = mockSchedules.findIndex(m => m.id === id);
          if (idx !== -1) mockSchedules.splice(idx, 1);
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true }) });
        }
        if (route.request().method() === 'PUT') {
          const body = route.request().postDataJSON();
          calls.push({ method: 'PUT', path: `/api/schedules/${id}` });
          if (s && body.cron) s.cron = body.cron;
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true }) });
        }
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: s }) });
      });

      await page.goto('http://telebrain.test/?view=schedule');

      // 1. Pause a schedule
      const pauseBtn = page.locator('#schedule-action-pause');
      await pauseBtn.waitFor({ state: 'visible' });
      const deleteBtn = page.locator('#schedule-action-delete');
      assert.equal(await pauseBtn.evaluate(el => window.getComputedStyle(el).color), 'rgb(24, 24, 27)');
      assert.equal(await pauseBtn.evaluate(el => window.getComputedStyle(el).backgroundColor), 'rgb(255, 255, 255)');
      assert.equal(await deleteBtn.evaluate(el => window.getComputedStyle(el).color), 'rgb(180, 35, 24)');
      assert.equal(await deleteBtn.evaluate(el => window.getComputedStyle(el).backgroundColor), 'rgb(255, 255, 255)');

      assert.equal(await pauseBtn.innerText(), '暫停');
      await pauseBtn.click();
      await page.waitForFunction(() => document.getElementById('schedule-action-pause').textContent === '恢復');
      assert.equal(calls.some(c => c.path === '/api/schedules/1/pause'), true);
      assert.equal(await page.locator('#schedule-detail-status').innerText(), '已暫停');
      assert.equal(await page.locator('#schedule-action-status').innerText(), '已暫停');

      // 1b. Resume schedule 1
      await pauseBtn.click();
      await page.waitForFunction(() => document.getElementById('schedule-action-pause').textContent === '暫停');
      assert.equal(calls.some(c => c.path === '/api/schedules/1/resume'), true);
      assert.equal(await page.locator('#schedule-detail-status').innerText(), '啟用中');
      assert.equal(await page.locator('#schedule-action-status').innerText(), '已恢復');

      // 1c. Under "啟用中" filter, pausing preserves edits on schedule 1 and does not jump or PUT to schedule 3
      await page.locator('#schedule-list-filters [role="tab"]:has-text("啟用")').click();
      assert.equal(await page.evaluate(() => selectedScheduleId), 1);

      await page.locator('#schedule-field-title .schedule-btn-edit').click();
      await page.locator('#input-schedule-title').fill('修改中的活躍排程');
      await page.locator('#schedule-field-title .schedule-btn-confirm').click();
      assert.equal(await page.locator('#schedule-save-bar').isVisible(), true);
      assert.equal(await page.locator('#schedule-field-title .schedule-unsaved-badge').innerText(), '未儲存');

      await pauseBtn.click();
      await page.waitForFunction(() => document.getElementById('schedule-action-pause').textContent === '恢復');
      assert.equal(await page.evaluate(() => selectedScheduleId), 1, 'stays on schedule 1');
      assert.equal(await page.locator('#schedule-detail-status').innerText(), '已暫停');
      assert.equal(await page.locator('#schedule-action-status').innerText(), '已暫停');
      assert.equal(await page.locator('#schedule-detail-title').innerText(), '修改中的活躍排程');
      assert.equal(await page.locator('#schedule-field-title .schedule-unsaved-badge').innerText(), '未儲存');
      assert.equal(await page.locator('#schedule-save-bar').isVisible(), true);

      // Save the edits on schedule 1
      await page.locator('#schedule-btn-save').click();
      await page.waitForFunction(() => document.getElementById('schedule-save-bar').hidden);
      assert.equal(calls.some(c => c.path === '/api/schedules/1' && c.method === 'PUT'), true, 'PUT sent to schedule 1');
      assert.equal(calls.some(c => c.path === '/api/schedules/3' && c.method === 'PUT'), false, 'no PUT to schedule 3');

      // 2. Expired one-time resume
      await page.locator('#schedule-list-filters [role="tab"]:has-text("全部")').click();
      await page.locator('#schedule-list-items button[data-id="2"]').click();
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '過期一次性排程');
      assert.equal(await pauseBtn.innerText(), '恢復');
      await pauseBtn.click();
      const actionErr = page.locator('#schedule-action-error');
      await actionErr.waitFor({ state: 'visible' });
      assert.equal(await actionErr.innerText(), '這個一次性排程的時間已過，請先修改時間 請先在「重複」修改時間。');
      assert.equal(await pauseBtn.innerText(), '恢復');

      // 2b. Fix an expired one-time schedule
      const ruleRow = page.locator('#schedule-field-rule');
      await ruleRow.locator('button[aria-label="修改"]').click();
      await ruleRow.locator('.rule-date-input').fill('2026-12-01');
      await ruleRow.locator('.rule-once-time-input').fill('10:00');
      await ruleRow.locator('button[aria-label="確定"]').click();
      await page.locator('#schedule-btn-save').click();
      await page.waitForFunction(() => document.getElementById('schedule-save-bar').hidden);
      await pauseBtn.click();
      await page.waitForFunction(() => document.getElementById('schedule-action-pause').textContent === '暫停');
      assert.equal(calls.some(c => c.path === '/api/schedules/2/resume'), true);

      // 3. Pause instead of delete (on active schedule 3)
      await page.locator('#schedule-list-items button[data-id="3"]').click();
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '第三項排程');
      await page.locator('#schedule-action-delete').click();
      const confirmDialog = page.locator('#settings-apply-overlay');
      await confirmDialog.waitFor({ state: 'visible' });
      const altBtn = page.locator('#alternative-settings-apply');
      assert.equal(await altBtn.isVisible(), true);
      assert.equal(await altBtn.innerText(), '改為暫停');
      await altBtn.click();
      await page.waitForFunction(() => document.getElementById('settings-apply-overlay').hidden);
      await page.waitForFunction(() => document.getElementById('schedule-action-status')?.textContent === '已暫停');
      assert.equal(calls.some(c => c.path === '/api/schedules/3/pause'), true);
      assert.equal(calls.some(c => c.method === 'DELETE'), false);
      assert.equal(await page.locator('#schedule-action-status').innerText(), '已暫停');

      // 4. Delete a schedule
      await page.locator('#schedule-action-delete').click();
      await confirmDialog.waitFor({ state: 'visible' });
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('settings-apply-overlay').hidden);
      assert.equal(calls.some(c => c.path === '/api/schedules/3' && c.method === 'DELETE'), true);
      // Schedule 3 should no longer be listed
      await page.waitForFunction(() => document.querySelectorAll('#schedule-list-items button[data-id="3"]').length === 0);
      assert.equal(await page.locator('#schedule-list-items button[data-id="3"]').count(), 0);
      assert.equal(await page.locator('#schedule-action-status').innerText(), '已刪除');

      await context.close();
    });

    await check('selected schedule in the URL and navigation from overview', async () => {
      const { context, page } = await fixture(browser, { planning: true });
      const mockSchedules = [
        { id: 3, title: '總覽排程', kind: 'static', is_recurring: true, cron: '0 9 * * *', status: 'active', paused_at: null, last_run_at: null, last_result: null, last_error: null, chat_id: '123', sphere: 'personal', prompt: '排程三' },
        { id: 7, title: '排程七', kind: 'static', is_recurring: true, cron: '0 12 * * *', status: 'active', paused_at: null, last_run_at: null, last_result: null, last_error: null, chat_id: '123', sphere: 'personal', prompt: '排程七' },
      ];

      await context.route('**/api/schedules**', route => {
        const url = route.request().url();
        if (url.includes('status=')) {
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: mockSchedules }) });
        }
        const id = Number(url.match(/\/api\/schedules\/(\d+)/)?.[1]);
        const s = mockSchedules.find(m => m.id === id);
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: s }) });
      });

      await context.route('**/api/calendar**', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          ok: true, today: '2026-11-06', skipped_schedules: 0,
          items: [{ kind: 'schedule', id: 3, title: '總覽排程', time: '09:00', date: '2026-11-06' }]
        })
      }));

      // 1. Open from overview
      await page.goto('http://telebrain.test/?view=overview');
      const schItem = page.locator('.overview-schedule-item');
      await schItem.waitFor({ state: 'visible' });
      await schItem.click();

      // Schedule tool active, schedule 3 selected, URL contains view=schedule&section=3
      await page.waitForFunction(() => document.querySelector('nav.tools [data-tool="schedule"]')?.classList.contains('active'));
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '總覽排程');
      assert.equal(page.url().includes('view=schedule'), true);
      assert.equal(page.url().includes('section=3'), true);
      assert.equal(await page.locator('#schedule-list-filters [role="tab"][aria-selected="true"]').innerText(), '全部 2');

      // 2. Reload keeps the selection
      await page.goto('http://telebrain.test/?view=schedule&section=7');
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '排程七');
      assert.equal(await page.locator('#schedule-list-items button[data-id="7"]').getAttribute('aria-current'), 'true');

      // 3. Unknown id selects first listed schedule
      await page.goto('http://telebrain.test/?view=schedule&section=9999');
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '總覽排程');
      assert.equal(await page.locator('#schedule-list-items button[data-id="3"]').getAttribute('aria-current'), 'true');

      await context.close();
    });

    await check('stale schedule detail responses are discarded', async () => {
      const { context, page } = await fixture(browser);
      const mockSchedules = [
        { id: 1, title: '排程 A', kind: 'static', is_recurring: true, cron: '0 8 * * *', status: 'active', chat_id: '123', prompt: 'A內容' },
        { id: 2, title: '排程 B', kind: 'static', is_recurring: true, cron: '0 9 * * *', status: 'active', chat_id: '123', prompt: 'B內容' },
      ];
      await context.route('**/api/schedules**', async route => {
        const url = route.request().url();
        if (url.includes('status=')) {
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: mockSchedules }) });
        }
        if (url.includes('/api/schedules/1')) {
          await new Promise(r => setTimeout(r, 400));
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: mockSchedules[0] }) });
        }
        if (url.includes('/api/schedules/2')) {
          return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, schedule: mockSchedules[1] }) });
        }
        return route.continue();
      });

      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForFunction(() => document.querySelectorAll('#schedule-list-items button').length === 2);

      // Click schedule 1 (delayed 400ms) then immediately schedule 2 (fast)
      await page.locator('#schedule-list-items button[data-id="1"]').click();
      await page.locator('#schedule-list-items button[data-id="2"]').click();

      // Wait for schedule 2 to be rendered
      await page.waitForFunction(() => document.getElementById('schedule-detail-title')?.textContent === '排程 B');
      // Wait for schedule 1 delayed response to arrive
      await page.waitForTimeout(600);

      // Verify schedule 2 detail is NOT overwritten by the stale schedule 1 response
      assert.equal(await page.locator('#schedule-detail-title').innerText(), '排程 B');
      await context.close();
    });

    await check('inbox badge is white on translucent white while the inbox tab is selected and unchanged otherwise', async () => {
      const inbox = { ok: true, enabled: true, pending_count: 3, candidates: [], advice: [] };
      const colors = () => document.getElementById('inbox-badge') && (s => ({ color: s.color, background: s.backgroundColor }))(getComputedStyle(document.getElementById('inbox-badge')));
      const idle = await fixture(browser, { inbox });
      await idle.page.goto('http://telebrain.test/?view=overview');
      await idle.page.waitForFunction(() => document.getElementById('inbox-badge')?.textContent === '3');
      assert.equal(await idle.page.locator('nav.tools [data-tool="inbox"]').evaluate(el => el.classList.contains('active')), false);
      assert.deepEqual(await idle.page.evaluate(colors), { color: 'rgb(55, 48, 163)', background: 'rgb(224, 231, 255)' });
      assert.deepEqual(idle.errors, []);
      await idle.context.close();

      const active = await fixture(browser, { inbox });
      await active.page.goto('http://telebrain.test/?view=inbox');
      await active.page.waitForFunction(() => document.getElementById('inbox-badge')?.textContent === '3');
      assert.equal(await active.page.locator('nav.tools [data-tool="inbox"]').evaluate(el => el.classList.contains('active')), true);
      assert.deepEqual(await active.page.evaluate(colors), { color: 'rgb(255, 255, 255)', background: 'rgba(255, 255, 255, 0.2)' });
      await active.page.screenshot({ path: path.join(output, 'inbox-badge-active.png') });
      assert.deepEqual(active.errors, []);
      await active.context.close();
    });

    await check('inbox navigation item and badge reflect pending count and disabled state', async () => {
      // pending_count: 3
      const f1 = await fixture(browser, {
        inbox: { ok: true, enabled: true, pending_count: 3, candidates: [], advice: [] }
      });
      await f1.page.goto('http://telebrain.test/?view=overview');
      await f1.page.waitForFunction(() => document.getElementById('inbox-badge')?.textContent === '3');
      assert.equal(await f1.page.locator('#inbox-badge').isVisible(), true);
      assert.equal(await f1.page.locator('#inbox-badge').innerText(), '3');
      await f1.context.close();

      // pending_count: 0
      const f2 = await fixture(browser, {
        inbox: { ok: true, enabled: true, pending_count: 0, candidates: [], advice: [] }
      });
      await f2.page.goto('http://telebrain.test/?view=overview');
      await f2.page.waitForFunction(() => document.getElementById('inbox-badge')?.hidden === true);
      assert.equal(await f2.page.locator('#inbox-badge').isVisible(), false);
      await f2.context.close();

      // enabled: false
      const f3 = await fixture(browser, {
        inbox: { ok: true, enabled: false, pending_count: 5, candidates: [], advice: [] }
      });
      await f3.page.goto('http://telebrain.test/?view=overview');
      await f3.page.waitForFunction(() => document.getElementById('inbox-badge')?.hidden === true);
      assert.equal(await f3.page.locator('#inbox-badge').isVisible(), false);
      await f3.context.close();
    });

    await check('inbox routing resolves view and candidate or advice section in url', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          candidates: [{ id: 42, label: '候選42', expired: false }],
          advice: [{ id: 10, summary: '建議10', expired: false }]
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-42');
      await page.waitForFunction(() => document.querySelector('nav.tools [data-tool="inbox"]')?.getAttribute('aria-current') === 'page');
      assert.equal(await page.locator('#view-inbox').isVisible(), true);
      assert.equal(page.url().includes('view=inbox'), true);
      assert.equal(page.url().includes('section=candidate-42'), true);

      await page.goto('http://telebrain.test/?view=inbox&section=advice-10');
      await page.waitForFunction(() => document.querySelector('nav.tools [data-tool="inbox"]')?.getAttribute('aria-current') === 'page');
      assert.equal(page.url().includes('view=inbox'), true);
      assert.equal(page.url().includes('section=advice-10'), true);
      await context.close();
    });

    await check('inbox list groups candidates, advice, and collapses expired items in native details', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          last_digest_at: '2026-11-13T13:00:00Z',
          next_digest_at: '2026-11-14T13:00:00Z',
          pending_count: 2,
          candidates: [
            { id: 1, label: '週六前把投影機還給社團', chat_title: '大學室友', message_date: '2026-11-13 10:42:00', text: '投影機用完了嗎', expired: false },
            { id: 2, label: '過期候選', chat_title: '舊室友', message_date: '2026-11-01 10:42:00', text: '舊訊息', expired: true }
          ],
          advice: [
            { id: 20, chat_title: '外包窗口 小周', summary: '給小工具上線一個明確時程', questions: ['何時上線？'], next_step: '整理時程', reply_draft: '草稿', expired: false }
          ]
        }
      });
      await page.goto('http://telebrain.test/?view=inbox');
      await page.waitForFunction(() => document.querySelectorAll('#inbox-list-items button.inbox-item').length >= 2);

      // Groups and counts
      assert.equal(await page.locator('#inbox-group-candidates-title').innerText(), '待確認 1');
      assert.equal(await page.locator('#inbox-group-advice-title').innerText(), '建議 1');

      // Native details for expired
      const details = page.locator('#inbox-expired-details');
      assert.equal(await details.count(), 1);
      assert.equal(await details.evaluate(e => e.open), false);
      assert.equal(await details.locator('summary').innerText(), '已過期 1 · 不計入待處理');

      // Expand expired group
      await details.locator('summary').click();
      assert.equal(await details.evaluate(e => e.open), true);
      assert.equal(await details.locator('button.inbox-item').count(), 1);
      assert.match(await details.locator('button.inbox-item').innerText(), /過期候選/);

      await context.close();
    });

    await check('inbox shows nothing left when all items are handled', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          last_digest_at: null,
          next_digest_at: '2026-11-14T13:00:00Z',
          pending_count: 0,
          candidates: [],
          advice: []
        }
      });
      await page.goto('http://telebrain.test/?view=inbox');
      await page.waitForFunction(() => document.getElementById('inbox-detail')?.innerText.includes('都處理完了'));
      assert.match(await page.locator('#inbox-detail').innerText(), /都處理完了/);
      await context.close();
    });

    await check('inbox shows disabled state with link to settings when enabled is false', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: false
        }
      });
      await page.goto('http://telebrain.test/?view=inbox');
      await page.waitForFunction(() => document.getElementById('inbox-detail')?.innerText.includes('收件匣尚未啟用'));
      const link = page.locator('#inbox-detail a[href*="settings"]');
      assert.equal(await link.count(), 1);
      await context.close();
    });

    await check('unknown section in url selects first listed item', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 2,
          candidates: [
            { id: 1, label: '第一筆候選', chat_title: '大學室友', text: '內容', expired: false },
            { id: 2, label: '第二筆候選', chat_title: '同事', text: '內容2', expired: false }
          ],
          advice: []
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-9999');
      await page.waitForFunction(() => document.querySelector('#inbox-list-items button.inbox-item')?.getAttribute('aria-current') === 'true');
      const firstRow = page.locator('#inbox-list-items button.inbox-item').first();
      assert.equal(await firstRow.getAttribute('aria-current'), 'true');
      assert.equal(await firstRow.getAttribute('data-section'), 'candidate-1');
      await context.close();
    });

    await check('candidate detail accepts candidate and switches to next item', async () => {
      const inboxData = {
        ok: true,
        enabled: true,
        pending_count: 2,
        candidates: [
          { id: 1, label: '週六前把投影機還給社團', chat_title: '大學室友', message_date: '2026-11-13 10:42:00', text: '投影機用完了嗎', expired: false }
        ],
        advice: [
          { id: 20, chat_title: '外包窗口 小周', summary: '給小工具上線一個明確時程', questions: ['何時上線？'], next_step: '整理時程', reply_draft: '草稿', expired: false }
        ]
      };
      let accepted = false;
      const { context, page } = await fixture(browser, {
        inbox: inboxData,
        write: async (route) => {
          const u = new URL(route.request().url());
          if (u.pathname === '/api/inbox/candidates/1/accept') {
            accepted = true;
            return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true,"ref":"notion-123"}' });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-1');
      await page.waitForFunction(() => document.getElementById('inbox-cand-accept'));
      assert.equal(await page.locator('#inbox-cand-title').innerText(), '週六前把投影機還給社團');
      await page.locator('#inbox-cand-accept').click();
      await page.waitForFunction(() => document.querySelector('#inbox-list-items button.inbox-item[aria-current="true"]')?.dataset.section === 'advice-20');
      assert.equal(accepted, true);
      assert.equal(await page.locator('#inbox-list-items button[data-section="candidate-1"]').count(), 0);
      await context.close();
    });

    await check('candidate accept shows in-flight spinner while browsing other items', async () => {
      const inboxData = {
        ok: true,
        enabled: true,
        pending_count: 2,
        candidates: [
          { id: 1, label: '候選一', chat_title: '室友', text: '內容一', expired: false }
        ],
        advice: [
          { id: 20, chat_title: '窗口', summary: '建議二十', questions: ['問題'], next_step: '步驟', reply_draft: '草稿', expired: false }
        ]
      };
      let resolveAccept;
      const acceptPromise = new Promise(r => { resolveAccept = r; });
      const { context, page } = await fixture(browser, {
        inbox: inboxData,
        write: async (route) => {
          const u = new URL(route.request().url());
          if (u.pathname === '/api/inbox/candidates/1/accept') {
            await acceptPromise;
            return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-1');
      await page.waitForFunction(() => document.getElementById('inbox-cand-accept'));
      await page.locator('#inbox-cand-accept').click();

      // Candidate 1 row shows spinner
      await page.waitForFunction(() => document.querySelector('#inbox-list-items button[data-section="candidate-1"] .spin'));
      assert.equal(await page.locator('#inbox-cand-accept').isDisabled(), true);
      assert.match(await page.locator('#inbox-detail').innerText(), /正在交給助理整理成待辦/);

      // Browse to advice 20
      await page.locator('#inbox-list-items button[data-section="advice-20"]').click();
      await page.waitForFunction(() => document.querySelector('#inbox-list-items button[data-section="advice-20"]')?.getAttribute('aria-current') === 'true');

      // Candidate 1 still shows spinner
      assert.equal(await page.locator('#inbox-list-items button[data-section="candidate-1"] .spin').count(), 1);

      // Finish accept
      resolveAccept();
      await page.waitForFunction(() => document.querySelectorAll('#inbox-list-items button[data-section="candidate-1"]').length === 0);
      await context.close();
    });

    await check('candidate accept handles 502 sink failure and 504 timeout note', async () => {
      let failStatus = 502;
      let failBody = { ok: false, error: 'notion 無回應' };
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [{ id: 1, label: '候選一', chat_title: '室友', text: '內容一', expired: false }],
          advice: []
        },
        write: async (route) => {
          return route.fulfill({ status: failStatus, contentType: 'application/json', body: JSON.stringify(failBody) });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-1');
      await page.waitForFunction(() => document.getElementById('inbox-cand-accept'));

      // 502 Sink failure
      await page.locator('#inbox-cand-accept').click();
      await page.waitForFunction(() => !document.getElementById('inbox-cand-accept')?.disabled);
      assert.match(await page.locator('#inbox-action-error').innerText(), /notion 無回應/);

      // 504 Timeout
      failStatus = 504;
      failBody = { ok: false, error: '助理處理逾時' };
      await page.locator('#inbox-cand-accept').click();
      await page.waitForFunction(() => !document.getElementById('inbox-cand-accept')?.disabled);
      assert.match(await page.locator('#inbox-action-error').innerText(), /可稍後重新整理確認結果/);

      await context.close();
    });

    await check('candidate accept handles 400 already processed with reload', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [{ id: 1, label: '候選一', chat_title: '室友', text: '內容一', expired: false }],
          advice: []
        },
        write: async (route) => {
          return route.fulfill({ status: 400, contentType: 'application/json', body: '{"ok":false,"error":"這則已處理過"}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-1');
      await page.waitForFunction(() => document.getElementById('inbox-cand-accept'));
      await page.locator('#inbox-cand-accept').click();

      await page.waitForFunction(() => document.body.innerText.includes('這則已在 Telegram 處理過'));
      assert(true);
      await context.close();
    });

    await check('advice detail counts placeholders and highlights with text nodes', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [
            {
              id: 20,
              chat_title: '外包窗口 小周',
              summary: '給小工具上線一個明確時程',
              facts: '行事曆下週有評審',
              next_step: '整理出上線日期',
              questions: ['哪一天可用？', '維運誰負責？'],
              reply_draft: '小工具預計在 [請填入日期] 上線；舊版我可以在 [請填入日期] 前先給你，含 <b>HTML</b>。',
              expired: false
            }
          ]
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForFunction(() => document.getElementById('inbox-advice-draft'));

      // Placeholder count in heading
      const heading = page.locator('#inbox-draft-heading');
      assert.match(await heading.innerText(), /有 2 處要你自己填/);

      // Marks and highlight
      const marks = page.locator('#inbox-advice-draft mark.draft-placeholder');
      assert.equal(await marks.count(), 2);
      assert.equal(await marks.first().innerText(), '[請填入日期]');

      // Pure text node verification: <b> tag must NOT be rendered as an HTML element
      assert.equal(await page.locator('#inbox-advice-draft b').count(), 0);
      assert.match(await page.locator('#inbox-advice-draft').innerText(), /<b>HTML<\/b>/);

      // Facts section displayed
      assert.equal(await page.locator('#inbox-advice-facts').count(), 1);
      assert.match(await page.locator('#inbox-advice-facts').innerText(), /行事曆下週有評審/);

      // Questions displayed
      assert.equal(await page.locator('#inbox-advice-questions li').count(), 2);

      await context.close();
    });

    const memoAdvice = (id, more) => ({
      id, chat_title: 'ProjectX 開發群', thread_title: null, summary: 'v2.3 部署時間', facts: ['週五 18:00'], next_step: '', questions: [], reply_draft: null,
      sent_at: '2026-12-05 03:00:00', todo_ref: null, expired: false, kind: 'fyi', memo_tag: 'ProjectX 開發群', memories: [],
      memo: { title: 'ProjectX v2.3 部署時間', content: '2026-12-11 18:00 部署', tag: 'ProjectX', expires_at: '2999-12-12' }, ...more,
    });
    const openAdvice = async (section, advice, extra = {}) => {
      const inbox = { ok: true, enabled: true, pending_count: advice.length, candidates: [], advice };
      const fx = await fixture(browser, { inbox, ...extra });
      await fx.page.goto('http://telebrain.test/?view=inbox&section=' + section);
      await fx.page.locator('#inbox-advice-handled').waitFor();
      return fx;
    };
    const actionRow = page => page.locator('#inbox-advice-handled').evaluate(node => [...node.parentElement.querySelectorAll('button, .inbox-advice-todo')]
      .map(child => child.id + (child.classList.contains('inbox-btn-primary') ? ' primary' : '')));
    const memoReply = more => route => route.fulfill({ json: { ok: true, memory_id: 231, ...more } });

    // spectra-scenario: inbox-console / Informational Advice shows its label
    // spectra-scenario: inbox-console / Owner turns an informational Advice into an action
    await check('informational advice is labelled and the label switches the kind', async () => {
      const { context, page, calls, errors } = await openAdvice('advice-212', [memoAdvice(212), memoAdvice(215, { kind: 'action', memo: null, next_step: '回覆' })], { write: route => route.fulfill({ json: { ok: true } }) });
      assert.equal(await page.locator('#inbox-list-items [data-section="advice-212"] .inbox-kind').textContent(), '知會');
      assert.equal(await page.locator('#inbox-list-items [data-section="advice-215"] .inbox-kind').count(), 0);
      assert.equal(await page.locator('#inbox-advice-kind').textContent(), '知會');
      assert.deepEqual(await actionRow(page), ['inbox-advice-memo-save primary', 'inbox-advice-accept', 'inbox-advice-handled', 'inbox-advice-not-needed']);

      await page.locator('#inbox-advice-kind').click();
      assert.deepEqual(await page.locator('#inbox-advice-kind-menu [role="menuitem"]').allTextContents(), ['改成待辦', '改成追蹤']);
      await page.locator('#inbox-advice-kind-action').click();
      await page.waitForFunction(() => document.getElementById('inbox-advice-kind').textContent === '待辦');
      assert.deepEqual(calls.at(-1), { path: '/api/inbox/advice/212/kind', method: 'POST', body: { kind: 'action' } });
      assert.deepEqual(await actionRow(page), ['inbox-advice-accept primary', 'inbox-advice-memo-save', 'inbox-advice-handled', 'inbox-advice-not-needed']);
      assert.equal(await page.locator('#inbox-list-items [data-section="advice-212"] .inbox-kind').count(), 0);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Adding to todos switches the action row
    await check('adding an informational advice to todos makes saving keep it', async () => {
      const write = route => route.request().url().endsWith('/accept') ? route.fulfill({ json: { ok: true, ref: '60' } }) : memoReply()(route);
      const { context, page, errors } = await openAdvice('advice-212', [memoAdvice(212)], { write });
      await page.locator('#inbox-advice-accept').click();
      await page.waitForFunction(() => document.getElementById('inbox-advice-todo'));
      assert.equal(await page.locator('#inbox-advice-kind').textContent(), '待辦');
      assert.deepEqual(await actionRow(page), ['inbox-advice-todo', 'inbox-advice-memo-save', 'inbox-advice-handled', 'inbox-advice-not-needed']);

      await page.locator('#inbox-advice-memo-save').click();
      await page.locator('.inbox-saved-card').waitFor();
      assert.equal(await page.locator('#inbox-list-items [data-section="advice-212"]').count(), 1);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // 追蹤中的建議：since 是三天前（以現在時間算，台灣日曆天差 3）
    const threeDaysAgo = () => new Date(Date.now() - 3 * 86400000).toISOString();
    const trackAdvice = (id, tracking, more) => memoAdvice(id, {
      kind: 'track', memo: null, title: '等報價單 ' + id, summary: '對方說週五前給報價', next_step: '', reply_draft: null,
      tracking: { waiting_on: '王小明', waiting_for: '報價單', due_date: null, since: threeDaysAgo(), ...tracking }, ...more,
    });
    const trackActionRow = page => page.locator('#inbox-advice-nudge').evaluate(node => [...node.parentElement.querySelectorAll('button')]
      .map(child => child.id + (child.classList.contains('inbox-btn-primary') ? ' primary' : '')));
    const openTracked = async (section, advice, extra = {}) => {
      const inbox = { ok: true, enabled: true, pending_count: advice.filter(entry => entry.kind !== 'track').length, candidates: [], advice };
      const fx = await fixture(browser, { inbox, ...extra });
      await fx.page.goto('http://telebrain.test/?view=inbox&section=' + section);
      await fx.page.locator('#inbox-advice-nudge').waitFor();
      return { ...fx, inbox };
    };

    // spectra-scenario: inbox-console / Tracked advice has its own group
    await check('tracked advice has its own group showing whom it waits on, and is neither a suggestion nor expired', async () => {
      const advice = [
        trackAdvice(301, { due_date: '2026-12-19' }),
        memoAdvice(302, { kind: 'action', memo: null, next_step: '回覆' }),
        trackAdvice(303, { waiting_on: '李四' }),
        trackAdvice(304, { waiting_on: '陳五' }, { expired: true }),
      ];
      const inbox = { ok: true, enabled: true, pending_count: 1, candidates: [], advice };
      const { context, page, errors } = await fixture(browser, { inbox });
      await page.goto('http://telebrain.test/?view=overview');
      await page.waitForFunction(() => document.getElementById('overview-inbox-summary').textContent.includes('則建議'));
      assert.equal(await page.locator('#overview-inbox-summary').textContent(), '0 個待確認 · 1 則建議');
      await page.goto('http://telebrain.test/?view=inbox&section=advice-302');
      await page.locator('#inbox-advice-accept').waitFor();
      const layout = await page.locator('#inbox-list-items').evaluate(list => [...list.querySelectorAll('.inbox-group-header, button.inbox-item, summary')]
        .map(node => (node.classList.contains('inbox-item') ? node.dataset.section : node.textContent)));
      assert.deepEqual(layout, ['待確認 0', '建議 1', 'advice-302', '追蹤中 3', 'advice-301', 'advice-303', 'advice-304']);
      assert.equal(await page.locator('#inbox-expired-details').count(), 0, 'tracked advice is never expired');
      const row = id => page.locator(`#inbox-list-items [data-section="advice-${id}"]`);
      assert.equal(await row(301).locator('.inbox-kind').textContent(), '追蹤');
      assert.equal(await row(302).locator('.inbox-kind').count(), 0);
      assert.deepEqual(await row(301).locator(':scope > span').evaluateAll(nodes => nodes.map(node => node.className)), ['inbox-item-title-row', 'inbox-item-tracking', 'inbox-item-source'], 'the tracking line is the second line');
      assert.equal(await row(301).locator('.inbox-item-tracking').textContent(), '等 王小明 · 期限 12/19');
      assert.equal(await row(303).locator('.inbox-item-tracking').textContent(), '等 李四 · 已等 3 天');
      assert.equal(await page.evaluate(() => adviceKindLabel('track')), '追蹤');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Owner turns an informational Advice into an action
    await check('the kind label opens a menu of the other two kinds; switching to tracking reloads the tracking and the action row', async () => {
      const advice = [memoAdvice(302, { kind: 'action', memo: null, next_step: '回覆', title: '等王小明的報價' })];
      const inbox = { ok: true, enabled: true, pending_count: 1, candidates: [], advice };
      const write = route => {
        const body = route.request().postDataJSON();
        if (route.request().url().endsWith('/302/kind')) {
          advice[0] = { ...advice[0], kind: body.kind, tracking: body.kind === 'track' ? { waiting_on: '王小明', waiting_for: '等王小明的報價', due_date: null, since: threeDaysAgo() } : null };
          inbox.pending_count = body.kind === 'track' ? 0 : 1;
        }
        return route.fulfill({ json: { ok: true } });
      };
      const { context, page, calls, errors } = await fixture(browser, { inbox, write });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-302');
      await page.locator('#inbox-advice-accept').waitFor();
      const kind = page.locator('#inbox-advice-kind');
      assert.equal(await kind.getAttribute('aria-haspopup'), 'menu');
      assert.equal(await kind.getAttribute('aria-expanded'), 'false');

      await kind.focus();
      await page.keyboard.press('ArrowDown');
      assert.equal(await kind.getAttribute('aria-expanded'), 'true');
      assert.deepEqual(await page.locator('#inbox-advice-kind-menu [role="menuitem"]').allTextContents(), ['改成知會', '改成追蹤']);
      assert.equal(await page.evaluate(() => document.activeElement.id), 'inbox-advice-kind-fyi');
      await page.keyboard.press('ArrowDown');
      assert.equal(await page.evaluate(() => document.activeElement.id), 'inbox-advice-kind-track');
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#inbox-advice-kind-menu').isHidden(), true);
      assert.equal(await page.evaluate(() => document.activeElement.id), 'inbox-advice-kind', 'focus goes back to the label');
      assert.equal(calls.filter(call => call.path.endsWith('/kind')).length, 0, 'closing the menu changes nothing');

      await kind.click();
      await page.locator('#inbox-advice-kind-track').click();
      await page.waitForFunction(() => document.getElementById('inbox-advice-kind').textContent === '追蹤');
      assert.deepEqual(calls.filter(call => call.path.endsWith('/kind')), [{ path: '/api/inbox/advice/302/kind', method: 'POST', body: { kind: 'track' } }]);
      await page.locator('#inbox-tracking').waitFor();
      assert.deepEqual(await page.locator('#inbox-tracking dt').allTextContents(), ['等誰', '等什麼', '期限']);
      assert.deepEqual(await page.locator('#inbox-tracking dd').allTextContents(), ['王小明', '等王小明的報價', '沒有期限 · 已等 3 天']);
      assert.deepEqual(await trackActionRow(page), ['inbox-advice-nudge primary', 'inbox-advice-close', 'inbox-advice-not-needed']);
      assert.equal(await page.locator('#inbox-advice-accept, #inbox-advice-memo-save').count(), 0);
      assert.match(await page.locator('#inbox-group-tracked-title').textContent(), /^追蹤中 1$/);
      assert.equal(await page.locator('#inbox-group-advice-title').textContent(), '建議 0');

      await page.locator('#inbox-advice-kind').click();
      assert.deepEqual(await page.locator('#inbox-advice-kind-menu [role="menuitem"]').allTextContents(), ['改成待辦', '改成知會']);
      await page.locator('#inbox-advice-kind-action').click();
      await page.waitForFunction(() => document.getElementById('inbox-advice-kind').textContent === '待辦');
      assert.equal(await page.locator('#inbox-tracking').count(), 0);
      await page.locator('#inbox-advice-accept').waitFor();
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-tracking / Switching an Advice with a todo is refused
    await check('switching an advice that has a todo to tracking shows why and keeps its kind', async () => {
      const advice = [memoAdvice(302, { kind: 'action', memo: null, next_step: '回覆', title: '已轉待辦的建議', todo_ref: '88', todo_ids: [88] })];
      const inbox = { ok: true, enabled: true, pending_count: 0, candidates: [], advice };
      const write = route => route.fulfill({ status: 400, json: { ok: false, error: '這則已轉待辦，請在待辦裡處理' } });
      const { context, page, calls, errors } = await fixture(browser, { inbox, write });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-302');
      await page.locator('#inbox-advice-kind').click();
      await page.locator('#inbox-advice-kind-track').click();
      await page.locator('#todo-toast', { hasText: '這則已轉待辦，請在待辦裡處理' }).waitFor();
      assert.equal(await page.locator('#inbox-advice-kind').textContent(), '待辦');
      assert.equal(await page.locator('#inbox-tracking').count(), 0);
      assert.equal(calls.filter(call => call.path.endsWith('/302/kind')).length, 1);
      assert.deepEqual(errors.filter(error => !error.includes('400')), []);
      await context.close();
    });

    // spectra-scenario: inbox-tracking / Owner sets a deadline
    await check('editing the tracking posts whom and what is awaited and the due date, and shows a refused value', async () => {
      const answers = [];
      const write = route => {
        const request = route.request();
        if (!request.url().endsWith('/301/tracking')) return route.fulfill({ json: { ok: true } });
        const answer = answers.shift();
        if (answer) return route.fulfill({ status: answer.status, json: answer.body });
        const body = request.postDataJSON();
        return route.fulfill({ json: { ok: true, tracking: { ...body, since: '2026-12-10T15:00:00+08:00' } } });
      };
      const { context, page, calls, errors } = await openTracked('advice-301', [trackAdvice(301)], { write });
      await page.locator('#inbox-tracking-edit').click();
      assert.equal(await page.evaluate(() => document.activeElement.id), 'inbox-tracking-waiting-on');
      assert.equal(await page.locator('#inbox-tracking-waiting-on').inputValue(), '王小明');
      assert.equal(await page.locator('#inbox-tracking-waiting-for').inputValue(), '報價單');
      assert.equal(await page.locator('#inbox-tracking-due-date').inputValue(), '');

      answers.push({ status: 400, body: { ok: false, error: '等誰最多 40 字' } });
      await page.locator('#inbox-tracking-save').click();
      await page.locator('#inbox-tracking-error').waitFor();
      assert.equal(await page.locator('#inbox-tracking-error').textContent(), '等誰最多 40 字');

      await page.locator('#inbox-tracking-waiting-on').fill('王大明');
      await page.locator('#inbox-tracking-due-date').fill('2026-12-23');
      await page.locator('#inbox-tracking-save').click();
      await page.locator('#inbox-tracking-edit').waitFor();
      assert.deepEqual(calls.filter(call => call.path.endsWith('/tracking')).map(call => call.body), [
        { waiting_on: '王小明', waiting_for: '報價單', due_date: null },
        { waiting_on: '王大明', waiting_for: '報價單', due_date: '2026-12-23' },
      ]);
      assert.equal(await page.locator('#inbox-tracking dd[data-field="waiting_on"]').textContent(), '王大明');
      assert.match(await page.locator('#inbox-tracking dd[data-field="due_date"]').textContent(), /^(2026\/)?12\/23 · 已等 \d+ 天$/);
      assert.equal(await page.locator('#inbox-list-items [data-section="advice-301"] .inbox-item-tracking').textContent(), '等 王大明 · 期限 12/23');

      await page.locator('#inbox-tracking-edit').click();
      await page.locator('#inbox-tracking-clear-due').click();
      await page.locator('#inbox-tracking-save').click();
      await page.locator('#inbox-tracking-edit').waitFor();
      assert.equal(calls.filter(call => call.path.endsWith('/tracking')).at(-1).body.due_date, null, 'no due date is sent as null');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Nudge fills the reply box
    await check('nudge asks for a draft, shows a busy state, fills the send box and sends only on confirm', async () => {
      const send = { chat_id: -100777, chat_title: '業務群', thread_title: null, reply_to_text: '我週五前給你報價' };
      const thread = { messages: [], outbound: [], proposal: null, answers: {}, reply_draft: null, busy: false, send };
      const nudges = [];
      let release;
      const write = async route => {
        const request = route.request();
        if (request.url().endsWith('/301/nudge')) {
          const answer = nudges.shift();
          if (answer.wait) await answer.wait;
          return route.fulfill({ status: answer.status || 200, json: answer.body });
        }
        return route.fulfill({ json: { ok: true, message_id: 7001 } });
      };
      const { context, page, calls, errors } = await openTracked('advice-301', [trackAdvice(301)], { write, thread, sendToken: 'tok-1' });
      nudges.push({ wait: new Promise(resolve => { release = resolve; }), body: { ok: true, draft: '（助理代問）想確認一下報價單的進度，謝謝！' } });
      await page.locator('#inbox-advice-nudge').click();
      await page.waitForFunction(() => document.getElementById('inbox-advice-nudge').disabled);
      assert.equal(await page.locator('#inbox-advice-nudge').textContent(), '擬稿中…');
      assert.equal(await page.locator('.inbox-actions-row .inbox-busy-hint').isVisible(), true);
      release();
      await page.locator('#advice-send-overlay').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#advice-send-title').textContent(), '送出催促');
      assert.equal(await page.locator('#advice-send-text').inputValue(), '（助理代問）想確認一下報價單的進度，謝謝！');
      assert.equal(await page.locator('#advice-send-error').isHidden(), true);
      assert.equal(calls.filter(call => call.path.endsWith('/send')).length, 0, 'nothing is sent before the owner confirms');
      assert.equal(calls.filter(call => call.path.endsWith('/nudge')).length, 1);

      await page.locator('#advice-send-confirm').click();
      await page.locator('#advice-send-overlay').waitFor({ state: 'hidden' });
      const sent = calls.filter(call => call.path.endsWith('/send'));
      assert.equal(sent.length, 1);
      assert.equal(sent[0].body.text, '（助理代問）想確認一下報價單的進度，謝謝！');
      assert.equal(sent[0].body.origin_kind, 'draft');
      assert.equal(await page.locator('#inbox-nudge-draft .inbox-draft-body').textContent(), '（助理代問）想確認一下報價單的進度，謝謝！', 'the draft stays in the tracking section');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('a nudge draft that failed the automatic check still fills the send box with the reason, and a failed nudge shows its error', async () => {
      const send = { chat_id: -100777, chat_title: '業務群', thread_title: null, reply_to_text: null };
      const thread = { messages: [], outbound: [], proposal: null, answers: {}, reply_draft: null, busy: false, send };
      const nudges = [
        { status: 502, body: { ok: false, error: '擬催促訊息失敗，請稍後再試' } },
        { body: { ok: true, draft: '（助理代問）請看 https://example.com', refusal: '催促草稿沒通過檢查：含有連結' } },
      ];
      const write = route => {
        if (route.request().url().endsWith('/301/nudge')) {
          const answer = nudges.shift();
          return route.fulfill({ status: answer.status || 200, json: answer.body });
        }
        return route.fulfill({ json: { ok: true } });
      };
      const { context, page, calls, errors } = await openTracked('advice-301', [trackAdvice(301)], { write, thread });
      await page.locator('#inbox-advice-nudge').click();
      await page.locator('#inbox-advice-nudge-error').waitFor();
      assert.equal(await page.locator('#inbox-advice-nudge-error').textContent(), '擬催促訊息失敗，請稍後再試');
      assert.equal(await page.locator('#advice-send-overlay').isHidden(), true);

      await page.locator('#inbox-advice-nudge').click();
      await page.locator('#advice-send-overlay').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#advice-send-text').inputValue(), '（助理代問）請看 https://example.com');
      assert.equal(await page.locator('#advice-send-error').textContent(), '催促草稿沒通過檢查：含有連結');
      await page.locator('#advice-send-cancel').click();
      await page.locator('#advice-send-overlay').waitFor({ state: 'hidden' });
      assert.equal(await page.locator('#inbox-nudge-refusal').textContent(), '催促草稿沒通過檢查：含有連結');
      await page.locator('#inbox-nudge-open').click();
      await page.locator('#advice-send-overlay').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#advice-send-text').inputValue(), '（助理代問）請看 https://example.com', 'the kept draft opens again without another nudge');
      assert.equal(calls.filter(call => call.path.endsWith('/nudge')).length, 2);
      assert.equal(calls.filter(call => call.path.endsWith('/send')).length, 0);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('closing a tracked advice dismisses it as handled with an undo', async () => {
      const write = route => route.fulfill({ json: { ok: true } });
      const { context, page, calls, errors } = await openTracked('advice-301', [trackAdvice(301), memoAdvice(302, { kind: 'action', memo: null, next_step: '回覆' })], { write });
      await page.locator('#inbox-advice-close').click();
      await page.waitForFunction(() => !document.querySelector('#inbox-list-items [data-section="advice-301"]'));
      assert.deepEqual(calls.at(-1), { path: '/api/inbox/advice/301/dismiss', method: 'POST', body: { reason: 'handled' } });
      assert.equal(await page.locator('#todo-toast-text').textContent(), '已結案「等報價單 301」');
      assert.equal(await page.locator('#inbox-badge').textContent(), '1', 'closing a tracked advice leaves the pending count');
      await page.locator('#todo-toast-undo').click();
      await page.locator('#inbox-list-items [data-section="advice-301"]').waitFor();
      assert.equal(calls.at(-1).path, '/api/inbox/advice/301/restore');
      assert.match(await page.locator('#inbox-group-tracked-title').textContent(), /^追蹤中 1$/);
      assert.equal(await page.locator('#inbox-badge').textContent(), '1', 'restoring a tracked advice leaves the pending count');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-proactive-advice / New Advice shows its title
    // spectra-scenario: entity-id-prefix / Console and Mini App show the same id as the AI
    await check('advice shows its short title in the list and the detail heading, keeps the summary in the body and uses the title for the memo draft', async () => {
      const titled = memoAdvice(216, { kind: 'action', memo: null, next_step: '回覆', title: 'Paul 要新版 mock', summary: 'Paul 要求用最新版重做 mock，本週內要給。' });
      const old = memoAdvice(217, { kind: 'action', memo: null, next_step: '回覆', summary: '舊卡只有摘要' });
      const { context, page, errors } = await openAdvice('advice-216', [titled, old]);
      assert.match(await page.locator('#inbox-list-items [data-section="advice-216"]').innerText(), /A-216 Paul 要新版 mock/);
      assert.doesNotMatch(await page.locator('#inbox-list-items [data-section="advice-216"]').innerText(), /本週內要給/);
      assert.match(await page.locator('#inbox-list-items [data-section="advice-217"]').innerText(), /A-217 舊卡只有摘要/);
      assert.equal(await page.locator('#inbox-detail h2').first().innerText(), 'Paul 要新版 mock');
      assert.match(await page.locator('#inbox-detail').innerText(), /Paul 要求用最新版重做 mock，本週內要給。/);
      assert.deepEqual(await page.evaluate(() => memoDraftOf({ title: 'Paul 要新版 mock', summary: '長摘要', facts: [] }).title), 'Paul 要新版 mock');
      assert.deepEqual(await page.evaluate(() => [adoptedAdviceTitle({ title: '舊摘要', summary: '舊摘要' }, { summary: '新摘要' }), adoptedAdviceTitle({ title: '標題', summary: '舊摘要' }, { summary: '新摘要' }), adoptedAdviceTitle({ title: '標題', summary: 's' }, { title: '新標題' })]), ['新摘要', '標題', '新標題']);
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: inbox-console / Informational memo is saved in one press
    await check('an informational memo is saved in one press and can be undone', async () => {
      const write = route => route.request().url().endsWith('/restore') ? route.fulfill({ json: { ok: true } }) : memoReply({ dismissed: true })(route);
      const { context, page, calls, errors } = await openAdvice('advice-212', [memoAdvice(212)], { write });
      const card = page.locator('#inbox-memo-card');
      assert.equal(await card.locator('.inbox-memo-title').textContent(), 'ProjectX v2.3 部署時間');
      assert.equal(await card.locator('.inbox-memo-content').textContent(), '2026-12-11 18:00 部署');
      assert.deepEqual(await card.locator('.inbox-memo-chip').allTextContents(), ['ProjectX', '有效到 2999/12/12']);
      assert.match(await card.innerText(), /內容來自收件匣，存之前請確認/);
      assert.equal(await card.locator('input[type="radio"]').count(), 0, 'nothing related to replace');

      await page.locator('#inbox-advice-memo-save').click();
      await page.waitForFunction(() => !document.querySelector('#inbox-list-items [data-section="advice-212"]'));
      assert.deepEqual(calls.at(-1), { path: '/api/inbox/advice/212/memo', method: 'POST', body: { title: 'ProjectX v2.3 部署時間', content: '2026-12-11 18:00 部署', tag: 'ProjectX', expires_at: '2999-12-12' } });
      assert.equal(await page.locator('#todo-toast-text').textContent(), '已記下 M-231 · 卡片已收進已處理');
      await page.locator('#todo-toast-undo').click();
      await page.locator('#inbox-list-items [data-section="advice-212"]').waitFor();
      assert.equal(calls.at(-1).path, '/api/inbox/advice/212/restore');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Owner edits the draft and replaces an old memory
    await check('the owner edits the memo draft and replaces an old memory', async () => {
      let refused = true;
      const write = route => {
        if (!refused) return memoReply({ dismissed: true })(route);
        refused = false;
        return route.fulfill({ status: 400, json: { ok: false, error: '標題最多 60 字' } });
      };
      const related = { '/api/inbox/advice/212/related': { memories: [{ id: 17, display_title: 'ProjectX v2.2 部署時間', tag: 'ProjectX', expired: true, reason: '同標籤、標題相近' }] } };
      const { context, page, calls, errors } = await openAdvice('advice-212', [memoAdvice(212)], { write, related, memoryTags: ['ProjectX', '部門'] });
      const card = page.locator('#inbox-memo-card');
      await card.locator('label', { hasText: '取代 M-17 ProjectX v2.2 部署時間（已過期）' }).waitFor();
      assert.equal(await card.getByRole('radio', { name: '新增一筆' }).isChecked(), true);

      await card.locator('.inbox-memo-edit').click();
      await card.locator('datalist option').first().waitFor({ state: 'attached' });
      assert.deepEqual(await card.locator('datalist option').evaluateAll(nodes => nodes.map(node => node.value)), ['ProjectX', '部門']);
      await card.locator('.inbox-memo-input-title').fill('v2.3 部署改週日');
      const redrawn = await card.locator('.inbox-memo-input-title').evaluate(node => { node.setSelectionRange(2, 2); node.dataset.before = '1'; window.__tbEventSource._emit('inbox', '{}'); return true; });
      assert(redrawn);
      await page.waitForFunction(() => { const input = document.querySelector('#inbox-memo-card .inbox-memo-input-title'); return input && !input.dataset.before; });
      assert.deepEqual(await page.evaluate(() => [document.activeElement.value, document.activeElement.selectionStart]), ['v2.3 部署改週日', 2], 'a live redraw keeps the typed draft and the cursor');
      await card.getByRole('button', { name: '+1 週' }).click();
      assert.equal(await card.locator('.inbox-memo-input-expires').inputValue(), '2999-12-19');
      await card.getByRole('button', { name: '完成編輯' }).click();
      assert.equal(await card.locator('.inbox-memo-title').textContent(), 'v2.3 部署改週日');
      assert.equal(calls.length, 0, 'finishing the edit sends nothing');
      await card.locator('label', { hasText: '取代 M-17' }).click();

      await page.locator('#inbox-advice-memo-save').click();
      await card.locator('.inbox-error', { hasText: '標題最多 60 字' }).waitFor();
      assert.equal(await card.locator('.inbox-memo-title').textContent(), 'v2.3 部署改週日', 'an error keeps the draft');
      await page.locator('#inbox-advice-memo-save').click();
      await page.waitForFunction(() => !document.querySelector('#inbox-list-items [data-section="advice-212"]'));
      assert.deepEqual(calls.at(-1).body, { title: 'v2.3 部署改週日', content: '2026-12-11 18:00 部署', tag: 'ProjectX', expires_at: '2999-12-19', replace_id: 17 });
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Action Advice without memo opens a prefilled form
    // spectra-scenario: inbox-console / Saved action Advice shows the memory
    await check('an action advice without memo opens a prefilled form and then shows the memory', async () => {
      const summary = '請確認'.repeat(30);
      const advice = memoAdvice(215, { kind: 'action', memo: null, summary, facts: ['事實一', '事實二'], next_step: '回覆', thread_title: '部署', memo_tag: '部署' });
      const memories = [{ id: 232, content: 'x', title: null, display_title: 'x', tag: null, expired: false, chat_id: null, is_global: true, expires_at: null, source_advice_id: 215 }];
      const { context, page, calls, errors } = await openAdvice('advice-215', [advice], { write: memoReply({ memory_id: 232 }), memories });
      assert.equal(await page.locator('#inbox-memo-card').count(), 0);

      await page.locator('#inbox-advice-memo-save').click();
      const card = page.locator('#inbox-memo-card');
      assert.equal(await card.locator('.inbox-memo-input-title').inputValue(), summary.slice(0, 60));
      assert.equal(await card.locator('.inbox-memo-input-content').inputValue(), summary + '\n事實一\n事實二');
      assert.equal(await card.locator('.inbox-memo-input-tag').inputValue(), '部署');
      assert.equal(await card.locator('.inbox-memo-input-expires').inputValue(), '');
      assert.equal(calls.length, 0, 'the first press only opens the form');

      await page.locator('#inbox-advice-memo-save').click();
      await page.locator('.inbox-saved-card', { hasText: '已記下 M-232' }).waitFor();
      assert.deepEqual(calls.at(-1).body, { title: summary.slice(0, 60), content: summary + '\n事實一\n事實二', tag: '部署', expires_at: '' });
      assert.equal(await page.locator('#inbox-list-items [data-section="advice-215"]').count(), 1);
      await page.locator('.inbox-saved-card button', { hasText: '在情境頁查看' }).click();
      await page.waitForFunction(() => new URL(location.href).searchParams.get('view') === 'data' && document.activeElement?.dataset.id === '232');
      assert.deepEqual(errors, []);
      await context.close();
    });

    const savedMemory = (id, more) => ({
      id, title: 'ACME 採購窗口改為 Cathy', display_title: 'ACME 採購窗口改為 Cathy', content: 'ACME 採購窗口由 Ben 改為 Cathy（cathy@acme.example）。', tag: 'ACME',
      expires_at: null, expired: false, chat_id: null, is_global: true, source_advice_id: 215, ...more,
    });
    const savedAdvice = (more) => memoAdvice(215, { kind: 'action', next_step: '回覆', memories: [{ id: 233, display_title: 'ACME 採購窗口改為 Cathy' }], ...more });

    // spectra-scenario: inbox-console / Saved action Advice shows the stored memory
    await check('an advice with a saved memory shows the green saved card instead of the draft and the memo button', async () => {
      const related = { '/api/inbox/advice/215/related': { memories: [
        { id: 233, display_title: 'ACME 採購窗口改為 Cathy', tag: 'ACME', expired: false, reason: '同標籤' },
        { id: 17, display_title: 'ACME 舊窗口', tag: 'ACME', expired: true, reason: '同標籤' },
      ] } };
      const { context, page, calls, errors } = await openAdvice('advice-215', [savedAdvice()], { memories: [savedMemory(233, { expires_at: '2999-12-12' })], related, memoryTags: ['ACME'] });
      const card = page.locator('.inbox-saved-card');
      await card.locator('.inbox-saved-title').waitFor();
      assert.equal(await card.count(), 1);
      assert.equal(await card.locator('.inbox-saved-head').innerText().then(text => text.replace(/\s+/g, ' ').trim()), '已記下 M-233 在情境頁查看');
      assert.equal(await card.locator('.inbox-saved-title').textContent(), 'ACME 採購窗口改為 Cathy');
      assert.equal(await card.locator('.inbox-saved-content').textContent(), 'ACME 採購窗口由 Ben 改為 Cathy（cathy@acme.example）。');
      assert.deepEqual(await card.locator('.inbox-memo-chip').allTextContents(), ['# ACME', '有效到 2999/12/12']);
      assert.equal(await page.locator('#inbox-memo-card').count(), 0, 'no draft card');
      assert.deepEqual(await actionRow(page), ['inbox-advice-accept primary', 'inbox-advice-handled', 'inbox-advice-not-needed'], 'no 記下來 in the action row');
      assert.equal(await page.getByText('內容來自收件匣，存之前請確認').count(), 0);
      await page.screenshot({ path: path.join(output, 'inbox-memo-saved-1280.png'), fullPage: true });

      await page.locator('#inbox-memo-more').click();
      const form = page.locator('#inbox-memo-card');
      assert.equal(await form.locator('.inbox-memo-input-title').inputValue(), 'ProjectX v2.3 部署時間', 'prefilled from the draft');
      assert.deepEqual(await form.locator('.inbox-memo-choice').allTextContents(), ['新增一筆', '取代 M-17 ACME 舊窗口（已過期）'], 'the memory saved from this advice is not offered for replacing');
      await page.locator('.inbox-saved-card button', { hasText: '在情境頁查看' }).click();
      await page.waitForFunction(() => new URL(location.href).searchParams.get('view') === 'data');
      assert.equal(calls.some(call => call.method === 'POST'), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Saving another memory adds a card
    await check('saving another memory from the saved card adds a second card', async () => {
      const { context, page, calls, errors } = await openAdvice('advice-215', [savedAdvice()], { memories: [savedMemory(233)], write: memoReply({ memory_id: 234 }) });
      await page.locator('.inbox-saved-card .inbox-saved-title').waitFor();
      assert.equal(await page.locator('#inbox-memo-more').count(), 1);
      await page.locator('#inbox-memo-more').click();
      await page.locator('#inbox-memo-card .inbox-memo-input-title').fill('ACME 第二筆');
      assert.equal(await page.locator('#inbox-memo-more').count(), 0, 'the button gives way to the form');
      await page.locator('#inbox-memo-card button', { hasText: '記下來' }).click();
      await page.locator('.inbox-saved-card[data-id="234"]').waitFor();
      assert.deepEqual(calls.at(-1), { path: '/api/inbox/advice/215/memo', method: 'POST', body: { title: 'ACME 第二筆', content: '2026-12-11 18:00 部署', tag: 'ProjectX', expires_at: '2999-12-12' } });
      assert.deepEqual(await page.locator('.inbox-saved-card').evaluateAll(nodes => nodes.map(node => node.dataset.id)), ['233', '234'], 'in id order');
      assert.equal(await page.locator('#inbox-memo-card').count(), 0, 'the form is closed');
      assert.equal(await page.locator('.inbox-saved-card[data-id="233"] #inbox-memo-more').count(), 0, 'only the last card offers another');
      assert.equal(await page.locator('.inbox-saved-card[data-id="234"] #inbox-memo-more').count(), 1);
      await page.locator('#inbox-memo-more').click();
      await page.locator('#inbox-memo-card button', { hasText: '取消' }).click();
      assert.equal(await page.locator('#inbox-memo-card').count(), 0);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Deleted saved memory
    await check('a saved memory that was deleted is shown as deleted', async () => {
      const { context, page, errors } = await openAdvice('advice-215', [savedAdvice()], { memories: [] });
      await page.locator('.inbox-saved-card', { hasText: '這筆記憶已刪除' }).waitFor();
      assert.equal(await page.locator('.inbox-saved-card').innerText().then(text => text.replace(/\s+/g, ' ').trim()), '已記下 M-233（這筆記憶已刪除） 再記一筆');
      assert.equal(await page.locator('.inbox-saved-card button', { hasText: '在情境頁查看' }).count(), 0);
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: inbox-console / Related section expands a memory
    await check('the related section expands a memory and selects an open advice', async () => {
      const related = { '/api/inbox/advice/212/related': {
        memories: [{ id: 198, display_title: '測試環境網址', tag: 'ProjectX', expired: false, reason: '同標籤' }],
        advice: [{ id: 209, summary: 'hotfix 流程', status: '待處理', reason: '同群組' }, { id: 188, summary: 'v2.2 部署通知全文', status: '已處理', reason: '同話題' }],
      } };
      const memories = [{ id: 198, content: 'https://staging.test.invalid，帳號找 Amy', display_title: '測試環境網址' }];
      const { context, page, errors } = await openAdvice('advice-212', [memoAdvice(212), memoAdvice(209, { summary: 'hotfix 流程' })], { related, memories });
      const section = page.locator('#inbox-related');
      await section.waitFor();
      assert.equal(await section.locator('h3').evaluate(node => node.firstChild.textContent), '相關 · 3');
      assert.deepEqual(await section.locator('.inbox-related-item').evaluateAll(nodes => nodes.map(node => [node.querySelector('.inbox-related-kind').textContent, node.querySelector('.inbox-related-reason').textContent, node.classList.contains('is-old')])),
        [['記憶', '同標籤', false], ['卡片', '同群組 · 待處理', false], ['卡片', '同話題 · 已處理', true]]);

      await section.locator('.inbox-related-item', { hasText: 'M-198' }).click();
      await section.locator('.inbox-related-peek', { hasText: '帳號找 Amy' }).waitFor();
      await section.locator('.inbox-related-item', { hasText: 'A-188' }).click();
      await section.locator('.inbox-related-peek', { hasText: 'v2.2 部署通知全文' }).waitFor();
      await section.locator('.inbox-related-item', { hasText: 'A-209' }).click();
      await page.waitForFunction(() => document.querySelector('#inbox-list-items [aria-current="true"]')?.dataset.section === 'advice-209');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / No related items hides the section
    await check('nothing related leaves no related section', async () => {
      const { context, page, errors } = await openAdvice('advice-212', [memoAdvice(212)]);
      await page.waitForResponse(response => response.url().endsWith('/related'), { timeout: 2000 }).catch(() => {});
      await page.waitForTimeout(200);
      assert.equal(await page.locator('#inbox-related').count(), 0);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('the proposal box shows the proposed memo and kind', async () => {
      const proposal = { memo: { title: 'ProjectX v2.3 部署時間', content: '2026-12-11 18:00 部署', tag: 'ProjectX', expires_at: '2999-12-13' }, kind: 'action', stale: false };
      const thread = { messages: [], proposal, answers: {}, reply_draft: null, busy: false };
      const { context, page, errors } = await openAdvice('advice-212', [memoAdvice(212)], { thread, write: route => route.fulfill({ json: { ok: true } }) });
      const box = page.locator('.inbox-proposal-box');
      await box.waitFor();
      assert.deepEqual(await box.locator('.inbox-proposal-label').allTextContents(), ['記憶草稿', '卡片類型']);
      assert.match(await box.locator('[data-field="memo"] .inbox-proposal-old').textContent(), /有效期：2999-12-12/);
      assert.match(await box.locator('[data-field="memo"] .inbox-proposal-body').textContent(), /有效期：2999-12-13/);
      assert.equal(await box.locator('[data-field="kind"] .inbox-proposal-old').textContent(), '知會');
      assert.equal(await box.locator('[data-field="kind"] .inbox-proposal-body').textContent(), '待辦');
      await page.locator('#inbox-proposal-adopt').click();
      await page.waitForFunction(() => document.getElementById('inbox-advice-kind').textContent === '待辦');
      assert.deepEqual(await page.locator('#inbox-memo-card .inbox-memo-chip').allTextContents(), ['ProjectX', '有效到 2999/12/13']);
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Advice added to todos moves to its own group
    await check('advice added to todos has its own group and is not counted', async () => {
      const entry = (id, extra) => ({ id, chat_title: '客戶群', summary: '事項 ' + id, next_step: '回覆', questions: [], reply_draft: '', todo_ref: null, expired: false, ...extra });
      const inbox = { ok: true, enabled: true, pending_count: 1, candidates: [], advice: [entry(198), entry(197, { todo_ref: '58' }), entry(150, { todo_ref: '41', expired: true })] };
      const { context, page } = await fixture(browser, { inbox, write: route => route.fulfill({ json: { ok: true, ref: '60' } }) });
      const layout = () => page.locator('#inbox-list-items').evaluate(list => [...list.querySelectorAll('.inbox-group-header, button.inbox-item, summary')].map(node => node.classList.contains('inbox-item')
        ? node.dataset.section + (node.querySelector('.inbox-item-todo') ? ' ' + node.querySelector('.inbox-item-todo').textContent : '')
        : node.textContent));
      await page.goto('http://telebrain.test/?view=overview');
      await page.waitForFunction(() => document.getElementById('overview-inbox-summary').textContent.includes('則建議'));
      assert.equal(await page.locator('#overview-inbox-summary').textContent(), '0 個待確認 · 1 則建議');
      await page.goto('http://telebrain.test/?view=inbox&section=advice-198');
      await page.locator('#inbox-advice-accept').waitFor();
      assert.deepEqual(await layout(), ['待確認 0', '建議 1', 'advice-198', '已轉待辦 2', 'advice-197 T-58', 'advice-150 T-41']);

      await page.locator('#inbox-advice-accept').click();
      await page.waitForFunction(() => document.getElementById('inbox-group-advice-title').textContent === '建議 0');
      assert.deepEqual(await layout(), ['待確認 0', '建議 0', '已轉待辦 3', 'advice-198 T-60', 'advice-197 T-58', 'advice-150 T-41']);
      assert.equal(await page.locator('#inbox-badge').isVisible(), false, 'nothing is pending');
      assert.equal(await page.locator('#inbox-list-items [data-section="advice-198"]').getAttribute('aria-current'), 'true');

      await page.locator('#inbox-list-items [data-section="advice-197"]').click();
      await page.locator('#inbox-advice-not-needed').click();
      await page.waitForFunction(() => document.getElementById('inbox-group-followed-title').textContent === '已轉待辦 2');
      assert.equal(await page.locator('#inbox-badge').isVisible(), false);
      assert.equal(await page.locator('#inbox-list-items summary').count(), 0, 'an old advice with a todo is not expired');
      await context.close();
    });

    // spectra-scenario: inbox-proactive-advice / Two todos for one Advice
    // spectra-scenario: entity-id-prefix / Several todos for one advice
    await check('advice with several todos shows all of them in the card and the list and is not pending', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 0,
          candidates: [],
          advice: [{
            id: 80, chat_title: '客戶群', summary: '拆成兩件', next_step: '', questions: [], reply_draft: '',
            todo_ref: '15', todo_ids: [12, 15], expired: false
          }]
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-80');
      await page.locator('#inbox-advice-todo').waitFor();
      assert.equal(await page.locator('#inbox-advice-todo').textContent(), '已加入待辦 T-12、T-15');
      assert.equal(await page.locator('#inbox-advice-accept').count(), 0);
      assert.equal(await page.locator('.inbox-item-todo').innerText(), 'T-12、T-15');
      assert.equal(await page.locator('.inbox-item-todo').evaluate(node => node.closest('.inbox-item') !== null), true);
      await context.close();
    });

    await check('advice detail adds the source to todos and keeps the advice listed', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{
            id: 70,
            chat_title: '客戶群',
            summary: '登入問題',
            next_step: '看錯誤',
            questions: [],
            reply_draft: '',
            todo_ref: null,
            expired: false
          }]
        },
        write: async route => route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: '{"ok":true,"ref":"42"}'
        })
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-70');
      await page.locator('#inbox-advice-accept').waitFor();
      const pendingRow = await page.locator('#inbox-advice-accept').evaluate(node => {
        const row = node.closest('.inbox-actions-row');
        const dismiss = document.getElementById('inbox-advice-handled');
        return {
          same: !!(row && dismiss && dismiss.parentElement === row),
          children: row ? [...row.children].map(el => el.id || el.className) : []
        };
      });
      assert.equal(pendingRow.same, true);
      assert.deepEqual(pendingRow.children, ['inbox-advice-accept', 'inbox-advice-memo-save', 'inbox-advice-handled', 'inbox-advice-not-needed', 'inbox-busy-hint']);
      assert.deepEqual(await page.locator('#inbox-advice-handled, #inbox-advice-not-needed').evaluateAll(nodes => nodes.map(node => node.getAttribute('class'))), ['inbox-btn-secondary btn-icon', 'inbox-btn-secondary btn-icon']);
      assert.deepEqual(await page.locator('#inbox-advice-accept, #inbox-advice-handled, #inbox-advice-not-needed').evaluateAll(nodes => nodes.map(node => [node.textContent, node.getAttribute('aria-label'), node.querySelector('use').getAttribute('href')])), [['加入待辦', null, '#i-plus'], ['', '已處理', '#i-check'], ['', '不需要', '#i-x']]);
      await page.locator('#inbox-advice-accept').click();
      await page.waitForFunction(() => document.getElementById('inbox-advice-todo'));
      assert.equal(await page.locator('#inbox-advice-todo').textContent(), '已加入待辦 T-42');
      assert.equal(await page.locator('#inbox-advice-accept').count(), 0);
      const addedRow = await page.locator('#inbox-advice-todo').evaluate(node => {
        const row = node.closest('.inbox-actions-row');
        const dismiss = document.getElementById('inbox-advice-handled');
        return {
          same: !!(row && dismiss && dismiss.parentElement === row),
          children: row ? [...row.children].map(el => el.id || el.className) : []
        };
      });
      assert.equal(addedRow.same, true);
      assert.deepEqual(addedRow.children, ['inbox-advice-todo', 'inbox-advice-memo-save', 'inbox-advice-handled', 'inbox-advice-not-needed']);
      assert.equal(await page.locator('#inbox-list-items [data-section="advice-70"]').count(), 1);
      await context.close();
    });

    await check('advice detail shows an existing todo ref without the add control', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{
            id: 70,
            chat_title: '客戶群',
            summary: '登入問題',
            next_step: '看錯誤',
            questions: [],
            reply_draft: '',
            todo_ref: '#42',
            expired: false
          }]
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-70');
      await page.waitForFunction(() => document.getElementById('inbox-advice-todo'));
      assert.equal(await page.locator('#inbox-advice-todo').textContent(), '已加入待辦 T-42');
      assert.equal(await page.locator('#inbox-advice-accept').count(), 0);
      const addedRow = await page.locator('#inbox-advice-todo').evaluate(node => {
        const row = node.closest('.inbox-actions-row');
        const dismiss = document.getElementById('inbox-advice-handled');
        return {
          same: !!(row && dismiss && dismiss.parentElement === row),
          children: row ? [...row.children].map(el => el.id || el.className) : []
        };
      });
      assert.equal(addedRow.same, true);
      assert.deepEqual(addedRow.children, ['inbox-advice-todo', 'inbox-advice-memo-save', 'inbox-advice-handled', 'inbox-advice-not-needed']);
      assert.deepEqual(await page.locator('#inbox-advice-handled, #inbox-advice-not-needed').evaluateAll(nodes => nodes.map(node => node.getAttribute('class'))), ['inbox-btn-secondary btn-icon', 'inbox-btn-secondary btn-icon']);
      await context.close();
    });

    await check('advice detail shows the sink error and restores the add control', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{
            id: 70,
            chat_title: '客戶群',
            summary: '登入問題',
            next_step: '看錯誤',
            questions: [],
            reply_draft: '',
            todo_ref: null,
            expired: false
          }]
        },
        write: async route => route.fulfill({
          status: 502,
          contentType: 'application/json',
          body: '{"ok":false,"error":"notion 無回應"}'
        })
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-70');
      await page.locator('#inbox-advice-accept').click();
      await page.waitForFunction(() => document.getElementById('inbox-advice-accept-error') && !document.getElementById('inbox-advice-accept-error').hidden);
      assert.match(await page.locator('#inbox-advice-accept-error').textContent(), /notion 無回應/);
      assert.equal(await page.locator('#inbox-advice-accept').isEnabled(), true);
      await context.close();
    });

    await check('advice detail copy draft writes to clipboard and handles denial', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [
            {
              id: 20,
              chat_title: '窗口',
              summary: '建議',
              next_step: '下一步',
              questions: [],
              reply_draft: '草稿內容全文',
              expired: false
            }
          ]
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForFunction(() => document.getElementById('inbox-advice-copy'));

      // 1. Success copy
      await page.evaluate(() => {
        window.__copied = '';
        const cb = { writeText: async (text) => { window.__copied = text; } };
        try { Object.defineProperty(navigator, 'clipboard', { value: cb, configurable: true }); }
        catch (_) { navigator.clipboard.writeText = cb.writeText; }
      });
      await page.locator('#inbox-advice-copy').click();
      await page.waitForFunction(() => document.getElementById('inbox-copy-status')?.textContent === '已複製');
      assert.equal(await page.evaluate(() => window.__copied), '草稿內容全文');
      assert.equal(await page.locator('#inbox-advice-copy').isEnabled(), true);

      // 2. Denied copy
      await page.evaluate(() => {
        const cb = { writeText: async () => { throw new Error('Permission denied'); } };
        try { Object.defineProperty(navigator, 'clipboard', { value: cb, configurable: true }); }
        catch (_) { navigator.clipboard.writeText = cb.writeText; }
      });
      await page.locator('#inbox-advice-copy').click();
      await page.waitForFunction(() => document.getElementById('inbox-copy-status')?.textContent === '複製失敗');
      assert.equal(await page.locator('#inbox-advice-copy').isEnabled(), true);

      await context.close();
    });

    // 建議一鍵代發的假伺服器：討論串帶 send 時才有按鈕；送出請求記下標頭與內容，依序回腳本裡的答案
    const adviceSendServer = ({ send = { chat_id: -100777, chat_title: '業務群', thread_title: null, reply_to_text: '麻煩給我一份報價單，謝謝' }, draft = 'Ben 你好，報價單我這兩天整理給你。', answers = [] } = {}) => {
      const thread = { messages: [], outbound: [], proposal: null, answers: {}, reply_draft: draft, busy: false, send };
      const sends = [];
      const options = {
        sendToken: 'tok-1',
        thread,
        inbox: {
          ok: true, enabled: true, pending_count: 1, candidates: [],
          advice: [{ id: 20, chat_title: '業務群', summary: '回覆 Ben 報價單', next_step: '先問數量', questions: ['需要報價的數量大約多少？', '希望的交期是什麼時候？'], reply_draft: draft, expired: false }]
        },
        write: async route => {
          const request = route.request();
          if (!request.url().endsWith('/api/inbox/advice/20/send')) return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
          sends.push({ token: request.headers()['x-telebrain-send-token'], body: request.postDataJSON() });
          const answer = answers.shift() || { status: 200, body: { ok: true, message_id: 7001 } };
          if (answer.status === 200) {
            thread.outbound = [...thread.outbound, { id: sends.length, origin: 'manual', origin_kind: sends.at(-1).body.origin_kind, text: sends.at(-1).body.text, status: 'sent', error: null, destination: '業務群', created_at: '2026-11-06 04:10:00' }];
          }
          return route.fulfill({ status: answer.status, contentType: 'application/json', body: JSON.stringify(answer.body) });
        },
      };
      return { thread, sends, options };
    };

    // 觸發一次收件匣即時事件，等詳情主欄換新、代問按鈕回來
    const redrawAdviceDetail = async page => {
      await page.evaluate(() => { document.querySelector('.inbox-detail-main').dataset.before = '1'; window.__emitLiveEvent('inbox'); });
      await page.waitForFunction(() => { const main = document.querySelector('.inbox-detail-main'); return main && !main.dataset.before; });
      await page.locator('#inbox-advice-ask-0').waitFor();
    };
    const focused = page => page.evaluate(() => { const node = document.activeElement; return [node.id, node.value, node.selectionStart, node.selectionEnd, node.dataset.before]; });

    await check('typing in an advice survives a live redraw and stays with that advice', async () => {
      const server = adviceSendServer();
      server.options.inbox.advice.push({ id: 21, chat_title: '客戶群', summary: '另一張建議', next_step: '回覆', questions: [], reply_draft: '草稿二', expired: false });
      server.options.inbox.pending_count = 2;
      const { context, page, errors } = await fixture(browser, server.options);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.locator('#inbox-advice-ask-0').waitFor();

      const input = page.locator('#inbox-thread-input');
      await input.fill('打到一半的回覆');
      await input.evaluate(node => { node.setSelectionRange(2, 4); node.dataset.before = '1'; });
      await redrawAdviceDetail(page);
      assert.deepEqual(await focused(page), ['inbox-thread-input', '打到一半的回覆', 2, 4, '1'], 'the discussion box keeps its text, focus and selection');
      assert.equal(await page.locator('.inbox-detail-main').count(), 1);

      await page.locator('#inbox-advice-ask-0').click();
      const dialog = page.locator('#advice-send-text');
      await dialog.fill('改到一半的問題');
      await dialog.evaluate(node => { node.setSelectionRange(1, 3); node.dataset.before = '1'; });
      await redrawAdviceDetail(page);
      assert.deepEqual(await focused(page), ['advice-send-text', '改到一半的問題', 1, 3, '1'], 'the send dialog keeps its text, focus and selection');
      await page.locator('#advice-send-cancel').click();

      await page.locator('#inbox-list-items [data-section="advice-21"]').click();
      await page.waitForFunction(() => document.querySelector('#inbox-thread-root')?.dataset.adviceId === '21');
      assert.equal(await input.inputValue(), '', 'the text typed for one advice does not follow to another');
      await page.locator('#inbox-list-items [data-section="advice-20"]').click();
      await page.waitForFunction(() => document.querySelector('#inbox-thread-root')?.dataset.adviceId === '20');
      assert.equal(await input.inputValue(), '');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('a live redraw keeps the cursor in the form of another memo', async () => {
      const memories = [{ id: 232, content: 'x', title: null, display_title: 'x', tag: null, expired: false, chat_id: null, is_global: true, expires_at: null, source_advice_id: 212 }];
      const { context, page, errors } = await openAdvice('advice-212', [memoAdvice(212, { memories: [{ id: 232, display_title: 'x' }] })], { memories });
      await page.locator('#inbox-memo-more').click();
      const title = page.locator('#inbox-memo-card .inbox-memo-input-title');
      await title.fill('打到一半');
      await title.evaluate(node => node.setSelectionRange(1, 1));
      // 重畫畫一次表單，重讀記憶回來再畫一次
      await page.evaluate(() => {
        window.__memoCards = 0;
        new MutationObserver(records => records.forEach(record => record.addedNodes.forEach(node => { if (node.id === 'inbox-memo-card') window.__memoCards++; })))
          .observe(document.getElementById('inbox-detail'), { childList: true, subtree: true });
        window.__emitLiveEvent('inbox');
      });
      await page.waitForFunction(() => window.__memoCards >= 2);
      assert.deepEqual(await page.evaluate(() => [document.activeElement.value, document.activeElement.selectionStart]), ['打到一半', 1]);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('advice send buttons are not shown while the discussion has no send target', async () => {
      const server = adviceSendServer({ send: null });
      const { context, page } = await fixture(browser, server.options);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForFunction(() => document.getElementById('inbox-thread-count') && document.getElementById('inbox-advice-draft'));
      await page.waitForTimeout(150);
      assert.equal(await page.locator('#inbox-advice-send, [id^="inbox-advice-ask-"]').count(), 0);
      await context.close();
    });

    // spectra-scenario: advice-send / Owner edits and sends a question
    // spectra-scenario: advice-send / Buttons shown without any switch
    // spectra-scenario: advice-send / Discussion lists a manual send
    await check('advice send: the owner edits a question in the confirmation, sends it once, and the discussion lists it as sent by the owner', async () => {
      const server = adviceSendServer();
      const { context, page } = await fixture(browser, server.options);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.locator('#inbox-advice-ask-0').waitFor();
      assert.equal(await page.locator('[id^="inbox-advice-ask-"]').count(), 2);
      assert.equal(await page.locator('#inbox-advice-send').isEnabled(), true);

      await page.locator('#inbox-advice-ask-0').click();
      assert.equal(await page.locator('#advice-send-overlay').isVisible(), true);
      assert.equal(await page.locator('#advice-send-title').innerText(), '代問這一題');
      const destination = await page.locator('#advice-send-dest').innerText();
      assert(destination.includes('你的帳號') && destination.includes('業務群') && destination.includes('chat id -100777') && destination.includes('麻煩給我一份報價單，謝謝'), destination);
      assert.equal(await page.locator('#advice-send-text').inputValue(), '需要報價的數量大約多少？');
      assert.equal(server.sends.length, 0, 'nothing is sent before the confirmation');
      await page.screenshot({ path: path.join(output, 'advice-send-confirm.png') });

      await page.locator('#advice-send-text').fill('想確認一下，這次需要報價的數量大約多少呢？');
      await page.locator('#advice-send-confirm').click();
      await page.waitForFunction(() => document.getElementById('advice-send-overlay').hidden);

      assert.equal(server.sends.length, 1);
      assert.equal(server.sends[0].token, 'tok-1');
      assert.deepEqual({ ...server.sends[0].body, idempotency_key: typeof server.sends[0].body.idempotency_key }, { text: '想確認一下，這次需要報價的數量大約多少呢？', origin_kind: 'question', question_index: 0, idempotency_key: 'string' });
      assert(server.sends[0].body.idempotency_key.length > 0);
      await page.locator('.inbox-thread-msg[data-role="owner-send"]').waitFor();
      const entry = page.locator('.inbox-thread-msg[data-role="owner-send"]');
      assert.equal(await entry.locator('.inbox-thread-who').innerText(), '你代發');
      assert.equal(await entry.locator('.inbox-thread-bubble').innerText(), '想確認一下，這次需要報價的數量大約多少呢？');
      assert.match(await entry.locator('.inbox-thread-meta').innerText(), /12:10 · 已發到 業務群/);
      await page.screenshot({ path: path.join(output, 'advice-send-detail.png') });
      await context.close();
    });

    // spectra-scenario: advice-send / Answered question has no ask button
    await check('advice send: an answered question has no ask button, also when the answer arrives later', async () => {
      const server = adviceSendServer();
      server.thread.answers = { '0': '大約 200 組' };
      const { context, page } = await fixture(browser, server.options);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.locator('#inbox-advice-ask-1').waitFor();
      assert.equal(await page.locator('#inbox-advice-ask-0').count(), 0, 'the answered question is not asked');
      assert.match(await page.locator('#inbox-advice-questions li').nth(0).innerText(), /✓ 已回答/);

      server.thread.answers = { '0': '大約 200 組', '1': '下週五' };
      await page.evaluate(() => refreshAdviceThread());
      await page.waitForFunction(() => document.querySelectorAll('[id^="inbox-advice-ask-"]').length === 0);
      assert.equal(await page.locator('#inbox-advice-send').count(), 1, 'the draft keeps its send button');

      // a blank answer is not an answer
      server.thread.answers = { '0': '  ' };
      await page.evaluate(() => refreshAdviceThread());
      await page.waitForFunction(() => document.querySelectorAll('[id^="inbox-advice-ask-"]').length === 2);
      await context.close();
    });

    // spectra-scenario: advice-send / Draft with placeholder cannot be sent
    await check('advice send: a draft with an unfilled placeholder disables the send button and says how many', async () => {
      const server = adviceSendServer({ draft: '好的，我們的報價是 [請填入單價]，交期約兩週。' });
      const { context, page } = await fixture(browser, server.options);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.locator('#inbox-advice-send').waitFor();
      assert.equal(await page.locator('#inbox-advice-send').isDisabled(), true);
      assert.equal(await page.locator('#inbox-advice-send-hint').innerText(), '有 1 處 [請填入…] 還沒填，填好才能送出');
      assert.equal(await page.locator('#inbox-advice-ask-0').isEnabled(), true, 'a question has no placeholder to fill');
      assert.equal(server.sends.length, 0);
      await context.close();
    });

    await check('advice send: the confirmation refuses blank text and a placeholder, keeps the text on a failure and sends the retry as a new attempt', async () => {
      const server = adviceSendServer({ answers: [{ status: 429, body: { ok: false, error: 'Telegram 要求暫緩 120 秒再送' } }] });
      const { context, page } = await fixture(browser, server.options);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.locator('#inbox-advice-send').click();
      assert.equal(await page.locator('#advice-send-title').innerText(), '送出回覆');
      assert.equal(await page.locator('#advice-send-text').inputValue(), 'Ben 你好，報價單我這兩天整理給你。');
      const confirm = page.locator('#advice-send-confirm');

      await page.locator('#advice-send-text').fill('單價 [請填入單價] 元');
      assert.equal(await confirm.isDisabled(), true);
      assert.match(await page.locator('#advice-send-problem').innerText(), /有 1 處 \[請填入…\] 還沒填/);
      await page.locator('#advice-send-text').fill('   ');
      assert.equal(await confirm.isDisabled(), true);
      assert.equal(await page.locator('#advice-send-problem').innerText(), '內容不可為空');

      await page.locator('#advice-send-text').fill('單價 100 元');
      assert.equal(await confirm.isEnabled(), true);
      await confirm.click();
      await page.locator('#advice-send-error').waitFor();
      assert.equal(await page.locator('#advice-send-error').innerText(), 'Telegram 要求暫緩 120 秒再送');
      assert.equal(await page.locator('#advice-send-overlay').isVisible(), true, 'the confirmation stays open');
      assert.equal(await page.locator('#advice-send-text').inputValue(), '單價 100 元', 'the text is kept');

      await confirm.click();
      await page.waitForFunction(() => document.getElementById('advice-send-overlay').hidden);
      assert.equal(server.sends.length, 2);
      assert.notEqual(server.sends[0].body.idempotency_key, server.sends[1].body.idempotency_key, 'a retry after a refusal is a new attempt');
      await context.close();
    });

    await check('advice send: Escape and cancel close the confirmation without sending', async () => {
      const server = adviceSendServer();
      const { context, page } = await fixture(browser, server.options);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.locator('#inbox-advice-ask-1').click();
      assert.equal(await page.locator('#advice-send-text').inputValue(), '希望的交期是什麼時候？');
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#advice-send-overlay').isHidden(), true);
      await page.locator('#inbox-advice-send').click();
      await page.locator('#advice-send-cancel').click();
      assert.equal(await page.locator('#advice-send-overlay').isHidden(), true);
      assert.equal(server.sends.length, 0);
      await context.close();
    });

    await check('advice discussion merges the owner sends by time and shows a failed one with its reason', async () => {
      const server = adviceSendServer();
      server.thread.messages = [
        { id: 1, role: 'brain', text: '建議先問數量', via: 'telegram', created_at: '2026-11-06 03:50:00' },
        { id: 2, role: 'user', text: '好，我來問', via: 'console', created_at: '2026-11-06 04:20:00' },
      ];
      server.thread.outbound = [
        { id: 5, origin: 'manual', origin_kind: 'question', text: '數量大約多少？', status: 'sent', error: null, destination: '業務群', created_at: '2026-11-06 04:10:00' },
        { id: 6, origin: 'manual', origin_kind: 'question', text: '交期呢？', status: 'failed', error: 'Telegram 要求暫緩 120 秒再送', destination: '業務群', created_at: '2026-11-06 04:30:00' },
      ];
      const { context, page } = await fixture(browser, server.options);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.locator('.inbox-thread-msg[data-role="owner-send"]').first().waitFor();
      const roles = await page.locator('#inbox-thread-list .inbox-thread-msg').evaluateAll(nodes => nodes.map(node => node.dataset.role + ':' + node.querySelector('.inbox-thread-bubble').textContent));
      assert.deepEqual(roles, ['brain:建議先問數量', 'owner-send:數量大約多少？', 'user:好，我來問', 'owner-send:交期呢？']);
      assert.equal(await page.locator('#inbox-thread-count').innerText(), '4 則');
      const failed = page.locator('.inbox-thread-msg[data-status="failed"]');
      assert.equal(await failed.locator('.inbox-thread-send-error').innerText(), '未送出：Telegram 要求暫緩 120 秒再送');
      assert.equal(await failed.locator('.inbox-thread-who').innerText(), '你代發');
      await context.close();
    });

    // spectra-scenario: advice-send / No switch in settings
    await check('settings: the experimental features have no advice send switch and are saved without it', async () => {
      const { context, page, calls } = await fixture(browser);
      await page.goto('http://telebrain.test/?view=settings&section=features');
      await page.waitForFunction(() => savedBaseline !== null);
      assert.equal(await page.locator('#f-features\\.advice_send').count(), 0);
      assert.doesNotMatch(await page.locator('[data-section-panel="features"]').innerText(), /一鍵代發/);
      await page.locator('#f-features\\.habit_learning').click();
      await page.locator('#save-only').click();
      await page.waitForFunction(() => document.getElementById('settings-change-count').textContent.startsWith('已儲存的變更尚未套用'));
      const saved = calls.filter(call => call.path === '/settings/api/config').at(-1).body;
      assert.equal('advice_send' in saved.features, false);
      assert.equal(saved.features.habit_learning, true);
      await context.close();
    });

    // spectra-scenario: inbox-proactive-advice / Too many aliases are refused
    await check('owner aliases: the field warns about common words and saves a comma separated list', async () => {
      const aliased = { ...config, inbox: { ...config.inbox, owner_aliases: ['Power'] } };
      const { context, page, calls } = await fixture(browser, { config: aliased });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="inbox"]').click();
      const input = page.locator('[id="f-inbox.owner_aliases"]');
      assert.equal(await input.inputValue(), 'Power');
      assert.match(await page.locator('[data-section-panel="inbox"]').innerText(), /別人怎麼稱呼你[\s\S]*別用「老闆」這類常見詞/);
      assert.equal(await page.evaluate(() => settingsChanges().length), 0, 'the stored list is no unsaved change');
      await page.evaluate(() => openSettingsRow(document.getElementById('f-inbox.owner_aliases')));
      await input.fill('Power， 小林、 老大,');
      await page.locator('#save-only').click();
      await page.waitForFunction(() => document.getElementById('settings-change-count').textContent.startsWith('已儲存的變更尚未套用'));
      assert.deepEqual(calls.filter(call => call.path === '/settings/api/config').at(-1).body.inbox.owner_aliases, ['Power', '小林', '老大']);
      await context.close();
    });

    // spectra-scenario: habit-learning / Feature off adds no habits
    await check('habit learning: the experimental switch is off by default and saved with the settings', async () => {
      const { context, page, calls } = await fixture(browser, { config });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="features"]').click();
      const toggle = page.locator('[id="f-features.habit_learning"]');
      assert.equal(await toggle.isChecked(), false);
      const panel = await page.locator('[data-section-panel="features"]').innerText();
      assert.match(panel, /從我的決定學習習慣（實驗性）/);
      assert.match(panel, /每天 21:00/);
      await toggle.check();
      await page.locator('#save-only').click();
      await page.waitForFunction(() => document.getElementById('settings-change-count').textContent.startsWith('已儲存的變更尚未套用'));
      assert.equal(calls.filter(call => call.path === '/settings/api/config').at(-1).body.features.habit_learning, true);
      await context.close();
    });

    // spectra-scenario: advice-auto-ask / Automatic asking is opt-in per feature and per chat
    await check('auto ask: the switch is off by default with a red warning, and the whitelist rows offer the permission, greyed while the switch is off', async () => {
      const whitelistConfig = { ...config, inbox: { ...config.inbox, dm_whitelist: [{ chat_id: 111, label: '小美' }], group_whitelist: [{ chat_id: 222, label: '業務群', allow_auto_ask: true }] } };
      const { context, page, calls } = await fixture(browser, { config: whitelistConfig, userClientConnected: true, recentDialogs: [{ chat_id: 111, title: '小美', is_group: false }] });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="features"]').click();
      assert.equal(await page.locator('[id="f-features.advice_auto_ask"]').isChecked(), false);
      assert.match(await page.locator('#advice-auto-ask-warning').innerText(), /以你的名義發言/);
      const [red, green] = (await page.locator('#advice-auto-ask-warning').evaluate(node => getComputedStyle(node).color)).match(/\d+/g).map(Number);
      assert(red > green + 60, 'the warning is red');

      await page.locator('[data-section="inbox"]').click();
      await page.locator('#tab-inbox-group').click();
      const control = page.locator('#inbox-watch-groups .inbox-watch-auto[data-chat-id="222"]');
      await control.waitFor();
      assert.equal(await control.locator('input').isChecked(), true, 'the stored permission is shown');
      assert.equal(await control.evaluate(node => node.classList.contains('off')), true, 'greyed while the feature is off');
      assert.equal(await page.locator('#inbox-watch-groups .inbox-watch-auto').count(), 1, 'only a watched chat has the control');

      await page.locator('[data-section="features"]').click();
      await page.locator('[id="f-features.advice_auto_ask"]').check();
      await page.locator('[data-section="inbox"]').click();
      assert.equal(await control.evaluate(node => node.classList.contains('off')), false, 'live once the feature is on');

      await control.locator('input').uncheck();
      await page.waitForFunction(() => document.querySelector('.inbox-watch-auto input')?.checked === false);
      await page.waitForTimeout(150);
      const saves = calls.filter(call => call.path === '/settings/api/setup/inbox');
      assert.deepEqual(saves.at(-1).body.group_whitelist, [{ chat_id: 222, label: '業務群', allow_auto_ask: false }], 'turning the permission off is said out loud');
      assert.deepEqual(saves.at(-1).body.dm_whitelist, [{ chat_id: 111, label: '小美' }], 'a chat that was never allowed carries nothing');
      await context.close();
    });

    // spectra-scenario: advice-auto-ask / Automatic asking is opt-in per feature and per chat
    await check('auto ask: ticking the permission of a chat saves it at once and the main save carries it', async () => {
      const whitelistConfig = { ...config, inbox: { ...config.inbox, group_whitelist: [{ chat_id: 222, label: '業務群' }] } };
      const { context, page, calls } = await fixture(browser, { config: whitelistConfig, userClientConnected: true, recentDialogs: [] });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="inbox"]').click();
      await page.locator('#tab-inbox-group').click();
      await page.locator('#inbox-watch-groups .inbox-watch-auto[data-chat-id="222"] input').check();
      await page.waitForFunction(() => document.querySelector('.inbox-watch-auto input')?.checked === true);
      await page.waitForTimeout(150);
      const saves = calls.filter(call => call.path === '/settings/api/setup/inbox');
      assert.deepEqual(saves.at(-1).body.group_whitelist, [{ chat_id: 222, label: '業務群', allow_auto_ask: true }]);
      assert.equal(await page.evaluate(() => settingsChanges().length), 0, 'the saved permission is no unsaved change');
      assert.deepEqual(await page.evaluate(() => collect().inbox.group_whitelist), [{ chat_id: 222, label: '業務群', allow_auto_ask: true }], 'the settings form holds it too');
      await context.close();
    });

    // spectra-scenario: advice-auto-ask / Card shows the automatic count
    // spectra-scenario: advice-auto-ask / Finished conversation stays in the inbox
    await check('auto ask: the advice heading shows the count and the discussion lists the automatic reply and the one that was not sent', async () => {
      const thread = { messages: [], proposal: null, answers: {}, reply_draft: '', busy: false, send: null, outbound: [
        { id: 1, origin: 'auto', origin_kind: 'draft', text: '（助理代回）數量大約多少呢？', status: 'sent', error: null, destination: '業務群', created_at: '2026-11-06 04:10:00' },
        { id: 2, origin: 'auto', origin_kind: 'draft', text: '電話 0912', status: 'rejected', error: '含 5 位以上的數字', destination: '業務群', created_at: '2026-11-06 04:20:00' },
      ] };
      const { context, page } = await fixture(browser, {
        thread,
        inbox: { ok: true, enabled: true, pending_count: 1, candidates: [], advice: [
          { id: 20, chat_title: '業務群', summary: '回覆 Ben', next_step: '先問', questions: ['數量？'], reply_draft: '', expired: false, auto_ask_count: 1, awaiting_owner: true },
          { id: 21, chat_title: '工作群', summary: '沒問過', next_step: '先問', questions: ['數量？'], reply_draft: '', expired: false, auto_ask_count: 0 },
        ] },
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.locator('#inbox-advice-asked').waitFor();
      assert.equal(await page.locator('#inbox-advice-asked').innerText(), '已代回 1/3');
      assert.equal(await page.locator('#inbox-advice-waiting').innerText(), '對方已回覆，等你確認');
      assert.deepEqual(await page.locator('#inbox-list-items .inbox-item-waiting').allInnerTexts(), ['對方已回覆，等你確認'], 'only the waiting advice is marked in the list');
      await page.locator('.inbox-thread-msg[data-role="auto-ask"]').first().waitFor();
      const entries = await page.locator('#inbox-thread-list .inbox-thread-msg').evaluateAll(nodes => nodes.map(node => [node.dataset.role, node.querySelector('.inbox-thread-who').textContent, node.dataset.status, node.querySelector('.inbox-thread-send-error')?.textContent || '']));
      assert.deepEqual(entries, [['auto-ask', '助理代回', 'sent', ''], ['auto-ask', '助理代回', 'rejected', '未自動送出：含 5 位以上的數字']]);
      await page.goto('http://telebrain.test/?view=inbox&section=advice-21');
      await page.locator('#inbox-advice-draft, #inbox-advice-questions').first().waitFor();
      assert.equal(await page.locator('#inbox-advice-asked').count(), 0, 'no count without an automatic send');
      assert.equal(await page.locator('#inbox-advice-waiting').count(), 0, 'nothing waits on the other advice');
      await context.close();
    });
    const mockTodoTypes = async (context, initial) => {
      const types = initial.map((t, i) => ({ id: t.id, name: t.name, sort_order: i, todo_count: t.todo_count || 0 }));
      const calls = [];
      let nextId = 100;
      await context.route('**/api/todo-types**', async route => {
        const request = route.request();
        const url = new URL(request.url());
        const idText = url.pathname.split('/')[3];
        const body = request.postData() ? JSON.parse(request.postData()) : null;
        calls.push({ method: request.method(), path: url.pathname, body });
        const json = (status, payload) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(payload) });
        const sorted = () => types.slice().sort((a, b) => a.sort_order - b.sort_order || a.id - b.id);
        if (request.method() === 'GET') return json(200, { ok: true, types: sorted() });
        if (request.method() === 'POST') {
          const name = (body.name || '').trim();
          if (!name) return json(400, { ok: false, error: '類型名稱不可為空' });
          if (types.some(t => t.name === name)) return json(400, { ok: false, error: '已有同名的類型' });
          const id = nextId++;
          types.push({ id, name, sort_order: types.length, todo_count: 0 });
          return json(201, { ok: true, id });
        }
        const index = types.findIndex(t => String(t.id) === idText);
        if (index < 0) return json(404, { ok: false, error: '找不到該類型' });
        if (request.method() === 'PATCH') {
          if (body.name !== undefined) {
            const name = body.name.trim();
            if (types.some(t => t.name === name && t.id !== types[index].id)) return json(400, { ok: false, error: '已有同名的類型' });
            types[index].name = name;
          }
          if (body.sort_order !== undefined) types[index].sort_order = body.sort_order;
          return json(200, { ok: true });
        }
        const [removed] = types.splice(index, 1);
        return json(200, { ok: true, cleared: removed.todo_count });
      });
      return { types, calls };
    };

    await check('settings todo types group lists types, adds immediately without a save bar, and states the effect', async () => {
      const { context, page } = await fixture(browser, {});
      const { calls } = await mockTodoTypes(context, [{ id: 1, name: '生活' }, { id: 2, name: '工作' }]);
      await page.goto('http://telebrain.test/?view=settings&section=todo-types');
      await page.waitForSelector('.todo-type-row');

      const addPrecedesList = await page.evaluate(() => {
        const section = document.querySelector('[data-section-panel="todo-types"]');
        const add = section.querySelector('.todo-type-add');
        const list = section.querySelector('#todo-types-list');
        return (add.compareDocumentPosition(list) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
      });
      assert.equal(addPrecedesList, true, 'add field is above the type list');
      assert.equal(await page.locator('#view-settings nav.side [data-section="todo-types"] .settings-group-label').innerText(), '待辦類型');
      assert.equal(await page.locator('#settings-summary-todo-types').innerText(), '2 個類型');
      assert.match(await page.locator('#settings-effect').innerText(), /立即生效/);
      assert.equal(await page.locator('.todo-type-row .todo-type-name').allInnerTexts().then(t => t.join(',')), '生活,工作');
      assert.equal(await page.locator('.todo-type-row').first().locator('.todo-type-count').innerText(), '0 筆待辦');

      await page.locator('#todo-type-new').fill('休閒');
      await page.locator('#todo-type-add').click();
      await page.waitForFunction(() => document.querySelectorAll('.todo-type-row').length === 3);
      assert.deepEqual(calls.filter(c => c.method === 'POST').map(c => c.body), [{ name: '休閒' }]);
      assert.equal(await page.locator('#todo-type-new').inputValue(), '');
      assert.equal(await page.locator('#settings-summary-todo-types').innerText(), '3 個類型');
      assert.equal(await page.locator('#settings-save-bar').isHidden(), true, 'save bar must stay hidden');
      assert.equal(await page.locator('#settings-pending-notice').isHidden(), true, 'nothing is pending apply');
      await context.close();
    });

    await check('settings todo types group shows an empty summary and finds type names in search', async () => {
      const { context, page } = await fixture(browser, {});
      const mock = await mockTodoTypes(context, []);
      await page.goto('http://telebrain.test/?view=settings&section=todo-types');
      await page.waitForFunction(() => document.getElementById('settings-summary-todo-types')?.textContent === '尚未建立類型');
      assert.equal(await page.locator('.todo-type-row').count(), 0);
      assert.equal(await page.locator('.todo-type-empty').innerText(), '還沒有類型，從上面新增第一個。');

      await page.locator('#todo-type-new').fill('採購');
      await page.locator('#todo-type-add').click();
      await page.waitForFunction(() => document.querySelectorAll('.todo-type-row').length === 1);
      assert.equal(mock.types.length, 1);

      const navButton = page.locator('#view-settings nav.side [data-section="todo-types"]');
      await page.locator('#settings-search').fill('採購');
      assert.equal(await navButton.isHidden(), false, 'type name matches the group');
      await page.locator('#settings-search').fill('待辦類');
      assert.equal(await navButton.isHidden(), false, 'group name matches');
      await page.locator('#settings-search').fill('完全不存在的字');
      assert.equal(await navButton.isHidden(), true);
      await context.close();
    });

    await check('settings todo types delete asks for confirmation and warns how many todos lose their type', async () => {
      const { context, page } = await fixture(browser, {});
      const { calls, types } = await mockTodoTypes(context, [{ id: 1, name: '工作', todo_count: 3 }, { id: 2, name: '生活', todo_count: 0 }]);
      await page.goto('http://telebrain.test/?view=settings&section=todo-types');
      await page.waitForSelector('.todo-type-row');

      await page.locator('.todo-type-row', { hasText: '工作' }).locator('.todo-type-delete').click();
      const dialog = page.locator('#settings-apply-dialog');
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await dialog.getAttribute('role'), 'alertdialog');
      assert.match(await page.locator('#settings-apply-title').innerText(), /工作/);
      assert.match(await page.locator('#settings-apply-description').innerText(), /3 筆待辦會變成無類型/);
      assert.equal(calls.some(c => c.method === 'DELETE'), false, 'nothing is deleted before confirming');

      await page.locator('#cancel-settings-apply').click();
      assert.equal(await page.locator('.todo-type-row').count(), 2);

      await page.locator('.todo-type-row', { hasText: '工作' }).locator('.todo-type-delete').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.querySelectorAll('.todo-type-row').length === 1);
      assert.deepEqual(calls.filter(c => c.method === 'DELETE').map(c => c.path), ['/api/todo-types/1']);
      assert.equal(types.length, 1);

      await page.locator('.todo-type-row', { hasText: '生活' }).locator('.todo-type-delete').click();
      await page.locator('#settings-apply-dialog').waitFor({ state: 'visible' });
      assert.doesNotMatch(await page.locator('#settings-apply-description').innerText(), /會變成無類型/);
      await page.locator('#cancel-settings-apply').click();
      await context.close();
    });

    // spectra-scenario: todo-sync-feature-toggle / Hidden while off
    // spectra-scenario: todo-sync-feature-toggle / Shown after enabling
    // spectra-scenario: todo-sync-feature-toggle / Toggle saved
    await check('external sync is hidden until the experimental switch is saved, and hidden again when it is turned off', async () => {
      let stored = { ...config, features: { todo_sync: false } };
      const { context, page, calls, reads, errors } = await fixture(browser, {
        storedConfig: () => stored,
        write: async route => {
          if (new URL(route.request().url()).pathname === '/settings/api/config') stored = route.request().postDataJSON();
          return route.fulfill({ json: { ok: true } });
        },
      });
      const todos = [{ id: 7, title: '報價單', content: '', status: 'open', type: { id: 1, name: '工作' }, due_at: '2026-11-06', due_date: '2026-11-06' }];
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/todos/*', route => fulfillTodoDetail(route, todos));
      await context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: [] } }));
      await context.route('**/api/todo-types', route => route.fulfill({ json: { ok: true, types: [{ id: 1, name: '工作', connector_id: 5 }] } }));
      await context.route('**/api/todo-connectors', route => route.fulfill({ json: { ok: true, connectors: [{ id: 5, name: 'Notion', enabled: true, url: 'http://notion.example/mcp', params: [{ name: 'assignee', label: '指派人', required: true }] }] } }));
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      const syncItem = page.locator('#automation-side [data-automation="sync"]');
      const openEditor = async () => {
        await page.locator('#overview-day-list .todo-row[data-id="7"] .todo-content').click();
        await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });
        await page.waitForFunction(() => document.querySelector('#todo-editor-type').value === '1');
      };

      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#schedule-nav').waitFor({ state: 'visible' });
      assert.equal(await syncItem.isVisible(), false, 'no sync item while off');
      assert.equal(await page.locator('#automation-sync').isVisible(), false, 'no sync panel while off');
      await page.goto('http://telebrain.test/?view=overview');
      await openEditor();
      assert.equal(await page.locator('#todo-editor-params tr[data-fixed]').count(), 0, 'no connector parameters while off');
      assert.equal(await page.locator('#todo-editor-params').isVisible(), true, 'the parameter table is still there');
      assert.equal(reads.some(path => path.startsWith('/api/todo-connectors') || path.startsWith('/api/todo-sync')), false, 'the sync API is not read while off');
      await page.locator('#todo-editor-cancel').click();

      await page.goto('http://telebrain.test/?view=settings&section=features');
      const toggle = page.getByLabel('外部同步（實驗）');
      await toggle.waitFor({ state: 'visible' });
      assert.equal(await toggle.isChecked(), false);
      await toggle.check();
      await page.locator('#save').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => !document.getElementById('reconnect-notice').hidden);
      assert.equal(calls.filter(call => call.path === '/settings/api/config').at(-1).body.features.todo_sync, true, 'the save carries the switch');

      await page.locator('button[data-tool="schedule"]').first().click();
      await syncItem.waitFor({ state: 'visible' });
      await syncItem.click();
      await page.locator('#automation-sync').waitFor({ state: 'visible' });

      // 另一個分頁關掉開關：收到 settings 即時事件
      stored = { ...stored, features: { todo_sync: false } };
      await page.evaluate(() => runLiveHandlers('settings'));
      await syncItem.waitFor({ state: 'hidden' });
      assert.equal(await page.locator('#automation-sync').isVisible(), false, 'the panel closes');
      assert.equal(await page.locator('#schedule-nav').isVisible(), true, 'back to the first item');
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: mini-app-ui / Desktop behavior is unchanged after moving shared logic
    await check('desktop loads the shared logic first and still has every function that moved there', async () => {
      const { context, page, errors } = await fixture(browser, {});
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#schedule-nav, nav.tools').first().waitFor();
      const order = await page.evaluate(() => [...document.scripts].map(script => new URL(script.src).pathname).filter(Boolean));
      const shared = order.filter(name => name.startsWith('/static/js/shared/'));
      assert.deepEqual(shared, ['timezone', 'date', 'icons', 'todo-store', 'draft-diff', 'entity-ref', 'advice-memo', 'advice-send', 'todo-params'].map(name => `/static/js/shared/${name}.js`));
      assert.deepEqual(order.slice(0, shared.length), shared, 'the shared files come first');
      const missing = await page.evaluate(() => ['scheduleTimeText', 'ymd', 'parseYmd', 'monthGridWeeks', 'monthRange', 'weekDays', 'memoryToday', 'memoryExtended', 'iconSvg', 'decorateButton', 'todoRecord', 'todoStoreSet', 'todoStoreReload', 'diffDraftProposal', 'memoDraftOf', 'adviceKindLabel', 'isInformationalAdvice', 'advicePlaceholderCount', 'adviceSendProblem', 'adviceThreadEntries']
        .filter(name => typeof window[name] !== 'function').concat(typeof TAIWAN_TIMEZONE === 'string' && TAIWAN_TIMEZONE === 'Asia/Taipei' ? [] : ['TAIWAN_TIMEZONE']));
      assert.deepEqual(missing, []);
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: entity-id-prefix / Console and Mini App show the same id as the AI
    await check('entity ref table is the one Go has and formats one letter, a hyphen and the id', async () => {
      const { context, page, errors } = await fixture(browser, {});
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#schedule-nav, nav.tools').first().waitFor();
      // 與 domain/entityref 的 Test_Table_IsTheFixedTextTheScriptIsComparedWith 同一個字串
      assert.equal(await page.evaluate(() => entityRefTableText()), 'T:待辦;S:排程;A:建議;F:followup;M:記憶;P:專案');
      assert.deepEqual(await page.evaluate(() => ['todo', 'schedule', 'advice', 'followup', 'memory', 'project'].map(kind => formatEntityRef(kind, 42))), ['T-42', 'S-42', 'A-42', 'F-42', 'M-42', 'P-42']);
      assert.equal(await page.evaluate(() => { try { formatEntityRef('habit', 1); return ''; } catch (error) { return error.message; } }), '沒有這種編號類型：habit');
      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: telegram-mini-app / Section shows the running state
    await check('settings Mini App section shows the listener state, the warning and tunnel steps that follow the port', async () => {
      const stored = { ...config, miniapp: { enabled: true, port: 8767, public_url: 'https://tb.example.com' } };
      let miniapp = { enabled: true, running: true, address: '127.0.0.1:8767', error: '' };
      const { context, page, calls, errors } = await fixture(browser, {
        storedConfig: () => stored,
        status: () => ({ ok: true, mode: 'running', startup_complete: true, version: 'review fixture', uptime_seconds: 3600, settings_pending_apply: false, miniapp }),
      });

      await page.goto('http://telebrain.test/?view=settings&section=miniapp');
      await page.locator('#miniapp-status').waitFor({ state: 'visible' });
      await page.waitForFunction(() => document.getElementById('miniapp-status').textContent.startsWith('執行中'));
      assert.equal(await page.locator('#miniapp-status').innerText(), '執行中（127.0.0.1:8767）');
      assert.equal(await page.locator('#settings-detail-title').innerText(), '手機 Mini App');
      assert.match(await page.locator('#miniapp-warning').innerText(), /開啟後可以從網路上存取待辦與收件匣；只有你的 Telegram 帳號能登入。/);
      assert.equal(await page.getByLabel('啟用手機 Mini App').isChecked(), true);
      assert.equal(await page.locator('[data-section-panel="miniapp"]').getByLabel('本機連接埠').inputValue(), '8767');
      assert.equal(await page.getByLabel('對外網址').inputValue(), 'https://tb.example.com');
      const steps = await page.locator('#miniapp-steps li').allInnerTexts();
      assert.equal(steps.length, 5);
      const commands = await page.locator('#miniapp-steps code').allInnerTexts();
      assert.deepEqual(commands, ['cloudflared tunnel login', 'cloudflared tunnel create telebrain', 'cloudflared tunnel route dns telebrain tb.example.com', 'service: http://127.0.0.1:8767', 'cloudflared service install']);
      assert.equal(await page.locator('#miniapp-steps button').count(), 5, 'every step has a copy button');

      await page.locator('[data-section-panel="miniapp"]').getByLabel('本機連接埠').fill('8800');
      await page.getByLabel('對外網址').fill('https://phone.example.org');
      assert.deepEqual((await page.locator('#miniapp-steps code').allInnerTexts()).slice(2, 4), ['cloudflared tunnel route dns telebrain phone.example.org', 'service: http://127.0.0.1:8800']);
      await page.getByLabel('對外網址').fill('');
      assert.match((await page.locator('#miniapp-steps code').allInnerTexts())[2], /<子網域>$/, 'the placeholder stays until a URL is typed');

      await page.locator('#settings-search').fill('對外網址');
      assert.equal(await page.locator('#view-settings nav.side [data-section="miniapp"]').isVisible(), true, 'the search finds the section by a field');
      assert.equal(await page.locator('#view-settings nav.side [data-section="chat"]').isVisible(), false);
      await page.locator('#settings-search').fill('');

      miniapp = { enabled: true, running: false, address: '', error: 'listen tcp 127.0.0.1:8767: bind: address already in use' };
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#miniapp-status').innerText(), '啟動失敗：listen tcp 127.0.0.1:8767: bind: address already in use');
      miniapp = { enabled: false, running: false, address: '', error: '' };
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#miniapp-status').innerText(), '未啟用');

      await page.getByLabel('啟用手機 Mini App').uncheck();
      await page.locator('[data-section-panel="miniapp"]').getByLabel('本機連接埠').fill('8801');
      await page.getByLabel('對外網址').fill('https://tb.example.com');
      await page.locator('#save-only').click();
      await page.waitForFunction(() => document.getElementById('settings-state').textContent.includes('待套用'));
      assert.deepEqual(calls.filter(call => call.path === '/settings/api/config').at(-1).body.miniapp, { enabled: false, port: 8801, public_url: 'https://tb.example.com' });
      assert.deepEqual(errors, []);
      await context.close();
    });
    await check('settings todo types keeps the typed name and shows the error next to the field when a name is rejected', async () => {
      const { context, page } = await fixture(browser, {});
      await mockTodoTypes(context, [{ id: 1, name: '工作' }, { id: 2, name: '生活' }]);
      await page.goto('http://telebrain.test/?view=settings&section=todo-types');
      await page.waitForSelector('.todo-type-row');

      await page.locator('#todo-type-new').fill('工作');
      await page.locator('#todo-type-add').click();
      await page.waitForFunction(() => !document.getElementById('todo-type-error').hidden);
      assert.equal(await page.locator('#todo-type-error').innerText(), '已有同名的類型');
      assert.equal(await page.locator('#todo-type-new').inputValue(), '工作');
      assert.equal(await page.locator('.todo-type-row').count(), 2);

      const row = page.locator('.todo-type-row', { hasText: '生活' });
      await row.locator('.todo-type-rename').click();
      await row.locator('.todo-type-rename-input').fill('工作');
      await row.locator('.todo-type-rename-save').click();
      await page.waitForFunction(() => document.querySelector('.todo-type-row-error:not([hidden])'));
      assert.equal(await row.locator('.todo-type-row-error').innerText(), '已有同名的類型');
      assert.equal(await row.locator('.todo-type-rename-input').inputValue(), '工作');

      await row.locator('.todo-type-rename-input').fill('休閒');
      await row.locator('.todo-type-rename-input').press('Enter');
      await page.waitForFunction(() => [...document.querySelectorAll('.todo-type-name')].some(n => n.textContent === '休閒'));
      assert.equal(await page.locator('#settings-save-bar').isHidden(), true);
      await context.close();
    });

    await check('settings todo types move up and down persist the order and disable the edge buttons', async () => {
      const { context, page } = await fixture(browser, {});
      const { calls } = await mockTodoTypes(context, [{ id: 1, name: '生活' }, { id: 2, name: '工作' }]);
      await page.goto('http://telebrain.test/?view=settings&section=todo-types');
      await page.waitForSelector('.todo-type-row');

      const rows = page.locator('.todo-type-row');
      assert.equal(await rows.first().locator('.todo-type-up').isDisabled(), true, 'first row cannot move up');
      assert.equal(await rows.first().locator('.todo-type-down').isDisabled(), false);
      assert.equal(await rows.last().locator('.todo-type-down').isDisabled(), true, 'last row cannot move down');
      assert.equal(await rows.last().locator('.todo-type-up').isDisabled(), false);

      await page.locator('.todo-type-row', { hasText: '工作' }).locator('.todo-type-up').click();
      await page.waitForFunction(() => document.querySelector('.todo-type-name')?.textContent === '工作');
      assert.equal(calls.filter(c => c.method === 'PATCH').every(c => typeof c.body.sort_order === 'number'), true);
      assert.equal(await page.locator('.todo-type-row').first().locator('.todo-type-up').isDisabled(), true);

      await page.reload();
      await page.waitForSelector('.todo-type-row');
      assert.equal(await page.locator('.todo-type-name').allInnerTexts().then(t => t.join(',')), '工作,生活');
      assert.equal(await page.locator('#settings-save-bar').isHidden(), true);
      await context.close();
    });

    await check('console buttons keep text readable when hovered (contrast at least 4.5)', async () => {
      const failures = [];
      const { context, page } = await fixture(browser, {
        planning: true,
        schedules: true,
        reducedMotion: 'reduce',
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 2,
          candidates: [
            { id: 1, label: '週六前把投影機還給社團', chat_title: '室友', text: '內文', expired: false },
            { id: 2, label: '過期候選', chat_title: '舊室友', text: '舊訊息', expired: true }
          ],
          advice: [
            { id: 20, chat_title: '窗口', summary: '給小工具上線一個明確時程', next_step: '整理時程', questions: ['何時上線？'], reply_draft: '舊版可以在 [請填入日期] 前先給你', expired: false }
          ]
        },
        thread: {
          ok: true,
          messages: [{ id: 1, advice_id: 20, role: 'user', text: '請改短', via: 'console', created_at: '2026-11-06T03:00:00Z' }],
          proposal: { reply_draft: '舊版可以在 11/13 前先給你', created_at: '2026-11-06T09:00:00Z' },
          answers: {},
          reply_draft: '舊版可以在 [請填入日期] 前先給你',
          busy: false
        }
      });
      await page.setViewportSize({ width: 1440, height: 900 });
      const visit = async (where, query, ready) => {
        await page.goto('http://telebrain.test/' + query);
        if (ready) await page.waitForSelector(ready, { state: 'visible' });
        await page.waitForTimeout(300);
        await scanHoverContrast(page, where, failures);
      };
      await visit('總覽', '?view=overview', '#overview-week-days button.week-day');
      await visit('行事曆', '?view=calendar', '#view-calendar');
      await visit('收件匣 候選', '?view=inbox&section=candidate-1', '#inbox-cand-dismiss');
      await visit('收件匣 建議', '?view=inbox&section=advice-20', '#inbox-advice-handled');
      await visit('收件匣 已過期', '?view=inbox&section=candidate-2', '#inbox-expired-dismiss-all');

      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForTimeout(400);
      await page.locator('#schedule-list-items .schedule-item-btn').first().click();
      await page.waitForTimeout(300);
      await scanHoverContrast(page, '排程 選取一項', failures);

      await page.goto('http://telebrain.test/?view=data');
      await page.waitForTimeout(400);
      const contexts = await page.$$eval('#context-nav [data-context]', nodes => nodes.map(n => n.dataset.context));
      for (const context_ of contexts) {
        await page.locator(`#context-nav [data-context="${context_}"]`).click();
        await page.waitForTimeout(250);
        await scanHoverContrast(page, '情境 ' + context_, failures);
      }

      await page.goto('http://telebrain.test/?view=settings');
      await page.waitForTimeout(500);
      const sections = await page.$$eval('#view-settings nav.side button[data-section]', nodes => nodes.filter(n => n.offsetParent !== null).map(n => n.dataset.section));
      for (const section of sections) {
        await page.locator(`#view-settings nav.side [data-section="${section}"]`).click();
        await page.waitForTimeout(250);
        await scanHoverContrast(page, '設定 ' + section, failures);
      }

      assert.deepEqual(failures, [], 'hover 對比低於 4.5 的按鈕：\n' + failures.join('\n'));
      await context.close();
    });

    await check('inbox expired group shows dismiss-all above the rows and outside the summary', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [
            { id: 1, label: '待確認候選', chat_title: '室友', text: '內文', expired: false },
            { id: 2, label: '過期候選甲', chat_title: '舊室友', text: '舊訊息', expired: true },
            { id: 3, label: '過期候選乙', chat_title: '舊室友', text: '舊訊息', expired: true }
          ],
          advice: []
        }
      });
      await page.goto('http://telebrain.test/?view=inbox');
      await page.waitForFunction(() => document.getElementById('inbox-expired-details'));

      const details = page.locator('#inbox-expired-details');
      const button = page.locator('#inbox-expired-dismiss-all');
      assert.equal(await details.evaluate(e => e.open), false);
      assert.equal(await button.isVisible(), false, 'closed group does not show dismiss-all');

      await details.locator('summary').click();
      assert.equal(await button.isVisible(), true);
      assert.equal(await button.getAttribute('aria-label'), '全部略過');
      assert.equal(await details.locator('summary button').count(), 0);
      assert.equal(await button.evaluate(e => e.closest('summary')), null);
      const buttonBeforeRows = await page.evaluate(() => {
        const btn = document.getElementById('inbox-expired-dismiss-all');
        const row = document.querySelector('#inbox-expired-details button.inbox-item');
        return !!(btn.compareDocumentPosition(row) & Node.DOCUMENT_POSITION_FOLLOWING);
      });
      assert.equal(buttonBeforeRows, true, 'dismiss-all sits above the expired rows');
      await context.close();
    });

    await check('inbox dismiss-all expired confirms, dismisses only expired items one by one, and undo restores the batch', async () => {
      const callsMade = [];
      const bodies = [];
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [
            { id: 1, label: '待確認候選', chat_title: '室友', text: '內文', expired: false },
            { id: 2, label: '過期候選', chat_title: '舊室友', text: '舊訊息', expired: true }
          ],
          advice: [
            { id: 21, chat_title: '舊窗口', summary: '過期建議', next_step: '步驟', questions: [], reply_draft: '草稿', expired: true }
          ]
        },
        write: async (route) => {
          callsMade.push(new URL(route.request().url()).pathname);
          bodies.push(route.request().postData());
          return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox');
      await page.waitForFunction(() => document.getElementById('inbox-expired-details'));
      await page.locator('#inbox-expired-details summary').click();

      await page.locator('#inbox-expired-dismiss-all').click();
      const dialog = page.locator('#settings-apply-dialog');
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await dialog.getAttribute('role'), 'alertdialog');
      assert.equal(await page.locator('#settings-apply-title').innerText(), '略過 2 則過期項目？');
      assert.equal(await page.locator('#confirm-settings-apply').innerText(), '全部略過');
      assert.equal(await page.locator('#cancel-settings-apply').innerText(), '取消');
      assert.equal(await page.evaluate(() => document.getElementById('settings-apply-dialog').contains(document.activeElement)), true, 'focus moves inside the dialog');
      assert.deepEqual(callsMade, [], 'nothing is sent before confirming');

      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('todo-toast-text')?.textContent === '已略過 2 則過期項目');
      assert.deepEqual(callsMade, ['/api/inbox/candidates/2/dismiss', '/api/inbox/advice/21/dismiss']);
      assert.deepEqual(bodies, [null, null], 'expired advice is dismissed without a reason');
      assert.equal(await page.locator('#inbox-expired-details').count(), 0, 'expired group is gone');
      assert.equal(await page.locator('#inbox-list-items button[data-section="candidate-1"]').count(), 1, 'pending candidate stays');
      assert.equal(await page.locator('#todo-toast-undo').isVisible(), true);

      callsMade.length = 0;
      await page.locator('#todo-toast-undo').click();
      await page.waitForFunction(() => document.querySelectorAll('#inbox-expired-details button.inbox-item').length === 2);
      assert.deepEqual(callsMade.slice().sort(), ['/api/inbox/advice/21/restore', '/api/inbox/candidates/2/restore']);
      assert.equal(await page.locator('#inbox-expired-details summary').innerText(), '已過期 2 · 不計入待處理');
      await context.close();
    });

    await check('inbox dismiss-all expired cancel and Escape send nothing and return focus to the button', async () => {
      const callsMade = [];
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [
            { id: 1, label: '待確認候選', chat_title: '室友', text: '內文', expired: false },
            { id: 2, label: '過期候選', chat_title: '舊室友', text: '舊訊息', expired: true }
          ],
          advice: []
        },
        write: async (route) => {
          callsMade.push(new URL(route.request().url()).pathname);
          return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox');
      await page.waitForFunction(() => document.getElementById('inbox-expired-details'));
      await page.locator('#inbox-expired-details summary').click();

      await page.locator('#inbox-expired-dismiss-all').click();
      await page.locator('#settings-apply-dialog').waitFor({ state: 'visible' });
      await page.locator('#cancel-settings-apply').click();
      await page.locator('#settings-apply-dialog').waitFor({ state: 'hidden' });
      assert.equal(await page.evaluate(() => document.activeElement.id), 'inbox-expired-dismiss-all');

      await page.locator('#inbox-expired-dismiss-all').click();
      await page.locator('#settings-apply-dialog').waitFor({ state: 'visible' });
      await page.keyboard.press('Escape');
      await page.locator('#settings-apply-dialog').waitFor({ state: 'hidden' });
      assert.equal(await page.evaluate(() => document.activeElement.id), 'inbox-expired-dismiss-all');

      assert.deepEqual(callsMade, []);
      assert.equal(await page.locator('#inbox-expired-details button.inbox-item').count(), 1);
      await context.close();
    });

    await check('inbox dismiss-all expired keeps failed items, reports the failure count, disables the button while sending, and undo restores only dismissed ones', async () => {
      const callsMade = [];
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 0,
          candidates: [
            { id: 2, label: '過期候選甲', chat_title: '舊室友', text: '舊訊息', expired: true },
            { id: 3, label: '過期候選乙', chat_title: '舊室友', text: '舊訊息', expired: true }
          ],
          advice: [
            { id: 22, chat_title: '舊窗口', summary: '過期建議', next_step: '步驟', questions: [], reply_draft: '草稿', expired: true }
          ]
        },
        write: async (route) => {
          const pathname = new URL(route.request().url()).pathname;
          callsMade.push(pathname);
          await new Promise(resolve => setTimeout(resolve, 150));
          if (pathname === '/api/inbox/candidates/3/dismiss') {
            return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false}' });
          }
          return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox');
      await page.waitForFunction(() => document.getElementById('inbox-expired-details'));
      assert.equal(await page.locator('#inbox-expired-details').evaluate(e => e.open), true, 'group opens when the selected item is expired');

      await page.locator('#inbox-expired-dismiss-all').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('inbox-expired-dismiss-all')?.disabled === true);
      await page.waitForFunction(() => document.getElementById('todo-toast-text')?.textContent === '已略過 2 則，1 則失敗');

      assert.deepEqual(callsMade, [
        '/api/inbox/candidates/2/dismiss',
        '/api/inbox/candidates/3/dismiss',
        '/api/inbox/advice/22/dismiss'
      ]);
      const group = page.locator('#inbox-expired-details');
      assert.equal(await group.evaluate(e => e.open), true, 'group stays open with the failed item');
      assert.equal(await group.locator('summary').innerText(), '已過期 1 · 不計入待處理');
      assert.equal(await group.locator('button.inbox-item[data-section="candidate-3"]').count(), 1);
      assert.equal(await page.locator('#inbox-expired-dismiss-all').isDisabled(), false);

      callsMade.length = 0;
      await page.locator('#todo-toast-undo').click();
      await page.waitForFunction(() => document.querySelectorAll('#inbox-expired-details button.inbox-item').length === 3);
      assert.deepEqual(callsMade.slice().sort(), ['/api/inbox/advice/22/restore', '/api/inbox/candidates/2/restore']);
      await context.close();
    });

    await check('inbox dismiss-all expired selects the next item or shows nothing left', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 0,
          candidates: [
            { id: 2, label: '過期候選', chat_title: '舊室友', text: '舊訊息', expired: true }
          ],
          advice: [
            { id: 21, chat_title: '舊窗口', summary: '過期建議', next_step: '步驟', questions: [], reply_draft: '草稿', expired: true }
          ]
        },
        write: async (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' })
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-2');
      await page.waitForFunction(() => document.getElementById('inbox-expired-dismiss-all'));
      assert.equal(await page.locator('#inbox-expired-details').evaluate(e => e.open), true);

      await page.locator('#inbox-expired-dismiss-all').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('todo-toast-text')?.textContent === '已略過 2 則過期項目');
      assert.equal(await page.locator('#inbox-detail').innerText().then(t => t.includes('都處理完了')), true);
      assert.equal(await page.locator('#inbox-list-items button.inbox-item').count(), 0);
      await context.close();
    });

    await check('inbox candidate dismiss and undo restore puts candidate back', async () => {
      const inboxData = {
        ok: true,
        enabled: true,
        pending_count: 2,
        candidates: [
          { id: 1, label: '週六前把投影機還給社團', chat_title: '室友', text: '內文', expired: false }
        ],
        advice: [
          { id: 20, chat_title: '窗口', summary: '給小工具上線一個明確時程', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }
        ]
      };
      const callsMade = [];
      const { context, page } = await fixture(browser, {
        inbox: inboxData,
        write: async (route, calls) => {
          const u = new URL(route.request().url());
          callsMade.push(u.pathname);
          return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-1');
      await page.waitForFunction(() => document.getElementById('inbox-cand-dismiss'));

      // Dismiss candidate 1
      await page.locator('#inbox-cand-dismiss').click();
      await page.waitForFunction(() => document.getElementById('todo-toast-text')?.textContent.includes('已略過「週六前把投影機還給社團」'));
      assert(callsMade.includes('/api/inbox/candidates/1/dismiss'));
      assert.equal(await page.locator('#inbox-list-items button[data-section="candidate-1"]').count(), 0);
      assert.equal(await page.locator('#todo-toast-text').innerText(), '已略過「週六前把投影機還給社團」');

      // Undo dismiss
      await page.locator('#todo-toast-undo').click();
      await page.waitForFunction(() => document.querySelector('#inbox-list-items button[data-section="candidate-1"]'));
      assert(callsMade.includes('/api/inbox/candidates/1/restore'));
      assert.equal(await page.locator('#inbox-list-items button[data-section="candidate-1"]').getAttribute('aria-current'), 'true');
      await context.close();
    });

    await check('focus inside undo notice pauses the countdown', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [{ id: 1, label: '測試候選', chat_title: '室友', text: '內文', expired: false }],
          advice: []
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-1');
      await page.waitForFunction(() => document.getElementById('inbox-cand-dismiss'));
      await page.locator('#inbox-cand-dismiss').click();
      await page.waitForFunction(() => !document.getElementById('todo-toast')?.hidden);

      // Focus undo button and hold for 8 seconds
      await page.locator('#todo-toast-undo').focus();
      await page.waitForTimeout(7500);
      assert.equal(await page.locator('#todo-toast').isVisible(), true, 'toast remains visible past 6s while focused');

      // Blur and wait for timeout
      await page.locator('#todo-toast-undo').blur();
      await page.waitForTimeout(6500);
      assert.equal(await page.locator('#todo-toast').isVisible(), false, 'toast hides after focus leaves');

      await context.close();
    });

    // spectra-scenario: inbox-console / Mark an advice as handled and undo
    // spectra-scenario: inbox-console / Advice has no plain dismiss
    await check('advice marked as handled and undo restore puts advice back', async () => {
      const callsMade = [];
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '給小工具上線一個明確時程', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        write: async (route) => {
          callsMade.push({ path: new URL(route.request().url()).pathname, body: route.request().postData() });
          return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForFunction(() => document.getElementById('inbox-advice-handled'));
      assert.deepEqual(await page.locator('#inbox-advice-handled, #inbox-advice-not-needed').evaluateAll(nodes => nodes.map(node => node.getAttribute('aria-label'))), ['已處理', '不需要']);
      assert.equal(await page.locator('#inbox-detail [aria-label="略過"]').count(), 0, 'no plain dismiss on an advice');

      await page.locator('#inbox-advice-handled').click();
      await page.waitForFunction(() => document.getElementById('todo-toast-text')?.textContent.includes('已標為已處理「給小工具上線一個明確時程」'));
      assert.deepEqual(callsMade, [{ path: '/api/inbox/advice/20/dismiss', body: '{"reason":"handled"}' }]);
      assert.equal(await page.locator('#inbox-list-items button[data-section="advice-20"]').count(), 0);
      assert.equal(await page.locator('#todo-toast-text').innerText(), '已標為已處理「給小工具上線一個明確時程」');

      await page.locator('#todo-toast-undo').click();
      await page.waitForFunction(() => document.querySelector('#inbox-list-items button[data-section="advice-20"]'));
      assert.equal(callsMade.at(-1).path, '/api/inbox/advice/20/restore');
      assert.equal(await page.locator('#inbox-list-items button[data-section="advice-20"]').getAttribute('aria-current'), 'true');

      await page.locator('#inbox-advice-not-needed').click();
      await page.waitForFunction(() => document.getElementById('todo-toast-text')?.textContent === '已標為不需要「給小工具上線一個明確時程」');
      assert.deepEqual(callsMade.at(-1), { path: '/api/inbox/advice/20/dismiss', body: '{"reason":"not_needed"}' });
      await context.close();
    });

    // spectra-scenario: assistant-display-name / Settings section keeps its title
    await check('settings edits the assistant display name in the section titled 助理', async () => {
      const { context, page, calls } = await fixture(browser, { config: { ...config, brain: { agent: 'claude-code', display_name: '小美' } } });
      assert.equal((await page.locator('#view-settings nav.side [data-section="brain"]').innerText()).split('\n')[0], '助理');
      await page.locator('[data-section="brain"]').click();
      assert.equal(await page.locator('#settings-detail-title').innerText(), '助理');
      assert.equal(await page.locator('label[for="f-brain.display_name"]').innerText(), '顯示名稱');
      assert.equal(await page.locator('[id="f-brain.display_name"]').inputValue(), '小美');
      await modifyField(page, '[id="f-brain.display_name"]', '阿福');
      await page.locator('#save').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('reconnect-notice').hidden === false);
      assert.equal(calls.find(call => call.path === '/settings/api/config').body.brain.display_name, '阿福');
      await context.close();
    });

    // spectra-scenario: assistant-display-name / Custom name in the header
    await check('custom display name shows in the header and changes after saving without a reload', async () => {
      const { context, page } = await fixture(browser, {
        config: { ...config, brain: { agent: 'claude-code', display_name: '小美' } },
        inbox: { ok: true, enabled: true, pending_count: 1, candidates: [], advice: [{ id: 20, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }] },
        thread: { ok: true, messages: [], proposal: null, answers: {}, reply_draft: '草稿', busy: false }
      });
      const indicator = page.locator('#brain-indicator');
      await page.waitForFunction(() => document.getElementById('brain-indicator').textContent === '小美 cursor · cursor-model');
      await page.locator('[data-tool="inbox"]').click();
      await page.locator('#inbox-list-items button[data-section="advice-20"]').click();
      await page.locator('section[aria-label="和小美討論"]').waitFor();
      assert.equal((await page.locator('.inbox-thread-title').innerText()), '和小美討論 A-20\n0 則');

      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="brain"]').click();
      await modifyField(page, '[id="f-brain.display_name"]', '阿福');
      await page.evaluate(() => { window.__notReloaded = true; });
      await page.locator('#save').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('brain-indicator').textContent === '阿福 cursor · cursor-model');
      assert.equal(await page.evaluate(() => window.__notReloaded), true);
      assert.equal((await page.locator('#view-settings nav.side [data-section="brain"]').innerText()).split('\n')[0], '助理');
      assert.equal(await indicator.innerText(), '阿福 cursor · cursor-model');
      assert.equal(await page.locator('#brain-current').innerText(), 'cursor / cursor-model');
      assert.equal(await page.locator('#brain-card-who h3').textContent(), '誰當阿福');
      // 開著的畫面就地換名，子元素（討論則數）保留
      assert.equal(await page.locator('.inbox-thread-title').textContent(), '和阿福討論 A-200 則');
      assert.equal(await page.locator('.inbox-thread-panel').getAttribute('aria-label'), '和阿福討論');
      await context.close();
    });

    await check('no screen shows 大腦 to the operator', async () => {
      const { context, page } = await fixture(browser);
      const visibleWord = () => page.evaluate(() => {
        const found = [];
        const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
        while (walker.nextNode()) {
          const node = walker.currentNode;
          if (!node.parentElement.closest('script') && node.textContent.includes('大腦')) found.push(node.textContent.trim());
        }
        for (const element of document.querySelectorAll('[aria-label], [placeholder], [title]')) {
          for (const attribute of ['aria-label', 'placeholder', 'title']) {
            if ((element.getAttribute(attribute) || '').includes('大腦')) found.push(attribute + '=' + element.getAttribute(attribute));
          }
        }
        return found;
      });
      for (const tool of ['overview', 'calendar', 'inbox', 'schedule', 'data', 'settings']) {
        await page.locator(`nav.tools [data-tool="${tool}"]`).click();
        await page.waitForTimeout(150);
        assert.deepEqual(await visibleWord(), [], tool);
      }
      await context.close();
    });

    await check('inbox advice detail shows its photos as thumbnails that open full size and close with Escape', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 2,
          candidates: [],
          advice: [
            { id: 20, chat_title: '窗口', summary: '看錯誤畫面', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false },
            { id: 21, chat_title: '窗口', summary: '沒有圖片', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }
          ]
        }
      });
      const pixel = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
      await context.route('http://telebrain.test/api/inbox/advice/20', route => route.fulfill({ contentType: 'application/json', body: '{"ok":true,"id":20,"images":[{"message_id":505},{"message_id":507}]}' }));
      await context.route('http://telebrain.test/api/inbox/advice/20/images/*', route => route.fulfill({ contentType: 'image/png', body: pixel }));
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');

      const thumbs = page.locator('#inbox-detail section[aria-label="圖片"] button');
      await thumbs.nth(1).waitFor();
      await page.waitForFunction(() => [...document.querySelectorAll('#inbox-detail section[aria-label="圖片"] img')].every(img => img.naturalWidth > 0));
      assert.deepEqual(await thumbs.locator('img').evaluateAll(images => images.map(img => img.getAttribute('src'))),
        ['/api/inbox/advice/20/images/505', '/api/inbox/advice/20/images/507']);
      assert.deepEqual(await thumbs.first().evaluate(button => [button.offsetWidth, button.offsetHeight]), [96, 96]);

      const dialog = page.locator('#inbox-photo-dialog');
      assert.equal(await dialog.isVisible(), false);
      await thumbs.first().click();
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await dialog.locator('img').getAttribute('src'), '/api/inbox/advice/20/images/505');
      await page.keyboard.press('Escape');
      await dialog.waitFor({ state: 'hidden' });
      assert.equal(await thumbs.first().evaluate(button => button === document.activeElement), true);

      await thumbs.nth(1).click();
      assert.equal(await dialog.locator('img').getAttribute('src'), '/api/inbox/advice/20/images/507');
      await dialog.getByRole('button', { name: '關閉' }).click();
      await dialog.waitFor({ state: 'hidden' });
      await thumbs.nth(1).click();
      await page.mouse.click(5, 5);
      await dialog.waitFor({ state: 'hidden' });

      await page.locator('#inbox-list-items button[data-section="advice-21"]').click();
      await page.waitForFunction(() => document.querySelector('#inbox-detail .inbox-detail-title')?.textContent === '沒有圖片');
      await page.waitForTimeout(100);
      assert.equal(await page.locator('#inbox-detail section[aria-label="圖片"]').isVisible(), false);
      await context.close();
    });

    await check('inbox discussion panel renders empty state when thread has no messages', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '給小工具上線一個明確時程', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: {
          ok: true,
          messages: [],
          proposal: null,
          answers: {},
          reply_draft: '草稿',
          busy: false
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');

      const panel = page.locator('section[aria-label="和助理討論"]');
      assert.equal(await panel.locator('h3').innerText(), '和助理討論 A-20\n0 則');
      assert.equal(await panel.locator('.inbox-thread-sub').innerText(), '與 Telegram 的「建議 A-20」同一串，兩邊同步');
      assert.equal(await panel.locator('.inbox-thread-empty').innerText(), '還沒有討論。回答左邊的問題或要求改草稿，助理會提議新版草稿；在 Telegram 回覆那則訊息也會出現在這裡。');
      await context.close();
    });

    await check('inbox discussion panel groups messages by date, aligns sides, and shows source notes', async () => {
      const now = new Date();
      const yesterday = new Date(now.getTime() - 86400000);
      const yesterdayIso = yesterday.toISOString();
      const todayIso1 = new Date(now.getTime() - 3600000).toISOString();
      const todayIso2 = now.toISOString();

      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '給小工具上線一個明確時程', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: {
          ok: true,
          messages: [
            { id: 1, advice_id: 20, role: 'user', text: '昨天提出時程詢問', via: 'console', created_at: yesterdayIso },
            { id: 2, advice_id: 20, role: 'brain', text: '今天助理回覆分析', via: 'telegram', created_at: todayIso1 },
            { id: 3, advice_id: 20, role: 'user', text: '今天用戶補充資訊', via: 'console', created_at: todayIso2 }
          ],
          proposal: null,
          answers: {},
          reply_draft: '草稿',
          busy: false
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');

      const panel = page.locator('section[aria-label="和助理討論"]');
      assert.equal(await panel.locator('#inbox-thread-count').innerText(), '3 則');

      const seps = panel.locator('.inbox-thread-sep-text');
      assert.equal(await seps.count(), 2);
      assert.equal(await seps.nth(0).innerText(), '昨天');
      assert.equal(await seps.nth(1).innerText(), '今天');

      const msgs = panel.locator('.inbox-thread-msg');
      assert.equal(await msgs.count(), 3);

      assert.equal(await msgs.nth(0).getAttribute('data-role'), 'user');
      assert.equal(await msgs.nth(0).locator('.inbox-thread-bubble').innerText(), '昨天提出時程詢問');
      assert.match(await msgs.nth(0).locator('.inbox-thread-meta').innerText(), /^\d\d:\d\d · 控制台$/);

      assert.equal(await msgs.nth(1).getAttribute('data-role'), 'brain');
      assert.equal(await msgs.nth(1).locator('.inbox-thread-bubble').innerText(), '今天助理回覆分析');
      assert.match(await msgs.nth(1).locator('.inbox-thread-meta').innerText(), /^\d\d:\d\d · Telegram$/);

      assert.equal(await msgs.nth(2).getAttribute('data-role'), 'user');
      assert.equal(await msgs.nth(2).locator('.inbox-thread-bubble').innerText(), '今天用戶補充資訊');
      assert.match(await msgs.nth(2).locator('.inbox-thread-meta').innerText(), /^\d\d:\d\d · 控制台$/);

      await context.close();
    });

    await check('inbox discussion panel escapes html tags and displays them as plain text', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '給小工具上線一個明確時程', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: {
          ok: true,
          messages: [
            { id: 1, advice_id: 20, role: 'brain', text: '<b>粗體測試</b> 與 <script>alert(1)</script>', via: 'telegram', created_at: '2026-11-06T09:00:00Z' }
          ],
          proposal: null,
          answers: {},
          reply_draft: '草稿',
          busy: false
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');

      const bubble = page.locator('.inbox-thread-msg .inbox-thread-bubble');
      assert.equal(await bubble.innerText(), '<b>粗體測試</b> 與 <script>alert(1)</script>');
      assert.equal(await page.locator('.inbox-thread-msg b').count(), 0);
      assert.equal(await page.locator('.inbox-thread-msg script').count(), 0);
      await context.close();
    });

    await check('inbox candidate detail does not show discussion panel', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [{ id: 10, label: '候選一', chat_title: '專案群組', text: '內容', expired: false }],
          advice: []
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-10');
      await page.waitForFunction(() => document.getElementById('inbox-cand-accept'));

      assert.equal(await page.locator('section[aria-label="和助理討論"]').count(), 0);
      await context.close();
    });

    await check('inbox discussion panel preserves scroll position and shows new message indicator when reading history', async () => {
      const manyMessages = Array.from({ length: 15 }, (_, i) => ({
        id: i + 1,
        advice_id: 20,
        role: i % 2 === 0 ? 'user' : 'brain',
        text: `討論訊息 ${i + 1}：這是一段較長的訊息內容以填滿高度並產生垂直捲軸`,
        via: 'telegram',
        created_at: '2026-11-06T01:00:00Z'
      }));

      let currentMessages = [...manyMessages];
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '給小工具上線一個明確時程', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: {
          ok: true,
          get messages() { return currentMessages; },
          proposal: null,
          answers: {},
          reply_draft: '草稿',
          busy: false
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');

      const scrollArea = page.locator('.inbox-thread-messages');
      await scrollArea.waitFor();
      await page.waitForFunction(() => document.querySelectorAll('.inbox-thread-msg').length === 15);

      // Scroll up in column-reverse (scrollTop < 0)
      await scrollArea.evaluate(el => { el.scrollTop = -150; });
      const initialScroll = await scrollArea.evaluate(el => el.scrollTop);
      assert(initialScroll < -50, `scrolled up, got ${initialScroll}`);

      // Add a new message and trigger refreshAdviceThread
      currentMessages.push({
        id: 16,
        advice_id: 20,
        role: 'brain',
        text: '助理最新回覆',
        via: 'telegram',
        created_at: '2026-11-06T02:00:00Z'
      });
      await page.evaluate(async () => {
        if (typeof refreshAdviceThread === 'function') await refreshAdviceThread();
      });

      // Position should be preserved and '有新訊息' button should appear
      const afterScroll = await scrollArea.evaluate(el => el.scrollTop);
      assert.equal(afterScroll, initialScroll, 'scroll position unchanged');
      const newMsgBtn = page.locator('#inbox-thread-new-msg');
      await newMsgBtn.waitFor({ state: 'visible' });
      assert.equal(await newMsgBtn.innerText(), '有新訊息');

      // Clicking '有新訊息' scrolls to bottom (scrollTop = 0) and hides button
      await newMsgBtn.click();
      await page.waitForFunction(() => Math.abs(document.querySelector('.inbox-thread-messages').scrollTop) <= 5);
      assert.equal(await newMsgBtn.isVisible(), false);

      await context.close();
    });

    // spectra-scenario: inbox-console / Enter while composing
    await check('inbox discussion panel ignores Enter while composing with isComposing and keyCode 229', async () => {
      let postCount = 0;
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: {
          ok: true,
          messages: [],
          proposal: null,
          answers: {},
          reply_draft: '草稿',
          busy: false
        },
        write: async (route) => {
          const url = new URL(route.request().url());
          if (url.pathname.startsWith('/api/inbox/advice/') && url.pathname.endsWith('/messages')) {
            postCount++;
            return route.fulfill({ status: 202, contentType: 'application/json', body: '{"ok":true,"message_id":99}' });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');

      const input = page.locator('#inbox-thread-input');
      await input.fill('測試中文輸入法');

      // 1. isComposing: true
      await input.dispatchEvent('keydown', { key: 'Enter', isComposing: true });
      assert.equal(postCount, 0, 'did not send when isComposing is true');
      assert.equal(await input.inputValue(), '測試中文輸入法');

      // 2. keyCode: 229
      await input.dispatchEvent('keydown', { key: 'Enter', keyCode: 229 });
      assert.equal(postCount, 0, 'did not send when keyCode is 229');
      assert.equal(await input.inputValue(), '測試中文輸入法');

      // Shift+Enter does not send
      await input.dispatchEvent('keydown', { key: 'Enter', shiftKey: true });
      assert.equal(postCount, 0, 'did not send on Shift+Enter');

      await context.close();
    });

    // spectra-scenario: inbox-advice-thread / Reset then talk
    await check('inbox discussion panel resets the session on /reset instead of sending it', async () => {
      const posts = [];
      let busy = true;
      const notice = '已重開討論 session，下一則訊息會開新的對話；建議內容與已回答問題仍會帶給助理';
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true, enabled: true, pending_count: 1, candidates: [],
          advice: [{ id: 184, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: { ok: true, messages: [], proposal: null, answers: {}, reply_draft: '草稿', busy: false },
        write: async (route) => {
          const path = new URL(route.request().url()).pathname;
          if (!path.startsWith('/api/inbox/advice/')) return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
          posts.push({ path, body: route.request().postData() });
          if (path.endsWith('/messages')) return route.fulfill({ status: 202, contentType: 'application/json', body: '{"ok":true,"message_id":99}' });
          if (busy) return route.fulfill({ status: 409, contentType: 'application/json', body: '{"ok":false,"error":"這則建議的討論回覆中，請等回覆完成再重開"}' });
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-184');
      await page.waitForSelector('section[aria-label="和助理討論"]');
      const input = page.locator('#inbox-thread-input');
      const shown = page.locator('#inbox-thread-notice');
      const error = page.locator('#inbox-thread-error');

      await input.fill('/reset');
      await input.press('Enter');
      await error.waitFor({ state: 'visible' });
      assert.equal(await error.textContent(), '這則建議的討論回覆中，請等回覆完成再重開');
      assert.equal(await shown.isVisible(), false);
      assert.equal(await input.inputValue(), '/reset');

      busy = false;
      await input.fill('  /ReSet \n');
      await page.locator('#inbox-thread-send').click();
      await shown.waitFor({ state: 'visible' });
      assert.equal(await shown.textContent(), notice);
      assert.equal(await shown.getAttribute('role'), 'status');
      assert.equal(await error.isVisible(), false);
      assert.equal(await input.inputValue(), '');
      assert.equal(await page.locator('.inbox-thread-msg').count(), 0);
      await page.evaluate(() => refreshAdviceThread());
      assert.equal(await shown.isVisible(), true);

      await input.fill('更新摘要');
      await input.press('Enter');
      await shown.waitFor({ state: 'hidden' });
      await page.waitForFunction(() => !document.getElementById('inbox-thread-send').disabled);
      assert.deepEqual(posts, [
        { path: '/api/inbox/advice/184/session/reset', body: null },
        { path: '/api/inbox/advice/184/session/reset', body: null },
        { path: '/api/inbox/advice/184/messages', body: '{"text":"更新摘要"}' },
      ]);

      await context.close();
    });

    // spectra-scenario: inbox-advice-thread / Command menu
    await check('inbox discussion panel lists commands while the input starts with a slash', async () => {
      const posts = [];
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true, enabled: true, pending_count: 1, candidates: [],
          advice: [{ id: 184, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: { ok: true, messages: [], proposal: null, answers: {}, reply_draft: '草稿', busy: false },
        write: async (route) => {
          const path = new URL(route.request().url()).pathname;
          if (path.startsWith('/api/inbox/advice/')) posts.push(path);
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-184');
      await page.waitForSelector('section[aria-label="和助理討論"]');
      const input = page.locator('#inbox-thread-input');
      const menu = page.locator('#inbox-thread-commands');
      const options = menu.getByRole('option');
      const selected = () => options.evaluateAll(all => all.map(o => o.getAttribute('aria-selected') === 'true'));
      const focused = () => input.evaluate(node => node === document.activeElement);

      await input.fill('/');
      await menu.waitFor({ state: 'visible' });
      assert.equal(await menu.locator('.inbox-thread-commands-title').textContent(), '指令');
      assert.deepEqual(await options.allInnerTexts(), ['/reset\n重開這則建議的討論 session']);
      assert.deepEqual(await selected(), [true]);
      const [menuBox, inputBox] = [await menu.boundingBox(), await input.boundingBox()];
      assert.ok(menuBox.y + menuBox.height <= inputBox.y, 'the menu is above the input');

      for (const value of ['/x', '說明 /', '/reset ', '']) {
        await input.fill(value);
        assert.equal(await menu.isVisible(), false, value);
      }

      for (const key of ['Enter', 'Tab']) {
        await input.fill('/RE');
        await input.press(key);
        assert.equal(await input.inputValue(), '/reset', key);
        assert.equal(await menu.isVisible(), false, key);
        assert.equal(await focused(), true, key);
      }

      await input.fill('/r');
      await input.press('Escape');
      assert.equal(await menu.isVisible(), false);
      assert.equal(await input.inputValue(), '/r');

      await input.fill('/');
      await options.first().click();
      assert.equal(await input.inputValue(), '/reset');
      assert.equal(await menu.isVisible(), false);
      assert.equal(await focused(), true);

      await input.fill('/');
      await input.evaluate(node => node.blur());
      assert.equal(await menu.isVisible(), false);
      assert.deepEqual(posts, []);

      await page.evaluate(() => THREAD_COMMANDS.push({ name: '/rest', description: '第二個指令' }));
      await input.fill('/res');
      assert.deepEqual(await selected(), [true, false]);
      await input.press('ArrowDown');
      assert.deepEqual(await selected(), [false, true]);
      await input.press('ArrowDown');
      assert.deepEqual(await selected(), [true, false]);
      await input.press('ArrowUp');
      await input.press('Enter');
      assert.equal(await input.inputValue(), '/rest');

      // 整行已是指令時 Enter 執行它
      await input.fill('/reset');
      await input.press('Enter');
      await page.locator('#inbox-thread-notice').waitFor({ state: 'visible' });
      assert.deepEqual(posts, ['/api/inbox/advice/184/session/reset']);
      assert.equal(await menu.isVisible(), false);

      await context.close();
    });

    await check('inbox discussion panel does not send blank or whitespace message', async () => {
      let postCount = 0;
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        write: async (route) => {
          const url = new URL(route.request().url());
          if (url.pathname.startsWith('/api/inbox/advice/') && url.pathname.endsWith('/messages')) {
            postCount++;
            return route.fulfill({ status: 202, contentType: 'application/json', body: '{"ok":true,"message_id":99}' });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');

      const input = page.locator('#inbox-thread-input');
      const sendBtn = page.locator('#inbox-thread-send');

      // Empty
      await input.fill('');
      await sendBtn.click();
      assert.equal(postCount, 0, 'blank did not send');

      // Whitespace only
      await input.fill('   \n  ');
      await sendBtn.click();
      assert.equal(postCount, 0, 'whitespace did not send');

      await context.close();
    });

    await check('inbox discussion panel handles send failure by showing error and preserving input', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        write: async (route) => {
          const url = new URL(route.request().url());
          if (url.pathname.startsWith('/api/inbox/advice/') && url.pathname.endsWith('/messages')) {
            return route.fulfill({ status: 502, contentType: 'application/json', body: JSON.stringify({ error: '後端忙碌，請稍後再試' }) });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');

      const input = page.locator('#inbox-thread-input');
      await input.fill('重要事項請記錄');
      await page.locator('#inbox-thread-send').click();

      const errBox = page.locator('#inbox-thread-error');
      await errBox.waitFor({ state: 'visible' });
      assert.equal(await errBox.innerText(), '後端忙碌，請稍後再試');
      assert.equal(await input.inputValue(), '重要事項請記錄');

      await context.close();
    });

    // spectra-scenario: inbox-console / Send and wait
    await check('inbox discussion panel sends message, clears input, shows thinking note, and clears note on brain reply', async () => {
      let postedBody = null;
      let threadMessages = [];
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: {
          ok: true,
          get messages() { return threadMessages; },
          proposal: null,
          answers: {},
          reply_draft: '草稿',
          busy: false
        },
        write: async (route) => {
          const url = new URL(route.request().url());
          if (url.pathname.startsWith('/api/inbox/advice/') && url.pathname.endsWith('/messages')) {
            postedBody = JSON.parse(route.request().postData());
            return route.fulfill({ status: 202, contentType: 'application/json', body: '{"ok":true,"message_id":100}' });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');

      const input = page.locator('#inbox-thread-input');
      await input.fill('舊版週五可以先給');

      // Send via Enter
      await input.press('Enter');
      await page.waitForFunction(() => document.getElementById('inbox-thread-input').value === '');

      assert.deepEqual(postedBody, { text: '舊版週五可以先給' });
      assert.equal(await input.inputValue(), '');

      // Thinking note displayed
      const thinking = page.locator('#inbox-thread-thinking');
      await thinking.waitFor({ state: 'visible' });
      assert.match(await thinking.innerText(), /助理思考中，可以先去處理其他項目/);

      // Brain replies
      threadMessages.push({
        id: 101,
        advice_id: 20,
        role: 'brain',
        text: '收到，我已更新草稿',
        via: 'telegram',
        created_at: '2026-11-06T03:00:00Z'
      });
      await page.evaluate(async () => {
        if (typeof refreshAdviceThread === 'function') await refreshAdviceThread();
      });

      // Thinking note should disappear
      await page.waitForFunction(() => !document.getElementById('inbox-thread-thinking') || document.getElementById('inbox-thread-thinking').hidden);
      assert.equal(await thinking.count() === 0 || !(await thinking.isVisible()), true);

      await context.close();
    });

    await check('inbox discussion thinking note compares against thread row ids, not the Telegram message_id from POST', async () => {
      const threadMessages = [
        { id: 5, advice_id: 20, role: 'user', text: '先前提問', via: 'console', created_at: '2026-11-06T01:00:00Z' },
        { id: 6, advice_id: 20, role: 'brain', text: '先前回覆', via: 'telegram', created_at: '2026-11-06T01:01:00Z' },
      ];
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        },
        thread: {
          ok: true,
          get messages() { return threadMessages; },
          proposal: null,
          answers: {},
          reply_draft: '草稿',
          busy: false
        },
        write: async (route) => {
          const url = new URL(route.request().url());
          if (url.pathname.startsWith('/api/inbox/advice/') && url.pathname.endsWith('/messages')) {
            return route.fulfill({ status: 202, contentType: 'application/json', body: '{"ok":true,"message_id":98765}' });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');
      const thinkingVisible = () => page.evaluate(() => {
        const node = document.getElementById('inbox-thread-thinking');
        return !!node && !node.hidden;
      });

      await page.locator('#inbox-thread-input').fill('請再改短一點');
      await page.locator('#inbox-thread-send').click();
      await page.waitForFunction(() => document.getElementById('inbox-thread-input').value === '');
      assert.equal(await thinkingVisible(), true, 'thinking note shows right after send');

      threadMessages.push({ id: 7, advice_id: 20, role: 'user', text: '請再改短一點', via: 'console', created_at: '2026-11-06T03:00:00Z' });
      await page.evaluate(() => refreshAdviceThread());
      assert.equal(await thinkingVisible(), true, 'thinking note stays until a brain message newer than the pre-send max id appears');

      threadMessages.push({ id: 8, advice_id: 20, role: 'brain', text: '已縮短草稿', via: 'telegram', created_at: '2026-11-06T03:00:30Z' });
      await page.evaluate(() => refreshAdviceThread());
      await page.waitForFunction(() => {
        const node = document.getElementById('inbox-thread-thinking');
        return !node || node.hidden;
      }, null, { timeout: 3000 });

      await context.close();
    });

    // spectra-scenario: inbox-console / Note stays with its advice
    await check('inbox discussion thinking note stays with the advice it was sent from', async () => {
      const idle = { ok: true, messages: [], proposal: null, answers: {}, reply_draft: '草稿', busy: false };
      const advice = id => ({ id, chat_title: '窗口' + id, summary: '摘要' + id, next_step: '步驟', questions: [], reply_draft: '草稿', expired: false });
      const { context, page } = await fixture(browser, {
        inbox: { ok: true, enabled: true, pending_count: 2, candidates: [], advice: [advice(12), advice(15)] },
        threads: { '/api/inbox/advice/12/thread': idle, '/api/inbox/advice/15/thread': idle },
        write: async route => {
          if (new URL(route.request().url()).pathname === '/api/inbox/advice/12/messages') return route.fulfill({ status: 202, contentType: 'application/json', body: '{"ok":true,"message_id":100}' });
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        },
      });
      const thinkingVisible = () => page.evaluate(() => {
        const node = document.getElementById('inbox-thread-thinking');
        return !!node && !node.hidden;
      });
      const openAdvice = async id => {
        await page.locator(`#inbox-list-items button.inbox-item[data-section="advice-${id}"]`).click();
        await page.waitForFunction(id => document.querySelector('.inbox-thread-title')?.textContent.startsWith(`和助理討論 A-${id}`) && !isThreadFetching, id);
      };

      await page.goto('http://telebrain.test/?view=inbox&section=advice-12');
      await page.waitForSelector('section[aria-label="和助理討論"]');
      await page.locator('#inbox-thread-input').fill('先看 12 號');
      await page.locator('#inbox-thread-send').click();
      await page.waitForFunction(() => document.getElementById('inbox-thread-input').value === '');
      assert.equal(await thinkingVisible(), true, '#12 shows the note after sending');

      await openAdvice(15);
      assert.equal(await thinkingVisible(), false, '#15 does not show the note of #12');

      await openAdvice(12);
      assert.equal(await thinkingVisible(), true, '#12 shows the note again');
      await context.close();
    });

    // spectra-scenario: go-inbox-advice / Discussion still refused
    await check('inbox discussion shows why a message sent from the console was refused and stops thinking', async () => {
      const notice = '目前助理用的 AI Provider「Codex」不支援建議討論；建議討論目前只支援 Claude Code。';
      const threadMessages = [];
      const { context, page, errors } = await fixture(browser, {
        inbox: { ok: true, enabled: true, pending_count: 1, candidates: [], advice: [{ id: 20, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }] },
        thread: { ok: true, get messages() { return threadMessages; }, proposal: null, answers: {}, reply_draft: '草稿', busy: false },
        write: async route => {
          if (new URL(route.request().url()).pathname === '/api/inbox/advice/20/messages') return route.fulfill({ status: 202, contentType: 'application/json', body: '{"ok":true,"message_id":98765}' });
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        },
      });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('section[aria-label="和助理討論"]');
      await page.locator('#inbox-thread-input').fill('幫我改短一點');
      await page.locator('#inbox-thread-send').click();
      await page.waitForFunction(() => document.getElementById('inbox-thread-input').value === '');

      // 助理拒絕後，討論紀錄裡是操作者那一句與拒絕說明
      threadMessages.push({ id: 1, advice_id: 20, role: 'user', text: '幫我改短一點', via: 'console', created_at: '2026-11-06T03:00:00Z' },
        { id: 2, advice_id: 20, role: 'brain', text: notice, via: 'telegram', created_at: '2026-11-06T03:00:01Z' });
      await page.evaluate(() => refreshAdviceThread());

      await page.waitForFunction(() => { const node = document.getElementById('inbox-thread-thinking'); return !node || node.hidden; }, null, { timeout: 3000 });
      assert.deepEqual(await page.locator('#inbox-thread-list .inbox-thread-msg').evaluateAll(rows => rows.map(r => [r.dataset.role, r.querySelector('.inbox-thread-bubble').textContent])),
        [['user', '幫我改短一點'], ['brain', notice]]);
      await page.screenshot({ path: path.join(output, 'inbox-discussion-refused-1280.png'), fullPage: true });
      assert.deepEqual(errors, []);
      await context.close();
    });

    // spectra-scenario: inbox-console / Adopt
    await check('inbox advice detail displays proposal block with char-level diff and adopt updates draft', async () => {
      let adoptCalled = false;
      let threadProposal = {
        reply_draft: '舊版可以在 11/13 前先給你',
        created_at: '2026-11-06T09:00:00Z'
      };
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{
            id: 20,
            chat_title: '窗口',
            summary: '時程討論',
            next_step: '步驟',
            questions: [],
            reply_draft: '舊版可以在 [請填入日期] 前先給你',
            expired: false
          }]
        },
        thread: {
          ok: true,
          messages: [],
          get proposal() { return threadProposal; },
          answers: {},
          reply_draft: '舊版可以在 [請填入日期] 前先給你',
          busy: false
        },
        write: async (route) => {
          const url = new URL(route.request().url());
          if (url.pathname === '/api/inbox/advice/20/proposal/adopt') {
            adoptCalled = true;
            threadProposal = null;
            return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('.inbox-proposal-box');

      // Check proposal box title and diff highlight
      const proposalBox = page.locator('.inbox-proposal-box');
      assert.equal(await proposalBox.locator('.inbox-proposal-title').innerText(), '助理提議的更新');
      assert.equal(await proposalBox.locator('.inbox-proposal-label').innerText(), '回覆草稿 · 綠色是改動處');
      assert.deepEqual(await proposalBox.locator('.inbox-proposal-actions button').allTextContents(), ['採用提議', '保留原本']);

      const highlight = proposalBox.locator('.draft-proposal-change');
      await highlight.waitFor();
      assert.equal(await highlight.innerText(), '11/13');

      // Adopt proposed draft
      await page.locator('#inbox-proposal-adopt').click();
      await page.waitForFunction(() => !document.querySelector('.inbox-proposal-box'));
      assert.equal(adoptCalled, true);

      // Reply draft updated
      assert.equal(await page.locator('#inbox-advice-draft').innerText(), '舊版可以在 11/13 前先給你');
      assert.equal(await page.locator('#todo-toast-text').innerText(), '已採用提議');

      await context.close();
    });

    // spectra-scenario: inbox-console / Stale proposal is marked
    await check('advice proposal compares only the changed fields, marks a stale one and shows them once adopted', async () => {
      let proposal = { summary: '改成三款 <b>x</b>', facts: ['已確認三款'], next_step: '步驟', questions: [], created_at: '2026-11-06T09:00:00Z', stale: true };
      const advice = { id: 20, chat_title: '窗口', summary: '時程討論', facts: ['舊事實'], next_step: '步驟', questions: ['哪一款？'], reply_draft: '草稿', expired: false };
      const inbox = { ok: true, enabled: true, pending_count: 1, candidates: [], advice: [advice] };
      const thread = { ok: true, messages: [], get proposal() { return proposal; }, answers: {}, reply_draft: '草稿', busy: false };
      const { context, page } = await fixture(browser, { inbox, thread, write: route => { proposal = null; return route.fulfill({ json: { ok: true } }); } });
      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      const box = page.locator('.inbox-proposal-box');
      await box.waitFor();
      const fields = await box.locator('.inbox-proposal-field').evaluateAll(nodes => nodes.map(node => [node.dataset.field, node.querySelector('.inbox-proposal-label').textContent, node.querySelector('.inbox-proposal-old').textContent, node.querySelector('.inbox-proposal-body').textContent]));
      assert.deepEqual(fields, [
        ['summary', '摘要', '時程討論', '改成三款 <b>x</b>'],
        ['facts', '已知事實', '舊事實', '已確認三款'],
        ['questions', '待釐清問題', '哪一款？', '（無）'],
      ]);
      assert.equal(await box.locator('b').count(), 0);
      assert.equal(await box.locator('.inbox-proposal-stale').textContent(), '建議已有新進展，這份提議是在更新前提出的');
      assert.deepEqual(await box.locator('.inbox-proposal-actions button').allTextContents(), ['採用提議', '保留原本']);
      await page.locator('#inbox-thread-input').fill('還沒送出的訊息');
      await page.screenshot({ path: path.join(output, 'advice-proposal-fields.png') });

      await page.locator('#inbox-proposal-adopt').click();
      await page.waitForFunction(() => !document.querySelector('.inbox-proposal-box'));
      assert.equal(await page.locator('.inbox-detail-title').textContent(), '改成三款 <b>x</b>');
      assert.equal(await page.locator('#inbox-advice-facts .inbox-section-body').textContent(), '已確認三款');
      assert.equal(await page.locator('#inbox-advice-questions li').count(), 0);
      assert.match(await page.locator('#inbox-list-items [data-section="advice-20"]').textContent(), /改成三款/);
      assert.equal(await page.locator('#inbox-thread-input').inputValue(), '還沒送出的訊息', 'a typed message survives the redraw');
      await context.close();
    });

    await check('inbox advice detail keep original proposal calls discard and removes proposal block', async () => {
      let discardCalled = false;
      let threadProposal = {
        reply_draft: '舊版可以在 11/13 前先給你',
        created_at: '2026-11-06T09:00:00Z'
      };
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{
            id: 20,
            chat_title: '窗口',
            summary: '時程討論',
            next_step: '步驟',
            questions: [],
            reply_draft: '舊版可以在 [請填入日期] 前先給你',
            expired: false
          }]
        },
        thread: {
          ok: true,
          messages: [],
          get proposal() { return threadProposal; },
          answers: {},
          reply_draft: '舊版可以在 [請填入日期] 前先給你',
          busy: false
        },
        write: async (route) => {
          const url = new URL(route.request().url());
          if (url.pathname === '/api/inbox/advice/20/proposal/discard') {
            discardCalled = true;
            threadProposal = null;
            return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('.inbox-proposal-box');

      await page.locator('#inbox-proposal-keep').click();
      await page.waitForFunction(() => !document.querySelector('.inbox-proposal-box'));
      assert.equal(discardCalled, true);

      // Reply draft remains original
      assert.match(await page.locator('#inbox-advice-draft').innerText(), /舊版可以在 \[請填入日期\] 前先給你/);

      await context.close();
    });

    await check('inbox advice detail proposal over 4000 characters displays without highlights and with length note', async () => {
      const longA = 'A'.repeat(2100);
      const longB = 'B'.repeat(2100);
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{
            id: 20,
            chat_title: '窗口',
            summary: '超長草稿',
            next_step: '步驟',
            questions: [],
            reply_draft: longA,
            expired: false
          }]
        },
        thread: {
          ok: true,
          messages: [],
          proposal: {
            reply_draft: longB,
            created_at: '2026-11-06T09:00:00Z'
          },
          answers: {},
          reply_draft: longA,
          busy: false
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('.inbox-proposal-box');

      const proposalBox = page.locator('.inbox-proposal-box');
      assert.match(await proposalBox.locator('.inbox-proposal-label').innerText(), /內容較長，未標示改動處/);
      assert.equal(await proposalBox.locator('.draft-proposal-change').count(), 0);

      await context.close();
    });

    await check('inbox advice detail adopt failure displays error inside proposal block', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{
            id: 20,
            chat_title: '窗口',
            summary: '時程討論',
            next_step: '步驟',
            questions: [],
            reply_draft: '草稿',
            expired: false
          }]
        },
        thread: {
          ok: true,
          messages: [],
          proposal: {
            reply_draft: '新草稿',
            created_at: '2026-11-06T09:00:00Z'
          },
          answers: {},
          reply_draft: '草稿',
          busy: false
        },
        write: async (route) => {
          const url = new URL(route.request().url());
          if (url.pathname === '/api/inbox/advice/20/proposal/adopt') {
            return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: '採用失敗，請重試' }) });
          }
          return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('.inbox-proposal-box');

      await page.locator('#inbox-proposal-adopt').click();
      const errBox = page.locator('#inbox-proposal-error');
      await errBox.waitFor({ state: 'visible' });
      assert.equal(await errBox.innerText(), '採用失敗，請重試');
      assert.equal(await page.locator('.inbox-proposal-box').count(), 1);

      await context.close();
    });

    await check('inbox advice detail marks answered questions with badge and answer text', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [],
          advice: [{
            id: 20,
            chat_title: '窗口',
            summary: '問題討論',
            next_step: '步驟',
            questions: ['時程何時公布？', '舊版是否先上？', '誰來確認需求？'],
            reply_draft: '草稿',
            expired: false
          }]
        },
        thread: {
          ok: true,
          messages: [],
          proposal: null,
          answers: { '1': '舊版可以先上線' },
          reply_draft: '草稿',
          busy: false
        }
      });

      await page.goto('http://telebrain.test/?view=inbox&section=advice-20');
      await page.waitForSelector('#inbox-advice-questions');

      const items = page.locator('#inbox-advice-questions li');
      assert.equal(await items.count(), 3);

      // Question 0: not answered
      assert.equal(await items.nth(0).locator('.inbox-question-answered-badge').count(), 0);

      // Question 1: answered
      const q1Badge = items.nth(1).locator('.inbox-question-answered-badge');
      await q1Badge.waitFor();
      assert.equal(await q1Badge.innerText(), '✓ 已回答');
      assert.equal(await items.nth(1).locator('.inbox-question-answer-text').innerText(), '舊版可以先上線');

      // Question 2: not answered
      assert.equal(await items.nth(2).locator('.inbox-question-answered-badge').count(), 0);

      await context.close();
    });

    await check('overview inbox entry displays pending counts excluding expired and links to inbox', async () => {
      const { context, page, reads } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 4,
          candidates: [
            { id: 1, label: '候選一', expired: false },
            { id: 2, label: '候選二', expired: false },
            { id: 3, label: '候選三', expired: false },
            { id: 4, label: '已過期候選', expired: true }
          ],
          advice: [
            { id: 10, summary: '建議一', expired: false }
          ]
        }
      });

      const readsBefore = reads.filter(p => p === '/api/inbox').length;
      await page.goto('http://telebrain.test/?view=overview');
      const section = page.locator('#overview-inbox-section');
      await section.waitFor({ state: 'visible' });

      assert.equal(await section.locator('.overview-inbox-title').innerText(), '收件匣');
      assert.equal(await section.locator('#overview-inbox-summary').innerText(), '3 個待確認 · 1 則建議');
      assert.equal(await section.locator('#overview-inbox-link').innerText(), '4');

      // Verify /api/inbox was not requested extra times for overview
      const inboxReads = reads.filter(p => p === '/api/inbox').length;
      assert.equal(inboxReads - readsBefore, 1, 'inbox read count should only increase by 1 for shell poll on overview');

      // Click link opens inbox tool
      await section.locator('#overview-inbox-link').click();
      await page.waitForFunction(() => document.getElementById('view-inbox') && !document.getElementById('view-inbox').hidden);
      assert.equal(await page.locator('#view-inbox').isVisible(), true);

      await context.close();
    });

    await check('overview inbox entry shows all-done message when pending count is 0', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 0,
          candidates: [],
          advice: []
        }
      });

      await page.goto('http://telebrain.test/?view=overview');
      const section = page.locator('#overview-inbox-section');
      await section.waitFor({ state: 'visible' });

      assert.equal(await section.locator('#overview-inbox-summary').innerText(), '都處理完了');
      assert.equal(await section.locator('#overview-inbox-link').innerText(), '0');

      await section.locator('#overview-inbox-link').click();
      await page.waitForFunction(() => document.getElementById('view-inbox') && !document.getElementById('view-inbox').hidden);
      assert.equal(await page.locator('#view-inbox').isVisible(), true);

      await context.close();
    });

    await check('overview inbox entry is hidden when inbox is disabled', async () => {
      const { context, page } = await fixture(browser, {
        inbox: {
          ok: true,
          enabled: false,
          pending_count: 0,
          candidates: [],
          advice: []
        }
      });

      await page.goto('http://telebrain.test/?view=overview');
      await page.waitForSelector('#view-overview');
      await page.waitForTimeout(100);

      const section = page.locator('#overview-inbox-section');
      assert.equal(await section.count() === 0 || !await section.isVisible(), true);

      await context.close();
    });

    await check('overview inbox entry displays error message when reading inbox fails', async () => {
      const { context, page } = await fixture(browser, {
        readStatus: {
          '/api/inbox': [500, { ok: false, error: '後端錯誤' }]
        }
      });

      await page.goto('http://telebrain.test/?view=overview');
      const section = page.locator('#overview-inbox-section');
      await section.waitFor({ state: 'visible' });

      const errEl = section.locator('#overview-inbox-error');
      await errEl.waitFor({ state: 'visible' });
      assert.equal(await errEl.innerText(), '無法載入收件匣');

      // Rest of overview is not affected
      assert.equal(await page.locator('#view-overview').isVisible(), true);

      await context.close();
    });

    await check('drilldown: schedule phone drills into an item', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForSelector('#schedule-nav');

      // Showing list, detail is hidden
      assert.equal(await page.locator('#schedule-nav').isVisible(), true, 'list is shown at 390px without selection');
      assert.equal(await page.locator('#schedule-detail').isVisible(), false, 'detail is hidden at 390px without selection');

      // Select schedule
      const firstSchedule = page.locator('#schedule-list-items button.schedule-item').first();
      await firstSchedule.click();

      // Only detail is shown with back button
      assert.equal(await page.locator('#schedule-detail').isVisible(), true, 'detail is shown after select');
      assert.equal(await page.locator('#schedule-nav').isVisible(), false, 'list is hidden after select');
      const backBtn = page.locator('#schedule-detail .drill-back');
      await backBtn.waitFor({ state: 'visible' });
      assert.equal(await backBtn.getAttribute('aria-label'), '排程');

      await context.close();
    });

    await check('drilldown: back returns to list via back button and browser back', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForSelector('#schedule-list-items button.schedule-item');

      // Scroll list
      await page.evaluate(() => {
        const scroller = document.querySelector('#view-schedule .list-detail-list') || document.querySelector('#view-schedule');
        scroller.scrollTop = 50;
      });

      const items = page.locator('#schedule-list-items button.schedule-item');
      await items.first().click();

      // In detail
      assert.equal(await page.locator('#schedule-detail').isVisible(), true);
      assert.equal(await page.locator('#schedule-nav').isVisible(), false);

      // Click back button
      const backBtn = page.locator('#schedule-detail .drill-back');
      await backBtn.click();

      // Returned to list
      assert.equal(await page.locator('#schedule-nav').isVisible(), true, 'list is shown after back button');
      assert.equal(await page.locator('#schedule-detail').isVisible(), false, 'detail is hidden after back button');

      // Test browser back
      await items.first().click();
      assert.equal(await page.locator('#schedule-detail').isVisible(), true);
      assert.equal(await page.locator('#schedule-nav').isVisible(), false);

      await page.goBack();
      assert.equal(await page.locator('#schedule-nav').isVisible(), true, 'list is shown after browser back');
      assert.equal(await page.locator('#schedule-detail').isVisible(), false, 'detail is hidden after browser back');

      await context.close();
    });

    await check('drilldown: medium window stacks and wide window displays side by side', async () => {
      const { context, page } = await fixture(browser, { schedules: true });

      // 700px medium stacks
      await page.setViewportSize({ width: 700, height: 900 });
      await page.goto('http://telebrain.test/?view=schedule&section=1');
      await page.waitForSelector('#schedule-detail');
      assert.equal(await page.locator('#schedule-nav').isVisible(), true);
      assert.equal(await page.locator('#schedule-detail').isVisible(), true);
      const list700 = await page.locator('#schedule-nav').boundingBox();
      const detail700 = await page.locator('#schedule-detail').boundingBox();
      assert(list700.y + list700.height <= detail700.y + 1, '700px list is above detail');
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), '700px no horizontal overflow');

      // 1440px wide side by side
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.waitForTimeout(50);
      assert.equal(await page.locator('#schedule-nav').isVisible(), true);
      assert.equal(await page.locator('#schedule-detail').isVisible(), true);
      const list1440 = await page.locator('#schedule-nav').boundingBox();
      const detail1440 = await page.locator('#schedule-detail').boundingBox();
      assert(list1440.x + list1440.width <= detail1440.x + 1, '1440px columns sit side by side');
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), '1440px no horizontal overflow');

      await context.close();
    });

    await check('drilldown: schedule and inbox back labels, url selection and polling history', async () => {
      const { context, page } = await fixture(browser, {
        schedules: true,
        inbox: {
          ok: true,
          enabled: true,
          pending_count: 1,
          candidates: [
            { id: 1, chat_title: '測試群', label: '候選項目一', source: 'Telegram', created_at: '2026-11-15 10:00:00', expired: false }
          ],
          advice: []
        }
      });
      await page.setViewportSize({ width: 390, height: 844 });

      // Direct open with URL selection opens detail with back button directly
      await page.goto('http://telebrain.test/?view=schedule&section=1');
      await page.waitForSelector('#schedule-detail');
      assert.equal(await page.locator('#schedule-detail').isVisible(), true, 'schedule detail shown for url selection');
      assert.equal(await page.locator('#schedule-nav').isVisible(), false, 'schedule list hidden for url selection');
      assert.equal(await page.locator('#schedule-detail .drill-back').getAttribute('aria-label'), '排程');

      // Direct open inbox with URL selection opens detail with back button directly
      await page.goto('http://telebrain.test/?view=inbox&section=candidate-1');
      await page.waitForSelector('#inbox-detail');
      assert.equal(await page.locator('#inbox-detail').isVisible(), true, 'inbox detail shown for url selection');
      assert.equal(await page.locator('#inbox-nav').isVisible(), false, 'inbox list hidden for url selection');
      assert.equal(await page.locator('#inbox-detail .drill-back').getAttribute('aria-label'), '收件匣');

      // Polling does not increase history length
      const historyLenBefore = await page.evaluate(() => history.length);
      await page.evaluate(async () => {
        if (typeof refreshInbox === 'function') await refreshInbox();
        if (typeof refreshSchedules === 'function') await refreshSchedules();
      });
      const historyLenAfter = await page.evaluate(() => history.length);
      assert.equal(historyLenAfter, historyLenBefore, 'polling does not add history entries');

      await context.close();
    });

    await check('drilldown: settings and context drilldown, back, focus, hidden column and resize', async () => {
      const { context, page } = await fixture(browser);
      await page.setViewportSize({ width: 390, height: 844 });

      // 1. Settings drilldown & back
      await page.goto('http://telebrain.test/?view=settings');
      await page.waitForSelector('#view-settings nav.side');

      // No selection: list is shown, detail hidden
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), true);
      assert.equal(await page.locator('#view-settings .main-body').isVisible(), false);

      // Select 'brain' section
      const brainBtn = page.locator('#view-settings nav.side [data-section="brain"]');
      await brainBtn.click();

      // Detail shown with ← 設定, list hidden
      assert.equal(await page.locator('#view-settings .main-body').isVisible(), true);
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), false);
      const settingsBack = page.locator('#view-settings .drill-back');
      await settingsBack.waitFor({ state: 'visible' });
      assert.equal(await settingsBack.getAttribute('aria-label'), '設定');

      // Hidden column not in focus / not reachable
      assert.equal(await brainBtn.isVisible(), false);

      // Click ← 設定
      await settingsBack.click();
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), true);
      assert.equal(await page.locator('#view-settings .main-body').isVisible(), false);
      // Focus restored to brain button
      assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('data-section')), 'brain');

      // 2. Context drilldown & back
      await page.goto('http://telebrain.test/?view=data');
      await page.waitForSelector('#context-nav');

      assert.equal(await page.locator('#context-nav').isVisible(), true);
      assert.equal(await page.locator('#context-detail').isVisible(), false);

      // Select context item
      const item = page.locator('#context-nav .context-item').first();
      const itemKey = await item.getAttribute('data-context');
      await item.click();

      assert.equal(await page.locator('#context-detail').isVisible(), true);
      assert.equal(await page.locator('#context-nav').isVisible(), false);
      const contextBack = page.locator('#context-detail .drill-back');
      await contextBack.waitFor({ state: 'visible' });
      assert.equal(await contextBack.getAttribute('aria-label'), '情境');

      // Click ← 情境
      await contextBack.click();
      assert.equal(await page.locator('#context-nav').isVisible(), true);
      assert.equal(await page.locator('#context-detail').isVisible(), false);
      assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('data-context')), itemKey);

      // 3. Resize from 390 to 1440 keeps current selection
      // Select item again so we are in detail
      await item.click();
      assert.equal(await page.locator('#context-detail').isVisible(), true);

      await page.setViewportSize({ width: 1440, height: 900 });
      await page.waitForTimeout(100);

      // Both list and detail shown
      assert.equal(await page.locator('#context-nav').isVisible(), true);
      assert.equal(await page.locator('#context-detail').isVisible(), true);
      assert.equal(await page.evaluate(() => typeof dataSection !== 'undefined' ? dataSection : null), itemKey);

      await context.close();
    });

    // spectra-scenario: settings-web-ui / Test push asks first
    // spectra-scenario: settings-web-ui / Pick a tool from the server
    // spectra-scenario: settings-web-ui / Template error stays editable
    // spectra-scenario: settings-web-ui / Interval is saved at once
    await check('external sync in the automation tool edits connectors without counting as unsaved settings', async () => {
      const connectors = [];
      const types = [{ id: 1, name: '工作', sort_order: 0, todo_count: 0, connector_id: null }];
      const settings = { ok: true, interval_hours: 3, default_connector_id: null };
      const calls = [];
      const { context, page } = await fixture(browser);
      const record = route => {
        const url = new URL(route.request().url());
        let body = null;
        if (route.request().method() !== 'GET') {
          try { body = route.request().postDataJSON(); } catch (_) {}
        }
        calls.push({ path: url.pathname, method: route.request().method(), body });
        return url;
      };
      await context.route('**/api/todo-connectors**', async route => {
        const url = record(route);
        const method = route.request().method();
        if (url.pathname === '/api/todo-connectors' && method === 'GET') {
          return route.fulfill({ json: { ok: true, connectors } });
        }
        if (url.pathname === '/api/todo-connectors' && method === 'POST') {
          const body = route.request().postDataJSON();
          const text = JSON.stringify(body);
          if (text.includes('{{titel}}')) {
            return route.fulfill({ status: 400, json: { ok: false, error: '未知的佔位符 titel' } });
          }
          const id = connectors.length + 1;
          connectors.push({ id, token_set: false, token_hint: '', ...body });
          return route.fulfill({ status: 201, json: { ok: true, id } });
        }
        const push = url.pathname.match(/^\/api\/todo-connectors\/(\d+)\/test-push$/);
        if (push && method === 'POST') {
          return route.fulfill({ json: { ok: true, external_id: 'ext-9', arguments: {}, result: '{"id":"ext-9"}' } });
        }
        if (url.pathname === '/api/todo-connectors/tools' && method === 'POST') {
          return route.fulfill({ json: { ok: true, tools: [{ name: 'create_task', description: '建立', input_schema: { type: 'object', properties: { name: { type: 'string' } } } }] } });
        }
        const tools = url.pathname.match(/^\/api\/todo-connectors\/(\d+)\/tools$/);
        if (tools && method === 'POST') {
          return route.fulfill({ json: { ok: true, tools: [{ name: 'create_task', description: '建立', input_schema: { type: 'object', properties: { name: { type: 'string' } } } }] } });
        }
        const preview = url.pathname.match(/^\/api\/todo-connectors\/(\d+)\/preview$/);
        if (preview && method === 'POST') {
          return route.fulfill({ json: { ok: true, create_args: { name: '範例待辦' }, update_args: { task_id: null } } });
        }
        const one = url.pathname.match(/^\/api\/todo-connectors\/(\d+)$/);
        if (one && method === 'DELETE') {
          const id = Number(one[1]);
          const index = connectors.findIndex(item => item.id === id);
          if (index >= 0) connectors.splice(index, 1);
          return route.fulfill({ json: { ok: true } });
        }
        if (one && method === 'PATCH') {
          const id = Number(one[1]);
          const body = route.request().postDataJSON();
          const current = connectors.find(item => item.id === id);
          if (current) Object.assign(current, body);
          return route.fulfill({ json: { ok: true } });
        }
        return route.fulfill({ status: 404, json: { ok: false, error: 'not found' } });
      });
      await context.route('**/api/todo-sync/settings', async route => {
        record(route);
        if (route.request().method() === 'PATCH') {
          const body = route.request().postDataJSON();
          if (Object.prototype.hasOwnProperty.call(body, 'interval_hours')) settings.interval_hours = body.interval_hours;
          if (Object.prototype.hasOwnProperty.call(body, 'default_connector_id')) settings.default_connector_id = body.default_connector_id;
        }
        return route.fulfill({ json: settings });
      });
      await context.route('**/api/todo-types**', async route => {
        const url = record(route);
        const method = route.request().method();
        const one = url.pathname.match(/^\/api\/todo-types\/(\d+)$/);
        if (one && method === 'PATCH') {
          const type = types.find(item => item.id === Number(one[1]));
          const body = route.request().postDataJSON();
          if (type && Object.prototype.hasOwnProperty.call(body, 'connector_id')) type.connector_id = body.connector_id;
          return route.fulfill({ json: { ok: true } });
        }
        return route.fulfill({ json: { ok: true, types } });
      });
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.waitForFunction(() => document.getElementById('automation-summary-sync')?.textContent === '未設定');

      await page.locator('#todo-sync-add').click();
      assert.equal(await page.locator('#todo-sync-preset').count(), 0);
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-url').fill('https://example.test/mcp');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-editor-error').waitFor({ state: 'visible' });
      await page.locator('#todo-sync-create-tool').selectOption('create_task');
      await page.locator('#todo-sync-advanced summary').click();
      await page.locator('#todo-sync-create-args').fill('{"name":"{{titel}}"}');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-save').click();
      await page.locator('#todo-sync-create-error').waitFor({ state: 'visible' });
      assert.match(await page.locator('#todo-sync-create-error').textContent(), /titel/);
      assert.match(await page.locator('#todo-sync-create-args').inputValue(), /\{\{titel\}\}/);

      await page.locator('#todo-sync-create-args').fill('{"name":"{{title}}"}');
      await page.locator('#todo-sync-steps button', { hasText: '試推與儲存' }).click();
      await page.locator('#todo-sync-save').click();
      await page.waitForFunction(() => document.getElementById('automation-summary-sync')?.textContent === '運作正常');
      assert.match(await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).innerText(), /尚未套用到任何類型/);

      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).locator('button[aria-label="編輯"]').click();
      await page.locator('#todo-sync-steps button', { hasText: '對應欄位' }).click();
      await page.waitForFunction(() => document.getElementById('todo-sync-tools-ok')?.textContent?.includes('1 個工具'));
      assert.equal(await page.locator('#todo-sync-create-tool').inputValue(), 'create_task');
      assert.equal(await page.locator('.todo-sync-map-select[data-key="name"]').inputValue(), 'title');

      await page.locator('#todo-sync-steps button', { hasText: '試推與儲存' }).click();
      await page.locator('#todo-sync-preview').click();
      await page.locator('#todo-sync-preview-out').waitFor({ state: 'visible' });
      assert.match(await page.locator('#todo-sync-preview-out').textContent(), /範例待辦/);

      const pushesBefore = calls.filter(call => call.path.endsWith('/test-push')).length;
      await page.locator('#todo-sync-push').click();
      await page.locator('#settings-apply-overlay').waitFor({ state: 'visible' });
      assert.match(await page.locator('#settings-apply-description').textContent(), /真的建立/);
      assert.equal(calls.filter(call => call.path.endsWith('/test-push')).length, pushesBefore);
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-push-result')?.textContent?.includes('ext-9'));
      assert.equal(calls.filter(call => call.path.endsWith('/test-push')).length, pushesBefore + 1);

      await page.locator('#todo-sync-interval').fill('5');
      await page.locator('#todo-sync-interval').blur();
      for (let i = 0; i < 20 && settings.interval_hours !== 5; i++) await page.waitForTimeout(25);
      assert.equal(settings.interval_hours, 5);
      assert.equal(await page.locator('#save').isVisible(), false);

      await page.locator('#todo-sync-close').click();
      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).locator('button[aria-label="刪除"]').click();
      await page.locator('#settings-apply-overlay').waitFor({ state: 'visible' });
      assert.match(await page.locator('#settings-apply-description').textContent(), /客戶同步/);
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('automation-summary-sync')?.textContent === '未設定');
      await context.close();
    });

    // spectra-scenario: control-console-shell / Old schedule link
    // spectra-scenario: control-console-shell / Active tool is marked
    await check('automation tool: the old schedule link opens the schedule section', async () => {
      const { context, page } = await fixture(browser, { schedules: [schedule, { ...schedule, id: 2, title: '另一個', paused_at: '2026-11-01 08:00:00' }] });
      await page.goto('http://telebrain.test/?view=schedule');
      await page.locator('#schedule-list-items .schedule-item-btn').first().waitFor();
      assert.deepEqual(await page.locator('nav.tools [data-tool]').allInnerTexts(), ['總覽', '行事曆', '收件匣', '自動化', '情境', '設定']);
      assert.equal(await page.locator('nav.tools [data-tool="schedule"]').getAttribute('aria-current'), 'page');
      assert.equal(await page.locator('#automation-side [data-automation="schedule"]').getAttribute('aria-current'), 'page');
      assert.equal(await page.locator('#schedule-nav').isVisible(), true);
      assert.equal(await page.locator('#automation-followups').isVisible(), false);
      assert.equal(await page.locator('#automation-sync').isVisible(), false);
      assert.equal(await page.locator('#automation-summary-schedule').textContent(), '2');
      assert.deepEqual(await page.locator('#schedule-list-filters button').allInnerTexts(), ['全部 2', '啟用 1', '暫停 1', '失敗 0', '結束 0']);
      await context.close();
    });

    await check('automation tool: followups, sync and heartbeat hide the schedule list and sit next to the side menu', async () => {
      const { context, page, errors } = await fixture(browser);
      for (const [width, height] of [[1440, 900], [1024, 768], [390, 844]]) {
        await page.setViewportSize({ width, height });
        for (const section of ['followups', 'sync', 'heartbeat']) {
          await page.goto(`http://telebrain.test/?view=schedule&section=${section}`);
          await page.locator(`#automation-side [data-automation="${section}"][aria-current="page"]`).waitFor({ state: 'attached' });
          const panel = page.locator(`#automation-${section}`);
          await panel.waitFor();
          assert.equal(await page.locator('#schedule-nav').isVisible(), false, `${section} at ${width}px hides the schedule list`);
          assert.equal(await page.locator('#schedule-detail').isVisible(), false, `${section} at ${width}px hides the schedule detail`);
          assert.equal(await panel.isVisible(), true, `${section} at ${width}px shows its content`);
          if (width >= 800) {
            const side = await page.locator('#automation-side').boundingBox();
            const body = await panel.boundingBox();
            assert(body.x >= side.x + side.width - 1 && body.x - (side.x + side.width) < 40, `${section} at ${width}px starts right after the side menu (gap ${body.x - side.x - side.width})`);
          }
        }
      }      assert.deepEqual(errors, []);
      await context.close();
    });
    // spectra-scenario: control-console-shell / Followups by status
    // spectra-scenario: schedule-console / Hidden on the other sections
    await check('automation tool: followups list by status, read-only', async () => {
      const rows = {
        active: [{ id: 1, title: '整理 CHANGELOG', status: 'active', agent_type: 'codex', next_run: '2026-12-02 14:40', attempt_count: 3, result_summary: null }],
        done: [{ id: 2, title: '查報價單', status: 'done', agent_type: 'claude-code', next_run: '2026-12-01 09:00', attempt_count: 1, result_summary: '報價單已確認' }],
        abandoned: [],
      };
      const asked = [];
      const { context, page } = await fixture(browser);
      await context.route('**/api/followups**', route => {
        const status = new URL(route.request().url()).searchParams.get('status') || 'active';
        asked.push(status);
        return route.fulfill({ json: { ok: true, followups: rows[status] || [] } });
      });
      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForFunction(() => document.getElementById('automation-summary-followups')?.textContent === '1 進行中');
      await page.locator('#automation-side [data-automation="followups"]').click();
      await page.locator('.followup-item').waitFor();
      assert.equal(await page.locator('#automation-followups').isVisible(), true);
      assert.equal(await page.locator('#schedule-nav').isVisible(), false);
      assert.match(page.url(), /view=schedule&section=followups/);
      assert.equal(await page.locator('#schedule-create-container').isVisible(), false);
      const active = await page.locator('.followup-item').innerText();
      assert.match(active, /整理 CHANGELOG/);
      assert.match(active, /codex/);
      assert.doesNotMatch(active, /專案/);
      assert.match(active, /下次確認：2026-12-02 14:40 · 已確認 3 次/);
      assert.match(active, /進行中/);
      assert.equal(await page.locator('.followup-item button, .followup-item a').count(), 0);
      await page.locator('#followup-filters button', { hasText: '已完成' }).click();
      await page.waitForFunction(() => document.querySelector('.followup-item')?.textContent.includes('查報價單'));
      assert.equal(await page.locator('.followup-item').count(), 1);
      const done = await page.locator('.followup-item').innerText();
      assert.match(done, /報價單已確認/);
      assert.doesNotMatch(done, /下次確認/);
      assert.ok(!(await page.locator('#followup-items').innerText()).includes('整理 CHANGELOG'));
      assert.equal(await page.locator('#automation-summary-followups').textContent(), '1 進行中');
      await page.locator('#followup-filters button', { hasText: '已放棄' }).click();
      await page.waitForFunction(() => document.querySelector('#followup-items .schedule-empty-msg')?.textContent.includes('已放棄'));
      assert.deepEqual(asked.filter((status, index) => index === 0 || status !== asked[index - 1]).slice(-3), ['active', 'done', 'abandoned']);
      await context.close();
    });

    // spectra-scenario: control-console-shell / Connector card shows a failure
    await check('automation tool: connector card shows the failure and the todos missing a parameter', async () => {
      const connectors = [
        { id: 1, name: 'Todoist 個人', enabled: true, url: 'https://a.example/mcp', token_set: true, token_hint: 'abcd', create_tool: 'add', create_args: {}, id_path: 'id', status_map: {}, params: [] },
        { id: 2, name: 'Notion 工作待辦', enabled: false, url: 'https://b.example/mcp', token_set: false, token_hint: '', create_tool: 'create', create_args: {}, id_path: 'id', status_map: {},
          params: [{ name: 'project', label: '專案', description: '', required: false, default: null, options_source: { tool: 'list_projects', args: {}, list_path: 'p', value_path: 'id', label_path: 'name' }, options: [{ value: 'a', label: 'A' }, { value: 'b', label: 'B' }], options_fetched_at: '2026-12-02 14:00', options_error: null }] },
      ];
      const types = [{ id: 1, name: '個人', sort_order: 0, todo_count: 0, connector_id: 1 }, { id: 2, name: '工作', sort_order: 1, todo_count: 0, connector_id: 2 }];
      const status = { ok: true, running: false, connectors: [
        { id: 1, name: 'Todoist 個人', started_at: '2026-12-02 14:00', ended_at: '2026-12-02 14:00', successes: 0, failures: 1, last_error: '金鑰無效', pending: 2, missing_todos: 2, missing_params: [{ label: '專案', todos: 2 }] },
        { id: 2, name: 'Notion 工作待辦', started_at: '2026-12-02 14:00', ended_at: '2026-12-02 14:00', successes: 12, failures: 0, last_error: null, pending: 0, missing_todos: 0, missing_params: [] },
      ] };
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-connectors', route => route.fulfill({ json: { ok: true, connectors } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types } }));
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: 1 } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: status }));
      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForFunction(() => document.getElementById('automation-summary-sync')?.textContent === '1 個錯誤');
      assert.equal(await page.locator('#automation-summary-sync').evaluate(node => node.classList.contains('automation-summary-warn')), true);
      await page.locator('#automation-side [data-automation="sync"]').click();
      const failed = page.locator('.todo-sync-connector', { hasText: 'Todoist 個人' });
      await failed.waitFor();
      const failedText = await failed.innerText();
      assert.match(failedText, /上次失敗/);
      assert.match(failedText, /套用的類型\s*個人、（沒有類型的待辦）/);
      assert.match(failedText, /2026-12-02 14:00・成功 0 筆・失敗 1 筆：金鑰無效/);
      assert.match(failedText, /2 筆待辦缺少參數「專案」/);
      const healthy = await page.locator('.todo-sync-connector', { hasText: 'Notion 工作待辦' }).innerText();
      assert.match(healthy, /停用/);
      assert.match(healthy, /套用的類型\s*工作/);
      assert.match(healthy, /成功 12 筆/);
      assert.match(healthy, /專案：2 個（2026-12-02 14:00 更新）/);
      assert.doesNotMatch(healthy, /待處理/);
      assert.equal(await page.locator('#todo-sync-interval').inputValue(), '3');
      assert.equal(await page.locator('#todo-sync-default').inputValue(), '1');
      await context.close();
    });

    // spectra-scenario: control-console-shell / Settings no longer holds external sync
    await check('settings no longer holds external sync', async () => {
      const { context, page } = await fixture(browser);
      await page.goto('http://telebrain.test/?view=settings');
      await page.waitForFunction(() => document.querySelector('#view-settings nav.side [data-section]'));
      assert.equal(await page.locator('#view-settings [data-section="todo-sync"], #view-settings [data-section-panel="todo-sync"]').count(), 0);
      assert.equal(await page.locator('#view-settings #todo-sync-run, #view-settings #todo-sync-add, #view-settings #todo-sync-interval').count(), 0);
      assert.ok(!(await page.locator('#view-settings nav.side').innerText()).includes('外部同步'));
      await page.goto('http://telebrain.test/?view=settings&section=todo-sync');
      assert.equal(await page.evaluate(() => document.querySelector('#view-settings nav.side [data-section].active')?.dataset.section), 'chat');
      await context.close();
    });

    // spectra-scenario: schedule-console / Reload keeps the section
    await check('automation tool: live events update the menu summaries and the open section', async () => {
      const state = {
        schedules: [schedule],
        connectors: [{ id: 1, name: '客戶同步', enabled: true, url: 'https://a.example/mcp', token_set: false, token_hint: '', create_tool: 'add', create_args: {}, id_path: 'id', status_map: {}, params: [] }],
        status: { ok: true, running: false, connectors: [{ id: 1, name: '客戶同步', started_at: '2026-12-02 14:00', ended_at: '2026-12-02 14:00', successes: 3, failures: 0, last_error: null, pending: 0, missing_todos: 0, missing_params: [] }] },
      };
      const { context, page } = await fixture(browser, { schedules: [schedule] });
      await context.route(url => url.pathname === '/api/schedules', route => route.fulfill({ json: { ok: true, schedules: state.schedules } }));
      await context.route('**/api/todo-connectors', route => route.fulfill({ json: { ok: true, connectors: state.connectors } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: state.status }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.waitForFunction(() => document.getElementById('automation-summary-sync')?.textContent === '運作正常');
      assert.equal(await page.locator('#automation-summary-schedule').textContent(), '1');
      state.status = { ...state.status, connectors: [{ ...state.status.connectors[0], successes: 0, failures: 2, last_error: '連線逾時' }] };
      await page.evaluate(() => window.__emitLiveEvent('todo-sync'));
      await page.waitForFunction(() => document.getElementById('automation-summary-sync')?.textContent === '1 個錯誤');
      assert.match(await page.locator('.todo-sync-connector').innerText(), /連線逾時/);
      state.schedules = [schedule, { ...schedule, id: 2, title: '新排程' }];
      await page.evaluate(() => window.__emitLiveEvent('schedules'));
      await page.waitForFunction(() => document.getElementById('automation-summary-schedule')?.textContent === '2');
      assert.equal(await page.locator('#automation-sync').isVisible(), true);
      await page.reload();
      await page.locator('#automation-sync').waitFor({ state: 'visible' });
      assert.match(page.url(), /view=schedule&section=sync/);
      assert.equal(await page.locator('#schedule-nav').isVisible(), false);
      await context.close();
    });

    // spectra-scenario: control-console-shell / Phone opens a section of the Automation tool
    await check('automation tool: on a phone the side menu leads to the followups and back', async () => {
      const { context, page } = await fixture(browser, { schedules: [schedule] });
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto('http://telebrain.test/?view=schedule');
      await page.locator('#automation-side').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#automation-followups').isVisible(), false);
      await page.locator('#automation-side [data-automation="followups"]').click();
      await page.locator('#automation-followups').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#automation-side').isVisible(), false);
      await page.locator('#automation-followups .drill-back').click();
      await page.locator('#automation-side').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#automation-followups').isVisible(), false);
      await context.close();
    });
    await check('new connector reads tools from the form url before it is saved', async () => {
      const connectors = [];
      const calls = [];
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-connectors**', async route => {
        const url = new URL(route.request().url());
        const method = route.request().method();
        let body = null;
        if (method !== 'GET') {
          try { body = route.request().postDataJSON(); } catch (_) {}
        }
        calls.push({ path: url.pathname, method, body });
        if (url.pathname === '/api/todo-connectors/tools' && method === 'POST') {
          return route.fulfill({ json: { ok: true, tools: [{ name: 'create_task', description: '建立', input_schema: { type: 'object', properties: { name: { type: 'string' } } } }] } });
        }
        if (url.pathname === '/api/todo-connectors' && method === 'GET') {
          return route.fulfill({ json: { ok: true, connectors } });
        }
        if (url.pathname === '/api/todo-connectors' && method === 'POST') {
          const id = connectors.length + 1;
          connectors.push({ id, token_set: false, token_hint: '', ...body });
          return route.fulfill({ status: 201, json: { ok: true, id } });
        }
        return route.fulfill({ status: 404, json: { ok: false, error: 'not found' } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-url').fill('https://example.test/mcp');
      await page.locator('#todo-sync-next').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-tools-ok')?.textContent?.includes('1 個工具'));
      await page.locator('#todo-sync-create-tool').selectOption('create_task');
      assert.equal(await page.locator('#todo-sync-create-tool').inputValue(), 'create_task');
      const toolCall = calls.find(call => call.path === '/api/todo-connectors/tools');
      assert.ok(toolCall, 'tool list request was sent');
      assert.equal(toolCall.body.url, 'https://example.test/mcp');
      assert.equal(toolCall.body.id, undefined);
      assert.equal(toolCall.body.token, undefined);
      await page.locator('.todo-sync-map-select[data-key="name"]').selectOption('title');
      assert.match(await page.locator('#todo-sync-create-args').inputValue(), /\{\{title\}\}/);
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-save').click();
      await page.waitForFunction(() => document.getElementById('automation-summary-sync')?.textContent === '運作正常');
      const saveCall = calls.find(call => call.path === '/api/todo-connectors' && call.method === 'POST');
      assert.ok(saveCall, 'connector was saved');
      assert.equal(saveCall.body.create_tool, 'create_task');
      assert.ok(calls.findIndex(call => call.path === '/api/todo-connectors/tools') < calls.findIndex(call => call.path === '/api/todo-connectors' && call.method === 'POST'));
      await context.close();
    });

    // spectra-scenario: todo-sync-connectors / Empty URL in the dialog
    // spectra-scenario: todo-sync-connectors / Cleared URL when editing
    await check('empty connector url prompts to fill the MCP address and sends no request', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-connectors**', async route => {
        const url = new URL(route.request().url());
        calls.push({ path: url.pathname, method: route.request().method() });
        if (url.pathname === '/api/todo-connectors' && route.request().method() === 'GET') {
          return route.fulfill({ json: { ok: true, connectors: [{ id: 1, name: '客戶同步', enabled: true, url: 'https://example.test/mcp', token_set: false, token_hint: '', create_tool: 'create_task', create_args: { name: '{{title}}' }, id_path: 'id', params: [] }] } });
        }
        return route.fulfill({ status: 500, json: { ok: false, error: 'should not be called' } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-url-error').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-sync-url-error').textContent(), '必填');
      assert.equal(calls.filter(call => call.path !== '/api/todo-connectors').length, 0);
      await page.locator('#todo-sync-close').click();
      await page.locator('#confirm-settings-apply').click();

      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).locator('button[aria-label="編輯"]').click();
      await page.locator('#todo-sync-url').fill('');
      await page.locator('#todo-sync-steps button', { hasText: '對應欄位' }).click();
      await page.locator('#todo-sync-editor-error').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-sync-editor-error').textContent(), '請先填寫 MCP 網址');
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/tools').length, 0);
      await context.close();
    });

    const suggestionTools = [
      { name: 'create_task', description: '建立工作', input_schema: { type: 'object', required: ['name'], properties: { name: { type: 'string' }, project_id: { type: 'string' } } } },
      { name: 'update_task', description: '更新工作', input_schema: { type: 'object', properties: { task_id: { type: 'string' } } } },
      { name: 'list_projects', description: '列出專案', input_schema: { type: 'object', properties: {} } }
    ];
    const suggestionBody = {
      ok: true,
      create_tool: 'create_task',
      create_args: { name: '{{title}}', project_id: '{{param.project_id}}' },
      update_tool: 'update_task',
      update_args: { task_id: '{{external_id}}' },
      id_path: 'id',
      status_map: { open: '未開始', doing: '進行中', done: '已完成', cancelled: null },
      params: [{ name: 'project_id', label: '專案', description: '', required: true, default: null, options_source: { tool: 'list_projects', args: {}, list_path: 'projects', value_path: 'id', label_path: 'name' } }],
      notes: '請確認專案',
      instruction: '建立待辦時，請依下列規則填 params：\n「專案」（project_id）只能從 mytodo_type_list 回傳的這個類型的 project_id 選項中挑一個，填選項的 value（不是 label）；不要用其他工具或 MCP 伺服器自己查詢選項。\n使用者沒提到、也判斷不出來時，先問使用者並列出幾個選項；仍沒有答案才用預設值。'
    };

    const previewProjects = [{ value: 'p-1', label: '工作' }, { value: 'p-2', label: '個人' }, { value: 'p-3', label: '學習' }];

    async function routeTodoSyncSuggest(context, calls, fulfillSuggest, types) {
      await context.route('**/api/todo-connectors**', async route => {
        const url = new URL(route.request().url());
        const method = route.request().method();
        let body = null;
        if (method !== 'GET') {
          try { body = route.request().postDataJSON(); } catch (_) {}
        }
        calls.push({ path: url.pathname, method, body });
        if (url.pathname === '/api/todo-connectors' && method === 'GET') {
          return route.fulfill({ json: { ok: true, connectors: [] } });
        }
        if (url.pathname === '/api/todo-connectors/tools' && method === 'POST') {
          return route.fulfill({ json: { ok: true, tools: suggestionTools } });
        }
        if (url.pathname === '/api/todo-connectors/suggest' && method === 'POST') {
          return fulfillSuggest(route, body);
        }
        if (url.pathname === '/api/todo-connectors' && method === 'POST') {
          return route.fulfill({ status: 201, json: { ok: true, id: 5 } });
        }
        if (url.pathname === '/api/todo-connectors/options-preview' && method === 'POST') {
          return route.fulfill({ json: { ok: true, options: previewProjects, options_error: null } });
        }
        if (url.pathname === '/api/todo-connectors/5/test-push' && method === 'POST') {
          return route.fulfill({ json: { ok: true, external_id: 'ext-5' } });
        }
        if (url.pathname === '/api/todo-connectors/5' && method === 'PATCH') {
          return route.fulfill({ json: { ok: true } });
        }
        return route.fulfill({ status: 500, json: { ok: false, error: 'should not be called' } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: types || [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
    }

    // spectra-scenario: settings-web-ui / Fill without saving
    // spectra-scenario: todo-connector-params / AI fills the mapping
    await check('ai fill writes the suggestion into the connector form without saving', async () => {
      const calls = [];
      let releaseSuggest;
      const gate = new Promise(resolve => { releaseSuggest = resolve; });
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, async route => {
        await gate;
        return route.fulfill({ json: suggestionBody });
      });
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-token').fill('secret-abcd');
      const button = page.locator('#todo-sync-next');
      assert.equal(await button.textContent(), '連線並自動設定');
      await button.click();
      await page.waitForFunction(() => document.getElementById('todo-sync-next')?.textContent === 'AI 分析中…');
      assert.equal(await button.isDisabled(), true);
      releaseSuggest();
      await page.waitForFunction(() => document.getElementById('todo-sync-create-tool')?.value === 'create_task');
      assert.equal(await page.locator('#todo-sync-tools-ok').textContent(), '已連上，找到 3 個工具。');
      assert.match(await page.locator('#todo-sync-create-args').inputValue(), /\{\{title\}\}/);
      assert.match(await page.locator('#todo-sync-update-args').inputValue(), /\{\{external_id\}\}/);
      assert.equal(await page.locator('#todo-sync-update-tool').inputValue(), 'update_task');
      assert.equal(await page.locator('#todo-sync-id-path').inputValue(), 'id');
      assert.equal(await page.locator('#todo-sync-status-open').inputValue(), '未開始');
      assert.equal(await page.locator('#todo-sync-status-cancelled').inputValue(), '');
      assert.equal(await page.locator('.todo-sync-param-name').inputValue(), 'project_id');
      assert.equal(await page.locator('.todo-sync-map-select[data-key="name"]').inputValue(), 'title');
      assert.equal(await page.locator('.todo-sync-map-select[data-key="project_id"]').inputValue(), 'param');
      await page.waitForFunction(() => document.querySelector('.todo-sync-param-default')?.tagName === 'SELECT');
      assert.match(await page.locator('.todo-sync-param-options').textContent(), /選項來源：list_projects.*已抓到 3 個（工作、個人、學習）/);
      assert.equal(await page.locator('#todo-sync-param-hint').textContent(), '有 1 個必填參數沒有預設值，請填預設值或在類型說明中告訴助理怎麼處理');
      assert.equal(await page.locator('#todo-sync-suggest-notes').textContent(), '請確認專案');
      assert.equal(await page.locator('#todo-sync-suggest-hint').textContent(), '儲存前請先用「試推一筆」確認外部編號路徑');
      assert.equal(await button.textContent(), '下一步');
      assert.equal(await button.isDisabled(), false);
      const suggestCall = calls.find(call => call.path === '/api/todo-connectors/suggest');
      assert.ok(suggestCall, 'suggest request was sent');
      assert.equal(suggestCall.body.url, 'https://mcp.example/notion');
      assert.equal(suggestCall.body.token, 'secret-abcd');
      assert.equal(suggestCall.body.id, undefined);
      assert.equal(calls.some(call => call.path === '/api/todo-connectors' && (call.method === 'POST' || call.method === 'PATCH')), false);
      assert.equal(await page.locator('#save').isVisible(), false);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Ask before overwriting
    await check('ai fill asks before overwriting filled connector fields', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: suggestionBody }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-id-path')?.value === 'id');
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/suggest').length, 1);
      await page.locator('#todo-sync-steps button', { hasText: '連線' }).click();
      assert.equal(await page.locator('#todo-sync-suggest').textContent(), '讓 AI 重新設定');
      await page.locator('#todo-sync-suggest').click();
      await page.locator('#settings-apply-overlay').waitFor({ state: 'visible' });
      assert.match(await page.locator('#settings-apply-description').textContent(), /覆蓋/);
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/suggest').length, 1);
      await page.locator('#cancel-settings-apply').click();
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/suggest').length, 1);
      assert.equal(await page.locator('#todo-sync-create-tool').inputValue(), 'create_task');
      await page.locator('#todo-sync-suggest').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.querySelector('[data-todo-sync-step="2"]') && !document.querySelector('[data-todo-sync-step="2"]').hidden);
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/suggest').length, 2);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Error keeps the form
    // spectra-scenario: todo-connector-params / Suggestion fails
    await check('ai fill error starts the mapping empty and keeps the connector form values', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({
        status: 502,
        json: { ok: false, error: '分析失敗' }
      }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-editor-error').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-sync-editor-error').textContent(), '分析失敗');
      assert.equal(await page.locator('[data-todo-sync-step="2"]').isVisible(), true);
      assert.equal(await page.locator('#todo-sync-tools-ok').textContent(), '已連上，找到 3 個工具。');
      assert.deepEqual(await page.locator('#todo-sync-create-tool option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'create_task', 'update_task', 'list_projects']);
      assert.equal(await page.locator('#todo-sync-create-tool').inputValue(), '');
      assert.equal(await page.locator('#todo-sync-map select').count(), 0);
      assert.equal(await page.locator('.todo-sync-param-row').count(), 0);

      await page.locator('#todo-sync-create-tool').selectOption('create_task');
      assert.equal(await page.locator('#todo-sync-map select').count(), 2);
      await page.locator('.todo-sync-map-select[data-key="name"]').selectOption('title');
      await page.locator('#todo-sync-status-open').fill('保持');
      await page.locator('#todo-sync-steps button', { hasText: '連線' }).click();
      await page.locator('#todo-sync-suggest').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-editor-error')?.textContent === '分析失敗' && document.getElementById('todo-sync-suggest')?.textContent === '讓 AI 重新設定');
      assert.equal(await page.locator('#todo-sync-create-tool').inputValue(), 'create_task');
      assert.equal(await page.locator('#todo-sync-status-open').inputValue(), '保持');
      assert.equal(await page.locator('#todo-sync-id-path').inputValue(), '');
      assert.match(await page.locator('#todo-sync-create-args').inputValue(), /\{\{title\}\}/);
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/suggest').length, 2);
      assert.equal(calls.some(call => call.path === '/api/todo-connectors' && (call.method === 'POST' || call.method === 'PATCH')), false);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Name and URL are required
    await check('ai fill with an empty url prompts and sends no request', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: suggestionBody }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-url-error').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-sync-url-error').textContent(), '必填');
      assert.equal(calls.filter(call => call.path !== '/api/todo-connectors').length, 0);
      await context.close();
    });
    // spectra-scenario: settings-web-ui / Manual sync
    // spectra-scenario: settings-web-ui / Failure is visible
    await check('external sync shows last run failure and immediate sync', async () => {
      const connectors = [{ id: 1, name: '客戶同步', enabled: true, url: 'https://example.test/mcp', token_set: false, token_hint: '' }];
      let running = false;
      let runPosts = 0;
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-connectors**', route => route.fulfill({
        json: { ok: true, connectors }
      }));
      await context.route('**/api/todo-sync/settings', route => route.fulfill({
        json: { ok: true, interval_hours: 3, default_connector_id: null }
      }));
      await context.route('**/api/todo-types**', route => route.fulfill({
        json: { ok: true, types: [] }
      }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({
        json: {
          ok: true,
          running,
          connectors: [{
            id: 1,
            name: '客戶同步',
            started_at: '2026-11-17 23:20',
            ended_at: '2026-11-17 23:20',
            successes: 2,
            failures: 1,
            last_error: 'project_id 無效',
            pending: 1
          }]
        }
      }));
      await context.route('**/api/todo-sync/run', route => {
        runPosts += 1;
        if (runPosts === 1) {
          return route.fulfill({ status: 409, json: { ok: false, error: '正在同步' } });
        }
        running = true;
        return route.fulfill({ status: 202, json: { ok: true } });
      });
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).waitFor();
      const row = page.locator('.todo-sync-connector', { hasText: '客戶同步' });
      const rowText = await row.innerText();
      assert.match(rowText, /失敗 1/);
      assert.match(rowText, /project_id 無效/);
      assert.match(rowText, /2026-11-17 23:20/);
      assert.match(rowText, /1 筆待重試/);

      await page.locator('#todo-sync-run').click();
      await page.locator('#todo-sync-run-error').waitFor({ state: 'visible' });
      assert.match(await page.locator('#todo-sync-run-error').innerText(), /正在同步，請稍候/);
      assert.equal(runPosts, 1);

      await page.locator('#todo-sync-run').click();
      await page.locator('#todo-sync-run-state').waitFor();
      assert.match(await page.locator('#todo-sync-run-state').innerText(), /同步中…/);
      assert.equal(runPosts, 2);
      running = false;
      await page.waitForFunction(() => !document.getElementById('todo-sync-run-state')?.textContent?.includes('同步中'));
      await context.close();
    });

    await check('page states: slow load shows indicator after 300ms and hides on finish', async () => {
      const { context, page } = await fixture(browser, {
        readDelay: { '/api/schedules': 800 },
        schedules: true,
      });
      await page.goto('http://telebrain.test/?view=overview');
      await page.waitForSelector('#view-overview');

      // Click schedule tool
      await page.locator('nav.tools [data-tool="schedule"]').click();

      // At 100ms, indicator should not be visible yet
      await page.waitForTimeout(100);
      assert.equal(await page.locator('#view-schedule .tool-loading').count(), 0, 'loading not shown at 100ms');

      // After 300ms, indicator is visible with progress and 載入中…
      await page.waitForSelector('#view-schedule .tool-loading', { timeout: 1000 });
      assert.equal(await page.locator('#view-schedule progress[aria-label="載入中"]').isVisible(), true, 'progress visible');
      assert.match(await page.locator('#view-schedule .tool-loading').innerText(), /載入中…/);

      // When load finishes, indicator disappears and list is shown
      await page.waitForSelector('#schedule-list-items button.schedule-item', { timeout: 3000 });
      assert.equal(await page.locator('#view-schedule .tool-loading').count(), 0, 'loading disappeared after finish');

      await context.close();
    });

    await check('page states: fast load within 300ms shows no indicator', async () => {
      const { context, page } = await fixture(browser, {
        readDelay: { '/api/schedules': 100 },
        schedules: true,
      });
      await page.goto('http://telebrain.test/?view=overview');
      await page.waitForSelector('#view-overview');

      // Click schedule tool
      await page.locator('nav.tools [data-tool="schedule"]').click();
      await page.waitForSelector('#schedule-list-items button.schedule-item', { timeout: 3000 });

      // Indicator should never have appeared
      assert.equal(await page.locator('#view-schedule .tool-loading').count(), 0, 'indicator never shown for fast load');

      await context.close();
    });

    await check('page states: indicator does not spin quickly under prefers-reduced-motion', async () => {
      const { context, page } = await fixture(browser, {
        schedules: true,
        reducedMotion: 'reduce',
      });
      let releaseSchedules;
      const schedulesPending = new Promise(resolve => { releaseSchedules = resolve; });
      await context.route(url => url.pathname === '/api/schedules' && url.searchParams.get('status') === 'all', async route => {
        await schedulesPending;
        return route.fulfill({ json: { ok: true, schedules: [schedule] } });
      });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#view-overview').waitFor({ state: 'visible' });
      await page.locator('nav.tools [data-tool="schedule"]').click();
      const progress = page.locator('#view-schedule .tool-loading progress');
      await progress.waitFor({ state: 'visible' });
      const anim = await progress.evaluate(e => getComputedStyle(e).animationName);
      assert(anim === 'none' || anim === '', `animation name should be none under reduced motion, got ${anim}`);
      releaseSchedules();
      await page.locator('#schedule-list-items button.schedule-item').waitFor({ state: 'visible' });
      await context.close();
    });

    await check('page states: schedule retry after failure', async () => {
      let failedOnce = true;
      const { context, page } = await fixture(browser, { schedules: true });
      await context.route('**/api/schedules?status=all', async route => {
        if (failedOnce) {
          failedOnce = false;
          return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '伺服器忙碌' }) });
        }
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: [schedule] }) });
      });

      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('nav.tools [data-tool="schedule"]').click();

      const alert = page.locator('#view-schedule .tool-error-block[role="alert"]');
      await alert.waitFor();
      assert.match(await alert.innerText(), /無法載入自動化：/);
      const retryBtn = alert.getByRole('button', { name: '重試', exact: true });
      assert.equal(await retryBtn.count(), 1, 'retry button exists');

      await retryBtn.click();
      await page.waitForSelector('#schedule-list-items button.schedule-item');
      assert.equal(await page.locator('#view-schedule .tool-error-block').count(), 0, 'error block removed after retry');

      await context.close();
    });

    await check('page states: overview retry after failure', async () => {
      let failedOnce = true;
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', async route => {
        if (failedOnce) {
          failedOnce = false;
          return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '資料庫鎖定' }) });
        }
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: [{ id: 1, content: '待辦項目', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' }] }) });
      });

      await page.goto('http://telebrain.test/?view=schedule');
      await page.locator('nav.tools [data-tool="overview"]').click();

      const alert = page.locator('#view-overview .tool-error-block[role="alert"]');
      await alert.waitFor();
      assert.match(await alert.innerText(), /無法載入總覽：/);
      const retryBtn = alert.getByRole('button', { name: '重試', exact: true });
      await retryBtn.click();

      await page.waitForSelector('#overview-col-day .todo-row');
      assert.equal(await page.locator('#view-overview .tool-error-block').count(), 0);

      await context.close();
    });

    await check('page states: inbox retry after failure', async () => {
      const { context, page } = await fixture(browser);
      await page.goto('http://telebrain.test/?view=overview');
      await page.waitForSelector('#view-overview');

      let failedOnce = true;
      await context.route('**/api/inbox', async route => {
        if (failedOnce) {
          failedOnce = false;
          return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '連線逾時' }) });
        }
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, enabled: true, pending_count: 1, candidates: [{ id: 1, title: '候選' }], advice: [] }) });
      });

      await page.locator('nav.tools [data-tool="inbox"]').click();

      const alert = page.locator('#view-inbox .tool-error-block[role="alert"]');
      await alert.waitFor();
      assert.match(await alert.innerText(), /無法載入收件匣：/);
      const retryBtn = alert.getByRole('button', { name: '重試', exact: true });
      await retryBtn.click();

      await page.waitForSelector('#inbox-list-items button.inbox-item');
      assert.equal(await page.locator('#view-inbox .tool-error-block').count(), 0);

      await context.close();
    });

    await check('page states: settings retry after failure', async () => {
      let failedOnce = true;
      const { context, page } = await fixture(browser);
      await context.route('**/settings/api/config', async route => {
        if (failedOnce) {
          failedOnce = false;
          return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ ok: false, error: '設定讀取失敗' }) });
        }
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, config, source: 'store', defaults: { brain_briefing: '預設工作指示' } }) });
      });

      await page.goto('http://telebrain.test/?view=settings');
      const alert = page.locator('#view-settings .tool-error-block[role="alert"]');
      await alert.waitFor();
      assert.match(await alert.innerText(), /無法載入設定：/);
      const retryBtn = alert.getByRole('button', { name: '重試', exact: true });
      await retryBtn.click();

      await page.locator('#view-settings .tool-error-block').waitFor({ state: 'detached' });
      assert.equal(await page.locator('#view-settings .tool-error-block').count(), 0);

      await context.close();
    });

    await check('page states: one failure only shows no banner', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForSelector('#schedule-list-items button.schedule-item');

      // 1 single failure
      await context.route('**/api/status', route => route.abort());
      await page.evaluate(() => refreshStatus());

      assert.equal(await page.locator('#shell-runtime').innerText(), '無法連線');
      assert.equal(await page.locator('#service-unreachable-banner').isVisible(), false, 'banner not shown on single failure');

      // Next poll succeeds
      await context.unroute('**/api/status');
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#shell-runtime').innerText(), '運行中');
      assert.equal(await page.locator('#service-unreachable-banner').isVisible(), false, 'banner still hidden on success');

      await context.close();
    });

    await check('page states: service stops and recovers', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.goto('http://telebrain.test/?view=schedule');
      await page.waitForSelector('#schedule-list-items button.schedule-item');
      await page.waitForFunction(() => document.getElementById('shell-runtime')?.textContent === '運行中');

      // 1st failure: banner not shown
      await context.route('**/api/status', route => route.abort());
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#service-unreachable-banner').isVisible(), false);

      // 2nd consecutive failure: banner shown
      await page.evaluate(() => refreshStatus());
      const banner = page.locator('#service-unreachable-banner');
      await banner.waitFor();
      assert.equal(await banner.isVisible(), true, 'banner shown after 2nd failure');
      assert.match(await banner.innerText(), /無法連線到 telebrain，正在自動重試…/);
      assert.equal(await banner.locator('#service-retry-btn').count(), 1);
      assert((await page.locator('#service-unreachable-time').textContent()).length > 0, 'shows last success time');

      // Recovery: next status poll succeeds (or click 立即重試)
      await context.unroute('**/api/status');
      let scheduleReloaded = false;
      await context.route('**/api/schedules?status=all', async route => {
        scheduleReloaded = true;
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, schedules: [schedule] }) });
      });

      // Click 立即重試
      await page.locator('#service-retry-btn').click();

      // Banner disappears
      await banner.waitFor({ state: 'hidden' });
      assert.equal(await banner.isVisible(), false);

      // role="status" announces 已重新連線
      const announce = page.locator('#service-reconnected-announce');
      await page.waitForFunction(() => document.getElementById('service-reconnected-announce')?.textContent === '已重新連線');
      assert.equal(await announce.innerText(), '已重新連線');

      // Active tool reloads
      assert.equal(scheduleReloaded, true, 'active tool reloaded');

      await context.close();
    });

    await check('calendar type filter: toggles hide type from grid, detail, undated and further items count, schedules and overview unaffected', async () => {
      const types = [
        { id: 1, name: '工作' },
        { id: 2, name: '生活' },
      ];
      const items = [
        { kind: 'todo', id: 101, title: '工作待辦一', status: 'open', date: '2026-11-20', type: { id: 1, name: '工作' } },
        { kind: 'todo', id: 102, title: '生活待辦一', status: 'open', date: '2026-11-20', type: { id: 2, name: '生活' } },
        { kind: 'todo', id: 103, title: '生活待辦二', status: 'open', date: '2026-11-20', type: { id: 2, name: '生活' } },
        { kind: 'todo', id: 104, title: '生活待辦三', status: 'open', date: '2026-11-20', type: { id: 2, name: '生活' } },
        { kind: 'schedule', id: 99, title: '排程項目', date: '2026-11-20', time: '10:00' },
      ];
      const todos = [
        { id: 101, title: '工作待辦一', status: 'open', due_at: '2026-11-20', due_date: '2026-11-20', type: { id: 1, name: '工作' } },
        { id: 102, title: '生活待辦一', status: 'open', due_at: '2026-11-20', due_date: '2026-11-20', type: { id: 2, name: '生活' } },
        { id: 103, title: '生活待辦二', status: 'open', due_at: '2026-11-20', due_date: '2026-11-20', type: { id: 2, name: '生活' } },
        { id: 104, title: '生活待辦三', status: 'open', due_at: '2026-11-20', due_date: '2026-11-20', type: { id: 2, name: '生活' } },
        { id: 201, title: '未排工作', status: 'open', due_at: null, due_date: null, type: { id: 1, name: '工作' } },
        { id: 202, title: '未排生活', status: 'open', due_at: null, due_date: null, type: { id: 2, name: '生活' } },
        { id: 203, title: '未排無類型', status: 'open', due_at: null, due_date: null, type: null },
      ];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types } }));
      await context.route('**/api/todos**', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items, skipped_schedules: 0 } }));

      // Clear localStorage before test
      await page.goto('http://telebrain.test/?view=calendar');
      await page.evaluate(() => localStorage.removeItem('telebrain_calendar_hidden_types'));
      await page.goto('http://telebrain.test/?view=calendar');
      await page.waitForSelector('#calendar-type-filters');

      // Toggles check
      const toggles = page.locator('#calendar-type-filters button');
      assert.equal(await toggles.count(), 3, 'shows 3 toggles: 工作, 生活, 無類型');
      assert.equal(await toggles.nth(0).textContent(), '工作');
      assert.equal(await toggles.nth(1).textContent(), '生活');
      assert.equal(await toggles.nth(2).textContent(), '無類型');
      assert.equal(await toggles.nth(0).getAttribute('aria-pressed'), 'true');
      assert.equal(await toggles.nth(1).getAttribute('aria-pressed'), 'true');
      assert.equal(await toggles.nth(2).getAttribute('aria-pressed'), 'true');

      // Click 11/20 to select it
      const cell20 = page.locator('#calendar-grid .cal-cell[aria-label="2026-11-20"]');
      await cell20.click();
      await page.waitForFunction(() => document.getElementById('calendar-day-heading')?.textContent?.includes('2026-11-20'));

      // Both 工作 and 生活 in cell and detail
      assert.equal(await cell20.locator('.cal-bar').count(), 3);
      assert.match(await page.locator('#calendar-day-detail').innerText(), /工作待辦一/);
      assert.match(await page.locator('#calendar-day-detail').innerText(), /生活待辦一/);

      // Hide 工作
      await toggles.nth(0).click();
      assert.equal(await toggles.nth(0).getAttribute('aria-pressed'), 'false');

      // In 11/20 cell and detail: 工作 is hidden, only 生活 and schedule remain
      assert.doesNotMatch(await page.locator('#calendar-day-detail').innerText(), /工作待辦一/);
      assert.match(await page.locator('#calendar-day-detail').innerText(), /生活待辦一/);
      assert.match(await page.locator('#calendar-day-detail').innerText(), /排程項目/);

      // Undated list: 工作 is hidden
      assert.doesNotMatch(await page.locator('#calendar-undated').textContent(), /未排工作/);
      assert.match(await page.locator('#calendar-undated').textContent(), /未排生活/);
      assert.match(await page.locator('#calendar-undated').textContent(), /未排無類型/);
      assert.equal(await page.locator('#calendar-undated-count').textContent(), '2');

      // Overview tool unaffected
      await page.locator('[data-tool="overview"]').click();
      await page.waitForSelector('#view-overview', { state: 'visible' });
      await page.locator('#overview-day-list .todo-row').filter({ hasText: '工作待辦一' }).waitFor({ state: 'visible' });
      assert.match(await page.locator('#overview-day-list').innerText(), /工作待辦一/);

      await context.close();
    });

    await check('calendar type filter: schedules stay visible and everything hidden shows banner with show-all button', async () => {
      const types = [{ id: 1, name: '工作' }];
      const items = [
        { kind: 'todo', id: 101, title: '工作待辦一', status: 'open', date: '2026-11-20', type: { id: 1, name: '工作' } },
        { kind: 'schedule', id: 99, title: '持續存在的排程', date: '2026-11-20', time: '10:00' },
      ];
      const todos = [
        { id: 101, title: '工作待辦一', status: 'open', due_at: '2026-11-20', due_date: '2026-11-20', type: { id: 1, name: '工作' } },
      ];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types } }));
      await context.route('**/api/todos**', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items, skipped_schedules: 0 } }));

      await page.goto('http://telebrain.test/?view=calendar');
      await page.evaluate(() => localStorage.removeItem('telebrain_calendar_hidden_types'));
      await page.goto('http://telebrain.test/?view=calendar');

      const cell20 = page.locator('#calendar-grid .cal-cell[aria-label="2026-11-20"]');
      await cell20.click();

      // Only 1 type, no untyped todos
      const toggle = page.locator('#calendar-type-filters button');
      assert.equal(await toggle.count(), 1);
      assert.equal(await toggle.textContent(), '工作');

      // Turn 工作 off -> every toggle is now off
      await toggle.click();
      assert.equal(await toggle.getAttribute('aria-pressed'), 'false');

      // Schedule is still shown in grid and detail
      assert.match(await page.locator('#calendar-day-detail').innerText(), /持續存在的排程/);
      assert.equal(await cell20.locator('.cal-bar.schedule').count(), 1);

      // Grid area shows banner: 已隱藏所有類型 with 全部顯示
      const banner = page.locator('#calendar-all-types-hidden');
      await banner.waitFor({ state: 'visible' });
      assert.match(await banner.innerText(), /已隱藏所有類型/);
      const showAllBtn = banner.locator('#calendar-show-all-types');
      assert.equal(await showAllBtn.textContent(), '全部顯示');

      // Click 全部顯示 -> restores 工作
      await showAllBtn.click();
      assert.equal(await toggle.getAttribute('aria-pressed'), 'true');
      await banner.waitFor({ state: 'hidden' });
      assert.match(await page.locator('#calendar-day-detail').innerText(), /工作待辦一/);

      await context.close();
    });

    await check('calendar type filter: remembered after reload, untyped toggle appears only when needed, deleted types ignored', async () => {
      const types = [
        { id: 1, name: '工作' },
        { id: 2, name: '生活' },
      ];
      const items = [
        { kind: 'todo', id: 101, title: '工作待辦一', status: 'open', date: '2026-11-20', type: { id: 1, name: '工作' } },
        { kind: 'todo', id: 102, title: '生活待辦一', status: 'open', date: '2026-11-20', type: { id: 2, name: '生活' } },
      ];
      const todos = [
        { id: 101, title: '工作待辦一', status: 'open', due_at: '2026-11-20', due_date: '2026-11-20', type: { id: 1, name: '工作' } },
        { id: 102, title: '生活待辦一', status: 'open', due_at: '2026-11-20', due_date: '2026-11-20', type: { id: 2, name: '生活' } },
      ];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types } }));
      await context.route('**/api/todos**', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items, skipped_schedules: 0 } }));

      // Set localStorage with deleted type id 999 and 生活 (2)
      await page.goto('http://telebrain.test/?view=calendar');
      await page.evaluate(() => localStorage.setItem('telebrain_calendar_hidden_types', JSON.stringify(['2', '999'])));
      await page.goto('http://telebrain.test/?view=calendar');
      await page.locator('#calendar-type-filters button').first().waitFor();

      // Since all loaded todos have types, no 無類型 toggle
      const toggles = page.locator('#calendar-type-filters button');
      assert.equal(await toggles.count(), 2, 'only 工作 and 生活, no 無類型');
      assert.equal(await toggles.nth(0).getAttribute('aria-pressed'), 'true', '工作 is shown');
      assert.equal(await toggles.nth(1).getAttribute('aria-pressed'), 'false', '生活 is hidden from stored state');

      // 生活 todo hidden after reload
      const cell20 = page.locator('#calendar-grid .cal-cell[aria-label="2026-11-20"]');
      await cell20.click();
      assert.match(await page.locator('#calendar-day-detail').innerText(), /工作待辦一/);
      assert.doesNotMatch(await page.locator('#calendar-day-detail').innerText(), /生活待辦一/);

      // When no types exist and no untyped todos exist
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todos**', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos: [] } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items: [] } }));
      await page.goto('http://telebrain.test/?view=calendar');
      await page.waitForFunction(() => document.querySelectorAll('#calendar-grid .cal-cell').length === 35);
      assert.equal(await page.locator('#calendar-type-filters button').count(), 0, 'no toggle shown when no types and no todos');

      await context.close();
    });

    await check('connector editor saves extra parameter rows', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-connectors**', async route => {
        const url = new URL(route.request().url());
        const method = route.request().method();
        let body = null;
        if (method !== 'GET') {
          try { body = route.request().postDataJSON(); } catch (_) {}
        }
        calls.push({ path: url.pathname, method, body });
        if (url.pathname === '/api/todo-connectors' && method === 'GET') {
          return route.fulfill({ json: { ok: true, connectors: [] } });
        }
        if (url.pathname === '/api/todo-connectors' && method === 'POST') {
          return route.fulfill({ status: 201, json: { ok: true, id: 4 } });
        }
        if (url.pathname === '/api/todo-connectors/tools' && method === 'POST') {
          return route.fulfill({ json: { ok: true, tools: [{ name: 'create_task', description: '建立', input_schema: { type: 'object', properties: { name: { type: 'string' } } } }] } });
        }
        if (url.pathname === '/api/todo-connectors/suggest') {
          return route.fulfill({ status: 502, json: { ok: false, error: '分析失敗' } });
        }
        return route.fulfill({ json: { ok: true } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-editor-error').waitFor({ state: 'visible' });
      await page.locator('#todo-sync-create-tool').selectOption('create_task');
      await page.locator('.todo-sync-map-select[data-key="name"]').selectOption('title');
      await page.locator('#todo-sync-advanced summary').click();
      await page.locator('#todo-sync-id-path').fill('id');
      assert.equal(await page.locator('#todo-sync-params h3').textContent(), '額外參數');
      await page.locator('#todo-sync-param-add').click();
      const row = page.locator('.todo-sync-param-row');
      await row.locator('.todo-sync-param-name').fill('project');
      await row.locator('.todo-sync-param-label').fill('專案');
      await row.locator('.todo-sync-param-description').fill('Notion 專案');
      await row.locator('.todo-sync-param-required').check();
      await row.locator('.todo-sync-param-default').fill('MIR');
      await page.locator('#todo-sync-next').click();
      assert.match(await page.locator('#todo-sync-warnings').innerText(), /「專案」設為每筆待辦自行填寫，沒填時會用預設值「MIR」/);
      const saved = page.waitForResponse(res => res.url().includes('/api/todo-connectors') && res.request().method() === 'POST');
      await page.locator('#todo-sync-save').click();
      await saved;
      const save = calls.find(call => call.path === '/api/todo-connectors' && call.method === 'POST');
      assert.ok(save, 'connector save was sent');
      assert.deepEqual(save.body.params, [{ name: 'project', label: '專案', description: 'Notion 專案', required: true, default: 'MIR' }]);
      await context.close();
    });

    await check('todo type settings save the instruction for the brain', async () => {
      const patches = [];
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-types**', async route => {
        const url = new URL(route.request().url());
        const method = route.request().method();
        if (method === 'PATCH') {
          patches.push(route.request().postDataJSON());
          return route.fulfill({ json: { ok: true } });
        }
        return route.fulfill({ json: { ok: true, types: [{ id: 1, name: '工作', sort_order: 0, todo_count: 0, connector_id: null, ai_instruction: '' }] } });
      });
      await page.goto('http://telebrain.test/?view=settings&section=todo-types');
      const area = page.locator('.todo-type-instruction textarea');
      await area.waitFor();
      assert.match(await page.locator('.todo-type-instruction').innerText(), /給助理的說明/);
      await area.fill('專案一律填 MIR；指派人要先問使用者');
      await area.blur();
      await page.waitForFunction(() => window.__todoTypePatches || true);
      await page.waitForTimeout(50);
      assert.equal(patches.length, 1);
      assert.equal(patches[0].ai_instruction, '專案一律填 MIR；指派人要先問使用者');
      await context.close();
    });

    // spectra-scenario: todo-connector-params / Edit a todo's parameter in the console
    // spectra-scenario: todo-connector-params / No connector hides the section
    await check('todo dialog shows connector parameters as keys and keeps the table without a connector', async () => {
      const patches = [];
      const types = [{ id: 1, name: '工作', connector_id: 3, ai_instruction: '' }];
      const connectors = [{ id: 3, name: 'Notion', params: [{ name: 'assignee', label: '指派人', description: '負責的人', required: true, default: null }] }];
      const todos = [
        { id: 7, title: '報價單', content: '', status: 'open', type: { id: 1, name: '工作' }, params: {}, due_at: '2026-11-20', due_date: '2026-11-20' },
        { id: 8, title: '買牛奶', content: '', status: 'open', type: null, params: null, due_at: '2026-11-20', due_date: '2026-11-20' }
      ];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/todos/*', async route => {
        if (route.request().method() === 'GET') return fulfillTodoDetail(route, todos);
        if (route.request().method() === 'PATCH') patches.push(route.request().postDataJSON());
        return route.fulfill({ json: { ok: true } });
      });
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types } }));
      // 連接器定義晚到：表格要等它到齊才一次出現，不會先畫一個沒有連接器列的表格
      await context.route('**/api/todo-connectors**', async route => {
        await new Promise(resolve => setTimeout(resolve, 400));
        await route.fulfill({ json: { ok: true, connectors } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('.todo-row[data-id="7"] .todo-content').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-editor-params').isVisible(), false, 'the table waits for the connector definitions');
      await page.locator('#todo-editor-params').waitFor({ state: 'visible' });
      assert.match(await page.locator('#todo-editor-params').innerText(), /assignee \*/);
      await page.locator('#todo-editor-params input[data-param="assignee"]').fill('wynne');
      await page.locator('#todo-editor-save').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });
      assert.deepEqual(patches.at(-1).params, { assignee: 'wynne' });

      await page.locator('.todo-row[data-id="8"] .todo-content').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });
      await page.locator('#todo-editor-params').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-editor-params tr[data-fixed]').count(), 0);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Required parameters without defaults are flagged
    await check('ai fill shows the hint when two required parameters have no default', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-connectors**', async route => {
        const url = new URL(route.request().url());
        calls.push(url.pathname);
        if (url.pathname === '/api/todo-connectors/suggest') {
          return route.fulfill({ json: {
            ok: true,
            create_tool: 'create_task',
            create_args: { name: '{{title}}' },
            update_tool: null,
            update_args: null,
            id_path: 'id',
            status_map: { open: '未開始', doing: '進行中', done: '已完成', cancelled: null },
            params: [
              { name: 'assignee', label: '指派人', description: '', required: true, default: null },
              { name: 'project', label: '專案', description: '', required: true, default: null }
            ],
            notes: ''
          } });
        }
        return route.fulfill({ json: { ok: true, connectors: [] } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.waitForFunction(() => document.querySelector('#todo-sync-steps [aria-current="step"]')?.textContent?.includes('對應欄位'));
      await page.locator('#todo-sync-param-hint').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-sync-param-hint').textContent(), '有 2 個必填參數沒有預設值，請填預設值或在類型說明中告訴助理怎麼處理');
      assert.equal(await page.locator('.todo-sync-param-row').count(), 2);
      await context.close();
    });

    async function routeConnectorDrawer(context, connectors) {
      await context.route('**/api/todo-connectors**', route => route.fulfill({ json: { ok: true, connectors } }));
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
    }

    // spectra-scenario: settings-web-ui / Add opens the dialog
    await check('add connector opens a dialog focused on the name and not inline on the page', async () => {
      const { context, page } = await fixture(browser);
      await routeConnectorDrawer(context, []);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      const dialog = page.locator('#todo-sync-editor');
      await dialog.waitFor({ state: 'visible' });
      assert.equal(await dialog.getAttribute('role'), 'dialog');
      assert.equal(await dialog.getAttribute('aria-modal'), 'true');
      assert.equal(await page.locator('#todo-sync-drawer-title').textContent(), '新增外部同步');
      assert.equal(await page.evaluate(() => document.activeElement && document.activeElement.id), 'todo-sync-name');
      assert.equal(await page.locator('[data-section-panel="todo-sync"] #todo-sync-editor').count(), 0);
      await context.close();
    });

    await check('closing the connector drawer returns focus to the button that opened it', async () => {
      const connectors = [{
        id: 1, name: '客戶同步', enabled: true, url: 'https://example.test/mcp', token_set: false, token_hint: '',
        create_tool: 'create_task', create_args: { name: '{{title}}' }, id_path: 'id', update_tool: null, update_args: null,
        status_map: { open: null, doing: null, done: null, cancelled: null }, params: []
      }];
      const { context, page } = await fixture(browser);
      await routeConnectorDrawer(context, connectors);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).waitFor();
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-close').click();
      await page.locator('#todo-sync-editor').waitFor({ state: 'hidden' });
      assert.equal(await page.evaluate(() => document.activeElement && document.activeElement.id), 'todo-sync-add');
      const edit = page.locator('.todo-sync-connector', { hasText: '客戶同步' }).locator('button[aria-label="編輯"]');
      await edit.click();
      assert.equal(await page.locator('#todo-sync-drawer-title').textContent(), '編輯外部同步：客戶同步');
      await page.locator('#todo-sync-close').click();
      await page.locator('#todo-sync-editor').waitFor({ state: 'hidden' });
      assert.equal(await page.evaluate(() => document.activeElement && document.activeElement.getAttribute('aria-label')), '編輯');
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Step 1 requires name and URL
    await check('connector wizard step 1 requires a name before continuing', async () => {
      const { context, page } = await fixture(browser);
      await routeConnectorDrawer(context, []);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      assert.equal(await page.locator('#todo-sync-next').count(), 1);
      await page.locator('#todo-sync-next').click();
      assert.equal(await page.locator('#todo-sync-name-error').textContent(), '必填');
      assert.equal((await page.locator('#todo-sync-steps [aria-current="step"]').innerText()).trim(), '1 連線');
      await context.close();
    });

    await check('new connector wizard disables steps that have not been visited', async () => {
      const { context, page } = await fixture(browser);
      await routeConnectorDrawer(context, []);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      const mapping = page.locator('#todo-sync-steps button', { hasText: '對應欄位' });
      const finish = page.locator('#todo-sync-steps button', { hasText: '試推與儲存' });
      assert.equal(await mapping.count(), 1);
      assert.equal(await mapping.isDisabled(), true);
      assert.equal(await finish.isDisabled(), true);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Editing allows jumping to any step
    await check('editing a connector can jump to any wizard step', async () => {
      const connectors = [{
        id: 1, name: '客戶同步', enabled: true, url: 'https://example.test/mcp', token_set: true, token_hint: 'abcd',
        create_tool: 'create_task', create_args: { name: '{{title}}' }, id_path: 'id', update_tool: 'update_task',
        update_args: { task_id: '{{external_id}}' }, status_map: { open: '未開始', doing: '進行中', done: '已完成', cancelled: '已取消' }, params: []
      }];
      const { context, page } = await fixture(browser);
      await routeConnectorDrawer(context, connectors);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).locator('button[aria-label="編輯"]').click();
      const status = page.locator('#todo-sync-steps button', { hasText: '對應欄位' });
      assert.equal(await status.count(), 1);
      await status.click();
      assert.equal(await status.getAttribute('aria-current'), 'step');
      assert.equal(await page.locator('#todo-sync-status-open').isVisible(), true);
      assert.equal(await page.locator('#todo-sync-status-doing').isVisible(), true);
      assert.equal(await page.locator('#todo-sync-status-done').isVisible(), true);
      assert.equal(await page.locator('#todo-sync-status-cancelled').isVisible(), true);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Summary shows defaults
    await check('connector wizard summary shows 不更新 and 不同步', async () => {
      const { context, page } = await fixture(browser);
      await routeConnectorDrawer(context, []);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-url').fill('https://example.test/mcp');
      assert.equal(await page.locator('#todo-sync-next').count(), 1);
      await page.locator('#todo-sync-next').click();
      await page.locator('[data-todo-sync-step="2"]').waitFor({ state: 'visible' });
      await page.locator('#todo-sync-next').click();
      const summary = page.locator('#todo-sync-summary');
      await summary.waitFor({ state: 'visible' });
      const text = await summary.innerText();
      assert.match(text, /更新待辦時[\s\S]*不更新/);
      assert.match(text, /已取消 → 不同步/);
      await context.close();
    });

    await check('ai fill moves the connector wizard to the mapping step', async () => {
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-connectors**', async route => {
        const url = new URL(route.request().url());
        if (url.pathname === '/api/todo-connectors/suggest' && route.request().method() === 'POST') {
          return route.fulfill({ json: {
            ok: true, create_tool: 'create_task', create_args: { name: '{{title}}' },
            update_tool: 'update_task', update_args: { task_id: '{{external_id}}' }, id_path: 'id',
            status_map: { open: '未開始', doing: '進行中', done: '已完成', cancelled: null },
            params: [], notes: '請確認專案'
          } });
        }
        return route.fulfill({ json: { ok: true, connectors: [] } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-create-tool')?.value === 'create_task');
      assert.equal((await page.locator('#todo-sync-steps [aria-current="step"]').innerText()).trim(), '2 對應欄位');
      assert.equal(await page.locator('#todo-sync-create-tool').isVisible(), true);
      assert.equal(await page.locator('#todo-sync-suggest-notes').textContent(), '請確認專案');
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Template error returns to the mapping step
    await check('placeholder save error returns the connector wizard to the tools step', async () => {
      const { context, page } = await fixture(browser);
      await context.route('**/api/todo-connectors**', async route => {
        const url = new URL(route.request().url());
        const method = route.request().method();
        if (url.pathname === '/api/todo-connectors' && method === 'GET') {
          return route.fulfill({ json: { ok: true, connectors: [] } });
        }
        if (url.pathname === '/api/todo-connectors' && method === 'POST') {
          return route.fulfill({ status: 400, json: { ok: false, error: '未知的佔位符 titel' } });
        }
        if (url.pathname === '/api/todo-connectors/tools' && method === 'POST') {
          return route.fulfill({ json: { ok: true, tools: [{ name: 'create_task', description: '建立', input_schema: { type: 'object', properties: { name: { type: 'string' } } } }] } });
        }
        return route.fulfill({ status: 404, json: { ok: false, error: 'not found' } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('客戶同步');
      await page.locator('#todo-sync-url').fill('https://example.test/mcp');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-editor-error').waitFor({ state: 'visible' });
      await page.locator('#todo-sync-advanced summary').click();
      await page.locator('#todo-sync-create-args').fill('{"name":"{{titel}}"}');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-save').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-create-error')?.textContent?.includes('titel'));
      assert.equal((await page.locator('#todo-sync-steps [aria-current="step"]').innerText()).trim(), '2 對應欄位');
      assert.equal(await page.locator('#todo-sync-create-error').isVisible(), true);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Unsaved changes ask before closing
    await check('escape with unsaved connector changes asks before closing', async () => {
      const { context, page } = await fixture(browser);
      await routeConnectorDrawer(context, []);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-url').fill('https://example.test/mcp');
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#settings-apply-overlay').isVisible(), true);
      assert.match(await page.locator('#settings-apply-description').textContent(), /放棄未儲存的變更？/);
      await page.locator('#cancel-settings-apply').click();
      assert.equal(await page.locator('#todo-sync-editor').isVisible(), true);
      assert.equal(await page.locator('#todo-sync-url').inputValue(), 'https://example.test/mcp');
      await context.close();
    });

    // spectra-scenario: todo-connector-params / Apply to a todo type with a drafted instruction
    await check('connector dialog applies the connector to chosen todo types with a drafted instruction', async () => {
      const calls = [];
      const typePatches = [];
      const types = [
        { id: 1, name: '工作', connector_id: null, ai_instruction: '' },
        { id: 2, name: '個人', connector_id: null, ai_instruction: '' }
      ];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: suggestionBody }), types);
      await context.route('**/api/todo-types**', route => {
        const url = new URL(route.request().url());
        if (route.request().method() === 'PATCH') {
          typePatches.push({ path: url.pathname, body: route.request().postDataJSON() });
          return route.fulfill({ json: { ok: true } });
        }
        return route.fulfill({ json: { ok: true, types } });
      });
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.locator('[data-todo-sync-step="2"]').waitFor({ state: 'visible' });
      await page.locator('#todo-sync-next').click();
      assert.match(await page.locator('#todo-sync-summary').innerText(), /建立待辦時[\s\S]*create_task[\s\S]*待辦標題 → name/);
      assert.match(await page.locator('#todo-sync-warnings').innerText(), /「專案」是必填、又沒有預設值/);
      assert.equal(await page.locator('#todo-sync-apply-instruction-1').isVisible(), false);
      await page.locator('#todo-sync-apply-1').check();
      const draft = await page.locator('#todo-sync-apply-instruction-1').inputValue();
      assert.match(draft, /^建立「工作」待辦時/);
      assert.match(draft, /mytodo_type_list/);
      assert.match(draft, /先問使用者/);
      assert.equal(await page.locator('#todo-sync-apply-instruction-1').isVisible(), true);
      assert.equal(await page.locator('#todo-sync-enabled').isChecked(), true);
      await page.locator('#todo-sync-save').click();
      await page.locator('#todo-sync-editor').waitFor({ state: 'hidden' });
      const created = calls.find(call => call.path === '/api/todo-connectors' && call.method === 'POST');
      assert.equal(created.body.enabled, true);
      assert.equal(created.body.params[0].options_source.tool, 'list_projects');
      assert.deepEqual(typePatches, [{ path: '/api/todo-types/1', body: { connector_id: 5, ai_instruction: draft } }]);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Test push saves a new connector first
    await check('connector dialog saves the connector before a test push and keeps it disabled until saved', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: suggestionBody }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.locator('[data-todo-sync-step="2"]').waitFor({ state: 'visible' });
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-push').click();
      assert.match(await page.locator('#settings-apply-description').textContent(), /先儲存這個連接器（先不啟用）/);
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-push-result')?.textContent?.includes('ext-5'));
      const created = calls.filter(call => call.path === '/api/todo-connectors' && call.method === 'POST');
      assert.equal(created.length, 1);
      assert.equal(created[0].body.enabled, false);
      await page.locator('#todo-sync-save').click();
      await page.locator('#todo-sync-editor').waitFor({ state: 'hidden' });
      const patch = calls.find(call => call.path === '/api/todo-connectors/5' && call.method === 'PATCH');
      assert.equal(patch.body.enabled, true);
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors' && call.method === 'POST').length, 1);
      await context.close();
    });

    // spectra-scenario: todo-connector-params / Options appear before the first save
    await check('connector dialog fetches parameter options after the suggestion without saving', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: suggestionBody }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-token').fill('secret-abcd');
      await page.locator('#todo-sync-next').click();
      await page.waitForFunction(() => document.querySelector('.todo-sync-param-default')?.tagName === 'SELECT');
      assert.deepEqual(await page.locator('.todo-sync-param-default option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'p-1', 'p-2', 'p-3']);
      const previews = calls.filter(call => call.path === '/api/todo-connectors/options-preview');
      assert.equal(previews.length, 1);
      assert.equal(previews[0].body.url, 'https://mcp.example/notion');
      assert.equal(previews[0].body.token, 'secret-abcd');
      assert.equal(previews[0].body.id, undefined);
      assert.equal(previews[0].body.options_source.tool, 'list_projects');
      assert.equal(await page.locator('.todo-sync-param-refresh').count(), 0);
      assert.equal(await page.locator('.todo-sync-param-fetch').textContent(), '抓取選項');
      await page.locator('.todo-sync-param-fetch').click();
      await page.waitForFunction(() => document.querySelector('.todo-sync-param-fetch') && !document.querySelector('.todo-sync-param-fetch').disabled);
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/options-preview').length, 2);
      assert.equal(calls.some(call => call.path === '/api/todo-connectors' && call.method !== 'GET'), false);
      assert.deepEqual(await page.evaluate(() => fetch('/api/todo-connectors').then(res => res.json()).then(body => body.connectors)), []);
      await context.close();
    });

    // spectra-scenario: todo-connector-params / Paths come from the real result
    await check('suggestion that carries sampled options fills the dropdown without a preview call', async () => {
      const calls = [];
      const sampled = Object.assign({}, suggestionBody.params[0], {
        options_source: { tool: 'list_projects', args: {}, list_path: 'result.items', value_path: 'key', label_path: 'title' },
        options: [{ value: 'MIR', label: 'MIR 專案' }],
      });
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: Object.assign({}, suggestionBody, { params: [sampled] }) }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.waitForFunction(() => document.querySelector('.todo-sync-param-default')?.tagName === 'SELECT');
      assert.deepEqual(await page.locator('.todo-sync-param-default option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'MIR']);
      assert.match(await page.locator('.todo-sync-param-options').textContent(), /已抓到 1 個（MIR 專案）/);
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/options-preview').length, 0);
      await context.close();
    });

    // spectra-scenario: todo-connector-params / Tool that may write is not called
    await check('suggestion options_note is shown and the options source is not fetched', async () => {
      const calls = [];
      const unsampled = Object.assign({}, suggestionBody.params[0], { options_note: '工具未標示唯讀，未試抓' });
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: Object.assign({}, suggestionBody, { params: [unsampled] }) }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.locator('.todo-sync-param-options').waitFor({ state: 'visible' });
      const text = await page.locator('.todo-sync-param-options').textContent();
      assert.match(text, /AI 沒有試抓選項：工具未標示唯讀，未試抓/);
      assert.doesNotMatch(text, /尚未抓到選項/);
      assert.equal(await page.locator('.todo-sync-param-default').evaluate(node => node.tagName), 'INPUT');
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/options-preview').length, 0);
      assert.equal(await page.locator('.todo-sync-param-fetch').textContent(), '抓取選項');
      await context.close();
    });

    // spectra-scenario: todo-connector-params / Error names the real list
    await check('list paths in a fetch error are buttons that set list_path and fetch again', async () => {
      const calls = [];
      const previews = [];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: suggestionBody }));
      await context.route('**/api/todo-connectors/options-preview', route => {
        const body = route.request().postDataJSON();
        previews.push(body);
        if (body.options_source.list_path === 'projects') {
          return route.fulfill({ json: { ok: true, options: [], options_error: '選項來源的回傳在 projects 找不到清單；回傳裡的清單在：data.items、data.archived' } });
        }
        return route.fulfill({ json: { ok: true, options: previewProjects, options_error: null } });
      });
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.locator('.todo-sync-param-list-path').first().waitFor({ state: 'visible' });
      assert.deepEqual(await page.locator('.todo-sync-param-list-path').allTextContents(), ['data.items', 'data.archived']);
      assert.match(await page.locator('.todo-sync-param-options').textContent(), /抓取失敗：選項來源的回傳在 projects 找不到清單/);
      await page.locator('.todo-sync-param-list-path').first().click();
      await page.waitForFunction(() => document.querySelector('.todo-sync-param-default')?.tagName === 'SELECT');
      assert.equal(previews.length, 2);
      assert.equal(previews[1].options_source.list_path, 'data.items');
      assert.equal(previews[1].options_source.value_path, 'id');
      assert.equal(await page.locator('.todo-sync-param-list-path').count(), 0);
      assert.doesNotMatch(await page.locator('.todo-sync-param-options').textContent(), /抓取失敗/);
      assert.deepEqual(await page.locator('.todo-sync-param-default option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'p-1', 'p-2', 'p-3']);
      await context.close();
    });
    // spectra-scenario: todo-connector-params / Value chosen in the confirmation
    // spectra-scenario: todo-connector-params / Test push saves the dialog and uses parameter values
    await check('test push confirmation lists the parameters, sends the chosen value and shows the saved refresh button', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: suggestionBody }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.waitForFunction(() => document.querySelector('.todo-sync-param-default')?.tagName === 'SELECT');
      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-push').click();
      const field = page.locator('#settings-apply-content .todo-sync-push-param-value[data-param="project_id"]');
      await field.waitFor({ state: 'visible' });
      assert.equal(await field.evaluate(node => node.tagName), 'SELECT');
      assert.deepEqual(await field.locator('option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'p-1', 'p-2', 'p-3']);
      assert.match(await page.locator('#settings-apply-content').textContent(), /專案（必填）/);
      await field.selectOption('p-2');
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-push-result')?.textContent?.includes('ext-5'));
      const order = calls.map(call => call.method + ' ' + call.path);
      assert.ok(order.indexOf('POST /api/todo-connectors') >= 0 && order.indexOf('POST /api/todo-connectors') < order.indexOf('POST /api/todo-connectors/5/test-push'));
      assert.equal(calls.find(call => call.path === '/api/todo-connectors' && call.method === 'POST').body.enabled, false);
      assert.deepEqual(calls.find(call => call.path === '/api/todo-connectors/5/test-push').body, { params: { project_id: 'p-2' } });
      assert.equal(await page.locator('.todo-sync-param-refresh').count(), 1);
      assert.equal(await page.locator('.todo-sync-param-fetch').count(), 0);
      assert.equal(await page.locator('#settings-apply-content').isHidden(), true);
      await context.close();
    });

    await check('editing raw templates in the advanced section keeps the field mapping in sync', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeTodoSyncSuggest(context, calls, route => route.fulfill({ json: suggestionBody }));
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('#todo-sync-add').click();
      await page.locator('#todo-sync-name').fill('Notion 工作');
      await page.locator('#todo-sync-url').fill('https://mcp.example/notion');
      await page.locator('#todo-sync-next').click();
      await page.locator('[data-todo-sync-step="2"]').waitFor({ state: 'visible' });
      await page.locator('#todo-sync-advanced summary').click();

      await page.locator('#todo-sync-create-args').fill('{"name":"{{content}}","project_id":"固定專案"}');
      assert.equal(await page.locator('.todo-sync-map-select[data-key="name"]').inputValue(), 'content');
      assert.equal(await page.locator('.todo-sync-map-select[data-key="project_id"]').inputValue(), 'fixed');
      assert.equal(await page.locator('.todo-sync-map-fixed').inputValue(), '固定專案');
      await page.locator('.todo-sync-map-fixed').fill('另一個');
      assert.deepEqual(JSON.parse(await page.locator('#todo-sync-create-args').inputValue()), { name: '{{content}}', project_id: '另一個' });

      await page.locator('#todo-sync-create-args').fill('{"name":');
      assert.match(await page.locator('#todo-sync-map .todo-sync-note').textContent(), /不是正確的 JSON/);

      await page.locator('#todo-sync-create-args').fill('{"name":"{{title}}","project_id":"{{param.project_id}}","extra":{"a":1}}');
      assert.equal(await page.locator('.todo-sync-map-select[data-key="extra"]').inputValue(), 'custom');
      await page.locator('.todo-sync-map-select[data-key="name"]').selectOption('');
      assert.deepEqual(JSON.parse(await page.locator('#todo-sync-create-args').inputValue()), { project_id: '{{param.project_id}}', extra: { a: 1 } });
      assert.equal(await page.locator('.todo-sync-param-row').count(), 1);
      await page.locator('.todo-sync-map-select[data-key="project_id"]').selectOption('');
      assert.equal(await page.locator('.todo-sync-param-row').count(), 0);
      await page.locator('.todo-sync-map-select[data-key="project_id"]').selectOption('param');
      assert.equal(await page.locator('.todo-sync-param-row .todo-sync-param-name').inputValue(), 'project_id');
      assert.equal(await page.locator('.todo-sync-param-row .todo-sync-param-label').inputValue(), 'project_id');
      await context.close();
    });

    const editableConnector = {
      id: 1, name: '客戶同步', enabled: true, url: 'https://example.test/mcp', token_set: true, token_hint: 'abcd',
      create_tool: 'create_task', create_args: { name: '{{title}}', status: '{{status}}', project_id: '{{param.project}}' },
      id_path: 'id', update_tool: 'update_task', update_args: { task_id: '{{external_id}}' },
      status_map: { open: 'Not started', doing: null, done: 'Done', cancelled: null },
      params: [{
        name: 'project', label: '專案', description: '', required: true, default: 'p-1',
        options_source: { tool: 'list_projects', args: {}, list_path: 'projects', value_path: 'id', label_path: 'name' },
        options: [{ value: 'p-1', label: '工作' }, { value: 'p-2', label: '個人' }], options_fetched_at: '2026-12-02 10:00:00', options_error: null
      }]
    };

    async function routeEditableConnector(context, calls) {
      const tools = [
        { name: 'create_task', description: '建立工作', input_schema: { type: 'object', required: ['name'], properties: { name: { type: 'string' }, status: { type: 'string', enum: ['Not started', 'In progress', 'Done'] }, project_id: { type: 'string' } } } },
        { name: 'update_task', description: '更新工作', input_schema: { type: 'object', properties: { task_id: { type: 'string' } } } },
        { name: 'list_projects', description: '列出專案', input_schema: { type: 'object', properties: {} } }
      ];
      await context.route('**/api/todo-connectors**', async route => {
        const url = new URL(route.request().url());
        const method = route.request().method();
        let body = null;
        if (method !== 'GET') {
          try { body = route.request().postDataJSON(); } catch (_) {}
        }
        calls.push({ path: url.pathname, method, body });
        if (url.pathname === '/api/todo-connectors' && method === 'GET') {
          return route.fulfill({ json: { ok: true, connectors: [editableConnector] } });
        }
        if (url.pathname === '/api/todo-connectors/tools') return route.fulfill({ json: { ok: true, tools } });
        if (url.pathname === '/api/todo-connectors/1/params/project/refresh-options') {
          return route.fulfill({ json: { ok: true, options: [{ value: 'p-3', label: '學習' }], options_fetched_at: '2026-12-02 11:00:00', options_error: null } });
        }
        return route.fulfill({ json: { ok: true } });
      });
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/todo-sync/status', route => route.fulfill({ json: { ok: true, running: false, connectors: [] } }));
    }

    await check('editing a connector shows its settings, cached options and refreshes them', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeEditableConnector(context, calls);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).locator('button[aria-label="編輯"]').click();
      assert.equal(await page.locator('#todo-sync-name').inputValue(), '客戶同步');
      assert.equal(await page.locator('#todo-sync-url').inputValue(), 'https://example.test/mcp');
      assert.equal(await page.locator('#todo-sync-token-note').textContent(), '•••• abcd');
      assert.equal(await page.locator('#todo-sync-next').textContent(), '下一步');
      assert.equal(await page.locator('#todo-sync-suggest').isVisible(), true);
      await page.locator('#todo-sync-next').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-tools-ok')?.textContent?.includes('3 個工具'));
      assert.equal(await page.locator('#todo-sync-create-tool').inputValue(), 'create_task');
      assert.equal(await page.locator('#todo-sync-update-tool').inputValue(), 'update_task');
      assert.equal(await page.locator('.todo-sync-map-select[data-key="status"]').inputValue(), 'status');
      assert.equal(await page.locator('.todo-sync-map-select[data-key="project_id"]').inputValue(), 'param');

      assert.equal(await page.locator('#todo-sync-status-open').evaluate(node => node.tagName), 'SELECT');
      assert.deepEqual(await page.locator('#todo-sync-status-open option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'Not started', 'In progress', 'Done']);
      assert.equal(await page.locator('#todo-sync-status-open').inputValue(), 'Not started');
      assert.equal(await page.locator('#todo-sync-status-doing').inputValue(), '');
      assert.equal(await page.locator('#todo-sync-status-done').inputValue(), 'Done');
      await page.locator('#todo-sync-status-doing').selectOption('In progress');

      assert.deepEqual(await page.locator('.todo-sync-param-default option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'p-1', 'p-2']);
      assert.equal(await page.locator('.todo-sync-param-default').inputValue(), 'p-1');
      assert.match(await page.locator('.todo-sync-param-options').textContent(), /選項來源：list_projects.*已抓到 2 個（工作、個人）/);
      await page.locator('.todo-sync-param-refresh').click();
      await page.waitForFunction(() => document.querySelector('.todo-sync-param-options')?.textContent?.includes('已抓到 1 個（學習）'));
      assert.deepEqual(await page.locator('.todo-sync-param-default option').evaluateAll(nodes => nodes.map(node => node.value)), ['', 'p-3', 'p-1']);
      assert.equal(await page.locator('.todo-sync-param-default').inputValue(), 'p-1');
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/1/params/project/refresh-options' && call.method === 'POST').length, 1);

      await page.locator('#todo-sync-next').click();
      await page.locator('#todo-sync-save').click();
      await page.locator('#todo-sync-editor').waitFor({ state: 'hidden' });
      const patch = calls.find(call => call.path === '/api/todo-connectors/1' && call.method === 'PATCH');
      assert.equal(patch.body.token, undefined);
      assert.equal(patch.body.create_tool, 'create_task');
      assert.deepEqual(patch.body.status_map, { open: 'Not started', doing: 'In progress', done: 'Done', cancelled: null });
      assert.equal(patch.body.params[0].options_source.tool, 'list_projects');
      assert.equal(patch.body.params[0].default, 'p-1');
      await context.close();
    });

    await check('connector dialog removes an options source from a parameter', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeEditableConnector(context, calls);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).locator('button[aria-label="編輯"]').click();
      await page.locator('#todo-sync-steps button', { hasText: '對應欄位' }).click();
      await page.locator('.todo-sync-param-clear-source').click();
      assert.equal(await page.locator('.todo-sync-param-options').isHidden(), true);
      assert.equal(await page.locator('.todo-sync-param-default').evaluate(node => node.tagName), 'INPUT');
      assert.equal(await page.locator('.todo-sync-param-default').inputValue(), 'p-1');
      await page.locator('#todo-sync-steps button', { hasText: '試推與儲存' }).click();
      await page.locator('#todo-sync-save').click();
      await page.locator('#todo-sync-editor').waitFor({ state: 'hidden' });
      const patch = calls.find(call => call.path === '/api/todo-connectors/1' && call.method === 'PATCH');
      assert.equal(patch.body.params[0].options_source, undefined);
      await context.close();
    });

    // spectra-scenario: todo-connector-params / Edited connector is saved before the push
    await check('editing a connector saves the dialog before the test push and keeps its enabled state', async () => {
      const calls = [];
      const { context, page } = await fixture(browser);
      await routeEditableConnector(context, calls);
      await page.goto('http://telebrain.test/?view=schedule&section=sync');
      await page.locator('.todo-sync-connector', { hasText: '客戶同步' }).locator('button[aria-label="編輯"]').click();
      await page.locator('#todo-sync-steps button', { hasText: '對應欄位' }).click();
      await page.waitForFunction(() => document.getElementById('todo-sync-tools-ok')?.textContent?.includes('3 個工具'));
      await page.locator('#todo-sync-create-tool').selectOption('update_task');
      await page.locator('#todo-sync-steps button', { hasText: '試推與儲存' }).click();
      await page.locator('#todo-sync-push').click();
      const field = page.locator('#settings-apply-content .todo-sync-push-param-value[data-param="project"]');
      await field.waitFor({ state: 'visible' });
      assert.equal(await field.inputValue(), 'p-1');
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => document.getElementById('todo-sync-push-result') && !document.getElementById('todo-sync-push-result').hidden);
      const order = calls.map(call => call.method + ' ' + call.path);
      const patch = order.indexOf('PATCH /api/todo-connectors/1');
      assert.ok(patch >= 0 && patch < order.indexOf('POST /api/todo-connectors/1/test-push'));
      const saved = calls.find(call => call.path === '/api/todo-connectors/1' && call.method === 'PATCH').body;
      assert.equal(saved.create_tool, 'update_task');
      assert.equal(saved.enabled, undefined);
      assert.deepEqual(calls.find(call => call.path === '/api/todo-connectors/1/test-push').body, { params: { project: 'p-1' } });
      assert.equal(await page.locator('.todo-sync-param-refresh').count(), 1);
      assert.equal(calls.filter(call => call.path === '/api/todo-connectors/options-preview').length, 0);
      await context.close();
    });

    // spectra-scenario: todo-connector-params / Choose a project from cached options
    // spectra-scenario: desktop-self-update / Marker shown
    // spectra-scenario: desktop-self-update / Notes rendered as text
    // spectra-scenario: desktop-self-update / Skip hides the marker
    await check('update section shows the release as text, enables buttons by state and skipping hides the marker', async () => {
      let available = true;
      const asked = [];
      const status = (state, extra = {}) => ({ current: '0.16.0', latest: '0.16.1', notes: '<b>x</b>', state, progress: 0, checkedAt: '2026-12-04T09:00:00+08:00', error: null, skipped: '', autoCheck: true, ...extra });
      let current = status('available');
      const { context, page } = await fixture(browser);
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'running', startup_complete: true, version: '0.16.0', uptime_seconds: 60, settings_pending_apply: false, updateAvailable: available } }));
      await context.route('**/settings/api/update**', route => {
        const request = route.request();
        const path = new URL(request.url()).pathname.replace('/settings/api/update', '');
        if (request.method() !== 'GET') asked.push([request.method(), path, request.postData() ? request.postDataJSON() : null]);
        if (path === '/skip') { available = false; current = status('idle', { skipped: '0.16.1' }); }
        if (path === '/auto-check') current = { ...current, autoCheck: request.postDataJSON().enabled };
        return route.fulfill({ json: current });
      });
      await page.reload();
      await page.waitForFunction(() => document.getElementById('runtime-info').textContent.includes('有新版'));
      await page.locator('#view-settings [data-section="updates"]').click();
      await page.waitForFunction(() => document.getElementById('update-latest').textContent === '0.16.1');
      assert.equal(await page.locator('#update-notes').textContent(), '<b>x</b>');
      assert.equal(await page.locator('#update-notes b').count(), 0);
      assert.equal(await page.locator('#update-current').textContent(), '0.16.0');
      const enabled = async () => Promise.all(['check', 'download', 'restart', 'skip'].map(name => page.locator('#update-' + name).isEnabled()));
      assert.deepEqual(await enabled(), [true, true, false, true]);
      // spectra-scenario: desktop-self-update / Copy made before restart
      assert.equal(await page.locator('#update-previous-row').isVisible(), false);
      current = status('available', { previous: 'C:\\app\\telebrain-desktop.prev.exe' });
      await page.locator('#view-settings [data-section="system"]').click();
      await page.locator('#view-settings [data-section="updates"]').click();
      await page.locator('#update-previous-row').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#update-previous').textContent(), 'C:\\app\\telebrain-desktop.prev.exe');

      await page.locator('#update-auto').uncheck();
      await page.locator('#update-skip').click();
      await page.waitForFunction(() => !document.getElementById('runtime-info').textContent.includes('有新版'));
      assert.deepEqual(asked, [['PUT', '/auto-check', { enabled: false }], ['POST', '/skip', { version: '0.16.1' }]]);
      assert.deepEqual(await enabled(), [true, false, false, false]);

      for (const [state, want] of [['downloading', [false, false, false, false]], ['ready', [false, false, true, false]], ['disabled', [false, false, false, false]], ['error', [true, false, false, false]]]) {
        current = status(state, state === 'error' ? { latest: '', error: { code: 'network', message: '無法連到 GitHub' } } : { progress: 42 });
        await page.locator('#view-settings [data-section="system"]').click();
        await page.locator('#view-settings [data-section="updates"]').click();
        await page.waitForFunction(expected => document.getElementById('update-section').dataset.state === expected, state);
        assert.deepEqual(await enabled(), want, state);
        if (state === 'downloading') assert.match(await page.locator('#update-state').textContent(), /42%/);
        if (state === 'error') assert.equal(await page.locator('#update-message').textContent(), '無法連到 GitHub');
        if (state === 'disabled') assert.equal(await page.locator('#update-auto').isEnabled(), false);
      }
      await context.close();
    });

    // spectra-scenario: desktop-self-update / Notes formatted like the changelog
    await check('update notes are laid out like the changelog dialog and stay text', async () => {
      const notes = '### Changed\r\n\r\n- 按鈕改成圖示\r\n- 搜尋框一致，看 `README`\r\n\r\n手動說明 <img src=x onerror="window.__injected=1">\r\n### Fixed\r\n- <b>x</b> 照字面';
      const status = { current: '0.16.0', latest: '0.16.1', notes, state: 'available', progress: 0, checkedAt: null, error: null, skipped: '', autoCheck: true };
      const { context, page } = await fixture(browser);
      await context.route('**/settings/api/update**', route => route.fulfill({ json: status }));
      await page.locator('#view-settings [data-section="updates"]').click();
      const box = page.locator('#update-notes');
      await box.locator('h3').first().waitFor();
      const shape = await box.locator('.changelog-section').evaluateAll(sections => sections.map(section => [...section.children].map(node => [node.tagName, node.tagName === 'UL' ? [...node.children].map(item => item.textContent) : node.textContent])));
      assert.deepEqual(shape, [
        [['H3', 'Changed'], ['UL', ['按鈕改成圖示', '搜尋框一致，看 README']], ['P', '手動說明 <img src=x onerror="window.__injected=1">']],
        [['H3', 'Fixed'], ['UL', ['<b>x</b> 照字面']]],
      ]);
      assert.equal(await box.locator('li code').textContent(), 'README');
      assert.equal(await box.locator('img, b').count(), 0);
      assert.equal(await page.evaluate(() => window.__injected), undefined);
      assert.equal(await box.locator('h3').first().evaluate(node => getComputedStyle(node).backgroundColor), 'rgb(238, 242, 255)', 'the heading is the tag of the changelog dialog');
      await page.screenshot({ path: path.join(output, 'update-notes.png') });
      await context.close();
    });

    // spectra-scenario: desktop-self-update / Skip hides the marker / pill text by state
    await check('update pill follows the update state', async () => {
      const status = (state, extra = {}) => ({ current: '0.17.0', latest: '0.18.0', notes: '', state, progress: 0, checkedAt: null, error: null, skipped: '', autoCheck: true, ...extra });
      let current = status('available');
      let available = true;
      const asked = [];
      const { context, page } = await fixture(browser);
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'running', startup_complete: true, version: '0.17.0', uptime_seconds: 60, settings_pending_apply: false, updateAvailable: available } }));
      await context.route('**/settings/api/update**', route => {
        asked.push(route.request().method() + ' ' + new URL(route.request().url()).pathname);
        return route.fulfill({ json: current });
      });
      await page.reload();
      const pill = page.locator('#update-pill');
      await pill.waitFor({ state: 'visible' });
      assert.deepEqual(await pill.evaluate(node => [node.previousElementSibling.id, node.nextElementSibling.id, node.textContent, node.querySelector('use').getAttribute('href')]), ['shell-status', 'brain-indicator', '有新版 v0.18.0', '#i-download']);
      assert.deepEqual(await pill.evaluate(node => { const style = getComputedStyle(node); return [style.backgroundColor, style.color, style.borderRadius]; }), ['rgb(36, 73, 216)', 'rgb(255, 255, 255)', '999px']);
      await page.screenshot({ path: path.join(output, 'update-pill.png') });

      const emit = () => page.evaluate(() => window.__emitLiveEvent('status'));
      for (const [next, want] of [
        [status('downloading', { progress: 42 }), '下載中 42%'],
        [status('ready', { progress: 100 }), '重新啟動並更新'],
        [status('available', { skipped: '0.18.0' }), ''],
        [status('available', { skipped: '0.17.5' }), '有新版 v0.18.0'],
        [status('idle'), ''],
        [status('error', { latest: '' }), ''],
        [status('disabled', { latest: '' }), ''],
      ]) {
        current = next;
        await emit();
        await page.waitForFunction(text => {
          const node = document.getElementById('update-pill');
          return text ? !node.hidden && node.textContent === text : node.hidden;
        }, want);
        assert.equal(await pill.isVisible(), !!want, next.state);
      }

      // 下載中沒有事件也要跟著進度走到完成
      current = status('downloading', { progress: 10 });
      await emit();
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '下載中 10%');
      current = status('downloading', { progress: 55 });
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '下載中 55%');
      current = status('ready', { progress: 100 });
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '重新啟動並更新');

      current = status('available');
      await emit();
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '有新版 v0.18.0');
      await page.setViewportSize({ width: 390, height: 844 });
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no sideways scroll at 390');
      await page.screenshot({ path: path.join(output, 'update-pill-390.png') });

      available = false;
      await emit();
      await pill.waitFor({ state: 'hidden' });
      await context.close();
    });

    // spectra-scenario: desktop-self-update / Available version downloads in place
    // spectra-scenario: desktop-self-update / Ready update restarts in place
    // spectra-scenario: desktop-self-update / Failed download recovers
    await check('update pill acts in place: downloads, ignores presses while downloading, restarts, recovers from a failure', async () => {
      const status = (state, extra = {}) => ({ current: '0.17.0', latest: '0.18.0', notes: '', state, progress: 0, checkedAt: null, error: null, skipped: '', autoCheck: true, ...extra });
      let current = status('available');
      let downloadFails = false;
      let restartResponse = { status: 200, json: { ok: true } };
      let downloadGate = null;
      const asked = [];
      const { context, page } = await fixture(browser);
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'running', startup_complete: true, version: '0.17.0', uptime_seconds: 60, settings_pending_apply: false, updateAvailable: true } }));
      await context.route('**/settings/api/update**', async route => {
        const request = route.request();
        const line = request.method() + ' ' + new URL(request.url()).pathname;
        asked.push(line);
        if (line === 'POST /settings/api/update/download') {
          if (downloadGate) await downloadGate;
          if (downloadFails) return route.fulfill({ status: 500, json: { ok: false, error: '磁碟已滿' } });
          current = status('downloading', { progress: 0 });
          return route.fulfill({ json: current });
        }
        if (line === 'POST /settings/api/update/restart') return route.fulfill(restartResponse);
        return route.fulfill({ json: current });
      });
      await page.reload();
      await page.locator('nav.tools [data-tool="inbox"]').click();
      const pill = page.locator('#update-pill');
      await pill.waitFor({ state: 'visible' });
      const posts = () => asked.filter(line => line.startsWith('POST '));
      const view = () => page.evaluate(() => new URL(location.href).searchParams.get('view') || location.hash);

      // 失敗：顯示「更新失敗」與原因，3 秒後回到原狀態
      const before = await view();
      downloadFails = true;
      await pill.click();
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '更新失敗');
      assert.equal(await pill.getAttribute('title'), '磁碟已滿');
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '有新版 v0.18.0', null, { timeout: 6000 });
      assert.equal(await pill.getAttribute('title') || '', '');
      assert.deepEqual(posts(), ['POST /settings/api/update/download']);

      // 有新版：只送一次下載，連點忽略，不離開收件匣，膠囊顯示下載中
      downloadFails = false;
      let release;
      downloadGate = new Promise(resolve => { release = resolve; });
      await pill.click();
      await pill.click();
      await pill.click();
      release();
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '下載中 0%');
      assert.deepEqual(posts(), ['POST /settings/api/update/download', 'POST /settings/api/update/download']);
      assert.equal(await view(), before, 'the page did not navigate');
      assert.equal(await page.locator('#view-inbox').isVisible(), true);

      // 下載中：按了不動作，tooltip 說明
      assert.equal(await pill.getAttribute('title'), '下載中，完成後按一下重新啟動');
      await pill.click();
      assert.equal(posts().length, 2, 'a press while downloading sends nothing');
      assert.equal(await view(), before);

      // ready：先變成「重新啟動中…」並停用，再送出重新啟動；不換頁
      current = status('ready', { progress: 100 });
      await page.evaluate(() => window.__emitLiveEvent('status'));
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '重新啟動並更新');
      await pill.click();
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '重新啟動中…' && document.getElementById('update-pill').disabled);
      await pill.click({ force: true }).catch(() => {});
      assert.deepEqual(posts().slice(2), ['POST /settings/api/update/restart']);
      assert.equal(await view(), before);
      assert.equal(await page.locator('#view-inbox').isVisible(), true);
      await context.close();
    });

    // spectra-scenario: desktop-self-update / Failed download recovers
    await check('update pill: a refused restart shows the reason and can be tried again', async () => {
      const ready = { current: '0.17.0', latest: '0.18.0', notes: '', state: 'ready', progress: 100, checkedAt: null, error: null, skipped: '', autoCheck: true };
      let refuse = true;
      const { context, page } = await fixture(browser);
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'running', startup_complete: true, version: '0.17.0', uptime_seconds: 60, settings_pending_apply: false, updateAvailable: true } }));
      await context.route('**/settings/api/update**', route => route.request().url().endsWith('/restart') && refuse
        ? route.fulfill({ status: 409, json: { ok: false, code: 'update_busy', error: '有對話正在進行，完成後再重新啟動。' } })
        : route.fulfill({ json: ready }));
      await page.reload();
      const pill = page.locator('#update-pill');
      await pill.waitFor({ state: 'visible' });
      await pill.click();
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '更新失敗');
      assert.equal(await pill.getAttribute('title'), '有對話正在進行，完成後再重新啟動。');
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '重新啟動並更新' && !document.getElementById('update-pill').disabled, null, { timeout: 6000 });
      refuse = false;
      await pill.click();
      await page.waitForFunction(() => document.getElementById('update-pill').textContent === '重新啟動中…');
      await context.close();
    });
    // spectra-scenario: desktop-self-update / Conversation turn running
    await check('a refused restart shows why and keeps the download', async () => {
      const ready = { current: '0.16.0', latest: '0.16.1', notes: '', state: 'ready', progress: 100, checkedAt: null, error: null, skipped: '', autoCheck: true };
      const { context, page } = await fixture(browser);
      await context.route('**/settings/api/update**', route => route.request().url().endsWith('/restart')
        ? route.fulfill({ status: 409, json: { ok: false, code: 'update_busy', detail: '對話', error: '有對話正在進行，完成後再重新啟動。' } })
        : route.fulfill({ json: ready }));
      await page.locator('#view-settings [data-section="updates"]').click();
      await page.locator('#update-restart:not([disabled])').click();
      await page.waitForFunction(() => document.getElementById('update-message').textContent.includes('有對話正在進行'));
      assert.equal(await page.locator('#update-restart').isEnabled(), true);
      await context.close();
    });

    // spectra-scenario: todo-connector-params / No connector still shows stored params
    // spectra-scenario: todo-connector-params / Remove an extra key
    // spectra-scenario: todo-connector-params / Duplicate key blocks saving
    await check('todo dialog parameter table: keys, extra rows, JSON view, clearing, blocking errors, kept rows on type change, two columns', async () => {
      const patches = [];
      const types = [{ id: 1, name: '工作', connector_id: 3, ai_instruction: '' }, { id: 2, name: '生活', connector_id: null, ai_instruction: '' }];
      const connectors = [{ id: 3, name: 'Notion', params: [
        { name: 'assignee', label: '指派人', description: '負責的人', required: true, default: null },
        { name: 'priority', label: '優先度', description: '', required: false, default: '中' },
      ] }];
      const todos = [
        { id: 7, title: '報價單', content: '', status: 'open', type: { id: 1, name: '工作' }, params: { assignee: 'wynne', ticket_url: 'x' }, due_at: '2026-11-20', due_date: '2026-11-20' },
        { id: 8, title: '買牛奶', content: '', status: 'open', type: { id: 2, name: '生活' }, params: { ticket_url: 'https://notion.so/abc' }, due_at: '2026-11-20', due_date: '2026-11-20' },
      ];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/todos/*', async route => {
        if (route.request().method() === 'GET') return fulfillTodoDetail(route, todos);
        if (route.request().method() === 'PATCH') patches.push(route.request().postDataJSON());
        return route.fulfill({ json: { ok: true } });
      });
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types } }));
      await context.route('**/api/todo-connectors**', route => route.fulfill({ json: { ok: true, connectors } }));
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await page.setViewportSize({ width: 1440, height: 1000 });
      await page.goto('http://telebrain.test/?view=overview');
      const open = async id => {
        await page.locator(`.todo-row[data-id="${id}"] .todo-content`).click();
        await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });
        await page.waitForFunction(() => document.querySelector('#todo-editor-type').options.length > 1);
        await page.locator('#todo-editor-params').waitFor({ state: 'visible' });
      };
      const rows = () => page.locator('#todo-editor-params tr[data-param-row]');
      const save = async () => {
        await page.locator('#todo-editor-save').click();
        await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });
      };

      await open(7);
      // 雙欄：窄於 760px 變單欄
      const columns = () => page.locator('.todo-editor-columns').evaluate(node => getComputedStyle(node).gridTemplateColumns.split(' ').length);
      assert.equal(await columns(), 2);
      assert.equal(await page.locator('#todo-editor-dialog').evaluate(node => node.getBoundingClientRect().width <= 920), true);
      assert.equal(await page.locator('#todo-editor-title-input').evaluate(node => node.closest('.todo-editor-column') === document.querySelector('.todo-editor-column')), true);
      assert.equal(await page.locator('#todo-editor-type').evaluate(node => node.closest('.todo-editor-column') === document.querySelectorAll('.todo-editor-column')[1]), true);
      await page.setViewportSize({ width: 700, height: 900 });
      assert.equal(await columns(), 1);
      await page.setViewportSize({ width: 1440, height: 1000 });

      // 連接器列：key 原樣、必填星號、提示、不能改名或刪除；其他 key 列可改名、可刪除
      assert.deepEqual(await rows().evaluateAll(list => list.map(row => row.dataset.fixed === '1' ? row.querySelector('td.k').innerText.trim() : row.querySelector('td.k input').value)), ['assignee *', 'priority', 'ticket_url']);
      assert.equal(await page.locator('#todo-editor-params tr[data-key="assignee"] code').getAttribute('title'), '指派人：負責的人');
      assert.equal(await page.locator('#todo-editor-params tr[data-fixed] .todo-param-key, #todo-editor-params tr[data-fixed] .todo-param-remove').count(), 0);
      assert.equal(await page.locator('#todo-editor-params input[data-param="priority"]').getAttribute('placeholder'), '中');
      assert.equal(await page.locator('#todo-editor-params .todo-param-remove').getAttribute('aria-label'), '刪除參數 ticket_url');
      assert.equal(await page.locator('#todo-editor-params .todo-param-remove').getAttribute('data-tip'), null);
      assert.equal(await page.locator('#todo-editor-params .todo-param-remove').getAttribute('title'), null);
      assert.equal(await page.locator('#todo-editor-params .todo-param-add').innerText(), '新增參數');

      // 看 JSON
      assert.equal(await page.locator('#todo-editor-params .todo-params-json').isVisible(), false);
      await page.getByRole('button', { name: '看 JSON' }).click();
      assert.deepEqual(JSON.parse(await page.locator('#todo-editor-params .todo-params-json').innerText()), { assignee: 'wynne', ticket_url: 'x' });
      await page.locator('#todo-editor-params input[data-param="priority"]').fill('高');
      assert.deepEqual(JSON.parse(await page.locator('#todo-editor-params .todo-params-json').innerText()), { assignee: 'wynne', priority: '高', ticket_url: 'x' });
      await page.locator('#todo-editor-params input[data-param="priority"]').fill('');

      // 刪除其他 key
      await page.locator('#todo-editor-params .todo-param-remove').click();
      await save();
      assert.deepEqual(patches.at(-1).params, { ticket_url: '' });

      // 清空值＝刪除；改名＝舊 key 送空字串、新 key 送值；新增一列
      await open(7);
      await page.locator('#todo-editor-params input[data-param="assignee"]').fill('');
      await page.locator('#todo-editor-params .todo-param-key').fill('link');
      await page.locator('#todo-editor-params .todo-param-add').click();
      await page.locator('#todo-editor-params tr[data-param-row]:last-child .todo-param-key').fill('note');
      await page.locator('#todo-editor-params input[data-param="note"]').fill('急');
      await save();
      assert.deepEqual(patches.at(-1).params, { assignee: '', ticket_url: '', link: 'x', note: '急' });

      // 重複與空白的 key 擋存檔，錯誤在表格下方，沒有送出請求
      await open(7);
      const sent = patches.length;
      await page.locator('#todo-editor-params .todo-param-add').click();
      await page.locator('#todo-editor-params tr[data-param-row]:last-child .todo-param-key').fill('assignee');
      await page.locator('#todo-editor-save').click();
      assert.equal(await page.locator('#todo-editor-params .todo-params-error').innerText(), '參數的 key 重複：assignee');
      await page.locator('#todo-editor-params tr[data-param-row]:last-child .todo-param-key').fill('');
      await page.locator('#todo-editor-save').click();
      assert.equal(await page.locator('#todo-editor-params .todo-params-error').innerText(), '參數的 key 不能空白');
      assert.equal(patches.length, sent);
      assert.equal(await page.locator('#todo-editor-dialog').isVisible(), true);
      // 沒有連接器的類型仍列出存下來的參數，且可以新增；換類型時連接器的 key 變成一般列並保留值
      await page.goto('http://telebrain.test/?view=overview');
      await open(8);
      assert.deepEqual(await rows().evaluateAll(list => list.map(row => row.querySelector('td.k input').value)), ['ticket_url']);
      assert.equal(await page.locator('#todo-editor-params .todo-param-add').isVisible(), true);
      await page.locator('#todo-editor-type').selectOption('1');
      assert.deepEqual(await rows().evaluateAll(list => list.map(row => row.dataset.fixed === '1' ? row.dataset.key : 'extra:' + row.querySelector('td.k input').value)), ['assignee', 'priority', 'extra:ticket_url']);
      await page.locator('#todo-editor-params input[data-param="assignee"]').fill('wynne');
      await page.locator('#todo-editor-type').selectOption('2');
      assert.deepEqual(await rows().evaluateAll(list => list.map(row => row.querySelector('td.k input').value)), ['assignee', 'ticket_url']);
      assert.equal(await page.locator('#todo-editor-params input[data-param="assignee"]').inputValue(), 'wynne');
      await page.locator('#todo-editor-save').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });
      assert.deepEqual(patches.at(-1).params, { assignee: 'wynne' });
      await context.close();
    });
    // spectra-scenario: daily-planning / Source line
    // spectra-scenario: entity-id-prefix / Console and Mini App show the same id as the AI
    await check('todo dialog source line links the advice with its title and names the other todos of that advice', async () => {
      const todos = [
        { id: 7, title: '報價單', content: '', status: 'open', type: null, params: {}, source_type: 'inbox_advice', source: { advice_id: 56 }, due_at: '2026-11-20', due_date: '2026-11-20' },
        { id: 8, title: '交期', content: '', status: 'open', type: null, params: {}, source_type: 'inbox_advice', source: { advice_id: 57 }, due_at: '2026-11-20', due_date: '2026-11-20' },
        { id: 9, title: '買牛奶', content: '', status: 'open', type: null, params: {}, source_type: 'inbox_advice', source: { advice_id: 58 }, due_at: '2026-11-20', due_date: '2026-11-20' },
      ];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/todos/*', route => fulfillTodoDetail(route, todos));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/inbox/advice/56', route => route.fulfill({ json: { ok: true, id: 56, title: 'Paul 要新版 mock', todo_ids: [7, 12], images: [] } }));
      await context.route('**/api/inbox/advice/57', route => route.fulfill({ json: { ok: true, id: 57, title: '', todo_ids: [8], images: [] } }));
      await context.route('**/api/inbox/advice/58', route => route.fulfill({ status: 404, json: { ok: false, error: '找不到建議' } }));
      await page.goto('http://telebrain.test/?view=overview');
      const open = async id => {
        await page.locator(`.todo-row[data-id="${id}"] .todo-content`).click();
        await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });
      };
      const close = async () => {
        await page.locator('#todo-editor-cancel').click();
        await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });
      };

      await open(7);
      await page.waitForFunction(() => document.querySelector('#todo-editor-source a'));
      assert.equal(await page.locator('#todo-editor-source').textContent(), '收件匣建議 A-56 Paul 要新版 mock（這張建議另有待辦 T-12）');
      assert.equal(await page.locator('#todo-editor-source a').getAttribute('href'), '/?view=inbox&section=advice-56');
      assert.equal(await page.locator('#todo-editor-source a').textContent(), '收件匣建議 A-56 Paul 要新版 mock');
      await close();

      await open(8);
      await page.waitForFunction(() => document.querySelector('#todo-editor-source a'));
      assert.equal(await page.locator('#todo-editor-source').textContent(), '收件匣建議 A-57', 'no title and no other todo: just the id, still a link');
      await close();

      const unreadable = page.waitForResponse(response => response.url().endsWith('/api/inbox/advice/58'));
      await open(9);
      await unreadable;
      await page.evaluate(() => new Promise(resolve => setTimeout(resolve, 0)));
      assert.equal(await page.locator('#todo-editor-source').textContent(), '收件匣建議 A-58');
      assert.equal(await page.locator('#todo-editor-source a').count(), 0, 'an advice that cannot be read leaves the plain text');
      await context.close();
    });
    // spectra-scenario: advice-todo-sync / Edited todo is kept
    // spectra-scenario: advice-todo-sync / Resume restores sync
    // spectra-scenario: advice-todo-sync / Old todo can be brought in
    await check('todo dialog says when a todo does not follow its advice and resumes after a confirmation', async () => {
      const todo = (id, extra) => ({ id, title: '報價單 ' + id, content: '我改的', status: 'open', type: null, params: {}, source_type: 'inbox_advice', source: { advice_id: 56 }, due_at: '2026-11-20', due_date: '2026-11-20', ...extra });
      const todos = [todo(7, { advice_sync: 'stopped' }), todo(8, { advice_sync: 'none' }), todo(9, { advice_sync: 'syncing' }), todo(10, { advice_sync: 'stopped', status: 'done' }), todo(11, {})];
      const resumed = [];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/todos/*', route => fulfillTodoDetail(route, todos));
      await context.route('**/api/todos/*/advice-sync/resume', route => {
        const id = Number(route.request().url().split('/').at(-3));
        resumed.push([route.request().method(), id]);
        if (id === 8) return route.fulfill({ status: 409, json: { ok: false, error: '找不到原始訊息紀錄，無法恢復自動更新' } });
        Object.assign(todos[0], { content: '建議的最新內容', advice_sync: 'syncing' });
        return route.fulfill({ json: { ok: true } });
      });
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/inbox/advice/56', route => route.fulfill({ json: { ok: true, id: 56, title: '', todo_ids: [7], images: [] } }));
      await page.goto('http://telebrain.test/?view=overview');
      const box = page.locator('#todo-editor-advice-sync');
      const note = page.locator('#todo-editor-advice-sync-note');
      const button = page.locator('#todo-editor-advice-resume');
      const content = page.locator('#todo-editor-content');
      const open = async id => {
        await page.evaluate(todoId => openTodoEditor(todoId), id);
        await page.locator('#todo-editor-dialog').waitFor({ state: 'visible' });
      };
      const close = async () => {
        await page.locator('#todo-editor-cancel').click();
        await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });
      };

      await open(7);
      assert.equal(await note.textContent(), '你改過內文，已停止自動更新');
      assert.equal((await button.innerText()).trim(), '恢復自動更新');
      assert.equal(await button.locator('use').getAttribute('href'), '#i-refresh');
      await page.locator('#todo-editor-title-input').fill('還沒存的標題');
      await button.click();
      assert.equal(await page.locator('#settings-apply-description').textContent(), '會用建議的最新內容覆蓋目前內文。');
      await page.locator('#cancel-settings-apply').click();
      assert.deepEqual(resumed, [], 'no write without the confirmation');
      await button.click();
      await page.locator('#confirm-settings-apply').click();
      await box.waitFor({ state: 'hidden' });
      assert.deepEqual(resumed, [['POST', 7]]);
      assert.equal(await content.inputValue(), '建議的最新內容');
      assert.equal(await page.locator('#todo-editor-title-input').inputValue(), '還沒存的標題', 'the other unsaved fields stay');
      await page.locator('#todo-editor-cancel').click();
      await page.locator('#confirm-settings-apply').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });

      await open(8);
      assert.equal(await note.textContent(), '這張待辦不會自動更新');
      await button.click();
      await page.locator('#confirm-settings-apply').click();
      await page.locator('#todo-editor-error').waitFor({ state: 'visible' });
      assert.equal(await page.locator('#todo-editor-error').textContent(), '找不到原始訊息紀錄，無法恢復自動更新');
      assert.equal(await content.inputValue(), '我改的');
      assert.equal(await button.isEnabled(), true);
      await close();

      for (const id of [9, 10, 11]) {
        await open(id);
        assert.equal(await box.isHidden(), true, `todo ${id} offers no resume`);
        await close();
      }
      await context.close();
    });
    await check('going back from the advice of a todo reopens that todo on the same date, and a missing todo is ignored', async () => {
      const todo = (id, due) => ({ id, title: '報價單 ' + id, content: '', status: 'open', type: null, params: {}, source_type: 'inbox_advice', source: { advice_id: 56 }, due_at: due, due_date: due });
      const todos = [todo(7, '2026-11-06'), todo(8, '2026-11-04')];
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/todos/*', route => fulfillTodoDetail(route, todos));
      await context.route('**/api/todos/completed**', route => route.fulfill({ json: { ok: true, todos: [] } }));
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types: [] } }));
      await context.route('**/api/inbox/advice/56', route => route.fulfill({ json: { ok: true, id: 56, title: '', todo_ids: [7, 8], images: [] } }));
      const dialog = page.locator('#todo-editor-dialog');
      const params = () => { const query = new URL(page.url()).searchParams; return [query.get('view'), query.get('todo'), query.get('date')]; };

      for (const [view, pickDate, row] of [
        ['overview', '#overview-week-days button[data-date="2026-11-04"]', '#overview-day-list .todo-row[data-id="8"] .todo-content'],
        ['calendar', '#calendar-grid button[aria-label^="2026-11-04"]', '#calendar-day-detail .todo-row[data-id="8"] .todo-content'],
      ]) {
        await page.goto(`http://telebrain.test/?view=${view}`);
        await page.locator(pickDate).click();
        await page.locator(row).click();
        await dialog.waitFor({ state: 'visible' });
        assert.deepEqual(params(), [view, '8', '2026-11-04']);
        await page.locator('#todo-editor-source a').click();
        await page.waitForURL(/view=inbox/);
        await page.goBack();
        await dialog.waitFor({ state: 'visible' });
        assert.equal(await page.locator('#todo-editor-title-input').inputValue(), '報價單 8', view);
        assert.deepEqual(params(), [view, '8', '2026-11-04']);
        await page.locator('#todo-editor-cancel').click();
        await dialog.waitFor({ state: 'hidden' });
        assert.deepEqual(params(), [view, null, null]);
        await page.locator(row).waitFor();
      }

      const missing = page.waitForResponse(response => response.url().endsWith('/api/todos/999'));
      await page.goto('http://telebrain.test/?view=overview&todo=999&date=2026-11-04');
      await missing;
      await page.waitForFunction(() => !location.search.includes('todo='));
      assert.deepEqual(params(), ['overview', null, null]);
      assert.equal(await dialog.isVisible(), false);
      assert.equal(await page.locator('#overview-todos-error').isVisible(), false);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('the desktop web view goes back on Alt+Left and the mouse back button, a browser is left to itself', async () => {
      for (const [desktop, want] of [[true, [1, 2, [true, true]]], [false, [0, 0, [false, false]]]]) {
        const { context, page } = await fixture(browser);
        if (desktop) await context.addInitScript(() => { window.chrome = Object.assign(window.chrome || {}, { webview: {} }); });
        await page.goto('http://telebrain.test/?view=overview');
        await page.evaluate(() => {
          window.__backs = 0;
          history.back = () => { window.__backs += 1; };
          window.__prevented = [];
          window.addEventListener('keydown', event => { if (event.key === 'ArrowLeft') window.__prevented.push(event.defaultPrevented); event.preventDefault(); });
          window.addEventListener('mouseup', event => window.__prevented.push(event.defaultPrevented));
        });
        await page.keyboard.press('Alt+ArrowLeft');
        const afterKey = await page.evaluate(() => window.__backs);
        await page.evaluate(() => document.body.dispatchEvent(new MouseEvent('mouseup', { button: 3, bubbles: true, cancelable: true })));
        const [afterButton, prevented] = await page.evaluate(() => [window.__backs, window.__prevented]);
        assert.deepEqual([afterKey, afterButton, prevented], want, desktop ? 'desktop' : 'browser');
        await context.close();
      }
    });
    await check('todo dialog chooses a connector parameter from cached options and keeps a stored value outside them', async () => {
      const patches = [];
      const types = [{ id: 1, name: '工作', connector_id: 3, ai_instruction: '' }];
      const connectors = [{ id: 3, name: 'Notion', params: [{ name: 'project', label: '專案', description: '', required: false, default: null, options: [{ value: 'p-1', label: '工作' }, { value: 'p-2', label: '個人' }] }] }];
      const todos = [
        { id: 7, title: '報價單', content: '', status: 'open', type: { id: 1, name: '工作' }, params: {}, due_at: '2026-11-20', due_date: '2026-11-20' },
        { id: 9, title: '舊專案', content: '', status: 'open', type: { id: 1, name: '工作' }, params: { project: 'p-9' }, due_at: '2026-11-20', due_date: '2026-11-20' }
      ];
      const { context, page } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-20', timezone: 'Asia/Taipei', todos } }));
      await context.route('**/api/todos/*', async route => {
        if (route.request().method() === 'GET') return fulfillTodoDetail(route, todos);
        if (route.request().method() === 'PATCH') patches.push(route.request().postDataJSON());
        return route.fulfill({ json: { ok: true } });
      });
      await context.route('**/api/todo-types**', route => route.fulfill({ json: { ok: true, types } }));
      await context.route('**/api/todo-connectors**', route => route.fulfill({ json: { ok: true, connectors } }));
      await context.route('**/api/todo-sync/settings', route => route.fulfill({ json: { ok: true, interval_hours: 3, default_connector_id: null } }));
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('.todo-row[data-id="7"] .todo-content').click();
      await page.locator('#todo-editor-params').waitFor({ state: 'visible' });
      const select = page.locator('#todo-editor-params select[data-param="project"]');
      assert.deepEqual(await select.locator('option').allTextContents(), ['不指定', '工作', '個人']);
      assert.equal(await page.locator('#todo-editor-params input[data-param="project"]').count(), 0);
      await select.selectOption({ label: '個人' });
      await page.locator('#todo-editor-save').click();
      await page.locator('#todo-editor-dialog').waitFor({ state: 'hidden' });
      assert.deepEqual(patches.at(-1).params, { project: 'p-2' });

      await page.locator('.todo-row[data-id="9"] .todo-content').click();
      await page.locator('#todo-editor-params').waitFor({ state: 'visible' });
      const stored = page.locator('#todo-editor-params select[data-param="project"]');
      assert.deepEqual(await stored.locator('option').allTextContents(), ['不指定', '工作', '個人', 'p-9']);
      assert.equal(await stored.inputValue(), 'p-9');
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Default shows the tab
    // spectra-scenario: settings-web-ui / Hide the tab
    await check('inbox tab switch: saving it alone applies at once and asks for no restart', async () => {
      const status = { ok: true, mode: 'running', startup_complete: true, version: 'fixture', uptime_seconds: 60, settings_pending_apply: false };
      const { context, page, calls } = await fixture(browser, { status: () => status, write: route => route.fulfill({ contentType: 'application/json', body: '{"ok":true}' }) });
      await page.goto('http://telebrain.test/?view=settings&section=inbox');
      const tab = page.locator('nav.tools [data-tool="inbox"]');
      const toggle = page.locator('#f-inbox\\.show_tab');
      await page.waitForFunction(() => savedBaseline !== null);
      assert.equal(await tab.isVisible(), true);
      assert.equal(await toggle.isChecked(), true);
      assert.equal(await page.locator('label[for="f-inbox.show_tab"]').textContent(), '在頂端顯示收件匣頁籤');
      // 開關在分頁列之上，四個分頁都看得到
      const [toggleBox, tabsBox] = [await toggle.boundingBox(), await page.locator('.inbox-tabs').boundingBox()];
      assert.ok(toggleBox.y < tabsBox.y, 'the switch is above the inbox tabs');

      for (const visible of [false, true]) {
        await toggle.click();
        assert.equal(await tab.isVisible(), !visible, 'nothing changes before the save');
        assert.equal(await page.locator('#settings-change-count').textContent(), '有 1 項變更尚未儲存，儲存後立即生效。');
        assert.equal(await page.locator('#save').isVisible(), false);
        assert.equal(await page.locator('#settings-badge-inbox').isVisible(), false);
        await page.locator('#save-only').click();
        await page.locator('#settings-save-bar').waitFor({ state: 'hidden' });
        assert.equal(calls.at(-1).body.inbox.show_tab, visible);
        assert.equal(await tab.isVisible(), visible);
        assert.equal(await page.locator('#banner').innerText(), '已儲存，立即生效。');
        assert.equal(await page.locator('#settings-state').textContent(), '沒有未儲存的變更');
        assert.equal(await page.locator('#shell-settings').isVisible(), false);
      }
      assert.deepEqual(calls.map(call => call.path), ['/settings/api/config', '/settings/api/config']);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Hide the tab
    await check('inbox tab switch: saved with another change, only the other one waits for apply', async () => {
      const { context, page } = await fixture(browser);
      await page.goto('http://telebrain.test/?view=settings&section=inbox');
      await page.waitForFunction(() => savedBaseline !== null);
      await page.locator('#f-inbox\\.show_tab').click();
      await page.locator('#view-settings nav.side [data-section="features"]').click();
      await page.locator('#f-features\\.todo_sync').click();
      assert.equal(await page.locator('#settings-change-count').textContent(), '有 1 項變更尚未套用，套用時會重啟 telebrain。');
      assert.equal(await page.locator('#save').isVisible(), true);

      await page.locator('#save-only').click();

      await page.waitForFunction(() => document.getElementById('settings-change-count').textContent.startsWith('已儲存的變更尚未套用'));
      assert.equal(await page.locator('#settings-change-count').textContent(), '已儲存的變更尚未套用：實驗功能，套用時會重啟 telebrain。');
      assert.equal(await page.locator('nav.tools [data-tool="inbox"]').isVisible(), false);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Inbox still reachable by URL
    await check('inbox tab switch: hidden tab and count, the inbox still opens by URL and follows other saves', async () => {
      let show = false;
      const { context, page } = await fixture(browser, {
        storedConfig: () => ({ ...config, inbox: { ...config.inbox, show_tab: show } }),
        inbox: {
          ok: true, enabled: true, pending_count: 1, candidates: [],
          advice: [{ id: 20, chat_title: '窗口', summary: '摘要', next_step: '步驟', questions: [], reply_draft: '草稿', expired: false }]
        }
      });
      await page.goto('http://telebrain.test/?view=inbox');
      const tab = page.locator('nav.tools [data-tool="inbox"]');
      await page.waitForFunction(() => savedBaseline !== null && document.getElementById('inbox-badge').textContent === '1');

      assert.equal(await tab.isVisible(), false);
      assert.equal(await page.locator('#inbox-badge').isVisible(), false);
      assert.equal(await page.locator('[data-tool-panel="inbox"]').isVisible(), true);

      show = true;
      await page.evaluate(() => window.__tbEventSource._emit('settings', '{}'));
      await tab.waitFor({ state: 'visible' });
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Hidden setting keeps its value
    await check('settings save sends back the settings that have no field', async () => {
      let hours = 72;
      const { context, page, calls } = await fixture(browser, {
        storedConfig: () => ({ ...config, brain: { ...config.brain, doc_download_retention_hours: hours } }),
        write: route => route.fulfill({ contentType: 'application/json', body: '{"ok":true}' })
      });
      await page.goto('http://telebrain.test/?view=settings&section=inbox');
      await page.waitForFunction(() => savedBaseline !== null);
      assert.deepEqual(await page.evaluate(() => settingsChanges()), []);
      const save = async () => {
        await page.locator('#f-inbox\\.show_tab').click();
        await page.locator('#save-only').click();
        await page.waitForFunction(() => !settingsBusy && !settingsDirty());
        return calls.filter(call => call.path === '/settings/api/config').at(-1).body;
      };

      assert.equal((await save()).brain.doc_download_retention_hours, 72);
      // 存過一次之後仍帶著
      assert.equal((await save()).brain.doc_download_retention_hours, 72);

      // 重新讀到的值取代舊的
      hours = 90;
      await page.evaluate(() => load());
      const body = await save();
      assert.equal(body.brain.doc_download_retention_hours, 90);
      assert.equal(body.brain.agent, config.brain.agent);
      await context.close();
    });

    // spectra-scenario: settings-web-ui / Hidden setting keeps its value
    await check('settings save drops the rows the operator removed', async () => {
      const { context, page, calls } = await fixture(browser, {
        storedConfig: () => ({ ...config, chat: { ...config.chat, allowed: { '-100': { user_ids: [1], require_mention: true, thread_ids: [5] } } } }),
        write: route => route.fulfill({ contentType: 'application/json', body: '{"ok":true}' })
      });
      await page.goto('http://telebrain.test/?view=settings&section=chat');
      await page.waitForFunction(() => savedBaseline !== null);
      await page.evaluate(() => {
        document.querySelector('#allowed-rows [data-f=threads]').value = '';
        updateSettingsState();
      });
      await page.locator('#save-only').click();
      await page.waitForFunction(() => !settingsBusy && !settingsDirty());
      assert.deepEqual(calls.at(-1).body.chat.allowed, { '-100': { user_ids: [1], require_mention: true } });
      await context.close();
    });
  } finally {
    await browser.close();
    console.log(`Screenshots: ${output}`);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
