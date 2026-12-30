// ExtendedDesktopSize uses unsigned framebuffer coordinates. The backend has
// already translated negative desktop origins into this space.
export function monitorLayout(bytes, width, height) {
  const count = bytes[0];
  if (!count || count > 32 || bytes.length !== 4 + count * 16) return [];
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const screens = [];
  for (let i = 4; i < bytes.length; i += 16) {
    const id = view.getUint32(i);
    const x = view.getUint16(i + 4), y = view.getUint16(i + 6);
    const w = view.getUint16(i + 8), h = view.getUint16(i + 10);
    if (!w || !h || x + w > width || y + h > height || screens.some(s => s.id === id)) return [];
    screens.push({ id, x, y, width: w, height: h });
  }
  return screens;
}

export function sameLayout(a, b) {
  return a.length === b.length && a.every((s, i) => {
    const m = b[i];
    return s.id === m.id && s.x === m.x && s.y === m.y && s.width === m.width && s.height === m.height;
  });
}

export function screenPoint(monitor, x, y) {
  if (![x, y].every(Number.isFinite)) return null;
  return {
    x: monitor.x + Math.min(monitor.width - 1, Math.max(0, Math.floor(x * monitor.width))),
    y: monitor.y + Math.min(monitor.height - 1, Math.max(0, Math.floor(y * monitor.height))),
  };
}
