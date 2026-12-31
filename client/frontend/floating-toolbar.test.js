import test from 'node:test';
import assert from 'node:assert/strict';
import { floatingToolbar, menuPosition, syncSecureAttention } from './floating-toolbar.js';
import { t } from './i18n.js';

function fixture(ctx) {
  globalThis.window = new EventTarget();
  globalThis.document = { querySelector: () => null };
  globalThis.innerWidth = 1000;
  globalThis.innerHeight = 720;
  globalThis.ResizeObserver = globalThis.MutationObserver = class { observe() {} };
  ctx.after(() => {
    for (const key of ['window', 'document', 'innerWidth', 'innerHeight', 'ResizeObserver', 'MutationObserver']) delete globalThis[key];
  });
  const nodes = {};
  const $ = id => nodes[id] ??= Object.assign(new EventTarget(), {
    querySelectorAll: () => [], querySelector: () => null, options: [], dataset: {},
    click: ctx.mock.fn(),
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
  const quality = Object.assign($('quality-row'), { dataset: { pane: 'quality' }, offsetTop: 30 });
  $('tool-menu').querySelectorAll = () => [quality];
  $('tool-menu').querySelector = selector => selector === '[data-pane="quality"]' ? quality : { querySelector: () => ({}) };
  quality.querySelector = () => $('menu-quality-value');
  $('diag-quality').querySelector = () => $('diag-quality-value');
  for (const id of ['quality-profile', 'cursor-mode']) $(id).selectedOptions = [];
  const pins = [];
  const focusDesktop = ctx.mock.fn();
  const toolbar = floatingToolbar($, {}, focusDesktop, () => pins.push(toolbar.pinned));
  return { $, rail, toolbar, pins, focusDesktop };
}

test('hover only opens after a pause, and crossing the gap to the toolbar keeps it visible', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { toolbar, rail } = fixture(ctx);
  const tick = ms => ctx.mock.timers.tick(ms);
  toolbar.setFullScreen(true);
  toolbar.setConnected(true);
  assert.equal(rail.hidden, true);
  toolbar.grip('enter');
  tick(299);
  toolbar.grip('leave');
  tick(500);
  assert.equal(rail.hidden, true);
  toolbar.grip('enter');
  tick(300);
  assert.equal(rail.hidden, false);
  assert.deepEqual(rail.style, { left: '280px', top: '8px', maxWidth: '984px', visibility: '' });
  toolbar.grip('toggle'); // A click arriving at the end of the hover delay.
  assert.equal(rail.hidden, false);
  toolbar.grip('leave');
  tick(220);
  rail.dispatchEvent(new Event('pointerenter'));
  tick(500);
  assert.equal(rail.hidden, false);
  rail.dispatchEvent(new Event('pointerleave'));
  tick(320);
  assert.equal(rail.hidden, true);
});

test('closing a tab or disconnecting cancels delayed opens, including changes of full screen', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { $, rail, toolbar } = fixture(ctx);
  const grip = $('fullscreen-toolbar-grip');
  toolbar.setConnected(true);
  assert.equal(grip.hidden, true);
  toolbar.setFullScreen(true);
  toolbar.grip('enter');
  toolbar.close();
  ctx.mock.timers.tick(500);
  toolbar.grip('enter');
  toolbar.setFullScreen(false);
  ctx.mock.timers.tick(500);
  assert.equal(grip.hidden, true);
  toolbar.setFullScreen(true);
  assert.equal(grip.hidden, false);
  const enter = buttons => grip.dispatchEvent(Object.assign(new Event('pointerenter'), { pointerType: 'mouse', buttons }));
  enter(1);
  ctx.mock.timers.tick(500);
  assert.equal(rail.hidden, true);
  enter(0);
  toolbar.setConnected(false);
  ctx.mock.timers.tick(500);
  assert.equal(grip.hidden, true);
  assert.equal(rail.hidden, true);
  toolbar.setConnected(true);
  grip.dispatchEvent(Object.assign(new Event('click'), { detail: 1 }));
  assert.equal(grip['aria-expanded'], 'true');
  $('vnc-screen').dispatchEvent(new Event('pointerdown'));
  assert.equal(rail.hidden, true);
});

test('click toggles the centered toolbar and pinning survives pointer exit and reconnection', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { $, rail, toolbar } = fixture(ctx);
  const pin = $('toolbar-pin');
  toolbar.setFullScreen(true);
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
  toolbar.setFullScreen(true);
  toolbar.setConnected(true);
  $('vnc-screen').clientWidth = 820;
  toolbar.grip('toggle');
  assert.equal(rail.style.left, '280px');
  $('vnc-screen').clientWidth = 650;
  window.dispatchEvent(new Event('resize'));
  assert.equal(rail.style.left, '202px');
  assert.equal(rail.style.maxWidth, '634px');
  assert.equal(rail.classList.compact, true);
  assert.equal(rail.classList.minimal, false);
  $('vnc-screen').clientWidth = 320;
  rail.offsetWidth = rail.clientWidth = rail.scrollWidth = 240;
  window.dispatchEvent(new Event('resize'));
  assert.equal(rail.style.left, '72px');
  assert.equal(rail.classList.minimal, true);
  rail.scrollWidth = 250;
  window.dispatchEvent(new Event('resize'));
  assert.equal(rail.style.visibility, 'hidden');
});

test('open menus and keyboard focus prevent a premature collapse', ctx => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const { $, toolbar, rail } = fixture(ctx);
  toolbar.setFullScreen(true);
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

test('native pinning is shared with full screen without floating over the window', ctx => {
  const { $, toolbar, rail, pins } = fixture(ctx);
  toolbar.setConnected(true);
  toolbar.nativeAction('pin');
  toolbar.nativeAction('pin');
  assert.equal(rail.hidden, true);
  assert.deepEqual(pins, [true]);
  toolbar.setFullScreen(true);
  assert.equal(rail.hidden, false);
  $('toolbar-pin').dispatchEvent(new Event('click'));
  assert.deepEqual(pins, [true, false]);
  toolbar.setFullScreen(false);
  toolbar.nativeAction('pin');
  toolbar.nativeAction('unpin');
  assert.deepEqual(pins, [true, false, true, false]);
  assert.equal(rail.hidden, true);
});

function menuFixture(ctx) {
  const { $, toolbar, rail, focusDesktop } = fixture(ctx);
  const dialog = $('control-center');
  dialog.showModal = () => { dialog.open = true; };
  dialog.prepend = child => { child.parentElement = dialog; };
  dialog.before = child => { child.parentElement = null; };
  const menu = $('tool-menu');
  menu.style = {};
  menu.classList = { toggle() {} };
  menu.getBoundingClientRect = () => ({ width: 210, height: 258 });
  menu.querySelector = () => ({});
  menu.scrollTop = 0;
  const options = Object.assign($('tool-options'), { offsetWidth: 232, offsetHeight: 260, style: {} });
  $('tool-back').querySelector = () => $('back-label');
  return { $, toolbar, rail, dialog, menu, options, focusDesktop };
}

test('connection status reuses quality controls, keeps both labels in sync and restores them on back or close', ctx => {
  const { $, toolbar, dialog, options } = menuFixture(ctx);
  const status = $('session-diagnostics'), entry = $('diag-quality'), pane = $('quality-pane');
  for (const parent of [status, options]) parent.append = child => { child.parentElement = parent; };
  entry.focus = ctx.mock.fn();
  const selected = { focus: ctx.mock.fn() };
  pane.querySelector = () => selected;
  $('quality-profile').selectedOptions = [{ text: 'Auto' }];
  toolbar.refresh();
  assert.equal($('diag-quality-value').textContent, 'Auto');
  entry.dispatchEvent(new Event('click'));
  assert.equal(dialog.open, false);
  assert.equal(pane.parentElement, status);
  assert.equal(pane.hidden, false);
  assert.equal(selected.focus.mock.callCount(), 1);
  $('quality-profile').selectedOptions = [{ text: 'High · 8 Mbps' }];
  toolbar.refresh();
  $('diag-quality-back').dispatchEvent(new Event('click'));
  assert.equal($('diag-quality-value').textContent, 'High');
  assert.equal($('menu-quality-value').textContent, 'High');
  assert.equal(entry.focus.mock.callCount(), 1);
  assert.equal(pane.parentElement, options);
  entry.dispatchEvent(new Event('click'));
  status.dispatchEvent(new Event('close'));
  assert.equal(pane.parentElement, options);
  assert.equal(pane.hidden, true);
  assert.equal(entry.focus.mock.callCount(), 1);
});

test('window settings open centered under the native toolbar even with the file panel open', ctx => {
  const { $, toolbar, rail, dialog, menu, options } = menuFixture(ctx);
  $('vnc-screen').clientWidth = 320;
  toolbar.setConnected(true);
  toolbar.nativeAction('settings');
  assert.equal(dialog.open, true);
  assert.equal(rail.hidden, true);
  assert.deepEqual(menu.style, { left: '395px', top: '8px' });
  $('menu-quality-value').dataset.i18n = 'viewer.settings.quality';
  $('quality-row').dispatchEvent(new Event('click'));
  assert.equal($('back-label').dataset.i18n, 'viewer.settings.quality');
  assert.deepEqual(options.style, { left: '155px', top: '30px' });
  toolbar.nativeAction('settings');
  assert.equal(dialog.open, false);
  toolbar.nativeAction('settings');
  toolbar.nativeAction('dismiss');
  assert.equal(dialog.open, false);
});

test('full-screen overview tools reopen settings and keep the canvas unfocused on the way back to overview', ctx => {
  const { $, toolbar, rail, dialog, menu, focusDesktop } = menuFixture(ctx);
  toolbar.setConnected(true);
  toolbar.setFullScreen(true);
  toolbar.nativeAction('settings');
  assert.equal(rail.hidden, false);
  assert.equal(rail.parentElement, dialog);
  assert.equal(dialog.open, true);
  assert.deepEqual(menu.style, { left: '280px', top: '56px' });
  toolbar.close();
  document.activeElement = $('fullscreen-toolbar-grip');
  dialog.dispatchEvent(new Event('close'));
  assert.equal(focusDesktop.mock.callCount(), 0);
  assert.equal(rail.hidden, true);
  assert.equal(rail.parentElement, null);
});

test('full-screen overview actions retain pinning and respect view-only restrictions', ctx => {
  const { $, toolbar, rail } = fixture(ctx);
  toolbar.setConnected(true);
  toolbar.setFullScreen(true);
  toolbar.nativeAction('pin');
  assert.equal(rail.hidden, false);
  for (const [action, id] of [['clipboard', 'clipboard-toggle'], ['files', 'files-toggle'], ['cad', 'send-secure-attention']]) {
    toolbar.nativeAction(action, { viewOnly: true });
    assert.equal($(id).click.mock.callCount(), 0);
    toolbar.nativeAction(action, { viewOnly: false });
    assert.equal($(id).click.mock.callCount(), 1);
    assert.equal(rail.hidden, false);
  }
  toolbar.nativeAction('unpin');
  assert.equal(rail.hidden, true);
});

test('native shortcuts respect connection, view-only, modal and Windows restrictions', ctx => {
  const { $, toolbar } = fixture(ctx);
  const client = { sendKey: ctx.mock.fn() };
  const cad = $('send-secure-attention');
  const keys = () => {
    for (const action of ['cad', 'win-key', 'alt-tab', 'files', 'clipboard']) toolbar.nativeAction(action, client);
  };
  keys();
  toolbar.setConnected(true);
  client.viewOnly = true;
  keys();
  client.viewOnly = false;
  document.querySelector = () => ({ open: true });
  keys();
  document.querySelector = () => null;
  assert.equal(client.sendKey.mock.callCount(), 0);
  assert.equal($('clipboard-toggle').click.mock.callCount(), 0);
  cad.hidden = $('files-toggle').hidden = true;
  keys();
  assert.equal(cad.click.mock.callCount(), 0);
  assert.equal($('files-toggle').click.mock.callCount(), 0);
  assert.equal($('clipboard-toggle').click.mock.callCount(), 1);
  assert.deepEqual(client.sendKey.mock.calls.map(call => call.arguments), [
    [0xffe9, 'AltLeft', true], [0xff09, 'Tab'], [0xffe9, 'AltLeft', false],
  ]);
  cad.hidden = $('files-toggle').hidden = false;
  toolbar.nativeAction('files', client);
  toolbar.nativeAction('cad', client);
  toolbar.nativeAction('win-key', client);
  assert.equal($('files-toggle').click.mock.callCount(), 1);
  assert.equal(cad.click.mock.callCount(), 1);
  assert.deepEqual(client.sendKey.mock.calls.at(-1).arguments, [0xffeb, 'MetaLeft']);
});

test('Alt is released if sending Tab fails', ctx => {
  const { toolbar } = fixture(ctx);
  toolbar.setConnected(true);
  const sendKey = ctx.mock.fn((sym, code) => { if (code === 'Tab') throw new Error('lost'); });
  assert.throws(() => toolbar.nativeAction('alt-tab', { sendKey }), /lost/);
  assert.deepEqual(sendKey.mock.calls.at(-1).arguments, [0xffe9, 'AltLeft', false]);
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
