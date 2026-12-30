import test from 'node:test';
import assert from 'node:assert/strict';
import { monitorLayout, screenPoint } from './monitor-layout.js';
import { nativeRFB } from './native-rfb.js';

const right = { id: 0xf0000001, x: 960, y: 0, width: 1120, height: 720 };
const left = { id: 229, x: 0, y: 120, width: 960, height: 600 };

function layout(...screens) {
  const bytes = new Uint8Array(5 + screens.length * 16).subarray(1);
  const view = new DataView(bytes.buffer, bytes.byteOffset);
  bytes[0] = screens.length;
  screens.forEach(({ id, x, y, width, height }, i) => {
    const offset = 4 + i * 16;
    view.setUint32(offset, id);
    [x, y, width, height].forEach((n, k) => view.setUint16(offset + 4 + k * 2, n));
  });
  return bytes;
}

test('wire layout retains the primary first, with an offset secondary to its left', () => {
  const bytes = layout(right, left);
  assert.deepEqual(monitorLayout(bytes, 2080, 720), [right, left]);
  for (const invalid of [bytes.slice(1), layout(left, left), layout({ ...left, height: 601 }),
    layout({ ...left, width: 0 }), layout(), layout(...Array(33).fill(left))]) {
    assert.deepEqual(monitorLayout(invalid, 2080, 720), []);
  }
});

test('window input follows physical pixels and clamps drag releases to its own screen', () => {
  assert.deepEqual(screenPoint(right, 280 / 560, 180 / 360), { x: 1520, y: 360 });
  assert.deepEqual(screenPoint(left, 1.2, -0.2), { x: 959, y: 120 });
  assert.deepEqual(screenPoint(left, 1, 1), { x: 959, y: 719 });
  assert.equal(screenPoint(right, NaN, 0), null);
});

test('partial, repeated and changed layouts preserve selection by ID and pause a lost screen', () => {
  const events = [];
  class Base {
    _handleExtendedDesktopSize() { this._resize(); return true; }
    _resize() { this._updateClip(); }
    _updateClip() { this._display.clipViewport = false; }
    _updateScale() {}
    _refreshCursor() {}
    _sendMouse(...args) { events.push(args); }
  }
  const rfb = new (nativeRFB(Base))();
  let bytes;
  const loc = { x: 0, y: 0 };
  Object.assign(rfb, {
    _FBU: { width: 2080, height: 720 },
    _sock: { rQwait: (_, n) => bytes.length < n, rQpeek8: () => bytes[0], rQpeekBytes: () => bytes },
    _screen: { scrollTo() {} },
    _display: {
      _viewportLoc: loc,
      viewportChangePos(x, y) { loc.x += x; loc.y += y; },
      viewportChangeSize(w, h) { Object.assign(loc, { w, h }); },
    },
    onMonitorLayout: () => events.push('layout'),
  });
  bytes = layout(right, left).slice(0, 20);
  assert.equal(rfb._handleExtendedDesktopSize(), false);
  bytes = layout(right, left);
  assert.equal(rfb._handleExtendedDesktopSize(), true);
  rfb.selectMonitor(left.id);
  assert.deepEqual(loc, { x: 0, y: 120, w: 960, h: 600 });
  rfb._mouseButtonMask = 1;
  rfb._mousePos = { x: 85, y: 63 };
  rfb._handleExtendedDesktopSize();
  assert.deepEqual(events, ['layout']);
  bytes = layout({ ...left, y: 0, height: 700 }, right);
  rfb._handleExtendedDesktopSize();
  assert.deepEqual(events, ['layout', [85, 63, 0], 'layout']);
  assert.deepEqual(loc, { x: 0, y: 0, w: 960, h: 700 });
  bytes = layout(right);
  rfb._handleExtendedDesktopSize();
  assert.equal(rfb.monitorMissing, true);
  rfb._sendMouse(10, 10, 1);
  assert.equal(events.at(-1), 'layout');
  bytes = layout(right, left);
  rfb._handleExtendedDesktopSize();
  assert.equal(rfb.monitorMissing, true);
  rfb.selectMonitor();
  assert.equal(rfb.monitorMissing, false);
  assert.equal(rfb._display.clipViewport, false);
  rfb._resize();
  assert.deepEqual(rfb.monitors, []);
});
