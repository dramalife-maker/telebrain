// 建議詳情的圖片：GET /api/inbox/advice/{id} 列出訊息 id，縮圖直接用原圖由瀏覽器縮放，點開放大。

// 上次讀到的圖片訊息 id，依建議 id；重畫詳情時先用它。
const advicePhotoIds = new Map();

function advicePhotoUrl(adviceId, messageId) {
  return `/api/inbox/advice/${adviceId}/images/${messageId}`;
}

function openAdvicePhoto(url, label) {
  const dialog = el('inbox-photo-dialog');
  const image = document.createElement('img');
  image.src = url;
  image.alt = label;
  dialog.querySelector('img')?.remove();
  dialog.appendChild(image);
  dialog.showModal();
}

function fillAdvicePhotos(section, adviceId) {
  const ids = advicePhotoIds.get(adviceId) || [];
  section.hidden = ids.length === 0;
  if (ids.length === 0) {
    section.replaceChildren();
    return;
  }
  const title = document.createElement('h3');
  title.className = 'inbox-section-title';
  title.textContent = '圖片';
  const list = document.createElement('div');
  list.className = 'inbox-photo-list';
  for (const messageId of ids) {
    const label = `訊息 ${messageId} 的圖片`;
    const url = advicePhotoUrl(adviceId, messageId);
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'inbox-photo-thumb';
    button.setAttribute('aria-label', '放大' + label);
    const image = document.createElement('img');
    image.src = url;
    image.alt = label;
    button.appendChild(image);
    button.addEventListener('click', () => openAdvicePhoto(url, label));
    list.appendChild(button);
  }
  section.replaceChildren(title, list);
}

// advicePhotoSection 是詳情裡的圖片段落；沒有圖片時保持隱藏。
function advicePhotoSection(adviceId) {
  const section = document.createElement('section');
  section.className = 'inbox-detail-section';
  section.setAttribute('aria-label', '圖片');
  fillAdvicePhotos(section, adviceId);
  refreshAdvicePhotos(section, adviceId);
  return section;
}

async function refreshAdvicePhotos(section, adviceId) {
  let body = null;
  try {
    const res = await fetch('/api/inbox/advice/' + adviceId);
    if (res.ok) body = await res.json();
  } catch (_) {}
  if (!body || !body.ok) return;
  const ids = (body.images || []).map(image => image.message_id);
  if (String(ids) === String(advicePhotoIds.get(adviceId) || [])) return;
  advicePhotoIds.set(adviceId, ids);
  if (section.isConnected) fillAdvicePhotos(section, adviceId);
}

el('inbox-photo-close').addEventListener('click', () => el('inbox-photo-dialog').close());
// 點在對話框本身（不是內容）就是點到背景
el('inbox-photo-dialog').addEventListener('click', event => {
  if (event.target === el('inbox-photo-dialog')) el('inbox-photo-dialog').close();
});
