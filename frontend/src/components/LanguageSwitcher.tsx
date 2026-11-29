import { Globe } from 'lucide-react';
import { useI18n } from '../i18n';
import type { Lang } from '../i18n';

const LANGUAGES: { id: Lang; label: string; title: string }[] = [
  { id: 'fr', label: 'FR', title: 'Français' },
  { id: 'en', label: 'EN', title: 'English' },
];

/** Compact FR/EN switcher used in the sidebar and on the login page. */
export function LanguageSwitcher({ className = '' }: { className?: string }) {
  const { lang, setLang } = useI18n();
  return (
    <div
      className={`inline-flex items-center gap-1 rounded-lg border border-[#2E2A27] bg-[#121110] p-1 ${className}`}
      role="group"
      aria-label="Language"
    >
      <Globe className="mx-1 h-3.5 w-3.5 text-stone-500" aria-hidden="true" />
      {LANGUAGES.map((l) => (
        <button
          key={l.id}
          type="button"
          onClick={() => setLang(l.id)}
          title={l.title}
          aria-pressed={lang === l.id}
          className={`rounded px-2 py-0.5 text-[10px] font-semibold tracking-wide transition-colors ${
            lang === l.id
              ? 'bg-orange-500/20 text-orange-400'
              : 'text-stone-500 hover:text-stone-200'
          }`}
        >
          {l.label}
        </button>
      ))}
    </div>
  );
}
