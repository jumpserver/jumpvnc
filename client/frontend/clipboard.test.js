import test from 'node:test';
import assert from 'node:assert/strict';
import { clipboardSync } from './clipboard.js';
import { t } from './i18n.js';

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

test('a manual copy preserves the draft, and only sending the current text marks it sent', async () => {
  const sent = [], copied = [], received = [];
  let status;
  const sync = clipboardSync({
    automatic: () => false,
    prepare: (text, copy) => { if (copy) copied.push(text); return true; },
    send: text => sent.push(text), changed: text => received.push(text),
    report: (...args) => { status = args; },
  });
  await sync.send('A');
  assert.deepEqual(status, [t('viewer.clipboard.sent'), 'sent']);
  sync.edit('B');
  assert.deepEqual(status, [t('viewer.clipboard.unsent'), 'draft']);
  assert.equal(await sync.receive('B', true), true);
  await sync.sync();
  assert.deepEqual(copied, ['B']);
  assert.deepEqual(received, []);
  assert.deepEqual(sent, ['A']);
  assert.equal(status[1], 'draft');
  await sync.send('B');
  await sync.send('B');
  assert.deepEqual(sent, ['A', 'B', 'B']);
  assert.equal(status[1], 'sent');
  await sync.receive('remote');
  assert.deepEqual(received, ['remote']);
  assert.deepEqual(status, [t('viewer.clipboard.manual')]);
  sync.edit('C');
  sync.edit('');
  assert.deepEqual(status, [t('viewer.clipboard.manual')]);
});

test('remote updates and local polling keep an unsent draft while normal sync continues', async () => {
  for (const automatic of [false, true]) {
    const sent = [], written = [], displayed = [];
    let status;
    const sync = clipboardSync({
      automatic: () => automatic,
      read: () => ({ focused: true, hasText: true, text: 'local' }),
      prepare: (text, copy) => { if (copy) written.push(text); return true; },
      send: text => sent.push(text), changed: text => displayed.push(text),
      report: (...args) => { status = args; },
    });
    sync.edit('draft');
    await sync.receive('remote');
    await sync.sync();
    assert.equal(await sync.receive('draft', true), true);
    await sync.receive('another update');
    assert.deepEqual(displayed, []);
    assert.deepEqual(status, [t('viewer.clipboard.unsent'), 'draft']);
    assert.deepEqual(sent, automatic ? ['local'] : []);
    assert.deepEqual(written, automatic ? ['remote', 'draft', 'another update'] : ['draft']);

    await sync.send('draft');
    assert.deepEqual(status, [t('viewer.clipboard.sent'), 'sent']);
    await sync.receive('after send');
    sync.edit('another draft');
    sync.edit('');
    await sync.receive('after clear');
    assert.deepEqual(displayed, ['after send', 'after clear']);
  }
});

test('a failed or outdated send does not release the current draft', async () => {
  const sync = clipboardSync({
    automatic: () => false, prepare: () => true, changed: assert.fail,
    send: text => { if (text === 'first') throw new Error('send failed'); },
  });
  sync.edit('first');
  await assert.rejects(sync.send('first'), /send failed/);
  await sync.receive('after failure');
  sync.edit('second');
  const pending = sync.send('second');
  sync.edit('third');
  await pending;
  await sync.receive('after stale send');
});

test('a late native result cannot replace a newer edit or mark it sent or copied', async () => {
  for (const action of ['send', 'copy', 'sync', 'receive']) {
    let finish, state, content;
    const pending = new Promise(resolve => { finish = resolve; });
    const sync = clipboardSync({
      prepare: () => pending, read: () => pending, send() {},
      changed: text => { content = text; }, report: (_, kind) => { state = kind; },
    });
    const operation = action === 'copy' ? sync.receive('A', true) : sync[action]('A');
    await Promise.resolve();
    content = 'B';
    sync.edit(content);
    finish(action === 'sync' ? { focused: true, hasText: true, text: 'A' } : true);
    assert.equal(await operation, undefined);
    assert.equal(content, 'B');
    assert.equal(state, 'draft');
  }
});

test('copy-only sessions never suggest sending an edit', async () => {
  const sync = clipboardSync({
    automatic: () => false, allowed: direction => direction === 'toLocal', send: assert.fail,
    report: message => assert.equal(message, t('viewer.clipboard.manual')),
  });
  sync.edit('draft');
  await sync.send('draft');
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

test('a delayed native error after disconnect cannot replace the new session status', async () => {
  let reject;
  const sync = clipboardSync({ read: () => new Promise((_, fail) => { reject = fail; }) });
  const pending = sync.sync();
  await Promise.resolve();
  sync.stop();
  reject(new Error('old session'));
  await assert.doesNotReject(pending);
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

test('paste previews files in preference to text, and forces a normal text update otherwise', async () => {
  const { sync, local, sent } = fixture();
  const files = { id: 'token', names: ['会议记录.txt', 'data.csv'] };
  const previews = [];
  const paste = value => sync.paste(includeText => {
    assert.equal(includeText, true);
    return value;
  }, () => true, selection => previews.push(selection));
  assert.equal(await paste({ ...local, files }), true);
  assert.deepEqual(previews, [files]);
  assert.deepEqual(sent, []);
  local.text = 'a\r\nb';
  await sync.sync();
  assert.equal(await paste(local), false);
  await sync.sync();
  assert.deepEqual(sent, ['a\nb', 'a\nb']);
});

test('manual clipboard mode allows file confirmation without requesting or sending text', async () => {
  const sync = clipboardSync({ automatic: () => false, send: assert.fail });
  const files = { id: 'token', names: ['report.pdf'] };
  const previews = [];
  const paste = selection => sync.paste(includeText => {
    assert.equal(includeText, false);
    return { focused: true, files: selection, hasText: true, text: 'private' };
  }, () => true, value => previews.push(value));
  assert.equal(await paste(files), true);
  assert.equal(await paste(), false);
  assert.deepEqual(previews, [files]);
});

test('background, unfocused and paused sessions suppress paste without previewing files', async () => {
  const { sync } = fixture();
  assert.equal(await sync.paste(assert.fail, () => false, assert.fail), true);
  assert.equal(await sync.paste(() => ({ focused: false, files: {} }), () => true, assert.fail), true);
  sync.pause(true);
  assert.equal(await sync.paste(assert.fail, () => true, assert.fail), true);
});

test('a paste completing after a tab switch or disconnect is discarded', async () => {
  for (const disconnect of [false, true]) {
    const { sync, sent, local } = fixture();
    let current = true, finish;
    const discarded = [];
    const pending = sync.paste(() => new Promise(resolve => { finish = resolve; }), () => current, assert.fail,
      id => discarded.push(id));
    await Promise.resolve();
    if (disconnect) sync.stop();
    else current = false;
    finish({ ...local, files: { id: 'stale' } });
    assert.equal(await pending, true);
    assert.deepEqual(discarded, ['stale']);
    assert.deepEqual(sent, []);
  }
});

test('disconnect consumes a paste queued behind an earlier clipboard read', async () => {
  const { sync } = fixture();
  const pending = sync.paste(assert.fail, () => true, assert.fail);
  sync.stop();
  assert.equal(await pending, true);
});

test('direction policy independently blocks auto/manual text, without removing explicit file paste', async () => {
  for (const toRemote of [false, true]) for (const toLocal of [false, true]) {
    const sent = [], written = [], changed = [], previews = [];
    let reads = 0;
    const sync = clipboardSync({
      allowed: direction => ({ toRemote, toLocal })[direction],
      read: () => { reads++; return { focused: true, hasText: true, text: 'local' }; },
      prepare: (text, copy) => { if (copy) written.push(text); return true; },
      send: text => sent.push(text), changed: text => changed.push(text),
    });
    await sync.sync();
    await sync.receive('remote');
    await sync.receive('manual copy', true);
    await sync.send('manual send');
    assert.equal(reads, toRemote ? 1 : 0);
    assert.deepEqual(sent, toRemote ? ['local', 'manual send'] : []);
    assert.deepEqual(written, [...(toLocal ? ['remote', 'manual copy'] : []), ...(toRemote ? ['manual send'] : [])]);
    assert.equal(changed.includes('remote'), toLocal);
    assert.equal(await sync.paste(includeText => {
      assert.equal(includeText, toRemote);
      return { focused: true, files: { id: 'file' } };
    }, () => true, value => previews.push(value)), true);
    assert.deepEqual(previews, [{ id: 'file' }]);
  }
});

test('turning off auto-sync preserves only server-authorized manual directions', async () => {
  for (const toRemote of [true, false]) {
    const sent = [], written = [], displayed = [];
    const sync = clipboardSync({
      automatic: () => false,
      allowed: direction => direction === (toRemote ? 'toRemote' : 'toLocal'),
      read: assert.fail,
      send: text => sent.push(text),
      changed: text => displayed.push(text),
      prepare: (text, copy) => { if (copy) written.push(text); return true; },
    });
    await sync.sync(true);
    await sync.receive('remote');
    assert.deepEqual(displayed, toRemote ? [] : ['remote']);
    assert.deepEqual(written, []);
    await sync.receive('manual copy', true);
    await sync.send('manual send');
    assert.deepEqual(written, toRemote ? [] : ['manual copy']);
    assert.deepEqual(sent, toRemote ? ['manual send'] : []);
  }
});

test('revoking text access during a pending native operation suppresses outbound text', async () => {
  let allowed = true;
  const revoke = () => { allowed = false; return true; };
  const sync = clipboardSync({
    allowed: () => allowed,
    read: () => ({ focused: revoke(), hasText: true, text: 'private' }),
    prepare: revoke, send: assert.fail, changed: assert.fail,
  });
  await sync.sync(true);
  allowed = true;
  await sync.send('manual send');
  allowed = true;
  await sync.paste(() => ({ focused: revoke(), hasText: true, text: 'private' }), () => true, assert.fail);
});
