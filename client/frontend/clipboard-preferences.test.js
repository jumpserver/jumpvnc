import test from 'node:test';
import assert from 'node:assert/strict';
import { automaticClipboard, isClipboardPreference } from './preferences.js';
import { updateClipboardControls } from './clipboard.js';
import { nativeRFB } from './native-rfb.js';
import { getLocale, setLocale, t } from './i18n.js';

test('each direction defaults on and inherits the legacy preference until explicitly set', () => {
  const data = {};
  const read = key => data[key] ?? null;
  const preferences = () => ['toRemote', 'toLocal'].map(direction => automaticClipboard(direction, read));
  assert.deepEqual(preferences(), [true, true]);
  data.autoClipboard = 'false';
  assert.deepEqual(preferences(), [false, false]);
  data.autoClipboardToRemote = 'true';
  assert.deepEqual(preferences(), [true, false]);
  data.autoClipboardToLocal = 'true';
  data.autoClipboardToRemote = 'false';
  assert.deepEqual(preferences(), [false, true]);
  assert.equal(data.autoClipboard, 'false');
});

test('manager and desktop react to clipboard preference changes and storage resets', () => {
  for (const key of ['sshvnc.autoClipboard', 'sshvnc.autoClipboardToRemote', 'sshvnc.autoClipboardToLocal', null]) {
    assert.ok(isClipboardPreference(key));
  }
  assert.equal(isClipboardPreference('sshvnc.cursorMode'), false);
});

test('controls localize reported permissions and keep effective sync separate from manual access', () => {
  const locale = getLocale();
  const rfb = new (nativeRFB(class {}))();
  const controls = {};
  const $ = id => controls[id] ??= {};
  const update = (manualOnly = false) => updateClipboardControls($, rfb, manualOnly, dir => dir === 'toRemote');
  try {
    for (const language of ['zh-CN', 'en']) {
      setLocale(language, { persist: false });
      rfb.clipboardPolicy = undefined;
      assert.equal(update(), t('prefs.clipboardToRemote'));
      assert.equal($('clipboard-policy-remote').textContent, t('viewer.clipboard.unknown'));
      assert.equal($('clipboard-auto-remote').checked, true);
      assert.equal($('clipboard-auto-local').checked, false);
      assert.equal($('clipboard-copy').disabled, false);
      rfb.clipboardPolicy = { toRemote: false, toLocal: true };
      assert.equal(update(), t('viewer.clipboard.manual'));
      assert.equal($('clipboard-policy-remote').textContent, t('viewer.clipboard.denied'));
      assert.equal($('clipboard-policy-local').textContent, t('viewer.clipboard.allowed'));
      assert.equal($('clipboard-auto-remote').checked, false);
      assert.equal($('clipboard-auto-remote').disabled, true);
      assert.equal($('clipboard-send').disabled, true);
      assert.equal($('clipboard-auto-local').disabled, false);
      assert.equal($('clipboard-copy').disabled, false);
      assert.equal(update(true), t('viewer.clipboard.fileManual'));
      assert.equal($('clipboard-auto-local').disabled, true);
      assert.equal($('clipboard-copy').disabled, false);
      $('clipboard-text').value = 'earlier text';
      rfb.clipboardPolicy = { toRemote: false, toLocal: false };
      assert.equal(update(), t('viewer.clipboard.blocked'));
      assert.equal($('clipboard-text').value, '');
      assert.equal($('clipboard-copy').disabled, true);
      assert.equal($('clipboard-text').disabled, true);
      rfb.clipboardPolicy = { toRemote: true, toLocal: true };
      rfb._viewOnly = true;
      update();
      assert.equal($('clipboard-text').disabled, true);
      assert.equal($('clipboard-send').disabled, true);
      assert.equal($('clipboard-copy').disabled, true);
      rfb._viewOnly = false;
    }
  } finally {
    setLocale(locale, { persist: false });
  }
});
