import { bindConnectionForm, syncTransport, setProfile, profileFromForm, connectionAttempt, desktopEndpoint } from './transport.js';
import { missingCredentials, promptCredentials, cancelCredentials, profileToSave } from './auth.js';
import RFB from '@novnc/novnc';
import { encodings } from './node_modules/@novnc/novnc/core/encodings.js';
import { supportsWebCodecsH264Decode } from './node_modules/@novnc/novnc/core/util/browser.js';
import { H264Parser } from './node_modules/@novnc/novnc/core/decoders/h264.js';
import { installH264AccessUnits } from './h264-access-units.js';
import { AdaptiveQuality, applyQuality, ConnectionQuality, connectionStatus, formatReceiveRate, latencyTrend, NetworkWindow, qualityPreference, recordDiagnostic } from './performance.js';
import { measureRFB } from './rfb-performance.js';
import { nativeRFB } from './native-rfb.js';
import { audioRFB } from './system-audio.js';
import { soundControls } from './sound-controls.js';
import { floatingToolbar, syncSecureAttention } from './floating-toolbar.js';
import { displayControls } from './display-controls.js';
import { monitorControls } from './monitors.js';
import { unlockControls } from './windows-unlock.js';
import { videoRFB } from './video-rfb.js';
import { backgroundFiles, fileLocationPath, fileLocationInfo, fileActions, bindFileDrop } from './file-location.js';
import { automaticClipboard, cursorPreference, displayPreference, writePreference } from './preferences.js';
import { clipboardSync, updateClipboardControls } from './clipboard.js';
import { desktopDisconnectMessage, desktopDisconnectState } from './windows-recovery.js';
import { fileList } from './file-list.js';
import { fileTransfers } from './file-transfer.js';
import { initializeI18n, setI18nText, syncLocale, t } from './i18n.js';
import { diagnose, renderDiagnosis, renderRows } from './svnc-diagnostics.js';
import { connectionError, errorText as errorMessage } from './backend-messages.js';
import { autoReconnect, reconnectProfile } from './auto-reconnect.js';
import { connectionProgress } from './connection-progress.js';

initializeI18n();
installH264AccessUnits(H264Parser);
const MeasuredRFB = measureRFB(nativeRFB(videoRFB(audioRFB(RFB), encodings, supportsWebCodecsH264Decode)));

const $ = (id) => document.getElementById(id);
const call = (method, ...args) => window.mygo.call('Viewer.' + method, ...args);
const form = $('connect-form');
bindConnectionForm(form, showConnectionError);
const filesPanel = $('files-panel');
const list = $('file-list');
const folderForm = $('folder-form');
const folderName = $('folder-name');
let folderRequest;
const uploadOptions = $('upload-options');
const uploadMenu = $('upload-menu');
const diagnostics = $('session-diagnostics');
const display = displayControls($);
const unlock = unlockControls($, call, () => {
  display.stopPan();
  showPanel(null);
}, (paused, id) => {
  clipboard?.pause(paused);
  if (paused) call('ProtectUnlockClipboard', id).catch(() => {});
});
const toolbar = floatingToolbar($, unlock, display.focus, syncToolbarState);
function syncToolbarState() {
  window.mygo.call('Manager.SetToolbarState', toolbar.pinned, screenOnly, !$('send-secure-attention').hidden).catch(console.error);
}
const setSoundDesktop = soundControls($('sound-toggle'), $('sound-controls'));
const confirmDisconnect = $('disconnect-confirm');

let client;
let foreground = false;
const monitors = monitorControls($, call, toolbar, display, () => foreground);
let foregroundRevision = 0;
window.mygo.on('desktop-foreground', active => {
  if (foreground === active) return;
  foreground = active;
  if (!active) {
    toolbar.close();
    cancelPaste();
  }
  foregroundRevision++;
  client?.setForeground(active || monitors.hasWindows());
  if (active) {
    // A suspended WebView may not receive storage events until it resumes.
    syncLocale();
    client?.restoreFit();
    if (document.activeElement === $('fullscreen-toolbar-grip')) display.focus();
  }
  unlock.setForeground(active);
});
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) client?.restoreFit();
});

let connected = false;
const fileService = backgroundFiles(call, showFileService);
let connecting = false;
let disconnecting = false;
let savedProfile;
let connectionTransport;
let fromJumpServer = false;
// A downloaded file supplies its own endpoint and host key. Keep clipboard sharing explicit.
let fromJumpServerFile = false;
const canSyncClipboard = () => !fromJumpServerFile && automaticClipboard();
let rejectedVNCRevision;
let profileReady = false;
let savingConnection = false;
let temporaryConnection = false;
let editingSnapshot;
let directory = '/';
let fileLocation;
let listRequest = 0;
let connectionRequest;
const progress = connectionProgress($);
let pendingDrop;
let pendingPaste;
let stopPerformance;
let refreshDiagnostics;
let refreshEndpoint;
let activePanel = null;
let serverName = '';
let clipboard;
let clipboardTimer;

const reconnect = autoReconnect({
  progress: info => status(info.seconds ? 'viewer.status.reconnectIn' : 'viewer.status.reconnecting', info),
  open(profile) {
    connectionRequest = new AbortController();
    return window.mygo.callWith('Viewer.Reconnect', [profile], { signal: connectionRequest.signal });
  },
  attach: attachDesktop,
  timeout: profile => disconnect('', '', { profile, timedOut: true }),
  failed(reason, detail) {
    if (reason === 'exhausted') return disconnect(t('viewer.status.reconnectFailed', detail));
    if (reason === 'hostKey') return disconnect(t('viewer.status.hostChanged'));
    if (reason === 'auth') return disconnect(t('viewer.status.reauth'));
    return disconnectOnError(detail);
  },
});

let copiedTimer;
function clearCopyFeedback() {
  clearTimeout(copiedTimer);
  $('clipboard-copy').removeAttribute('data-copied');
}

function clipboardStatus(message, state = '') {
  clearCopyFeedback();
  const status = $('clipboard-status');
  if (status.textContent !== message) status.textContent = message;
  status.dataset.state = state;
  $('clipboard-toggle').title = t('viewer.clipboard.tooltip', { message });
}

function clipboardError(error) { clipboardStatus(errorMessage(error), 'error'); }

function stopClipboard() {
  clearTimeout(clipboardTimer);
  clipboard?.stop();
  clipboard = undefined;
  $('clipboard-text').value = '';
  clipboardStatus('');
  $('clipboard-toggle').title = t('viewer.toolbar.clipboard');
}

function startClipboard(rfb, id) {
  stopClipboard();
  const sync = clipboard = clipboardSync({
    automatic: canSyncClipboard,
    allowed: direction => rfb.clipboardAllowed(direction),
    read: () => call('ReadClipboard', id),
    prepare: (text, copyToLocal) => call('PrepareClipboardText', id, text, copyToLocal),
    send: text => rfb.clipboardPasteFrom(text),
    changed: text => { $('clipboard-text').value = text; },
    report: clipboardStatus,
  });
  rfb.commandAsControl = /Mac|iPhone|iPad/.test(navigator.platform);
  rfb.beforePaste = async plain => {
    const revision = foregroundRevision;
    const current = () => clipboard === sync && foreground && foregroundRevision === revision &&
      connected && !rfb.viewOnly && !document.querySelector('dialog[open]');
    if (!current()) return true;
    if (!plain && (!canSyncClipboard() || !rfb.clipboardAllowed('toRemote'))) return false;
    const discard = token => call('CancelClipboardFiles', id, token).catch(() => {});
    try {
      return await sync.paste(includeText => call('PasteClipboard', id, includeText, plain), current, selection => {
        if (transfers.busy || !fileService.ready) {
          discard(selection.id);
          throw new Error(t('viewer.files.pasteBusy'));
        }
        previewPaste(id, selection);
      }, discard);
    } catch (error) {
      if (current()) {
        if (fileService.available && !fileService.ready) showPanel('files');
        else window.alert(errorMessage(error));
      }
      return true;
    }
  };
  rfb.onClipboardError = clipboardError;
  async function tick() {
    if (clipboard !== sync) return;
    try { await sync.sync(); } catch (error) { if (clipboard === sync) clipboardError(error); }
    if (clipboard === sync) clipboardTimer = setTimeout(tick, 250);
  }
  syncClipboardMode();
  tick();
}

function syncClipboardMode() {
  if (!clipboard) return;
  const mode = updateClipboardControls($, client, canSyncClipboard());
  const state = $('clipboard-status').dataset.state;
  if (!$('clipboard-send').disabled && (state === 'draft' || state === 'sent')) {
    clipboardStatus(t(state === 'draft' ? 'viewer.clipboard.unsent' : 'viewer.clipboard.sent'), state);
  } else clipboardStatus(mode);
}

function showPanel(name) {
  if (name !== 'files') cancelPaste();
  if (!name && filesPanel.contains(document.activeElement)) display.focus();
  if (name !== 'files') closeFolderForm();
  activePanel = name;
  showUploadMenu(null);
  filesPanel.hidden = name !== 'files';
  syncTabFiles();
  if (name === 'files' && !list.hasAttribute('aria-busy')) readDirectory(directory);
}

let qualityKey = '';
let adaptiveQuality = new AdaptiveQuality();
let lastVideoTarget;

function showVideoTarget(sample) {
  lastVideoTarget = sample;
  const target = sample?.videoTarget;
  const textMode = $('quality-profile').value === 'sharp';
  $('frame-rate-row').hidden = textMode;
  $('frame-rate').options[3].disabled = Boolean(target && target.maxFps < 60);
  let note = '';
  if (textMode) note = t('viewer.settings.qualitySharpNote');
  else if (!supportsWebCodecsH264Decode) note = t('viewer.settings.qualityVideoFallback');
  else if (target) note = t('viewer.settings.videoTarget', target);
  else if (sample?.lastEncoding) note = t('viewer.settings.targetUnavailable');
  $('quality-settings').textContent = note;
  $('quality-settings').hidden = !note;
}

function selectQuality(save = false) {
  const select = $('quality-profile');
  const pref = qualityPreference(select.value, $('frame-rate').value);
  adaptiveQuality = new AdaptiveQuality();
  if (client) {
    client.setNetworkPressure(false);
    applyQuality(client, pref.name, pref.fps);
  }
  showVideoTarget(null);
  toolbar.refresh();
  if (save && qualityKey) {
    try { localStorage.setItem(qualityKey, JSON.stringify(pref)); } catch { /* Session preference still applies. */ }
  }
}

function loadQuality(id) {
  if (!id || qualityKey === 'sshvnc.quality.' + id) return;
  qualityKey = 'sshvnc.quality.' + id;
  const pref = displayPreference(id);
  $('quality-profile').value = pref.name;
  $('frame-rate').value = String(pref.fps);
  selectQuality();
}

window.mygo.on('desktop-preview', request => {
  if (!connected || !client || disconnecting) return;
  const image = client.desktopPreview();
  if (image) window.mygo.call('Manager.SetDesktopPreview', request, image).catch(console.error);
});

function publishTabSignal(online, signal, latency = -1) {
  window.mygo.call('Manager.SetTabSignal', online, signal, latency).catch(console.error);
}

function resetPerformance() {
  if (diagnostics.open) diagnostics.close();
  $('diag-details').open = false;
  $('diag-latency').hidden = true;
  publishTabSignal(false, 0);
  stopPerformance?.();
  stopPerformance = undefined;
  showVideoTarget(null);
  for (const element of document.querySelectorAll('[data-metric]')) element.textContent = '—';
  $('connection-overlay').hidden = true;
  $('overlay-rate-unit').textContent = '';
}

function signalLevel(millis) {
  return millis === null ? 0 : millis <= 30 ? 4 : millis <= 80 ? 3 : millis <= 150 ? 2 : 1;
}

function showLatency(snapshot) {
  const visible = snapshot?.rttMillis != null && snapshot.rttHistory?.length;
  $('diag-latency').hidden = !visible;
  if (!visible) return;
  const format = ms => ms < 1 ? '< 1 ms' : Math.round(ms) + ' ms';
  const trend = latencyTrend(snapshot.rttHistory);
  $('diag-rtt').textContent = format(snapshot.rttMillis);
  $('trend-line').setAttribute('d', trend.line);
  $('trend-area').setAttribute('d', trend.area);
  $('trend-point').setAttribute('cx', trend.end.x);
  $('trend-point').setAttribute('cy', trend.end.y);
  $('diag-peak').textContent = t('viewer.diagnostics.peak', { delay: format(snapshot.rttMaxMillis) });
  $('diag-variation').dataset.level = trend.variation;
  $('diag-variation').textContent = t(`viewer.diagnostics.${trend.variation}`);
}

function showMetrics(sample, snapshot, rates, transport) {
  showLatency(snapshot);
  const speed = bytes => bytes == null ? '—' : formatSize(Math.round(bytes)) + '/s';
  $('diag-receive').textContent = speed(rates?.receiveBytesPerSecond);
  $('diag-send').textContent = speed(rates?.sendBytesPerSecond);
  $('diag-traffic').textContent = snapshot ? formatSize(snapshot.receivedBytes + snapshot.sentBytes) : '—';
  $('diag-protocol').textContent = transport === 'subsystem' ? 'SVNC' : transport === 'vnc' ? 'VNC' : t('manager.card.protocolTunnel');
  $('diag-resolution').textContent = sample?.width && sample.height ? sample.width + ' × ' + sample.height : '—';
  const rate = sample?.updatesPerSecond;
  $('diag-updates').textContent = rate == null ? '—' : rate === 0 ? t('viewer.diagnostics.idle')
    : (rate < 1 ? '< 1' : Math.round(rate)) + ' ' + t('viewer.overlay.updateRateUnit');

  function optional(id, value) {
    const field = $(id);
    field.parentElement.hidden = !value;
    field.textContent = value || '';
  }
  optional('diag-encoding', sample?.lastEncoding);
  const mode = sample?.lastEncoding === 'H.264' && sample.encoderMode;
  optional('diag-encoder', mode === 'Hardware' ? t('viewer.diagnostics.hardware')
    : mode === 'Software' ? t('viewer.diagnostics.software') : null);
  const capture = sample?.captureMethod;
  optional('diag-capture', capture === 'Not reported' || capture === 'Unavailable' ? null : capture);
}

function startPerformance(rfb, id, transport) {
  stopPerformance?.();
  const network = new NetworkWindow();
  const quality = new ConnectionQuality();
  const managed = fromJumpServer || fromJumpServerFile;
  const log = [];
  const save = $('export-diagnostics');
  const heading = $('diagnostics-title');
  const overlay = $('connection-overlay');
  $('overlay-rtt').parentElement.hidden = true;
  const labels = $('diag-latency').querySelectorAll('dt span');
  labels[0].dataset.i18n = managed ? 'viewer.diagnostics.gatewayDelay' : 'viewer.diagnostics.latency';
  labels[1].dataset.i18n = managed ? 'viewer.diagnostics.gatewayVariation' : 'viewer.diagnostics.variation';
  for (const label of labels) label.textContent = t(label.dataset.i18n);
  let stopped = false;
  let lastSignal = 0, lastLatency = -1;
  publishTabSignal(true, lastSignal);
  let timer;
  const active = () => !stopped && client === rfb && connected;
  stopPerformance = () => {
    stopped = true;
    refreshDiagnostics = undefined;
    clearTimeout(timer);
    save.onclick = null;
    save.disabled = true;
  };
  save.onclick = async () => {
    save.disabled = true;
    try {
      const saved = await call('ExportDiagnostics', id, t('viewer.diagnostics.export'), JSON.stringify(log, null, 2));
      if (saved && active()) toolbar.close();
    } catch {
      if (active()) window.alert(t('viewer.diagnostics.exportFailed'));
    } finally {
      if (active()) save.disabled = false;
    }
  };

  let lastRevision = foregroundRevision;
  async function tick() {
    if (!active()) return;
    const wasForeground = foreground && lastRevision === foregroundRevision;
    lastRevision = foregroundRevision;
    const sample = rfb.performanceSnapshot();
    if (sample) showVideoTarget(sample);
    let snapshot;
    try {
      snapshot = await call('Performance', id);
    } catch {
      // Desktop metrics remain available without a network sample.
    }
    if (!active() || (snapshot && snapshot.id !== id)) return;
    const rates = snapshot && network.sample(snapshot);
    const receiveMbps = rates?.receiveMbps ?? null;
    const rttMillis = snapshot?.rttMillis ?? null;
    const current = wasForeground && lastRevision === foregroundRevision ? sample : null;
    const signals = quality.update(current, rttMillis);
    const state = connectionStatus(signals);
    if (heading.dataset.state !== state) {
      heading.dataset.state = state;
      heading.dataset.i18n = `viewer.diagnostics.${state}`;
      heading.textContent = t(heading.dataset.i18n);
    }
    if (current) {
      const name = $('quality-profile').value, fps = Number($('frame-rate').value);
      const previous = adaptiveQuality.lastChange;
      const changed = adaptiveQuality.update(current, transport === 'vnc' ? null : rttMillis,
        receiveMbps, rfb.videoMbps, rfb.videoFps, name === 'auto', !fps);
      rfb.setNetworkPressure(adaptiveQuality.networkPressure);
      if (changed) {
        const mbps = rfb.videoMbps, videoFps = rfb.videoFps;
        applyQuality(rfb, name, fps, adaptiveQuality.tier);
        // A fixed frame rate or bitrate can leave two adjacent tiers identical.
        if (mbps === rfb.videoMbps && videoFps === rfb.videoFps) adaptiveQuality.lastChange = previous;
      }
      recordDiagnostic(log, current, snapshot, {
        transport, managed, receiveMbps, signals, adjustment: adaptiveQuality.lastChange,
      });
      if (log.length === 1) save.disabled = false;
    }

    const elapsed = Math.floor(snapshot?.elapsedSeconds);
    const duration = snapshot ? [Math.floor(elapsed / 3600), Math.floor(elapsed / 60) % 60, elapsed % 60]
      .map(value => String(value).padStart(2, '0')).join(':') : '—';
    $('diag-duration').textContent = $('overlay-duration').textContent = duration;
    const rtt = $('overlay-rtt');
    rtt.parentElement.hidden = rttMillis === null;
    if (rttMillis !== null) {
      rtt.textContent = rttMillis < 0.1 ? '< 0.1' : rttMillis.toFixed(1);
    }
    refreshDiagnostics = () => showMetrics(current, snapshot, rates, transport);
    if (diagnostics.open) refreshDiagnostics();
    const signal = signalLevel(rttMillis);
    const latency = rttMillis === null ? -1 : Math.round(rttMillis);
    if (signal !== lastSignal || latency !== lastLatency) {
      lastSignal = signal;
      lastLatency = latency;
      publishTabSignal(true, signal, latency);
    }
    const { value, unit } = formatReceiveRate(receiveMbps);
    $('overlay-updates').textContent = sample ? sample.updatesPerSecond.toFixed(1) : '—';
    $('overlay-receive').textContent = value;
    $('overlay-rate-unit').textContent = unit ? unit + ' ' : '';
    $('info-resolution').textContent = $('overlay-resolution').textContent = sample?.width && sample.height ? sample.width + '×' + sample.height : '—';
    overlay.hidden = !$('overlay-enabled').checked;
    timer = setTimeout(tick, 1000);
  }
  tick();
}

let currentStatus;
function status(key, values) {
  currentStatus = { key, values };
  const message = t(key, values);
  $('connection-status').textContent = message;
  $('state-title').textContent = message;
}

function diagnosticMessage(id, value) {
  const diagnosis = diagnose(connectionTransport, value);
  renderDiagnosis($(id + '-details'), diagnosis, text => call('CopyDiagnostics', text));
  return diagnosis?.message || value;
}

const diagnosisToggle = $('state-diagnosis-toggle');
const diagnosisDetails = $('state-error-details');
const diagnosisCopy = $('state-diagnosis-copy');
let connectionDiagnosis, diagnosisSource;

function expandDiagnosis(expanded) {
  diagnosisToggle.setAttribute('aria-expanded', String(expanded));
  diagnosisDetails.hidden = !expanded;
}

diagnosisToggle.addEventListener('click', () => expandDiagnosis(diagnosisDetails.hidden));
diagnosisCopy.addEventListener('click', async () => {
  const current = connectionDiagnosis;
  if (!current) return;
  try {
    await call('CopyDiagnostics', current.text);
    if (current !== connectionDiagnosis) return;
    diagnosisCopy.querySelector('span').textContent = t('svnc.Copied');
    diagnosisDetails.querySelector('p').hidden = true;
  } catch {
    if (current === connectionDiagnosis) diagnosisDetails.querySelector('p').hidden = false;
  }
});

let screenOnly = false;

window.mygo.on('svnc-confirmation', value => {
  if (!connecting || disconnecting || connectionTransport !== 'subsystem') return;
  if (value === 'control' || value === 'view') {
    screenOnly = value === 'view';
    if (reconnect.active) {
      progress.stop();
      $('cancel-reconnect').hidden = false;
    } else {
      progress.serverConnected();
    }
    status('viewer.status.connectingDesktop');
    return;
  }
  if (!['15', '30', '60'].includes(value)) return;
  status('svnc.Waiting');
  progress.confirm(Number(value));
  $('cancel-reconnect').hidden = true;
});
$('cancel-connection').addEventListener('click', () => {
  if (connecting && !disconnecting) disconnect('', '', { cancelled: true });
});

function showConnectionError(message, detail = '') {
  const at = new Date();
  connectionDiagnosis = diagnose(connectionTransport, message, at);
  diagnosisSource = connectionDiagnosis && { code: message, at };
  $('connection-view').classList.toggle('svnc-error', !!connectionDiagnosis);
  diagnosisToggle.hidden = !connectionDiagnosis;
  expandDiagnosis(false);
  renderRows(diagnosisDetails.querySelector('dl'), connectionDiagnosis);
  diagnosisCopy.querySelector('span').textContent = t('svnc.CopyShort');
  diagnosisDetails.querySelector('p').hidden = true;
  if (connectionDiagnosis) status('svnc.' + message);
  $('connect-error').textContent = connectionDiagnosis?.message || message;
  $('connect-error').hidden = !message;
  $('state-error').textContent = connectionDiagnosis?.hint ?? message;
  $('state-error').hidden = !$('state-error').textContent;
  $('error-details').open = false;
  $('error-details').hidden = !!connectionDiagnosis || !detail || detail === message;
  $('error-detail').textContent = connectionDiagnosis ? '' : detail;
}

function disconnectOnError(error) {
  const { message, detail } = connectionError(error);
  return disconnect(message, detail);
}

function syncTabFiles() {
  const button = $('files-toggle');
  button.hidden = !connected || !fileService.available;
  button.setAttribute('aria-expanded', String(activePanel === 'files'));
  button.classList.toggle('transferring', transfers.busy);
  window.mygo.call('Manager.SetTabFiles', connected && fileService.available, activePanel === 'files', transfers.busy).catch(console.error);
}

function syncControls() {
  $('connect').disabled = !profileReady || savingConnection || connecting || connected || disconnecting;
  for (const id of ['save-connection', 'save-connect']) {
    $(id).disabled = $('connect').disabled;
    $(id).hidden = fromJumpServer || fromJumpServerFile;
  }
  $('connection-cancel').disabled = savingConnection;
  $('state-actions').hidden = $('connect').disabled;
  $('cancel-reconnect').hidden = !reconnect.active || !$('connection-progress').hidden;
  $('cancel-reconnect').disabled = disconnecting;
  $('disconnect').hidden = !connected && !connecting;
  $('disconnect').disabled = disconnecting;
  $('refresh').disabled = !connected || !fileService.ready;
  syncFileActions();
  syncTabFiles();
  $('clipboard-toggle').disabled = !connected || screenOnly;
  toolbar.setConnected(connected);
}

function syncFileActions() {
  const count = files.selected.length;
  const ready = files.ready || fileLocation?.permissions?.list === false;
  // The proxy advertises permissions before it knows whether the asset accepts SFTP.
  $('file-access').hidden = !ready || !fileLocation?.permissions;
  const actions = fileActions(fileLocation, connected && fileService.ready && ready && !transfers.busy, count);
  $('paste-confirm').disabled = !pendingPaste || !actions.upload;
  $('upload').disabled = !!pendingPaste || !actions.upload;
  uploadOptions.disabled = $('upload').disabled;
  if ($('upload').disabled) showUploadMenu(null);
  $('download').disabled = !!pendingPaste || !actions.download;
  $('download-label').textContent = count ? t('viewer.files.downloadCount', { count }) : t('viewer.files.download');
  $('mkdir').disabled = !actions.upload;
  syncFolderForm();
  $('drop-target').hidden = !!pendingPaste || !actions.upload;
}

function showFileService(state, location) {
  if (state === 'denied') {
    listRequest++;
    list.removeAttribute('aria-busy');
    files.reset('');
    cancelPaste();
  }
  const service = $('file-service');
  const noList = location?.permissions?.list === false;
  if (!fileService.ready || noList || location?.permissions?.upload === false) closeFolderForm();
  const blocked = noList && !location.permissions.upload;
  service.hidden = fileService.ready && !blocked;
  service.classList.toggle('loading', state === 'loading');
  $('file-service-advice').hidden = state !== 'denied' && !blocked;
  $('refresh').hidden = !fileService.ready || noList;
  $('download').hidden = noList;
  $('mkdir').hidden = noList;
  filesPanel.querySelector('.list-head').hidden = noList;
  $('file-search-bar').hidden = noList;
  list.hidden = noList;
  $('retry-files').hidden = state !== 'failed' && state !== 'timeout';
  if (!fileService.ready || blocked) showFileServiceMessage(state, blocked);
  fileLocation = location;
  updateFileLocation();
  syncControls();
  if (fileService.ready && activePanel === 'files') readDirectory(directory);
}

function showFileServiceMessage(state, blocked) {
  const messages = {
    loading: t('viewer.files.loadingService'),
    denied: t('viewer.files.serviceDenied'),
    timeout: t('viewer.files.serviceTimeout'),
    failed: t('viewer.files.serviceFailed'),
  };
  const code = blocked || state === 'denied' ? 'SVNC-4001' : 'SVNC-4002';
  const value = connectionTransport === 'subsystem' && state !== 'loading'
    ? code : blocked ? messages.denied : messages[state];
  $('file-service-message').textContent = diagnosticMessage('file-service-message', value);
}

$('retry-files').addEventListener('click', fileService.retry);

function showFilesOffline() {
  closeFolderForm();
  directory = '/';
  listRequest++;
  $('breadcrumbs').textContent = '/';
  fileLocation = undefined;
  $('file-location').hidden = true;
  list.removeAttribute('aria-busy');
  files.reset(() => t('viewer.files.offline'));
  syncControls();
}

function setDesktopTitle(name) {
  serverName = name;
  document.title = name + ' · JumpVNC';
  $('toolbar-session-name').textContent = name;
  $('toolbar-session').title = name;
}
window.mygo.on('desktop-title', setDesktopTitle);
window.mygo.on('desktop-session-count', count => {
  $('toolbar-session-count').textContent = count;
});

function applySavedServer(server) {
  fromJumpServer = !!server.fromJumpServer;
  fromJumpServerFile = !!server.fromJumpServerFile;
  loadQuality(server.id);
  savedProfile = { ...server.profile, vncPassword: '', sshPassword: '' };
  setDesktopTitle(server.name);
  setProfile(form, server.profile);
  $('state-endpoint').textContent = fromJumpServer ? serverName : desktopEndpoint(server.profile);
}

async function saveProfile(profile, values) {
  const server = await call('SaveProfile', profileToSave(profile, values, savedProfile));
  applySavedServer(server);
}

function showConnectionForm() {
  $('connect-error').hidden = true;
  editingSnapshot = profileFromForm(form);
  syncControls();
  $('connection-dialog').showModal();
}

function cancelConnectionForm() {
  if (savingConnection) return;
  if (editingSnapshot) setProfile(form, editingSnapshot);
  editingSnapshot = undefined;
  $('connection-dialog').close();
}

function promptDesktopCredentials(profile, fields, message = '') {
  const rejected = savedProfile.storedPassword && rejectedVNCRevision === (savedProfile.passwordRef || '');
  const hint = () => message || (fields.includes('vncPassword') && rejected ? t('viewer.status.previousAuthFailed') : '');
  return promptCredentials(profile, fields, () => diagnosticMessage('credentials-message', hint()),
    temporaryConnection || fromJumpServer || fromJumpServerFile ? null : saveProfile);
}

async function connect({ reloadSaved = false, once = false } = {}) {
  if ((!profileReady && !reloadSaved) || savingConnection || connecting || connected || disconnecting) return;
  temporaryConnection = once;
  connectionRequest = new AbortController();
  const { signal } = connectionRequest;
  connecting = true;
  syncControls();
  $('connection-view').classList.remove('cancelled');
  showConnectionError('');
  let profile;
  try {
    if (reloadSaved) {
      status('viewer.status.readingConnection');
      const server = await call('Defaults');
      if (signal.aborted || !connecting) return;
      applySavedServer(server);
      profileReady = true;
    }
    if (!form.checkValidity()) {
      connecting = false;
      syncControls();
      status('viewer.status.needsInfo');
      if (!$('connection-dialog').open) showConnectionForm();
      form.reportValidity();
      return;
    }
    if ($('connection-dialog').open) {
      editingSnapshot = undefined;
      $('connection-dialog').close();
    }
    profile = connectionAttempt(form, savedProfile, rejectedVNCRevision);
    // A one-time connection can use a different protocol than the saved profile.
    connectionTransport = profile.transport;
    $('state-endpoint').textContent = fromJumpServer ? serverName : desktopEndpoint(profile);
    showPanel(null);
    status('viewer.status.connectingDesktop');
    const missing = fromJumpServer ? [] : missingCredentials(profile);
    if (missing.length) {
      if (!await promptDesktopCredentials(profile, missing)) { await disconnect(); return; }
      if (signal.aborted) return;
    }
    progress.start();
    let connection;
    const confirmedHosts = new Set();
    while (!signal.aborted) {
      connection = await window.mygo.callWith('Viewer.Connect', [profile], { signal });
      if (signal.aborted) return;
      if (connection.auth) {
        if (!await promptDesktopCredentials(profile, connection.auth.fields, connection.auth.message)) { await disconnect(); return; }
        continue;
      }
      if (!connection.hostKey) break;
      const identity = connection.hostKey;
      if (confirmedHosts.has(identity.host)) throw new Error(t('viewer.status.hostChanged'));
      $('host-key-host').textContent = identity.host;
      $('host-key-fingerprint').textContent = `${identity.algorithm} · ${identity.fingerprint}`;
      const dialog = $('host-key-dialog');
      dialog.returnValue = '';
      const accepted = new Promise(resolve => dialog.addEventListener('close', () => resolve(dialog.returnValue === 'trust'), { once: true }));
      dialog.showModal();
      const trusted = await accepted;
      if (signal.aborted) return;
      if (!trusted) { await disconnect(); return; }
      profile.trustHostKey = identity.fingerprint;
      profile.trustHost = identity.host;
      confirmedHosts.add(identity.host);
    }
    if (signal.aborted) return;
    attachDesktop(profile, connection);
  } catch (err) {
    if (!signal.aborted && connecting) await disconnectOnError(err);
  }
}

function attachDesktop(profile, connection) {
  const screen = $('vnc-screen');
  screen.hidden = false;
  if (!reconnect.active) progress.serverConnected();
  const rfb = new MeasuredRFB(screen, connection.url, {
    shared: true,
    credentials: connection.password ? { username: profile.vncUsername, password: connection.password } : {},
  });
  client = rfb;
  rfb.clipboardPolicy = connection.clipboardPolicy;
  rfb.setForeground(foreground);
  const current = () => client === rfb;
  let desktopName = '';
  const updateEndpoint = refreshEndpoint = () => {
    if (client !== rfb) return;
    const endpoint = fromJumpServer ? serverName : desktopEndpoint(profile);
    const address = `${profile.jump ? profile.jump + ' → ' : ''}${endpoint}`;
    $('connection-endpoint').textContent = screenOnly ? address + ' · ' + t('svnc.ViewOnly') : address;
    $('connection-backend').textContent = desktopName || t('viewer.status.awaitingDesktopName');
    if (connected) {
      syncSecureAttention($('send-secure-attention'), desktopName, screenOnly);
      syncToolbarState();
    }
  };
  rfb.addEventListener('desktopname', ({ detail }) => {
    desktopName = detail.name;
    updateEndpoint();
  });
  rfb.cursorMode = $('cursor-mode').value;
  adaptiveQuality = new AdaptiveQuality();
  applyQuality(rfb, $('quality-profile').value, $('frame-rate').value);
  rfb.scaleViewport = true;
  rfb.addEventListener('clipboard', ({ detail }) => {
    if (!current() || !connected || screenOnly) return;
    clipboard?.receive(detail.text).catch(clipboardError);
  });
  rfb.addEventListener('clipboardcapabilities', () => {
    if (current() && connected) clipboard?.sync(true).catch(clipboardError);
  });
  const showDesktop = () => {
    if (!current() || disconnecting) return;
    const reconnecting = reconnect.active;
    reconnect.stop();
    progress.stop();
    screenOnly = screenOnly || !!connection.viewOnly;
    rfb.viewOnly = screenOnly;
    $('view-only-indicator').hidden = !screenOnly;
    screen.hidden = false;
    connecting = false;
    connected = true;
    if (!fromJumpServer && !fromJumpServerFile) call('DesktopConnected', connection.id).catch(console.error);
    updateEndpoint();
    $('connection-view').hidden = true;
    display.attach(rfb);
    monitors.attach(rfb, connection.id);
    status(screenOnly ? 'svnc.ViewOnly' : 'viewer.status.connected');
    display.focus();
    if (connection.files && !screenOnly) fileService.connect(connection.id);
    else syncControls();
    const previous = savedProfile;
    if (!temporaryConnection && profile.identity && profile.identity !== previous.identity) {
      const { host, port, user, transport, jump, identity, knownHosts, hostKeyAlias, vncHost, vncPort, vncUsername } = profile;
      call('RememberIdentity', { host, port, user, transport, jump, identity, knownHosts, hostKeyAlias, vncHost, vncPort, vncUsername,
        passwordRef: previous.passwordRef }, previous.identity || '')
        .then(updated => {
          if (updated && savedProfile === previous && current()) applySavedServer({ name: serverName, profile: updated });
        })
        .catch(err => window.alert(t('viewer.status.identitySaveFailed', { message: errorMessage(err) })));
    }
    startPerformance(rfb, connection.id, profile.transport);
    if (screenOnly) return;
    startClipboard(rfb, connection.id);
    setSoundDesktop(rfb);
    unlock.connect(connection.id, { transport: profile.transport, fromJumpServer, fromJumpServerFile, reconnecting });
  };
  rfb.addEventListener('securityfailure', () => {
    if (!current()) return;
    if (savedProfile.storedPassword) rejectedVNCRevision = savedProfile.passwordRef || '';
    disconnect(profile.transport === 'subsystem' ? 'SVNC-3003' : t('viewer.status.vncAuthFailed'));
  });
  rfb.addEventListener('credentialsrequired', async ({ detail }) => {
    if (!current()) return;
    if (profile.transport === 'subsystem' && connection.password && detail.types.every(type => type === 'password')) {
      rfb.sendCredentials({ password: connection.password });
      return;
    }
    if (reconnect.active) return disconnect(t('viewer.status.reauth'));
    const fields = detail.types.map(type => ({ username: 'vncUsername', password: 'vncPassword' })[type]).filter(Boolean);
    if (!fields.length) { await disconnect(t('viewer.status.unsupportedAuth')); return; }
    const accepted = await promptDesktopCredentials(profile, fields);
    if (client !== rfb) return;
    if (!accepted) { await disconnect(); return; }
    const credentials = {};
    if (fields.includes('vncUsername')) credentials.username = profile.vncUsername;
    if (fields.includes('vncPassword')) credentials.password = profile.vncPassword;
    rfb.sendCredentials(credentials);
  });
  rfb.addEventListener('disconnect', (event) => {
    if (!current()) return;
    const target = reconnect.active ? profile : reconnectProfile(profile, { connected, fromJumpServer, fromJumpServerFile });
    if (!connected && profile.transport === 'subsystem') {
      disconnect('SVNC-0000', '', { profile: target });
      return;
    }
    disconnect(desktopDisconnectMessage(connected, event.detail.clean, rfb.failureReason), rfb.failureReason, { profile: target });
  });
  rfb.addEventListener('connect', showDesktop, { once: true });
}

function resetDesktop(message, detail, cancelled) {
  progress.stop();
  screenOnly = false;
  $('view-only-indicator').hidden = true;
  toolbar.setConnected(false);
  syncSecureAttention($('send-secure-attention'));
  syncToolbarState();
  if (confirmDisconnect.open) confirmDisconnect.close('cancel');
  unlock.reset();
  monitors.attach(null);
  display.attach(null);
  const state = desktopDisconnectState({ connected, fromJumpServer, fromJumpServerFile, message, cancelled });
  setSoundDesktop(undefined);
  connecting = false;
  connected = false;
  fileService.reset();
  transfers.reset();
  showPanel(null);
  resetPerformance();
  stopClipboard();
  pendingDrop = undefined;
  cancelCredentials();
  if ($('host-key-dialog').open) $('host-key-dialog').close();
  if ($('drop-dialog').open) $('drop-dialog').close();
  if ($('clipboard-dialog').open) $('clipboard-dialog').close();
  const rfb = client;
  client = undefined;
  refreshEndpoint = undefined;
  rfb?.disconnect();
  $('vnc-screen').hidden = true;
  $('vnc-screen').replaceChildren();
  $('connection-view').hidden = false;
  $('connection-view').classList.toggle('cancelled', !!cancelled);
  $('connection-endpoint').textContent = t('viewer.settings.notConnected');
  $('connection-backend').textContent = '';
  status(state.titleKey);
  if (state.hintKey) setI18nText($('state-endpoint'), state.hintKey);
  $('reconnect').hidden = !state.reconnect;
  $('edit-connection').hidden = !state.edit;
  $('close-tab').hidden = state.reconnect;
  showFilesOffline();
  showConnectionError(state.error, detail);
}

async function disconnect(message = '', detail = '', { profile, timedOut, manual, cancelled } = {}) {
  if (disconnecting) return;
  disconnecting = true;
  connectionRequest?.abort();
  connectionRequest = undefined;
  const pending = profile ? undefined : reconnect.stop();
  if (manual && connected) {
    $('disconnect').disabled = true;
    if (!await unlock.beforeDisconnect()) message = t('viewer.unlock.lockUnconfirmed');
  }
  resetDesktop(message, detail, cancelled);
  let retry = false;
  try {
    // A cancelled dial can still finish in Go. Close its bridge before
    // enabling manual connections, even if it has not attached to noVNC.
    const close = call('Disconnect');
    if (pending) await Promise.allSettled([pending, close]);
    const networkLost = await close;
    retry = profile && (networkLost || timedOut);
  } catch (err) {
    // Disconnect may return a remote SVNC failure that raced with Cancel.
    const error = errorMessage(err);
    if (!cancelled || !diagnose(connectionTransport, error)) showConnectionError(error);
  } finally {
    disconnecting = false;
    if (retry) {
      connecting = true;
      showConnectionError('');
      reconnect.schedule(profile);
    } else {
      connectionTransport = undefined;
      reconnect.stop();
    }
    syncControls();
    if (cancelled && foreground && !$('reconnect').hidden) $('reconnect').focus();
  }
}

function formatSize(bytes) {
  if (bytes < 1024) return bytes + ' B';
  if (bytes < 1024 ** 2) return (bytes / 1024).toFixed(1) + ' KB';
  if (bytes < 1024 ** 3) return (bytes / 1024 ** 2).toFixed(1) + ' MB';
  return (bytes / 1024 ** 3).toFixed(1) + ' GB';
}

function join(directory, name) {
  return (directory === '/' ? '' : directory) + '/' + name;
}

function updateFileLocation() {
  $('file-location').hidden = !fileService.ready;
  const noList = fileLocation?.permissions?.list === false;
  $('breadcrumbs').hidden = directory === '/' || noList;
  const { access, label, note, limit } = fileLocationInfo(fileLocation, !!pendingPaste);
  $('file-location').dataset.access = access;
  $('file-access-label').textContent = label;
  $('file-location').title = noList ? '' : note;
  $('file-location-path').textContent = fileLocationPath(fileLocation, directory) ||
    (pendingPaste ? directory : t('viewer.files.serverPath'));
  $('paste-limit').textContent = limit ? t('viewer.files.uploadLimit') + ' ' + limit : '';
  $('file-upload-limit').hidden = !limit;
  $('file-upload-size').textContent = limit;
  $('file-location-note').hidden = !noList;
  $('file-location-note').textContent = noList ? note : '';
}

function renderBreadcrumbs() {
  const crumbs = $('breadcrumbs');
  crumbs.replaceChildren();
  let prefix = '';
  const names = directory.split('/').filter(Boolean);
  for (const [index, name] of [fileLocation?.home ? t('viewer.files.home') : t('viewer.files.folderLabel'), ...names].entries()) {
    if (index > 0) {
      prefix += '/' + name;
      crumbs.append(' / ');
    }
    const target = prefix || '/';
    const crumb = document.createElement('button');
    crumb.type = 'button';
    crumb.textContent = name;
    crumb.title = target;
    if (index === names.length) crumb.setAttribute('aria-current', 'location');
    crumb.addEventListener('click', () => readDirectory(target));
    crumbs.append(crumb);
  }
  crumbs.scrollLeft = crumbs.scrollWidth;
}

// WebKit can activate a file checkbox on right-click when the native menu is suppressed.
filesPanel.addEventListener('auxclick', event => event.preventDefault());

const files = fileList($, {
  open: name => readDirectory(join(directory, name)),
  download, formatSize, changed: syncFileActions,
});

async function readDirectory(target, createdFolder) {
  if (!connected || !fileService.ready || fileLocation?.permissions?.list === false) return;
  const request = ++listRequest;
  const changedDirectory = directory !== target;
  if (changedDirectory) closeFolderForm();
  directory = target;
  updateFileLocation();
  renderBreadcrumbs();
  list.setAttribute('aria-busy', 'true');
  files.reset(() => t('viewer.files.reading'), changedDirectory);
  syncFileActions();
  try {
    const entries = await fileService.request('List', target);
    if (request === listRequest) files.show(entries, !pendingPaste && fileLocation?.permissions?.download !== false, createdFolder);
  } catch (err) {
    if (request === listRequest) files.reset(() => errorMessage(err), false);
  } finally {
    if (request === listRequest) list.removeAttribute('aria-busy');
  }
}

const transfers = fileTransfers($, fileService.request, formatSize, syncControls, target => {
  if (connected && directory === target) readDirectory(target);
});
window.mygo.on('transfer-progress', transfers.progress);
window.mygo.on('upload-conflict', event => transfers.conflict(event, serverName));

// Translate the current view in place. Reopening a panel or reading the
// directory again would lose edits, selections and in-flight transfers.
window.addEventListener('jumpvnc:localechange', () => {
  if (serverName) setDesktopTitle(serverName);
  if (currentStatus) status(currentStatus.key, currentStatus.values);
  if (diagnosisSource) {
    connectionDiagnosis = diagnose(connectionTransport, diagnosisSource.code, diagnosisSource.at);
    renderRows(diagnosisDetails.querySelector('dl'), connectionDiagnosis);
    $('connect-error').textContent = connectionDiagnosis.message;
    $('state-error').textContent = connectionDiagnosis.hint;
  }
  refreshEndpoint?.();
  showVideoTarget(lastVideoTarget);
  if (diagnostics.open) refreshDiagnostics?.();
  toolbar.refresh();
  monitors.relocalize();
  syncClipboardMode();
  if (fileService.available && !$('file-service').hidden) {
    showFileServiceMessage(fileService.state, fileService.ready);
  }
  updateFileLocation();
  if (directory !== '/') renderBreadcrumbs();
  files.relocalize();
  transfers.relocalize();
  syncFileActions();
  if (pendingPaste) $('paste-count').textContent = t('viewer.files.pasteCount', { count: $('paste-files').childElementCount });
  if (pendingDrop) showDropDestination(pendingDrop.target);
});

function download(names) {
  if (pendingPaste || !connected || !fileService.ready || !names.length || fileLocation?.permissions?.download === false) return;
  transfers.start('Download', [names.map(name => join(directory, name))], directory);
}

function previewPaste(id, selection) {
  pendingPaste = { id, token: selection.id };
  $('paste-count').textContent = t('viewer.files.pasteCount', { count: selection.names.length });
  const names = document.createDocumentFragment();
  for (const name of selection.names) {
    const item = document.createElement('li');
    item.textContent = name;
    names.append(item);
  }
  $('paste-files').replaceChildren(names);
  $('paste-preview').hidden = false;
  filesPanel.classList.add('pasting');
  showPanel('files');
  updateFileLocation();
  syncFileActions();
  $('paste-cancel').focus();
}

function closePaste() {
  pendingPaste = undefined;
  $('paste-preview').hidden = true;
  $('paste-files').replaceChildren();
  filesPanel.classList.remove('pasting');
  files.allowDownload(fileLocation?.permissions?.download !== false);
  updateFileLocation();
  syncFileActions();
}

function cancelPaste() {
  if (!pendingPaste) return;
  call('CancelClipboardFiles', pendingPaste.id, pendingPaste.token).catch(() => {});
  closePaste();
}

$('paste-cancel').addEventListener('click', () => {
  cancelPaste();
  display.focus();
});
$('paste-confirm').addEventListener('click', () => {
  if (!pendingPaste || !foreground || $('paste-confirm').disabled) return;
  const { id, token } = pendingPaste;
  closePaste();
  transfers.start('UploadClipboard', [id, token, directory], directory);
  display.focus();
});
// On the desktop, noVNC owns key events. When browsing remote folders, a
// local input (notably Search) must still handle its own text paste.
filesPanel.addEventListener('keydown', event => {
  if (event.isComposing || event.repeat || event.code !== 'KeyV' || event.altKey || event.shiftKey ||
      !(event.ctrlKey || (client?.commandAsControl && event.metaKey)) ||
      event.target.matches('input, textarea, [contenteditable]')) return;
  event.preventDefault();
  client?.beforePaste?.(true);
});

function showDropDestination(target) {
  $('drop-destination').textContent = t('viewer.files.dropDestination', {
    path: fileLocationPath(fileLocation, target) || target,
  });
}

bindFileDrop(filesPanel, () => {
  if (!filesPanel.hidden && !$('upload').disabled && !$('drop-dialog').open) return directory;
}, (paths, target) => {
  pendingDrop = { paths, target };
  showDropDestination(target);
  $('drop-files').replaceChildren(...paths.map((file) => {
    const item = document.createElement('li');
    item.textContent = file.split(/[\\/]/).filter(Boolean).pop() || file;
    return item;
  }));
  $('drop-dialog').returnValue = '';
  $('drop-dialog').showModal();
});

$('drop-dialog').addEventListener('close', () => {
  const drop = pendingDrop;
  pendingDrop = undefined;
  if (!drop || $('upload').disabled || $('drop-dialog').returnValue !== 'upload') return;
  transfers.start('UploadDrop', [drop.paths, drop.target], drop.target);
});

form.addEventListener('submit', event => {
  event.preventDefault();
  connect({ once: true });
});
$('clipboard-toggle').addEventListener('click', () => {
  clipboard?.sync().catch(clipboardError);
  $('clipboard-dialog').showModal();
});
$('clipboard-text').addEventListener('input', event => clipboard?.edit(event.target.value));
$('clipboard-send').addEventListener('click', () => {
  if (connected) clipboard?.send($('clipboard-text').value).catch(clipboardError);
});
$('clipboard-copy').addEventListener('click', async () => {
  if (!connected || !await clipboard?.receive($('clipboard-text').value, true).catch(clipboardError)) return;
  clearCopyFeedback();
  $('clipboard-copy').setAttribute('data-copied', '');
  copiedTimer = setTimeout(clearCopyFeedback, 2000);
});
window.addEventListener('focus', () => clipboard?.sync().catch(clipboardError));
$('clipboard-dialog').addEventListener('close', display.focus);
$('overlay-enabled').addEventListener('change', event => {
  const enabled = event.target.checked;
  $('connection-overlay').hidden = !connected || !enabled;
  try { localStorage.setItem('sshvnc.overlay', String(enabled)); } catch { /* Session preference still applies. */ }
});
for (const field of ['quality-profile', 'frame-rate']) $(field).addEventListener('change', () => selectQuality(true));
$('cursor-mode').addEventListener('change', event => {
  const mode = event.target.value;
  if (client) client.cursorMode = mode;
  writePreference('cursorMode', mode);
  toolbar.refresh();
});
window.addEventListener('storage', event => {
  if (event.key === 'sshvnc.autoClipboard') syncClipboardMode();
  if (event.key === 'sshvnc.cursorMode') {
    $('cursor-mode').value = cursorPreference();
    if (client) client.cursorMode = $('cursor-mode').value;
    toolbar.refresh();
  }
});
function toggleFilePanel() {
  if (!connected || !fileService.available) return;
  showPanel(activePanel === 'files' ? null : 'files');
  display.focus();
}
$('files-toggle').addEventListener('click', toggleFilePanel);
$('toolbar-sessions').addEventListener('click', () => {
  if (!foreground || !connected || disconnecting) return;
  // Keep keyboard input local while the native overview takes focus.
  $('fullscreen-toolbar-grip').focus({ preventScroll: true });
  window.mygo.call('Manager.OpenFullScreenOverview').catch(console.error);
});
window.mygo.on('desktop-tool', action => {
  if (!foreground || !connected || disconnecting) return;
  if (action === 'files' && diagnostics.open) diagnostics.close();
  toolbar.nativeAction(action, client);
});
$('send-secure-attention').addEventListener('click', () => {
  if (!connected || !client) return;
  client.sendCtrlAltDel();
  showPanel(null);
  display.focus();
});
$('files-close').addEventListener('click', () => showPanel(null));
window.mygo.on('desktop-fullscreen', active => {
  toolbar.setFullScreen(active);
  $('exit-fullscreen').hidden = !active;
  const toggle = $('toggle-fullscreen');
  toggle.classList.toggle('fullscreen', active);
  setI18nText(toggle.querySelector('span'), active ? 'viewer.toolbar.exitFull' : 'viewer.toolbar.enterFull');
});
for (const id of ['toggle-fullscreen', 'exit-fullscreen']) {
  $(id).addEventListener('click', () => {
    toolbar.close();
    window.mygo.call('Manager.ToggleFullScreen').catch(console.error);
  });
}
function showDiagnostics(x) {
  if (diagnostics.open) { diagnostics.close(); return; }
  if (x < 0 || !connected) return;
  unlock.close();
  toolbar.close();
  if (document.querySelector('dialog[open]')) return;
  diagnostics.style.setProperty('--monitor-x', x + 'px');
  refreshDiagnostics?.();
  diagnostics.showModal();
  diagnostics.querySelector('.diagnostic-content').scrollTop = 0;
}
window.mygo.on('tab-network-status', showDiagnostics);
$('show-diagnostics').addEventListener('click', () => showDiagnostics(innerWidth));
$('diagnostics-close').addEventListener('click', () => diagnostics.close());
for (const dialog of [diagnostics, $('unlock-dialog'), $('unlock-prompt'), $('unlock-timeout')]) {
  dialog.addEventListener('click', event => {
    if (event.target !== dialog || dialog.ariaBusy === 'true') return;
    const rect = dialog.getBoundingClientRect();
    if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) dialog.close();
  }, true);
  dialog.addEventListener('close', () => {
    if (!activePanel && !document.querySelector('dialog[open]')) display.focus();
  });
}
document.addEventListener('keydown', (event) => {
  if (!event.isComposing && event.key === 'Escape' && (display.panning || activePanel) && !document.querySelector('dialog[open]')) {
    event.preventDefault();
    event.stopPropagation();
    if (!uploadMenu.hidden) {
      showUploadMenu(null);
      uploadOptions.focus();
    } else if (!folderForm.hidden) {
      if (!folderRequest) closeFolderForm(true);
    } else if (files.clearSearch()) return;
    else if (display.panning) display.stopPan();
    else showPanel(null);
  }
}, true);
$('disconnect').addEventListener('click', () => {
  toolbar.close();
  confirmDisconnect.returnValue = 'cancel';
  confirmDisconnect.showModal();
});
confirmDisconnect.addEventListener('close', () => {
  if (confirmDisconnect.returnValue === 'disconnect' && connected) disconnect('', '', { manual: true });
  else display.focus();
});
$('cancel-reconnect').addEventListener('click', () => disconnect());
$('refresh').addEventListener('click', () => readDirectory(directory));

function showUploadMenu(item) {
  uploadMenu.hidden = !item;
  uploadOptions.setAttribute('aria-expanded', String(!!item));
  item?.focus();
}

uploadOptions.addEventListener('click', () => showUploadMenu(uploadMenu.hidden ? $('upload-files') : null));
$('upload-actions').addEventListener('keydown', event => {
  if (event.target === $('upload')) return;
  if (event.key === 'Tab' && !uploadMenu.hidden) {
    showUploadMenu(null);
    uploadOptions.focus();
    return;
  }
  const first = $('upload-files');
  const last = $('upload-folder');
  switch (event.key) {
    case 'Home': showUploadMenu(first); break;
    case 'End': showUploadMenu(last); break;
    case 'ArrowDown': showUploadMenu(event.target === first ? last : first); break;
    case 'ArrowUp': showUploadMenu(event.target === last ? first : last); break;
    default: return;
  }
  event.preventDefault();
});

function dismissUploadMenu(event) {
  if (!uploadMenu.hidden && !uploadMenu.contains(event.target) && !uploadOptions.contains(event.target)) showUploadMenu(null);
}
document.addEventListener('pointerdown', dismissUploadMenu, true);
document.addEventListener('focusin', dismissUploadMenu);

function pickUpload(method) {
  showUploadMenu(null);
  if (!$('upload').disabled) transfers.start(method, [directory], directory);
}

$('upload').addEventListener('click', () => pickUpload('UploadDialog'));
$('upload-files').addEventListener('click', () => $('upload').click());
$('upload-folder').addEventListener('click', () => pickUpload('UploadFolder'));
$('drop-target').addEventListener('click', () => $('upload').click());
$('reselect-upload').addEventListener('click', () => pickUpload(transfers.reselectMethod));
$('download').addEventListener('click', () => download(files.selected));

function syncFolderForm() {
  folderName.readOnly = $('folder-cancel').disabled = !!folderRequest;
  $('folder-create').disabled = !!folderRequest || $('mkdir').disabled || !folderName.value.trim();
}

function closeFolderForm(restoreFocus = false) {
  if (folderForm.hidden) return;
  folderRequest = undefined;
  folderForm.hidden = true;
  $('mkdir').setAttribute('aria-expanded', 'false');
  if (restoreFocus) $('mkdir').focus();
}

function clearFolderError() {
  $('folder-error').hidden = true;
  folderName.removeAttribute('aria-invalid');
  syncFolderForm();
}

$('mkdir').addEventListener('click', () => {
  if (folderForm.hidden) {
    folderForm.hidden = false;
    $('mkdir').setAttribute('aria-expanded', 'true');
    folderName.value = '';
    clearFolderError();
  }
  folderName.focus();
});
folderName.addEventListener('input', clearFolderError);
$('folder-cancel').addEventListener('click', () => closeFolderForm(true));
folderForm.addEventListener('submit', async event => {
  event.preventDefault();
  if (folderForm.hidden || $('folder-create').disabled) return;
  const name = folderName.value.trim();
  const target = directory;
  const desktop = client;
  const request = folderRequest = fileService.request('Mkdir', target, name);
  syncFolderForm();
  try {
    await request;
    if (folderRequest === request) {
      closeFolderForm(true);
      readDirectory(target, name);
    } else if (client === desktop && directory === target) readDirectory(target);
  } catch (err) {
    if (folderRequest !== request) return;
    folderRequest = undefined;
    syncFolderForm();
    $('folder-error').textContent = files.hasName(name) ? t('viewer.folder.exists') : errorMessage(err);
    $('folder-error').hidden = false;
    folderName.setAttribute('aria-invalid', 'true');
    folderName.focus();
  }
});

async function init() {
  showFilesOffline();
  resetPerformance();
  $('connection-endpoint').textContent = t('viewer.settings.notConnected');
  $('connection-status').textContent = t('viewer.status.notConnected');
  try {
    $('overlay-enabled').checked = localStorage.getItem('sshvnc.overlay') === 'true';
  } catch { /* Use video if preference storage is unavailable. */ }
  $('cursor-mode').value = cursorPreference();
  selectQuality();
  await connect({ reloadSaved: true });
}

function changeProtocol() {
  syncTransport(form);
  form.elements.storedPassword.checked = false;
  form.elements.storedSSHPassword.checked = false;
}
form.elements.protocol.addEventListener('change', changeProtocol);
form.elements.sshTunnel.addEventListener('change', changeProtocol);

$('reconnect').addEventListener('click', () => connect({ reloadSaved: true }));
$('close-tab').addEventListener('click', () => window.mygo.call('Manager.CloseCurrentTab').catch(console.error));
$('edit-connection').addEventListener('click', showConnectionForm);
$('connection-cancel').addEventListener('click', cancelConnectionForm);
$('connection-dialog').addEventListener('cancel', event => { event.preventDefault(); cancelConnectionForm(); });
async function saveSettings(andConnect) {
  if (savingConnection || !form.reportValidity()) return;
  const profile = profileFromForm(form);
  savingConnection = true;
  syncControls();
  try {
    await saveProfile(profile);
    if (andConnect) {
      // Saving reloads the sanitized profile. Carry unchecked passwords only into this attempt.
      if (!profile.storedPassword) form.elements.vncPassword.value = profile.vncPassword;
      if (!profile.storedSSHPassword) form.elements.sshPassword.value = profile.sshPassword;
    }
    editingSnapshot = undefined;
    $('connection-dialog').close();
    status('viewer.status.saved');
    showConnectionError('');
  } catch (err) {
    showConnectionError(errorMessage(err));
    return;
  } finally {
    savingConnection = false;
    syncControls();
  }
  if (andConnect) connect();
}
$('save-connection').addEventListener('click', () => saveSettings(false));
$('save-connect').addEventListener('click', () => saveSettings(true));

init();
