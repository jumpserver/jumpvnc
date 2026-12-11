import assert from 'node:assert/strict';
import { bindConnectionForm, syncTransport, setProfile, profileFromForm, desktopEndpoint } from './transport.js';

function field(value = '') {
  let text = String(value);
  return { get value() { return text; }, set value(v) { text = String(v); }, checked: false };
}
function fixture() {
  const elements = Object.fromEntries(['protocol', 'transport', 'host', 'port', 'user', 'sshTunnel', 'sshHost', 'sshPort', 'sshUser',
    'jump', 'identity', 'knownHosts', 'hostKeyAlias', 'storedPassword', 'vncUsername', 'vncPassword', 'sshPassword', 'storedSSHPassword',
    'windowsAccount', 'windowsPassword', 'storedWindowsPassword'].map(name => [name, field()]));
  elements.sshTunnel.type = elements.storedPassword.type = elements.storedSSHPassword.type = elements.storedWindowsPassword.type = 'checkbox';
  const advanced = { open: false };
  const rows = Object.fromEntries(['data-vnc', 'data-access-password', 'data-ssh-tunnel', 'data-user', 'data-ssh', 'data-windows', 'data-windows-keychain'].map(name => [name, { hidden: false }]));
  return { elements, rows, dataset: {}, querySelector: selector => selector === '.connection-advanced' ? advanced : rows[selector.slice(1, -1)],
    querySelectorAll: selector => [rows[selector.slice(1, -1)]] };
}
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
assert.deepEqual(profileFromForm(form), { ...p, storedPassword: false, vncHost: '', vncPassword: '', vncUsername: '', sshPassword: '', storedSSHPassword: false,
  windowsAccount: '', windowsPassword: '', storedWindowsPassword: false });

// Windows and SSH identities can differ. Never carry a Windows password to a VNC tunnel.
setProfile(form, { ...p, windowsAccount: '.\\alice', windowsPassword: 'one-use' });
assert.equal(profileFromForm(form).user, 'vncuser');
assert.equal(profileFromForm(form).windowsPassword, 'one-use');
assert.equal(profileFromForm(form).vncPassword, '');
assert.equal(profileFromForm(form).sshPassword, '');
assert.equal(profileFromForm(form).storedWindowsPassword, false);
assert.equal(desktopEndpoint(profileFromForm(form)), '.\\alice@desktop · SVNC 5922');

// Selecting VNC resets the protocol port and needs no SSH credentials.
form.elements.protocol.value = 'vnc';
syncTransport(form);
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
assert.equal(plain.windowsAccount, '');
assert.equal(plain.windowsPassword, '');
assert.equal(form.elements.windowsPassword.disabled, true);

form.elements.sshTunnel.checked = true;
syncTransport(form);
assert.equal(form.rows['data-ssh'].hidden, false);
assert.equal(form.rows['data-ssh-tunnel'].hidden, false);
assert.equal(form.rows['data-user'].hidden, true);
assert.equal(form.elements.sshUser.disabled, false);
assert.equal(form.elements.sshHost.disabled, false);
assert.equal(form.elements.sshHost.required, true);
form.elements.host.value = 'private-desktop';
form.elements.port.value = '5905';
form.elements.sshHost.value = 'bastion';
form.elements.sshPort.value = '2222';
let tunnel = profileFromForm(form);
assert.equal(tunnel.windowsPassword, '');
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

// An open Viewer reloads the saved profile on reconnect. Optional credential
// fields omitted by the manager must clear values from the old connection.
const reopened = fixture();
setProfile(reopened, { ...p, windowsAccount: 'Administrator', windowsPassword: 'old-windows',
  storedWindowsPassword: true, vncUsername: 'old-vnc-user', vncPassword: 'old-vnc',
  sshPassword: 'old-ssh', storedSSHPassword: true });
setProfile(reopened, { ...p, windowsAccount: 'wrd', storedPassword: false });
const refreshed = profileFromForm(reopened);
assert.equal(refreshed.windowsAccount, 'wrd');
assert.equal(refreshed.windowsPassword, '');
assert.equal(refreshed.vncUsername, '');
assert.equal(refreshed.vncPassword, '');
assert.equal(reopened.elements.sshPassword.value, '');
assert.equal(refreshed.storedWindowsPassword, false);
assert.equal(reopened.elements.storedSSHPassword.checked, false);
assert.equal(refreshed.storedPassword, false);

// Reconnect still reloads edits from the manager while skipping the failed VNC revision.
for (const revision of ['', 'old-keychain-item']) {
  const saved = { ...p, passwordRef: revision, windowsAccount: 'wrd', storedWindowsPassword: true };
  setProfile(reopened, saved, revision);
  assert.equal(profileFromForm(reopened).storedPassword, false);
  assert.equal(reopened.elements.storedWindowsPassword.checked, true);
  setProfile(reopened, { ...saved, passwordRef: 'replacement' }, revision);
  assert.equal(profileFromForm(reopened).storedPassword, false);
}

const keyForm = fixture();
let onInput;
keyForm.addEventListener = (_, callback) => { onInput = callback; };
keyForm.elements.chooseIdentity = { addEventListener() {} };
bindConnectionForm(keyForm, assert.fail);
setProfile(keyForm, { ...p, storedPassword: true, storedSSHPassword: true, storedWindowsPassword: true });
const checkRemembered = expected => {
  for (const name of ['storedPassword', 'storedSSHPassword', 'storedWindowsPassword']) {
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
keyForm.elements.storedWindowsPassword.checked = true;
keyForm.elements.storedPassword.checked = true;
onInput({ target: keyForm.elements.identity });
assert.equal(keyForm.elements.storedWindowsPassword.checked, true);
assert.equal(keyForm.elements.storedPassword.checked, true);
keyForm.elements.storedWindowsPassword.checked = false;
onInput({ target: keyForm.elements.identity });
assert.equal(keyForm.elements.storedWindowsPassword.checked, false);
