import test from 'node:test';
import assert from 'node:assert/strict';
import { connectionProgress } from './connection-progress.js';
import { setLocale } from './i18n.js';

function fixture(t) {
  t.mock.timers.enable({ apis: ['Date', 'setInterval'] });
  const nodes = {};
  const progress = connectionProgress(id => nodes[id] ??= { dataset: {} });
  return { nodes, progress, tick: ms => t.mock.timers.tick(ms) };
}

test('only a successful transport advances the stage, stopping clears the clock and retry starts fresh', t => {
  const { nodes, progress, tick } = fixture(t);
  progress.start();
  tick(44000);
  assert.equal(nodes['server-connected'].hidden, true);
  assert.equal(nodes['connection-step'].textContent, '正在连接服务器');
  assert.equal(nodes['connection-time'].textContent, '已等待 44 秒');
  progress.serverConnected();
  assert.equal(nodes['server-connected'].hidden, false);
  assert.equal(nodes['connection-step'].textContent, '等待桌面响应');
  tick(1000);
  progress.stop();
  tick(2000);
  assert.equal(nodes['connection-progress'].hidden, true);
  assert.equal(nodes['connection-time'].textContent, '已等待 45 秒');
  progress.start();
  assert.equal(nodes['connection-progress'].hidden, false);
  assert.equal(nodes['server-connected'].hidden, true);
  assert.equal(nodes['connection-time'].textContent, '已等待 0 秒');
  progress.stop();
});

test('confirmation replaces elapsed time and approval restores the same attempt', t => {
  const { nodes, progress, tick } = fixture(t);
  progress.start();
  tick(2000);
  progress.confirm(15);
  tick(3000);
  assert.equal(nodes['connection-steps'].hidden, true);
  assert.equal(nodes['connection-time'].textContent, '12 秒后自动拒绝');
  progress.serverConnected();
  assert.equal(nodes['connection-steps'].hidden, false);
  assert.equal(nodes['connection-time'].textContent, '已等待 5 秒');
  progress.stop();
});

test('English wait times distinguish seconds', t => {
  setLocale('en', { persist: false });
  t.after(() => setLocale('zh-CN', { persist: false }));
  const { nodes, progress, tick } = fixture(t);
  progress.start();
  tick(1000);
  assert.equal(nodes['connection-time'].textContent, 'Waiting for 1 second');
  tick(1000);
  assert.equal(nodes['connection-time'].textContent, 'Waiting for 2 seconds');
  progress.stop();
});
