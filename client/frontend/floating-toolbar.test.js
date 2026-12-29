import test from 'node:test';
import assert from 'node:assert/strict';
import { floatingToolbar, menuPosition, syncSecureAttention } from './floating-toolbar.js';
import { t } from './i18n.js';

function fixture(ctx) {
  globalThis.window = new EventTarget();
  globalThis.innerWidth = 1000;
  globalThis.innerHeight = 720;
  globalThis.ResizeObserver = globalThis.MutationObserver = class { observe() {} };
  ctx.after(() => {
    for (const key of ['window', 'innerWidth', 'innerHeight', 'ResizeObserver', 'MutationObserver']) delete globalThis[key];
  });
  const nodes = {};
  const $ = id => nodes[id] ??= Object.assign(new EventTarget(), {
    querySelectorAll: () => [], querySelector: () => null, options: [],
    setAttribute(name, value) { this[name] = value; },
  });
  const rail = Object.assign($('floating-toolbar'), {
    hidden: true, style: {}, classList: { toggle(name, value) { this[name] = value; } },
    offsetWidth: 440, matches: () => false, getBoundingClientRect: () => ({ left: 280, bottom: 48 }),
  });
  $('vnc-screen').clientWidth = 1000;
  const dialog = $('control-center');
  dialog.open = false;
  dialog.close = () => { dialog.open = false; };
  const expanded = [];
  const toolbar = floatingToolbar($, {}, () => {}, visible => expanded.push(visible));
  return { $, rail, toolbar, expanded };
}

test('hover only opens after a pause, and crossing the gap to the toolbar keeps it visible', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { toolbar, rail, expanded } = fixture(ctx);
  const tick = ms => ctx.mock.timers.tick(ms);
  toolbar.setConnected(true);
  assert.equal(rail.hidden, true);
  toolbar.grip('enter');
  tick(299);
  toolbar.grip('leave');
  tick(500);
  assert.deepEqual(expanded, []);
  toolbar.grip('enter');
  tick(300);
  assert.deepEqual(expanded, [true]);
  assert.deepEqual(rail.style, { left: '280px', top: '8px', visibility: '' });
  toolbar.grip('toggle'); // A click arriving at the end of the hover delay.
  assert.equal(rail.hidden, false);
  toolbar.grip('leave');
  tick(220);
  rail.dispatchEvent(new Event('pointerenter'));
  tick(500);
  assert.equal(rail.hidden, false);
  rail.dispatchEvent(new Event('pointerleave'));
  tick(320);
  assert.deepEqual(expanded, [true, false]);
});

test('closing a tab or disconnecting cancels delayed opens, including changes of full screen', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { $, rail, toolbar, expanded } = fixture(ctx);
  const grip = $('fullscreen-toolbar-grip');
  toolbar.setConnected(true);
  assert.equal(grip.hidden, true);
  toolbar.grip('enter');
  toolbar.close();
  ctx.mock.timers.tick(500);
  toolbar.grip('enter');
  toolbar.setFullScreen(true);
  ctx.mock.timers.tick(500);
  assert.equal(grip.hidden, false);
  const enter = buttons => grip.dispatchEvent(Object.assign(new Event('pointerenter'), { pointerType: 'mouse', buttons }));
  enter(1);
  ctx.mock.timers.tick(500);
  assert.deepEqual(expanded, []);
  enter(0);
  toolbar.setConnected(false);
  ctx.mock.timers.tick(500);
  assert.equal(grip.hidden, true);
  assert.equal(rail.hidden, true);
  toolbar.setConnected(true);
  grip.dispatchEvent(Object.assign(new Event('click'), { detail: 1 }));
  assert.equal(grip['aria-expanded'], 'true');
  $('vnc-screen').dispatchEvent(new Event('pointerdown'));
  assert.deepEqual(expanded, [true, false]);
});

test('click toggles the centered toolbar and pinning survives pointer exit and reconnection', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { $, rail, toolbar } = fixture(ctx);
  const pin = $('toolbar-pin');
  toolbar.setConnected(true);
  assert.equal(pin['aria-pressed'], 'false');
  assert.equal(pin.title, t('viewer.toolbar.pin'));
  toolbar.grip('toggle');
  assert.equal(rail.hidden, false);
  toolbar.grip('toggle');
  assert.equal(rail.hidden, true);
  toolbar.grip('toggle');
  pin.dispatchEvent(new Event('click'));
  assert.equal(pin['aria-pressed'], 'true');
  assert.equal(pin.title, t('viewer.toolbar.unpin'));
  rail.dispatchEvent(new Event('pointerleave'));
  ctx.mock.timers.tick(500);
  assert.equal(rail.hidden, false);
  toolbar.setConnected(false);
  assert.equal(rail.hidden, true);
  toolbar.setConnected(true);
  assert.equal(rail.hidden, false);
  pin.dispatchEvent(new Event('click'));
  assert.equal(rail.hidden, true);
});

test('the toolbar stays under the grip until the files panel needs that space', ctx => {
  const { $, rail, toolbar } = fixture(ctx);
  toolbar.setConnected(true);
  $('vnc-screen').clientWidth = 820;
  toolbar.grip('toggle');
  assert.equal(rail.style.left, '280px');
  $('vnc-screen').clientWidth = 650;
  window.dispatchEvent(new Event('resize'));
  assert.equal(rail.style.left, '202px');
});

test('open menus and keyboard focus prevent a premature collapse', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { $, toolbar, rail } = fixture(ctx);
  toolbar.setConnected(true);
  const trigger = $('tools-trigger');
  trigger.focus = ctx.mock.fn();
  toolbar.grip('keyboard');
  assert.equal(trigger.focus.mock.callCount(), 1);
  rail.querySelector = () => trigger;
  toolbar.grip('leave');
  ctx.mock.timers.tick(500);
  assert.equal(rail.hidden, false);
  rail.querySelector = () => null;
  $('control-center').open = true;
  rail.dispatchEvent(new Event('pointerleave'));
  ctx.mock.timers.tick(500);
  assert.equal(rail.hidden, false);
  toolbar.close();
  assert.equal(rail.hidden, true);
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

test('tool menus open below the rail and use whichever side has room', () => {
  const left = menuPosition(view, { left: 8, bottom: 48 }, menu, options);
  assert.deepEqual(left, { x: 8, y: 56, subX: 226, stacked: false });
  const below = menuPosition(view, { left: 320, bottom: 48 }, menu, options);
  assert.deepEqual(below, { x: 320, y: 56, subX: 80, stacked: false });
});

test('small windows replace the first menu with a single level, without clipping', () => {
  for (const width of [320, 380, 480]) {
    const box = { width, height: 300 };
    for (const railWidth of [120, 180, 208]) {
      const left = (width - railWidth) / 2;
      const pos = menuPosition(box, { left, bottom: 48 }, menu, options);
      assert.ok(pos.stacked);
      assert.ok(pos.x >= 8 && pos.x + menu.width <= width - 8);
      assert.ok(pos.subX >= 8 && pos.subX + options.width <= width - 8);
      assert.ok(pos.y + menu.height <= box.height - 8);
    }
  }
});
