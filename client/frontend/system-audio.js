export const qemuAudioEncoding = -259;
const sampleRate = 44100;
const bytesPerFrame = 4;

// QEMU Audio uses independent server messages, so the desktop can stay idle while sound plays.
export function audioRFB(Base) {
  return class extends Base {
    _handleRect() {
      if (this._FBU.encoding !== qemuAudioEncoding) return super._handleRect();
      this.audioSupported = true;
      this.dispatchEvent(new Event('audiocapability'));
      return true;
    }

    requestAudio(enabled) {
      if (!this.audioSupported || this._rfbConnectionState !== 'connected') return;
      const sock = this._sock;
      if (enabled) {
        sock.sQpush8(255); sock.sQpush8(1); sock.sQpush16(2);
        sock.sQpush8(3); sock.sQpush8(2); sock.sQpush32(sampleRate);
      }
      sock.sQpush8(255); sock.sQpush8(1); sock.sQpush16(enabled ? 0 : 1);
      sock.flush();
    }

    _normalMsg() {
      const sock = this._sock;
      if (this._FBU.rects > 0 || sock.rQpeek8() !== 255) return super._normalMsg();
      if (sock.rQwait('audio header', 4)) return false;
      const header = sock.rQpeekBytes(4, false);
      if (!this.audioSupported || header[1] !== 1 || header[2] !== 0 || header[3] > 2) {
        return this._fail('Invalid RFB audio message');
      }
      const op = header[3];
      if (op === 2) {
        if (sock.rQwait('audio length', 8)) return false;
        const bytes = sock.rQpeekBytes(8, false);
        const length = new DataView(bytes.buffer, bytes.byteOffset, 8).getUint32(4);
        if (length > sampleRate * bytesPerFrame || length % bytesPerFrame) return this._fail('Invalid PCM length');
        if (sock.rQwait('audio samples', 8 + length)) return false;
        sock.rQskipBytes(8);
        const pcm = sock.rQshiftBytes(length, false);
        this.onAudioSamples?.(pcm);
      } else {
        sock.rQskipBytes(4);
        this.dispatchEvent(new CustomEvent('audiostream', { detail: op === 1 }));
      }
      return true;
    }
  };
}

export class SystemAudioPlayer {
  constructor(context, volume) {
    this.context = context;
    this.gain = context.createGain();
    this.gain.gain.value = volume;
    this.gain.connect(context.destination);
    this.next = 0;
  }

  play(bytes) {
    const ctx = this.context;
    if (ctx.state !== 'running' || !bytes.length || this.next > ctx.currentTime + 0.2) return;
    const frames = bytes.length / bytesPerFrame;
    const buffer = ctx.createBuffer(2, frames, sampleRate);
    const pcm = new DataView(bytes.buffer, bytes.byteOffset, bytes.length);
    for (let channel = 0; channel < 2; channel++) {
      const out = buffer.getChannelData(channel);
      for (let i = 0; i < frames; i++) out[i] = pcm.getInt16(i * bytesPerFrame + channel * 2, true) / 32768;
    }
    const source = ctx.createBufferSource();
    source.buffer = buffer;
    source.connect(this.gain);
    if (this.next < ctx.currentTime + 0.005) this.next = ctx.currentTime + 0.045;
    source.start(this.next);
    this.next += buffer.duration;
  }

  close() {
    this.gain.disconnect();
    this.context.close().catch(() => {});
  }
}
