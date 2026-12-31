import assert from 'node:assert/strict';
import { bindConnectionForm, syncTransport, setProfile, profileFromForm, connectionAttempt, desktopEndpoint } from './transport.js';
import { applyCredentials } from './auth.js';

function field(value = '') {
  let text = String(value);
  const label = { dataset: {} };
  return { get value() { return text; }, set value(v) { text = String(v); }, checked: false,
    dataset: {}, closest: () => ({ querySelector: () => label }),
    validity: { valid: true }, setCustomValidity(message) { this.validationMessage = message; } };
}
function fixture() {
  const elements = Object.fromEntries(['protocol', 'transport', 'host', 'port', 'user', 'sshTunnel', 'sshHost', 'sshPort', 'sshUser',
    'jump', 'svncJump', 'identity', 'knownHosts', 'hostKeyAlias', 'storedPassword', 'vncUsername', 'vncPassword', 'sshPassword', 'storedSSHPassword'].map(name => [name, field()]));
  elements.sshTunnel.type = elements.storedPassword.type = elements.storedSSHPassword.type = 'checkbox';
  const advanced = { open: false };
  const rows = Object.fromEntries(['data-vnc', 'data-access-password', 'data-ssh-tunnel', 'data-user', 'data-ssh', 'data-svnc-jump'].map(name => [name, { hidden: false }]));
  return { elements, rows, dataset: {}, querySelector: selector => selector === '.connection-advanced' ? advanced : rows[selector.slice(1, -1)],
    querySelectorAll: selector => [rows[selector.slice(1, -1)]] };
}
globalThis.window = { mygo: { platform: 'win32' } };
const form = fixture();
const p = { transport: 'subsystem', host: 'desktop', port: 5922, user: 'vncuser', jump: '',
  identity: '/custom/client', knownHosts: '/custom/known_hosts', hostKeyAlias: 'pinned-desktop', vncPort: 0, storedPassword: true };
setProfile(form, p);
assert.equal(form.elements.protocol.value, 'svnc');
assert.equal(form.rows['data-vnc'].hidden, true);
assert.equal(form.rows['data-ssh-tunnel'].hidden, true);
assert.equal(form.elements.sshHost.required, false);
assert.equal(form.elements.sshHost.disabled, true);
assert.equal(form.rows['data-user'].hidden, false);
assert.equal(form.rows['data-ssh'].hidden, true);
assert.equal(form.rows['data-access-password'].hidden, false);
assert.equal(form.elements.sshPassword.closest('label').querySelector('span').textContent, '连接密码');
assert.deepEqual(profileFromForm(form), { ...p, storedPassword: false, vncHost: '', vncPassword: '', vncUsername: '', sshPassword: '', storedSSHPassword: false });

// Older profiles still use the saved SSH user to connect.
setProfile(form, { ...p, windowsAccount: 'old-user', windowsPassword: 'old-secret' });
assert.equal(profileFromForm(form).windowsPassword, undefined);
assert.equal(desktopEndpoint(profileFromForm(form)), 'vncuser@desktop · SVNC 5922');

// Switching protocols must not offer the SVNC password to a tunnel host.
form.elements.sshPassword.value = 'one-use';
form.elements.storedSSHPassword.checked = true;
form.elements.protocol.value = 'vnc';
syncTransport(form);
assert.equal(form.elements.sshPassword.value, '');
assert.equal(form.elements.storedSSHPassword.checked, false);
assert.equal(form.elements.port.value, '5900');
assert.equal(form.rows['data-vnc'].hidden, false);
assert.equal(form.rows['data-ssh-tunnel'].hidden, true);
assert.equal(form.rows['data-user'].hidden, true);
assert.equal(form.rows['data-ssh'].hidden, true);
let plain = profileFromForm(form);
assert.equal(plain.transport, 'vnc');
assert.equal(plain.port, 5900);
assert.equal(plain.identity, '');
assert.equal(plain.user, '');
assert.equal(plain.storedPassword, true);

form.elements.sshTunnel.checked = true;
syncTransport(form);
assert.equal(form.rows['data-ssh'].hidden, false);
assert.equal(form.rows['data-ssh-tunnel'].hidden, false);
assert.equal(form.rows['data-user'].hidden, true);
assert.equal(form.elements.sshUser.disabled, false);
assert.equal(form.elements.sshHost.disabled, false);
assert.equal(form.elements.sshHost.required, true);
assert.equal(form.elements.sshPassword.closest('label').querySelector('span').textContent, 'SSH 密码');
form.elements.host.value = 'private-desktop';
form.elements.port.value = '5905';
form.elements.sshHost.value = 'bastion';
form.elements.sshPort.value = '2222';
let tunnel = profileFromForm(form);
assert.equal(tunnel.transport, 'forward');
assert.equal(tunnel.host, 'bastion');
assert.equal(tunnel.port, 2222);
assert.equal(tunnel.vncHost, 'private-desktop');
assert.equal(tunnel.vncPort, 5905);

// Existing forward profiles load as VNC + SSH tunnel, preserving every endpoint.
setProfile(form, { ...p, transport: 'forward', host: 'old-agent', port: 2225, vncPort: 5905 });
assert.equal(form.elements.host.value, '127.0.0.1');
assert.equal(form.elements.port.value, '5905');
assert.equal(form.elements.sshHost.value, 'old-agent');
assert.equal(form.elements.sshPort.value, '2225');
assert.equal(form.elements.sshTunnel.checked, true);
assert.equal(profileFromForm(form).vncPort, 5905);
setProfile(form, tunnel);
assert.deepEqual(profileFromForm(form), tunnel);
setProfile(form, plain);
assert.deepEqual(profileFromForm(form), plain);
form.elements.protocol.value = 'svnc';
syncTransport(form);
assert.equal(form.elements.port.value, '5922');
assert.equal(form.rows['data-ssh-tunnel'].hidden, true);
assert.equal(form.elements.sshHost.required, false);
assert.equal(form.elements.sshPort.disabled, true);

assert.equal(desktopEndpoint(p), 'vncuser@desktop · SVNC 5922');
assert.equal(desktopEndpoint(plain), 'desktop · VNC 5900');
assert.equal(desktopEndpoint(tunnel), 'vncuser@bastion · SSH 2222 → VNC private-desktop:5905');

// The manager uses one transport radio group instead of the session's two controls.
const manager = fixture();
const controls = manager.elements;
delete controls.protocol;
delete controls.sshTunnel;
controls.name = field('Finance');
controls.folderId = field('production');
setProfile(manager, { ...p, sshPassword: 'temporary', storedSSHPassword: true });
assert.equal(controls.transport.value, 'subsystem');
controls.transport.value = 'forward';
syncTransport(manager);
assert.equal(controls.sshPassword.value, '');
assert.equal(controls.storedSSHPassword.checked, false);
assert.equal(controls.port.value, '5900');
assert.equal(controls.sshHost.required, true);
controls.host.value = '127.0.0.1';
controls.sshHost.value = 'gateway';
controls.port.value = '5901';
controls.transport.value = 'vnc';
syncTransport(manager);
assert.equal(controls.sshHost.disabled, true);
assert.equal(controls.name.placeholder, '127.0.0.1');
assert.equal(profileFromForm(manager).host, '127.0.0.1');
controls.transport.value = 'forward';
syncTransport(manager);
assert.equal(profileFromForm(manager).host, 'gateway');
assert.equal(profileFromForm(manager).vncPort, 5901);
assert.equal(controls.name.value, 'Finance');
assert.equal(controls.folderId.value, 'production');
for (const saved of [plain, tunnel, { ...tunnel, transport: undefined }]) {
  setProfile(manager, saved);
  assert.deepEqual(profileFromForm(manager), { ...saved, transport: saved.transport || 'forward' });
}

// Both forms must keep the two SSH routes independent, including a detour through direct VNC.
for (const edit of [manager, form]) {
  const f = edit.elements;
  function select(transport) {
    if (f.protocol) {
      f.protocol.value = transport === 'subsystem' ? 'svnc' : 'vnc';
      f.sshTunnel.checked = transport === 'forward';
    } else f.transport.value = transport;
    syncTransport(edit);
    return profileFromForm(edit);
  }
  const forward = { ...tunnel, jump: 'tunnel-hop', identity: '/tunnel-key', knownHosts: '/hosts', hostKeyAlias: 'gateway' };
  setProfile(edit, forward);
  f.sshPassword.value = 'temporary';
  for (const transport of ['subsystem', 'vnc']) {
    const target = select(transport);
    assert.equal(edit.rows['data-svnc-jump'].hidden, true);
    for (const key of ['jump', 'identity', 'knownHosts', 'hostKeyAlias', 'sshPassword']) assert.equal(target[key], '');
  }
  assert.deepEqual(select('forward'), forward);

  setProfile(edit, { ...p, jump: 'managed-hop' });
  assert.equal(edit.rows['data-svnc-jump'].hidden, false);
  assert.equal(f.svncJump.value, 'managed-hop');
  f.svncJump.value = 'new-hop';
  const other = select('forward');
  assert.equal(edit.rows['data-svnc-jump'].hidden, true);
  assert.equal(other.jump, '');
  assert.equal(other.identity, '');
  f.jump.value = 'separate-hop';
  f.identity.value = '/separate-key';
  const managed = select('subsystem');
  assert.equal(managed.jump, 'new-hop');
  f.svncJump.value = '';
  assert.equal(select('forward').identity, '/separate-key');
  assert.equal(profileFromForm(edit).jump, 'separate-hop');
  assert.deepEqual(select('subsystem'), { ...managed, jump: '' });
  for (const key of ['identity', 'knownHosts', 'hostKeyAlias']) assert.equal(managed[key], p[key]);

  setProfile(edit, { transport: 'subsystem', host: 'fresh', port: 5922, user: 'user' });
  assert.equal(edit.rows['data-svnc-jump'].hidden, true);
  assert.equal(select('forward').jump, '');
  assert.equal(select('subsystem').identity, '');
}

// An open Viewer reloads the saved profile on reconnect. Optional credential
// fields omitted by the manager must clear values from the old connection.
const reopened = fixture();
setProfile(reopened, { ...p, windowsAccount: 'Administrator', windowsPassword: 'old-windows',
  storedWindowsPassword: true, vncUsername: 'old-vnc-user', vncPassword: 'old-vnc',
  sshPassword: 'old-ssh', storedSSHPassword: true });
setProfile(reopened, { ...p, windowsAccount: 'wrd', storedPassword: false });
const refreshed = profileFromForm(reopened);
assert.equal(refreshed.vncUsername, '');
assert.equal(refreshed.vncPassword, '');
assert.equal(reopened.elements.sshPassword.value, '');
assert.equal(reopened.elements.storedSSHPassword.checked, false);
assert.equal(refreshed.storedPassword, false);

// Reconnect still reloads edits from the manager while skipping the failed VNC revision.
for (const revision of ['', 'old-keychain-item']) {
  const saved = { ...tunnel, passwordRef: revision, storedPassword: true, storedSSHPassword: true };
  setProfile(reopened, saved);
  const attempt = connectionAttempt(reopened, saved, revision);
  assert.equal(attempt.storedPassword, false);
  applyCredentials(attempt, { vncPassword: 'temporary', sshPassword: 'temporary-ssh' });
  assert.equal(profileFromForm(reopened).storedPassword, true);
  assert.equal(profileFromForm(reopened).storedSSHPassword, true);
  assert.equal(profileFromForm(reopened).sshPassword, '');
  const replacement = { ...saved, passwordRef: 'replacement' };
  setProfile(reopened, replacement);
  reopened.elements.sshPassword.value = 'once';
  assert.equal(connectionAttempt(reopened, replacement, revision).storedPassword, true);
  assert.equal(profileFromForm(reopened).sshPassword, '');
}

const keyForm = fixture();
const listeners = {};
keyForm.addEventListener = (type, callback) => { listeners[type] = callback; };
keyForm.elements.chooseIdentity = { addEventListener() {} };
bindConnectionForm(keyForm, assert.fail);
const onInput = listeners.input;
const { host, port, protocol, sshHost, sshPort } = keyForm.elements;
const paste = (target, value) => {
  target.value = value;
  onInput({ target, type: 'input', inputType: 'insertFromPaste' });
};
setProfile(keyForm, plain);
port.value = '5901';
onInput({ type: 'input', target: port });
protocol.value = 'svnc';
syncTransport(keyForm);
assert.equal(port.value, '5901');
protocol.value = 'vnc';
syncTransport(keyForm);
assert.equal(port.value, '5901');
setProfile(keyForm, { ...p, port: 5933 });
protocol.value = 'vnc';
syncTransport(keyForm);
paste(host, ' 127.0.0.1:59991 ');
assert.equal(host.value, '127.0.0.1');
assert.equal(port.value, '59991');
port.value = '5901';
onInput({ type: 'input', target: port });
protocol.value = 'svnc';
syncTransport(keyForm);
assert.equal(port.value, '5933');
protocol.value = 'vnc';
syncTransport(keyForm);
assert.equal(port.value, '5901');
paste(host, 'desktop:5902');
assert.match(host.validationMessage, /5902.*5901/);
assert.equal(port.value, '5901');
port.value = '5902';
listeners.change({ type: 'change', target: port });
assert.equal(host.validationMessage, '');
assert.equal(host.value, 'desktop');

setProfile(keyForm, { ...tunnel, vncPort: 5900, port: 22 });
paste(host, '[2001:db8::1]:5909');
paste(sshHost, 'jump.example:2222');
assert.equal(profileFromForm(keyForm).vncHost, '2001:db8::1');
assert.equal(profileFromForm(keyForm).vncPort, 5909);
assert.equal(sshHost.value, 'jump.example');
assert.equal(sshPort.value, '2222');
paste(host, '2001:db8::5901');
assert.equal(host.value, '2001:db8::5901');
assert.equal(port.value, '5909');
paste(sshHost, 'jump.example:65536');
assert.match(sshHost.validationMessage, /65535/);
paste(sshHost, ' ');
assert.match(sshHost.validationMessage, /地址/);

setProfile(keyForm, plain);
host.value = 'desktop:5';
onInput({ type: 'input', target: host, inputType: 'insertText' });
assert.equal(host.value, 'desktop:5');
host.value = 'desktop:5999';
listeners.keydown({ type: 'keydown', target: host, key: 'Enter' });
assert.equal(port.value, '5999');
assert.equal(host.value, 'desktop');

setProfile(keyForm, { ...p, storedPassword: true, storedSSHPassword: true, storedWindowsPassword: true });
const checkRemembered = expected => {
  for (const name of ['storedPassword', 'storedSSHPassword']) {
    assert.equal(keyForm.elements[name].checked, expected);
  }
};
onInput({ target: keyForm.elements.identity });
checkRemembered(true);
keyForm.elements.identity.value = '/new/test-key';
onInput({ target: keyForm.elements.identity });
checkRemembered(false);

// A new connection has no previous identity. Choosing its key preserves each checkbox.
delete keyForm.dataset.identity;
keyForm.elements.storedPassword.checked = true;
onInput({ target: keyForm.elements.identity });
assert.equal(keyForm.elements.storedPassword.checked, true);

for (const platform of ['win32', 'darwin', 'linux']) {
  window.mygo.platform = platform;
  const supported = platform !== 'linux';
  for (const profile of [p, plain, tunnel]) {
    const edit = fixture();
    setProfile(edit, { ...profile, storedPassword: true, storedSSHPassword: true });
    for (const name of ['storedPassword', 'storedSSHPassword']) {
      assert.equal(edit.elements[name].disabled, !supported);
      assert.equal(edit.elements[name].checked, supported);
    }
    const saved = profileFromForm(edit);
    assert.equal(saved.storedPassword, supported && profile.transport !== 'subsystem');
    assert.equal(saved.storedSSHPassword, supported && profile.transport !== 'vnc');
    edit.elements.storedSSHPassword.checked = false;
    syncTransport(edit);
    assert.equal(profileFromForm(edit).storedSSHPassword, false);
  }
}
