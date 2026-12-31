import { setI18nText, t } from './i18n.js';

export function connectionProgress($) {
  const progress = $('connection-progress');
  const steps = $('connection-steps');
  const elapsed = $('connection-time');
  let started, timer;

  function show(confirmationSeconds) {
    clearInterval(timer);
    steps.hidden = !!confirmationSeconds;
    progress.hidden = false;
    const until = Date.now() + confirmationSeconds * 1000;
    const tick = () => {
      elapsed.textContent = confirmationSeconds
        ? t('svnc.Countdown', { seconds: Math.max(0, Math.ceil((until - Date.now()) / 1000)) })
        : t('viewer.status.elapsed', { seconds: Math.floor((Date.now() - started) / 1000) });
    };
    tick();
    timer = setInterval(tick, 1000);
  }

  return {
    start() {
      started = Date.now();
      $('server-connected').hidden = true;
      setI18nText($('connection-step'), 'viewer.status.connectingServer');
      show(0);
    },
    confirm: show,
    serverConnected() {
      $('server-connected').hidden = false;
      setI18nText($('connection-step'), 'viewer.status.waitingDesktop');
      if (steps.hidden) show(0);
    },
    stop() {
      clearInterval(timer);
      progress.hidden = true;
    },
  };
}
