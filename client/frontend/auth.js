import { t } from './i18n.js';
import { localizeBackendMessage } from './backend-messages.js';

export function missingCredentials(profile) {
  // A direct VNC server declares whether it needs credentials during the RFB handshake.
  if (profile.transport === 'vnc') return [];
  const missing = [];
  if (!profile.user.trim()) missing.push('user');
  if (profile.transport === 'subsystem' && profile.windowsAccount && !profile.storedWindowsPassword && !profile.windowsPassword) missing.push('windowsPassword');
  if (profile.transport === 'subsystem') {
    if (!profile.storedSSHPassword && !profile.sshPassword) missing.push('sshPassword');
  } else if (!profile.storedPassword && !profile.vncPassword) missing.push('vncPassword');
  return missing;
}

export function applyCredentials(profile, values) {
  Object.assign(profile, values);
  if (Object.hasOwn(values, 'user')) profile.user = profile.user.trim();
  if (Object.hasOwn(values, 'vncPassword')) profile.storedPassword = false;
  if (Object.hasOwn(values, 'sshPassword')) profile.storedSSHPassword = false;
  return profile;
}

export function profileToSave(profile, values = {}) {
  const next = applyCredentials({ ...profile }, values);
  next.storedPassword = !!next.vncPassword || profile.storedPassword;
  next.storedSSHPassword = !!next.sshPassword || profile.storedSSHPassword;
  if (profile.transport === 'subsystem' && profile.windowsAccount && values.windowsPassword) next.storedWindowsPassword = true;
  if (!next.storedWindowsPassword) next.windowsPassword = '';
  return next;
}

let activeCancel;

export function cancelCredentials() { activeCancel?.(); }

export function credentialsTitle(fields) {
  if (fields.length === 1) {
    if (fields[0] === 'vncPassword') return t('viewer.credentials.enterVncPassword');
    if (fields[0] === 'windowsPassword') return t('viewer.credentials.enterWindowsPassword');
    if (fields[0] === 'sshPassword') return t('viewer.credentials.enterSshPassword');
  }
  return t('viewer.credentials.title');
}

export async function promptCredentials(profile, fields, message, onSave) {
  const dialog = document.getElementById('credentials-dialog');
  const form = document.getElementById('credentials-form');
  const save = document.getElementById('credentials-save');
  form.querySelectorAll('button').forEach(button => { button.disabled = false; });
  const savingPassword = fields.some(name => name.endsWith('Password'));
  const saveLabel = savingPassword ? t('viewer.credentials.saveToKeychain') : t('common.save');
  save.textContent = saveLabel;
  save.hidden = !onSave || (savingPassword && window.mygo?.platform !== 'darwin');
  document.getElementById('credentials-title').textContent = credentialsTitle(fields);
  document.getElementById('credentials-message').textContent = message
    ? localizeBackendMessage(message)
    : (fields.includes('windowsPassword')
      ? t('viewer.credentials.loginWindows', { account: profile.windowsAccount })
      : '');
  for (const row of form.querySelectorAll('[data-credential]')) {
    const name = row.dataset.credential;
    const input = form.elements[name];
    const show = fields.includes(name);
    row.hidden = !show;
    input.disabled = !show;
    input.required = show;
    input.value = name === 'user' || name === 'vncUsername' ? profile[name] || '' : '';
  }
  let values;
  let finished = false;
  let onCancel;
  const closed = new Promise(resolve => {
    const finish = accepted => {
      if (finished) return;
      finished = true;
      if (accepted) values = Object.fromEntries(new FormData(form));
      if (dialog.open) dialog.close();
      resolve(accepted);
    };
    activeCancel = () => finish(false);
    form.onsubmit = event => { event.preventDefault(); finish(true); };
    onCancel = event => { event.preventDefault(); finish(false); };
    dialog.addEventListener('cancel', onCancel);
    dialog.addEventListener('close', activeCancel, { once: true });
    document.getElementById('credentials-cancel').onclick = activeCancel;
  });
  let saving = false;
  save.onclick = async () => {
    if (saving || !form.reportValidity()) return;
    const values = Object.fromEntries(new FormData(form));
    const next = profileToSave(profile, values);
    saving = true;
    const controls = [...form.querySelectorAll('input, button')];
    const disabled = controls.map(input => input.disabled);
    controls.forEach(input => { input.disabled = true; });
    save.textContent = t('viewer.credentials.saving');
    try {
      const server = await onSave(next);
      const windowsPassword = fields.includes('windowsPassword') ? values.windowsPassword : profile.windowsPassword;
      Object.assign(profile, server.profile, { vncPassword: next.vncPassword, sshPassword: next.sshPassword, windowsPassword });
      if (dialog.open) document.getElementById('credentials-message').textContent = t('viewer.credentials.saved');
    } catch (err) {
      if (dialog.open) document.getElementById('credentials-message').textContent = localizeBackendMessage(err?.message || String(err));
    } finally {
      saving = false;
      if (!finished) {
        save.textContent = saveLabel;
        controls.forEach((input, i) => { input.disabled = disabled[i]; });
      }
    }
  };
  let accepted;
  try {
    dialog.showModal();
    form.querySelector('input:not([disabled])')?.focus();
    accepted = await closed;
  } finally {
    dialog.removeEventListener('close', activeCancel);
    dialog.removeEventListener('cancel', onCancel);
    activeCancel = undefined;
    form.onsubmit = null;
    save.onclick = null;
    document.getElementById('credentials-cancel').onclick = null;
    form.reset();
  }
  if (!accepted) return false;
  applyCredentials(profile, values);
  return true;
}
