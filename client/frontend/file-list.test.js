import test from 'node:test';
import assert from 'node:assert/strict';
import { fileList, fileWindow, filterFiles, sortFiles, fileSelection, selectAllFiles } from './file-list.js';

test('scrolling through 10,008 items keeps every visible row and bounds the mounted rows', () => {
  const count = 10008;
  const height = 403;
  const visible = new Set();
  for (let y = 0; y < count * 35; y += height) {
    const [first, last] = fileWindow(count, y, height);
    assert.ok(first >= 0 && last <= count && last - first <= 37);
    for (let i = Math.floor(y / 35); i < Math.min(count, Math.ceil((y + height) / 35)); i++) {
      assert.ok(first <= i && i < last);
      visible.add(i);
    }
  }
  assert.equal(visible.size, count);
  assert.deepEqual(fileWindow(0, 0, height), [0, 0]);
  assert.deepEqual(fileWindow(3, -50, height), [0, 3]);
  assert.deepEqual(fileWindow(3, 10000, height), [0, 3]);
});

const folder = (name, modified) => ({ name, dir: true, regular: false, size: 4096, modified });
const file = (name, size, modified) => ({ name, dir: false, regular: true, size, modified });
const names = entries => entries.map(entry => entry.name);

test('sorting keeps folders first and compares numeric sizes and timestamps with name tie breaks', () => {
  const entries = [
    file('log10', 20, 1), folder('b', 2), file('log2', 20, 3),
    folder('a', 1), file('log3', 0, 2),
  ];
  sortFiles(entries, 'name', false);
  assert.deepEqual(names(entries), ['a', 'b', 'log2', 'log3', 'log10']);
  sortFiles(entries, 'name', true);
  assert.deepEqual(names(entries), ['b', 'a', 'log10', 'log3', 'log2']);
  sortFiles(entries, 'size', true);
  assert.deepEqual(names(entries), ['a', 'b', 'log2', 'log10', 'log3']);
  sortFiles(entries, 'size', false);
  assert.deepEqual(names(entries), ['a', 'b', 'log3', 'log2', 'log10']);
  sortFiles(entries, 'modified', true);
  assert.deepEqual(names(entries), ['b', 'a', 'log2', 'log3', 'log10']);
  sortFiles(entries, 'modified', false);
  assert.deepEqual(names(entries), ['a', 'b', 'log10', 'log3', 'log2']);
});

test('search covers the full directory, including folders, literal punctuation and mixed case', () => {
  const entries = Array.from({ length: 10000 }, (_, i) => file('log-' + i, i, i));
  entries.push(folder('审计[备份]', 3), file('审计[A].LOG', 0, 1));
  assert.deepEqual(names(filterFiles(entries, 'LOG-9999')), ['log-9999']);
  assert.deepEqual(names(filterFiles(entries, '审计[')), ['审计[备份]', '审计[A].LOG']);
  assert.deepEqual(names(filterFiles(entries, '[a].log')), ['审计[A].LOG']);
  assert.deepEqual(filterFiles(entries, '不存在'), []);
  assert.equal(filterFiles(entries, '').length, 10002);
});

test('selection follows names across sorting and filtering, excluding hidden and special entries', () => {
  const entries = [folder('logs', 1), file('a.log', 0, 1), file('b.log', 9, 3),
    file('note', 4, 2), { name: 'link', regular: false, dir: false }];
  const selected = new Set(['logs', 'a.log', 'note', 'link']);
  sortFiles(entries, 'size', true);
  assert.deepEqual(fileSelection(filterFiles(entries, '.log'), selected),
    { total: 2, folders: 0, names: ['a.log'] });
  assert.deepEqual(fileSelection(filterFiles(entries, 'logs'), selected),
    { total: 1, folders: 1, names: ['logs'] });
  assert.deepEqual(fileSelection(entries, selected),
    { total: 4, folders: 1, names: ['logs', 'note', 'a.log'] });
});

test('select all includes folders and regular files, but never special entries', () => {
  const entries = [folder('logs'), folder('reports'), file('readme'), { name: 'link', regular: false, dir: false }];
  const selected = new Set(['readme']);
  selectAllFiles(entries, selected, true);
  assert.deepEqual([...selected], ['readme', 'logs', 'reports']);
  assert.deepEqual(fileSelection(entries, selected), { total: 3, folders: 2, names: ['logs', 'reports', 'readme'] });
  selectAllFiles(entries, selected, false);
  assert.equal(selected.size, 0);
});

test('toggling filtered folders includes offscreen matches and preserves hidden selections', () => {
  const entries = [file('keep.txt'), ...Array.from({ length: 500 }, (_, i) => folder('logs-' + i))];
  const selected = new Set(['keep.txt']);
  const visible = filterFiles(entries, 'logs');
  selectAllFiles(visible, selected, true);
  assert.deepEqual(fileSelection(visible, selected), { total: 500, folders: 500, names: names(visible) });
  selectAllFiles(visible, selected, false);
  assert.deepEqual(fileSelection(entries, selected), { total: 501, folders: 0, names: ['keep.txt'] });
});

function listFixture(ctx) {
  const node = () => Object.assign(new EventTarget(), {
    value: '', style: { setProperty() {} }, setAttribute() {}, getAttribute: () => '400',
    querySelectorAll: () => [], replaceChildren() {},
  });
  globalThis.window = new EventTarget();
  globalThis.innerWidth = 1000;
  globalThis.document = { createElement: node };
  globalThis.ResizeObserver = class { observe() {} };
  ctx.after(() => {
    for (const key of ['window', 'innerWidth', 'document', 'ResizeObserver']) delete globalThis[key];
  });
  const nodes = {};
  const $ = id => nodes[id] ??= node();
  const files = fileList($, { changed() {} });
  const search = $('file-search');
  const all = $('select-all-files');
  function selectAll() {
    all.checked = true;
    all.dispatchEvent(new Event('change'));
  }
  function filter(query) {
    search.value = query;
    search.dispatchEvent(new Event('input'));
  }
  return { files, list: $('file-list'), search, all, selectAll, filter };
}

test('creating a folder reveals its sorted row and only clears a conflicting filter', ctx => {
  const { files, search, list, filter, selectAll } = listFixture(ctx);
  files.show([file('note.txt')], true);
  filter('txt');
  selectAll();
  files.reset('reading', false);
  const items = [folder('a'), folder('b'), folder('logs'), file('note.txt')];
  list.clientHeight = 0;
  files.show(items, true, 'logs');
  assert.equal(search.value, '');
  assert.equal(list.scrollTop, 70);
  assert.deepEqual(files.selected, ['note.txt']);
  filter('LOG');
  files.reset('reading', false);
  files.show([...items, folder('logs2')], true, 'logs2');
  assert.equal(search.value, 'LOG');
  assert.equal(list.scrollTop, 35);
});

test('folder name conflicts include files and folders outside the search, but not other directories', ctx => {
  const { files, filter } = listFixture(ctx);
  files.show([folder('日志'), file('说明.txt')], true);
  filter('no matches');
  assert.equal(files.hasName('日志'), true);
  assert.equal(files.hasName('说明.txt'), true);
  assert.equal(files.hasName('日志 2'), false);
  files.reset('next directory');
  assert.equal(files.hasName('日志'), false);
});

test('refresh keeps only selectable entries of the same name and kind, including hidden matches', ctx => {
  const { files, all, selectAll, filter } = listFixture(ctx);
  const original = [file('a'), file('b'), folder('c'), folder('d'), file('e'), file('f')];
  files.show(original, true);
  selectAll();
  filter('a');
  files.reset('reading', false);
  assert.deepEqual(files.selected, []);
  assert.equal(all.disabled, true);
  files.reset('error', false);
  files.reset('retry', false);
  files.show([
    file('a', 42), folder('b'), file('c'), folder('d'),
    { name: 'e', dir: false, regular: false }, { name: 'g', regular: true },
  ], true);
  assert.deepEqual(files.selected, ['a']);
  assert.equal(all.checked, true);
  filter('');
  assert.deepEqual(files.selected, ['d', 'a']);
  assert.equal(all.indeterminate, true);
  files.reset('reading', false);
  files.show(original, true);
  assert.deepEqual(files.selected, ['d', 'a']);
});

test('paste mode suppresses downloads and restores checks on return to the same directory', ctx => {
  const { files, all, selectAll } = listFixture(ctx);
  files.show([file('a')], true);
  selectAll();
  files.reset('reading', false);
  files.show([file('a')], false);
  assert.deepEqual(files.selected, []);
  assert.equal(all.checked, false);
  files.allowDownload(true);
  assert.deepEqual(files.selected, ['a']);
  files.allowDownload(false);
  assert.deepEqual(files.selected, []);
  files.allowDownload(true);
  assert.equal(all.checked, true);
});

test('changing directory or disconnecting clears search and checks even during a refresh', ctx => {
  const { files, search, selectAll, filter } = listFixture(ctx);
  for (const reset of [() => files.reset('next directory', true), () => files.reset('offline')]) {
    files.show([file('a')], true);
    filter('a');
    selectAll();
    files.reset('reading', false);
    reset();
    files.show([file('a')], true);
    assert.equal(search.value, '');
    assert.deepEqual(files.selected, []);
  }
});
