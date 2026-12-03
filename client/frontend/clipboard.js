import { t } from './i18n.js';

const normalize = text => text.replace(/\r\n|\r/g, '\n');

// Serialize native reads/writes so a delayed read cannot echo a remote update.
export function clipboardSync({ read, prepare, send, automatic = () => true, changed = () => {}, report = () => {} }) {
  let stopped = false;
  let lastText;
  let queue = Promise.resolve();
  const enqueue = action => {
    const next = queue.then(() => stopped ? undefined : action());
    queue = next.catch(() => {});
    return next;
  };
  return {
    sync(force = false) {
      return enqueue(async () => {
        if (!automatic()) return;
        const value = await read();
        if (stopped || !automatic() || !value.focused || !value.hasText) return;
        const text = normalize(value.text);
        if (!force && text === lastText) return;
        send(text);
        lastText = text;
        changed(text);
        report(t('viewer.clipboard.syncedToRemote'));
      });
    },
    receive(value, manual = false) {
      return enqueue(async () => {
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
        const text = normalize(value);
        if (!await prepare(text, automatic()) || stopped) return;
        send(text);
        lastText = text;
        report(t('viewer.clipboard.sent'));
      });
    },
    stop() { stopped = true; },
  };
}
