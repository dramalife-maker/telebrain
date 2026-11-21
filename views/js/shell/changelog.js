const CHANGELOG_SEEN_KEY = 'telebrain.changelog.seenVersion';
let changelogRunningVersion = null;
let changelogFocusReturn = null;

function syncChangelogIndicator(version) {
  changelogRunningVersion = version == null ? null : String(version);
  const btn = el('runtime-info');
  if (!btn) return;
  const seen = localStorage.getItem(CHANGELOG_SEEN_KEY);
  const unseen = !changelogRunningVersion || seen !== changelogRunningVersion;
  btn.dataset.unseen = unseen ? '1' : '0';
  btn.setAttribute('aria-label', unseen ? '更新紀錄，有新版本' : '更新紀錄');
}

function appendChangelogItemText(container, text) {
  const parts = String(text).split(/`([^`]+)`/);
  for (let i = 0; i < parts.length; i++) {
    if (!parts[i]) continue;
    if (i % 2 === 1) {
      const code = document.createElement('code');
      code.textContent = parts[i];
      container.appendChild(code);
    } else {
      container.appendChild(document.createTextNode(parts[i]));
    }
  }
}

function renderChangelogBody(data) {
  const body = el('changelog-body');
  body.replaceChildren();
  const releases = Array.isArray(data && data.releases) ? data.releases : [];
  if (releases.length === 0) {
    body.textContent = '無法載入更新紀錄';
    return;
  }
  const current = data.current_version != null ? String(data.current_version) : '';
  let expandIndex = releases.findIndex(r => String(r.version) === current);
  if (expandIndex < 0) expandIndex = 0;
  for (let i = 0; i < releases.length; i++) {
    const release = releases[i];
    const details = document.createElement('details');
    details.className = 'changelog-release';
    if (i === expandIndex) details.open = true;
    const summary = document.createElement('summary');
    let label = 'v' + release.version;
    if (release.date) label += ' · ' + release.date;
    summary.textContent = label;
    details.appendChild(summary);
    const sections = Array.isArray(release.sections) ? release.sections : [];
    for (const section of sections) {
      const sectionEl = document.createElement('div');
      sectionEl.className = 'changelog-section';
      const title = document.createElement('h3');
      title.textContent = section.title || '';
      sectionEl.appendChild(title);
      const list = document.createElement('ul');
      for (const item of section.items || []) {
        const li = document.createElement('li');
        appendChangelogItemText(li, item);
        list.appendChild(li);
      }
      sectionEl.appendChild(list);
      details.appendChild(sectionEl);
    }
    body.appendChild(details);
  }
}

function markChangelogSeen() {
  if (!changelogRunningVersion) return;
  localStorage.setItem(CHANGELOG_SEEN_KEY, changelogRunningVersion);
  syncChangelogIndicator(changelogRunningVersion);
}

async function openChangelogDialog() {
  const overlay = el('changelog-overlay');
  const dialog = el('changelog-dialog');
  const body = el('changelog-body');
  if (!overlay || !dialog || !body) return;
  changelogFocusReturn = document.activeElement;
  markChangelogSeen();
  body.replaceChildren();
  body.textContent = '載入中…';
  overlay.hidden = false;
  const shell = document.querySelector('.shell');
  if (shell) shell.inert = true;
  const closeBtn = el('changelog-close');
  if (closeBtn) closeBtn.focus();
  try {
    const res = await fetch('/api/changelog');
    if (!res.ok) throw new Error('changelog http ' + res.status);
    const data = await res.json();
    if (!overlay.hidden) renderChangelogBody(data);
  } catch (_) {
    if (!overlay.hidden) {
      body.replaceChildren();
      body.textContent = '無法載入更新紀錄';
    }
  }
}

function closeChangelogDialog() {
  const overlay = el('changelog-overlay');
  if (!overlay || overlay.hidden) return;
  overlay.hidden = true;
  const shell = document.querySelector('.shell');
  if (shell) shell.inert = false;
  const target = changelogFocusReturn;
  changelogFocusReturn = null;
  if (target && target.isConnected && typeof target.focus === 'function') {
    target.focus();
  } else {
    const btn = el('runtime-info');
    if (btn) btn.focus();
  }
}

const runtimeInfoBtn = el('runtime-info');
if (runtimeInfoBtn) {
  runtimeInfoBtn.addEventListener('click', () => {
    openChangelogDialog();
  });
}

const changelogCloseBtn = el('changelog-close');
if (changelogCloseBtn) {
  changelogCloseBtn.addEventListener('click', () => {
    closeChangelogDialog();
  });
}

const changelogOverlay = el('changelog-overlay');
if (changelogOverlay) {
  changelogOverlay.addEventListener('click', event => {
    if (event.target === changelogOverlay) closeChangelogDialog();
  });
  changelogOverlay.addEventListener('keydown', event => {
    if (event.key === 'Escape') {
      event.preventDefault();
      closeChangelogDialog();
    }
  });
}
