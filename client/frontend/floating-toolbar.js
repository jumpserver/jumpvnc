import KeyTable from './node_modules/@novnc/novnc/core/input/keysym.js';
import { setI18nText, t } from './i18n.js';

export function syncSecureAttention(button, desktopName, viewOnly = false) {
  // Older Windows servers included the capture backend in the RFB desktop name.
  button.hidden = ![
    'JumpVNC Server / LibVNCServer / Windows',
    'JumpVNC Server / LibVNCServer / Windows DXGI',
    'SuperVNC Server / LibVNCServer / Windows DXGI',
  ].includes(desktopName);
  button.disabled = button.hidden || viewOnly;
}

const gap = 8;
const clamp = (n, max) => Math.max(gap, Math.min(n, max - gap));
function place(element, x, y) {
  element.style.left = Math.round(x) + 'px';
  element.style.top = Math.round(y) + 'px';
}

export function menuPosition({ width, height }, trigger, menu, options) {
  const x = clamp(trigger.left, width - menu.width);
  const y = clamp(trigger.bottom + gap, height - menu.height);
  const before = x - gap - options.width;
  const side = before >= gap ? before : x + menu.width + gap;
  const stacked = side + options.width > width - gap;
  return { x, y, subX: stacked ? clamp(x, width - options.width) : side, stacked };
}

export function floatingToolbar($, unlock, focusDesktop, onPinned) {
  const rail = $('floating-toolbar');
  const trigger = $('tools-trigger');
  const shortcuts = $('tool-shortcuts');
  const pin = $('toolbar-pin');
  const fullGrip = $('fullscreen-toolbar-grip');
  const dialog = $('control-center');
  const menu = $('tool-menu');
  const options = $('tool-options');
  const back = $('tool-back');
  const desktop = $('vnc-screen');
  const rows = [...menu.querySelectorAll('[data-pane]')];
  const diagnostics = $('session-diagnostics');
  const qualityPane = $('quality-pane');
  const qualityEntry = $('diag-quality');
  let connected = false, fullScreen = false, pinned = false, clickOnly = false;
  let expandTimer, collapseTimer, hoverTimer, current;
  let lastHover = -Infinity;

  function layoutRail() {
    const width = desktop.clientWidth;
    rail.classList.toggle('compact', width < 680);
    rail.classList.toggle('minimal', width < 340);
    // Keep the toolbar over the desktop when the file panel is open.
    rail.style.maxWidth = Math.max(0, width - 2 * gap) + 'px';
    const crowded = width < rail.offsetWidth + 2 * gap || rail.scrollWidth > rail.clientWidth;
    rail.style.visibility = crowded ? 'hidden' : '';
    if (crowded) {
      if (dialog.open) dialog.close();
      return;
    }
    place(rail, clamp((innerWidth - rail.offsetWidth) / 2, width - rail.offsetWidth), gap);
  }
  function layout() {
    if (!rail.hidden) layoutRail();
    if (!dialog.open) return;
    // Measure even when the submenu is closed. When it replaces its parent,
    // returning to the same pointer position must not reopen it on hover.
    const optionWidth = options.offsetWidth || parseFloat(getComputedStyle(options).width);
    const height = innerHeight;
    const rect = menu.getBoundingClientRect();
    const anchor = fullScreen ? rail.getBoundingClientRect() : { left: (innerWidth - rect.width) / 2, bottom: 0 };
    const { x, y, subX, stacked } = menuPosition({ width: innerWidth, height },
      anchor, rect, { width: optionWidth });
    clickOnly = stacked;
    place(menu, x, y);
    menu.classList.toggle('stacked', !!current && stacked);
    if (current) {
      back.hidden = !stacked;
      const top = stacked ? y : y + current.offsetTop - menu.scrollTop - gap;
      place(options, subX, clamp(top, height - options.offsetHeight));
    }
  }

  function cancelTimers() {
    clearTimeout(expandTimer);
    clearTimeout(collapseTimer);
  }
  function peek(active) {
    cancelTimers();
    const hidden = !fullScreen || !connected || !(active || pinned || dialog.open);
    if (rail.hidden !== hidden) {
      rail.hidden = hidden;
      fullGrip.setAttribute('aria-expanded', String(!hidden));
    }
    layout();
  }
  function leave() {
    cancelTimers();
    if (!pinned && !dialog.open && !rail.hidden) {
      collapseTimer = setTimeout(() => {
        if (!rail.matches(':hover') && !rail.querySelector(':focus-visible')) peek(false);
      }, 320);
    }
  }
  function grip(action) {
    if (!connected || !fullScreen) return;
    if (action === 'leave') {
      lastHover = -Infinity;
      leave();
      return;
    }
    cancelTimers();
    if (action === 'enter') {
      if (rail.hidden) expandTimer = setTimeout(() => {
        lastHover = performance.now();
        peek(true);
      }, 300);
      return;
    }
    // A click can land just after the hover delay expires.
    if (action === 'toggle' && performance.now() - lastHover < 220) return;
    if (rail.hidden) {
      peek(true);
      if (action === 'keyboard') trigger.focus({ preventScroll: true });
    } else {
      setPinned(false);
      close();
      focusDesktop();
    }
  }
  rail.addEventListener('pointerenter', cancelTimers);
  rail.addEventListener('pointerleave', leave);
  rail.addEventListener('focusin', cancelTimers);
  rail.addEventListener('focusout', leave);
  rail.addEventListener('keydown', event => {
    if (event.key === 'Escape' && !dialog.open && !pinned) {
      event.preventDefault();
      close();
      focusDesktop();
    }
  });
  fullGrip.addEventListener('pointerenter', event => {
    if (event.pointerType === 'mouse' && !event.buttons) grip('enter');
  });
  fullGrip.addEventListener('pointerdown', cancelTimers);
  fullGrip.addEventListener('pointerleave', () => grip('leave'));
  fullGrip.addEventListener('click', event => grip(event.detail ? 'toggle' : 'keyboard'));
  desktop.addEventListener('pointerdown', () => {
    if (!pinned && !dialog.open) peek(false);
  }, true);

  function choices(select, container, ...entries) {
    const buttons = Array.from(select.options, option => {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'choice';
      setI18nText(button, option.dataset.i18n);
      button.addEventListener('click', () => {
        select.value = option.value;
        select.dispatchEvent(new Event('change'));
      });
      container.append(button);
      return button;
    });
    return () => {
      buttons.forEach((button, index) => button.setAttribute('aria-pressed', String(index === select.selectedIndex)));
      const label = select.selectedOptions[0]?.text.split(' · ')[0] ?? '';
      for (const entry of entries) entry.querySelector('.tool-value').textContent = label;
    };
  }
  const syncQuality = choices($('quality-profile'), $('quality-choices'), menu.querySelector('[data-pane="quality"]'), qualityEntry);
  const syncMouse = choices($('cursor-mode'), $('mouse-choices'), menu.querySelector('[data-pane="mouse"]'));
  function refresh() {
    syncQuality();
    if (!dialog.open) return;
    syncMouse();
    const windowValue = menu.querySelector('[data-pane="window"] .tool-value');
    const selected = $('display-controls').querySelector('.choice[aria-pressed="true"]');
    windowValue.textContent = selected?.textContent || $('zoom-percent').value + '%';
    if (current?.hidden) select();
    else layout();
  }

  // Both dialogs use the same controls, including the live frame-rate limits.
  qualityEntry.addEventListener('click', () => {
    diagnostics.append(qualityPane);
    qualityPane.hidden = false;
    qualityPane.scrollTop = 0;
    qualityPane.querySelector('[aria-pressed="true"]').focus();
  });
  function returnQualityPane() {
    if (qualityPane.parentElement !== diagnostics) return;
    qualityPane.hidden = true;
    options.append(qualityPane);
  }
  $('diag-quality-back').addEventListener('click', () => {
    returnQualityPane();
    qualityEntry.focus();
  });
  diagnostics.addEventListener('close', returnQualityPane);

  function focusable(group) {
    return [...group.querySelectorAll('button:enabled, input:enabled, select:enabled')].filter(el => el.offsetWidth);
  }

  function select(row) {
    clearTimeout(hoverTimer);
    if (current !== row) {
      if (current === $('unlock-toggle')) $('unlock-dialog').close();
      current?.setAttribute('aria-expanded', 'false');
      current = row;
      current?.setAttribute('aria-expanded', 'true');
      options.scrollTop = 0;
    }
    const key = current?.dataset.pane;
    options.hidden = !current;
    for (const section of options.querySelectorAll('[data-section]')) section.hidden = section.dataset.section !== key;
    if (current) setI18nText(back.querySelector('span'), current.querySelector('span').dataset.i18n);
    if (key === 'security') unlock.open();
    layout();
  }
  function backToMenu() {
    const previous = current;
    select();
    previous?.focus({ preventScroll: true });
  }
  function close() {
    if (dialog.open) dialog.close();
    peek(false);
  }
  dialog.addEventListener('close', () => {
    if (dialog.open) return;
    select();
    if (rail.parentElement === dialog) dialog.before(rail);
    trigger.setAttribute('aria-expanded', 'false');
    peek(false);
    if (document.activeElement !== fullGrip) focusDesktop();
  });
  dialog.addEventListener('click', event => {
    if (event.target === dialog) close();
  });
  dialog.addEventListener('cancel', event => {
    if (!current) return;
    event.preventDefault();
    backToMenu();
  });
  function toggleMenu() {
    if (dialog.open) return close();
    // Use the native modal boundary to keep clicks and keys off the remote
    // canvas. The shortcuts remain usable while a menu is open.
    if (fullScreen) {
      if (rail.hidden) peek(true);
      dialog.prepend(rail);
    }
    trigger.setAttribute('aria-expanded', 'true');
    dialog.showModal();
    peek(true);
    refresh();
  }
  trigger.addEventListener('click', toggleMenu);
  function setPinned(value) {
    const changed = pinned !== value;
    pinned = value;
    pin.setAttribute('aria-pressed', String(pinned));
    pin.dataset.i18nTitle = pin.dataset.i18nAriaLabel = pinned ? 'viewer.toolbar.unpin' : 'viewer.toolbar.pin';
    pin.title = t(pin.dataset.i18nTitle);
    pin.setAttribute('aria-label', pin.title);
    if (changed) onPinned();
  }
  trigger.dataset.i18nTitle = 'viewer.toolbar.controls';
  trigger.title = t(trigger.dataset.i18nTitle);
  setPinned(false);
  pin.addEventListener('click', () => {
    setPinned(!pinned);
    close();
    focusDesktop();
  });
  for (const button of shortcuts.querySelectorAll('button:not(#toolbar-pin)')) button.addEventListener('click', close);
  for (const row of rows) {
    row.addEventListener('pointerenter', event => {
      if (clickOnly || event.pointerType !== 'mouse' || row.disabled) return;
      clearTimeout(hoverTimer);
      hoverTimer = setTimeout(() => {
        if (dialog.open && !clickOnly && !row.hidden && !row.disabled) select(row);
      }, 145);
    });
    row.addEventListener('pointerleave', () => clearTimeout(hoverTimer));
    row.addEventListener('click', event => {
      select(row);
      if (event.detail === 0) focusable(options).find(el => el !== back)?.focus();
    });
  }
  back.addEventListener('click', backToMenu);
  menu.addEventListener('scroll', layout);
  dialog.addEventListener('keydown', event => {
    // WebKit does not always deliver cancel to the outer modal after
    // interacting with the inline Windows settings dialog.
    if (event.key === 'Escape' && !event.isComposing) {
      event.preventDefault();
      if (current) backToMenu();
      else close();
      return;
    }
    if (event.target.matches('input, select')) return;
    if (event.key === 'ArrowLeft' && current) {
      event.preventDefault();
      backToMenu();
    } else if (event.key === 'ArrowRight' && event.target.dataset.pane) {
      event.preventDefault();
      event.target.click();
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const group = options.contains(event.target) ? options : menu;
      const buttons = focusable(group);
      const index = buttons.indexOf(event.target);
      const next = event.key === 'ArrowDown' ? index + 1 : (index < 0 ? 0 : index) - 1;
      buttons[(next + buttons.length) % buttons.length]?.focus();
    }
  });
  const resize = new ResizeObserver(layout);
  for (const node of [rail, desktop, menu, options]) resize.observe(node);
  const changes = new MutationObserver(refresh);
  for (const node of [$('fit-window'), $('actual-size'), $('zoom-slider'), $('sound-toggle'), $('unlock-toggle')]) {
    changes.observe(node, { attributes: true, attributeFilter: ['aria-pressed', 'aria-valuetext', 'hidden'] });
  }
  window.addEventListener('resize', layout);
  function setConnected(active) {
    if (connected === active) return;
    connected = active;
    fullGrip.hidden = !connected || !fullScreen;
    close();
  }
  function setFullScreen(active) {
    if (fullScreen === active) return;
    fullScreen = active;
    fullGrip.hidden = !connected || !fullScreen;
    close();
  }
  function nativeAction(action, client) {
    if (!connected) return;
    if (action === 'pin' || action === 'unpin') setPinned(action === 'pin');
    if (action === 'dismiss' || action === 'pin' || action === 'unpin') return close();
    // The security pane is a non-modal dialog inside the menu.
    if (document.querySelector('dialog[open]:not(#control-center, #control-center dialog)')) return;
    if (action === 'settings') return toggleMenu();
    if (!client || client.viewOnly) return;
    close();
    const cad = $('send-secure-attention');
    if (action === 'files' && !$('files-toggle').hidden) $('files-toggle').click();
    if (action === 'clipboard') $('clipboard-toggle').click();
    if (action === 'cad' && !cad.hidden) cad.click();
    if (action === 'win-key' && !cad.hidden) {
      client.sendKey(KeyTable.XK_Super_L, 'MetaLeft');
      focusDesktop();
    }
    if (action === 'alt-tab') {
      client.sendKey(KeyTable.XK_Alt_L, 'AltLeft', true);
      try {
        client.sendKey(KeyTable.XK_Tab, 'Tab');
      } finally {
        client.sendKey(KeyTable.XK_Alt_L, 'AltLeft', false);
      }
      focusDesktop();
    }
  }
  return { close, refresh, setConnected, setFullScreen, grip, nativeAction, get pinned() { return pinned; } };
}
