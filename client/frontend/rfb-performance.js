import { PerformanceWindow } from './performance.js';

const encodingNames = new Map([
  [0, 'Raw'], [1, 'CopyRect'], [2, 'RRE'], [5, 'Hextile'], [6, 'Zlib'],
  [7, 'Tight'], [16, 'ZRLE'], [-260, 'TightPNG'], [21, 'JPEG'], [50, 'H.264'],
]);
export const captureStatusEncoding = 0x4a564350; // JumpVNC "JVCP"
export const cursorStatusEncoding = 0x4a564353; // JVCS: capture method (low nibble), cursor presentation (high nibble)
export const qualityEncoding = 0x4a565131; // JVQ1, fixed 32-byte report

function readQuality(bytes) {
  const data = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const interval = data.getUint32(4);
  if (bytes[0] !== 1 || interval < 1000 || interval > 2500) return null;
  const samples = data.getUint16(24);
  const value = (offset, divisor) => {
    const n = data.getUint32(offset);
    return n === 0xffffffff ? null : n / divisor;
  };
  return {
    method: ['Unavailable', 'DXGI', 'GDI', 'X11', 'Wayland'][bytes[1]],
    encoder: [null, 'Software', 'Hardware'][bytes[2]],
    fps: bytes[3],
    captureMillis: data.getUint16(30) ? value(8, 1000) : null,
    encodeMillis: samples ? value(12, 1000) : null,
    writeMillis: samples ? value(16, 1000) : null,
    videoMbps: samples && bytes[2] ? value(20, 1e6) : null,
    encodeOver: samples && data.getUint16(26) >= samples / 2,
    writeOver: samples && data.getUint16(28) >= samples / 2,
  };
}

// Adapter for the pinned noVNC 1.7.0 internals. It observes the decoder and
// Canvas calls without changing protocol parsing, update requests or rendering.
export function measureRFB(BaseRFB, clock = () => performance.now()) {
  return class MeasuredRFB extends BaseRFB {
    constructor(...args) {
      super(...args);
      this.metrics = new PerformanceWindow(clock);
      this.hadDataUpdate = false;
      const display = this._display;
      const flip = display.flip.bind(display);
      display.flip = (...args) => {
        const bounds = display._damageBounds;
        const paints = (args[0] || !display.pending()) &&
          bounds.right > bounds.left && bounds.bottom > bounds.top;
        const started = clock();
        try { return flip(...args); }
        finally { if (paints) this.metrics.paint(clock() - started); }
      };
      const flush = display.flush.bind(display);
      const observed = new WeakSet();
      display.flush = () => {
        const pending = display.pending();
        const started = clock();
        const promise = flush();
        if (pending && !observed.has(promise)) {
          observed.add(promise);
          promise.then(() => this.metrics.wait(clock() - started), () => {});
        }
        return promise;
      };
    }

    _handleRect() {
      const encoding = this._FBU.encoding;
      if (encoding === qualityEncoding) {
        if (this._sock.rQwait('JumpVNC quality', 32)) return false;
        const bytes = this._sock.rQshiftBytes(32, false);
        const { x, y, width, height } = this._FBU;
        this.serverQuality = x || y || width || height ? null : readQuality(bytes);
        this.reportedAt = clock();
        return true;
      }
      if (encoding !== captureStatusEncoding && encoding !== cursorStatusEncoding) return super._handleRect();
      if (this._sock.rQwait('JumpVNC capture status', 1)) return false;
      const status = this._sock.rQshift8();
      this.captureMethod = ['Unavailable', 'DXGI', 'GDI'][status & 15] || 'Not reported';
      if (this.captureMethod !== this.serverQuality?.method) this.serverQuality = null;
      const presentation = encoding === cursorStatusEncoding
        ? ['unknown', 'separate', 'embedded', 'hidden'][status >> 4] : undefined;
      if (this.cursorPresentation !== presentation) {
        this.cursorPresentation = presentation;
        this._refreshCursor();
      }
      return true;
    }

    _handleDataRect() {
      const encoding = this._FBU.encoding;
      const started = clock();
      // Encoding 50 starts with a 32-bit length and big-endian flags. Peek before
      // noVNC consumes them, and commit only after the full rectangle arrives.
      let encoderMode = null, videoTarget = null, overBudget = false;
      if (encoding === 50 && this._sock.rQlen() >= 8) {
        const [, , , , mbps, fps, status] = this._sock.rQpeekBytes(8, false);
        const flags = status & 3;
        if ([1, 3, 6, 8, 14].includes(mbps) && [15, 30, 60].includes(fps)) {
          videoTarget = { mbps, fps, maxFps: status & 4 ? 60 : 30 };
          videoTarget.lowBitrate = Boolean(status & 16);
          overBudget = Boolean(status & 8);
        }
        encoderMode = flags === 2 ? 'Hardware' : flags === 1 ? 'Software' : 'Not reported';
      }
      let complete = false;
      try {
        complete = super._handleDataRect();
        return complete;
      } finally {
        this.metrics.decode(encodingNames.get(encoding) || String(encoding), clock() - started, complete);
        if (encoding === 50) {
          // Wall time between fragments, excluding decode and paint.
          if (!complete) this.fragmentStart ??= started;
          else if (this.fragmentStart != null) {
            this.receiveMillis = Math.max(this.receiveMillis || 0, started - this.fragmentStart);
            this.fragmentStart = null;
          }
        }
        if (complete) {
          this.hadDataUpdate = true;
          if (encoding !== 1) {
            if (this.serverQuality && Boolean(this.serverQuality.encoder) !== (encoding === 50)) this.serverQuality = null;
            this.encoderMode = encoding === 50 ? encoderMode : 'Inactive';
            this.videoTarget = videoTarget;
          }
          if (overBudget) this.overBudgetFrames = (this.overBudgetFrames || 0) + 1;
        }
        this.metrics.queue(this._display._renderQ.length);
      }
    }

    _framebufferUpdate() {
      const complete = super._framebufferUpdate();
      if (complete) {
        if (this.hadDataUpdate) this.metrics.update();
        this.hadDataUpdate = false;
      }
      return complete;
    }

    _fail(details) {
      this.failureReason = details;
      return super._fail(details);
    }

    _updateCursor(...args) {
      super._updateCursor(...args);
      this.cursorShapeUpdates = (this.cursorShapeUpdates || 0) + 1;
    }

    performanceSnapshot() {
      const receiveMillis = Math.max(this.receiveMillis || 0,
        this.fragmentStart == null ? 0 : clock() - this.fragmentStart);
      this.receiveMillis = 0;
      const overBudgetFrames = this.overBudgetFrames || 0;
      this.overBudgetFrames = 0;
      // Reports ride on pixel updates. Never carry measurements across an idle period.
      const server = this.serverQuality && clock() - this.reportedAt < 3000 ? this.serverQuality : null;
      return this.metrics.sample({
        server, overBudgetFrames, receiveMillis, videoTarget: this.videoTarget,
        captureMethod: server?.method || this.captureMethod || 'Not reported',
        encoderMode: server?.encoder || this.encoderMode || 'Not reported',
        width: this._fbWidth, height: this._fbHeight,
        queue: this._display._renderQ.length, receiveBacklog: this._sock.rQlen(),
        cursorShapeUpdates: this.cursorShapeUpdates || 0,
        cursorWidth: this._cursorImage?.w || 0, cursorHeight: this._cursorImage?.h || 0,
      });
    }
  };
}
