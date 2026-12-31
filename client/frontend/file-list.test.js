import test from 'node:test';
import assert from 'node:assert/strict';
import { fileWindow, filterFiles, sortFiles, fileSelection, selectAllFiles } from './file-list.js';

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
