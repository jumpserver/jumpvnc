// Ranges follow the displayed order, including the active sort and filter.
export function clickSelection(ids, selected, anchor, id, extend, toggle) {
  if (extend && ids.includes(anchor)) {
    const a = ids.indexOf(anchor), b = ids.indexOf(id);
    const range = ids.slice(Math.min(a, b), Math.max(a, b) + 1);
    return new Set(toggle ? [...selected, ...range] : range);
  }
  if (!toggle) return new Set([id]);
  const next = new Set(selected);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  return next;
}

export function connectionMenuPosition(bounds, trigger, { width, height }) {
  const gap = 4;
  const below = trigger.bottom + gap;
  return {
    left: Math.max(bounds.left + gap, trigger.right - width),
    top: below + height <= bounds.bottom ? below : trigger.top - gap - height,
  };
}

export function bindSelection(content, { changed, open, remove, contextMenu }) {
  const box = document.getElementById('selection-box');
  let entries = [], ids = [], selected = new Set(), anchor;
  let drag, frame, suppressClick = false;
  const toggleKey = e => e.metaKey || (window.mygo?.platform !== 'darwin' && e.ctrlKey);
  const cardView = () => !document.getElementById('servers').hidden;
  const action = target => target.closest('.card-actions, .error-banner, .empty-state, thead');
  const entryAt = target => target.closest('[data-server-id]');

  function paint(next) {
    selected = next;
    for (const entry of entries) {
      const active = selected.has(entry.dataset.serverId);
      entry.classList.toggle('is-selected', active);
      entry.querySelector('.server-open').setAttribute('aria-pressed', String(active));
    }
    changed(selected);
  }
  function clear() {
    anchor = undefined;
    paint(new Set());
  }
  function choose(entry, event) {
    const id = entry.dataset.serverId;
    paint(clickSelection(ids, selected, anchor, id, event.shiftKey, toggleKey(event)));
    if (!event.shiftKey || !anchor) anchor = id;
    entry.querySelector('.server-open').focus({ preventScroll: true });
    entry.scrollIntoView({ block: 'nearest' });
  }

  function selectOnly(entry) {
    anchor = entry.dataset.serverId;
    paint(new Set([anchor]));
    entry.scrollIntoView({ block: 'nearest' });
  }
  function showMenu(entry, x, y) {
    endDrag(true);
    const id = entry.dataset.serverId;
    if (!selected.has(id)) selectOnly(entry);
    entry.querySelector('.server-open').focus({ preventScroll: true });
    contextMenu([...selected], x, y);
  }
  content.addEventListener('contextmenu', event => {
    const entry = entryAt(event.target);
    if (!entry || event.target.closest('.menu-items')) return;
    event.preventDefault();
    showMenu(entry, event.clientX, event.clientY);
  });

  content.addEventListener('click', event => {
    if (suppressClick || action(event.target)) return;
    const entry = entryAt(event.target);
    if (entry) choose(entry, event);
    else clear();
  });
  content.addEventListener('dblclick', event => {
    const entry = entryAt(event.target);
    if (entry && !suppressClick && !action(event.target) && !event.shiftKey && !toggleKey(event)) {
      open(entry.dataset.serverId);
    }
  });
  content.addEventListener('keydown', event => {
    if (action(event.target) || event.altKey) return;
    const entry = entryAt(event.target);
    if (entry && (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10'))) {
      const rect = entry.getBoundingClientRect();
      showMenu(entry, rect.left + 12, rect.top + rect.height / 2);
    } else if (event.key === 'Escape') {
      if (drag) endDrag(true);
      else clear();
    } else if (toggleKey(event) && event.key.toLowerCase() === 'a') {
      paint(new Set(ids));
      anchor ??= ids[0];
    } else if (selected.size && ['Delete', 'Backspace'].includes(event.key)) {
      remove([...selected]);
    } else if (entry && event.key === 'Enter') {
      if (!event.repeat) open(entry.dataset.serverId);
    } else if (entry && event.key === ' ') {
      choose(entry, event);
    } else if (entry && ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key)) {
      const columns = cardView() ? getComputedStyle(entry.parentNode).gridTemplateColumns.split(' ').length : 1;
      const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -columns, ArrowDown: columns }[event.key];
      const index = entries.indexOf(entry);
      const next = entries[Math.max(0, Math.min(entries.length - 1, index + step))];
      anchor ??= entry.dataset.serverId;
      choose(next, event);
    } else return;
    event.preventDefault();
  });

  // Keep the origin in scrollable content coordinates while the pointer leaves a card.
  function draw() {
    if (!drag?.active) return;
    const bounds = content.getBoundingClientRect();
    const x = Math.max(0, Math.min(content.clientWidth, drag.x - bounds.left));
    const y = Math.max(0, Math.min(content.clientHeight, drag.y - bounds.top)) + content.scrollTop;
    const left = Math.min(drag.startX, x), top = Math.min(drag.startY, y);
    const right = Math.max(drag.startX, x), bottom = Math.max(drag.startY, y);
    Object.assign(box.style, { left: left + 'px', top: top + 'px', width: (right - left) + 'px', height: (bottom - top) + 'px' });
    const next = new Set(drag.additive ? drag.before : []);
    for (const entry of entries) {
      const rect = entry.getBoundingClientRect();
      if (rect.right > left + bounds.left && rect.left < right + bounds.left &&
          rect.bottom > top + bounds.top - content.scrollTop && rect.top < bottom + bounds.top - content.scrollTop) {
        next.add(entry.dataset.serverId);
      }
    }
    paint(next);
  }
  function track() {
    frame = 0;
    if (!drag?.active) return;
    const rect = content.getBoundingClientRect();
    const distance = drag.y < rect.top + 24 ? -12 : drag.y > rect.bottom - 24 ? 12 : 0;
    const previous = content.scrollTop;
    content.scrollTop += distance;
    draw();
    if (previous !== content.scrollTop) frame = requestAnimationFrame(track);
  }
  content.addEventListener('pointerdown', event => {
    suppressClick = false;
    if (event.pointerType !== 'mouse' || event.button !== 0 || !cardView() || !entries.length || action(event.target)) return;
    const rect = content.getBoundingClientRect();
    if (event.clientX >= rect.left + content.clientWidth) return;
    drag = { id: event.pointerId, startX: event.clientX - rect.left, startY: event.clientY - rect.top + content.scrollTop,
      originX: event.clientX, originY: event.clientY, before: selected, additive: toggleKey(event) || event.shiftKey };
  });
  window.addEventListener('pointermove', event => {
    if (!drag || drag.id !== event.pointerId) return;
    if (!drag.active) {
      if (Math.hypot(event.clientX - drag.originX, event.clientY - drag.originY) < 5) return;
      drag.active = true;
      content.setPointerCapture(event.pointerId);
      content.focus({ preventScroll: true });
      box.hidden = false;
    }
    drag.x = event.clientX;
    drag.y = event.clientY;
    if (!frame) frame = requestAnimationFrame(track);
  });
  function endDrag(cancel) {
    if (!drag) return;
    if (drag.active) {
      suppressClick = true;
      if (cancel) paint(drag.before);
      else {
        draw();
        anchor = selected.values().next().value;
      }
      if (content.hasPointerCapture(drag.id)) content.releasePointerCapture(drag.id);
    }
    drag = undefined;
    cancelAnimationFrame(frame);
    frame = 0;
    box.hidden = true;
  }
  window.addEventListener('pointerup', event => {
    if (drag?.id !== event.pointerId) return;
    drag.x = event.clientX;
    drag.y = event.clientY;
    endDrag(false);
  });
  window.addEventListener('pointercancel', () => endDrag(true));
  window.addEventListener('blur', () => endDrag(true));
  return {
    clear,
    selectOnly,
    select(id) {
      const entry = entries[ids.indexOf(id)];
      if (!entry) return;
      choose(entry, {});
    },
    refresh() {
      endDrag(true);
      entries = [...content.querySelectorAll('[data-server-id]')];
      ids = entries.map(entry => entry.dataset.serverId);
      if (!ids.includes(anchor)) anchor = undefined;
      paint(new Set(ids.filter(id => selected.has(id))));
    },
  };
}
