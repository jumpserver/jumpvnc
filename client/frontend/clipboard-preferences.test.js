import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { automaticClipboard } from './preferences.js';
import { updateClipboardControls } from './clipboard.js';
import { nativeRFB } from './native-rfb.js';
import { getLocale, setLocale, t } from './i18n.js';

test('the original automatic clipboard switch remains the only Viewer preference', () => {
  const manager = readFileSync(new URL('./index.html', import.meta.url), 'utf8');
  const viewer = readFileSync(new URL('./viewer.html', import.meta.url), 'utf8');
  assert.match(manager, /id="auto-clipboard" type="checkbox" role="switch"/);
  assert.doesNotMatch(viewer.split('<dialog id="clipboard-dialog">')[1].split('</dialog>')[0], /<input|role="switch"/);
  const storage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  const data = new Map();
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: { getItem: key => data.get(key) } });
  try {
    assert.equal(automaticClipboard(), true);
    data.set('sshvnc.autoClipboard', 'false');
    assert.equal(automaticClipboard(), false);
    data.set('sshvnc.autoClipboard', 'true');
    assert.equal(automaticClipboard(), true);
  } finally {
    if (storage) Object.defineProperty(globalThis, 'localStorage', storage);
    else delete globalThis.localStorage;
  }
});

test('the sync switch cannot change server permissions or disable a permitted manual action', () => {
  const locale = getLocale();
  const rfb = new (nativeRFB(class {}))();
  const controls = {};
  const $ = id => controls[id] ??= {};
  try {
    for (const language of ['zh-CN', 'en']) {
      setLocale(language, { persist: false });
      for (const automatic of [true, false]) {
        rfb.clipboardPolicy = undefined;
        const mode = t(automatic ? 'viewer.clipboard.autoSync' : 'viewer.clipboard.manual');
        assert.equal(updateClipboardControls($, rfb, automatic), mode);
        assert.equal($('clipboard-policy-remote').textContent, t('viewer.clipboard.unknown'));
        assert.equal($('clipboard-policy-local').textContent, t('viewer.clipboard.unknown'));
        assert.equal($('clipboard-send').disabled, false);
        assert.equal($('clipboard-copy').disabled, false);
        rfb.clipboardPolicy = { toRemote: false, toLocal: true };
        assert.equal(updateClipboardControls($, rfb, automatic), mode);
        assert.equal($('clipboard-policy-remote').textContent, t('viewer.clipboard.denied'));
        assert.equal($('clipboard-policy-local').textContent, t('viewer.clipboard.allowed'));
        assert.equal($('clipboard-send').disabled, true);
        assert.equal($('clipboard-copy').disabled, false);
        $('clipboard-text').value = 'earlier text';
        rfb.clipboardPolicy = { toRemote: false, toLocal: false };
        assert.equal(updateClipboardControls($, rfb, automatic), t('viewer.clipboard.blocked'));
        assert.equal($('clipboard-text').value, '');
        assert.equal($('clipboard-copy').disabled, true);
        assert.equal($('clipboard-text').disabled, true);
      }
    }
  } finally {
    setLocale(locale, { persist: false });
  }
});
