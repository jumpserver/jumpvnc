import test from 'node:test';
import assert from 'node:assert/strict';
import { setImmediate } from 'node:timers/promises';
import { fileTransfers } from './file-transfer.js';
import { getLocale, setLocale } from './i18n.js';

function fixture() {
  const elements = {}, calls = [], refreshed = [];
  const $ = id => elements[id] ??= Object.assign(new EventTarget(), {
    hidden: true, disabled: false, classList: { toggle() {} },
    ownerDocument: { createElement: () => ({}) },
    replaceChildren(prefix, suffix) { this.textContent = prefix.textContent + suffix; },
  });
  const click = id => $(id).dispatchEvent(new Event('click'));
  function call(...args) {
    const { promise, resolve } = Promise.withResolvers();
    calls.push({ args, resolve });
    return promise;
  }
  const transfer = fileTransfers($, call, String, () => {}, path => refreshed.push(path));
  return { $, click, calls, refreshed, transfer };
}

test('Esc on the next conflict cancels the batch without reusing earlier consent', async () => {
  const { $, calls, transfer } = fixture();
  const dialog = $('upload-conflict'), form = $('conflict-form');
  $('conflict-continue').dataset = {};
  dialog.showModal = () => { dialog.open = true; };
  dialog.close = () => { dialog.open = false; dialog.dispatchEvent(new Event('close')); };
  form.reset = () => { form.elements = { choice: { value: 'skip' }, all: { checked: false } }; };
  const pending = transfer.start('UploadDialog', ['/报表'], '/报表');
  transfer.conflict({ id: 'a', transferID: 'upload', name: 'a.txt', moreFiles: true }, '服务器');
  assert.equal($('conflict-path').textContent, '服务器 · /报表/a.txt');
  assert.equal($('conflict-apply').hidden, false);
  form.elements.choice.value = 'replace';
  form.dispatchEvent(new Event('change'));
  assert.equal($('conflict-continue').textContent, '替换并上传');
  dialog.returnValue = 'continue';
  dialog.close();
  assert.deepEqual(calls[1].args, ['ResolveUploadConflict', 'a', 'replace', false]);
  calls[1].resolve();
  transfer.conflict({ id: 'b', transferID: 'upload', name: 'b.txt', moreFiles: false }, '服务器');
  assert.equal($('conflict-apply').hidden, true);
  assert.equal(form.elements.choice.value, 'skip');
  assert.equal($('conflict-continue').textContent, '继续上传');
  dialog.close();
  assert.deepEqual(calls[2].args, ['ResolveUploadConflict', 'b', 'cancel', false]);
  calls[2].resolve();
  calls[0].resolve({ count: 1, fileCount: 2, canceled: true });
  await pending;
  assert.equal($('transfer-message').textContent, '已取消上传');
});

test('completed downloads reveal only the saved name and a native transfer ID', async t => {
  const { $, calls, click, transfer } = fixture();
  const pending = transfer.start('Download', [['/remote.txt']], '/');
  assert.equal($('reveal-download').hidden, true);
  calls[0].resolve({ count: 1, fileCount: 1, name: 'runbook-local-2027.txt', downloadID: 'd1' });
  await pending;
  assert.equal($('transfer-message').textContent, '已下载');
  assert.equal($('transfer-name').title, 'runbook-local-2027.txt');
  assert.equal($('transfer-name').textContent, 'runbook-local-2027.txt');
  assert.equal($('transfer-count').textContent, '');
  assert.equal($('reveal-download').hidden, false);
  assert.equal($('reveal-download').ariaLabel, '显示所在位置');
  click('reveal-download');
  assert.deepEqual(calls[1].args, ['RevealDownload', 'd1']);
  calls[1].resolve(false);
  await setImmediate();
  assert.equal($('transfer-error').hidden, false);
  assert.match($('transfer-error').textContent, /无法打开保存位置/);
  t.after(() => setLocale('zh-CN', { persist: false }));
  setLocale('en', { persist: false });
  transfer.relocalize();
  assert.equal($('transfer-message').textContent, 'Downloaded');
  assert.equal($('reveal-download').title, 'Show in folder');
  assert.match($('transfer-error').textContent, /Unable to show/);
  const next = transfer.start('Download', [['/a', '/b']], '/');
  calls[2].resolve({ count: 2, fileCount: 2, downloadID: 'd2' });
  await next;
  assert.equal($('transfer-name').title, '');
  assert.equal($('transfer-message').textContent, 'Downloaded 2 files');
  assert.equal($('reveal-download').title, 'Open folder');
  assert.equal($('transfer-error').hidden, true);
  const canceled = transfer.start('Download', [['/c']], '/');
  calls[3].resolve({ fileCount: 0 });
  await canceled;
  click('reveal-download');
  assert.deepEqual(calls[4].args, ['RevealDownload', 'd2']);
  transfer.reset();
  calls[4].resolve(false);
  await setImmediate();
  assert.equal($('transfer-area').hidden, true);
  assert.equal($('reveal-download').hidden, true);
});

test('download progress stays busy until the canceled batch has finished cleanup', async () => {
  const { $, calls, click, transfer } = fixture();
  const download = transfer.start('Download', [['/a', '/b']], '/');
  assert.equal(transfer.busy, true);
  transfer.start('UploadDialog', ['/'], '/');
  assert.equal(calls.length, 1);
  assert.deepEqual(calls[0].args, ['Download', ['/a', '/b'], getLocale()]);
  transfer.progress({ transferID: 'batch', name: 'b', count: 1, skipped: 0, fileCount: 2, done: 3, total: 4 });
  assert.equal($('progress').max, 2);
  assert.equal($('progress').value, 1.75);
  assert.equal($('cancel-transfer').hidden, false);
  click('cancel-transfer');
  assert.equal($('cancel-transfer').disabled, true);
  assert.deepEqual(calls[1].args, ['CancelTransfer', 'batch']);
  calls[1].resolve();
  await setImmediate();
  assert.equal(transfer.busy, true);
  calls[0].resolve({ count: 1, skipped: 0, fileCount: 2, canceled: true, name: 'b', retryID: 'batch' });
  await download;
  assert.equal(transfer.busy, false);
  assert.equal($('cancel-transfer').hidden, true);
  assert.equal($('retry-transfer').hidden, false);
  assert.equal($('reveal-download').hidden, true);
  click('retry-transfer');
  calls[2].resolve({ count: 2, fileCount: 2, name: '日志 (1)', folder: true, downloadID: 'retry' });
  await setImmediate();
  assert.equal($('transfer-name').title, '日志 (1)');
  assert.equal($('reveal-download').hidden, false);
  click('reveal-download');
  assert.deepEqual(calls[3].args, ['RevealDownload', 'retry']);
  calls[3].resolve(true);
});

test('an upload switches to the saved name when the server confirms the copy', async () => {
  const { $, calls, transfer } = fixture();
  const upload = transfer.start('UploadDialog', ['/docs'], '/docs');
  transfer.progress({ transferID: 'up', name: 'a.txt', count: 0, fileCount: 1, done: 3, total: 3 });
  assert.equal($('transfer-name').textContent, 'a.txt');
  calls[0].resolve({ count: 1, fileCount: 1, name: 'a (2).txt' });
  await upload;
  assert.equal($('transfer-name').textContent, 'a (2).txt');
  assert.equal($('transfer-name').title, 'a (2).txt');
  assert.equal($('reveal-download').hidden, true);
  assert.equal($('transfer-count').textContent, '已完成 1/1');
});

test('canceling a file picker preserves the failed upload and its original retry target', async () => {
  const { $, calls, click, refreshed, transfer } = fixture();
  const upload = transfer.start('UploadDialog', ['/docs'], '/docs');
  transfer.progress({ transferID: 'up', name: 'notes.txt', count: 1, skipped: 1, fileCount: 3, done: 0, total: 0 });
  assert.equal($('progress').max, 3);
  assert.equal($('progress').value, 2);
  calls[0].resolve({ count: 1, skipped: 1, fileCount: 3, name: 'notes.txt', error: 'disk full', retryID: 'retry-up' });
  await upload;
  const message = $('transfer-message').textContent;
  assert.equal($('transfer-name').textContent, 'notes.txt');
  assert.match($('transfer-error').textContent, /disk full/);
  const picker = transfer.start('Download', [['/other/file']], '/other');
  calls[1].resolve({ count: 0, skipped: 0, fileCount: 0 });
  await picker;
  assert.equal($('transfer-message').textContent, message);
  assert.equal($('retry-transfer').hidden, false);
  click('retry-transfer');
  assert.deepEqual(calls[2].args, ['RetryTransfer', 'retry-up', getLocale()]);
  assert.equal(transfer.busy, true);
  calls[2].resolve({ count: 2, skipped: 1, fileCount: 3 });
  await setImmediate();
  assert.equal(transfer.busy, false);
  assert.equal($('retry-transfer').hidden, true);
  assert.deepEqual(refreshed, ['/docs', '/docs']);
});

test('reset ignores an old upload result while a new session is downloading', async () => {
  const { $, calls, refreshed, transfer } = fixture();
  const pending = transfer.start('UploadDialog', ['/old'], '/old');
  transfer.reset();
  assert.equal(transfer.busy, false);
  assert.equal($('transfer-area').hidden, true);
  const current = transfer.start('Download', [['/new']], '/');
  transfer.progress({ transferID: 'new', name: 'new', count: 0, skipped: 0, fileCount: 1, done: 1, total: 4 });
  transfer.progress({ transferID: 'old', name: 'old', count: 0, skipped: 0, fileCount: 1, done: 3, total: 4 });
  calls[0].resolve({ count: 0, skipped: 0, fileCount: 1, name: 'old', error: 'offline', retryID: 'stale' });
  await pending;
  assert.equal(transfer.busy, true);
  assert.equal($('transfer-name').textContent, 'new');
  assert.equal($('progress').value, 0.25);
  assert.equal($('retry-transfer').hidden, true);
  assert.deepEqual(refreshed, []);
  calls[1].resolve({ count: 1, skipped: 0, fileCount: 1 });
  await current;
  assert.equal(transfer.busy, false);
});

test('a denied upload keeps the failed filename without a raw error or retry', async () => {
  const { $, calls, refreshed, transfer } = fixture();
  const pending = transfer.start('UploadDialog', ['/'], '/');
  calls[0].resolve({ count: 0, fileCount: 1, name: 'report.pdf', error: 'file-service-denied' });
  await pending;
  assert.equal($('transfer-message').textContent, '上传失败');
  assert.equal($('transfer-name').textContent, 'report.pdf');
  assert.equal($('transfer-error').hidden, true);
  assert.equal($('retry-transfer').hidden, true);
  assert.deepEqual(refreshed, []);
});

test('oversized uploads show the file and limit without retrying or refreshing the directory', async () => {
  for (const method of ['UploadDialog', 'UploadDrop']) {
    const { $, calls, refreshed, transfer } = fixture();
    const pending = transfer.start(method, ['/'], '/');
    calls[0].resolve({ count: 0, fileCount: 2, name: '资料.zip', maxUploadBytes: 8 * 1024 ** 2, error: 'size limit' });
    await pending;
    assert.equal($('upload-warning').hidden, false);
    assert.equal($('upload-warning-name').textContent, '资料.zip');
    assert.equal($('upload-warning-title').textContent, '超过 8 MB 上限');
    assert.equal($('upload-warning-count').textContent, '2 个文件均未上传');
    assert.equal($('transfer-area').hidden, true);
    assert.equal($('retry-transfer').hidden, true);
    assert.equal($('progress').hidden, true);
    assert.deepEqual(refreshed, []);
    const picker = transfer.start('UploadDialog', ['/'], '/');
    assert.equal($('upload-warning').hidden, true);
    calls[1].resolve({ count: 0, fileCount: 0 });
    await picker;
    assert.equal($('upload-warning').hidden, false);
    const next = transfer.start('UploadDialog', ['/'], '/');
    calls[2].resolve({ count: 1, fileCount: 1, name: '资料.txt' });
    await next;
    assert.equal($('upload-warning').hidden, true);
    assert.equal($('transfer-area').hidden, false);
    assert.deepEqual(refreshed, ['/']);
  }
});

test('upload size warnings retain completed counts and clear on disconnect', async () => {
  const { $, calls, transfer } = fixture();
  const pending = transfer.start('UploadDialog', ['/'], '/');
  calls[0].resolve({ count: 1, skipped: 1, fileCount: 3, name: 'large.zip', maxUploadBytes: 1024, error: 'size limit' });
  await pending;
  assert.match($('upload-warning-count').textContent, /1\/3/);
  assert.match($('upload-warning-title').textContent, /1 KB/);
  transfer.reset();
  assert.equal($('upload-warning').hidden, true);
});

test('folder selection and drops reopen the folder picker after an oversized nested file', async () => {
  for (const method of ['UploadFolder', 'UploadDrop']) {
    const { $, calls, refreshed, transfer } = fixture();
    const args = method === 'UploadFolder' ? ['/docs'] : [['/tmp/资料'], '/docs'];
    const upload = transfer.start(method, args, '/docs');
    assert.deepEqual(calls[0].args, [method, ...args, getLocale()]);
    calls[0].resolve({ folder: true, count: 0, fileCount: 2, name: '资料/包.zip', maxUploadBytes: 1024, error: 'size limit' });
    await upload;
    assert.equal($('upload-warning-name').textContent, '资料/包.zip');
    assert.equal($('upload-warning-count').textContent, '未上传任何文件');
    assert.equal(transfer.reselectMethod, 'UploadFolder');
    const dismissed = transfer.start(transfer.reselectMethod, ['/docs'], '/docs');
    calls[1].resolve({ fileCount: 0 });
    await dismissed;
    assert.equal(transfer.reselectMethod, 'UploadFolder');
    assert.equal($('upload-warning').hidden, false);
    assert.deepEqual(refreshed, []);
    transfer.reset();
    assert.equal(transfer.reselectMethod, 'UploadDialog');
  }
});

test('folder scans can be canceled and retried before the first file is counted', async () => {
  const { $, calls, click, refreshed, transfer } = fixture();
  const upload = transfer.start('UploadFolder', ['/docs'], '/docs');
  transfer.progress({ transferID: 'scan', name: '资料', fileCount: 0, total: -1 });
  assert.equal($('transfer-message').textContent, '准备传输…');
  assert.equal($('progress').hidden, true);
  click('cancel-transfer');
  assert.deepEqual(calls[1].args, ['CancelTransfer', 'scan']);
  calls[1].resolve();
  calls[0].resolve({ folder: true, canceled: true, fileCount: 0, retryID: 'scan' });
  await upload;
  assert.equal($('retry-transfer').hidden, false);
  click('retry-transfer');
  assert.deepEqual(calls[2].args, ['RetryTransfer', 'scan', getLocale()]);
  calls[2].resolve({ folder: true, count: 2, fileCount: 2 });
  await setImmediate();
  assert.equal($('transfer-count').textContent, '已完成 2/2');
  assert.deepEqual(refreshed, ['/docs', '/docs']);
});
