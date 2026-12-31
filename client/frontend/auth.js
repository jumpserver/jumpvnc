import { t } from './i18n.js';
import { localizeBackendMessage } from './backend-messages.js';

export function missingCredentials(profile) {
  // Both direct and tunneled VNC declare credentials during the RFB handshake.
  if (profile.transport === 'vnc') return [];
  const missing = [];
  if (!profile.user.trim()) missing.push('user');
  if (profile.transport === 'subsystem' && !profile.storedSSHPassword && !profile.sshPassword) missing.push('sshPassword');
  return missing;
}

export function applyCredentials(profile, values) {
  Object.assign(profile, values);
  if (Object.hasOwn(values, 'user')) profile.user = profile.user.trim();
  if (Object.hasOwn(values, 'vncPassword')) profile.storedPassword = false;
  if (Object.hasOwn(values, 'sshPassword')) profile.storedSSHPassword = false;
  return profile;
}

export function canSavePasswords() {
  const platform = globalThis.window?.mygo?.platform;
  return platform === 'darwin' || platform === 'win32';
}

// VNC and SSH may prompt separately. Save only this prompt's input, retaining
// the other credential by reference, never by copying a one-time password.
export function profileToSave(profile, values, saved = profile) {
  // The settings form has a separate opt-in for each password.
  if (!values) return {
    ...profile,
    vncPassword: profile.storedPassword ? profile.vncPassword : '',
    sshPassword: profile.storedSSHPassword ? profile.sshPassword : '',
  };
  const next = applyCredentials({ ...profile, vncPassword: '', sshPassword: '' }, values);
  next.storedPassword = !!next.vncPassword || !!saved.storedPassword;
  next.storedSSHPassword = !!next.sshPassword || !!saved.storedSSHPassword;
  return next;
}

let activeCancel;

export function cancelCredentials() { activeCancel?.(); }

export function credentialsTitle(fields, transport) {
  if (fields.length === 1) {
    if (fields[0] === 'vncPassword') return t('viewer.credentials.enterVncPassword');
    if (fields[0] === 'sshPassword') return t(transport === 'forward' ? 'viewer.credentials.enterTunnelPassword' : 'viewer.credentials.enterSshPassword');
  }
  return t('viewer.credentials.title');
}

export function tunnelEndpoint(profile, ssh) {
  const user = ssh && profile.user ? `${profile.user}@` : '';
  let host = ssh ? profile.host : profile.vncHost || '127.0.0.1';
  if (host.includes(':') && !host.startsWith('[')) host = `[${host}]`;
  return `${user}${host}:${ssh ? profile.port : profile.vncPort}`;
}

export async function promptCredentials(profile, fields, message, onSave) {
  const dialog = document.getElementById('credentials-dialog');
  const form = document.getElementById('credentials-form');
  const remember = document.getElementById('credentials-remember');
  const label = remember.closest('label');
  const feedback = document.getElementById('credentials-message');
  const tunnel = profile.transport === 'forward';
  const ssh = fields.includes('sshPassword') || fields.includes('user');
  const endpoint = document.getElementById('credentials-endpoint');
  endpoint.hidden = !tunnel;
  endpoint.querySelector('span').textContent = tunnel ? tunnelEndpoint(profile, ssh) : '';
  if (tunnel) {
    endpoint.querySelector('.ssh').toggleAttribute('hidden', !ssh);
    endpoint.querySelector('.vnc').toggleAttribute('hidden', ssh);
  }
  const savingPassword = fields.some(name => name.endsWith('Password'));
  label.hidden = !onSave || (savingPassword && !canSavePasswords());
  let rememberKey = 'viewer.credentials.rememberPassword';
  if (!savingPassword) rememberKey = 'viewer.credentials.rememberUsername';
  else if (tunnel) rememberKey = ssh ? 'viewer.credentials.rememberTunnelPassword' : 'viewer.credentials.rememberVncPassword';
  remember.checked = false;
  remember.disabled = label.hidden;
  feedback.dataset.error = 'false';
  let sshCaption;
  for (const row of form.querySelectorAll('[data-credential]')) {
    const name = row.dataset.credential;
    const input = form.elements[name];
    const show = fields.includes(name);
    row.hidden = !show;
    const caption = row.querySelector('span');
    if (name === 'sshPassword') sshCaption = caption;
    caption.classList.toggle('sr-only', savingPassword && fields.length === 1);
    input.disabled = !show;
    input.required = show;
    input.value = name === 'user' || name === 'vncUsername' ? profile[name] || '' : '';
  }
  function relocalize() {
    label.querySelector('span').textContent = t(rememberKey);
    document.getElementById('credentials-title').textContent = credentialsTitle(fields, profile.transport);
    sshCaption.textContent = t(tunnel ? 'manager.dialog.tunnelPassword' : 'viewer.credentials.sshPassword');
    feedback.textContent = localizeBackendMessage(typeof message === 'function' ? message() : message);
  }
  const controls = form.querySelectorAll('input:enabled, button:enabled');
  const submit = form.querySelector('button[type="submit"]');
  const setSaving = saving => {
    controls.forEach(control => { control.disabled = saving; });
  };
  let finished = false;
  const onCancel = event => {
    event.preventDefault();
    if (!submit.disabled) cancelCredentials();
  };
  const onClose = () => {
    // A queued close from the SSH prompt can arrive after VNC has reopened it.
    if (!dialog.open) cancelCredentials();
  };
  const closed = new Promise(resolve => {
    const finish = values => {
      if (finished) return;
      finished = true;
      if (dialog.open) dialog.close();
      resolve(values);
    };
    activeCancel = () => finish(null);
    form.onsubmit = async event => {
      event.preventDefault();
      if (finished || submit.disabled) return;
      const values = Object.fromEntries(new FormData(form));
      if (!remember.disabled && remember.checked) {
        setSaving(true);
        try {
          await onSave(profile, values);
        } catch (err) {
          if (finished) return;
          setSaving(false);
          remember.checked = false;
          feedback.dataset.error = 'true';
          message = err?.message || String(err);
          feedback.textContent = localizeBackendMessage(message);
          submit.focus();
          return;
        }
      }
      finish(values);
    };
    dialog.addEventListener('cancel', onCancel);
    dialog.addEventListener('close', onClose);
    document.getElementById('credentials-cancel').onclick = activeCancel;
  });
  try {
    relocalize();
    window.addEventListener('jumpvnc:localechange', relocalize);
    dialog.showModal();
    form.querySelector('input:not([disabled])')?.focus();
    const values = await closed;
    if (!values) return false;
    applyCredentials(profile, values);
    return true;
  } finally {
    window.removeEventListener('jumpvnc:localechange', relocalize);
    dialog.removeEventListener('close', onClose);
    dialog.removeEventListener('cancel', onCancel);
    activeCancel = undefined;
    form.onsubmit = null;
    document.getElementById('credentials-cancel').onclick = null;
    setSaving(false);
    form.reset();
  }
}
