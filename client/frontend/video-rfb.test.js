import test from 'node:test';
import assert from 'node:assert/strict';
import { encodings } from './node_modules/@novnc/novnc/core/encodings.js';
import { videoRFB } from './video-rfb.js';
import { applyQuality } from './performance.js';

function fixture(support = true) {
  const sent = [];
  class Base {
    static cursors = { none: { w: 0, h: 0 } };
    _refreshCursor() {}
    // Model noVNC's normal FramebufferUpdate dispatch, including its immediate request.
    _normalMsg() {
      if (!this._FBU.rects && this._sock.rQpeek8() !== 0) return 'stock';
      if (!this._FBU.rects) this._sock.rQshift8();
      const complete = this._framebufferUpdate();
      if (complete && !this._enabledContinuousUpdates)
        Base.messages.fbUpdateRequest(this._sock, true, 0, 0, this._fbWidth, this._fbHeight);
      return complete;
    }
    _framebufferUpdate() { return this.complete; }
    _disconnect() { this._rfbConnectionState = 'disconnected'; }
    static messages = {
      clientEncodings(sock, list) { sent.push({ list }); },
      fbUpdateRequest(...args) { sent.push({ refresh: args }); },
    };
  }
  const client = new (videoRFB(Base, encodings, support))();
  const sock = { type: 0, buffered: 0, headers: 0,
    rQpeek8() { return this.type; }, rQshift8() { this.headers++; return this.type; },
    rQlen() { return this.buffered; } };
  Object.assign(client, { _fbDepth: 24, _qualityLevel: 6, _compressionLevel: 2,
    _fbWidth: 2560, _fbHeight: 1440, _sock: sock, _rfbConnectionState: 'connected',
    _FBU: { rects: 0 }, _display: { pending: () => false }, complete: true });
  return { client, sent };
}

test('remote cursor renegotiates pixels live and restores shape updates on the same connection', () => {
  const { client, sent } = fixture();
  client._rfbConnectionState = 'connecting';
  client.cursorMode = 'remote';
  assert.equal(sent.length, 0);
  client._sendEncodings();
  const remote = sent[0].list;
  assert(!remote.includes(encodings.pseudoEncodingCursor));
  assert(!remote.includes(encodings.pseudoEncodingVMwareCursor));
  client._rfbConnectionState = 'connected';
  client.cursorMode = 'auto';
  const local = sent[1].list;
  assert(local.includes(encodings.pseudoEncodingCursor));
  assert(local.includes(encodings.pseudoEncodingVMwareCursor));
  assert.deepEqual(sent[2].refresh.slice(1), [false, 0, 0, 2560, 1440]);
  client.cursorMode = 'local';
  client.cursorMode = 'invalid';
  assert.equal(client.cursorMode, 'local');
  assert.equal(sent.length, 3);
  client.cursorMode = 'remote';
  assert.deepEqual(sent[3].list, remote);
  assert.deepEqual(sent[4].refresh, sent[2].refresh);
});

test('normal RFB never advertises video; explicit video needs WebCodecs and full depth', () => {
  for (const support of [true, false]) {
    const { client, sent } = fixture(support);
    client._sendEncodings();
    assert(!sent.at(-1).list.includes(50));
    applyQuality(client, 'video');
    const list = sent.at(-2).list;
    assert.equal(list.includes(50), support);
    assert(list.includes(encodings.encodingTight));
    assert(list.every(Number.isInteger));
    assert(list.includes(encodings.pseudoEncodingExtendedClipboard));
    assert(list.includes(encodings.pseudoEncodingCursor));
    assert(list.includes(encodings.pseudoEncodingDesktopSize));
    client._fbDepth = 16;
    client._sendEncodings();
    assert(!sent.at(-1).list.includes(50));
  }
});

test('video requests are paced, stop on idle and restart after a coalesced response', t => {
  t.mock.timers.enable({ apis: ['setInterval'] });
  const { client, sent } = fixture();
  applyQuality(client, 'video');
  sent.length = 0;
  assert.equal(client._normalMsg(), true);
  t.mock.timers.tick(32);
  assert.equal(sent.length, 1); // A background WebView may throttle all timer callbacks.
  client._fbWidth = 1280;
  for (let i = 0; i < 8; i++) t.mock.timers.tick(33);
  assert.equal(sent.length, 4);
  assert.deepEqual(sent[1].refresh.slice(1), [true, 0, 0, 1280, 1440]);
  client._normalMsg();
  client._normalMsg();
  assert.equal(sent.length, 6);
  t.mock.timers.tick(33);
  assert.equal(sent.length, 7);
  client._disconnect();
  t.mock.timers.tick(33);
  assert.equal(sent.length, 7);
});

test('backpressure suspends prefetch while each complete update still gets its normal request', t => {
  t.mock.timers.enable({ apis: ['setInterval'] });
  const { client, sent } = fixture();
  applyQuality(client, 'video');
  sent.length = 0;
  client._display.pending = () => true;
  client._normalMsg();
  t.mock.timers.tick(33);
  assert.equal(sent.length, 1);
  client._display.pending = () => false;
  client._sock.buffered = 128 * 1024;
  client._normalMsg();
  t.mock.timers.tick(33);
  assert.equal(sent.length, 2);
  client._sock.buffered = 0;
  client._normalMsg();
  t.mock.timers.tick(33);
  assert.equal(sent.length, 4);
  applyQuality(client, 'sharp');
  client._normalMsg();
  const afterSwitch = sent.length;
  t.mock.timers.tick(33);
  assert.equal(sent.length, afterSwitch);
});

test('audio, incomplete updates and continuous updates never start video prefetch', t => {
  t.mock.timers.enable({ apis: ['setInterval'] });
  const { client, sent } = fixture();
  applyQuality(client, 'video');
  sent.length = 0;
  client._sock.type = 255;
  assert.equal(client._normalMsg(), 'stock');
  client._sock.type = 0;
  client.complete = false;
  assert.equal(client._normalMsg(), false);
  t.mock.timers.tick(33);
  assert.equal(sent.length, 0);
  client._FBU.rects = 1;
  client.complete = true;
  assert.equal(client._normalMsg(), true);
  assert.equal(sent.length, 1);
  assert.equal(client._sock.headers, 1);
  client._enabledContinuousUpdates = true;
  client._normalMsg();
  t.mock.timers.tick(33);
  assert.equal(sent.length, 1);
});

test('switching modes refreshes every pixel; repeated selection preserves encoder context', () => {
  const { client, sent } = fixture();
  applyQuality(client, 'video');
  assert.equal(sent.length, 2);
  applyQuality(client, 'video');
  assert.equal(sent.length, 2);
  applyQuality(client, 'sharp');
  assert.equal(sent.length, 4);
  assert(!sent.at(-2).list.includes(50));
  assert.deepEqual(sent.at(-1).refresh.slice(1), [false, 0, 0, 2560, 1440]);
});

test('selecting video before connecting affects the initial encoding negotiation', () => {
  const { client, sent } = fixture();
  client._rfbConnectionState = 'connecting';
  applyQuality(client, 'video');
  assert.equal(sent.length, 0);
  client._sendEncodings();
  assert(sent[0].list.includes(50));
});

test('removed or missing quality preferences use video with compatible encodings available', () => {
  for (const name of ['smooth', 'balanced', 'unknown', undefined]) {
    for (const support of [true, false]) {
      const { client, sent } = fixture(support);
      applyQuality(client, name);
      const list = sent.at(-2).list;
      assert.equal(list.includes(encodings.encodingH264), support);
      assert(list.includes(encodings.encodingTight));
      assert(list.includes(encodings.encodingRaw));
    }
  }
});

test('bitrate and frame rate travel together before H.264, only on a real target change', () => {
  const { client, sent } = fixture();
  applyQuality(client, '14', 15);
  const offer = sent[0].list;
  assert.equal(offer[offer.indexOf(50) - 1], 0x4a510e0f);
  applyQuality(client, '14', 15, 3);
  assert.equal(sent.length, 2);
  applyQuality(client, 'auto', 15, 0);
  assert(sent.at(-2).list.includes(0x4a51030f));
  applyQuality(client, 'sharp');
  assert(!sent.at(-2).list.some(code => (code >>> 16) === 0x4a51));
});
