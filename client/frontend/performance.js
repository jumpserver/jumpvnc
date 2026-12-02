const tiers = [
  { mbps: 3, fps: 15 }, { mbps: 6, fps: 30 }, { mbps: 8, fps: 30 }, { mbps: 14, fps: 60 },
];

export function qualityPreference(name, fps) {
  return {
    name: ['auto', '6', '8', '14', 'sharp'].includes(name) ? name : 'auto',
    fps: [15, 30, 60].includes(Number(fps)) ? Number(fps) : 0,
  };
}

export function applyQuality(rfb, name, fps = 0, tier = 1) {
  const preference = qualityPreference(name, fps);
  const mbps = preference.name === 'sharp' ? 0 : Number(preference.name) || tiers[tier].mbps;
  rfb.setVideoTarget(mbps, preference.fps || tiers[tier].fps);
}

// Sample once per metrics window. Only adapt after the peer confirms the target.
export class AdaptiveQuality {
  tier = 1;
  busy = 0;
  healthy = 0;
  baseRTT = Infinity;

  update(sample, rtt, receiveMbps, requestedMbps, requestedFps) {
    if (rtt != null) this.baseRTT = Math.min(this.baseRTT, rtt);
    const target = sample.videoTarget;
    const frames = sample.encodings.find(([name]) => name === 'H.264')?.[1] || 0;
    if (!target || !frames || target.mbps !== requestedMbps ||
        target.fps !== Math.min(requestedFps, target.maxFps)) {
      this.busy = this.healthy = 0;
      return false;
    }
    const budget = 1000 / target.fps;
    const pressure = sample.overBudgetFrames >= Math.ceil(frames / 2) ||
      sample.waitMillis > budget || sample.receiveBacklog > 256 * 1024 ||
      (rtt != null && rtt > Math.max(this.baseRTT * 1.6, this.baseRTT + 45));
    const motion = sample.updatesPerSecond >= target.fps * 0.65 || receiveMbps >= target.mbps * 0.75;
    this.busy = pressure ? this.busy + 1 : 0;
    this.healthy = motion && !pressure ? this.healthy + 1 : 0;
    const step = this.busy >= 2 ? -1 : this.healthy >= 8 ? 1 : 0;
    const next = Math.max(0, Math.min(tiers.length - 1, this.tier + step));
    if (next === this.tier) return false;
    this.tier = next;
    this.busy = this.healthy = 0;
    return true;
  }
}

function emptyWindow() {
  return { updates: 0, decodeMs: 0, rectangles: 0, paintMs: 0, paints: 0,
    waitMs: 0, waits: 0, peakQueue: 0, encodings: new Map() };
}

export class PerformanceWindow {
  constructor(clock = () => performance.now()) {
    this.clock = clock;
    this.started = clock();
    this.window = emptyWindow();
    this.partialDecodeMs = 0;
    this.lastEncoding = '';
  }

  decode(name, elapsed, complete) {
    this.partialDecodeMs += elapsed;
    if (!complete) return;
    this.window.decodeMs += this.partialDecodeMs;
    this.partialDecodeMs = 0;
    this.window.rectangles++;
    this.window.encodings.set(name, (this.window.encodings.get(name) || 0) + 1);
    this.lastEncoding = name;
  }

  update() { this.window.updates++; }
  paint(elapsed) { this.window.paintMs += elapsed; this.window.paints++; }
  wait(elapsed) { this.window.waitMs += elapsed; this.window.waits++; }
  queue(depth) { this.window.peakQueue = Math.max(this.window.peakQueue, depth); }

  sample(state = {}) {
    const now = this.clock();
    const seconds = (now - this.started) / 1000;
    if (seconds <= 0) return null;
    const w = this.window;
    this.window = emptyWindow();
    this.started = now;
    return {
      ...state, seconds, updatesPerSecond: w.updates / seconds,
      decodeMillis: w.rectangles ? w.decodeMs / w.rectangles : null,
      paintMillis: w.paints ? w.paintMs / w.paints : null,
      waitMillis: w.waits ? w.waitMs / w.waits : 0,
      peakQueue: Math.max(w.peakQueue, state.queue || 0),
      encodings: [...w.encodings].sort((a, b) => b[1] - a[1]),
      lastEncoding: this.lastEncoding,
    };
  }
}

export class NetworkWindow {
  constructor() { this.previous = null; }

  sample(current) {
    const previous = this.previous;
    this.previous = current;
    if (!previous || current.id !== previous.id) return null;
    const seconds = current.elapsedSeconds - previous.elapsedSeconds;
    const bytes = current.receivedBytes - previous.receivedBytes;
    if (seconds <= 0 || bytes < 0) return null;
    return { receiveMbps: bytes * 8 / seconds / 1e6 };
  }
}

export function formatReceiveRate(mbps) {
  if (mbps == null) return { value: '—', unit: '' };
  return mbps < 1
    ? { value: (mbps * 1000).toFixed(1), unit: 'kbps' }
    : { value: mbps.toFixed(1), unit: 'Mbps' };
}
