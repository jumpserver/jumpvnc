import { localizeBackendMessage } from './backend-messages.js';
import { t } from './i18n.js';
import { canSavePasswords } from './auth.js';

const defaultPorts = { svnc: 5922, vnc: 5900, ssh: 22 };

function selectedTransport(fields) {
  // The manager has three radio buttons. In-session settings still have a separate tunnel switch.
  if (!fields.protocol) return fields.transport.value;
  return fields.protocol.value === 'svnc' ? 'subsystem' : fields.sshTunnel.checked ? 'forward' : 'vnc';
}

function syncEndpoint(form, protocol, commit = false) {
  const f = form.elements;
  const host = protocol === 'ssh' ? f.sshHost : f.host;
  const port = protocol === 'ssh' ? f.sshPort : f.port;
  const key = protocol + 'Port';
  const address = host.value.trim();
  // An unbracketed IPv6 literal is always a host, even when its last group is numeric.
  const pair = /^(?:\[([^:\]]*:[^\]]+)\]|([^:\s[\]]+)):(\d+)$/.exec(address);
  let error = address ? '' : t('connection.hostRequired');
  if (pair) {
    const number = Number(pair[3]);
    const explicit = form.dataset[key] || Number(port.value) !== defaultPorts[protocol];
    if (number < 1 || number > 65535) error = t('connection.portRange');
    else if (explicit && port.value && Number(port.value) !== number) {
      error = t('connection.portConflict', { addressPort: number, port: port.value });
    } else if (commit) {
      host.value = pair[1] || pair[2];
      port.value = form.dataset[key] = String(number);
    } else error = t('connection.separatePort');
  }
  if (host === f.host && f.name) f.name.placeholder = host.value.trim() || t('manager.dialog.namePlaceholder');
  host.setCustomValidity(error);
  port.setCustomValidity('');
  if (!port.validity.valid) port.setCustomValidity(t('connection.portRange'));
}

export function syncTransport(form) {
  const fields = form.elements;
  const transport = selectedTransport(fields);
  const protocol = transport === 'subsystem' ? 'svnc' : 'vnc';
  const previous = form.dataset.protocol;
  if (previous && previous !== protocol) {
    // The SVNC password and the tunnel's SSH password belong to different accounts.
    fields.sshPassword.value = '';
    fields.storedSSHPassword.checked = false;
    const previousPort = form.dataset[previous + 'Port'];
    if (Number(fields.port.value) !== defaultPorts[previous]) form.dataset[previous + 'Port'] = fields.port.value;
    fields.port.value = form.dataset[protocol + 'Port'] || previousPort || defaultPorts[protocol];
    if (fields.protocol) form.querySelector('.connection-advanced').open = protocol === 'vnc';
  }
  form.dataset.protocol = protocol;
  fields.port.placeholder = String(defaultPorts[protocol]);
  const vnc = protocol === 'vnc';
  const tunnel = transport === 'forward';
  if (fields.protocol) fields.transport.value = transport;
  for (const row of form.querySelectorAll('[data-vnc]')) row.hidden = !vnc;
  for (const row of form.querySelectorAll('[data-ssh-tunnel]')) row.hidden = !tunnel;
  for (const row of form.querySelectorAll('[data-ssh]')) row.hidden = !tunnel;
  form.querySelector('[data-svnc-jump]').hidden = vnc || !fields.svncJump.defaultValue;
  for (const row of form.querySelectorAll('[data-user]')) row.hidden = vnc;
  const canRemember = canSavePasswords();
  form.dataset.keychain = String(canRemember);
  for (const field of [fields.storedPassword, fields.storedSSHPassword]) {
    field.disabled = !canRemember;
    if (!canRemember) field.checked = false;
  }
  for (const row of form.querySelectorAll('[data-access-password]')) {
    row.hidden = vnc && !tunnel;
  }
  fields.sshHost.disabled = !tunnel;
  fields.sshHost.required = tunnel;
  fields.sshPort.disabled = !tunnel;
  fields.sshPort.required = tunnel;
  fields.sshUser.disabled = !tunnel;
  fields.sshUser.required = false;
  const password = fields.sshPassword;
  const passwordLabel = password.closest('label').querySelector('span');
  passwordLabel.dataset.i18n = tunnel ? 'manager.dialog.tunnelPassword' : 'manager.dialog.sshPassword';
  passwordLabel.textContent = t(passwordLabel.dataset.i18n);
  if (fields.protocol) {
    const saveLabel = fields.storedSSHPassword.closest('label').querySelector('span');
    saveLabel.dataset.i18n = tunnel ? 'manager.dialog.saveTunnelPassword' : 'manager.dialog.saveSshPassword';
    saveLabel.textContent = t(saveLabel.dataset.i18n);
  } else {
    fields.storedSSHPassword.ariaLabel = t(tunnel ? 'viewer.credentials.rememberTunnelPassword' : 'viewer.credentials.rememberPassword');
  }
  password.dataset.i18nPlaceholder = tunnel && fields.protocol ? 'manager.dialog.tunnelPasswordPlaceholder' : 'manager.dialog.sshPasswordPlaceholder';
  password.placeholder = t(password.dataset.i18nPlaceholder);
  syncEndpoint(form, protocol);
  if (tunnel) syncEndpoint(form, 'ssh');
}

export function setProfile(form, profile) {
  const fields = form.elements;
  const forward = !profile.transport || profile.transport === 'forward';
  const protocol = forward || profile.transport === 'vnc' ? 'vnc' : 'svnc';
  // A saved profile omits empty credentials. Replace the previous form values
  // so an open Viewer cannot carry another account's credentials into a retry.
  const values = {
    vncUsername: '', vncPassword: '', storedPassword: false, sshPassword: '', storedSSHPassword: false,
    knownHosts: '', hostKeyAlias: '', ...profile,
    jump: forward ? profile.jump || '' : '',
    identity: forward ? profile.identity || '' : '',
  };
  form.dataset.identity = values.identity;
  form.dataset.savedTransport = profile.transport || 'forward';
  // Only an existing SVNC route can opt into a jump host. Keep its draft separate from the tunnel.
  fields.svncJump.defaultValue = fields.svncJump.value = protocol === 'svnc' ? profile.jump || '' : '';
  form.dataset.svncIdentity = protocol === 'svnc' ? profile.identity || '' : '';
  for (const [key, value] of Object.entries(values)) {
    const field = fields[key];
    if (!field) continue;
    if (field.type === 'checkbox') field.checked = value;
    else field.value = value;
  }
  if (fields.protocol) {
    fields.protocol.value = protocol;
    fields.sshTunnel.checked = forward;
    form.querySelector('.connection-advanced').open = protocol === 'vnc';
  } else {
    fields.transport.value = profile.transport || 'forward';
  }
  fields.host.value = forward ? profile.vncHost || '127.0.0.1' : profile.host;
  fields.port.value = (forward ? profile.vncPort : profile.port) || defaultPorts[protocol];
  fields.sshHost.value = forward ? profile.host : '';
  fields.sshPort.value = forward ? profile.port : defaultPorts.ssh;
  fields.sshUser.value = profile.user || '';
  delete form.dataset.vncPort;
  delete form.dataset.svncPort;
  delete form.dataset.sshPort;
  form.dataset.protocol = protocol;
  syncTransport(form);
}

export function profileFromForm(form) {
  const f = form.elements;
  const transport = selectedTransport(f);
  const protocol = transport === 'subsystem' ? 'svnc' : 'vnc';
  const tunnel = transport === 'forward';
  const plain = transport === 'vnc';
  const savedRoute = !plain && transport === form.dataset.savedTransport;
  return {
    transport,
    host: (tunnel ? f.sshHost.value : f.host.value).trim(),
    port: Number(tunnel ? f.sshPort.value : f.port.value) || defaultPorts[tunnel ? 'ssh' : protocol],
    user: plain ? '' : (tunnel ? f.sshUser.value : f.user.value).trim(),
    vncHost: tunnel ? f.host.value.trim() : '',
    vncPort: tunnel ? Number(f.port.value) || defaultPorts.vnc : 0,
    jump: tunnel ? f.jump.value.trim() : savedRoute ? f.svncJump.value.trim() : '',
    identity: tunnel ? f.identity.value.trim() : savedRoute ? form.dataset.svncIdentity.trim() : '',
    knownHosts: savedRoute ? f.knownHosts.value.trim() : '',
    hostKeyAlias: savedRoute ? f.hostKeyAlias.value.trim() : '',
    storedPassword: protocol === 'vnc' && !f.storedPassword.disabled && f.storedPassword.checked,
    vncPassword: protocol === 'vnc' ? f.vncPassword?.value || '' : '',
    vncUsername: f.vncUsername?.value || '',
    sshPassword: !plain ? f.sshPassword?.value || '' : '',
    storedSSHPassword: !plain && !f.storedSSHPassword.disabled && !!f.storedSSHPassword.checked,
  };
}

// Keep one-time input and rejected credentials local to a connection attempt.
// A later edit must reflect the saved choices even if authentication failed.
export function connectionAttempt(form, saved, rejectedVNCRevision) {
  const profile = profileFromForm(form);
  form.elements.vncPassword.value = '';
  form.elements.sshPassword.value = '';
  if (rejectedVNCRevision === (saved.passwordRef || '')) profile.storedPassword = false;
  return profile;
}

export function desktopEndpoint(profile) {
  if (profile.transport === 'vnc') return `${profile.host} · VNC ${profile.port}`;
  const address = `${profile.user}@${profile.host}`;
  return profile.transport === 'subsystem'
    ? `${address} · SVNC ${profile.port}`
    : `${address} · SSH ${profile.port} → VNC ${profile.vncHost || '127.0.0.1'}:${profile.vncPort}`;
}

export function bindConnectionForm(form, showError) {
  const fields = form.elements;
  function editEndpoint({ target, type, inputType }) {
    const ssh = target === fields.sshHost || target === fields.sshPort;
    if (!ssh && target !== fields.host && target !== fields.port) return;
    const protocol = ssh ? 'ssh' : form.dataset.protocol;
    if (target === fields.port || target === fields.sshPort) form.dataset[protocol + 'Port'] = target.value;
    // Splitting on every keystroke would consume just the first digit of a typed port.
    syncEndpoint(form, protocol, type !== 'input' || inputType === 'insertFromPaste');
  }
  form.addEventListener('change', editEndpoint);
  form.addEventListener('keydown', event => {
    if (event.key === 'Enter' && !event.isComposing) editEndpoint(event);
  });
  form.addEventListener('input', event => {
    editEndpoint(event);
    const { target } = event;
    if (target === fields.identity && form.dataset.identity !== undefined && fields.identity.value.trim() !== form.dataset.identity) {
      fields.storedPassword.checked = false;
      fields.storedSSHPassword.checked = false;
      syncTransport(form);
    }
  });
  form.elements.chooseIdentity.addEventListener('click', async () => {
    try {
      const path = await window.mygo.call('Manager.ChooseIdentity');
      if (path) {
        fields.identity.value = path;
        fields.identity.dispatchEvent(new Event('input', { bubbles: true }));
      }
    } catch (err) {
      showError(localizeBackendMessage(err.message || String(err)));
    }
  });
}
