import { Fragment, useCallback, useEffect, useMemo, useState } from 'react';
import { AlertCircle, History, RefreshCw, Search } from 'lucide-react';
import { useI18n } from '../i18n';

interface EventItem {
  id: number;
  created_at: string;
  node?: string;
  kind: string;
  container?: string;
  image?: string;
  image_to?: string;
  status?: string;
  actor?: string;
  source?: string;
  message?: string;
  request_id?: string;
  details?: string;
}

const inputCls =
  'rounded-lg border border-line bg-app px-3 py-2 text-sm text-ink placeholder-faint focus:border-orange-500 focus:outline-none';
const ghostBtn =
  'inline-flex items-center gap-2 px-3 py-2 rounded-lg bg-control hover:bg-control-hover text-sm transition-colors disabled:opacity-50';

const KIND_LABELS: Record<string, { fr: string; en: string }> = {
  'container.create': { fr: 'Création', en: 'Created' },
  'container.start': { fr: 'Démarrage', en: 'Started' },
  'container.stop': { fr: 'Arrêt', en: 'Stopped' },
  'container.die': { fr: 'Arrêt du processus', en: 'Process exited' },
  'container.destroy': { fr: 'Suppression', en: 'Removed' },
  'container.pause': { fr: 'Pause', en: 'Paused' },
  'container.unpause': { fr: 'Reprise', en: 'Resumed' },
  'container.oom': { fr: 'Mémoire épuisée', en: 'Out of memory' },
  'container.update': { fr: 'Mise à jour', en: 'Updated' },
  'container.rollback': { fr: 'Retour arrière', en: 'Rollback' },
  'container.health': { fr: 'Santé', en: 'Health' },
  'container.rename': { fr: 'Renommage', en: 'Renamed' },
  'api.mutation': { fr: 'Action API', en: 'API action' },
  'compose.apply': { fr: 'Compose appliqué', en: 'Compose applied' },
  'stack.deploy': { fr: 'Déploiement de stack', en: 'Stack deploy' },
};

const KIND_STYLES: Record<string, string> = {
  'container.create': 'bg-sky-500/10 text-sky-300',
  'container.start': 'bg-emerald-500/10 text-emerald-300',
  'container.stop': 'bg-amber-500/10 text-amber-300',
  'container.die': 'bg-red-500/10 text-red-300',
  'container.destroy': 'bg-red-500/10 text-red-300',
  'container.oom': 'bg-red-500/10 text-red-300',
  'container.update': 'bg-orange-500/10 text-orange-300',
  'container.rollback': 'bg-amber-500/10 text-amber-300',
  'container.health': 'bg-violet-500/10 text-violet-300',
  'api.mutation': 'bg-control text-ink-soft',
  'compose.apply': 'bg-cyan-500/10 text-cyan-300',
  'stack.deploy': 'bg-indigo-500/10 text-indigo-300',
};

const STATUS_STYLES: Record<string, string> = {
  healthy: 'bg-emerald-500/10 text-emerald-300',
  updated: 'bg-emerald-500/10 text-emerald-300',
  promoted: 'bg-emerald-500/10 text-emerald-300',
  unhealthy: 'bg-red-500/10 text-red-300',
  failed: 'bg-red-500/10 text-red-300',
  error: 'bg-red-500/10 text-red-300',
  'rolled-back': 'bg-amber-500/10 text-amber-300',
  'rollback-failed': 'bg-red-500/10 text-red-300',
  oom: 'bg-red-500/10 text-red-300',
};

const PAGE_SIZE = 100;

function kindLabel(kind: string, t: (fr: string, en: string) => string) {
  const mapped = KIND_LABELS[kind];
  return mapped ? t(mapped.fr, mapped.en) : kind;
}

export function EventsPanel() {
  const { t, lang } = useI18n();
  const [events, setEvents] = useState<EventItem[]>([]);
  const [nodes, setNodes] = useState<string[]>([]);
  const [node, setNode] = useState('');
  const [kind, setKind] = useState('');
  const [query, setQuery] = useState('');
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState('');
  const [hasMore, setHasMore] = useState(false);
  const [retentionDays, setRetentionDays] = useState<number | null>(null);
  const [expandedId, setExpandedId] = useState<number | null>(null);

  const fetchEvents = useCallback(
    async (mode: 'reset' | 'more', beforeId?: number) => {
      if (mode === 'reset') setLoading(true);
      else setLoadingMore(true);
      setError('');
      try {
        const params = new URLSearchParams();
        if (node) params.set('node', node);
        if (kind) params.set('kind', kind);
        if (beforeId) params.set('before', String(beforeId));
        params.set('limit', String(PAGE_SIZE));
        const res = await fetch(`/api/events?${params.toString()}`, { cache: 'no-store' });
        if (!res.ok) {
          throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
        }
        const data = (await res.json()) as { events?: EventItem[]; retention_days?: number };
        const batch = data.events ?? [];
        setRetentionDays(data.retention_days ?? null);
        setHasMore(batch.length === PAGE_SIZE);
        setEvents((current) => (mode === 'reset' ? batch : [...current, ...batch]));
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setLoading(false);
        setLoadingMore(false);
      }
    },
    [node, kind]
  );

  useEffect(() => {
    void fetchEvents('reset');
  }, [fetchEvents]);

  useEffect(() => {
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') void fetchEvents('reset');
    }, 30000);
    return () => window.clearInterval(id);
  }, [fetchEvents]);

  useEffect(() => {
    void (async () => {
      try {
        const res = await fetch('/api/nodes', { cache: 'no-store' });
        if (!res.ok) return;
        const list = (await res.json()) as Array<{ name?: string }>;
        setNodes(Array.from(new Set(list.map((item) => item.name).filter(Boolean) as string[])).sort());
      } catch {
        /* filters stay empty */
      }
    })();
  }, []);

  const availableKinds = useMemo(() => {
    const set = new Set<string>(Object.keys(KIND_LABELS));
    for (const event of events) set.add(event.kind);
    return Array.from(set).sort();
  }, [events]);

  const displayed = useMemo(() => {
    const needle = query.trim().toLowerCase();
    if (!needle) return events;
    return events.filter((event) =>
      [event.container, event.image, event.image_to, event.message, event.actor, event.kind, event.node]
        .filter(Boolean)
        .some((value) => String(value).toLowerCase().includes(needle))
    );
  }, [events, query]);

  const loadMore = () => {
    const last = events[events.length - 1];
    if (!last) return;
    void fetchEvents('more', last.id);
  };

  const formatDate = (value: string) => {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleString(lang === 'fr' ? 'fr-FR' : 'en-GB', {
      dateStyle: 'short',
      timeStyle: 'medium',
    });
  };

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold flex items-center gap-2">
          <History className="w-5 h-5 text-orange-500" />
          {t('Historique', 'History')}
        </h1>
        <p className="mt-1 text-xs text-faint max-w-3xl">
          {t(
            "Journal des événements de l’infrastructure : cycle de vie des conteneurs (hôte Guard et agents), actions API, mises à jour et déploiements Compose.",
            'Infrastructure event journal: container lifecycle (Guard host and agents), API actions, container updates and Compose deployments.'
          )}
        </p>
      </div>

      <div className="rounded-xl border border-line bg-panel/40 p-4 space-y-3">
        <div className="flex flex-wrap items-end gap-3">
          <label className="flex flex-col gap-1">
            <span className="text-xs text-muted">{t('Nœud', 'Node')}</span>
            <select className={inputCls} value={node} onChange={(event) => setNode(event.target.value)}>
              <option value="">{t('Tous', 'All')}</option>
              {nodes.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <label className="flex flex-col gap-1">
            <span className="text-xs text-muted">{t('Type', 'Kind')}</span>
            <select className={inputCls} value={kind} onChange={(event) => setKind(event.target.value)}>
              <option value="">{t('Tous', 'All')}</option>
              {availableKinds.map((value) => (
                <option key={value} value={value}>
                  {kindLabel(value, t)}
                </option>
              ))}
            </select>
          </label>
          <label className="flex flex-col gap-1 flex-1 min-w-[220px]">
            <span className="text-xs text-muted">{t('Rechercher', 'Search')}</span>
            <span className="relative">
              <Search className="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-faint" />
              <input
                className={`${inputCls} w-full pl-9`}
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder={t('Conteneur, image, acteur, message…', 'Container, image, actor, message…')}
              />
            </span>
          </label>
          <button
            type="button"
            className={ghostBtn}
            onClick={() => void fetchEvents('reset')}
            disabled={loading}
          >
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
            {t('Actualiser', 'Refresh')}
          </button>
        </div>
        <p className="text-[11px] text-faint">
          {retentionDays && retentionDays > 0
            ? t(`Conservation : ${retentionDays} jours.`, `Retention: ${retentionDays} days.`)
            : t('Conservation illimitée.', 'Unlimited retention.')}
        </p>
      </div>

      {error && (
        <div className="rounded-xl border border-red-500/30 bg-red-500/10 p-4 text-sm text-red-300 flex items-start gap-2">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
          <span>{error}</span>
        </div>
      )}

      <div className="rounded-xl border border-line overflow-hidden bg-panel/20">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="bg-control/60 text-xs uppercase tracking-wide text-faint">
              <tr>
                <th className="text-left px-4 py-3">{t('Date', 'Date')}</th>
                <th className="text-left px-4 py-3">{t('Nœud', 'Node')}</th>
                <th className="text-left px-4 py-3">{t('Type', 'Kind')}</th>
                <th className="text-left px-4 py-3">{t('Conteneur', 'Container')}</th>
                <th className="text-left px-4 py-3">{t('Image', 'Image')}</th>
                <th className="text-left px-4 py-3">{t('Statut', 'Status')}</th>
                <th className="text-left px-4 py-3">{t('Acteur', 'Actor')}</th>
                <th className="text-left px-4 py-3">{t('Détail', 'Detail')}</th>
              </tr>
            </thead>
            <tbody>
              {displayed.map((event) => (
                <Fragment key={event.id}>
                <tr className="border-t border-line/60 hover:bg-control/30">
                  <td className="px-4 py-2.5 whitespace-nowrap text-muted">{formatDate(event.created_at)}</td>
                  <td className="px-4 py-2.5 whitespace-nowrap">{event.node || '—'}</td>
                  <td className="px-4 py-2.5 whitespace-nowrap">
                    <span
                      className={`inline-flex px-2 py-0.5 rounded-md text-[11px] font-medium ${
                        KIND_STYLES[event.kind] ?? 'bg-control text-ink-soft'
                      }`}
                    >
                      {kindLabel(event.kind, t)}
                    </span>
                  </td>
                  <td className="px-4 py-2.5 font-medium">{event.container || '—'}</td>
                  <td className="px-4 py-2.5 text-muted">
                    {event.image || '—'}
                    {event.image_to && <span className="text-emerald-300"> → {event.image_to}</span>}
                  </td>
                  <td className="px-4 py-2.5 whitespace-nowrap">
                    {event.status ? (
                      <span
                        className={`inline-flex px-2 py-0.5 rounded-md text-[11px] ${
                          STATUS_STYLES[event.status] ?? 'bg-control text-ink-soft'
                        }`}
                      >
                        {event.status}
                      </span>
                    ) : (
                      '—'
                    )}
                  </td>
                  <td className="px-4 py-2.5 text-muted max-w-[180px] truncate" title={event.actor}>
                    {event.actor || '—'}
                  </td>
                  <td className="px-4 py-2.5 text-muted max-w-[320px] truncate" title={event.message}>
                    {event.message || '—'}
                    {event.request_id && (
                      <span className="ml-2 text-[10px] text-faint">#{event.request_id}</span>
                    )}
                    {event.details && (
                      <button
                        type="button"
                        onClick={() => setExpandedId(expandedId === event.id ? null : event.id)}
                        className="ml-2 text-[11px] text-orange-400 hover:underline"
                      >
                        {expandedId === event.id ? t('Masquer', 'Hide') : t('Détails', 'Details')}
                      </button>
                    )}
                  </td>
                </tr>
                {expandedId === event.id && event.details && (
                  <tr className="border-t border-line/40 bg-app/40">
                    <td colSpan={8} className="px-4 py-3">
                      <pre className="max-h-80 overflow-auto whitespace-pre-wrap break-words text-[11px] text-muted">
                        {event.details}
                      </pre>
                    </td>
                  </tr>
                )}
                </Fragment>
              ))}
              {!loading && displayed.length === 0 && (
                <tr>
                  <td colSpan={8} className="px-4 py-10 text-center text-faint">
                    {t('Aucun événement pour ces filtres.', 'No events for these filters.')}
                  </td>
                </tr>
              )}
              {loading && (
                <tr>
                  <td colSpan={8} className="px-4 py-10 text-center text-faint">
                    {t('Chargement…', 'Loading…')}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        {hasMore && (
          <div className="border-t border-line p-3 text-center">
            <button type="button" className={ghostBtn} onClick={loadMore} disabled={loadingMore}>
              {loadingMore ? t('Chargement…', 'Loading…') : t('Charger plus', 'Load more')}
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
