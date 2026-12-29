import { t } from './i18n.js';

const normalize = text => text.replace(/\r\n|\r/g, '\n');

export function updateClipboardControls($, rfb, automatic) {
  const send = rfb.clipboardAllowed('toRemote');
  const copy = rfb.clipboardAllowed('toLocal');
  $('clipboard-send').disabled = !send;
  $('clipboard-copy').disabled = !copy;
  const blocked = !send && !copy;
  $('clipboard-text').disabled = blocked;
  if (blocked) {
    $('clipboard-policy').textContent = '';
    $('clipboard-text').value = '';
    return t('viewer.clipboard.blocked');
  }
  $('clipboard-policy').textContent = !rfb.clipboardPolicy ? t('viewer.clipboard.unknown') :
    !send ? t('viewer.clipboard.copyOnly') : !copy ? t('viewer.clipboard.sendOnly') : t('viewer.clipboard.both');
  return automatic ? t('viewer.clipboard.autoSync') : t('viewer.clipboard.manual');
}

// Serialize native reads/writes so a delayed read cannot echo a remote update.
export function clipboardSync({
  read, prepare, send, automatic = () => true, allowed = () => true, changed = () => {}, report = () => {},
}) {
  const autoSend = () => allowed('toRemote') && automatic();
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
        if (!manual && !automatic()) return;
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
        if (!await prepare(text, automatic()) || stopped || paused || !allowed('toRemote')) return;
        send(text);
        lastText = text;
        report(t('viewer.clipboard.sent'));
      });
    },
    stop() { stopped = true; lastText = undefined; },
  };
}
