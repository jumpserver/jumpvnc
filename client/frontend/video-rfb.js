// SPDX-License-Identifier: MPL-2.0
// Adapted from noVNC (Copyright (C) 2019 The noVNC authors).
// Encoding selection adapter for the pinned noVNC 1.7.0. Keep its capability
// checks and pseudo encodings; advertise H.264 only in the explicit video mode.
// The corresponding noVNC implementation is MPL-2.0 (bundled with the app).
import { qemuAudioEncoding } from './system-audio.js';
import { captureStatusEncoding, cursorStatusEncoding } from './rfb-performance.js';

export function videoRFB(BaseRFB, encodings, supportsH264) {
  return class VideoRFB extends BaseRFB {
    get cursorMode() { return this._cursorMode ?? 'auto'; }
    set cursorMode(value) {
      if (!['auto', 'remote', 'local'].includes(value) || value === this.cursorMode) return;
      const needsNegotiation = value === 'remote' || this.cursorMode === 'remote';
      this._cursorMode = value;
      if (this._rfbConnectionState !== 'connected') return;
      if (needsNegotiation) {
        // Drop the previous shape until the peer sends its current one.
        this._cursorImage = BaseRFB.cursors.none;
        this._sendEncodings();
        BaseRFB.messages.fbUpdateRequest(this._sock, false, 0, 0, this._fbWidth, this._fbHeight);
      }
      this._refreshCursor();
    }

    get preferVideo() { return this._preferVideo || false; }
    set preferVideo(value) {
      const changed = this.preferVideo !== Boolean(value);
      this._preferVideo = Boolean(value);
      if (!this._preferVideo) this._stopVideoRequests();
      if (changed && this._rfbConnectionState === 'connected') {
        this._sendEncodings();
        // Switching back to lossless-capable RFB must replace all video pixels,
        // including static areas that would not otherwise be marked dirty.
        BaseRFB.messages.fbUpdateRequest(this._sock, false, 0, 0, this._fbWidth, this._fbHeight);
      }
    }

    _framebufferUpdate() {
      const complete = super._framebufferUpdate();
      if (complete && this.preferVideo && !this._enabledContinuousUpdates) {
        // noVNC sends the normal request immediately. A throttled WebView timer must never gate it.
        this._stopVideoRequests();
        this._requestsSinceUpdate = 0;
        this._videoRequestTimer = setInterval(() => this._requestVideoUpdate(), 33);
      }
      return complete;
    }

    _requestVideoUpdate() {
      if (this._rfbConnectionState !== 'connected' || this._enabledContinuousUpdates ||
          this._flushing || this._display.pending() || this._sock.rQlen() >= 64 * 1024) {
        this._stopVideoRequests();
        return;
      }
      BaseRFB.messages.fbUpdateRequest(this._sock, true, 0, 0, this._fbWidth, this._fbHeight);
      // The normal request and at most three speculative ones can be coalesced by the server.
      if (++this._requestsSinceUpdate >= 3) this._stopVideoRequests();
    }

    _stopVideoRequests() {
      clearInterval(this._videoRequestTimer);
      this._videoRequestTimer = null;
    }

    _disconnect() {
      this._stopVideoRequests();
      super._disconnect();
    }

    _sendEncodings() {
      const e = encodings;
      const list = [e.encodingCopyRect];
      if (this._fbDepth === 24) {
        if (this.preferVideo && supportsH264) list.push(e.encodingH264, 0x4a56454d); // JumpVNC encoder metadata
        list.push(e.encodingTight, e.encodingTightPNG, e.encodingZRLE,
          e.encodingJPEG, e.encodingHextile, e.encodingRRE, e.encodingZlib);
      }
      list.push(e.encodingRaw,
        e.pseudoEncodingQualityLevel0 + this._qualityLevel,
        e.pseudoEncodingCompressLevel0 + this._compressionLevel);
      for (const name of ['DesktopSize', 'LastRect', 'QEMUExtendedKeyEvent', 'QEMULedEvent',
        'ExtendedDesktopSize', 'Xvp', 'Fence', 'ContinuousUpdates', 'DesktopName',
        'ExtendedClipboard', 'ExtendedMouseButtons']) list.push(e['pseudoEncoding' + name]);
      if (this._fbDepth === 24 && this.cursorMode !== 'remote') list.push(e.pseudoEncodingVMwareCursor, e.pseudoEncodingCursor);
      list.push(cursorStatusEncoding, captureStatusEncoding, qemuAudioEncoding);
      BaseRFB.messages.clientEncodings(this._sock, list);
    }
  };
}
