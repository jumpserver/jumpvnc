import { t } from './i18n.js';

const normalize = text => text.replace(/\r\n|\r/g, '\n');
const modeMessage = automatic => t(automatic ? 'viewer.clipboard.autoSync' : 'viewer.clipboard.manual');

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
  return modeMessage(automatic);
}

// Serialize native reads/writes so a delayed read cannot echo a remote update.
export function clipboardSync({
  read, prepare, send, automatic = () => true, allowed = () => true, changed = () => {}, report = () => {},
}) {
  const autoSend = () => allowed('toRemote') && automatic();
  let stopped = false;
  let paused = false;
  let lastText;
  // A queued clipboard operation must not label or replace a newer edit.
  let editRevision = 0;
  // Sync the system clipboard independently of the text being edited.
  let draft = false;
  const canRefresh = revision => !draft && revision === editRevision;
  let queue = Promise.resolve();
  const enqueue = (action, onStop) => {
    const revision = editRevision;
    const next = queue.then(() => stopped ? onStop : action(revision)).catch(error => {
      if (stopped) return onStop;
      throw error;
    });
    queue = next.catch(() => {});
    return next;
  };
  function syncText(value, force, revision) {
    if (stopped || paused || !autoSend() || !value.focused || !value.hasText) return;
    const text = normalize(value.text);
    if (!force && text === lastText) return;
    send(text);
    lastText = text;
    if (!canRefresh(revision)) return;
    changed(text);
    report(t('viewer.clipboard.syncedToRemote'));
  }
  return {
    edit(value) {
      editRevision++;
      draft = !!value && allowed('toRemote');
      if (draft) report(t('viewer.clipboard.unsent'), 'draft');
      else report(modeMessage(automatic()));
    },
    // The native clipboard guard also protects the next tab after this edit.
    pause(value) { paused = value; },
    sync(force = false) {
      return enqueue(async revision => {
        if (paused || !autoSend()) return;
        syncText(await read(), force, revision);
      });
    },
    // Only a user paste may request native files. The text preference does
    // not disable an explicit, separately confirmed SFTP transfer.
    paste(readPaste, current, preview, discard) {
      return enqueue(async revision => {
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
        syncText(value, true, revision);
        return false;
      }, true);
    },
    receive(value, manual = false) {
      return enqueue(async revision => {
        if (paused || !allowed('toLocal')) return;
        const text = normalize(value);
        if (!manual) {
          const auto = automatic();
          if (canRefresh(revision)) {
            changed(text);
            report(modeMessage(auto));
          }
          if (!auto) return;
        }
        if (await prepare(text, true) && !stopped) {
          lastText = text;
          if (revision !== editRevision) return;
          if (manual) return true;
          if (!draft) report(t('viewer.clipboard.syncedToLocal'));
        }
      });
    },
    send(value) {
      return enqueue(async revision => {
        if (paused || !allowed('toRemote')) return;
        const text = normalize(value);
        if (!await prepare(text, automatic()) || stopped || paused || !allowed('toRemote')) return;
        send(text);
        lastText = text;
        if (revision !== editRevision) return;
        draft = false;
        report(t('viewer.clipboard.sent'), 'sent');
      });
    },
    stop() { stopped = true; lastText = undefined; },
  };
}
