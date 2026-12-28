import test from 'node:test';
import assert from 'node:assert/strict';
import { floatingToolbar, menuPosition, railPosition, syncSecureAttention } from './floating-toolbar.js';
import { t } from './i18n.js';

function fixture(ctx) {
  globalThis.window = new EventTarget();
  globalThis.innerHeight = 720;
  globalThis.ResizeObserver = globalThis.MutationObserver = class { observe() {} };
  ctx.after(() => {
    for (const key of ['window', 'innerHeight', 'ResizeObserver', 'MutationObserver']) delete globalThis[key];
  });
  const nodes = {};
  const $ = id => nodes[id] ??= Object.assign(new EventTarget(), {
    querySelectorAll: () => [], querySelector: () => null, options: [],
    setAttribute(name, value) { this[name] = value; },
  });
  const rail = Object.assign($('floating-toolbar'), {
    hidden: true, style: {}, classList: { toggle(name, value) { this[name] = value; } },
    offsetWidth: 440, getBoundingClientRect: () => ({ width: 440, height: 40 }),
  });
  $('vnc-screen').clientWidth = 1000;
  $('tools-trigger').offsetHeight = 32;
  return { $, rail, toolbar: floatingToolbar($, {}, () => {}) };
}

test('new sessions show shortcuts by default and reconnects keep the chosen pin state', ctx => {
  const { $, rail, toolbar } = fixture(ctx);
  const pin = $('toolbar-pin');
  function check(pinned) {
    assert.equal(rail.classList.pinned, pinned);
    assert.equal($('tool-shortcuts').hidden, !pinned);
    assert.equal(pin['aria-pressed'], String(pinned));
    assert.equal(pin['aria-label'], t(pinned ? 'viewer.toolbar.unpin' : 'viewer.toolbar.pin'));
    assert.equal($('tools-trigger').title, t(pinned ? 'viewer.toolbar.controls' : 'viewer.toolbar.drag'));
  }
  toolbar.setConnected(true);
  check(true);
  pin.dispatchEvent(new Event('click'));
  check(false);
  toolbar.setConnected(false);
  toolbar.setConnected(true);
  check(false);
  pin.dispatchEvent(new Event('click'));
  check(true);
});

test('a delayed click after dragging the floating icon does not open the menu', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { $, toolbar } = fixture(ctx);
  const trigger = $('tools-trigger');
  trigger.getBoundingClientRect = () => ({ left: 600, top: 160 });
  trigger.setPointerCapture = () => {};
  const dialog = $('control-center');
  dialog.prepend = () => {};
  dialog.showModal = ctx.mock.fn();
  const fire = (type, clientX = 600, detail = 1) => trigger.dispatchEvent(Object.assign(new Event(type),
    { pointerId: 1, isPrimary: true, button: 0, clientX, clientY: 160, detail }));
  toolbar.setConnected(true);
  $('toolbar-pin').dispatchEvent(new Event('click'));
  fire('pointerdown');
  fire('pointermove', 450);
  fire('lostpointercapture', 450);
  ctx.mock.timers.tick(20);
  fire('click', 450);
  assert.equal(dialog.showModal.mock.callCount(), 0);
  fire('click', 450, 0); // Keyboard activation.
  assert.equal(dialog.showModal.mock.callCount(), 1);
  fire('pointerdown', 450);
  fire('lostpointercapture', 450);
  fire('click', 450);
  assert.equal(dialog.showModal.mock.callCount(), 2);
});

test('Ctrl+Alt+Del follows the remote Windows desktop across renames and reconnects', () => {
  const button = {};
  for (const name of [
    'JumpVNC Server / LibVNCServer / Windows',
    'JumpVNC Server / LibVNCServer / Windows DXGI',
    'SuperVNC Server / LibVNCServer / Windows DXGI',
  ]) {
    syncSecureAttention(button, name);
    assert.deepEqual(button, { hidden: false, disabled: false });
    syncSecureAttention(button, name, true);
    assert.deepEqual(button, { hidden: false, disabled: true });
  }
  for (const name of ['Linux X11', 'Linux Wayland', 'Linux Wayland Portal', 'Windows test']) {
    syncSecureAttention(button, 'JumpVNC Server / LibVNCServer / ' + name);
    assert.deepEqual(button, { hidden: true, disabled: true });
  }
  syncSecureAttention(button, 'JumpVNC Server / LibVNCServer / Windows');
  syncSecureAttention(button);
  assert.deepEqual(button, { hidden: true, disabled: true });
});

const view = { width: 1180, height: 748 };
const menu = { width: 210, height: 258 };
const options = { width: 232 };

test('opening shortcuts keeps a dragged handle at the same point near either edge', () => {
  for (const y of [0, 1]) {
    const point = { x: .98, y };
    const small = railPosition(view, { width: 40, height: 40 }, 40, point, false);
    const long = railPosition(view, { width: 40, height: 196 }, 40, point, false);
    assert.equal(long.x, small.x);
    assert.equal(long.up, y === 1);
    assert.equal(long.y + (long.up ? 156 : 0), small.y);
    assert.ok(long.y >= 8 && long.y + 196 <= view.height - 8);
  }
});

test('pinning centres the toolbar without overwriting the floating position', () => {
  const point = { x: 0, y: 1 };
  const pinned = railPosition(view, { width: 440, height: 40 }, 40, point, true);
  assert.deepEqual(pinned, { x: 370, y: 8, up: false });
  const moved = railPosition({ width: 450, height: 310 }, { width: 40, height: 40 }, 40, point, false);
  assert.deepEqual(moved, { x: 8, y: 262, up: false });
});

test('two menu levels open away from the handle and stay within the viewport', () => {
  const right = menuPosition(view, { left: 1110, right: 1150, top: 658 }, menu, options, false);
  assert.deepEqual(right, { x: 892, y: 482, subX: 652, stacked: false });
  const left = menuPosition(view, { left: 8, right: 48, top: 16 }, menu, options, false);
  assert.deepEqual(left, { x: 56, y: 16, subX: 274, stacked: false });
  const below = menuPosition(view, { left: 320, right: 860, bottom: 48 }, menu, options, true);
  assert.deepEqual(below, { x: 320, y: 56, subX: 80, stacked: false });
});

test('small windows replace the first menu with a single level, without clipping', () => {
  for (const width of [320, 380, 480]) {
    const box = { width, height: 300 };
    for (const left of [8, width - 48, width / 2]) {
      const pos = menuPosition(box, { left, right: left + 40, top: 280 }, menu, options, false);
      assert.ok(pos.stacked);
      assert.ok(pos.x >= 8 && pos.x + menu.width <= width - 8);
      assert.ok(pos.subX >= 8 && pos.subX + options.width <= width - 8);
      assert.ok(pos.y + menu.height <= box.height - 8);
    }
  }
});
