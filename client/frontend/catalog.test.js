import test from 'node:test';
import assert from 'node:assert/strict';
import { catalogEndpoint, selectServers, tunnelSearchMatch } from './catalog.js';

test('catalog keeps the destination port separate from the account and host', () => {
  const profile = { host: '2001:db8::1', user: 'demo', port: 5922 };
  assert.deepEqual(catalogEndpoint({ ...profile, transport: 'subsystem' }),
    { host: 'demo@[2001:db8::1]', port: 5922, protocol: 'SVNC' });
  assert.deepEqual(catalogEndpoint({ ...profile, transport: 'vnc', host: '[::1]' }),
    { host: '[::1]', port: 5922, protocol: 'VNC' });
  assert.deepEqual(catalogEndpoint({ ...profile, transport: 'forward', vncHost: 'desktop', vncPort: 5901 }),
    { host: 'desktop', port: 5901, protocol: 'SSH 隧道' });
  assert.equal(catalogEndpoint({ ...profile, vncPort: 5900 }).host, '127.0.0.1');
});

const server = (id, name, folderId, favorite, createdAt, lastOpened, host) => ({
  id, name, folderId, favorite, createdAt, lastOpened,
  profile: { host, user: 'desktop', port: 5922, vncPort: 5900, jump: 'bastion' },
});
const library = {
  folders: [{ id: 'work', name: '工作环境' }, { id: 'lab', name: '测试环境' }],
  servers: [
    server('a', '工作站 10', 'work', true, 1, 30, '10.0.0.10'),
    server('b', '工作站 2', 'work', false, 3, 10, '10.0.0.2'),
    server('c', '测试机', 'lab', true, 2, 0, 'lab.example.com'),
    server('d', '个人电脑', '', false, 4, 20, 'home.example.com'),
  ],
};

test('search combines text terms with folder and favorite filters', () => {
  assert.deepEqual(selectServers(library, 'folder', 'work', '工作环境 10.0.0.2', 'name').servers.map(s => s.id), ['b']);
  assert.deepEqual(selectServers(library, 'favorites', '', 'LAB.EXAMPLE', 'name').servers.map(s => s.id), ['c']);
  assert.equal(selectServers(library, 'favorites', '', '工作站 2', 'name').servers.length, 0);
  assert.deepEqual(selectServers(library, 'all', '', '未分类 bastion', 'name').servers.map(s => s.id), ['d']);
  assert.deepEqual(selectServers(library, 'folder', '', '', 'name').servers.map(s => s.id), ['d']);
});

test('search counts use the active scope and offer other matches only when it is empty', () => {
  const find = (view, id, query) => selectServers(library, view, id, query, 'name');
  const all = find('all', '', 'lab.example');
  assert.equal(all.total, 4);
  assert.equal(all.servers.length, 1);
  assert.deepEqual(find('folder', 'work', 'lab.example'), { servers: [], total: 2, matchesElsewhere: all.servers.length });
  assert.deepEqual(find('favorites', '', '工作站 2'), { servers: [], total: 2, matchesElsewhere: 1 });
  assert.deepEqual(find('folder', '', 'missing'), { servers: [], total: 1, matchesElsewhere: 0 });
  assert.deepEqual(find('folder', 'empty', '  '), { servers: [], total: 0, matchesElsewhere: 0 });
  assert.deepEqual(find('all', '', 'missing'), { servers: [], total: 4, matchesElsewhere: 0 });
  const partial = find('favorites', '', '工作站');
  assert.equal(partial.servers.length, 1);
  assert.equal(partial.total, 2);
  assert.equal(partial.matchesElsewhere, 0);
});

test('tunnel search explains a hidden SSH match while retaining the VNC endpoint', () => {
  const tunnel = { transport: 'forward', user: 'uxguest', host: 'SSH.example', port: 59812,
    vncHost: '127.0.0.1', vncPort: 59803, jump: 'bastion' };
  for (const [query, sshMatch] of [
    ['59812', '59812'], ['ssh.example:59812', 'SSH.example:59812'], ['example', 'SSH.example'],
    ['UXGUEST 59803', 'uxguest'], ['bastion', 'bastion'], ['uxguest 59812', '59812'],
  ]) assert.equal(tunnelSearchMatch(tunnel, query), sshMatch);
  for (const query of ['59803', '127.0.0.1', '127.0.0.1:59803', '   ', '工作环境'])
    assert.equal(tunnelSearchMatch(tunnel, query), undefined);
  assert.equal(tunnelSearchMatch({ ...tunnel, transport: '', host: '::1' }, '[::1]:59812'), '[::1]:59812');
  for (const transport of ['vnc', 'subsystem'])
    assert.equal(tunnelSearchMatch({ ...tunnel, transport }, '59812'), undefined);
});

test('search matches ports and host:port pairs on both ends of a tunnel', () => {
  const servers = [
    { ...library.servers[0], profile: { transport: 'vnc', host: '127.0.0.1', port: 53767 } },
    { ...library.servers[1], profile: { transport: 'forward', host: 'SSH.example', port: 2222, vncHost: '::1', vncPort: 5901 } },
  ];
  const find = query => selectServers({ ...library, servers }, 'all', '', query, 'name').servers.map(s => s.id);
  for (const term of ['53767', '127.0.0.1:53767']) assert.deepEqual(find(term), ['a']);
  for (const term of ['ssh.example:2222', '2222', '::1', '[::1]:5901', '5901']) assert.deepEqual(find(term), ['b']);
  assert.deepEqual(find('SSH.example:5901'), []);
  assert.deepEqual(find('5376'), []);
});

test('protocol searches match whole labels and combine with text, scopes and tunnel endpoints', () => {
  const servers = ['vnc', 'subsystem', 'forward', ''].map((transport, i) => ({
    ...library.servers[i], profile: { ...library.servers[i].profile, transport },
  }));
  const find = query => selectServers({ ...library, servers }, 'all', '', query, 'name').servers.map(s => s.id).sort();
  assert.deepEqual(find('vNc'), ['a']);
  assert.deepEqual(find('工作环境  SvNc'), ['b']);
  assert.deepEqual(find('测试环境 SVNC'), []);
  assert.deepEqual(find('vn'), []);
  for (const query of ['ssh', 'SSH 隧道', 'ssh隧道', '隧道', 'SSH tunnel', 'tunnel'])
    assert.deepEqual(find(query), ['c', 'd']);
  assert.deepEqual(find('ssh 5900 lab.example.com:5922'), ['c']);
  assert.equal(selectServers({ ...library, servers }, 'favorites', '', 'svnc', 'name').matchesElsewhere, 1);

  servers[1].name = 'vnc 备份';
  assert.deepEqual(find('vnc'), ['a', 'b']);
  assert.equal(catalogEndpoint(servers[1].profile, 'VNC').protocolMatch, undefined);
  for (const [i, query] of ['vnc', '工作环境 SVNC', 'SSH 隧道', 'tunnel'].entries())
    assert.equal(catalogEndpoint(servers[i].profile, query).protocolMatch, true);
});

test('natural name sorting, recent connections, and new connections do not mutate the library', () => {
  assert.deepEqual(selectServers(library, 'folder', 'work', '', 'name').servers.map(s => s.id), ['b', 'a']);
  assert.deepEqual(selectServers(library, 'all', '', '', 'recent').servers.map(s => s.id), ['a', 'd', 'b', 'c']);
  assert.deepEqual(selectServers(library, 'all', '', '', 'created').servers.map(s => s.id), ['d', 'b', 'c', 'a']);
  assert.deepEqual(library.servers.map(s => s.id), ['a', 'b', 'c', 'd']);
});
