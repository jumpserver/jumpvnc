import { qualityPreference } from './performance.js';

export function readPreference(key) {
  try { return localStorage.getItem('sshvnc.' + key); } catch { return null; }
}

export function writePreference(key, value) {
  try { localStorage.setItem('sshvnc.' + key, value); } catch { /* Storage can be unavailable in a webview. */ }
}

export function displayPreference(id, read = readPreference) {
  let saved;
  if (id) {
    try { saved = JSON.parse(read('quality.' + id)); } catch { /* Fall back to the Viewer defaults. */ }
  }
  return qualityPreference(saved?.name ?? read('quality'), saved?.fps ?? read('frameRate'));
}

export function cursorPreference() {
  const mode = readPreference('cursorMode');
  return ['remote', 'local'].includes(mode) ? mode : 'auto';
}

export const clipboardKeys = { toRemote: 'autoClipboardToRemote', toLocal: 'autoClipboardToLocal' };

export function isClipboardPreference(key) {
  return key === null || ['autoClipboard', ...Object.values(clipboardKeys)].some(name => key === 'sshvnc.' + name);
}

export function automaticClipboard(direction, read = readPreference) {
  const specific = read(clipboardKeys[direction]);
  return (specific ?? read('autoClipboard')) !== 'false';
}
