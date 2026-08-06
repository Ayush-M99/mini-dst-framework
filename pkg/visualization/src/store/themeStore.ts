import { create } from 'zustand';

export type Theme = 'light' | 'dark';

const STORAGE_KEY = 'mini-dst-theme';

// Read order: explicit stored choice, then the OS preference, then light.
// An explicit choice always wins — once the operator has picked, the OS
// flipping at sunset must not override them.
function initialTheme(): Theme {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    if (stored === 'light' || stored === 'dark') return stored;
  } catch {
    // localStorage can throw in private mode; fall through to the OS hint.
  }
  if (typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches) {
    return 'dark';
  }
  return 'light';
}

// The stylesheet keys off :root[data-theme='dark']; light is the bare :root
// default, so the attribute is removed rather than set to 'light'.
function apply(theme: Theme) {
  const root = document.documentElement;
  if (theme === 'dark') root.setAttribute('data-theme', 'dark');
  else root.removeAttribute('data-theme');
}

interface ThemeState {
  theme: Theme;
  setTheme: (theme: Theme) => void;
  toggle: () => void;
}

export const useThemeStore = create<ThemeState>((set, get) => ({
  theme: initialTheme(),
  setTheme: (theme) => {
    apply(theme);
    try {
      localStorage.setItem(STORAGE_KEY, theme);
    } catch {
      // Not persisting is survivable; not applying is not.
    }
    set({ theme });
  },
  toggle: () => get().setTheme(get().theme === 'dark' ? 'light' : 'dark')
}));

// Apply once at module load, before React paints, so there is no flash of the
// wrong theme on a dark-preference machine.
apply(useThemeStore.getState().theme);
