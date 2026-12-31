import zhCN from './locales/zh-CN.js';
import en from './locales/en.js';

export const catalogs = Object.freeze({ 'zh-CN': zhCN, en });
export const locales = Object.freeze([
  { id: 'zh-CN', label: '简体中文' },
  { id: 'en', label: 'English' },
]);

const STORAGE_KEY = 'sshvnc.locale';
const FALLBACK = 'zh-CN';
let current = FALLBACK;

export function normalizeLocale(value) {
  if (typeof value !== 'string') return '';
  const tag = value.trim().toLowerCase();
  if (!tag) return '';
  if (tag === 'zh' || tag.startsWith('zh-')) return 'zh-CN';
  if (tag === 'en' || tag.startsWith('en-')) return 'en';
  return '';
}

export function resolveLocale(preferred = []) {
  for (const value of preferred) {
    const locale = normalizeLocale(value);
    if (locale) return locale;
  }
  return FALLBACK;
}

function storedLocale() {
  try {
    return globalThis.localStorage?.getItem(STORAGE_KEY) || '';
  } catch {
    return '';
  }
}

export function detectLocale() {
  const languages = globalThis.navigator?.languages?.length
    ? globalThis.navigator.languages
    : [globalThis.navigator?.language];
  return resolveLocale([storedLocale(), ...languages]);
}

export function getLocale() {
  return current;
}

export function initializeI18n() {
  current = detectLocale();
  if (typeof document !== 'undefined') {
    document.documentElement.lang = current;
    applyTranslations(document);
    updateLanguageControls();
  }
  if (typeof window !== 'undefined') window.addEventListener('storage', syncLocale);
  return current;
}

// A running desktop has its own document. Never write a received change back.
export function syncLocale(event) {
  if (event && event.key !== STORAGE_KEY) return;
  const locale = normalizeLocale(event?.newValue) || detectLocale();
  if (locale !== current) setLocale(locale, { persist: false });
}

export function setI18nText(node, key) {
  if (key) node.dataset.i18n = key;
  else delete node.dataset.i18n;
  node.textContent = key ? t(key) : '';
}

export function setLocale(value, { persist = true } = {}) {
  const locale = normalizeLocale(value);
  if (!locale) return current;
  current = locale;
  if (typeof document !== 'undefined') {
    document.documentElement.lang = locale;
    applyTranslations(document);
    updateLanguageControls();
  }
  if (persist) {
    try {
      globalThis.localStorage?.setItem(STORAGE_KEY, locale);
    } catch {
      // Language preference is optional.
    }
  }
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent('jumpvnc:localechange', { detail: { locale } }));
  }
  return current;
}

export function interpolate(template, values = {}) {
  if (typeof template !== 'string') return String(template);
  return template
    .replace(/\{(\w+):([^|}]*)\|([^}]*)\}/g, (_, name, one, other) => {
      const branch = Number(values[name]) === 1 ? one : other;
      return branch.replaceAll('#', String(values[name]));
    })
    .replace(/\{(\w+)\}/g, (_, name) => values[name] == null ? '' : String(values[name]));
}

export function t(key, values = {}) {
  const template = catalogs[current]?.[key] ?? catalogs[FALLBACK]?.[key] ?? key;
  return interpolate(template, values);
}

export function applyTranslations(root = document) {
  for (const node of root.querySelectorAll('[data-i18n]')) {
    node.textContent = t(node.dataset.i18n);
  }
  for (const [attribute, dataset] of [
    ['placeholder', 'i18nPlaceholder'],
    ['title', 'i18nTitle'],
    ['aria-label', 'i18nAriaLabel'],
  ]) {
    const selector = '[data-' + dataset.replace(/[A-Z]/g, letter => '-' + letter.toLowerCase()) + ']';
    for (const node of root.querySelectorAll(selector)) {
      node.setAttribute(attribute, t(node.dataset[dataset]));
    }
  }
}

function updateLanguageControls() {
  for (const select of document.querySelectorAll('[data-language-select]')) select.value = current;
}
