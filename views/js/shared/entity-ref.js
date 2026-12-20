// 實體編號的顯示：字母、連字號與整數（T-42）。表和 Go 的 domain/entityref 一致；entityRefTableText 與 Go 的
// entityref.Table() 輸出同一個字串，由測試比對。kind 是 todo、schedule、advice、followup、memory、project、studio、homeMessage 之一。
const ENTITY_REF_KINDS = {
  todo: { letter: 'T', name: '待辦' },
  schedule: { letter: 'S', name: '排程' },
  advice: { letter: 'A', name: '建議' },
  followup: { letter: 'F', name: 'followup' },
  memory: { letter: 'M', name: '記憶' },
  project: { letter: 'P', name: '專案' },
  studio: { letter: 'W', name: '工作室' },
  homeMessage: { letter: 'H', name: '主場訊息' },
};

function formatEntityRef(kind, id) {
  const entry = ENTITY_REF_KINDS[kind];
  if (!entry) throw new Error('沒有這種編號類型：' + kind);
  return entry.letter + '-' + id;
}

function entityRefTableText() {
  return Object.values(ENTITY_REF_KINDS).map(entry => entry.letter + ':' + entry.name).join(';');
}
