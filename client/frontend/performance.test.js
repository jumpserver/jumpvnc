import { displayPreference } from './preferences.js';
import test from 'node:test';
import assert from 'node:assert/strict';
import { AdaptiveQuality, ConnectionQuality, connectionStatus, latencyTrend, recordDiagnostic, qualityPreference, formatReceiveRate, NetworkWindow, PerformanceWindow } from './performance.js';
import { captureStatusEncoding, cursorStatusEncoding, measureRFB, qualityEncoding } from './rfb-performance.js';

test('variation distinguishes high but steady latency from changes between actual probes', () => {
  const level = (...values) => latencyTrend(values.map((rttMillis, i) => ({
    rttMillis, ageMillis: (values.length - i - 1) * 5000,
  }))).variation;
  assert.equal(level(20), 'sampling');
  assert.equal(level(100, 110, 100), 'sampling');
  assert.equal(level(190, 200, 190, 200), 'stable');
  assert.equal(level(10, 20, 60, 30), 'slight');
  assert.equal(level(10, 60, 12, 90), 'high');
});

test('the trend preserves time spacing, gaps and a nonzero scale on loopback', () => {
  const trend = latencyTrend([{ ageMillis: 45000, rttMillis: 0 }, { ageMillis: 30000, rttMillis: 20 },
    { ageMillis: 0, rttMillis: 40 }]);
  assert.equal(trend.line, 'M56 40L112 20M224 0');
  assert.deepEqual(trend.end, { x: 224, y: 0 });
  assert.equal(trend.variation, 'sampling');
  assert.equal(latencyTrend([{ ageMillis: 0, rttMillis: 0 }]).end.y, 40);
});

test('a moved rectangle preserves the pixel codec until the next complete pixel update', () => {
  const metrics = new PerformanceWindow(() => 0);
  metrics.decode('H.264', 3, true);
  metrics.decode('CopyRect', 0, true);
  metrics.decode('Tight', 1, false);
  assert.equal(metrics.lastEncoding, 'H.264');
  metrics.decode('Tight', 1, true);
  assert.equal(metrics.lastEncoding, 'Tight');
});

test('send and receive rates use independent byte counters and the elapsed interval', () => {
  const metrics = new NetworkWindow();
  const sample = (elapsedSeconds, sentBytes, receivedBytes) =>
    metrics.sample({ id: 'a', elapsedSeconds, sentBytes, receivedBytes });
  assert.equal(sample(1, 100, 1000), null);
  assert.deepEqual(sample(3, 1100, 501000),
    { receiveMbps: 2, receiveBytesPerSecond: 250000, sendBytesPerSecond: 500 });
  assert.equal(sample(4, 0, 501000).sendBytesPerSecond, null);
});

test('one plain status summarizes pressure and leaves idle desktops healthy', () => {
  for (const reason of ['sampling', 'stable', 'noUpdates']) assert.equal(connectionStatus([reason]), 'normal');
  assert.equal(connectionStatus(['receiveBacklog', 'rttRise']), 'lag');
  assert.equal(connectionStatus(['renderWait', 'paintSlow']), 'localSlow');
  assert.equal(connectionStatus(['encodeSlow', 'writeSlow']), 'remoteSlow');
  assert.equal(connectionStatus(['serverBudget']), 'slow');
});

test('diagnostic export keeps 60 recent measurements and excludes session details', () => {
  const log = [];
  const sample = { server: { encodeMillis: 4.2 }, decodeMillis: 8, clipboard: 'private' };
  const info = { transport: 'subsystem', managed: true, signals: ['encodeSlow'],
    adjustment: { direction: 'lowered', reasons: ['serverBudget'] }, host: 'private' };
  for (let i = 1; i <= 65; i++) recordDiagnostic(log, sample, { id: 'private', elapsedSeconds: i }, info);
  assert.equal(log.length, 60);
  assert.equal(log[0].network.elapsedSeconds, 6);
  assert.equal(log.at(-1).network.rttMillis, null);
  assert.equal(log.at(-1).server.encodeMillis, 4.2);
  assert.equal(log.at(-1).adjustment.direction, 'lowered');
  assert(!JSON.stringify(log).includes('private'));
});

test('JVQ1 is optional, consumes exactly one report and expires independently of the picture', () => {
  let now = 0, available = 31, consumed = 0;
  const data = new Uint8Array(44).subarray(12);
  data.set([1, 3, 2, 30]);
  const view = new DataView(data.buffer, data.byteOffset);
  [1000, 0, 42350, 0xffffffff, 5750000].forEach((n, i) => view.setUint32(4 + 4 * i, n));
  [28, 17, 0, 30].forEach((n, i) => view.setUint16(24 + 2 * i, n));
  class Base {
    _display = { flip() {}, flush() {}, _renderQ: [] };
    _FBU = { encoding: qualityEncoding };
    _sock = {
      rQwait: (_, length) => length > available, rQlen: () => 0,
      rQshiftBytes(length) { consumed += length; return data; },
    };
    _framebufferUpdate() { return this._handleRect(); }
    _handleDataRect() { return true; }
  }
  const rfb = new (measureRFB(Base, () => now))();
  assert.equal(rfb._framebufferUpdate(), false);
  assert.equal(consumed, 0);
  available = 32;
  assert.equal(rfb._framebufferUpdate(), true);
  assert.equal(consumed, 32);
  now = 1000;
  const sample = rfb.performanceSnapshot();
  assert.equal(sample.updatesPerSecond, 0);
  assert.equal(sample.decodeMillis, null);
  assert.equal(sample.waitMillis, null);
  assert.equal(sample.captureMethod, 'X11');
  assert.equal(sample.encoderMode, 'Hardware');
  assert.equal(sample.server.captureMillis, 0);
  assert.equal(sample.server.encodeMillis, 42.35);
  assert.equal(sample.server.writeMillis, null);
  assert.equal(sample.server.videoMbps, 5.75);
  assert.ok(sample.server.encodeOver);
  now = 3000;
  assert.equal(rfb.performanceSnapshot().server, null);
  rfb._framebufferUpdate();
  rfb._FBU.encoding = 7;
  rfb._handleDataRect();
  now++;
  assert.equal(rfb.performanceSnapshot().server, null);
  rfb._FBU.encoding = qualityEncoding;
  data.set([1, 3, 0, 0]);
  view.setUint16(30, 0);
  rfb._framebufferUpdate();
  now++;
  const tight = rfb.performanceSnapshot();
  assert.equal(tight.server.encodeMillis, 42.35);
  assert.equal(tight.server.videoMbps, null);
  assert.equal(tight.server.captureMillis, null);
  for (const [width, interval] of [[1, 1000], [0, 999], [0, 2501]]) {
    rfb._FBU.width = width;
    view.setUint32(4, interval);
    assert.equal(rfb._framebufferUpdate(), true);
    now++;
    assert.equal(rfb.performanceSnapshot().server, null);
  }
  view.setUint32(4, 1000);
  data[0] = 2;
  assert.equal(rfb._framebufferUpdate(), true);
  assert.equal(consumed, 224);
  now++;
  assert.equal(rfb.performanceSnapshot().server, null);
});

test('quality separates persistent stage pressure, idle frames and absent data', () => {
  const quality = new ConnectionQuality();
  const sample = { videoTarget: { fps: 30 }, encodings: [['H.264', 30]], updatesPerSecond: 30, overBudgetFrames: 22,
    server: { captureMillis: 2, encodeMillis: 42, writeMillis: 3 } };
  assert.deepEqual(quality.update(null, 20), ['sampling']);
  assert.deepEqual(quality.update(sample, 20), ['sampling']);
  assert.deepEqual(quality.update(sample, 20), ['serverBudget']);
  sample.server = { ...sample.server };
  assert.deepEqual(quality.update(sample, 20), ['encodeSlow']);
  assert.deepEqual(quality.update(sample, 20), ['encodeSlow']);
  assert.deepEqual(quality.update({ ...sample, server: null }, 20), ['serverBudget']);
  const idle = { ...sample, encodings: [], updatesPerSecond: 0 };
  assert.deepEqual(quality.update(idle, 20), ['noUpdates']);
  const plain = { encodings: [['Tight', 1]], updatesPerSecond: 1 };
  assert.deepEqual(quality.update(plain, null), ['stable']);
  const loaded = { ...plain, waitMillis: 135, receiveBacklog: 300000, server: { writeMillis: 125 } };
  assert.deepEqual(quality.update(loaded, 130), ['sampling']);
  loaded.server = { ...loaded.server };
  assert.deepEqual(quality.update(loaded, 130), ['renderWait', 'receiveBacklog', 'rttRise', 'writeSlow']);
  assert.deepEqual(quality.update(plain, 20), ['stable']);
});

test('a single slow capture cannot trigger sustained pressure while the next report is pending', () => {
  const quality = new ConnectionQuality();
  const sample = { encodings: [['Tight', 1]], updatesPerSecond: 1, server: { captureMillis: 152 } };
  assert.deepEqual(quality.update(sample, null), ['sampling']);
  assert.deepEqual(quality.update(sample, null), ['sampling']);
  assert.deepEqual(quality.update({ ...sample, server: { captureMillis: 132 } }, null), ['captureSlow']);
  assert.deepEqual(quality.update({ ...sample, server: null }, null), ['stable']);
});

test('slow local calls, render backlog and high latency are independent of server diagnostics', () => {
  const quality = new ConnectionQuality();
  let now = 0;
  const metrics = new PerformanceWindow(() => now);
  const tick = (slow, rtt) => {
    metrics.decode('H.264', slow ? 41 : 1, true);
    metrics.paint(slow ? 52 : 2);
    if (slow) metrics.wait(166);
    metrics.update();
    now += 1000;
    return quality.update(metrics.sample({ videoTarget: { fps: 30 }, receiveBacklog: slow ? 320000 : 0 }), rtt);
  };
  assert.deepEqual(tick(true, 210), ['sampling']);
  assert.deepEqual(tick(true, 201), ['renderWait', 'receiveBacklog', 'highLatency', 'decodeSlow', 'paintSlow']);
  assert.deepEqual(tick(false, null), ['stable']);
});

test('capture and encoder diagnostics follow server reports, including fallback and idle periods', () => {
  class Base {
    constructor() {
      this._display = { _renderQ: [], flip() {}, flush() {} };
      this._FBU = {};
    }
    _handleDataRect() { return this.complete; }
    _refreshCursor() { this.refreshes = (this.refreshes || 0) + 1; }
  }
  let now = 0;
  const viewer = new (measureRFB(Base, () => ++now))();
  let byte = 1, available = true;
  viewer._sock = { rQwait: () => !available, rQshift8: () => byte, rQlen: () => 8,
    rQpeekBytes: () => Uint8Array.of(0, 0, 0, 0, 0, 0, byte, 0) };
  assert.equal(viewer.performanceSnapshot().captureMethod, 'Not reported');
  viewer._FBU.encoding = captureStatusEncoding;
  for (const [code, method] of [[1, 'DXGI'], [0, 'Unavailable'], [2, 'GDI']]) {
    byte = code;
    assert.equal(viewer._handleRect(), true);
    assert.equal(viewer.performanceSnapshot().captureMethod, method);
  }
  available = false;
  assert.equal(viewer._handleRect(), false);
  viewer._FBU.encoding = cursorStatusEncoding;
  assert.equal(viewer._handleRect(), false);
  assert.equal(viewer.cursorPresentation, undefined);
  available = true;
  for (const [status, presentation] of [[0x21, 'embedded'], [0x31, 'hidden'], [0x12, 'separate'], [0x12, 'separate']]) {
    byte = status;
    assert.equal(viewer._handleRect(), true);
    assert.equal(viewer.cursorPresentation, presentation);
  }
  assert.equal(viewer.refreshes, 3);
  viewer._FBU.encoding = 50;
  viewer.complete = true;
  for (const [code, mode] of [[0, 'Not reported'], [1, 'Software'], [2, 'Hardware']]) {
    byte = code;
    viewer._handleDataRect();
    assert.equal(viewer.performanceSnapshot().encoderMode, mode);
  }
  viewer.complete = false;
  byte = 1;
  viewer._handleDataRect();
  assert.equal(viewer.performanceSnapshot().encoderMode, 'Hardware');
  viewer.complete = true;
  viewer._FBU.encoding = 7;
  viewer._handleDataRect();
  assert.equal(viewer.performanceSnapshot().encoderMode, 'Inactive');
  assert.equal(viewer.performanceSnapshot().captureMethod, 'GDI');
});

test('receive throughput distinguishes missing and idle samples and switches at 1 Mbps', () => {
  assert.deepEqual(formatReceiveRate(null), { value: '—', unit: '' });
  assert.deepEqual(formatReceiveRate(0), { value: '0.0', unit: 'kbps' });
  assert.deepEqual(formatReceiveRate(0.3404), { value: '340.4', unit: 'kbps' });
  assert.deepEqual(formatReceiveRate(1), { value: '1.0', unit: 'Mbps' });
});

test('network rates use elapsed time and reset on reconnect or counter reset', () => {
  const metrics = new NetworkWindow();
  const sample = (id, elapsedSeconds, receivedBytes) => metrics.sample({ id, elapsedSeconds, receivedBytes });
  assert.equal(sample('a', 1, 100), null);
  assert.equal(sample('a', 3.5, 3125100).receiveMbps, 10);
  assert.equal(sample('a', 13.5, 15625100).receiveMbps, 10);
  assert.equal(sample('b', 0.2, 200), null);
  assert.equal(sample('b', 1.2, 1250200).receiveMbps, 10);
  assert.equal(sample('b', 2, 0), null);
  assert.equal(sample('b', 2, 0), null);
});

test('partial rectangles accumulate decode cost without counting fragments as updates', () => {
  let now = 0;
  class FakeRFB {
    constructor() {
      this._fbWidth = 1920;
      this._fbHeight = 1080;
      this._sock = { rQlen: () => 8 };
      this._FBU = { encoding: 7 };
      this._display = {
        _renderQ: [], _damageBounds: { left: 0, top: 0, right: 0, bottom: 0 },
        flip() {}, pending() { return this._renderQ.length > 0; }, flush() { return Promise.resolve(); },
      };
    }
    _handleDataRect() { now += this.cost; return this.complete; }
    _framebufferUpdate() { return this.metadata ? true : this._handleDataRect(); }
    _updateCursor(rgba, hotx, hoty, w, h) { this._cursorImage = { rgbaPixels: rgba, hotx, hoty, w, h }; }
  }
  const RFB = measureRFB(FakeRFB, () => now);
  const rfb = new RFB();
  rfb.cost = 2;
  rfb.complete = false;
  assert.equal(rfb._framebufferUpdate(), false);
  rfb.cost = 3;
  rfb.complete = true;
  assert.equal(rfb._framebufferUpdate(), true);
  rfb.metadata = true;
  assert.equal(rfb._framebufferUpdate(), true);
  rfb.metadata = false;
  rfb._FBU.encoding = -260;
  rfb.cost = 1;
  rfb._display._renderQ = [1, 2];
  rfb._framebufferUpdate();
  now = 1000;
  const sample = rfb.performanceSnapshot();
  assert.equal(sample.updatesPerSecond, 2);
  assert.equal(sample.decodeMillis, 3);
  assert.deepEqual(sample.encodings, [['Tight', 1], ['TightPNG', 1]]);
  assert.equal(sample.receiveBacklog, 8);
  assert.equal(sample.peakQueue, 2);
  assert.equal(sample.cursorShapeUpdates, 0);
  rfb._updateCursor(new Uint8Array(32 * 32 * 4), 1, 2, 32, 32);
  now = 2000;
  const idle = rfb.performanceSnapshot();
  assert.equal(idle.updatesPerSecond, 0);
  assert.equal(idle.decodeMillis, null);
  assert.deepEqual(idle.encodings, []);
  assert.equal(idle.lastEncoding, 'TightPNG');
  assert.equal(idle.cursorShapeUpdates, 1);
  assert.equal(idle.cursorWidth, 32);
  assert.equal(idle.cursorHeight, 32);
  rfb._updateCursor(new Uint8Array(), 0, 0, 0, 0);
  now = 3000;
  const hidden = rfb.performanceSnapshot();
  assert.equal(hidden.cursorShapeUpdates, 2);
  assert.equal(hidden.cursorWidth, 0);
});

test('render waiting observes a flush promise once and preserves its identity', async () => {
  let now = 0;
  let resolve;
  const promise = new Promise((done) => { resolve = done; });
  class FakeRFB {
    constructor() {
      this._display = {
        _renderQ: [1], _damageBounds: { left: 0, top: 0, right: 10, bottom: 10 },
        pending() { return this._renderQ.length > 0; },
        flip() { now += 4; this._damageBounds.right = 0; },
        flush() { return promise; },
      };
    }
  }
  const RFB = measureRFB(FakeRFB, () => now);
  const rfb = new RFB();
  assert.equal(rfb._display.flush(), promise);
  now = 1;
  assert.equal(rfb._display.flush(), promise);
  now = 5;
  resolve();
  await promise;
  rfb._display._renderQ = [];
  rfb._display.flip();
  rfb._display.flip();
  now = 1000;
  const sample = rfb.metrics.sample();
  assert.equal(sample.waitMillis, 5);
  assert.equal(sample.paintMillis, 4);
});

test('sampling retains an unfinished rectangle across windows', () => {
  let now = 0;
  const metrics = new PerformanceWindow(() => now);
  metrics.decode('Tight', 2, false);
  now = 1000;
  assert.equal(metrics.sample().decodeMillis, null);
  metrics.decode('Tight', 3, true);
  now = 2000;
  assert.equal(metrics.sample().decodeMillis, 5);
});

test('automatic quality needs confirmed video, sustains pressure before dropping, and only recovers with motion', () => {
  const auto = new AdaptiveQuality();
  const sample = { videoTarget: { mbps: 6, fps: 30, maxFps: 30 }, encodings: [['H.264', 20]],
    updatesPerSecond: 20, overBudgetFrames: 0, waitMillis: 0, receiveBacklog: 0 };
  const tick = rtt => auto.update(sample, rtt, 2, sample.videoTarget.mbps, sample.videoTarget.fps);
  tick(20);
  assert.equal(tick(120), false);
  assert.equal(tick(120), true);
  assert.deepEqual(auto.lastChange, { direction: 'lowered', reasons: ['rttRise'] });
  assert.equal(auto.tier, 1);
  sample.videoTarget = { mbps: 3, fps: 15, maxFps: 30 };
  for (let i = 0; i < 7; i++) assert.equal(tick(20), false);
  assert.equal(tick(20), true);
  assert.deepEqual(auto.lastChange, { direction: 'raised', reasons: [] });
  assert.equal(auto.tier, 2);
  sample.encodings = [];
  for (let i = 0; i < 15; i++) tick(300);
  assert.equal(auto.tier, 2);
  sample.encodings = [['H.264', 20]];
  assert.equal(auto.update(sample, 300, 5, 14, 60), false);
  assert.equal(auto.update({ ...sample, videoTarget: null }, null, 5, 6, 30), false);
  assert.deepEqual(qualityPreference('video', 'invalid'), { name: 'auto', fps: 0 });
  assert.deepEqual(qualityPreference('sharp', 60), { name: 'sharp', fps: 60 });
});

test('frame-budget pressure lowers the target without SSH RTT, including capture-limited sessions', () => {
  const auto = new AdaptiveQuality();
  const sample = { videoTarget: { mbps: 6, fps: 30, maxFps: 30 }, encodings: [['H.264', 4]],
    updatesPerSecond: 4, overBudgetFrames: 2, waitMillis: 0, receiveBacklog: 0 };
  assert.equal(auto.update(sample, null, 1, 6, 60), false);
  assert.equal(auto.update(sample, null, 1, 6, 60), true);
  assert.deepEqual(auto.lastChange.reasons, ['serverBudget']);
  assert.equal(auto.tier, 1);
});

test('saved connection display settings override global defaults, including automatic fps', () => {
  const prefs = new Map([['quality', '14'], ['frameRate', '60'], ['quality.one', '{"name":"sharp","fps":0}']]);
  const read = key => prefs.get(key);
  assert.deepEqual(displayPreference('new', read), { name: '14', fps: 60 });
  assert.deepEqual(displayPreference('one', read), { name: 'sharp', fps: 0 });
  prefs.set('quality.one', 'unreadable');
  assert.deepEqual(displayPreference('one', read), { name: '14', fps: 60 });
});

test('a fragmented video rectangle reports receive time across windows and negotiates the weak link tier', () => {
  class Base {
    _display = { flip() {}, flush() {}, _renderQ: [] };
    _FBU = { encoding: 50 };
    _sock = { rQlen: () => 8, rQpeekBytes: () => Uint8Array.of(0, 0, 0, 1, 1, 15, 0x15, 2) };
    _handleDataRect() { return this.complete; }
  }
  let now = 0;
  const rfb = new (measureRFB(Base, () => now))();
  rfb._handleDataRect();
  now = 170;
  assert.equal(rfb.performanceSnapshot().receiveMillis, 170);
  rfb._handleDataRect();
  now = 240;
  rfb.complete = true;
  rfb._handleDataRect();
  const sample = rfb.performanceSnapshot();
  assert.equal(sample.receiveMillis, 240);
  assert.deepEqual(sample.videoTarget, { mbps: 1, fps: 15, maxFps: 60, lowBitrate: true });
  now = 300;
  assert.equal(rfb.performanceSnapshot().receiveMillis, 0);
});

test('only sustained network pressure on a capable peer lowers auto bitrate below 3 Mbps', () => {
  for (const lowBitrate of [true, false]) {
    const auto = new AdaptiveQuality();
    const target = { mbps: 6, fps: 30, maxFps: 60, lowBitrate };
    const sample = { videoTarget: target, encodings: [['H.264', 4]], updatesPerSecond: 4,
      receiveMillis: 190, receiveBacklog: 0 };
    const tick = () => auto.update(sample, null, 1.4, target.mbps, target.fps);
    assert.equal(tick(), false);
    assert.equal(auto.networkPressure, false);
    assert.equal(tick(), true);
    assert.equal(auto.networkPressure, true);
    assert.equal(auto.update(sample, null, 1.4, 3, 15), false); // Peer's reply still in flight.
    Object.assign(target, { mbps: 3, fps: 15 });
    sample.encodings = [];
    sample.receiveBacklog = 32000;
    assert.equal(tick(), false);
    assert.equal(tick(), lowBitrate);
    assert.equal(auto.tier, lowBitrate ? 0 : 1);
    if (lowBitrate) target.mbps = 1;
    sample.receiveBacklog = sample.receiveMillis = 0;
    for (let i = 0; i < 4; i++) {
      assert.equal(tick(), false);
      assert.equal(auto.networkPressure, i < 3);
    }
    sample.encodings = [['H.264', 12]];
    sample.updatesPerSecond = 12;
    for (let i = 0; i < 7; i++) assert.equal(tick(), false);
    assert.equal(tick(), true);
  }
});

test('fixed profiles still stop prefetch and slow encoding alone cannot force the weak link tier', () => {
  const auto = new AdaptiveQuality();
  const target = { mbps: 6, fps: 30, maxFps: 60, lowBitrate: true };
  const sample = { videoTarget: target, encodings: [['H.264', 4]], updatesPerSecond: 4,
    receiveMillis: 240, overBudgetFrames: 4 };
  for (let i = 0; i < 4; i++) assert.equal(auto.update(sample, null, 1, 6, 30, false, false), false);
  assert.equal(auto.networkPressure, true);
  sample.receiveMillis = 0;
  auto.update(sample, null, 1, 6, 30);
  assert.equal(auto.update(sample, null, 1, 6, 30), true);
  Object.assign(target, { mbps: 3, fps: 15 });
  for (let i = 0; i < 4; i++) assert.equal(auto.update(sample, null, 1, 3, 15), false);
  assert.equal(auto.tier, 1);
});
