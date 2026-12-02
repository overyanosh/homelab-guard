import { LogIn } from 'lucide-react';
import { useI18n } from '../i18n';
import { LanguageSwitcher } from './LanguageSwitcher';
import { ThemeSwitcher } from './ThemeSwitcher';

/**
 * Login gate shown only when the server reports OIDC enabled and the visitor is
 * not authenticated. The button starts the standard OIDC authorization-code
 * flow handled by the backend (/auth/login).
 */
export function LoginPage({ error }: { error?: string | null }) {
  const { t } = useI18n();
  return (
    <div className="min-h-screen bg-app text-ink flex items-center justify-center p-6">
      <div className="w-full max-w-sm rounded-2xl border border-line bg-panel p-8 shadow-2xl">
        <div className="mb-6 flex flex-col items-center gap-3">
          <img
            src="/logo-robot.png"
            alt="Homelab Guard"
            width={96}
            height={96}
            className="h-24 w-24 drop-shadow-[0_0_18px_rgba(249,115,22,0.35)]"
          />
          <span className="font-bold tracking-tight text-xl">
            HOMELAB<span className="text-orange-500"> GUARD</span>
          </span>
        </div>

        <h1 className="text-center text-lg font-semibold mb-1">
          {t('Connexion requise', 'Sign-in required')}
        </h1>
        <p className="text-center text-sm text-muted mb-6">
          {t(
            "Authentifiez-vous avec votre fournisseur d'identité pour accéder à la console.",
            'Sign in with your identity provider to access the console.'
          )}
        </p>

        {error && (
          <div className="mb-5 rounded-lg border border-red-500/30 bg-red-950/25 p-3 text-xs text-red-300">
            {error}
          </div>
        )}

        <a
          href="/auth/login"
          className="flex w-full items-center justify-center gap-2 rounded-lg bg-orange-600 hover:bg-orange-500 px-4 py-2.5 text-sm font-medium text-white transition-colors"
        >
          <LogIn className="w-4 h-4" /> {t('Se connecter avec OIDC', 'Sign in with OIDC')}
        </a>

        <p className="mt-6 text-center text-[11px] text-faint">
          {t(
            'Accès restreint — la session est signée et expire automatiquement.',
            'Restricted access — the session is signed and expires automatically.'
          )}
        </p>

        <div className="mt-5 flex flex-wrap items-center justify-center gap-2">
          <ThemeSwitcher />
          <LanguageSwitcher />
        </div>

        <div className="mt-4 flex items-center justify-center gap-2 text-[11px] text-faint">
          <a href="/privacy" className="hover:text-ink-soft">
            {t('Confidentialité', 'Privacy')}
          </a>
          <span>·</span>
          <a href="/terms" className="hover:text-ink-soft">
            {t('Conditions', 'Terms')}
          </a>
        </div>
      </div>
    </div>
  );
}
