import test from 'node:test';
import assert from 'node:assert/strict';
import { monitorControls } from './monitors.js';
import { setLocale } from './i18n.js';

test('changing language relabels the selected display without replacing its controls or reopening it', t => {
  const nodes = {};
  const node = () => ({
    style: {}, children: [], classList: { toggle() {} },
    append(child) { this.children.push(child); },
    setAttribute(name, value) { this[name] = value; },
    querySelector(key) { return this[key] ??= node(); },
    replaceChildren() { this.children = []; },
  });
  const $ = id => nodes[id] ??= node();
  $('monitor-row').content = { firstElementChild: { cloneNode: node } };
  globalThis.window = Object.assign(new EventTarget(), { mygo: { on() {} } });
  globalThis.document = { documentElement: {}, createElement: node, querySelectorAll: () => [] };
  t.after(() => { delete globalThis.window; delete globalThis.document; setLocale('zh-CN', { persist: false }); });
  const call = t.mock.fn();
  const controls = monitorControls($, call, { refresh() {}, close() {} }, {}, () => true);
  const screen = { id: 15, x: 0, y: 0, width: 800, height: 600 };
  controls.attach({
    _canvas: new EventTarget(), _display: { flip() {} }, _fbWidth: 800, _fbHeight: 600,
    monitors: [screen], selectedMonitor: screen,
  }, 'session');
  const row = $('monitor-list').children[0];
  assert.equal($('monitor-value').textContent, '显示器 1');
  setLocale('en', { persist: false });
  controls.relocalize();
  assert.equal($('monitor-list').children[0], row);
  assert.equal(row.querySelector('.choice span span').textContent, 'Display 1 · Primary');
  assert.equal($('monitor-value').textContent, 'Display 1');
  assert.equal(call.mock.callCount(), 0);
  row.querySelector('.monitor-open').onclick();
  assert.deepEqual(call.mock.calls[0].arguments, ['OpenMonitor', 'session', 15, 'Display 1']);
});

test('child input belongs to the focused screen and expires on close or a new layout', t => {
  const events = [], frames = [];
  let receive;
  globalThis.window = { mygo: { on(_, handler) { receive = handler; } } };
  globalThis.document = { createElement: () => ({
    getContext: () => ({ drawImage() {} }), toBlob() {},
  }) };
  t.after(() => { delete globalThis.window; delete globalThis.document; });
  const $ = () => ({ replaceChildren() {}, style: {} });
  const call = async (...args) => frames.push(args);
  const controls = monitorControls($, call, { refresh() {} }, {}, () => true);
  const desktop = {
    _canvas: new EventTarget(), _display: { flip() {} },
    _keyboard: { _sendKeyEvent: (...args) => events.push(args), _allKeysUp: () => events.push('up') },
    setForeground() {}, releaseDesktopInput() {},
    monitors: [{ id: 12, x: 50, y: 100, width: 800, height: 600 }],
    monitorPointer: (...args) => events.push(args),
  };
  controls.attach(desktop, 'current');
  const send = (data, session = 'current') => receive({
    session, screen: 12, data: Array.isArray(data) ? JSON.stringify(data) : data,
  });
  send('ready', 'stale');
  assert.equal(controls.hasWindows(), false);
  send('ready');
  desktop.viewOnly = true;
  send([1, 'focus']);
  send([1, 'pointer', 0, 0, 1]);
  desktop.viewOnly = false;
  send([1, 'key', 65, 'KeyA', true]);
  assert.deepEqual(events, []);
  send([1, 'focus']);
  send([1, 'key', 65, 'KeyA', true]);
  send([1, 'pointer', 0.5, 0.125, 1]);
  send('blur');
  send([1, 'pointer', 0, 0, 1]);
  assert.deepEqual(events, [[65, 'KeyA', true], [450, 175, 1], [450, 175, 0], 'up']);
  send([1, 'focus']);
  send([1, 'move', 1.1, 0, 1]);
  desktop.monitors = [];
  desktop.onMonitorLayout();
  assert.deepEqual(events.slice(-3), [[849, 100, 1], [849, 100, 0], 'up']);
  assert.deepEqual(frames, [['MonitorFrame', 'current', 12, '2:removed']]);
  send([1, 'focus']);
  send([1, 'key', 65, 'KeyA', true]);
  send('closed');
  assert.equal(events.length, 7);
  assert.equal(controls.hasWindows(), false);
});
