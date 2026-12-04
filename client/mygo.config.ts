import metadata from './frontend/package.json' with { type: 'json' };

// MyGo uses name for both the macOS bundle and the Windows executable.
const targetOS = process.env.JUMPVNC_BUILD_OS ?? process.platform;

export default {
  name: targetOS === 'windows' || targetOS === 'win32' ? 'jumpvnc' : 'JumpVNC',
  slug: 'jumpvnc',
  identifier: 'com.sshvnc.desktop',
  version: metadata.version,
  icon: 'resources/icon.png',
  frontendDist: 'dist',
  buildCommand: 'npm --prefix frontend run build',
  out: 'build',
  bindings: 'frontend/generated.ts',
  windows: { displayName: 'JumpVNC', installDirName: 'JumpVNC' },
  linux: { command: 'jumpvnc' },
  fileAssociations: [{
    ext: ['svnc'],
    name: 'JumpVNC Connection',
    mimeType: 'application/x-svnc',
    role: 'Viewer',
  }],
  resources: ['frontend/node_modules/@novnc/novnc/LICENSE.txt'],
};
