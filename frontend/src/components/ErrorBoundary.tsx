import { Component } from 'react';
import type { ErrorInfo, ReactNode } from 'react';
import { useI18n } from '../i18n';

interface Props {
  children: ReactNode;
}

interface State {
  error: Error | null;
}

function ErrorFallback({ message, onRetry }: { message: string; onRetry: () => void }) {
  const { t } = useI18n();
  return (
    <div className="min-h-screen bg-app text-ink flex items-center justify-center p-6">
      <div className="w-full max-w-2xl rounded-xl border border-red-500/30 bg-panel p-6">
        <h1 className="text-lg font-semibold text-red-300 mb-2">
          {t("Erreur d'affichage de l'interface", 'UI rendering error')}
        </h1>
        <p className="text-sm text-muted mb-4">
          {t(
            'Un composant a levé une exception. Les données du serveur ne sont pas affectées.',
            'A component threw an exception. Server data is not affected.'
          )}
        </p>
        <pre className="rounded-lg bg-app p-3 font-mono text-xs text-red-300 whitespace-pre-wrap break-all max-h-48 overflow-auto">
          {message}
        </pre>
        <div className="mt-4 flex items-center gap-3">
          <button
            onClick={onRetry}
            className="px-3 py-1.5 rounded-md bg-control hover:bg-control-hover text-sm transition-colors"
          >
            {t('Réessayer', 'Try again')}
          </button>
          <button
            onClick={() => window.location.reload()}
            className="px-3 py-1.5 rounded-md bg-orange-600 hover:bg-orange-500 text-white text-sm font-medium transition-colors"
          >
            {t('Recharger la page', 'Reload page')}
          </button>
        </div>
      </div>
    </div>
  );
}

/**
 * Catches render errors so a single faulty panel never blanks the whole UI.
 */
export class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Render error:', error, info.componentStack);
  }

  render() {
    if (this.state.error) {
      return (
        <ErrorFallback
          message={this.state.error.message}
          onRetry={() => this.setState({ error: null })}
        />
      );
    }
    return this.props.children;
  }
}
