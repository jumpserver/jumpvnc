import test from 'node:test';
import assert from 'node:assert/strict';
import { monitorControls } from './monitors.js';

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
