import { getLocale, t } from './i18n.js';

function displayHost(host) {
  return host.includes(':') && !host.startsWith('[') ? `[${host}]` : host;
}

function searchWords(query) {
  return query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
}

function matchesProtocol(word, transport) {
  if (transport === 'vnc') return word === 'vnc';
  if (transport === 'subsystem') return word === 'svnc';
  return ['ssh', '隧道', 'ssh隧道', 'tunnel'].includes(word);
}

export function catalogEndpoint(profile, query = '') {
  const match = query && searchWords(query).some(word => matchesProtocol(word, profile.transport))
    ? { protocolMatch: true } : {};
  if (profile.transport === 'vnc') return { host: displayHost(profile.host), port: profile.port, protocol: 'VNC', ...match };
  if (profile.transport === 'subsystem') {
    const user = profile.user ? profile.user + '@' : '';
    return { host: user + displayHost(profile.host), port: profile.port, protocol: 'SVNC', ...match };
  }
  return { host: displayHost(profile.vncHost || '127.0.0.1'), port: profile.vncPort, protocol: t('manager.card.tunnel'), ...match };
}

function matchesEndpoint(word, host, port) {
  if (!port) return false;
  return word === String(port) || word === `${displayHost(host)}:${port}`.toLocaleLowerCase();
}

// Explain a tunnel match without repeating the target already shown in the row.
export function tunnelSearchMatch(profile, query) {
  if (!query || (profile.transport && profile.transport !== 'forward')) return;
  const target = profile.vncHost || '127.0.0.1';
  const hidden = query.toLocaleLowerCase().split(/\s+/).filter(word =>
    !target.toLocaleLowerCase().includes(word) && !matchesEndpoint(word, target, profile.vncPort));
  const portMatch = hidden.find(word => matchesEndpoint(word, profile.host, profile.port));
  if (portMatch) return portMatch === String(profile.port) ? portMatch : displayHost(profile.host) + ':' + profile.port;
  return [profile.host, profile.user, profile.jump].find(value =>
    value && hidden.some(word => value.toLocaleLowerCase().includes(word)));
}

// Pure catalog selection shared by the UI and tests.
export function selectServers(library, view, folderID, query, sort) {
  const folders = new Map(library.folders.map(folder => [folder.id, folder.name]));
  const uncategorized = t('common.uncategorized');
  const words = searchWords(query);
  const matches = server => {
    if (!words.length) return true;
    const profile = server.profile;
    const target = profile.transport === 'forward' || !profile.transport ? profile.vncHost || '127.0.0.1' : '';
    const text = [server.name, profile.host, profile.vncHost, profile.user, profile.jump,
      folders.get(server.folderId) || uncategorized].join(' ').toLocaleLowerCase();
    return words.every(word => matchesProtocol(word, profile.transport) || text.includes(word) ||
      matchesEndpoint(word, profile.host, profile.port) ||
      (target && (word === target || matchesEndpoint(word, target, profile.vncPort))));
  };
  const inScope = server => {
    if (view === 'favorites') return server.favorite;
    if (view === 'folder') return server.folderId === folderID;
    return true;
  };
  const scope = view === 'all' ? library.servers : library.servers.filter(inScope);
  const servers = scope.filter(matches).sort((a, b) => {
    if (sort === 'recent' && a.lastOpened !== b.lastOpened) return b.lastOpened - a.lastOpened;
    if (sort === 'created' && a.createdAt !== b.createdAt) return b.createdAt - a.createdAt;
    return a.name.localeCompare(b.name, getLocale(), { numeric: true }) || a.id.localeCompare(b.id);
  });
  const matchesElsewhere = words.length && !servers.length && view !== 'all'
    ? library.servers.filter(server => !inScope(server) && matches(server)).length : 0;
  return { servers, total: scope.length, matchesElsewhere };
}
