import { useEffect, useState } from 'preact/hooks';
import { Moon, Snowflake, Sun } from "lucide-preact";
import * as theme from '../theme';
import * as palette from '../palette';

// useTheme subscribes the component to the theme store so a toggle anywhere
// (sidebar, settings) re-renders every button that shows the current state.
// Plain subscribe/useState: preact/hooks has no useSyncExternalStore export.
export function useTheme(): theme.Theme {
  const [t, setT] = useState<theme.Theme>(() => theme.getTheme());
  useEffect(() => theme.subscribe(() => setT(theme.getTheme())), []);
  return t;
}

// ThemeToggleButton is the one-click icon toggle for the sidebar header:
// shows what you'd switch TO (moon in light, sun in dark).
export function ThemeToggleButton() {
  const t = useTheme();
  const dark = t === 'dark';
  return (
    <button
      type="button"
      class={`p-1 rounded-sm text-ink-muted hover:text-seal hover:bg-seal-light active:scale-90 transition-all duration-fast`}
      onClick={() => theme.toggleTheme()}
      title={dark ? 'Switch to light mode' : 'Switch to dark mode'}
      aria-label={dark ? 'Switch to light mode' : 'Switch to dark mode'}
    >
      {dark ? <Sun size={14} /> : <Moon size={14} />}
    </button>
  );
}

// ThemeSegmented is the explicit light/dark picker in Settings. "System"
// clears the stored choice so the OS preference drives again (armed live in
// theme.initTheme).
export function ThemeSegmented() {
  const t = useTheme();
  const stored = theme.hasStoredChoice();
  return (
    <div class="flex flex-wrap gap-1">
      <button
        type="button"
        onClick={() => theme.setTheme('light')}
        class={`px-2.5 py-1 rounded-sm text-xs transition-colors ${
          stored && t === 'light' ? 'bg-seal text-on-seal' : 'bg-paper-sunk text-ink-light hover:bg-seal-light hover:text-seal'
        }`}
      >
        Light (paper)
      </button>
      <button
        type="button"
        onClick={() => theme.setTheme('dark')}
        class={`px-2.5 py-1 rounded-sm text-xs transition-colors ${
          stored && t === 'dark' ? 'bg-seal text-on-seal' : 'bg-paper-sunk text-ink-light hover:bg-seal-light hover:text-seal'
        }`}
      >
        Dark (charcoal)
      </button>
      <button
        type="button"
        onClick={() => theme.clearTheme()}
        class={`px-2.5 py-1 rounded-sm text-xs transition-colors ${
          !stored ? 'bg-seal text-on-seal' : 'bg-paper-sunk text-ink-light hover:bg-seal-light hover:text-seal'
        }`}
      >
        System
      </button>
      <p class="text-xs text-ink-muted mt-1 w-full">
        System follows your OS preference until you pick light or dark. Your choice is saved to config.yaml (web.dark_mode) and reaches the config screen.
      </p>
    </div>
  );
}

// usePalette subscribes the component to the palette store so a toggle
// anywhere re-renders every button that shows the current state.
export function usePalette(): palette.Palette {
  const [p, setP] = useState<palette.Palette>(() => palette.getPalette());
  useEffect(() => palette.subscribe(() => setP(palette.getPalette())), []);
  return p;
}

// PaletteToggleButton is the sidebar's one-click frosted toggle: the
// snowflake shows what you'd switch TO when classic is active.
export function PaletteToggleButton() {
  const p = usePalette();
  const frosted = p === 'frosted';
  return (
    <button
      type="button"
      class={`p-1 rounded-sm text-ink-muted hover:text-seal hover:bg-seal-light active:scale-90 transition-all duration-fast`}
      onClick={() => palette.setPalette(frosted ? 'classic' : 'frosted')}
      title={frosted ? 'Switch to classic palette' : 'Switch to Dark Frosted palette'}
      aria-label={frosted ? 'Switch to classic palette' : 'Switch to Dark Frosted palette'}
    >
      <Snowflake size={14} class={frosted ? 'opacity-40' : ''} />
    </button>
  );
}

// PaletteSegmented is the explicit palette picker in Settings (the
// Appearance section), next to ThemeSegmented.
export function PaletteSegmented() {
  const p = usePalette();
  return (
    <div class="flex flex-wrap gap-1">
      <button
        type="button"
        onClick={() => palette.setPalette('classic')}
        class={`px-2.5 py-1 rounded-sm text-xs transition-colors ${
          p === 'classic' ? 'bg-seal text-on-seal' : 'bg-paper-sunk text-ink-light hover:bg-seal-light hover:text-seal'
        }`}
      >
        Classic (paper/charcoal)
      </button>
      <button
        type="button"
        onClick={() => palette.setPalette('frosted')}
        class={`px-2.5 py-1 rounded-sm text-xs transition-colors ${
          p === 'frosted' ? 'bg-seal text-on-seal' : 'bg-paper-sunk text-ink-light hover:bg-seal-light hover:text-seal'
        }`}
      >
        Frosted (glass)
      </button>
      <p class="text-xs text-ink-muted mt-1 w-full">
        Dark Frosted is a dark glassmorphism palette: translucent panels, rounded glass, and the accent blue doing the glowing. Saved to config.yaml (web.palette) and stamped onto every browser on load.
      </p>
    </div>
  );
}
