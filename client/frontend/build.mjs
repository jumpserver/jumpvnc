import { copyFile, mkdir } from 'node:fs/promises';
import { build } from 'esbuild';

await mkdir('../dist', { recursive: true });
await build({
  entryPoints: ['app.js', 'manager.js', 'monitor-window.js'],
  bundle: true,
  format: 'esm',
  outdir: '../dist',
});
await Promise.all(['index.html', 'viewer.html', 'monitor.html', 'style.css', 'manager.css', 'connection.css'].map(
  file => copyFile(file, `../dist/${file}`),
));
await copyFile('../resources/icon.png', '../dist/icon.png');
