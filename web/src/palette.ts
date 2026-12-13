// Palette state for the web GUI: classic (the default warm paper/charcoal
// themes) and frosted (the Dark Frosted glassmorphism palette — #0F0F11
// ground, #8AB4F8 accent, translucent glass panels).
//
// Same rulings as theme.ts: the source of truth is config.yaml
// (web.palette, written by PUT /api/palette); the server stamps the
// choice onto the served document's <html> tag (data-palette) so the very
// first paint is right in EVERY browser; localStorage is the boot-time
// cache and the dev-server fallback. The palette is a second dimension
// from dark/light: it swaps the color variables and adds the glass
// treatment via [data-palette="frosted"] in styles.css.

import { savePalette } from './api';

export type Palette = 'classic' | 'frosted';

const STORAGE_KEY = 'a1-palette';

let current: Palette = 'classic';
const listeners = new Set<() => void>();

function storedPalette(): Palette | null {
  try {
    const v = localStorage.getItem(STORAGE_KEY);
    return v === 'frosted' || v === 'classic' ? v : null;
  } catch {
    return null; // storage unavailable (private mode) — classic
  }
}

function cachePalette(p: Palette) {
  try {
    localStorage.setItem(STORAGE_KEY, p);
  } catch {
    // Non-fatal: the toggle still works for this tab session.
  }
}

function applyToDOM(p: Palette) {
  const el = document.documentElement;
  if (p === 'frosted') {
    el.setAttribute('data-palette', 'frosted');
  } else {
    el.removeAttribute('data-palette');
  }
}

// persistPalette writes the choice to config.yaml (web.palette). The local
// apply already happened — the toggle must feel instant — so this is
// fire-and-forget with an honest failure channel: a CustomEvent the App
// routes to the toast stack.
function persistPalette(p: Palette): void {
  if (typeof window === 'undefined') return;
  savePalette(p).catch(e => {
    const msg = e instanceof Error ? e.message : String(e);
    window.dispatchEvent(new CustomEvent('a1:toast', {
      detail: { level: 'error', message: `Palette not saved to config.yaml — ${msg}` },
    }));
  });
}

export function getPalette(): Palette {
  return current;
}

export function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function setPalette(p: Palette): void {
  current = p;
  applyToDOM(p);
  cachePalette(p);
  listeners.forEach(fn => fn());
  persistPalette(p);
}

export function hasStoredChoice(): boolean {
  return storedPalette() !== null;
}

// initPalette resolves the starting palette. Called once before the first
// render. The boot snippet in index.html already applied (and cached) the
// decision pre-paint — server stamp wins, then the browser's cache; this
// syncs the module's copy of it.
export function initPalette(): Palette {
  current = storedPalette() ?? 'classic';
  applyToDOM(current);

  // Cross-tab sync: another tab's palette choice rewrites the cache; the
  // storage event carries it here so every open tab agrees without a
  // reload. The PUT made it the file's choice too.
  if (typeof window !== 'undefined') {
    window.addEventListener('storage', e => {
      if (e.key !== STORAGE_KEY) return;
      const next: Palette = e.newValue === 'frosted' ? 'frosted' : 'classic';
      if (next === current) return;
      current = next;
      applyToDOM(current);
      listeners.forEach(fn => fn());
    });
  }
  return current;
}