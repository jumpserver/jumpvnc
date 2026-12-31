import assert from 'node:assert/strict';
import test from 'node:test';
import { cancelCredentials, promptCredentials } from './auth.js';
import { setLocale } from './i18n.js';

function promptFixture(t, platform) {
  const dialog = Object.assign(new EventTarget(), {
    showModal() { this.open = true; },
    close() { this.open = false; },
  });
  const caption = {};
  const label = { querySelector: () => caption };
  const remember = { closest: () => label };
  const button = { focus() {} };
  const message = { dataset: {} };
  const elements = { sshPassword: { focus() {} }, vncPassword: { focus() {} } };
  const rows = Object.keys(elements).map(credential => ({
    dataset: { credential }, querySelector: () => ({ classList: { toggle() {} } }),
  }));
  const form = {
    elements,
    querySelectorAll: selector => selector === '[data-credential]' ? rows
      : [...Object.values(elements), remember, button].filter(field => !field.disabled),
    querySelector: selector => selector.startsWith('button') ? button : Object.values(elements).find(field => !field.disabled),
    reset() { for (const input of Object.values(elements)) input.value = ''; },
  };
  const address = {};
  const endpoint = { querySelector: selector => selector === 'span' ? address : { toggleAttribute() {} } };
  const nodes = { dialog, form, message, remember, endpoint, title: {}, cancel: {} };
  const originalFormData = globalThis.FormData;
  globalThis.window = Object.assign(new EventTarget(), { mygo: { platform } });
  globalThis.document = { documentElement: {}, querySelectorAll: () => [], getElementById: id => nodes[id.slice('credentials-'.length)] };
  globalThis.FormData = class {
    constructor(form) {
      return Object.entries(form.elements).filter(([, field]) => !field.disabled).map(([name, field]) => [name, field.value]);
    }
  };
  t.after(() => {
    cancelCredentials();
    globalThis.FormData = originalFormData;
    delete globalThis.window;
    delete globalThis.document;
  });
  return { dialog, elements, remember, message, caption, address, submit: () => form.onsubmit(new Event('submit')) };
}

test('changing language keeps the active credential prompt and its entered values', async t => {
  const { dialog, elements, remember, message, caption, submit } = promptFixture(t, 'darwin');
  t.after(() => setLocale('zh-CN', { persist: false }));
  const save = t.mock.fn();
  const pending = promptCredentials({ transport: 'forward', host: 'host', port: 22 }, ['sshPassword'], () => '未找到保存的密码，请重新填写', save);
  elements.sshPassword.value = 'draft';
  remember.checked = true;
  setLocale('en', { persist: false });
  assert.equal(dialog.open, true);
  assert.equal(document.getElementById('credentials-title').textContent, 'Enter SSH password');
  assert.equal(caption.textContent, 'Remember SSH password');
  assert.equal(message.textContent, 'No saved password found. Enter it again.');
  assert.equal(elements.sshPassword.value, 'draft');
  assert.equal(remember.checked, true);
  assert.equal(save.mock.callCount(), 0);
  await submit();
  assert.equal(await pending, true);
  setLocale('zh-CN', { persist: false });
  assert.equal(caption.textContent, 'Remember SSH password');
});

test('one submit saves only opted-in credentials and continues through consecutive prompts', async t => {
  const { dialog, elements, remember, caption, address, submit } = promptFixture(t, 'win32');
  const profile = { transport: 'forward', host: 'gateway', port: 22, user: 'demo', vncHost: 'desktop', vncPort: 5901 };
  const save = t.mock.fn();
  const ssh = promptCredentials(profile, ['sshPassword'], '', save);
  assert.equal(caption.textContent, '记住 SSH 密码');
  assert.equal(address.textContent, 'demo@gateway:22');
  assert.equal(remember.checked, false);
  elements.sshPassword.value = 'temporary';
  await submit();
  assert.equal(await ssh, true);
  assert.equal(save.mock.callCount(), 0);

  const vnc = promptCredentials(profile, ['vncPassword'], '', save);
  assert.equal(caption.textContent, '记住 VNC 密码');
  assert.equal(address.textContent, 'desktop:5901');
  assert.equal(remember.checked, false);
  dialog.dispatchEvent(new Event('close')); // Queued by the previous dialog.
  assert.equal(dialog.open, true);
  elements.vncPassword.value = 'replacement';
  remember.checked = true;
  await submit();
  assert.equal(await vnc, true);
  assert.equal(dialog.open, false);
  assert.equal(save.mock.callCount(), 1);
  assert.deepEqual(save.mock.calls[0].arguments[1], { vncPassword: 'replacement' });
  assert.equal(profile.sshPassword, 'temporary');
  assert.equal(profile.vncPassword, 'replacement');
});

test('a failed save keeps the input ready for a one-time connection', async t => {
  const { dialog, elements, remember, message, submit } = promptFixture(t, 'darwin');
  const profile = {};
  const save = t.mock.fn(async () => { throw new Error('unavailable'); });
  const result = promptCredentials(profile, ['sshPassword'], '', save);
  elements.sshPassword.value = 'temporary';
  remember.checked = true;
  await submit();
  assert.equal(dialog.open, true);
  assert.equal(message.dataset.error, 'true');
  assert.equal(remember.checked, false);
  assert.equal(elements.sshPassword.value, 'temporary');
  await submit();
  assert.equal(await result, true);
  assert.equal(save.mock.callCount(), 1);
  assert.equal(profile.sshPassword, 'temporary');
});

test('a pending save cannot be submitted twice or resume a cancelled connection', async t => {
  const { elements, remember, submit } = promptFixture(t, 'win32');
  const profile = {};
  let complete;
  const save = t.mock.fn(() => new Promise(resolve => { complete = resolve; }));
  const result = promptCredentials(profile, ['sshPassword'], '', save);
  elements.sshPassword.value = 'test';
  remember.checked = true;
  const pending = submit();
  await submit();
  assert.equal(save.mock.callCount(), 1);
  cancelCredentials();
  assert.equal(await result, false);
  complete();
  await pending;
  assert.deepEqual(profile, {});
  assert.equal(elements.sshPassword.value, '');
});
