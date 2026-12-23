import { t } from './i18n.js';

// Only the native viewer handles stored credentials. Poll for lock state on
// the foreground, authenticated desktop, never for a JumpServer launch.
export function unlockControls($, call, prepareDialog, pauseClipboard) {
  const dialog = $('unlock-dialog');
  const tool = $('unlock-toggle');
  const gear = $('unlock-gear');
  const quick = $('unlock-quick');
  const account = $('unlock-account');
  const password = $('unlock-password');
  const auto = $('unlock-auto');
  const lock = $('unlock-lock');
  let foreground = false;
  let session, timer, pending;

  function render() {
    const state = session?.state;
    tool.hidden = !foreground || !state?.supported;
    $('unlock-shortcut').hidden = tool.hidden || !state?.locked;
    tool.disabled = gear.disabled = quick.disabled = $('unlock-fields').disabled = !!session?.busy;
    $('unlock-label').textContent = session?.unlocking ? t('viewer.unlock.pending') :
      state?.saved ? t('viewer.unlock.quick') : t('viewer.unlock.setup');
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

  function reset() {
    stopPolling();
    session = undefined;
    password.value = account.value = '';
    if (dialog.open) dialog.close();
    message('unlock-message');
    render();
  }

  function schedule() {
    clearTimeout(timer);
    if (session && foreground && !dialog.open && !session.busy) timer = setTimeout(poll, 2000);
  }

  async function poll() {
    if (!session || !foreground || dialog.open || session.busy || pending) return;
    clearTimeout(timer);
    const request = pending = call('UnlockStatus', session.id);
    const state = await request.catch(() => null);
    if (request !== pending) return;
    pending = undefined;
    if (!state?.supported) {
      if (!session.state) return reset();
      // A later probe can time out after an unlock. Keep the session ID
      // available for explicit disconnect, but hide unavailable controls.
      session.state = { lock: session.state.lock };
      render();
      return;
    }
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
    if (!foreground || !current?.state?.saved || !current.state.locked || current.busy || dialog.open) return;
    stopPolling();
    current.busy = current.unlocking = true;
    message('unlock-message');
    render();
    const state = await call('UnlockWindows', current.id, automatic).catch(() => null);
    if (current !== session) return;
    current.busy = current.unlocking = false;
    if (state?.supported) current.state = state;
    message('unlock-message', state?.problem || (!state?.supported || state.locked ? 'failed' : ''));
    render();
    schedule();
  }

  function edit() {
    if (!session || session.busy || !dialog.open) return;
    pauseClipboard(true, session.id);
    account.value = session.state.account || '';
    password.value = '';
    $('unlock-edit-fields').hidden = $('unlock-actions').hidden = false;
    $('unlock-saved').hidden = true;
    $('unlock-forget').hidden = !session.state.saved;
    $('unlock-save').textContent = session.state.locked ? t('viewer.unlock.saveAndUnlock') : t('common.save');
    (account.value ? password : account).focus();
  }

  function open() {
    if (!foreground || !session?.state || session.busy || dialog.open) return;
    stopPolling();
    prepareDialog();
    const state = session.state;
    auto.checked = !!state.auto;
    lock.checked = !!state.lock;
    $('unlock-name').textContent = state.account || '';
    $('unlock-saved').hidden = !state.saved;
    $('unlock-edit-fields').hidden = $('unlock-actions').hidden = !!state.saved;
    message('unlock-error');
    dialog.showModal();
    if (!state.saved) edit();
  }

  async function save(mode) {
    const current = session;
    if (!foreground || !current || current.busy || !dialog.open) return;
    const forget = mode === 'forget';
    const editing = mode === 'edit';
    if (editing && (!account.value.trim() || !password.value)) return message('unlock-error', 'invalid');
    current.busy = true;
    message('unlock-error');
    render();
    const username = editing ? account.value.trim() : current.state.account;
    const request = call('SaveUnlock', current.id, forget ? '' : username,
      editing ? password.value : '', !forget && auto.checked, !forget && lock.checked);
    password.value = '';
    const state = await request.catch(() => null);
    if (current !== session) return;
    current.busy = false;
    const unlockNow = editing && current.state.locked && dialog.open;
    if (state?.supported && !state.problem) {
      current.state = state;
      message('unlock-message');
      if (mode !== 'options') dialog.close();
      if (unlockNow && state.locked) return unlock(false);
    } else {
      auto.checked = !!current.state.auto;
      lock.checked = !!current.state.lock;
      message('unlock-error', state?.problem || 'storage');
    }
    render();
    schedule();
  }

  quick.addEventListener('click', () => session?.state?.saved ? unlock(false) : open());
  tool.addEventListener('click', open);
  gear.addEventListener('click', open);
  $('unlock-edit').addEventListener('click', edit);
  $('unlock-forget').addEventListener('click', () => save('forget'));
  $('unlock-form').addEventListener('submit', event => { event.preventDefault(); save('edit'); });
  for (const input of [auto, lock]) input.addEventListener('change', () => {
    if ($('unlock-edit-fields').hidden) save('options');
  });
  for (const id of ['unlock-close', 'unlock-cancel']) $(id).addEventListener('click', () => dialog.close());
  dialog.addEventListener('close', () => {
    if (dialog.open) return;
    password.value = account.value = '';
    pauseClipboard(false);
    poll();
  });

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
      if (dialog.open) dialog.close();
      render();
    },
    async beforeDisconnect() {
      const id = session?.id;
      const lock = session?.state?.lock;
      reset();
      if (!id) return true;
      return call('LockBeforeDisconnect', id).catch(() => !lock);
    },
    reset,
  };
}
