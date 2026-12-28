import { useEffect, useMemo, useState } from 'react';
import { AlertCircle, Boxes, ExternalLink, RefreshCw, Search } from 'lucide-react';
import { useI18n } from '../i18n';

interface CatalogService {
  id: string;
  node: string;
  name: string;
  stack?: string;
  group?: string;
  image: string;
  state: string;
  status?: string;
  runtime?: string;
  networks?: string[];
  ports?: string[];
  urls?: string[];
  critical: boolean;
  stateful: boolean;
  managed: boolean;
}

interface CatalogLink {
  source: string;
  target: string;
  kind: string;
  label?: string;
}

interface CatalogResponse {
  generated_at: string;
  services: CatalogService[];
  links: CatalogLink[];
  warnings?: string[];
}

const inputCls =
  'rounded-lg border border-line bg-app px-3 py-2 text-sm text-ink placeholder-faint focus:border-orange-500 focus:outline-none';
const ghostBtn =
  'inline-flex items-center gap-2 px-3 py-2 rounded-lg bg-control hover:bg-control-hover text-sm transition-colors disabled:opacity-50';

const LINK_LABELS: Record<string, { fr: string; en: string }> = {
  stack: { fr: 'Stack', en: 'Stack' },
  network: { fr: 'Réseau', en: 'Network' },
  proxy: { fr: 'Proxy NPM', en: 'NPM proxy' },
};

function shortName(id: string) {
  const idx = id.indexOf('/');
  return idx >= 0 ? id.slice(idx + 1) : id;
}

function stateStyle(state: string) {
  switch (state) {
    case 'running':
      return 'bg-emerald-500/10 text-emerald-300';
    case 'exited':
    case 'dead':
      return 'bg-red-500/10 text-red-300';
    case 'paused':
    case 'restarting':
      return 'bg-amber-500/10 text-amber-300';
    default:
      return 'bg-control text-ink-soft';
  }
}

export function CatalogPanel() {
  const { t } = useI18n();
  const [data, setData] = useState<CatalogResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [node, setNode] = useState('');

  const load = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await fetch('/api/catalog', { cache: 'no-store' });
      if (!res.ok) {
        throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
      }
      setData((await res.json()) as CatalogResponse);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') void load();
    }, 60000);
    return () => window.clearInterval(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const nodes = useMemo(
    () => Array.from(new Set((data?.services ?? []).map((service) => service.node))).sort(),
    [data]
  );

  const services = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return (data?.services ?? []).filter((service) => {
      if (node && service.node !== node) return false;
      if (!needle) return true;
      return [service.name, service.image, service.stack, service.group, ...(service.urls ?? [])]
        .filter(Boolean)
        .some((value) => String(value).toLowerCase().includes(needle));
    });
  }, [data, node, query]);

  const links = useMemo(() => {
    const visible = new Set(services.map((service) => service.id));
    return (data?.links ?? []).filter((link) => visible.has(link.source) && visible.has(link.target));
  }, [data, services]);

  const counts = useMemo(() => {
    const servicesList = data?.services ?? [];
    return {
      total: servicesList.length,
      running: servicesList.filter((service) => service.state === 'running').length,
      nodes: new Set(servicesList.map((service) => service.node)).size,
      stacks: new Set(servicesList.map((service) => service.stack).filter(Boolean)).size,
      links: (data?.links ?? []).length,
    };
  }, [data]);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold flex items-center gap-2">
            <Boxes className="w-5 h-5 text-orange-500" />
            {t('Catalogue', 'Catalog')}
          </h1>
          <p className="mt-1 text-xs text-faint max-w-3xl">
            {t(
              "Vue unifiée des services de tous les nœuds : conteneurs, stacks, groupes, réseaux, ports et URLs publiées via NPM. Les dépendances sont déduites des stacks, des réseaux Docker et des upstreams NPM.",
              'Unified view of services across nodes: containers, stacks, groups, networks, ports and NPM-published URLs. Dependencies are inferred from stacks, Docker networks and NPM upstreams.'
            )}
          </p>
        </div>
        <button type="button" className={ghostBtn} onClick={() => void load()} disabled={loading}>
          <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
          {t('Actualiser', 'Refresh')}
        </button>
      </div>

      <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
        {[
          { label: t('Services', 'Services'), value: counts.total },
          { label: t('En marche', 'Running'), value: counts.running },
          { label: t('Nœuds', 'Nodes'), value: counts.nodes },
          { label: t('Stacks', 'Stacks'), value: counts.stacks },
          { label: t('Dépendances', 'Dependencies'), value: counts.links },
        ].map((item) => (
          <div key={item.label} className="rounded-xl border border-line bg-panel/40 p-3">
            <div className="text-[11px] uppercase tracking-wide text-faint">{item.label}</div>
            <div className="mt-1 text-xl font-semibold">{item.value}</div>
          </div>
        ))}
      </div>

      {data?.warnings && data.warnings.length > 0 && (
        <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-xs text-amber-200">
          <div className="font-medium mb-1">{t('Avertissements', 'Warnings')}</div>
          <ul className="list-disc pl-5 space-y-0.5">
            {data.warnings.map((warning) => (
              <li key={warning}>{warning}</li>
            ))}
          </ul>
        </div>
      )}

      {error && (
        <div className="rounded-xl border border-red-500/30 bg-red-500/10 p-4 text-sm text-red-300 flex items-start gap-2">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
          <span>{error}</span>
        </div>
      )}

      <div className="rounded-xl border border-line bg-panel/40 p-4 flex flex-wrap items-end gap-3">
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
        <label className="flex flex-col gap-1 flex-1 min-w-[240px]">
          <span className="text-xs text-muted">{t('Rechercher', 'Search')}</span>
          <span className="relative">
            <Search className="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-faint" />
            <input
              className={`${inputCls} w-full pl-9`}
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder={t('Service, image, stack, URL…', 'Service, image, stack, URL…')}
            />
          </span>
        </label>
      </div>

      <div className="rounded-xl border border-line overflow-hidden bg-panel/20">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="bg-control/60 text-xs uppercase tracking-wide text-faint">
              <tr>
                <th className="text-left px-4 py-3">{t('Service', 'Service')}</th>
                <th className="text-left px-4 py-3">{t('Nœud', 'Node')}</th>
                <th className="text-left px-4 py-3">{t('Stack / groupe', 'Stack / group')}</th>
                <th className="text-left px-4 py-3">{t('Image', 'Image')}</th>
                <th className="text-left px-4 py-3">{t('État', 'State')}</th>
                <th className="text-left px-4 py-3">{t('URLs', 'URLs')}</th>
                <th className="text-left px-4 py-3">{t('Réseaux / ports', 'Networks / ports')}</th>
              </tr>
            </thead>
            <tbody>
              {services.map((service) => (
                <tr key={service.id} className="border-t border-line/60 hover:bg-control/30">
                  <td className="px-4 py-2.5">
                    <div className="flex items-center gap-2 font-medium">
                      {service.name}
                      {service.critical && (
                        <span className="px-1.5 py-0.5 rounded bg-red-500/10 text-red-300 text-[10px]">
                          {t('critique', 'critical')}
                        </span>
                      )}
                      {service.stateful && (
                        <span className="px-1.5 py-0.5 rounded bg-amber-500/10 text-amber-300 text-[10px]">
                          {t('avec état', 'stateful')}
                        </span>
                      )}
                    </div>
                    <div className="text-[11px] text-faint">{service.id}</div>
                  </td>
                  <td className="px-4 py-2.5 whitespace-nowrap">{service.node}</td>
                  <td className="px-4 py-2.5 text-muted">
                    {service.stack || '—'}
                    {service.group && service.group !== 'default' && (
                      <span className="ml-2 text-[10px] text-faint">{service.group}</span>
                    )}
                  </td>
                  <td className="px-4 py-2.5 text-muted max-w-[240px] truncate" title={service.image}>
                    {service.image || '—'}
                  </td>
                  <td className="px-4 py-2.5 whitespace-nowrap">
                    <span className={`inline-flex px-2 py-0.5 rounded-md text-[11px] ${stateStyle(service.state)}`}>
                      {service.state || 'unknown'}
                    </span>
                  </td>
                  <td className="px-4 py-2.5">
                    {(service.urls ?? []).map((url) => (
                      <a
                        key={url}
                        href={url}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1 mr-2 text-orange-400 hover:underline"
                      >
                        {url.replace(/^https?:\/\//, '')}
                        <ExternalLink className="w-3 h-3" />
                      </a>
                    ))}
                    {(!service.urls || service.urls.length === 0) && '—'}
                  </td>
                  <td className="px-4 py-2.5 text-muted text-xs max-w-[260px]">
                    <div className="truncate" title={(service.networks ?? []).join(', ')}>
                      {(service.networks ?? []).join(', ') || '—'}
                    </div>
                    <div className="truncate text-faint" title={(service.ports ?? []).join(', ')}>
                      {(service.ports ?? []).join(', ')}
                    </div>
                  </td>
                </tr>
              ))}
              {!loading && services.length === 0 && (
                <tr>
                  <td colSpan={7} className="px-4 py-10 text-center text-faint">
                    {t('Aucun service pour ces filtres.', 'No service for these filters.')}
                  </td>
                </tr>
              )}
              {loading && (
                <tr>
                  <td colSpan={7} className="px-4 py-10 text-center text-faint">
                    {t('Chargement…', 'Loading…')}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>

      <div>
        <h2 className="text-sm font-semibold mb-2">{t('Dépendances', 'Dependencies')}</h2>
        <div className="rounded-xl border border-line overflow-hidden bg-panel/20">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="bg-control/60 text-xs uppercase tracking-wide text-faint">
                <tr>
                  <th className="text-left px-4 py-3">{t('Type', 'Kind')}</th>
                  <th className="text-left px-4 py-3">{t('Source', 'Source')}</th>
                  <th className="text-left px-4 py-3">{t('Cible', 'Target')}</th>
                  <th className="text-left px-4 py-3">{t('Détail', 'Detail')}</th>
                </tr>
              </thead>
              <tbody>
                {links.map((link) => (
                  <tr key={`${link.source}-${link.target}-${link.kind}-${link.label}`} className="border-t border-line/60">
                    <td className="px-4 py-2.5">
                      <span className="px-2 py-0.5 rounded-md bg-control text-[11px] text-ink-soft">
                        {(LINK_LABELS[link.kind] && t(LINK_LABELS[link.kind].fr, LINK_LABELS[link.kind].en)) || link.kind}
                      </span>
                    </td>
                    <td className="px-4 py-2.5 text-muted">{shortName(link.source)}</td>
                    <td className="px-4 py-2.5 text-muted">{shortName(link.target)}</td>
                    <td className="px-4 py-2.5 text-faint">{link.label || '—'}</td>
                  </tr>
                ))}
                {!loading && links.length === 0 && (
                  <tr>
                    <td colSpan={4} className="px-4 py-8 text-center text-faint">
                      {t('Aucune dépendance inférée.', 'No dependency inferred.')}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  );
}
