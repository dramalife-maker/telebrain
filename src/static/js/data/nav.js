function showDataSection(name) {
  dataSection = resolveView('data', name).section;
  for (const panel of document.querySelectorAll('[data-data-panel]')) panel.hidden = panel.dataset.dataPanel !== dataSection;
  for (const button of document.querySelectorAll('[data-data-section]')) {
    const selected = button.dataset.dataSection === dataSection;
    button.classList.toggle('active', selected);
    if (selected) button.setAttribute('aria-current', 'page');
    else button.removeAttribute('aria-current');
  }
  const loaders = { memory: refreshMemories, project: refreshProjects, session: refreshSessions };
  loaders[dataSection]().catch(() => toolLoadFailure(dataSection));
  writeView();
}
for (const button of document.querySelectorAll('[data-data-section]')) {
  button.addEventListener('click', () => showDataSection(button.dataset.dataSection));
}

