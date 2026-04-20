const state = {
  entries: [],
  selectedId: null,
  search: '',
  withinDays: 365,
};

const els = {
  search: document.getElementById('search'),
  filters: Array.from(document.querySelectorAll('#filters .chip')),
  historyList: document.getElementById('historyList'),
  entryCount: document.getElementById('entryCount'),
  selectedTime: document.getElementById('selectedTime'),
  previewContent: document.getElementById('previewContent'),
  copyEntry: document.getElementById('copyEntry'),
  deleteEntry: document.getElementById('deleteEntry'),
  clearEntries: document.getElementById('clearEntries'),
  togglePause: document.getElementById('togglePause'),
  toggleAutoStart: document.getElementById('toggleAutoStart'),
  dataDir: document.getElementById('dataDir'),
  applyDir: document.getElementById('applyDir'),
  openDir: document.getElementById('openDir'),
  status: document.getElementById('status'),
};

function appApi() {
  return window.go.main.DesktopApp;
}

async function bootstrap() {
  bindEvents();
  const initial = await appApi().Bootstrap();
  applyState(initial, false);

  if (window.runtime?.EventsOn) {
    window.runtime.EventsOn('history:state', payload => {
      applyState(payload, true);
    });
  }
}

function bindEvents() {
  els.search.addEventListener('input', debounce(async event => {
    state.search = event.target.value;
    const next = await appApi().QueryHistory(state.search, state.withinDays);
    applyState(next, false);
  }, 150));

  els.filters.forEach(button => {
    button.addEventListener('click', async () => {
      state.withinDays = Number(button.dataset.days);
      syncFilters();
      const next = await appApi().QueryHistory(state.search, state.withinDays);
      applyState(next, false);
    });
  });

  els.copyEntry.addEventListener('click', async () => {
    if (!state.selectedId) return;
    await invoke(() => appApi().CopyEntry(state.selectedId));
  });

  els.deleteEntry.addEventListener('click', async () => {
    if (!state.selectedId) return;
    await invoke(() => appApi().DeleteEntry(state.selectedId));
  });

  els.clearEntries.addEventListener('click', async () => {
    if (!confirm('确定清空全部记录？')) return;
    await invoke(() => appApi().ClearEntries());
  });

  els.togglePause.addEventListener('click', async () => {
    const next = await appApi().TogglePaused();
    applyState(next, true);
  });

  els.toggleAutoStart.addEventListener('click', async () => {
    const original = els.toggleAutoStart.textContent;
    els.toggleAutoStart.disabled = true;
    els.toggleAutoStart.textContent = '处理中';
    els.status.textContent = '> updating autostart';
    try {
      await invoke(() => appApi().ToggleAutoStart());
    } finally {
      els.toggleAutoStart.disabled = false;
      if (els.toggleAutoStart.textContent === '处理中') {
        els.toggleAutoStart.textContent = original;
      }
    }
  });

  els.applyDir.addEventListener('click', async () => {
    await invoke(() => appApi().UpdateDataDir(els.dataDir.value));
  });

  els.openDir.addEventListener('click', async () => {
    await invoke(() => appApi().OpenDataDir());
  });
}

async function invoke(fn) {
  try {
    const next = await fn();
    if (next && typeof next === 'object' && Array.isArray(next.entries)) {
      applyState(next, true);
    }
  } catch (error) {
    const message = typeof error === 'string' ? error : error?.message || String(error);
    els.status.textContent = `> error: ${message}`;
  }
}

function applyState(next, preserveSelection) {
  state.entries = next.entries || [];
  state.search = next.search ?? state.search;
  state.withinDays = next.withinDays ?? state.withinDays;

  els.search.value = state.search;
  els.dataDir.value = next.dataDir || '';
  els.dataDir.disabled = Boolean(next.dataDirOverridden);
  els.applyDir.disabled = Boolean(next.dataDirOverridden);
  els.status.textContent = next.status || '> ready';
  els.togglePause.textContent = next.paused ? '恢复' : '暂停';
  els.toggleAutoStart.textContent = next.autoStartEnabled ? '已开启' : '已关闭';

  syncFilters();

  const hasSelected = preserveSelection && state.entries.some(entry => entry.id === state.selectedId);
  if (!hasSelected) {
    state.selectedId = state.entries[0]?.id || null;
  }

  renderHistory();
  renderPreview();
}

function syncFilters() {
  els.filters.forEach(button => {
    button.classList.toggle('active', Number(button.dataset.days) === Number(state.withinDays));
  });
}

function renderHistory() {
  els.historyList.innerHTML = '';
  els.entryCount.textContent = `${state.entries.length} records`;

  if (state.entries.length === 0) {
    const empty = document.createElement('div');
    empty.className = 'empty';
    empty.textContent = '还没有捕获到记录';
    els.historyList.appendChild(empty);
    return;
  }

  state.entries.forEach(entry => {
    const button = document.createElement('button');
    button.className = 'entry';
    if (entry.id === state.selectedId) button.classList.add('active');
    button.innerHTML = `
      <span class="entry-time">${entry.capturedAt}</span>
      <span class="entry-preview">${escapeHtml(entry.preview)}</span>
    `;
    button.addEventListener('click', () => {
      state.selectedId = entry.id;
      renderHistory();
      renderPreview();
    });
    els.historyList.appendChild(button);
  });
}

function renderPreview() {
  const entry = state.entries.find(item => item.id === state.selectedId);
  if (!entry) {
    els.selectedTime.textContent = '未选中';
    els.previewContent.textContent = '选择一条记录后在这里查看完整内容。';
    els.copyEntry.disabled = true;
    els.deleteEntry.disabled = true;
    return;
  }

  els.selectedTime.textContent = entry.capturedAt;
  els.previewContent.textContent = entry.content;
  els.copyEntry.disabled = false;
  els.deleteEntry.disabled = false;
}

function escapeHtml(value) {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function debounce(fn, wait) {
  let timer = null;
  return (...args) => {
    clearTimeout(timer);
    timer = setTimeout(() => fn(...args), wait);
  };
}

bootstrap().catch(error => {
  els.status.textContent = `> boot failed: ${error?.message || error}`;
});
