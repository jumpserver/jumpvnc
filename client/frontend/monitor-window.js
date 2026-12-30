import Keyboard from './node_modules/@novnc/novnc/core/input/keyboard.js';
import { initializeI18n } from './i18n.js';
import { bindModifiers } from './native-rfb.js';

initializeI18n();
const image = document.getElementById('screen');
const message = document.querySelector('p');
const keyboard = new Keyboard(image);
let revision = 0, focused = false;
const queue = [];

// MyGo handlers may run concurrently. Preserve input order across the bridge.
async function send(data, move = false) {
  if (move && queue.length > 1 && queue.at(-1).move) queue.pop();
  if (queue.push({ data, move }) > 1) return;
  while (queue.length) {
    try { await window.mygo.call('Viewer.MonitorInput', queue[0].data); }
    catch { queue.length = 0; return; }
    queue.shift();
  }
}
function input(type, ...args) {
  if (!image.hidden) send(JSON.stringify([revision, type, ...args]), type === 'move');
}
function focus() {
  if (image.hidden || focused) return;
  focused = true;
  image.focus();
  input('focus');
}
function release() {
  focused = false;
  keyboard._allKeysUp();
  send('blur');
}
window.addEventListener('focus', focus);
window.addEventListener('blur', release);
bindModifiers(image, keyboard, () => /Mac|iPhone|iPad/.test(navigator.platform));
keyboard.onkeyevent = (...args) => input('key', ...args);
keyboard.grab();

function pointer(e, wheel = 0) {
  const r = image.getBoundingClientRect();
  if (!r.width || !r.height) return;
  const buttons = (e.buttons & 1) | ((e.buttons & 4) >> 1) | ((e.buttons & 2) << 1);
  input(e.type === 'pointermove' ? 'move' : 'pointer',
    (e.clientX - r.left) / r.width, (e.clientY - r.top) / r.height, buttons | wheel);
}
image.onpointerdown = e => {
  focus();
  image.setPointerCapture(e.pointerId);
  pointer(e);
};
image.onpointermove = image.onpointerup = e => pointer(e);
image.onpointercancel = release;
image.onlostpointercapture = e => { if (e.buttons) release(); };
image.oncontextmenu = e => e.preventDefault();
image.onwheel = e => {
  e.preventDefault();
  focus();
  pointer(e, e.deltaY ? (e.deltaY < 0 ? 8 : 16) : (e.deltaX < 0 ? 32 : 64));
  pointer(e);
};

window.mygo.on('monitor-frame', data => {
  const sep = data.indexOf(':');
  const epoch = Number(data.slice(0, sep));
  if (epoch < revision) return;
  if (epoch !== revision) {
    release();
    revision = epoch;
    image.hidden = true;
  }
  const src = data.slice(sep + 1);
  if (src === 'removed') {
    image.onload = null;
    image.removeAttribute('src');
    message.hidden = false;
    return;
  }
  image.onload = () => {
    message.hidden = true;
    if (image.hidden) image.style.width = 'min(100%, ' + 100 * image.naturalWidth / image.naturalHeight + 'vh)';
    image.hidden = false;
    if (document.hasFocus()) focus();
    input('drawn');
  };
  image.onerror = () => send(JSON.stringify([epoch, 'drawn']));
  image.src = src;
});
send('ready');
