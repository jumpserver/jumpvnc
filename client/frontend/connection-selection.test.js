import test from 'node:test';
import assert from 'node:assert/strict';
import { clickSelection, connectionMenuPosition } from './connection-selection.js';

test('connection actions open below when they fit and flip above the last visible row', () => {
  const bounds = { left: 216, bottom: 544 };
  const menu = { width: 150, height: 100 };
  const place = bottom => connectionMenuPosition(bounds, { right: 780, top: bottom - 26, bottom }, menu);
  assert.deepEqual(place(440), { left: 630, top: 444 });
  assert.deepEqual(place(441), { left: 630, top: 311 });
  assert.deepEqual(place(495), { left: 630, top: 365 });
});

test('a wider card menu stays clear of the sidebar and uses its measured height', () => {
  assert.deepEqual(connectionMenuPosition({ left: 216, bottom: 544 },
    { right: 392, top: 399, bottom: 425 }, { width: 203, height: 120 }), { left: 220, top: 275 });
});

test('shift follows visible order, extends backwards and shrinks around the anchor', () => {
  const ids = ['d', 'b', 'e', 'a'];
  const range = clickSelection(ids, new Set(['e']), 'e', 'd', true, false);
  assert.deepEqual([...range], ['d', 'b', 'e']);
  assert.deepEqual([...clickSelection(ids, range, 'e', 'b', true, false)], ['b', 'e']);
  assert.deepEqual([...clickSelection(ids, range, 'removed', 'a', true, false)], ['a']);
});

test('command toggles individual connections and command-shift adds a range', () => {
  const ids = ['a', 'b', 'c', 'd'];
  const picked = clickSelection(ids, new Set(['d']), 'd', 'a', false, true);
  assert.deepEqual([...picked], ['d', 'a']);
  assert.deepEqual([...clickSelection(ids, picked, 'a', 'd', false, true)], ['a']);
  assert.deepEqual([...clickSelection(ids, picked, 'a', 'b', true, true)], ['d', 'a', 'b']);
  assert.deepEqual([...clickSelection(ids, picked, 'a', 'c', false, false)], ['c']);
});
