const initialTier = 2;
const tiers = [
  { mbps: 1, fps: 15 },
  { mbps: 3, fps: 15 }, { mbps: 6, fps: 30 }, { mbps: 8, fps: 30 }, { mbps: 14, fps: 60 },
];

export function qualityPreference(name, fps) {
  return {
    name: ['auto', '6', '8', '14', 'sharp'].includes(name) ? name : 'auto',
    fps: [15, 30, 60].includes(Number(fps)) ? Number(fps) : 0,
  };
}

export function applyQuality(rfb, name, fps = 0, tier = initialTier) {
  const preference = qualityPreference(name, fps);
  const mbps = preference.name === 'sharp' ? 0 : Number(preference.name) || tiers[tier].mbps;
  rfb.setVideoTarget(mbps, preference.fps || tiers[tier].fps);
}

function pressureSignals(sample, rtt, baseRTT) {
  const frames = sample.encodings.find(([name]) => name === 'H.264')?.[1] || 0;
  const budget = sample.videoTarget ? 1000 / sample.videoTarget.fps : 100;
  const signals = [];
  if (frames && sample.overBudgetFrames >= Math.ceil(frames / 2)) signals.push('serverBudget');
  if (sample.waitMillis > budget) signals.push('renderWait');
  if (sample.receiveBacklog > 256 * 1024) signals.push('receiveBacklog');
  if (rtt != null && rtt > Math.max(baseRTT * 1.6, baseRTT + 45)) signals.push('rttRise');
  return signals;
}

export function connectionStatus(signals) {
  if (signals.includes('highLatency') || signals.includes('rttRise')) return 'lag';
  if (signals.some(s => ['decodeSlow', 'paintSlow', 'renderWait'].includes(s))) return 'localSlow';
  if (signals.includes('captureSlow') || signals.includes('encodeSlow')) return 'remoteSlow';
  if (signals.some(s => ['writeSlow', 'serverBudget', 'receiveBacklog'].includes(s))) return 'slow';
  return 'normal';
}

// Retain metrics only. The connection profile and the Go session ID stay out of the export.
export function recordDiagnostic(log, sample, network, { transport, managed, receiveMbps, signals, adjustment }) {
  const { width, height, seconds, updatesPerSecond, encodings, captureMethod, encoderMode, videoTarget,
    server, overBudgetFrames, receiveMillis, decodeMillis, paintMillis, waitMillis, queue, peakQueue, receiveBacklog } = sample;
  log.push({
    time: new Date().toISOString(), transport, managed, signals, adjustment,
    network: { receiveMbps, receivedBytes: network?.receivedBytes, sentBytes: network?.sentBytes,
      elapsedSeconds: network?.elapsedSeconds, rttMillis: network?.rttMillis ?? null },
    width, height, seconds, updatesPerSecond, encodings, captureMethod, encoderMode, videoTarget,
    server, overBudgetFrames, receiveMillis, decodeMillis, paintMillis, waitMillis, queue, peakQueue, receiveBacklog,
  });
  if (log.length > 60) log.shift();
}

// Observe all encodings. Only the existing confirmed H.264 policy below changes quality.
export class ConnectionQuality {
  baseRTT = Infinity;
  previous = [];
  lastServer = null;
  serverPressure = [];

  update(sample, rtt) {
    if (rtt != null) this.baseRTT = Math.min(this.baseRTT, rtt);
    if (!sample) {
      this.previous = [];
      this.lastServer = null;
      this.serverPressure = [];
      return ['sampling'];
    }
    const signals = pressureSignals(sample, rtt, this.baseRTT);
    if (rtt >= 150 && !signals.includes('rttRise')) signals.push('highLatency');
    const server = sample.updatesPerSecond ? sample.server : null;
    const remote = [];
    if (sample.updatesPerSecond) {
      const fps = server?.fps || sample.videoTarget?.fps;
      const budget = fps ? 1000 / fps : 100;
      if (server?.captureMillis > budget) remote.push('captureSlow');
      if (server?.encodeMillis > budget || server?.encodeOver) remote.push('encodeSlow');
      if (server?.writeMillis > budget || server?.writeOver) remote.push('writeSlow');
      if (sample.decodeMillis > budget) signals.push('decodeSlow');
      if (sample.paintMillis > budget) signals.push('paintSlow');
    }
    const sustained = signals.filter(reason => this.previous.includes(reason));
    // Two viewer ticks may share the same report on a slow-changing desktop.
    if (server !== this.lastServer) {
      this.serverPressure = remote.filter(reason => this.previous.includes(reason));
      this.lastServer = server;
    }
    sustained.push(...this.serverPressure);
    this.previous = signals.concat(remote);
    if (sustained.includes('encodeSlow') || sustained.includes('writeSlow')) {
      return sustained.filter(reason => reason !== 'serverBudget');
    }
    if (sustained.length) return sustained;
    if (!sample.updatesPerSecond) return [sample.receiveBacklog || sample.queue ? 'sampling' : 'noUpdates'];
    return this.previous.length ? ['sampling'] : ['stable'];
  }
}

// Sample once per metrics window. Only adapt after the peer confirms the target.
export class AdaptiveQuality {
  tier = initialTier;
  busy = 0;
  healthy = 0;
  baseRTT = Infinity;
  lastChange = null;
  networkPressure = false;
  congested = 0;
  clear = 0;

  update(sample, rtt, receiveMbps, requestedMbps, requestedFps, autoBitrate = true, autoFps = true) {
    if (rtt != null) this.baseRTT = Math.min(this.baseRTT, rtt);
    const target = sample.videoTarget;
    const frames = sample.encodings.find(([name]) => name === 'H.264')?.[1] || 0;
    if (!target || target.mbps !== requestedMbps ||
        target.fps !== Math.min(requestedFps, target.maxFps)) {
      this.busy = this.healthy = this.congested = this.clear = 0;
      if (!target) this.networkPressure = false;
      return false;
    }
    const reasons = pressureSignals(sample, rtt, this.baseRTT);
    if (sample.receiveMillis > Math.max(80, 2000 / target.fps)) reasons.push('slowReceive');
    const traffic = frames || sample.receiveBacklog;
    const limited = traffic && (reasons.includes('slowReceive') || reasons.includes('receiveBacklog') ||
      (reasons.includes('rttRise') && receiveMbps >= 0.5));
    this.congested = limited ? this.congested + 1 : 0;
    this.clear = limited || reasons.includes('rttRise') ? 0 : this.clear + 1;
    if (this.congested >= 2) this.networkPressure = true;
    if (this.clear >= 4) this.networkPressure = false;
    if (!traffic || (!autoBitrate && !autoFps)) {
      this.busy = this.healthy = 0;
      return false;
    }
    const pressure = reasons.length > 0;
    const motion = sample.updatesPerSecond >= target.fps * 0.65 || receiveMbps >= target.mbps * 0.75;
    this.busy = pressure ? this.busy + 1 : 0;
    this.healthy = motion && !pressure ? this.healthy + 1 : 0;
    const step = this.busy >= 2 ? -1 : this.healthy >= 8 ? 1 : 0;
    // The legacy floor is 3 Mbps. CPU pressure alone should not sacrifice more detail.
    const canLower = autoBitrate && target.lowBitrate && this.congested >= 2;
    const floor = canLower ? 0 : Math.min(1, this.tier);
    const next = Math.max(floor, Math.min(tiers.length - 1, this.tier + step));
    if (next === this.tier) return false;
    this.lastChange = { direction: step < 0 ? 'lowered' : 'raised', reasons };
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
    // A screen-to-screen copy doesn't change the codec of the pixel stream.
    if (name !== 'CopyRect') this.lastEncoding = name;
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
      waitMillis: w.waits ? w.waitMs / w.waits : null,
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
    const sent = current.sentBytes - previous.sentBytes;
    return {
      receiveMbps: bytes * 8 / seconds / 1e6,
      receiveBytesPerSecond: bytes / seconds,
      sendBytesPerSecond: sent >= 0 ? sent / seconds : null,
    };
  }
}

// Use actual probe times, not repeated readings of the last RTT on each UI tick.
export function latencyTrend(history) {
  const ceiling = Math.max(40, ...history.map(s => s.rttMillis));
  let line = '', area = '', start, end, change = 0, pairs = 0;
  for (const [i, sample] of history.entries()) {
    const prev = history[i - 1];
    const x = +(224 * (1 - sample.ageMillis / 60000)).toFixed(1);
    const y = +(40 * (1 - sample.rttMillis / ceiling)).toFixed(1);
    if (!prev || prev.ageMillis - sample.ageMillis > 15000) {
      // Don't bridge a gap longer than the lifetime of an RTT reading.
      if (end) area += `V40H${start}Z`;
      start = x;
      line += `M${x} ${y}`;
      area += `M${x} ${y}`;
    } else {
      change += Math.abs(sample.rttMillis - prev.rttMillis);
      pairs++;
      line += `L${x} ${y}`;
      area += `L${x} ${y}`;
    }
    end = { x, y };
  }
  if (end) area += `V40H${start}Z`;
  const mean = change / pairs;
  const variation = pairs < 3 ? 'sampling' : mean <= 10 ? 'stable' : mean <= 30 ? 'slight' : 'high';
  return { line, area, end, variation };
}

export function formatReceiveRate(mbps) {
  if (mbps == null) return { value: '—', unit: '' };
  return mbps < 1
    ? { value: (mbps * 1000).toFixed(1), unit: 'kbps' }
    : { value: mbps.toFixed(1), unit: 'Mbps' };
}
