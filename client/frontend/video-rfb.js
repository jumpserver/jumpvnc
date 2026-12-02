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

    setVideoTarget(mbps, fps) {
      if (this.videoMbps === mbps && this.videoFps === fps) return;
      this.videoMbps = mbps;
      this.videoFps = fps;
      this._qualityLevel = mbps === 0 || mbps === 14 ? 8 : mbps === 8 ? 6 : 3;
      this._compressionLevel = mbps ? 1 : 2;
      this._stopVideoRequests();
      if (this._rfbConnectionState === 'connected') {
        this._sendEncodings();
        // A fresh encoder needs a keyframe; text mode must replace stale video pixels.
        BaseRFB.messages.fbUpdateRequest(this._sock, false, 0, 0, this._fbWidth, this._fbHeight);
      }
    }

    _framebufferUpdate() {
      const complete = super._framebufferUpdate();
      if (complete && this.videoMbps && !this._enabledContinuousUpdates) {
        // noVNC sends the normal request immediately. A throttled WebView timer must never gate it.
        this._stopVideoRequests();
        this._requestsSinceUpdate = 0;
        this._videoRequestTimer = setInterval(() => this._requestVideoUpdate(), Math.floor(1000 / (this.videoTarget?.fps || this.videoFps)));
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
        if (this.videoMbps && supportsH264) {
          list.push(0x4a510000 | this.videoMbps << 8 | this.videoFps, e.encodingH264, 0x4a56454d);
        }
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
