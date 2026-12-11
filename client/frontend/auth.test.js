import assert from 'node:assert/strict';
import { missingCredentials, applyCredentials, credentialsTitle } from './auth.js';
import { setLocale } from './i18n.js';

assert.equal(credentialsTitle(['windowsPassword']), '输入 Windows 密码');
assert.equal(credentialsTitle(['vncPassword']), '输入 VNC 密码');
assert.equal(credentialsTitle(['user', 'vncPassword']), '补全连接信息');
setLocale('en', { persist: false });
assert.equal(credentialsTitle(['sshPassword']), 'Enter connection password');
assert.equal(credentialsTitle(['user']), 'Enter connection details');
setLocale('zh-CN', { persist: false });

const base = { transport: 'subsystem', user: '', vncPassword: '', storedPassword: false };
assert.deepEqual(missingCredentials(base), ['user', 'sshPassword']);
assert.deepEqual(missingCredentials({ ...base, user: 'desktop' }), ['sshPassword']);
assert.deepEqual(missingCredentials({ ...base, storedSSHPassword: true }), ['user']);
assert.deepEqual(missingCredentials({ ...base, transport: 'vnc' }), []);
assert.deepEqual(missingCredentials({ ...base, transport: 'vnc', storedPassword: true }), []);
assert.deepEqual(missingCredentials({ ...base, transport: 'forward' }), ['user', 'vncPassword']);
assert.deepEqual(missingCredentials({ ...base, user: 'desktop', storedSSHPassword: true }), []);
const supplied = applyCredentials({ ...base, storedPassword: true, storedSSHPassword: true }, { user: 'entered', vncPassword: 'one-use', sshPassword: 'ssh-one-use' });
assert.equal(supplied.storedPassword, false);
assert.equal(supplied.storedSSHPassword, false);
assert.deepEqual(missingCredentials(supplied), []);

const { profileToSave } = await import('./auth.js');
const saved = profileToSave({ ...base, storedPassword: true }, { user: ' entered ', sshPassword: 'new-ssh' });
assert.equal(saved.user, 'entered');
assert.equal(saved.storedPassword, true);
assert.equal(saved.storedSSHPassword, true);
assert.equal(profileToSave(base, { vncPassword: 'new-vnc' }).storedPassword, true);

const windows = { ...base, user: 'gateway', windowsAccount: '.\\alice', storedPassword: true, storedSSHPassword: true };
assert.deepEqual(missingCredentials(windows), ['windowsPassword']);
assert.deepEqual(missingCredentials({ ...windows, storedWindowsPassword: true }), []);
assert.deepEqual(missingCredentials({ ...windows, transport: 'forward' }), []);
assert.equal(profileToSave({ ...windows, windowsPassword: 'temporary' }).windowsPassword, '');
const savedBoth = profileToSave(windows, { windowsPassword: 'win-test', vncPassword: 'vnc-test' });
assert.equal(savedBoth.storedWindowsPassword, true);
assert.equal(savedBoth.windowsPassword, 'win-test');
assert.equal(savedBoth.storedPassword, true);
assert.equal(savedBoth.vncPassword, 'vnc-test');
assert.ok(!applyCredentials({ ...windows }, { windowsPassword: 'one-use' }).storedWindowsPassword);
assert.equal(profileToSave({ ...windows, storedWindowsPassword: true }, { windowsPassword: 'chosen' }).windowsPassword, 'chosen');
