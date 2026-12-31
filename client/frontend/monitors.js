import { t } from './i18n.js';
import { screenPoint } from './monitor-layout.js';

export function monitorControls($, call, toolbar, display, foreground) {
  const toggle = $('monitors-toggle'), missing = $('monitor-missing');
  const list = $('monitor-list'), map = $('monitor-map');
  let desktop, session, revision = 0, active;
  const children = new Map();
  const numbers = new Map();

  function select(id) {
    display.stopPan();
    desktop.selectMonitor(id);
    toolbar.close();
    render();
    display.focus();
  }
  $('monitor-all').onclick = $('monitor-recover').onclick = () => select();

  function relocalize() {
    if (!desktop || toggle.hidden) return;
    $('monitor-value').textContent = desktop.monitorMissing ? '—' : t('viewer.monitors.all');
    desktop.monitors.forEach((screen, i) => {
      const n = numbers.get(screen.id);
      const name = t('viewer.monitors.screen', { n });
      if (desktop.selectedMonitor?.id === screen.id) $('monitor-value').textContent = name;
      const row = list.children[i];
      row.querySelector('.choice span span').textContent = name + (i ? '' : ' · ' + t('viewer.monitors.primary'));
      const open = row.querySelector('.monitor-open');
      open.title = t('viewer.monitors.open', { n });
      open.setAttribute('aria-label', open.title);
    });
  }

  function render() {
    const screens = desktop?.monitors || [];
    const selected = desktop?.selectedMonitor;
    const removed = !!desktop?.monitorMissing;
    toggle.hidden = screens.length < 2 && !removed && !selected;
    missing.hidden = !removed;
    $('vnc-screen').inert = removed;
    $('vnc-screen').style.visibility = removed ? 'hidden' : '';
    list.replaceChildren();
    map.replaceChildren();
    // Keep the window title and map in agreement if the primary changes.
    for (const id of numbers.keys()) {
      if (!children.has(id) && !screens.some(s => s.id === id)) numbers.delete(id);
    }
    if (toggle.hidden) return toolbar.refresh();
    $('monitor-all').setAttribute('aria-pressed', String(!selected && !removed));
    const scale = Math.min(192 / desktop._fbWidth, 80 / desktop._fbHeight);
    const used = new Set(numbers.values());
    let next = 1;
    screens.forEach(screen => {
      if (!numbers.has(screen.id)) {
        while (used.has(next)) next++;
        numbers.set(screen.id, next++);
      }
      const n = numbers.get(screen.id);
      const current = selected?.id === screen.id;
      const tile = document.createElement('span');
      tile.classList.toggle('selected', current || (!selected && !removed));
      tile.textContent = n;
      Object.assign(tile.style, {
        left: 'calc(50% + ' + (screen.x - desktop._fbWidth / 2) * scale + 'px)',
        top: 'calc(50% + ' + (screen.y - desktop._fbHeight / 2) * scale + 'px)',
        width: screen.width * scale + 'px', height: screen.height * scale + 'px',
      });
      tile.onclick = () => select(screen.id);
      map.append(tile);
      const row = $('monitor-row').content.firstElementChild.cloneNode(true);
      const button = row.querySelector('.choice');
      button.setAttribute('aria-pressed', String(current));
      button.querySelector('small').textContent = screen.width + ' × ' + screen.height;
      button.onclick = () => select(screen.id);
      const open = row.querySelector('.monitor-open');
      open.onclick = async () => {
        toolbar.close();
        const id = session;
        try {
          await call('OpenMonitor', id, screen.id, t('viewer.monitors.screen', { n }));
          const view = children.get(screen.id);
          if (session === id && view?.removed) {
            view.removed = false;
            refresh(view);
          }
        } catch {
          if (session === id) window.alert(t('viewer.monitors.failed'));
        }
      };
      list.append(row);
    });
    relocalize();
    toolbar.refresh();
  }

  function release() {
    if (!active) return;
    if (active.buttons) desktop.monitorPointer(active.x, active.y, 0);
    active.buttons = 0;
    desktop._keyboard._allKeysUp();
    active = null;
  }

  // Only the owner decodes RFB. A child acknowledges each image after drawing
  // it, so a slow window can never queue an unbounded sequence of snapshots.
  function refresh(view) {
    if (view.busy || !view.dirty || view.removed || children.get(view.id) !== view) return;
    const screen = desktop.monitors.find(s => s.id === view.id);
    if (!screen) {
      view.removed = true;
      call('MonitorFrame', session, view.id, revision + ':removed').catch(() => close(view));
      return;
    }
    const epoch = revision;
    view.dirty = false;
    view.busy = true;
    const canvas = view.canvas;
    const { x, y, width, height } = screen;
    if (canvas.width !== width || canvas.height !== height) {
      canvas.width = width;
      canvas.height = height;
    }
    canvas.getContext('2d').drawImage(desktop._display._backbuffer, x, y, width, height, 0, 0, width, height);
    canvas.toBlob(blob => {
      if (revision !== epoch || children.get(view.id) !== view) return;
      if (!blob) { view.busy = false; return; }
      const reader = new FileReader();
      reader.onerror = () => { view.busy = false; };
      reader.onload = () => {
        if (revision !== epoch || children.get(view.id) !== view) return;
        call('MonitorFrame', session, view.id, epoch + ':' + reader.result).catch(() => close(view));
      };
      reader.readAsDataURL(blob);
    }, 'image/jpeg', 0.94);
  }

  function close(view) {
    if (children.get(view.id) !== view) return;
    if (active === view) release();
    children.delete(view.id);
    desktop.setForeground(foreground() || children.size > 0);
  }

  window.mygo.on('monitor-input', event => {
    if (!desktop || event.session !== session) return;
    const id = event.screen;
    let view = children.get(id);
    if (event.data === 'ready') {
      if (view) close(view);
      view = { id, canvas: document.createElement('canvas'), dirty: true };
      children.set(id, view);
      desktop.setForeground(true);
      refresh(view);
      return;
    }
    if (!view) return;
    if (event.data === 'closed') return close(view);
    if (event.data === 'blur') {
      if (view === active) release();
      return;
    }
    let input;
    try { input = JSON.parse(event.data); } catch { return; }
    if (!Array.isArray(input)) return;
    const [epoch, kind, ...args] = input;
    if (epoch !== revision || view.removed) return;
    if (kind === 'drawn') {
      view.busy = false;
      refresh(view);
      return;
    }
    if (desktop.viewOnly) return;
    const screen = desktop.monitors.find(s => s.id === id);
    if (!screen) return;
    if (kind === 'focus') {
      release();
      desktop.releaseDesktopInput();
      active = view;
    }
    if (active !== view) return;
    if (kind === 'key') {
      const [sym, code, down] = args;
      if ((sym != null && !Number.isInteger(sym)) || typeof code !== 'string' || typeof down !== 'boolean') return;
      desktop._keyboard._sendKeyEvent(...args);
    } else if (kind === 'pointer' || kind === 'move') {
      const [x, y, buttons] = args;
      const pos = screenPoint(screen, x, y);
      if (!pos || !Number.isInteger(buttons) || buttons < 0 || buttons > 127) return;
      Object.assign(view, pos, { buttons });
      desktop.monitorPointer(pos.x, pos.y, buttons);
    }
  });

  function layoutChanged() {
    revision++;
    release();
    for (const view of children.values()) {
      view.busy = false;
      view.dirty = true;
      refresh(view);
    }
    render();
  }

  function attach(rfb, id) {
    if (desktop) {
      release();
      desktop.onMonitorLayout = null;
      desktop._canvas.removeEventListener('focus', release);
      children.clear();
      numbers.clear();
    }
    desktop = rfb;
    session = id;
    if (rfb) {
      rfb.onMonitorLayout = layoutChanged;
      rfb._canvas.addEventListener('focus', release);
      const d = rfb._display;
      const flip = d.flip.bind(d);
      d.flip = fromQueue => {
        if (children.size && desktop === rfb && (fromQueue || !d.pending())) {
          const damage = d._damageBounds;
          for (const m of rfb.monitors) {
            const view = children.get(m.id);
            if (view && damage.left < m.x + m.width && damage.right > m.x &&
                damage.top < m.y + m.height && damage.bottom > m.y) {
              view.dirty = true;
              refresh(view);
            }
          }
        }
        flip(fromQueue);
      };
    }
    layoutChanged();
  }

  return { attach, relocalize, hasWindows: () => children.size > 0 };
}
