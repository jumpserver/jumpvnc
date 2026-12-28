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

export function automaticClipboard() {
  return readPreference('autoClipboard') !== 'false';
}
