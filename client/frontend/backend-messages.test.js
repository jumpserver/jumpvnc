import test from 'node:test';
import assert from 'node:assert/strict';
import { connectionError } from './backend-messages.js';
import { setLocale } from './i18n.js';

test('failed dials explain what to check and preserve the original error', () => {
  for (const [detail, hint] of [
    ['连接 VNC: dial tcp 127.0.0.1:59991: connect: connection refused', /核对端口.*VNC 服务/],
    ['连接 Agent: dial tcp host:5922: connection refused', /核对端口.*对应服务/],
    ['ssh: rejected: connect failed ("Connection refused")', /核对端口/],
    ['连接 VNC: dial tcp: lookup missing.test: no such host', /检查主机名/],
    ['连接 Agent: context deadline exceeded', /连接超时/],
    ['连接 VNC: dial tcp [::1]:5901: i/o timeout', /连接超时/],
    ['连接 VNC: dial tcp host:5900: connect: no route to host', /检查网络连接/],
  ]) {
    const result = connectionError(new Error(detail));
    assert.match(result.message, hint);
    assert.equal(result.detail, detail);
  }
});

test('English dial guidance keeps raw details and never replaces trust failures', context => {
  setLocale('en', { persist: false });
  context.after(() => setLocale('zh-CN', { persist: false }));
  const detail = '连接 VNC: dial tcp host:5900: connectex: No connection could be made because the target machine actively refused it.';
  const result = connectionError(detail);
  assert.match(result.message, /Check the port.*VNC service/);
  assert.equal(result.detail, detail);
  assert.match(connectionError('Agent SSH 握手: 服务器身份与本机记录不一致，请核对服务器指纹: connection refused').message, /Verify the server fingerprint/);
  assert.deepEqual(connectionError('SVNC-1002'), { message: 'SVNC-1002' });
  assert.deepEqual(connectionError('unknown error'), { message: 'unknown error' });
});
