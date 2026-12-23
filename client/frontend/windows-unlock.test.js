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
  const prompt = $('unlock-prompt');
  for (const id of ['unlock-dialog', 'unlock-prompt']) {
    $(id).showModal = () => { $(id).open = true; };
    $(id).close = () => { $(id).open = false; queueMicrotask(() => fire(id, 'close')); };
  }
  const state = { supported: true, locked: true, saved: true, account: 'local', auto: false, lock: false };
  const call = async (method, id, ...args) => {
    calls.push([method, id, ...args]);
    const special = override?.(method, id, ...args);
    if (special) return special;
    if (method === 'SaveUnlock') {
      const [password, auto, lock, forget] = args;
      Object.assign(state, { saved: !forget && (state.saved || !!password), auto, lock });
    }
    if (method === 'UnlockWindows') state.locked = false;
    return { ...state };
  };
  const ui = unlockControls($, call, () => {}, value => paused.push(value));
  ui.setForeground(true);
  const connect = options => ui.connect('desk', { transport: 'subsystem', ...options });
  const tick = () => { t.mock.timers.tick(2000); return flush(); };
  return { $, calls, fire, paused, dialog, prompt, state, ui, connect, tick };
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

test('first quick unlock asks only for a password and clears it before the request completes', async t => {
  const { $, calls, state, connect, fire, prompt, dialog, paused } = fixture(t);
  Object.assign(state, { saved: false, lock: true });
  await connect();
  assert.equal($('unlock-label').textContent, '一键解锁');
  fire('unlock-quick');
  assert.ok(prompt.open);
  assert.ok(!dialog.open);
  assert.equal($('unlock-name').textContent, 'local');
  assert.equal($('unlock-save').textContent, '保存并解锁');
  $('unlock-password').value = ' sample ';
  fire('unlock-form', 'submit');
  assert.equal($('unlock-password').value, '');
  await flush();
  assert.deepEqual(calls.slice(1), [['SaveUnlock', 'desk', ' sample ', false, true, false], ['UnlockWindows', 'desk', false]]);
  assert.equal($('unlock-shortcut').hidden, true);
  assert.equal(prompt.open, false);
  assert.deepEqual(paused, [true, false]);
});

test('without a password the lock option works on its own, and cancelling auto restores its switch', async t => {
  const { $, state, connect, fire, calls, dialog, prompt, paused } = fixture(t);
  state.saved = false;
  await connect();
  fire('unlock-gear');
  assert.ok(dialog.open);
  assert.ok(!prompt.open);
  assert.equal($('unlock-forget').hidden, true);
  assert.equal($('unlock-auto').checked, false);
  assert.equal($('unlock-lock').checked, false);
  $('unlock-lock').checked = true;
  fire('unlock-lock', 'change');
  await flush();
  assert.deepEqual(calls.at(-1), ['SaveUnlock', 'desk', '', false, true, false]);
  assert.ok(!prompt.open);
  assert.deepEqual(paused, []);
  $('unlock-auto').checked = true;
  fire('unlock-auto', 'change');
  assert.ok(prompt.open);
  assert.equal($('unlock-save').textContent, '保存');
  $('unlock-password').value = 'draft';
  fire('unlock-cancel');
  await flush();
  assert.ok(dialog.open);
  assert.ok(!prompt.open);
  assert.equal($('unlock-password').value, '');
  assert.equal($('unlock-auto').checked, false);
  assert.equal($('unlock-lock').checked, true);
  assert.equal(calls.length, 2);
  assert.deepEqual(paused, [true, false]);
});

test('saving a first password from auto only affects a new connection', async t => {
  const { $, calls, connect, fire, state, dialog, prompt, tick } = fixture(t);
  state.saved = false;
  await connect();
  fire('unlock-toggle');
  $('unlock-auto').checked = true;
  fire('unlock-auto', 'change');
  $('unlock-password').value = 'sample';
  fire('unlock-form', 'submit');
  await flush();
  assert.deepEqual(calls.slice(1), [['SaveUnlock', 'desk', 'sample', true, false, false]]);
  assert.ok(dialog.open);
  assert.ok(!prompt.open);
  assert.equal($('unlock-auto').checked, true);
  assert.equal($('unlock-forget').hidden, false);
  fire('unlock-close');
  await tick();
  assert.equal(calls.some(([name]) => name === 'UnlockWindows'), false);
  await connect();
  assert.deepEqual(calls.at(-1), ['UnlockWindows', 'desk', true]);
});

test('changing options or forgetting a password never triggers an unlock', async t => {
  const { $, calls, connect, fire, state, ui, prompt } = fixture(t);
  await connect();
  fire('unlock-toggle');
  $('unlock-auto').checked = true;
  fire('unlock-auto', 'change');
  await flush();
  assert.deepEqual(calls.at(-1), ['SaveUnlock', 'desk', '', true, false, false]);
  assert.ok(!prompt.open);
  fire('unlock-forget');
  await flush();
  assert.deepEqual(calls.at(-1), ['SaveUnlock', 'desk', '', false, false, true]);
  assert.equal(state.saved, false);
  assert.equal($('unlock-auto').checked, false);
  assert.equal($('unlock-forget').hidden, true);
  assert.equal(calls.some(([name]) => name === 'UnlockWindows'), false);
  ui.reset();
  assert.equal(calls.some(([name]) => name === 'LockBeforeDisconnect'), false);
});

test('an unknown account never prompts for a password', async t => {
  const { $, calls, state, connect, fire, prompt, paused } = fixture(t);
  Object.assign(state, { saved: false, account: '' });
  await connect();
  fire('unlock-quick');
  assert.equal($('unlock-message').hidden, false);
  fire('unlock-gear');
  $('unlock-auto').checked = true;
  fire('unlock-auto', 'change');
  assert.equal($('unlock-auto').checked, false);
  assert.equal($('unlock-error').hidden, false);
  assert.ok(!prompt.open);
  assert.deepEqual(paused, []);
  assert.equal(calls.length, 1);
});

test('closing during a pending save cancels the follow-up unlock', async t => {
  const result = Promise.withResolvers();
  const { $, calls, connect, state, fire } = fixture(t, method => method === 'SaveUnlock' && result.promise);
  state.saved = false;
  await connect();
  fire('unlock-quick');
  $('unlock-password').value = 'sample';
  fire('unlock-form', 'submit');
  fire('unlock-cancel');
  result.resolve({ ...state, saved: true });
  await flush();
  assert.equal(calls.some(([name]) => name === 'UnlockWindows'), false);
});

test('a failed storage operation never echoes a secret or submits it to Windows', async t => {
  const { $, calls, state, connect, prompt, fire } = fixture(t, method => method === 'SaveUnlock' && Promise.reject(new Error('sample')));
  state.saved = false;
  await connect();
  fire('unlock-quick');
  $('unlock-password').value = 'sample';
  fire('unlock-form', 'submit');
  await flush();
  assert.equal($('unlock-password').value, '');
  assert.equal(prompt.open, true);
  assert.equal($('unlock-prompt-error').hidden, false);
  assert.doesNotMatch($('unlock-prompt-error').textContent, /sample/);
  assert.equal(calls.some(([name]) => name === 'UnlockWindows'), false);
});

test('a background tab closes both dialogs and clears the password', async t => {
  const { $, calls, state, connect, dialog, prompt, fire, ui, paused } = fixture(t);
  state.saved = false;
  await connect();
  fire('unlock-gear');
  $('unlock-auto').checked = true;
  fire('unlock-auto', 'change');
  $('unlock-password').value = 'draft';
  ui.setForeground(false);
  assert.equal($('unlock-password').value, '');
  await flush();
  assert.ok(!prompt.open && !dialog.open);
  assert.deepEqual(paused, [true, false]);
  assert.equal(calls.length, 1);
});

test('losing support during a save closes the prompt and stops probing', async t => {
  const { $, calls, state, connect, prompt, fire, tick } = fixture(t, method =>
    method === 'SaveUnlock' && { supported: false });
  state.saved = false;
  await connect();
  fire('unlock-quick');
  $('unlock-password').value = 'sample';
  fire('unlock-form', 'submit');
  await flush();
  await tick();
  assert.equal($('unlock-shortcut').hidden, true);
  assert.equal($('unlock-toggle').hidden, true);
  assert.ok(!prompt.open);
  assert.equal(calls.length, 2);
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
