import { scaleCursor, densityCursor } from './cursor-image.js';
import { monitorLayout, sameLayout } from './monitor-layout.js';

export function bindModifiers(target, keyboard, commandAsControl) {
  // Native/synthetic WebView input can carry modifier flags without a
  // separate modifier keydown. Reconcile before noVNC handles the key.
  const modifiers = event => {
    const mappings = [
      ['shiftKey', 'ShiftLeft', 'ShiftRight', 0xffe1],
      ['ctrlKey', 'ControlLeft', 'ControlRight', 0xffe3],
      ['metaKey', 'MetaLeft', 'MetaRight', 0xffeb],
    ];
    if (commandAsControl()) mappings.push(['altKey', 'AltLeft', 'AltRight', 0xffe9]);
    // Release old modifiers first: Command and Control can map to the
    // same remote key when switching between successive shortcuts.
    for (const [flag, left, right] of mappings) {
      if (event.code === left || event.code === right) continue;
      const held = keyboard._keyDownList;
      if (!event[flag]) {
        for (const code of [left, right]) {
          if (code in held) keyboard._sendKeyEvent(held[code], code, false);
        }
      }
    }
    for (const [flag, left, right, sym] of mappings) {
      if (event.code === left || event.code === right) continue;
      const held = keyboard._keyDownList;
      if (event[flag] && !(left in held) && !(right in held)) {
        keyboard._sendKeyEvent(sym, left, true);
      }
    }
  };
  target?.addEventListener('keydown', modifiers, true);
  target?.addEventListener('keyup', modifiers, true);
}

// Compatibility adapter for the pinned noVNC 1.7.0 and native LibVNCServer backends.
export function nativeRFB(BaseRFB) {
  return class NativeRFB extends BaseRFB {
    // Read the whole remote framebuffer, never local dialogs or the scaled viewport.
    desktopPreview() {
      const source = this._display?._backbuffer;
      if (!source?.width || !source.height) return;
      const scale = Math.min(1, 512 / Math.max(source.width, source.height));
      const preview = document.createElement('canvas');
      preview.width = Math.max(1, Math.round(source.width * scale));
      preview.height = Math.max(1, Math.round(source.height * scale));
      const ctx = preview.getContext('2d');
      if (!ctx) return;
      ctx.drawImage(source, 0, 0, preview.width, preview.height);
      return preview.toDataURL('image/jpeg', 0.8).split(',')[1];
    }

    constructor(...args) {
      super(...args);
      bindModifiers(this._canvas, this._keyboard, () => this.commandAsControl);
      this._canvas?.addEventListener('blur', () => this.releaseDesktopInput());
    }

    _refreshCursor() {
      if (this.cursorMode === 'remote' || (this.cursorMode === 'auto' &&
          (this.cursorPresentation === 'embedded' || this.cursorPresentation === 'hidden'))) {
        if (this._cursor?._target) this._cursor.clear();
        return;
      }
      const original = this._cursorImage;
      // Keep noVNC's local dot fallback at its normal CSS size.
      if (!original || this._shouldShowDotCursor()) return super._refreshCursor();
      const scale = this._display?.scale ?? 1;
      const density = globalThis.devicePixelRatio || 1;
      if (this._nativeCursor?.image !== original || this._nativeCursor.scale !== scale || this._nativeCursor.density !== density) {
        this._nativeCursor = { image: original, scale, density, scaled: scaleCursor(original, scale) };
      }
      this._cursorImage = this._nativeCursor.scaled;
      try {
        const result = super._refreshCursor();
        const target = this._cursor?._target;
        // noVNC's native cursor path uses a PNG URL. Keep touch/fallback
        // overlays untouched; image-set gives native Retina cursors real pixels
        // without doubling their CSS size or their click hotspot.
        if (density > 1 && original.w && original.h && target?.style.cursor.startsWith('url(') && globalThis.CSS?.supports) {
          if (this._nativeCursor.css === undefined) {
            const high = scaleCursor(original, scale * density);
            this._nativeCursor.css = densityCursor(high, density, this._nativeCursor.scaled, document, CSS.supports.bind(CSS));
          }
          if (this._nativeCursor.css) target.style.cursor = this._nativeCursor.css;
        }
        return result;
      }
      finally { this._cursorImage = original; }
    }

    get desktopScale() { return this._display.scale; }

    _handleExtendedDesktopSize() {
      // Peek only. noVNC owns framing, resize acknowledgements and negotiation.
      if (this._sock.rQwait('ExtendedDesktopSize', 4)) return false;
      const bytes = 4 + 16 * this._sock.rQpeek8();
      if (this._sock.rQwait('ExtendedDesktopSize', bytes)) return false;
      this._incomingScreens = monitorLayout(this._sock.rQpeekBytes(bytes, false), this._FBU.width, this._FBU.height);
      try { return super._handleExtendedDesktopSize(); }
      finally { this._incomingScreens = undefined; }
    }

    _resize(width, height) {
      const next = this._incomingScreens || [];
      const changed = !sameLayout(this.monitors || [], next);
      const refresh = changed && (this.monitors?.length > 1 || this.selectedMonitor) &&
        this._rfbConnectionState === 'connected';
      if (changed) this.releaseDesktopInput();
      // noVNC preserves pixels across a resize. A moved display must not
      // briefly show the previous occupant of its new coordinates.
      if (refresh) this._display.fillRect(0, 0, this._fbWidth, this._fbHeight, [0, 0, 0]);
      this.monitors = next;
      if (this.selectedMonitor) {
        this.selectedMonitor = next.find(s => s.id === this.selectedMonitor.id);
        if (!this.selectedMonitor) this.monitorMissing = true;
      }
      super._resize(width, height);
      if (refresh) {
        this._display.flip();
        BaseRFB.messages.fbUpdateRequest(this._sock, false, 0, 0, width, height);
      }
      if (changed) this.onMonitorLayout?.();
    }

    selectMonitor(id) {
      const monitor = this.monitors.find(s => s.id === id);
      if (id != null && !monitor) return;
      this.releaseDesktopInput();
      this.monitorMissing = false;
      this.selectedMonitor = monitor;
      this._updateClip();
      this._updateScale();
      this._screen.scrollTo(0, 0);
    }

    _updateClip() {
      const m = this.selectedMonitor;
      if (!m) return super._updateClip();
      // Use noVNC's viewport so fit, manual zoom and input share one transform.
      const d = this._display;
      if (!d.clipViewport) d.clipViewport = true;
      d.viewportChangeSize(m.width, m.height);
      d.viewportChangePos(m.x - d._viewportLoc.x, m.y - d._viewportLoc.y);
    }

    releaseDesktopInput() {
      clearTimeout(this._mouseMoveTimer);
      this._mouseMoveTimer = null;
      this._keyboard?._allKeysUp();
      if (this._mouseButtonMask) this._sendMouse(this._mousePos.x, this._mousePos.y, 0);
      this._mouseButtonMask = 0;
    }

    _sendMouse(x, y, mask) {
      if (this.monitorMissing) return;
      if (mask) this._mousePos = { x, y };
      super._sendMouse(x, y, mask);
    }

    monitorPointer(x, y, mask) {
      if (!this._viewOnly && this._rfbConnectionState === 'connected') {
        BaseRFB.messages.pointerEvent(this._sock, x, y, mask);
      }
    }

    get canPan() {
      const screen = this._screen;
      return screen.scrollWidth > screen.clientWidth || screen.scrollHeight > screen.clientHeight;
    }

    panBy(dx, dy) {
      this._screen.scrollBy(dx, dy);
    }

    // noVNC's scale controls both canvas rendering and pointer coordinates.
    // Keep the same remote point under the centre when switching zoom levels.
    setDesktopScale(scale) {
      const screen = this._screen;
      const old = this.desktopScale || 1;
      const cx = screen.scrollWidth <= screen.clientWidth ? (this.selectedMonitor?.width ?? this._display.width) / 2
        : (screen.scrollLeft + screen.clientWidth / 2) / old;
      const cy = screen.scrollHeight <= screen.clientHeight ? (this.selectedMonitor?.height ?? this._display.height) / 2
        : (screen.scrollTop + screen.clientHeight / 2) / old;
      this._fixedScale = scale;
      this.scaleViewport = scale == null;
      if (scale) screen.scrollTo(cx * scale - screen.clientWidth / 2, cy * scale - screen.clientHeight / 2);
    }

    // A hidden WebView can connect at 0×0 and suspend noVNC's resize frame.
    restoreFit() {
      if (!this.scaleViewport || this.desktopScale !== 0) return;
      if (this._display.width && this._display.height && this._screen.clientWidth && this._screen.clientHeight) {
        this._updateScale();
      }
    }

    _handleResize() {
      this.restoreFit();
      super._handleResize();
    }

    _updateScale() {
      if (this._fixedScale) {
        this._display.scale = this._fixedScale;
        this._fixScrollbars();
      } else {
        super._updateScale();
      }
      this._refreshCursor();
      this.onViewportChange?.();
    }

    _handleVMwareCursor() {
      // Both the subtype and its padding must arrive before noVNC consumes
      // either byte, including when SSH/WebSocket splits a cursor update.
      if (this._sock.rQwait('VMware cursor header', 2)) return false;
      return super._handleVMwareCursor();
    }

    _handleKeyEvent(keysym, code, down, ...locks) {
      // A Mac's Command shortcuts should operate the Windows/Linux desktop.
      // Change the physical code too: QEMU key events use it, not the keysym.
      if (this.commandAsControl && (code === 'MetaLeft' || code === 'MetaRight')) {
        code = code === 'MetaLeft' ? 'ControlLeft' : 'ControlRight';
        keysym = code === 'ControlLeft' ? 0xffe3 : 0xffe4;
      }
      // noVNC maps Mac Option to Mode_switch/ISO_Level3_Shift. Native Windows
      // desktops need actual Alt events for shortcuts and modifier release.
      if (this.commandAsControl && (code === 'AltLeft' || code === 'AltRight')) {
        keysym = code === 'AltLeft' ? 0xffe9 : 0xffea;
      }
      this._nativeControls ??= new Set();
      if (code === 'ControlLeft' || code === 'ControlRight') {
        if (down) this._nativeControls.add(code);
        else this._nativeControls.delete(code);
      }
      const paste = down && code === 'KeyV' && this._nativeControls.size && this.beforePaste;
      // Ctrl+Shift+V is a terminal shortcut. Preserve its text-only behavior.
      const plain = paste && !Object.keys(this._keyboard?._keyDownList || {}).some(key => /^(Shift|Alt)/.test(key));
      const forward = () => super._handleKeyEvent(keysym, code, down, ...locks);
      if (paste || this._nativeKeyQueue || (code === 'KeyV' && this._consumedV)) {
        const next = (this._nativeKeyQueue || Promise.resolve()).then(async () => {
          if (code === 'KeyV' && this._consumedV) {
            if (!down) this._consumedV = false;
            return;
          }
          if (paste && await this.beforePaste(plain)) {
            this._consumedV = true;
            // The confirmation moves focus off the canvas before keyup.
            this._keyboard?._allKeysUp();
            return;
          }
          forward();
        }).catch(error => this.onClipboardError?.(error));
        this._nativeKeyQueue = next;
        next.then(() => { if (this._nativeKeyQueue === next) this._nativeKeyQueue = undefined; });
        return;
      }
      return forward();
    }

    clipboardAllowed(direction) {
      return !this._viewOnly && this.clipboardPolicy?.[direction] !== false;
    }

    _handleServerCutText() {
      // noVNC can answer a Request from its cached Notify text or request
      // remote text on Notify without going through the clipboard panel.
      const REQUEST = 1 << 25;
      if (!this.clipboardAllowed('toRemote')) this._clipboardText = null;
      if (!this.clipboardAllowed('toLocal')) this._clipboardServerCapabilitiesActions[REQUEST] = false;
      const previous = this._clipboardServerCapabilitiesFormats;
      const result = super._handleServerCutText();
      if (previous !== this._clipboardServerCapabilitiesFormats) {
        // Resend after negotiation; the first sync may have used Latin-1.
        if (this.clipboardAllowed('toRemote')) this.dispatchEvent(new Event('clipboardcapabilities'));
      }
      return result;
    }

    _handleMouse(event) {
      // Some native WebView event sources report buttons=0 even on mousedown.
      // The changed button still identifies the press; preserve normal browser
      // masks (including multiple held buttons) whenever they are available.
      if (event.type === 'mousedown' && event.buttons === 0) {
        const pressed = [1, 4, 2, 8, 16][event.button];
        if (pressed) Object.defineProperty(event, 'buttons', { value: pressed, configurable: true });
      }
      return super._handleMouse(event);
    }

    clipboardPasteFrom(text) {
      if (!this.clipboardAllowed('toRemote')) return;
      const TEXT = 1, NOTIFY = 1 << 27, PROVIDE = 1 << 28;
      // LibVNCServer 0.9.15 accepts unsolicited UTF-8 Provide but does not
      // advertise Notify. noVNC otherwise falls back to lossy Latin-1.
      if (this._rfbConnectionState === 'connected' &&
          this._clipboardServerCapabilitiesFormats[TEXT] &&
          this._clipboardServerCapabilitiesActions[PROVIDE] &&
          !this._clipboardServerCapabilitiesActions[NOTIFY]) {
        BaseRFB.messages.extendedClipboardProvide(this._sock, [TEXT], [text]);
        return;
      }
      return super.clipboardPasteFrom(text);
    }
  };
}
