import test from 'node:test';
import assert from 'node:assert/strict';
import { clipboardSync } from './clipboard.js';

function fixture() {
  const local = { focused: true, hasText: true, text: '本机 → remote 😀' };
  const sent = [], written = [];
  const sync = clipboardSync({
    read: async () => ({ ...local }),
    prepare: async (text, copyToLocal) => {
      if (!local.focused) return false;
      if (copyToLocal) { written.push(text); local.text = text; }
      return true;
    },
    send: text => sent.push(text), changed() {}, report() {},
  });
  return { local, sent, written, sync };
}

test('local text syncs once, force sync precedes paste, remote text never echoes', async () => {
  const { local, sent, written, sync } = fixture();
  await sync.sync();
  await sync.sync();
  assert.deepEqual(sent, ['本机 → remote 😀']);
  await sync.sync(true);
  assert.equal(sent.length, 2);
  await sync.receive('远端 → 本机\r\n第二行 😀');
  await sync.sync();
  assert.equal(sent.length, 2);
  assert.deepEqual(written, ['远端 → 本机\n第二行 😀']);
  assert.equal(local.text, written[0]);
});

test('background viewers and non-text clipboards do not clear or send text', async () => {
  const { local, sent, written, sync } = fixture();
  local.focused = false;
  await sync.sync();
  await sync.receive('background');
  assert.deepEqual(sent, []);
  assert.deepEqual(written, []);
  local.focused = true;
  local.hasText = false;
  await sync.sync();
  assert.deepEqual(sent, []);
  local.hasText = true;
  local.text = '';
  await sync.sync();
  assert.deepEqual(sent, ['']);
});

test('manual send updates the local clipboard so polling cannot undo it', async () => {
  const { sent, written, sync } = fixture();
  await sync.send('手动文本');
  await sync.sync();
  assert.deepEqual(sent, ['手动文本']);
  assert.deepEqual(written, ['手动文本']);
});

test('editing unlock credentials pauses local and remote clipboard updates', async () => {
  const { sent, local, sync, written } = fixture();
  sync.pause(true);
  local.text = 'local only';
  await sync.sync(true);
  await sync.receive('remote');
  assert.deepEqual(written, []);
  assert.deepEqual(sent, []);
  sync.pause(false);
  local.text = 'new copy';
  await sync.sync();
  assert.deepEqual(sent, ['new copy']);
});

test('disconnect cancels reads and queued writes from the previous connection', async () => {
  let finishRead;
  const sent = [], written = [];
  const sync = clipboardSync({ read: () => new Promise(resolve => { finishRead = resolve; }),
    prepare: async text => written.push(text), send: text => sent.push(text), changed() {}, report() {} });
  const read = sync.sync();
  await Promise.resolve();
  sync.stop();
  finishRead({ focused: true, hasText: true, text: 'old' });
  await read;
  await sync.receive('old remote');
  assert.deepEqual(sent, []);
  assert.deepEqual(written, []);
});

test('disabling automatic sync during a read keeps the clipboard manual in both directions', async () => {
  let enabled = true;
  let finishRead;
  const sent = [], written = [], received = [];
  let reads = 0;
  const sync = clipboardSync({
    automatic: () => enabled,
    read: () => { reads++; return new Promise(resolve => { finishRead = resolve; }); },
    prepare: (text, copyToLocal) => { if (copyToLocal) written.push(text); return true; },
    send: text => sent.push(text), changed: text => received.push(text),
  });
  const pending = sync.sync();
  await Promise.resolve();
  enabled = false;
  finishRead({ focused: true, hasText: true, text: 'before switch' });
  await pending;
  await sync.sync(true);
  await sync.receive('remote');
  assert.equal(reads, 1);
  assert.deepEqual(received, ['remote']);
  assert.deepEqual(sent, []);
  assert.deepEqual(written, []);
  await sync.receive('remote', true);
  await sync.send('manual');
  assert.deepEqual(written, ['remote']);
  assert.deepEqual(sent, ['manual']);
});
