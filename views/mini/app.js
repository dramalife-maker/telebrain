// 入口：頁籤、hash 路由、主題、回到前景時重抓。
const MINI_TABS = {
  cal: { label: '行事曆', icon: 'cal', show: () => miniCalendarShow() },
  todo: { label: '待辦', icon: 'todo', show: () => miniTodosShow() },
  inbox: { label: '收件匣', icon: 'inbox', show: () => miniInboxShow() },
};

let miniCurrentTab = '';
let miniHashWrites = 0;

function miniParseHash() {
  const [tab, id] = location.hash.replace(/^#/, '').split('/');
  return { tab: MINI_TABS[tab] ? tab : 'inbox', id: /^\d+$/.test(id || '') ? Number(id) : null };
}

// miniSetHash 把目前的頁籤與建議寫進網址的 hash（不放通行證）。
function miniSetHash(value) {
  if (location.hash === '#' + value) return;
  miniHashWrites++;
  location.hash = value;
}

function miniApplyTheme() {
  const webApp = miniWebApp();
  document.documentElement.dataset.scheme = (webApp && webApp.colorScheme) === 'dark' ? 'dark' : 'light';
}

function miniRenderTabs() {
  for (const button of document.querySelectorAll('.tabs [data-tab]')) {
    const tab = MINI_TABS[button.dataset.tab];
    if (button.children.length === 0) button.append(iconSvg(tab.icon), document.createTextNode(tab.label));
    const isActive = button.dataset.tab === miniCurrentTab;
    button.classList.toggle('on', isActive);
    if (isActive) button.setAttribute('aria-current', 'page');
    else button.removeAttribute('aria-current');
  }
}

async function miniShowTab(tab, adviceId) {
  while (miniLayers.length > 0) miniBack();
  miniCurrentTab = tab;
  miniRenderTabs();
  document.getElementById('mini-fab').hidden = tab !== 'todo';
  miniSetHash(tab);
  await MINI_TABS[tab].show();
  if (tab === 'inbox' && adviceId != null) await miniInboxOpen(adviceId);
}

// miniReloadCurrent 重抓目前的頁籤（操作後與回到前景時）。
function miniReloadCurrent() {
  if (miniSession.ended || !miniCurrentTab) return;
  MINI_TABS[miniCurrentTab].show();
}

async function miniBoot() {
  const webApp = miniWebApp();
  if (!webApp || !webApp.initData) {
    miniShowFatal('', '請從 Telegram 打開');
    return;
  }
  webApp.ready();
  webApp.expand();
  miniApplyTheme();
  webApp.onEvent('themeChanged', miniApplyTheme);
  webApp.BackButton.onClick(miniBack);
  for (const button of document.querySelectorAll('.tabs [data-tab]')) button.addEventListener('click', () => miniShowTab(button.dataset.tab));
  const fab = document.getElementById('mini-fab');
  fab.appendChild(iconSvg('plus'));
  fab.addEventListener('click', () => miniTodoSheet(null));
  document.getElementById('mini-scrim').addEventListener('click', miniCloseSheet);
  document.getElementById('mini-toast-undo').addEventListener('click', miniRunUndo);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState !== 'visible') return;
    miniEnsureFresh();
    miniReloadCurrent();
  });
  window.addEventListener('hashchange', () => {
    if (miniHashWrites > 0) {
      miniHashWrites--;
      return;
    }
    const route = miniParseHash();
    if (route.tab !== miniCurrentTab || route.id == null) miniShowTab(route.tab, route.id);
    else miniInboxOpen(route.id);
  });

  if (!await miniStartSession(webApp.initData)) {
    miniShowFatal('驗證失敗', MINI_FATAL_TEXT);
    return;
  }
  const route = miniParseHash();
  miniRenderTabs();
  miniInboxLoad().catch(() => {});
  await miniShowTab(route.tab, route.id);
}

miniBoot();
