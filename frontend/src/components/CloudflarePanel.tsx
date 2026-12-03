import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  Cloud,
  ExternalLink,
  Lock,
  Plus,
  RefreshCw,
  Save,
  ShieldCheck,
  Wifi,
  XCircle,
} from 'lucide-react';
import { useI18n } from '../i18n';

const cardCls = 'rounded-xl border border-line bg-panel/40 p-5';
const inputCls =
  'w-full rounded-lg border border-line bg-app px-3 py-2 text-sm text-ink placeholder-faint focus:border-orange-500 focus:outline-none';
const labelCls = 'block text-xs font-medium text-muted mb-1';
const primaryBtn =
  'inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-orange-600 hover:bg-orange-500 text-sm font-medium disabled:opacity-50 transition-colors';
const ghostBtn =
  'inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-control hover:bg-control-hover text-sm transition-colors disabled:opacity-50';

interface CloudflareConfig {
  account_id: string;
  zone_id: string;
  zone_name: string;
  tunnel_id: string;
  npm_url: string;
  npm_identity: string;
  npm_service: string;
  adguard_dns: string;
  adguard_url: string;
  adguard_username: string;
  adguard_answer: string;
  has_api_token: boolean;
  has_npm_secret: boolean;
  has_adguard_password: boolean;
  source: string;
}

interface DomainStatus {
  domain: string;
  dns: string;
  tunnel: string;
  internal_dns: string;
  service?: string;
}

interface PublicationHost {
  id: number;
  domains: string[];
  forward: string;
  enabled: boolean;
  access_list_id: number;
  access_list_name?: string;
  warp_networks_ok: boolean;
  publishable: boolean;
  blocked_reason?: string;
  domain_status: DomainStatus[];
}

interface AccessListClient {
  address: string;
  directive: string;
}

interface AccessListStatus {
  id: number;
  name: string;
  clients: AccessListClient[];
  warp_networks_ok: boolean;
}

interface PublicationsResponse {
  tunnel?: { name?: string; status?: string; connections?: unknown[] };
  hosts: PublicationHost[];
  access_lists: AccessListStatus[];
  required_networks: string[];
  npm_service: string;
  adguard_dns: string;
  adguard_answer: string;
  adguard_configured: boolean;
  adguard_error: string;
  zone_name: string;
  target: string;
}

interface SplitTunnelEntry {
  address?: string;
  host?: string;
  description?: string;
}

interface FallbackDomain {
  suffix: string;
  description?: string;
  dns_server?: string[];
}

interface WarpProfile {
  policy_id: string;
  name?: string;
  default: boolean;
  enabled: boolean;
  precedence: number;
  match?: string;
  include?: SplitTunnelEntry[];
  exclude?: SplitTunnelEntry[];
  fallback_domains?: FallbackDomain[];
}

interface WarpSSOProvider {
  id: string;
  name: string;
  type: string;
  auth_url?: string;
}

interface WarpSSO {
  enabled: boolean;
  provider?: WarpSSOProvider;
  providers: WarpSSOProvider[];
  login_url?: string;
  auth_domain?: string;
  auto_redirect: boolean;
  session_duration?: string;
  allow_authenticate_via_warp: boolean;
}

interface WarpResponse {
  profiles: WarpProfile[];
  overlaps: { match: string; profiles: string[] }[];
  required_networks: string[];
  adguard_dns: string;
  sso?: WarpSSO;
  sso_error?: string;
}

function statusBadge(value: string) {
  if (value === 'ok') return 'bg-emerald-500/15 text-emerald-400 border-emerald-500/30';
  if (value === 'conflict' || value === 'error') return 'bg-red-500/15 text-red-400 border-red-500/30';
  if (value === 'different' || value === 'disabled') return 'bg-amber-500/15 text-amber-400 border-amber-500/30';
  return 'bg-control text-muted border-control-hover';
}

function statusIcon(value: string) {
  if (value === 'ok') return <CheckCircle2 className="w-3 h-3" />;
  if (value === 'conflict' || value === 'different' || value === 'disabled' || value === 'error') return <AlertCircle className="w-3 h-3" />;
  return <XCircle className="w-3 h-3" />;
}

function linesToSplitTunnel(text: string): SplitTunnelEntry[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      if (line.startsWith('host:')) return { host: line.slice(5).trim() };
      return { address: line };
    });
}

function splitTunnelToLines(entries?: SplitTunnelEntry[]) {
  return (entries ?? [])
    .map((entry) => entry.address || (entry.host ? `host:${entry.host}` : ''))
    .filter(Boolean)
    .join('\n');
}

function linesToFallbacks(text: string): FallbackDomain[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const [suffix, servers] = line.split('=', 2);
      const dns = (servers || '')
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
      return {
        suffix: suffix.trim(),
        ...(dns.length ? { dns_server: dns } : {}),
      };
    })
    .filter((entry) => entry.suffix);
}

function fallbacksToLines(entries?: FallbackDomain[]) {
  return (entries ?? [])
    .map((entry) => `${entry.suffix}${entry.dns_server?.length ? `=${entry.dns_server.join(',')}` : ''}`)
    .join('\n');
}

export function CloudflarePanel({ isAdmin, view }: { isAdmin: boolean; view: 'publications' | 'settings' }) {
  const { t } = useI18n();
  const [config, setConfig] = useState<CloudflareConfig | null>(null);
  const [form, setForm] = useState({
    account_id: '',
    zone_id: '',
    zone_name: '',
    tunnel_id: '',
    npm_url: '',
    npm_identity: '',
    npm_service: '',
    adguard_dns: '',
    adguard_url: '',
    adguard_username: '',
    adguard_answer: '',
    adguard_password: '',
    api_token: '',
    npm_secret: '',
  });
  const [publications, setPublications] = useState<PublicationsResponse | null>(null);
  const [warp, setWarp] = useState<WarpResponse | null>(null);
  const [selectedProfile, setSelectedProfile] = useState<string>('');
  const [profileDraft, setProfileDraft] = useState({
    enabled: false,
    include: '',
    exclude: '',
    fallback: '',
  });
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [accessBusy, setAccessBusy] = useState<number | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [createForm, setCreateForm] = useState({
    name: '',
    forward_scheme: 'http',
    forward_host: '',
    forward_port: 8080,
    access_mode: 'public' as 'public' | 'local',
    allow_websocket_upgrade: true,
    publish: true,
    internal_dns: true,
  });
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = async () => {
    setLoading(true);
    try {
      if (view === 'settings') {
        const [configRes, warpRes] = await Promise.all([
          fetch('/api/cloudflare/config', { cache: 'no-store' }),
          fetch('/api/cloudflare/warp', { cache: 'no-store' }),
        ]);
        if (!configRes.ok) throw new Error(await configRes.text());
        const cfg = (await configRes.json()) as CloudflareConfig;
        setConfig(cfg);
        setPublications(null);
        setForm((prev) => ({
          ...prev,
          account_id: cfg.account_id,
          zone_id: cfg.zone_id,
          zone_name: cfg.zone_name,
          tunnel_id: cfg.tunnel_id,
          npm_url: cfg.npm_url,
          npm_identity: cfg.npm_identity,
          npm_service: cfg.npm_service,
          adguard_dns: cfg.adguard_dns,
          adguard_url: cfg.adguard_url,
          adguard_username: cfg.adguard_username,
          adguard_answer: cfg.adguard_answer,
          adguard_password: '',
          api_token: '',
          npm_secret: '',
        }));
        if (warpRes.ok) {
          const state = (await warpRes.json()) as WarpResponse;
          setWarp(state);
          const current =
            state.profiles.find((p) => p.policy_id === selectedProfile) ||
            state.profiles.find((p) => p.enabled && !p.default) ||
            state.profiles[0];
          if (current) selectProfile(current, state);
        } else {
          setWarp(null);
        }
      } else {
        const pubRes = await fetch('/api/cloudflare/publications', { cache: 'no-store' });
        if (!pubRes.ok) throw new Error(await pubRes.text());
        setPublications((await pubRes.json()) as PublicationsResponse);
        setConfig(null);
        setWarp(null);
      }
      setError(null);
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view]);

  const selectProfile = (profile: WarpProfile, state = warp) => {
    setSelectedProfile(profile.policy_id);
    setProfileDraft({
      enabled: profile.enabled,
      include: splitTunnelToLines(profile.include),
      exclude: splitTunnelToLines(profile.exclude),
      fallback: fallbacksToLines(profile.fallback_domains),
    });
    if (state) setWarp(state);
  };

  const saveConfig = async () => {
    setSaving(true);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/cloudflare/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(form),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Configuration enregistrée.', 'Configuration saved.'));
      setForm((prev) => ({ ...prev, api_token: '', npm_secret: '', adguard_password: '' }));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setSaving(false);
    }
  };

  const testConfig = async () => {
    setTesting(true);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/cloudflare/test', { method: 'POST' });
      const text = await res.text();
      if (!res.ok) throw new Error(text);
      const data = JSON.parse(text);
      setMessage(
        Object.entries(data)
          .map(([key, value]) => `${key}: ${String(value)}`)
          .join(' · ')
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setTesting(false);
    }
  };

  const publish = async (host: PublicationHost, domain: string) => {
    if (
      !confirm(
        t(
          `Publier ${domain} dans le tunnel Cloudflare ?`,
          `Publish ${domain} to the Cloudflare tunnel?`
        )
      )
    )
      return;
    setBusy(`${host.id}:${domain}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/cloudflare/publish', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ host_id: host.id, domain, internal_dns: true }),
      });
      if (!res.ok) throw new Error(await res.text());
      const data = await res.json().catch(() => null);
      setMessage(
        data?.internal_dns_warning
          ? t(`Service ${domain} publié, mais DNS interne : ${data.internal_dns_warning}`, `Service ${domain} published, but internal DNS: ${data.internal_dns_warning}`)
          : t(`${domain} publié.`, `${domain} published.`)
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const unpublish = async (domain: string) => {
    if (
      !confirm(
        t(
          `Dépublier ${domain} ? Le CNAME et la règle tunnel seront supprimés.`,
          `Unpublish ${domain}? The CNAME and tunnel rule will be removed.`
        )
      )
    )
      return;
    setBusy(`unpublish:${domain}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/cloudflare/unpublish', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domain }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t(`${domain} dépublié.`, `${domain} unpublished.`));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const createService = async (e: FormEvent) => {
    e.preventDefault();
    setCreating(true);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/cloudflare/npm/hosts', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          ...createForm,
          publish: createForm.access_mode === 'public' && createForm.publish,
        }),
      });
      if (!res.ok) throw new Error(await res.text());
      const data = await res.json();
      setCreateOpen(false);
      setCreateForm({
        name: '',
        forward_scheme: 'http',
        forward_host: '',
        forward_port: 8080,
        access_mode: 'public',
        allow_websocket_upgrade: true,
        publish: true,
        internal_dns: true,
      });
      setMessage(
        data.warning
          ? t(
              `Service ${data.domain} créé, mais : ${data.warning}`,
              `Service ${data.domain} created, but: ${data.warning}`
            )
          : t(`Service ${data.domain} créé.`, `Service ${data.domain} created.`)
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setCreating(false);
    }
  };

  const changeAccess = async (host: PublicationHost, mode: 'public' | 'local') => {
    if (mode === (host.access_list_id > 0 ? 'local' : 'public')) return;
    const question =
      mode === 'local'
        ? t(
            `${host.domains.join(', ')} sera retiré du tunnel public et réservé au LAN/WARP. Continuer ?`,
            `${host.domains.join(', ')} will be removed from the public tunnel and restricted to LAN/WARP. Continue?`
          )
        : t(
            `${host.domains.join(', ')} deviendra public. Utilisez ensuite Publier pour créer le DNS et la règle tunnel. Continuer ?`,
            `${host.domains.join(', ')} will become public. Then use Publish to create DNS and the tunnel rule. Continue?`
          );
    if (!confirm(question)) return;
    setAccessBusy(host.id);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/cloudflare/npm/hosts/${host.id}/access`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mode }),
      });
      if (!res.ok) throw new Error(await res.text());
      const data = await res.json().catch(() => null);
      setMessage(
        data?.warning
          ? t(`Mode ${mode} appliqué, mais : ${data.warning}`, `Mode ${mode} applied, but: ${data.warning}`)
          : mode === 'local'
            ? t('Service passé en Local Only (LAN/WARP).', 'Service switched to Local Only (LAN/WARP).')
            : t('Service passé en Public. Publiez-le pour créer le DNS/tunnel.', 'Service switched to Public. Publish it to create DNS/tunnel.')
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setAccessBusy(null);
    }
  };

  const disableInternalDNS = async (domain: string) => {
    if (
      !confirm(
        t(
          `Désactiver le rewrite DNS interne de ${domain} ? Le nom ne sera plus résolu en interne via AdGuard.`,
          `Disable the internal DNS rewrite for ${domain}? The name will no longer resolve internally via AdGuard.`
        )
      )
    )
      return;
    setBusy(`dns:${domain}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/adguard/rewrites', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          domain,
          answer: publications?.adguard_answer,
          enabled: false,
        }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t(`Rewrite ${domain} désactivé.`, `Rewrite ${domain} disabled.`));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const ensureInternalDNS = async (domain: string, status: string) => {
    const force = status === 'different';
    if (
      force &&
      !confirm(
        t(
          `Un rewrite AdGuard existe déjà pour ${domain} avec une autre réponse. Le remplacer ?`,
          `An AdGuard rewrite already exists for ${domain} with another answer. Replace it?`
        )
      )
    )
      return;
    setBusy(`dns:${domain}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/adguard/rewrites', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          domain,
          answer: publications?.adguard_answer,
          enabled: true,
          force,
        }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(
        status === 'disabled'
          ? t(`Rewrite ${domain} activé.`, `Rewrite ${domain} enabled.`)
          : t(`Rewrite ${domain} configuré.`, `Rewrite ${domain} configured.`)
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const fixAccessList = async (id: number) => {
    setBusy(`access:${id}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/cloudflare/npm/access-lists/${id}/warp`, { method: 'POST' });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Réseaux WARP autorisés dans la liste NPM.', 'WARP networks allowed in the NPM list.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const saveProfile = async () => {
    if (!selectedProfile) return;
    if (profileDraft.include.trim() && profileDraft.exclude.trim()) {
      setError(
        t(
          'Remplissez la liste include ou la liste exclude, pas les deux.',
          'Fill either the include list or the exclude list, not both.'
        )
      );
      return;
    }
    setSaving(true);
    setMessage(null);
    setError(null);
    try {
      const includeEntries = linesToSplitTunnel(profileDraft.include);
      const excludeEntries = linesToSplitTunnel(profileDraft.exclude);
      const fallbackEntries = linesToFallbacks(profileDraft.fallback);
      const selected = warp?.profiles.find((p) => p.policy_id === selectedProfile);
      const isDefault = Boolean(selected?.default);
      const body: Record<string, unknown> = {
        include: includeEntries,
        exclude: excludeEntries,
        fallback_domains: fallbackEntries,
      };
      if (!isDefault) {
        body.enabled = profileDraft.enabled;
      }
      const res = await fetch(`/api/cloudflare/warp/${selectedProfile}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(
        t(
          'Profil WARP enregistré. Les changements peuvent mettre quelques secondes à apparaître.',
          'WARP profile saved. Changes can take a few seconds to appear.'
        )
      );
      // Cloudflare updates split-tunnel lists asynchronously. Keep the values we
      // just saved instead of reloading immediately (a fresh GET can still
      // return the previous list and would visually empty the fields).
      setWarp((prev) =>
        prev
          ? {
              ...prev,
              profiles: prev.profiles.map((profile) =>
                profile.policy_id === selectedProfile
                  ? {
                      ...profile,
                      include: includeEntries,
                      exclude: excludeEntries,
                      fallback_domains: fallbackEntries,
                      ...(isDefault ? {} : { enabled: profileDraft.enabled }),
                    }
                  : profile
              ),
            }
          : prev
      );
      setProfileDraft((prev) => ({
        ...prev,
        include: splitTunnelToLines(includeEntries),
        exclude: splitTunnelToLines(excludeEntries),
        fallback: fallbacksToLines(fallbackEntries),
      }));
    } catch (err) {
      setError(String(err));
    } finally {
      setSaving(false);
    }
  };

  const addAdGuardFallback = () => {
    const zone = (form.zone_name || config?.zone_name || '').trim();
    const dns = (config?.adguard_dns || form.adguard_dns || '').trim();
    if (!zone || !dns) {
      setMessage(
        t(
          'Renseignez le nom de zone et le DNS AdGuard avant d’ajouter le fallback.',
          'Fill in the zone name and AdGuard DNS before adding the fallback.'
        )
      );
      return;
    }
    const line = `${zone}=${dns}`;
    const lines = profileDraft.fallback
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean);
    if (!lines.some((l) => l.startsWith(`${zone}=`))) lines.push(line);
    setProfileDraft({ ...profileDraft, fallback: lines.join('\n') });
  };

  if (!isAdmin) {
    return (
      <div className="space-y-4">
        <div className="rounded-lg border border-amber-500/40 bg-amber-950/30 p-3 text-sm text-amber-200">
          <div className="flex items-center gap-2">
            <Lock className="w-4 h-4" />
            <span>
              {t(
                'Lecture seule : la configuration Cloudflare est visible, les modifications sont réservées aux administrateurs.',
                'Read-only: Cloudflare configuration is visible, changes are restricted to administrators.'
              )}
            </span>
          </div>
        </div>
        {error && (
          <div className="rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
            <pre className="whitespace-pre-wrap font-sans">{error}</pre>
          </div>
        )}
        {loading ? (
          <div className={cardCls}>{t('Chargement…', 'Loading…')}</div>
        ) : view === 'settings' ? (
          <div className={cardCls}>
            <h3 className="mb-3 text-sm font-semibold">{t('Configuration Cloudflare et NPM', 'Cloudflare and NPM configuration')}</h3>
            <dl className="grid grid-cols-1 gap-2 text-sm md:grid-cols-2">
              <div><dt className="text-xs text-faint">Compte</dt><dd className="font-mono text-xs">{config?.account_id || '—'}</dd></div>
              <div><dt className="text-xs text-faint">Zone</dt><dd className="font-mono text-xs">{config?.zone_name || '—'}</dd></div>
              <div><dt className="text-xs text-faint">Tunnel</dt><dd className="font-mono text-xs">{config?.tunnel_id || '—'}</dd></div>
              <div><dt className="text-xs text-faint">NPM</dt><dd className="font-mono text-xs">{config?.npm_url || '—'}</dd></div>
              <div><dt className="text-xs text-faint">AdGuard</dt><dd className="font-mono text-xs">{config?.adguard_url || '—'}</dd></div>
              <div><dt className="text-xs text-faint">Jeton API</dt><dd className="text-xs">{config?.has_api_token ? t('configuré', 'configured') : t('absent', 'not set')}</dd></div>
            </dl>
            <h4 className="mt-4 mb-2 text-xs font-semibold">{t('Profils WARP', 'WARP profiles')}</h4>
            {(warp?.profiles ?? []).length === 0 ? (
              <p className="text-xs text-faint">{t('Aucun profil visible.', 'No profile visible.')}</p>
            ) : (
              <ul className="space-y-1 text-xs">
                {(warp?.profiles ?? []).map((profile) => (
                  <li key={profile.policy_id} className="flex items-center justify-between gap-2 rounded border border-line/60 px-2 py-1">
                    <span>{profile.name || profile.policy_id}</span>
                    <span className={profile.enabled ? 'text-emerald-400' : 'text-faint'}>
                      {profile.enabled ? t('actif', 'enabled') : t('inactif', 'disabled')}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        ) : (
          <div className={cardCls}>
            <h3 className="mb-3 text-sm font-semibold">{t('Publications NPM vers tunnel', 'NPM to tunnel publications')}</h3>
            {(publications?.hosts ?? []).length === 0 ? (
              <p className="text-xs text-faint">{t('Aucune publication visible.', 'No publication visible.')}</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-line text-faint">
                    <tr><th className="py-2 pr-3">Domaine</th><th className="py-2 pr-3">Cible</th><th className="py-2 pr-3">Accès</th><th className="py-2">État</th></tr>
                  </thead>
                  <tbody className="divide-y divide-line/60">
                    {(publications?.hosts ?? []).map((host) => (
                      <tr key={host.id}>
                        <td className="py-2 pr-3 font-mono">{(host.domains ?? []).join(', ') || '—'}</td>
                        <td className="py-2 pr-3 font-mono">{host.forward || '—'}</td>
                        <td className="py-2 pr-3">{host.access_list_name || '—'}</td>
                        <td className="py-2">{host.enabled ? t('active', 'enabled') : t('inactive', 'disabled')}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}
      </div>
    );
  }

  const profiles = warp?.profiles ?? [];
  const active = profiles.find((p) => p.policy_id === selectedProfile);
  const effective = profiles.find((p) => p.enabled && !p.default);
  const sso = warp?.sso;

  return (
    <div className="space-y-6">
      {view === 'publications' ? (
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h1 className="text-xl font-semibold">{t('Tunnel Cloudflare', 'Cloudflare tunnel')}</h1>
            <p className="text-xs text-faint mt-1">
              {t(
                'Publications NPM, CNAME DNS et règles ingress du tunnel.',
                'NPM publications, DNS CNAMEs and tunnel ingress rules.'
              )}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <button onClick={() => setCreateOpen(true)} className={primaryBtn}>
              <Plus className="w-4 h-4" /> {t('Nouveau service', 'New service')}
            </button>
            <button onClick={load} disabled={loading} className={ghostBtn}>
              <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
              {t('Actualiser', 'Refresh')}
            </button>
          </div>
        </div>
      ) : (
        <div className="flex justify-end">
          <button onClick={load} disabled={loading} className={ghostBtn}>
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
            {t('Actualiser', 'Refresh')}
          </button>
        </div>
      )}

      {message && (
        <div className="flex items-start gap-2 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-3 text-sm text-emerald-300">
          <CheckCircle2 className="w-4 h-4 mt-0.5 shrink-0" />
          <pre className="whitespace-pre-wrap font-sans">{message}</pre>
        </div>
      )}
      {error && (
        <div className="flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
          <pre className="whitespace-pre-wrap font-sans">{error}</pre>
        </div>
      )}

      {view === 'settings' && (
      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <div className="flex items-center gap-2">
            <Cloud className="w-5 h-5 text-orange-500" />
            <h2 className="font-semibold text-ink">{t('Connexions', 'Connections')}</h2>
          </div>
          {config && (
            <span className="text-[11px] text-faint">
              {config.source === 'db' ? t('base Guard', 'Guard database') : t('variables d’environnement', 'environment variables')}
            </span>
          )}
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label className={labelCls}>Account ID</label>
            <input className={inputCls} value={form.account_id} onChange={(e) => setForm({ ...form, account_id: e.target.value })} />
          </div>
          <div>
            <label className={labelCls}>{t('Zone', 'Zone')}</label>
            <input className={inputCls} value={form.zone_name} onChange={(e) => setForm({ ...form, zone_name: e.target.value })} placeholder="example.com" />
          </div>
          <div>
            <label className={labelCls}>Zone ID</label>
            <input className={inputCls} value={form.zone_id} onChange={(e) => setForm({ ...form, zone_id: e.target.value })} />
          </div>
          <div>
            <label className={labelCls}>Tunnel ID</label>
            <input className={inputCls} value={form.tunnel_id} onChange={(e) => setForm({ ...form, tunnel_id: e.target.value })} />
          </div>
          <div className="md:col-span-2">
            <label className={labelCls}>Cloudflare API Token</label>
            <input
              type="password"
              className={inputCls}
              value={form.api_token}
              onChange={(e) => setForm({ ...form, api_token: e.target.value })}
              placeholder={config?.has_api_token ? t('laisser vide pour conserver', 'leave blank to keep') : ''}
            />
          </div>
          <div>
            <label className={labelCls}>NPM URL</label>
            <input className={inputCls} value={form.npm_url} onChange={(e) => setForm({ ...form, npm_url: e.target.value })} />
          </div>
          <div>
            <label className={labelCls}>NPM Identity</label>
            <input className={inputCls} value={form.npm_identity} onChange={(e) => setForm({ ...form, npm_identity: e.target.value })} />
          </div>
          <div>
            <label className={labelCls}>NPM Secret</label>
            <input
              type="password"
              className={inputCls}
              value={form.npm_secret}
              onChange={(e) => setForm({ ...form, npm_secret: e.target.value })}
              placeholder={config?.has_npm_secret ? t('laisser vide pour conserver', 'leave blank to keep') : ''}
            />
          </div>
          <div>
            <label className={labelCls}>{t('Service NPM dans le tunnel', 'NPM service in the tunnel')}</label>
            <input className={inputCls} value={form.npm_service} onChange={(e) => setForm({ ...form, npm_service: e.target.value })} />
          </div>
          <div>
            <label className={labelCls}>{t('DNS AdGuard pour WARP', 'AdGuard DNS for WARP')}</label>
            <input className={inputCls} value={form.adguard_dns} onChange={(e) => setForm({ ...form, adguard_dns: e.target.value })} placeholder="192.0.2.20" />
          </div>
          <div className="md:col-span-2 border-t border-line pt-3 mt-1">
            <h3 className="text-sm font-semibold text-ink">{t('DNS interne (AdGuard main)', 'Internal DNS (AdGuard main)')}</h3>
            <p className="text-[11px] text-faint mt-1">
              {t(
                'AdGuardHome-sync propage les rewrites du main vers le réplica. Guard ne modifie que le main.',
                'AdGuardHome-sync propagates rewrites from the main to the replica. Guard only changes the main.'
              )}
            </p>
          </div>
          <div>
            <label className={labelCls}>{t('URL API AdGuard', 'AdGuard API URL')}</label>
            <input className={inputCls} value={form.adguard_url} onChange={(e) => setForm({ ...form, adguard_url: e.target.value })} placeholder="http://192.0.2.10:3000" />
          </div>
          <div>
            <label className={labelCls}>{t('Utilisateur AdGuard', 'AdGuard username')}</label>
            <input className={inputCls} value={form.adguard_username} onChange={(e) => setForm({ ...form, adguard_username: e.target.value })} />
          </div>
          <div>
            <label className={labelCls}>{t('Mot de passe AdGuard', 'AdGuard password')}</label>
            <input
              type="password"
              className={inputCls}
              value={form.adguard_password}
              onChange={(e) => setForm({ ...form, adguard_password: e.target.value })}
              placeholder={config?.has_adguard_password ? t('laisser vide pour conserver', 'leave blank to keep') : ''}
            />
          </div>
          <div>
            <label className={labelCls}>{t('Réponse rewrite', 'Rewrite answer')}</label>
            <input className={inputCls} value={form.adguard_answer} onChange={(e) => setForm({ ...form, adguard_answer: e.target.value })} placeholder="192.0.2.10" />
          </div>
        </div>
        <div className="mt-4 flex flex-wrap gap-2">
          <button onClick={saveConfig} disabled={saving} className={primaryBtn}>
            <Save className="w-4 h-4" /> {saving ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
          </button>
          <button onClick={testConfig} disabled={testing} className={ghostBtn}>
            <ShieldCheck className="w-4 h-4" /> {testing ? t('Test...', 'Testing...') : t('Tester', 'Test')}
          </button>
        </div>
      </div>

      )}

      {view === 'publications' && (
      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <div>
            <h2 className="font-semibold text-ink">{t('Publications NPM → tunnel', 'NPM → tunnel publications')}</h2>
            <p className="text-xs text-faint mt-1">
              {publications?.tunnel?.name} · {publications?.tunnel?.status} ·{' '}
              {publications?.tunnel?.connections?.length ?? 0} {t('connexions', 'connections')}
            </p>
          </div>
          <button onClick={load} className={ghostBtn}>
            <RefreshCw className="w-4 h-4" /> {t('Synchroniser', 'Sync')}
          </button>
        </div>

        {publications?.access_lists?.some((a) => !a.warp_networks_ok) && (
          <div className="mb-4 rounded-lg border border-amber-500/30 bg-amber-950/20 p-3 text-xs text-amber-300">
            <div className="flex items-center gap-2 font-medium">
              <AlertCircle className="w-4 h-4" />
              {t('Listes d’accès NPM sans réseaux WARP', 'NPM access lists missing WARP networks')}
            </div>
            <div className="mt-2 space-y-2">
              {publications.access_lists
                .filter((a) => !a.warp_networks_ok)
                .map((a) => (
                  <div key={a.id} className="flex items-center justify-between gap-2">
                    <span>{a.name}</span>
                    <button onClick={() => fixAccessList(a.id)} disabled={busy === `access:${a.id}`} className={ghostBtn}>
                      <Wifi className="w-3.5 h-3.5" /> {t('Autoriser WARP', 'Allow WARP')}
                    </button>
                  </div>
                ))}
            </div>
          </div>
        )}

        <div className="overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-line text-muted">
              <tr>
                <th className="p-3">{t('Service', 'Service')}</th>
                <th className="p-3">{t('Cible NPM', 'NPM target')}</th>
                <th className="p-3">{t('Accès', 'Access')}</th>
                <th className="p-3">{t('DNS / Tunnel', 'DNS / Tunnel')}</th>
                <th className="p-3">{t('DNS interne', 'Internal DNS')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {publications?.hosts?.map((host) =>
                host.domains.map((domain) => {
                  const status = host.domain_status.find((s) => s.domain === domain);
                  const dns = status?.dns ?? 'missing';
                  const tunnel = status?.tunnel ?? 'missing';
                  const published = dns === 'ok' && tunnel === 'ok';
                  return (
                    <tr key={`${host.id}:${domain}`} className="hover:bg-panel/70 align-top">
                      <td className="p-3">
                        {domain.includes('*') ? (
                          <div className="font-medium text-ink">{domain}</div>
                        ) : (
                          <a
                            href={`https://${domain}`}
                            target="_blank"
                            rel="noreferrer"
                            title={t(
                              `Ouvrir https://${domain} dans un nouvel onglet`,
                              `Open https://${domain} in a new tab`
                            )}
                            className="inline-flex items-center gap-1 font-medium text-ink hover:text-orange-300 hover:underline"
                          >
                            {domain}
                            <ExternalLink className="w-3 h-3 shrink-0 text-faint" />
                          </a>
                        )}
                        <div className="text-[11px] text-faint">#{host.id}</div>
                      </td>
                      <td className="p-3 font-mono text-[11px] text-muted">{host.forward}</td>
                      <td className="p-3 text-xs">
                        <select
                          value={host.access_list_id > 0 ? 'local' : 'public'}
                          onChange={(e) => changeAccess(host, e.target.value as 'public' | 'local')}
                          disabled={accessBusy === host.id}
                          title={host.access_list_name || undefined}
                          className="rounded border border-line bg-app px-2 py-1 text-xs text-ink focus:border-orange-500 focus:outline-none disabled:opacity-50"
                        >
                          <option value="public">{t('Public', 'Public')}</option>
                          <option value="local">{t('Local Only (WARP/LAN)', 'Local Only (WARP/LAN)')}</option>
                        </select>
                      </td>
                      <td className="p-3">
                        <div className="flex flex-wrap gap-1">
                          <span className={`inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[10px] ${statusBadge(dns)}`}>
                            {statusIcon(dns)} DNS: {dns}
                          </span>
                          <span className={`inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[10px] ${statusBadge(tunnel)}`}>
                            {statusIcon(tunnel)} Tunnel: {tunnel}
                          </span>
                        </div>
                      </td>
                      <td className="p-3">
                        <div className="flex flex-col items-start gap-1">
                          <span className={`inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[10px] ${statusBadge(status?.internal_dns ?? 'missing')}`}>
                            {statusIcon(status?.internal_dns ?? 'missing')} {status?.internal_dns ?? 'missing'}
                          </span>
                          {status?.internal_dns === 'unconfigured' && (
                            <span className="text-[10px] text-faint">{t('AdGuard non configuré', 'AdGuard not configured')}</span>
                          )}
                          {status?.internal_dns === 'error' && (
                            <span className="max-w-40 text-[10px] text-red-400" title={publications?.adguard_error}>
                              {t('Erreur AdGuard', 'AdGuard error')}
                            </span>
                          )}
                          {publications?.adguard_configured &&
                            status?.internal_dns &&
                            status.internal_dns !== 'ok' &&
                            status.internal_dns !== 'unconfigured' &&
                            status.internal_dns !== 'error' && (
                              <button
                                onClick={() => ensureInternalDNS(domain, status.internal_dns)}
                                disabled={busy === `dns:${domain}`}
                                className="text-[10px] font-medium text-orange-400 hover:text-orange-300 disabled:opacity-50"
                              >
                                {status.internal_dns === 'missing'
                                  ? t('Créer', 'Create')
                                  : status.internal_dns === 'disabled'
                                    ? t('Activer', 'Enable')
                                    : t('Remplacer', 'Replace')}
                              </button>
                            )}
                          {publications?.adguard_configured && status?.internal_dns === 'ok' && (
                            <button
                              onClick={() => disableInternalDNS(domain)}
                              disabled={busy === `dns:${domain}`}
                              className="text-[10px] font-medium text-amber-400 hover:text-amber-300 disabled:opacity-50"
                            >
                              {t('Désactiver', 'Disable')}
                            </button>
                          )}
                        </div>
                      </td>
                      <td className="p-3 text-right">
                        {host.publishable ? (
                          <div className="inline-flex items-center gap-1.5">
                            <button
                              onClick={() => publish(host, domain)}
                              disabled={busy === `${host.id}:${domain}` || published}
                              className={primaryBtn}
                            >
                              {published ? <CheckCircle2 className="w-3.5 h-3.5" /> : <Cloud className="w-3.5 h-3.5" />}
                              {published ? t('Publié', 'Published') : t('Publier', 'Publish')}
                            </button>
                            {(dns !== 'missing' || tunnel !== 'missing') && (
                              <button onClick={() => unpublish(domain)} disabled={busy === `unpublish:${domain}`} className={ghostBtn}>
                                {t('Dépublier', 'Unpublish')}
                              </button>
                            )}
                          </div>
                        ) : (
                          <span className="text-[11px] text-faint" title={host.blocked_reason}>
                            {host.blocked_reason || t('Non publiable', 'Not publishable')}
                          </span>
                        )}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
        <p className="mt-3 text-[11px] text-faint">
          {t(
            'Les proxy hosts protégés par une access list NPM restent internes/WARP uniquement. Retirez l’access list dans NPM pour les exposer publiquement.',
            'NPM proxy hosts protected by an access list stay internal/WARP-only. Remove the access list in NPM to expose them publicly.'
          )}
        </p>
      </div>

      )}

      {view === 'settings' && (
      <div className={cardCls}>
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Lock className="w-5 h-5 text-orange-500" />
            <div>
              <h2 className="font-semibold text-ink">{t('SSO WARP', 'WARP SSO')}</h2>
              <p className="mt-1 text-xs text-faint">
                {t(
                  'Authentification du client WARP via le fournisseur d’identité Cloudflare Access.',
                  'WARP client authentication through the Cloudflare Access identity provider.'
                )}
              </p>
            </div>
          </div>
          {sso?.enabled ? (
            <span className="inline-flex items-center gap-1 rounded bg-emerald-500/15 px-2 py-1 text-[11px] text-emerald-400">
              <CheckCircle2 className="w-3.5 h-3.5" /> {t('SSO actif', 'SSO enabled')}
            </span>
          ) : (
            <span className="inline-flex items-center gap-1 rounded bg-amber-500/15 px-2 py-1 text-[11px] text-amber-300">
              <AlertCircle className="w-3.5 h-3.5" /> {t('SSO non forcé', 'SSO not enforced')}
            </span>
          )}
        </div>

        {warp?.sso_error ? (
          <div className="flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
            <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
            <pre className="whitespace-pre-wrap font-sans">{warp.sso_error}</pre>
          </div>
        ) : sso ? (
          <>
            <div className="grid grid-cols-1 gap-3 text-sm md:grid-cols-2">
              <div>
                <span className="text-faint">{t('Fournisseur', 'Provider')} : </span>
                <span className="text-ink">{sso.provider?.name || t('tous les IdP', 'all IdPs')}</span>
                {sso.provider?.type && <span className="ml-2 rounded bg-control px-1.5 py-0.5 text-[10px] uppercase text-muted">{sso.provider.type}</span>}
              </div>
              <div>
                <span className="text-faint">{t('Redirection directe', 'Direct redirect')} : </span>
                <span className="text-ink">{sso.auto_redirect ? t('oui', 'yes') : t('non', 'no')}</span>
              </div>
              <div>
                <span className="text-faint">{t('Session', 'Session')} : </span>
                <span className="font-mono text-ink">{sso.session_duration || '—'}</span>
              </div>
              <div>
                <span className="text-faint">{t('WARP auth Access', 'WARP auth Access')} : </span>
                <span className="text-ink">{sso.allow_authenticate_via_warp ? t('activé', 'enabled') : t('désactivé', 'disabled')}</span>
              </div>
              <div className="md:col-span-2">
                <span className="text-faint">{t('URL de connexion WARP', 'WARP login URL')} : </span>
                {sso.login_url ? (
                  <a href={sso.login_url} target="_blank" rel="noreferrer" className="font-mono text-[12px] text-orange-400 hover:text-orange-300">
                    {sso.login_url}
                  </a>
                ) : (
                  <span className="text-faint">—</span>
                )}
              </div>
              <div className="md:col-span-2">
                <span className="text-faint">{t('Endpoint OIDC', 'OIDC endpoint')} : </span>
                <span className="font-mono text-[11px] text-ink-soft">{sso.provider?.auth_url || '—'}</span>
              </div>
              <div className="md:col-span-2">
                <span className="text-faint">{t('IdP du compte', 'Account IdPs')} : </span>
                <span className="text-ink">
                  {sso.providers.length ? sso.providers.map((p) => p.name || p.type).join(', ') : '—'}
                </span>
              </div>
            </div>
            <p className="mt-3 text-[11px] text-faint">
              {t(
                'Le client WARP doit être reconnecté pour utiliser ce fournisseur. L’email Authentik doit être autorisé par les politiques de la Warp Login App.',
                'The WARP client must reconnect to use this provider. The Authentik email must be allowed by the Warp Login App policies.'
              )}
            </p>
          </>
        ) : (
          <p className="text-sm text-faint">{t('Informations SSO indisponibles.', 'SSO information unavailable.')}</p>
        )}
      </div>
      )}

      {view === 'settings' && (
      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <div>
            <h2 className="font-semibold text-ink">{t('Profils WARP Zero Trust', 'Zero Trust WARP profiles')}</h2>
            <p className="text-xs text-faint mt-1">
              {t(
                'Le profil effectif est celui de plus faible précédence parmi les profils activés.',
                'The effective profile is the lowest precedence among enabled profiles.'
              )}
            </p>
          </div>
          {effective && (
            <span className="inline-flex items-center gap-1 rounded bg-emerald-500/15 px-2 py-1 text-[11px] text-emerald-400">
              <ShieldCheck className="w-3.5 h-3.5" /> {effective.name || effective.policy_id.slice(0, 8)}
            </span>
          )}
        </div>

        {warp?.overlaps?.length ? (
          <div className="mb-4 rounded-lg border border-amber-500/30 bg-amber-950/20 p-3 text-xs text-amber-300">
            <div className="flex items-center gap-2 font-medium">
              <AlertCircle className="w-4 h-4" /> {t('Profils qui se chevauchent', 'Overlapping profiles')}
            </div>
            {warp.overlaps.map((o) => (
              <div key={o.match} className="mt-1 font-mono text-[11px]">{o.match} → {o.profiles.join(', ')}</div>
            ))}
          </div>
        ) : null}

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
          <div className="space-y-2">
            {profiles.map((profile) => {
              const selected = profile.policy_id === selectedProfile;
              return (
                <button
                  key={profile.policy_id}
                  onClick={() => selectProfile(profile, warp)}
                  className={`w-full rounded-lg border p-3 text-left transition-colors ${
                    selected ? 'border-orange-500/60 bg-orange-500/10' : 'border-line hover:bg-control/40'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-sm font-medium text-ink">
                      {profile.name || (profile.default ? t('Profil par défaut', 'Default profile') : profile.policy_id.slice(0, 8))}
                    </span>
                    <span className={`rounded px-1.5 py-0.5 text-[10px] ${profile.enabled ? 'bg-emerald-500/15 text-emerald-400' : 'bg-control text-faint'}`}>
                      {profile.enabled ? t('actif', 'active') : t('inactif', 'inactive')}
                    </span>
                  </div>
                  <div className="mt-1 text-[11px] text-faint">
                    {profile.default ? t('par défaut', 'default') : `${t('précédence', 'precedence')} ${profile.precedence}`}
                  </div>
                  {profile.match && <div className="mt-1 truncate font-mono text-[10px] text-faint">{profile.match}</div>}
                </button>
              );
            })}
          </div>

          <div className="lg:col-span-2 space-y-4">
            {active ? (
              <>
                <div className="flex flex-wrap items-center gap-3">
                  <label className="inline-flex items-center gap-2 text-sm text-ink-soft">
                    <input
                      type="checkbox"
                      checked={profileDraft.enabled}
                      disabled={active.default}
                      onChange={(e) => setProfileDraft({ ...profileDraft, enabled: e.target.checked })}
                      className="accent-orange-500"
                    />
                    {t('Profil activé', 'Profile enabled')}
                  </label>
                  {active.default && <span className="text-[11px] text-faint">{t('Profil par défaut non désactivable', 'Default profile cannot be disabled')}</span>}
                </div>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <div>
                    <label className={labelCls}>{t('Réseaux inclus (WARP)', 'Included networks (WARP)')}</label>
                    <textarea
                      className={`${inputCls} min-h-28 font-mono text-xs`}
                      value={profileDraft.include}
                      onChange={(e) => setProfileDraft({ ...profileDraft, include: e.target.value })}
                      placeholder="192.0.2.0/24"
                    />
                  </div>
                  <div>
                    <label className={labelCls}>{t('Réseaux exclus', 'Excluded networks')}</label>
                    <textarea
                      className={`${inputCls} min-h-28 font-mono text-xs`}
                      value={profileDraft.exclude}
                      onChange={(e) => setProfileDraft({ ...profileDraft, exclude: e.target.value })}
                      placeholder="10.0.0.0/8"
                    />
                  </div>
                </div>
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <label className={labelCls}>{t('Fallback DNS (suffixe=serveur)', 'DNS fallback (suffix=server)')}</label>
                    <button type="button" onClick={addAdGuardFallback} className={ghostBtn}>
                      <Wifi className="w-3.5 h-3.5" /> {t(
                        `Ajouter ${form.zone_name || config?.zone_name || 'example.com'} → AdGuard`,
                        `Add ${form.zone_name || config?.zone_name || 'example.com'} → AdGuard`
                      )}
                    </button>
                  </div>
                  <textarea
                    className={`${inputCls} min-h-36 font-mono text-xs`}
                    value={profileDraft.fallback}
                    onChange={(e) => setProfileDraft({ ...profileDraft, fallback: e.target.value })}
                    placeholder="example.com=192.0.2.20"
                  />
                  <p className="mt-1 text-[11px] text-faint">
                    {t(
                      'Un suffixe par ligne. Exemple : example.com=192.0.2.20. Les autres domaines utilisent le DNS Cloudflare.',
                      'One suffix per line. Example: example.com=192.0.2.20. Other domains use Cloudflare DNS.'
                    )}
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <button onClick={saveProfile} disabled={saving} className={primaryBtn}>
                    <Save className="w-4 h-4" /> {saving ? t('Enregistrement...', 'Saving...') : t('Enregistrer le profil', 'Save profile')}
                  </button>
                  <span className="text-[11px] text-faint">
                    {t(
                      'Le client WARP doit être reconnecté pour appliquer le profil.',
                      'The WARP client must reconnect to apply the profile.'
                    )}
                  </span>
                </div>
              </>
            ) : (
              <div className="text-sm text-faint">{t('Sélectionnez un profil.', 'Select a profile.')}</div>
            )}
          </div>
        </div>
      </div>
      )}

      {view === 'publications' && createOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4">
          <form
            onSubmit={createService}
            className="w-full max-w-2xl rounded-xl border border-line bg-panel p-5 shadow-2xl"
          >
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-lg font-semibold text-ink">{t('Nouveau service NPM', 'New NPM service')}</h3>
              <button
                type="button"
                onClick={() => {
                  setCreateOpen(false);
                  setError(null);
                }}
                className="text-muted hover:text-ink"
              >
                ✕
              </button>
            </div>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div className="md:col-span-2">
                <label className={labelCls}>{t('Nom du service', 'Service name')}</label>
                <div className="flex items-center gap-2">
                  <input
                    className={inputCls}
                    value={createForm.name}
                    onChange={(e) => setCreateForm({ ...createForm, name: e.target.value })}
                    placeholder="mon-service"
                    required
                  />
                  <span className="shrink-0 font-mono text-sm text-muted">.{publications?.zone_name || 'example.com'}</span>
                </div>
              </div>
              <div>
                <label className={labelCls}>{t('Hôte cible', 'Target host')}</label>
                <input
                  className={inputCls}
                  value={createForm.forward_host}
                  onChange={(e) => setCreateForm({ ...createForm, forward_host: e.target.value })}
                  placeholder="mon-conteneur ou 192.0.2.x"
                  required
                />
              </div>
              <div>
                <label className={labelCls}>{t('Port', 'Port')}</label>
                <input
                  type="number"
                  min={1}
                  max={65535}
                  className={inputCls}
                  value={createForm.forward_port}
                  onChange={(e) => setCreateForm({ ...createForm, forward_port: Number(e.target.value) })}
                  required
                />
              </div>
              <div>
                <label className={labelCls}>{t('Schéma', 'Scheme')}</label>
                <select
                  className={inputCls}
                  value={createForm.forward_scheme}
                  onChange={(e) => setCreateForm({ ...createForm, forward_scheme: e.target.value })}
                >
                  <option value="http">HTTP</option>
                  <option value="https">HTTPS</option>
                </select>
              </div>
              <div>
                <label className={labelCls}>{t('Mode d’accès', 'Access mode')}</label>
                <select
                  className={inputCls}
                  value={createForm.access_mode}
                  onChange={(e) =>
                    setCreateForm({ ...createForm, access_mode: e.target.value as 'public' | 'local' })
                  }
                >
                  <option value="public">{t('Public (Internet)', 'Public (Internet)')}</option>
                  <option value="local">{t('Local Only (WARP/LAN)', 'Local Only (WARP/LAN)')}</option>
                </select>
              </div>
              <label className="flex items-center gap-2 text-sm text-ink-soft">
                <input
                  type="checkbox"
                  checked={createForm.allow_websocket_upgrade}
                  onChange={(e) => setCreateForm({ ...createForm, allow_websocket_upgrade: e.target.checked })}
                  className="accent-orange-500"
                />
                {t('Websockets', 'WebSockets')}
              </label>
              <label className={`flex items-center gap-2 text-sm ${createForm.access_mode === 'local' ? 'text-faint' : 'text-ink-soft'}`}>
                <input
                  type="checkbox"
                  checked={createForm.publish}
                  disabled={createForm.access_mode === 'local'}
                  onChange={(e) => setCreateForm({ ...createForm, publish: e.target.checked })}
                  className="accent-orange-500"
                />
                {t('Publier dans le tunnel', 'Publish to the tunnel')}
              </label>
              <label className={`md:col-span-2 flex items-center gap-2 text-sm ${publications?.adguard_configured === false ? 'text-faint' : 'text-ink-soft'}`}>
                <input
                  type="checkbox"
                  checked={createForm.internal_dns}
                  disabled={publications?.adguard_configured === false}
                  onChange={(e) => setCreateForm({ ...createForm, internal_dns: e.target.checked })}
                  className="accent-orange-500"
                />
                {t('Créer le rewrite DNS interne AdGuard', 'Create internal AdGuard DNS rewrite')}
                {publications?.adguard_configured === false && (
                  <span className="text-[11px] text-faint">({t('AdGuard non configuré', 'AdGuard not configured')})</span>
                )}
              </label>
            </div>
            <p className="mt-3 text-[11px] text-faint">
              {t(
                'Le certificat wildcard de la zone est sélectionné automatiquement. Le mode Local Only ne crée pas de DNS public ; pensez au rewrite DNS interne AdGuard.',
                'The zone wildcard certificate is selected automatically. Local Only does not create public DNS; remember the internal AdGuard DNS rewrite.'
              )}
            </p>
            {error && <p className="mt-3 text-xs text-red-300">{error}</p>}
            <div className="mt-4 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => {
                  setCreateOpen(false);
                  setError(null);
                }}
                className={ghostBtn}
              >
                {t('Annuler', 'Cancel')}
              </button>
              <button type="submit" disabled={creating} className={primaryBtn}>
                <Plus className="w-4 h-4" />
                {creating ? t('Création...', 'Creating...') : t('Créer le service', 'Create service')}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
