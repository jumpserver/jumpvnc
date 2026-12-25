import test from 'node:test';
import assert from 'node:assert/strict';
import { setLocale } from './i18n.js';
import { diagnose } from './svnc-diagnostics.js';

test('connection errors have a specific heading and a separate next step in both languages', () => {
  for (const lang of ['zh-CN', 'en']) {
    setLocale(lang, { persist: false });
    for (const code of ['0000', '1001', '1002', '1003', '1004', '2001', '2002', '2003', '3001', '3002', '3003']) {
      const { title, hint, text } = diagnose('SVNC-' + code);
      assert.ok(title && hint && title !== hint);
      assert.ok(text.includes(title) && text.includes(hint) && !text.includes('svnc.'));
    }
    assert.ok(diagnose('SVNC-1001').hint.includes('JumpVNC'));
    assert.equal(diagnose('SVNC-4001').message, diagnose('SVNC-4001').title);
  }
});

test('diagnostics accept exact public identifiers only', () => {
  for (const value of [null, 'constructor', '__proto__', 'SVNC-2001 IP secret', 'SVNC-9999', ['SVNC-3001']]) {
    assert.equal(diagnose(value), undefined);
  }
  for (const lang of ['zh-CN', 'en']) {
    setLocale(lang);
    const { text, rows } = diagnose('SVNC-2001', new Date(0));
    assert.ok(text.includes('SVNC-2001'));
    assert.ok(text.includes('1970-01-01 00:00:00 UTC'));
    assert.equal(rows[1][1], lang === 'en' ? 'Authentication' : '身份验证');
    assert.ok(!text.includes('svnc.'));
  }
});
