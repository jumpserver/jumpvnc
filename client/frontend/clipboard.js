import { t } from './i18n.js';

const normalize = text => text.replace(/\r\n|\r/g, '\n');

export function updateClipboardControls($, rfb, manualOnly, automatic) {
  for (const [direction, id, action] of [['toRemote', 'remote', 'send'], ['toLocal', 'local', 'copy']]) {
    const policy = rfb.clipboardPolicy?.[direction];
    const allowed = rfb.clipboardAllowed(direction);
    const control = $('clipboard-auto-' + id);
    control.disabled = !allowed || manualOnly;
    control.checked = !control.disabled && automatic(direction);
    $('clipboard-policy-' + id).textContent = policy === false ? t('viewer.clipboard.denied') :
      policy === true ? t('viewer.clipboard.allowed') : t('viewer.clipboard.unknown');
    $('clipboard-' + action).disabled = !allowed;
  }
  const blocked = $('clipboard-send').disabled && $('clipboard-copy').disabled;
  $('clipboard-text').disabled = blocked;
  if (blocked) {
    $('clipboard-text').value = '';
    return t('viewer.clipboard.blocked');
  }
  if (manualOnly) return t('viewer.clipboard.fileManual');
  const outgoing = $('clipboard-auto-remote').checked;
  const incoming = $('clipboard-auto-local').checked;
  if (outgoing && incoming) return t('viewer.clipboard.autoSync');
  if (outgoing) return t('prefs.clipboardToRemote');
  if (incoming) return t('prefs.clipboardToLocal');
  return t('viewer.clipboard.manual');
}

// Serialize native reads/writes so a delayed read cannot echo a remote update.
export function clipboardSync({
  read, prepare, send, automatic = () => true, allowed = () => true, changed = () => {}, report = () => {},
}) {
  const autoSend = () => allowed('toRemote') && automatic('toRemote');
  let stopped = false;
  let paused = false;
  let lastText;
  let queue = Promise.resolve();
  const enqueue = (action, onStop) => {
    const next = queue.then(() => stopped ? onStop : action()).catch(error => {
      if (stopped) return onStop;
      throw error;
    });
    queue = next.catch(() => {});
    return next;
  };
  function syncText(value, force) {
    if (stopped || paused || !autoSend() || !value.focused || !value.hasText) return;
    const text = normalize(value.text);
    if (!force && text === lastText) return;
    send(text);
    lastText = text;
    changed(text);
    report(t('viewer.clipboard.syncedToRemote'));
  }
  return {
    // The native clipboard guard also protects the next tab after this edit.
    pause(value) { paused = value; },
    sync(force = false) {
      return enqueue(async () => {
        if (paused || !autoSend()) return;
        syncText(await read(), force);
      });
    },
    // Only a user paste may request native files. The text preference does
    // not disable an explicit, separately confirmed SFTP transfer.
    paste(readPaste, current, preview, discard) {
      return enqueue(async () => {
        if (paused || !current()) return true;
        const value = await readPaste(autoSend());
        if (stopped || paused || !current() || !value.focused) {
          if (value.files) discard?.(value.files.id);
          return true;
        }
        if (value.files) {
          preview(value.files);
          return true;
        }
        syncText(value, true);
        return false;
      }, true);
    },
    receive(value, manual = false) {
      return enqueue(async () => {
        if (paused || !allowed('toLocal')) return;
        const text = normalize(value);
        changed(text);
        if (!manual && !automatic('toLocal')) return;
        if (await prepare(text, true) && !stopped) {
          lastText = text;
          report(t('viewer.clipboard.syncedToLocal'));
        }
      });
    },
    send(value) {
      return enqueue(async () => {
        if (paused || !allowed('toRemote')) return;
        const text = normalize(value);
        if (!await prepare(text, automatic('toRemote')) || stopped || paused || !allowed('toRemote')) return;
        send(text);
        lastText = text;
        report(t('viewer.clipboard.sent'));
      });
    },
    stop() { stopped = true; lastText = undefined; },
  };
}
