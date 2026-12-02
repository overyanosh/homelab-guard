import { useEffect, useState } from 'react';
import { Monitor, Moon, Sun } from 'lucide-react';
import { useI18n } from '../i18n';

export type ThemeMode = 'day' | 'night' | 'system';

const STORAGE_KEY = 'hg.theme';

const MODES = [
  { id: 'day', icon: Sun, fr: 'Jour', en: 'Day' },
  { id: 'night', icon: Moon, fr: 'Nuit', en: 'Night' },
  { id: 'system', icon: Monitor, fr: 'Système', en: 'System' },
] as const;

function readMode(): ThemeMode {
  try {
    const value = localStorage.getItem(STORAGE_KEY);
    if (value === 'day' || value === 'night' || value === 'system') return value;
  } catch {
    /* localStorage unavailable */
  }
  return 'night';
}

function resolveTheme(mode: ThemeMode): 'dark' | 'light' {
  if (mode === 'system') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }
  return mode === 'day' ? 'light' : 'dark';
}

function applyTheme(mode: ThemeMode) {
  document.documentElement.dataset.theme = resolveTheme(mode);
}

/**
 * Compact day / night / system selector. The choice is stored in localStorage
 * and applied by the inline script in index.html before the first paint, so a
 * reload never flashes the wrong theme.
 */
export function ThemeSwitcher({ className = '' }: { className?: string }) {
  const { t } = useI18n();
  const [mode, setMode] = useState<ThemeMode>(readMode);

  useEffect(() => {
    applyTheme(mode);
    try {
      localStorage.setItem(STORAGE_KEY, mode);
    } catch {
      /* localStorage unavailable */
    }
    if (mode !== 'system') return;
    const media = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = () => applyTheme('system');
    media.addEventListener?.('change', onChange);
    return () => media.removeEventListener?.('change', onChange);
  }, [mode]);

  return (
    <div
      className={`inline-flex items-center gap-1 rounded-lg border border-line bg-app p-1 ${className}`}
      role="group"
      aria-label={t('Thème', 'Theme')}
    >
      {MODES.map(({ id, icon: Icon, fr, en }) => {
        const label = t(fr, en);
        const active = mode === id;
        return (
          <button
            key={id}
            type="button"
            onClick={() => setMode(id)}
            title={label}
            aria-label={label}
            aria-pressed={active}
            className={`rounded p-1 transition-colors ${
              active ? 'bg-orange-500/20 text-orange-400' : 'text-faint hover:text-ink'
            }`}
          >
            <Icon className="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        );
      })}
    </div>
  );
}
