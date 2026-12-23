import { t } from './i18n.js';

// Only the native viewer handles stored credentials. Poll for lock state on
// the foreground, authenticated desktop, never for a JumpServer launch.
export function unlockControls($, call, prepareDialog, pauseClipboard) {
  const dialog = $('unlock-dialog');
  const prompt = $('unlock-prompt');
  const tool = $('unlock-toggle');
  const gear = $('unlock-gear');
  const quick = $('unlock-quick');
  const password = $('unlock-password');
  const auto = $('unlock-auto');
  const lock = $('unlock-lock');
  let foreground = false;
  let session, timer, pending, promptAction;

  function render() {
    const state = session?.state;
    tool.hidden = !foreground || !state?.supported;
    $('unlock-shortcut').hidden = tool.hidden || !state?.locked;
    const busy = !!session?.busy;
    tool.disabled = gear.disabled = quick.disabled = $('unlock-fields').disabled = busy;
    password.disabled = $('unlock-save').disabled = busy;
    $('unlock-label').textContent = session?.unlocking ? t('viewer.unlock.pending') : t('viewer.unlock.quick');
    $('unlock-forget').hidden = !state?.saved;
    if (!busy) {
      auto.checked = !!state?.auto;
      lock.checked = !!state?.lock;
    }
  }

  function message(id, problem) {
    const node = $(id);
    node.hidden = !problem;
    const key = 'viewer.unlock.problem.' + problem;
    const text = problem ? t(key) : '';
    node.textContent = text === key ? t('viewer.unlock.problem.unavailable') : text;
  }

  function stopPolling() {
    clearTimeout(timer);
    pending = undefined;
  }

  function close() {
    password.value = '';
    if (prompt.open) prompt.close();
    if (dialog.open) dialog.close();
  }

  function reset() {
    stopPolling();
    session = undefined;
    close();
    message('unlock-message');
    render();
  }

  function unavailable() {
    if (!session.state) return reset();
    // A later probe can time out after an unlock. Keep the session ID
    // available for explicit disconnect, but hide unavailable controls.
    session.state = { supported: false, lock: session.state.lock };
    close();
    render();
  }

  function canPoll() {
    return session && session.state?.supported !== false && foreground && !dialog.open && !prompt.open && !session.busy && !pending;
  }

  function schedule() {
    clearTimeout(timer);
    if (canPoll()) timer = setTimeout(poll, 2000);
  }

  async function poll() {
    if (!canPoll()) return;
    clearTimeout(timer);
    const request = pending = call('UnlockStatus', session.id);
    const state = await request.catch(() => null);
    if (request !== pending) return;
    pending = undefined;
    if (!state?.supported) return unavailable();
    const first = session.first;
    session.first = false;
    session.state = state;
    if (!state.locked) message('unlock-message');
    // Never auto-unlock on a later lock, retry, tab activation or reconnect.
    if (first && state.locked && state.saved && state.auto && !state.problem) return unlock(true);
    render();
    schedule();
  }

  async function unlock(automatic) {
    const current = session;
    if (!foreground || !current?.state?.saved || !current.state.locked || current.busy || dialog.open || prompt.open) return;
    stopPolling();
    current.busy = current.unlocking = true;
    message('unlock-message');
    render();
    const state = await call('UnlockWindows', current.id, automatic).catch(() => null);
    if (current !== session) return;
    current.busy = current.unlocking = false;
    if (state && !state.supported) return unavailable();
    if (state) current.state = state;
    message('unlock-message', state?.problem || (!state || state.locked ? 'failed' : ''));
    render();
    schedule();
  }

  function open() {
    if (!foreground || !session?.state?.supported || session.busy || dialog.open || prompt.open) return;
    stopPolling();
    prepareDialog();
    message('unlock-error');
    dialog.showModal();
  }

  function askPassword(action) {
    if (!foreground || !session?.state?.supported || session.busy || prompt.open) return;
    const state = session.state;
    if (state.saved || (action === 'quick' && (!state.locked || dialog.open))) return;
    const feedback = dialog.open ? 'unlock-error' : 'unlock-message';
    if (!state.account) return message(feedback, 'account');
    stopPolling();
    if (!dialog.open) prepareDialog();
    message(feedback);
    message('unlock-prompt-error');
    pauseClipboard(true, session.id);
    promptAction = action;
    $('unlock-name').textContent = state.account;
    $('unlock-save').textContent = action === 'quick' ? t('viewer.unlock.saveAndUnlock') : t('common.save');
    password.value = '';
    prompt.showModal();
  }

  async function save(action) {
    const current = session;
    if (!foreground || !current?.state?.supported || current.busy) return;
    const entering = action === 'quick' || action === 'auto';
    if (entering ? !prompt.open : !dialog.open || prompt.open) return;
    const error = entering ? 'unlock-prompt-error' : 'unlock-error';
    if (entering && !password.value) return message(error, 'invalid');
    current.busy = true;
    message(error);
    render();
    const forget = action === 'forget';
    const request = call('SaveUnlock', current.id, entering ? password.value : '',
      !forget && (action === 'auto' || auto.checked), !forget && lock.checked, forget);
    password.value = '';
    const state = await request.catch(() => null);
    if (current !== session) return;
    current.busy = false;
    if (state && !state.supported) return unavailable();
    if (state && !state.problem) {
      current.state = state;
      message('unlock-message');
      // Cancelling or leaving the tab while a save is pending cancels the unlock.
      const unlockNow = action === 'quick' && prompt.open && state.locked && state.saved;
      if (entering && prompt.open) prompt.close();
      if (unlockNow) return unlock(false);
    } else {
      message(error, state?.problem || 'storage');
    }
    render();
    schedule();
  }

  quick.addEventListener('click', () => session?.state?.saved ? unlock(false) : askPassword('quick'));
  tool.addEventListener('click', open);
  gear.addEventListener('click', open);
  $('unlock-forget').addEventListener('click', () => save('forget'));
  $('unlock-form').addEventListener('submit', event => { event.preventDefault(); save(promptAction); });
  auto.addEventListener('change', () => {
    if (auto.checked && !session?.state?.saved) {
      auto.checked = false;
      askPassword('auto');
    } else save('options');
  });
  lock.addEventListener('change', () => save('options'));
  $('unlock-close').addEventListener('click', close);
  $('unlock-cancel').addEventListener('click', () => prompt.close());
  prompt.addEventListener('close', () => {
    if (prompt.open) return;
    password.value = $('unlock-name').textContent = '';
    pauseClipboard(false);
    poll();
  });
  dialog.addEventListener('close', poll);

  return {
    connect(id, { transport, fromJumpServer, fromJumpServerFile, reconnecting }) {
      reset();
      if (transport !== 'subsystem' || fromJumpServer || fromJumpServerFile) return;
      session = { id, first: foreground && !reconnecting };
      return poll();
    },
    setForeground(active) {
      foreground = active;
      if (active) return poll();
      if (session) session.first = false;
      stopPolling();
      close();
      render();
    },
    async beforeDisconnect() {
      const id = session?.id;
      const lock = session?.state?.lock;
      reset();
      if (!id) return true;
      return call('LockBeforeDisconnect', id).catch(() => !lock);
    },
    close,
    reset,
  };
}
