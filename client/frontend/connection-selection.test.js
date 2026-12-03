import test from 'node:test';
import assert from 'node:assert/strict';
import { clickSelection } from './connection-selection.js';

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
