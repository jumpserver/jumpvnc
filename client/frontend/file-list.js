import { getLocale, t } from './i18n.js';
import { setFileName } from './file-location.js';

const rowHeight = 35;

// Keep an extra screen of rows on either side without mounting the entire directory.
export function fileWindow(count, scrollTop, height) {
  const page = Math.max(1, Math.ceil(height / rowHeight));
  const first = Math.max(0, Math.min(count - 1, Math.floor(scrollTop / rowHeight)));
  return [Math.max(0, first - page), Math.min(count, first + 2 * page + 1)];
}

export function sortFiles(entries, field, descending) {
  const names = new Intl.Collator(getLocale(), { numeric: true, sensitivity: 'base' });
  const direction = descending ? -1 : 1;
  entries.sort((a, b) => {
    if (a.dir !== b.dir) return a.dir ? -1 : 1;
    if (field !== 'name' && !(a.dir && field === 'size')) {
      const delta = a[field] - b[field];
      if (delta) return direction * delta;
    }
    const order = names.compare(a.name, b.name) || a.name.localeCompare(b.name);
    return field === 'name' ? direction * order : order;
  });
}

export function filterFiles(entries, query) {
  const term = query.toLowerCase();
  return term ? entries.filter(entry => entry.name.toLowerCase().includes(term)) : entries;
}

const selectable = entry => entry.regular || entry.dir;

// Selection belongs to filenames, not the checkboxes currently in the viewport.
export function selectAllFiles(matches, selected, checked) {
  for (const entry of matches) {
    if (!selectable(entry)) continue;
    if (checked) selected.add(entry.name);
    else selected.delete(entry.name);
  }
}

// A filtered download never includes hidden matches from an earlier search.
export function fileSelection(matches, selected) {
  let total = 0, folders = 0;
  const names = [];
  for (const entry of matches) {
    if (!selectable(entry)) continue;
    total++;
    if (!selected.has(entry.name)) continue;
    if (entry.dir) folders++;
    names.push(entry.name);
  }
  return { total, folders, names };
}

function selectionLabel(folders, files) {
  if (!folders) return t('viewer.files.selectedFiles', { files });
  if (!files) return t('viewer.files.selectedFolders', { folders });
  return t('viewer.files.selectedBoth', { folders, files });
}

function modifiedTime(seconds) {
  const time = document.createElement('span');
  time.className = 'file-modified';
  if (!seconds) {
    time.textContent = '—';
    return time;
  }
  const date = new Date(seconds * 1000);
  const two = n => String(n).padStart(2, '0');
  const day = date.getFullYear() + '-' + two(date.getMonth() + 1) + '-' + two(date.getDate());
  const clock = document.createElement('span');
  clock.textContent = ' ' + two(date.getHours()) + ':' + two(date.getMinutes());
  time.title = day + clock.textContent + ':' + two(date.getSeconds());
  time.append(day, clock);
  return time;
}

function bindResize(panel, handle) {
  const min = Number(handle.getAttribute('aria-valuemin'));
  const max = Number(handle.getAttribute('aria-valuemax'));
  let drag;
  function resize(width) {
    const limit = Math.max(min, Math.min(max, Math.floor(innerWidth * 0.65)));
    const value = Math.max(min, Math.min(limit, Math.round(width)));
    handle.setAttribute('aria-valuemax', limit);
    handle.setAttribute('aria-valuenow', value);
    panel.style.setProperty('--files-width', value + 'px');
  }
  handle.addEventListener('pointerdown', event => {
    if (!event.isPrimary || event.button !== 0) return;
    drag = { id: event.pointerId, x: event.clientX, width: panel.offsetWidth };
    handle.setPointerCapture(event.pointerId);
  });
  handle.addEventListener('pointermove', event => {
    if (drag?.id === event.pointerId) resize(drag.width + drag.x - event.clientX);
  });
  handle.addEventListener('lostpointercapture', () => { drag = undefined; });
  handle.addEventListener('dblclick', () => resize(min));
  handle.addEventListener('keydown', event => {
    const width = panel.offsetWidth;
    const next = { ArrowLeft: width + 20, ArrowRight: width - 20, Home: min, End: max }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    resize(next);
  });
  window.addEventListener('resize', () => resize(Number(handle.getAttribute('aria-valuenow'))));
  resize(min);
}

export function fileList($, { open, download, formatSize, changed }) {
  const panel = $('files-panel');
  bindResize(panel, $('files-resize'));
  const list = $('file-list');
  const search = $('file-search');
  const count = $('file-count');
  const all = $('select-all-files');
  const headers = panel.querySelectorAll('[data-sort]');
  const rows = document.createElement('div');
  const selected = new Set();
  const pendingSelection = new Map();
  let entries = [], matches = [], names = [];
  let start = 0, end = 0;
  let field = 'name', descending = false;
  let ready = false;
  list.style.setProperty('--row-height', rowHeight + 'px');

  function syncSelection() {
    const selection = fileSelection(all.hidden ? [] : matches, selected);
    names = selection.names;
    all.disabled = !selection.total;
    all.checked = names.length > 0 && names.length === selection.total;
    all.indeterminate = names.length > 0 && !all.checked;
    if (!ready) count.textContent = '';
    else if (names.length) count.textContent = selectionLabel(selection.folders, names.length - selection.folders);
    else count.textContent = search.value
      ? t('viewer.files.matches', { shown: matches.length, count: entries.length })
      : t('viewer.files.items', { count: entries.length });
  }

  function rowFor(entry) {
    const showCheckbox = selectable(entry) && !all.hidden;
    const row = document.createElement(showCheckbox && !entry.dir ? 'label' : 'div');
    row.className = 'file-row';
    row.title = entry.name;
    const main = document.createElement('span');
    main.className = 'file-main';
    if (showCheckbox) {
      const box = document.createElement('input');
      box.type = 'checkbox';
      box.value = entry.name;
      box.checked = selected.has(entry.name);
      if (entry.dir) {
        box.setAttribute('aria-label', t('viewer.files.selectFolder', { name: entry.name }));
      } else {
        row.addEventListener('dblclick', () => download([entry.name]));
      }
      main.append(box);
    }
    const icon = document.createElement('span');
    icon.className = 'file-icon' + (entry.dir ? ' folder' : '');
    icon.setAttribute('aria-hidden', 'true');
    const name = document.createElement('span');
    name.className = 'file-name';
    setFileName(name, entry.name);
    if (entry.dir) {
      const folder = document.createElement('button');
      folder.type = 'button';
      folder.className = 'file-main open-folder';
      folder.setAttribute('aria-label', entry.name);
      folder.append(icon, name);
      folder.addEventListener('click', () => open(entry.name));
      main.append(folder);
    } else {
      main.append(icon, name);
    }
    const size = document.createElement('span');
    size.className = 'file-size';
    size.textContent = entry.dir ? '—' : formatSize(entry.size);
    row.append(main, size, modifiedTime(entry.modified));
    return row;
  }

  function renderWindow() {
    if (!matches.length || !list.clientHeight) return;
    const [first, last] = fileWindow(matches.length, list.scrollTop, list.clientHeight);
    if (first === start && last === end) return;
    // Keep overlapping rows in place so scrolling doesn't reset keyboard focus.
    while (start < first && start < end) {
      rows.firstChild.remove();
      start++;
    }
    while (end > last && end > start) {
      rows.lastChild.remove();
      end--;
    }
    if (start === end) start = end = first;
    while (start > first) rows.prepend(rowFor(matches[--start]));
    while (end < last) rows.append(rowFor(matches[end++]));
    rows.style.paddingBlock = start * rowHeight + 'px ' + (matches.length - end) * rowHeight + 'px';
  }

  function message(text) {
    const p = document.createElement('p');
    p.className = 'list-message';
    p.textContent = text;
    list.replaceChildren(p);
  }

  function filter() {
    if (!ready) return;
    matches = filterFiles(entries, search.value);
    start = end = 0;
    rows.replaceChildren();
    list.scrollTop = 0;
    if (matches.length) {
      list.replaceChildren(rows);
      renderWindow();
    } else {
      message(search.value ? t('viewer.files.noMatches') : t('viewer.files.empty'));
    }
    syncSelection();
    changed();
  }

  function sort() {
    for (const button of headers) {
      if (button.dataset.sort === field) {
        button.dataset.order = descending ? 'desc' : 'asc';
        const column = button.textContent;
        button.setAttribute('aria-label', descending
          ? t('viewer.files.descending', { column }) : t('viewer.files.ascending', { column }));
      } else {
        delete button.dataset.order;
        button.removeAttribute('aria-label');
      }
    }
    sortFiles(entries, field, descending);
    filter();
  }

  for (const button of headers) button.addEventListener('click', () => {
    const next = button.dataset.sort;
    descending = field === next ? !descending : next !== 'name';
    field = next;
    sort();
  });
  search.addEventListener('input', filter);
  list.addEventListener('scroll', renderWindow);
  new ResizeObserver(renderWindow).observe(list);
  list.addEventListener('change', ({ target }) => {
    if (target.checked) selected.add(target.value);
    else selected.delete(target.value);
    syncSelection();
    changed();
  });
  all.addEventListener('change', () => {
    selectAllFiles(matches, selected, all.checked);
    for (const box of rows.querySelectorAll('input')) box.checked = all.checked;
    syncSelection();
    changed();
  });

  return {
    get ready() { return ready; },
    get selected() { return names; },
    hasName(name) { return entries.some(entry => entry.name === name); },
    reset(text, clearSearch = true) {
      if (clearSearch) {
        search.value = '';
        pendingSelection.clear();
      } else if (selected.size) {
        // Keep checks across retries, including entries hidden by the current search.
        for (const entry of entries) {
          if (selected.has(entry.name)) pendingSelection.set(entry.name, Boolean(entry.dir));
        }
      }
      ready = false;
      entries = matches = [];
      selected.clear();
      rows.replaceChildren();
      message(text);
      syncSelection();
    },
    show(items, canDownload, createdFolder) {
      if (pendingSelection.size) {
        for (const entry of items) {
          if (selectable(entry) && pendingSelection.get(entry.name) === Boolean(entry.dir)) selected.add(entry.name);
        }
        pendingSelection.clear();
      }
      ready = true;
      all.hidden = !canDownload;
      entries = items;
      if (createdFolder && !createdFolder.toLowerCase().includes(search.value.toLowerCase())) search.value = '';
      sort();
      if (createdFolder) {
        const index = matches.findIndex(entry => entry.dir && entry.name === createdFolder);
        if ((index + 1) * rowHeight > list.clientHeight) list.scrollTop = index * rowHeight;
      }
    },
    allowDownload(allowed) {
      const hidden = !allowed;
      if (!ready || all.hidden === hidden) return;
      all.hidden = hidden;
      filter();
    },
    clearSearch() {
      if (document.activeElement !== search || !search.value) return false;
      search.value = '';
      filter();
      return true;
    },
  };
}
