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
  assert.doesNotMatch(viewer.split('<dialog id="clipboard-dialog"')[1].split('</dialog>')[0], /<input|role="switch"/);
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
        const mode = t(automatic ? 'viewer.clipboard.autoSync' : 'viewer.clipboard.manual');
        for (const [policy, summary] of [
          [undefined, 'viewer.clipboard.unknown'],
          [{ toRemote: true, toLocal: true }, 'viewer.clipboard.both'],
          [{ toRemote: true, toLocal: false }, 'viewer.clipboard.sendOnly'],
          [{ toRemote: false, toLocal: true }, 'viewer.clipboard.copyOnly'],
        ]) {
          rfb.clipboardPolicy = policy;
          assert.equal(updateClipboardControls($, rfb, automatic), mode);
          assert.equal($('clipboard-policy').textContent, t(summary));
          assert.equal($('clipboard-send').disabled, policy?.toRemote === false);
          assert.equal($('clipboard-copy').disabled, policy?.toLocal === false);
          assert.equal($('clipboard-text').disabled, false);
        }
        $('clipboard-text').value = 'earlier text';
        rfb.clipboardPolicy = { toRemote: false, toLocal: false };
        assert.equal(updateClipboardControls($, rfb, automatic), t('viewer.clipboard.blocked'));
        assert.equal($('clipboard-policy').textContent, '');
        assert.equal($('clipboard-text').value, '');
        assert.equal($('clipboard-send').disabled, true);
        assert.equal($('clipboard-copy').disabled, true);
        assert.equal($('clipboard-text').disabled, true);
      }
    }
  } finally {
    setLocale(locale, { persist: false });
  }
});
