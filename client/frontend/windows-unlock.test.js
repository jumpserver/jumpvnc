import test from 'node:test';
import assert from 'node:assert/strict';
import { setImmediate as flush } from 'node:timers/promises';
import { unlockControls } from './windows-unlock.js';

function fixture(t, override) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const nodes = {}, calls = [], paused = [];
  const $ = id => nodes[id] ??= Object.assign(new EventTarget(), { focus() {}, value: '' });
  const fire = (id, type = 'click') => $(id).dispatchEvent(new Event(type));
  const dialog = $('unlock-dialog');
  dialog.showModal = () => { dialog.open = true; };
  dialog.close = () => { dialog.open = false; queueMicrotask(() => fire('unlock-dialog', 'close')); };
  const state = { supported: true, locked: true, saved: true, account: 'local', auto: false, lock: false };
  const call = async (method, id, ...args) => {
    calls.push([method, id, ...args]);
    const special = override?.(method, id, ...args);
    if (special) return special;
    if (method === 'SaveUnlock') {
      const [account, , auto, lock] = args;
      Object.assign(state, { saved: !!account, account, auto, lock });
    }
    if (method === 'UnlockWindows') state.locked = false;
    return { ...state };
  };
  const ui = unlockControls($, call, () => {}, value => paused.push(value));
  ui.setForeground(true);
  const connect = options => ui.connect('desk', { transport: 'subsystem', ...options });
  const tick = () => { t.mock.timers.tick(2000); return flush(); };
  return { $, calls, fire, paused, dialog, state, ui, connect, tick };
}

test('only a foreground standalone SVNC session probes Windows support', async t => {
  const { $, calls, ui, connect, tick, state } = fixture(t);
  for (const options of [{ fromJumpServer: true }, { fromJumpServerFile: true }, { transport: 'vnc' }, { transport: 'forward' }]) {
    await connect(options);
    await ui.beforeDisconnect();
  }
  ui.setForeground(false);
  await connect();
  await tick();
  assert.deepEqual(calls, []);
  state.supported = false;
  await ui.setForeground(true);
  await tick();
  assert.deepEqual(calls, [['UnlockStatus', 'desk']]);
  assert.equal($('unlock-toggle').hidden, true);
  assert.equal($('unlock-shortcut').hidden, true);
});

test('only an initially locked manual connection tries automatic unlock, once even on failure', async t => {
  const { $, calls, ui, connect, tick, state } = fixture(t, method =>
    method === 'UnlockWindows' && { ...state, problem: 'manual' });
  state.auto = true;
  await connect();
  assert.equal($('unlock-message').hidden, false);
  await tick();
  state.locked = false;
  await tick();
  assert.equal($('unlock-shortcut').hidden, true);
  assert.equal($('unlock-toggle').hidden, false);
  await connect();
  state.locked = true;
  await tick();
  assert.equal($('unlock-shortcut').hidden, false);
  await connect({ reconnecting: true });
  ui.setForeground(false);
  await ui.setForeground(true);
  assert.deepEqual(calls.filter(([name]) => name === 'UnlockWindows'), [['UnlockWindows', 'desk', true]]);
});

test('a stale probe cannot initiate an unlock after disconnect or after switching tabs', async t => {
  const result = Promise.withResolvers();
  const { $, calls, ui, connect, state } = fixture(t, () => result.promise);
  const old = connect();
  ui.reset();
  const background = connect();
  ui.setForeground(false);
  result.resolve({ ...state, auto: true });
  await Promise.all([old, background]);
  assert.equal(calls.length, 2);
  assert.equal($('unlock-shortcut').hidden, true);
});

test('save and unlock clears the password immediately and closes only after saving', async t => {
  const { $, calls, state, connect, fire, dialog, paused } = fixture(t);
  Object.assign(state, { saved: false, account: '' });
  await connect();
  fire('unlock-quick');
  assert.ok(dialog.open);
  assert.equal($('unlock-auto').checked, false);
  assert.equal($('unlock-lock').checked, false);
  $('unlock-account').value = ' local ';
  $('unlock-password').value = ' sample ';
  $('unlock-lock').checked = true;
  fire('unlock-form', 'submit');
  assert.equal($('unlock-password').value, '');
  await flush();
  assert.deepEqual(calls.slice(1), [['SaveUnlock', 'desk', 'local', ' sample ', false, true], ['UnlockWindows', 'desk', false]]);
  assert.equal($('unlock-shortcut').hidden, true);
  assert.equal(dialog.open, false);
  assert.deepEqual(paused, [true, false]);
});

test('changing options or forgetting a password never triggers an unlock', async t => {
  const { $, calls, connect, fire, state, ui } = fixture(t);
  await connect();
  fire('unlock-toggle');
  $('unlock-auto').checked = true;
  fire('unlock-auto', 'change');
  await flush();
  assert.deepEqual(calls.at(-1), ['SaveUnlock', 'desk', 'local', '', true, false]);
  fire('unlock-edit');
  $('unlock-password').value = 'draft';
  fire('unlock-forget');
  await flush();
  assert.equal(state.saved, false);
  assert.equal($('unlock-password').value, '');
  assert.equal(calls.some(([name]) => name === 'UnlockWindows'), false);
  ui.reset();
  assert.equal(calls.some(([name]) => name === 'LockBeforeDisconnect'), false);
});

test('closing during a pending save cancels the follow-up unlock', async t => {
  const result = Promise.withResolvers();
  const { $, calls, connect, state, fire } = fixture(t, method => method === 'SaveUnlock' && result.promise);
  await connect();
  fire('unlock-gear');
  fire('unlock-edit');
  $('unlock-password').value = 'sample';
  fire('unlock-form', 'submit');
  fire('unlock-close');
  result.resolve(state);
  await flush();
  assert.equal(calls.some(([name]) => name === 'UnlockWindows'), false);
});

test('a failed storage operation never echoes a secret or submits it to Windows', async t => {
  const { $, calls, connect, dialog, fire } = fixture(t, method => method === 'SaveUnlock' && Promise.reject(new Error('sample')));
  await connect();
  fire('unlock-gear');
  fire('unlock-edit');
  $('unlock-password').value = 'sample';
  fire('unlock-form', 'submit');
  await flush();
  assert.equal($('unlock-password').value, '');
  assert.equal(dialog.open, true);
  assert.equal($('unlock-error').hidden, false);
  assert.doesNotMatch($('unlock-error').textContent, /sample/);
  assert.equal(calls.some(([name]) => name === 'UnlockWindows'), false);
});

test('a late status timeout still reports an unconfirmed lock on manual disconnect', async t => {
  const { $, calls, connect, ui, state, tick } = fixture(t, method =>
    method === 'LockBeforeDisconnect' && Promise.resolve(false));
  state.lock = state.auto = true;
  await connect();
  state.supported = false;
  await tick();
  assert.equal($('unlock-toggle').hidden, true);
  assert.equal(await ui.beforeDisconnect(), false);
  assert.deepEqual(calls.at(-1), ['LockBeforeDisconnect', 'desk']);
});

test('a manual unlock never repeats on double click, and only deliberate close requests a lock', async t => {
  const { calls, connect, ui, fire } = fixture(t);
  await connect();
  fire('unlock-quick');
  fire('unlock-quick');
  await flush();
  await ui.beforeDisconnect();
  assert.deepEqual(calls, [['UnlockStatus', 'desk'], ['UnlockWindows', 'desk', false], ['LockBeforeDisconnect', 'desk']]);
});
