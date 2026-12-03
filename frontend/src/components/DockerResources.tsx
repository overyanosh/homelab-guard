import { useCallback, useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import {
  Network,
  HardDrive,
  Database,
  Trash2,
  RefreshCw,
  Plus,
  AlertCircle,
  CheckCircle2,
  Layers,
} from 'lucide-react';
import { useI18n } from '../i18n';

const cardCls = 'rounded-xl border border-line bg-panel/40 p-5';
const inputCls =
  'w-full rounded-lg border border-line bg-app px-3 py-2 text-sm text-ink placeholder-faint focus:border-orange-500 focus:outline-none';
const labelCls = 'block text-xs font-medium text-muted mb-1';
const primaryBtn =
  'inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-orange-600 hover:bg-orange-500 text-sm font-medium disabled:opacity-50 transition-colors';
const ghostBtn =
  'inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-control hover:bg-control-hover text-sm transition-colors';
const dangerBtn =
  'inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-red-500/10 text-red-400 hover:bg-red-500/20 text-xs font-medium transition-colors disabled:opacity-40 disabled:cursor-not-allowed';
const tableHead = 'border-b border-line text-muted';

export function formatBytes(n: number): string {
  if (!n || n < 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v >= 100 || i === 0 ? 0 : 1)} ${units[i]}`;
}

function ErrorNote({ message, onClose }: { message: string; onClose?: () => void }) {
  return (
    <div className="mt-4 flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
      <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
      <pre className="whitespace-pre-wrap font-sans flex-1">{message}</pre>
      {onClose && (
        <button onClick={onClose} className="text-xs text-muted hover:text-ink">
          ✕
        </button>
      )}
    </div>
  );
}

function SuccessNote({ message }: { message: string }) {
  return (
    <div className="mt-4 flex items-start gap-2 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-3 text-sm text-emerald-300">
      <CheckCircle2 className="w-4 h-4 mt-0.5 shrink-0" />
      <span>{message}</span>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Disk usage summary                                                 */
/* ------------------------------------------------------------------ */

interface DiskUsage {
  images_size: number;
  images_reclaim: number;
  containers_size: number;
  containers_count: number;
  volumes_size: number;
  volumes_reclaim: number;
  build_cache_size: number;
  build_cache_count: number;
  total_reclaim: number;
}

export function DiskUsageBar({ refreshKey, base }: { refreshKey: number; base: string }) {
  const [usage, setUsage] = useState<DiskUsage | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const { t } = useI18n();

  const load = useCallback(async () => {
    try {
      const res = await fetch(`${base}/disk-usage`, { cache: 'no-store' });
      if (res.ok) setUsage(await res.json());
      else setError(await res.text());
    } catch (err) {
      setError(String(err));
    }
  }, []);

  useEffect(() => {
    load();
  }, [load, refreshKey]);

  const cleanAll = async () => {
    if (
      !confirm(
        t(
          "Récupérer l'espace disque ?\n\n" +
            '• Images non utilisées supprimées\n' +
            '• Volumes non montés supprimés\n' +
            '• Cache de build supprimé (si le moteur le gère)\n\n' +
            'Les conteneurs en cours ne sont pas touchés.',
          'Reclaim disk space?\n\n' +
            '• Unused images will be removed\n' +
            '• Unmounted volumes will be removed\n' +
            '• Build cache will be cleared (if supported)\n\n' +
            'Running containers are left untouched.'
        )
      )
    )
      return;
    setBusy(true);
    setError(null);
    setSuccess(null);
    let reclaimed = 0;
    try {
      let imagesCount = 0;
      let volumesCount = 0;
      const images = await fetch(`${base}/images/prune`, { method: 'POST' });
      if (images.ok) {
        const data = await images.json();
        reclaimed += data.space_reclaimed || 0;
        imagesCount = (data.deleted ?? []).length;
      }
      const volumes = await fetch(`${base}/volumes/prune`, { method: 'POST' });
      if (volumes.ok) {
        const data = await volumes.json();
        reclaimed += data.space_reclaimed || 0;
        volumesCount = (data.deleted ?? []).length;
      }
      const cache = await fetch(`${base}/build-cache/prune`, { method: 'POST' });
      if (cache.ok) {
        const data = await cache.json();
        if (data.supported === false) {
          setSuccess(
            t(
              `Nettoyage terminé — ${formatBytes(reclaimed)} récupérés. ${data.message || ''}`,
              `Cleanup complete — ${formatBytes(reclaimed)} reclaimed. ${data.message || ''}`
            ).trim()
          );
          await load();
          return;
        }
        reclaimed += data.space_reclaimed || 0;
      }
      setSuccess(
        t(
          `Nettoyage terminé — ${imagesCount} image(s) et ${volumesCount} volume(s) supprimés, ` +
            `${formatBytes(reclaimed)} récupérés.`,
          `Cleanup complete — ${imagesCount} image(s) and ${volumesCount} volume(s) removed, ` +
            `${formatBytes(reclaimed)} reclaimed.`
        )
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  const stats = [
    {
      icon: Layers,
      label: t('Images', 'Images'),
      value: usage?.images_size ?? 0,
      sub: t('{size} récupérables', '{size} reclaimable', {
        size: formatBytes(usage?.images_reclaim ?? 0),
      }),
    },
    {
      icon: HardDrive,
      label: t('Conteneurs', 'Containers'),
      value: usage?.containers_size ?? 0,
      sub: t('{n} conteneur(s)', '{n} container(s)', { n: usage?.containers_count ?? 0 }),
    },
    {
      icon: Database,
      label: t('Volumes', 'Volumes'),
      value: usage?.volumes_size ?? 0,
      sub: t('{size} récupérables', '{size} reclaimable', {
        size: formatBytes(usage?.volumes_reclaim ?? 0),
      }),
    },
    {
      icon: RefreshCw,
      label: t('Cache de build', 'Build cache'),
      value: usage?.build_cache_size ?? 0,
      sub:
        (usage?.build_cache_count ?? 0) === 1
          ? t('1 entrée', '1 entry')
          : t('{n} entrées', '{n} entries', { n: usage?.build_cache_count ?? 0 }),
    },
  ];

  return (
    <div className={`${cardCls} mb-6`}>
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-2">
          <HardDrive className="w-4 h-4 text-orange-500" />
          <h2 className="text-sm font-semibold">{t('Espace disque', 'Disk usage')}</h2>
          {usage && usage.total_reclaim > 0 && (
            <span className="px-2 py-0.5 rounded-full text-[10px] bg-orange-500/15 text-orange-400">
              {t('{size} récupérables', '{size} reclaimable', {
                size: formatBytes(usage.total_reclaim),
              })}
            </span>
          )}
        </div>
        <div className="flex items-center gap-2">
          <button onClick={load} className={ghostBtn} type="button">
            <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
          </button>
          <button
            onClick={cleanAll}
            disabled={busy}
            className="inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-orange-600 hover:bg-orange-500 text-sm font-medium disabled:opacity-50 transition-colors"
          >
            <Trash2 className="w-4 h-4" />{' '}
            {busy ? t('Nettoyage...', 'Cleaning...') : t("Récupérer l'espace", 'Reclaim space')}
          </button>
        </div>
      </div>
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        {stats.map(({ icon: Icon, label, value, sub }) => (
          <div key={label} className="rounded-lg border border-line bg-app p-3">
            <div className="flex items-center gap-2 text-xs text-muted mb-1">
              <Icon className="w-3.5 h-3.5" /> {label}
            </div>
            <p className="text-lg font-semibold text-ink">{formatBytes(value)}</p>
            <p className="text-[11px] text-faint">{sub}</p>
          </div>
        ))}
      </div>
      {error && <ErrorNote message={error} onClose={() => setError(null)} />}
      {success && <SuccessNote message={success} />}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Networks                                                           */
/* ------------------------------------------------------------------ */

interface NetworkItem {
  id: string;
  name: string;
  driver: string;
  scope: string;
  internal: boolean;
  attachable: boolean;
  created: string;
  containers: number;
  in_use: boolean;
  container_names?: string[];
  virtual?: boolean;
}

export function NetworksPanel({ onChanged, base, search = '', canWrite = false }: { onChanged: () => void; base: string; search?: string; canWrite?: boolean }) {
  const [networks, setNetworks] = useState<NetworkItem[]>([]);
  const [form, setForm] = useState({ name: '', driver: 'bridge', internal: false, subnet: '' });
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const { t } = useI18n();

  const load = useCallback(async () => {
    const res = await fetch(`${base}/networks`, { cache: 'no-store' });
    if (res.ok) setNetworks((await res.json()) ?? []);
    else setError(await res.text());
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const create = async (e: FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    setSuccess(null);
    try {
      const res = await fetch(`${base}/networks`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(form),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      setSuccess(
        t(`Réseau « ${form.name} » créé.`, `Network “${form.name}” created.`)
      );
      setForm({ name: '', driver: 'bridge', internal: false, subnet: '' });
      await load();
      onChanged();
    } finally {
      setLoading(false);
    }
  };

  const remove = async (n: NetworkItem) => {
    if (!confirm(t(`Supprimer le réseau « ${n.name} » ?`, `Remove network “${n.name}”?`))) return;
    setError(null);
    setSuccess(null);
    const res = await fetch(`${base}/networks/${n.id}`, { method: 'DELETE' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    setSuccess(t(`Réseau « ${n.name} » supprimé.`, `Network “${n.name}” removed.`));
    await load();
    onChanged();
  };

  const prune = async () => {
    if (!confirm(t('Supprimer tous les réseaux non utilisés ?', 'Remove all unused networks?'))) return;
    setError(null);
    setSuccess(null);
    const res = await fetch(`${base}/networks/prune`, { method: 'POST' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    const data = await res.json();
    setSuccess(
      data.deleted?.length
        ? t(
            `${data.deleted.length} réseau(x) supprimé(s) : ${data.deleted.join(', ')}`,
            `${data.deleted.length} network(s) removed: ${data.deleted.join(', ')}`
          )
        : t('Aucun réseau inutilisé à supprimer.', 'No unused network to remove.')
    );
    await load();
    onChanged();
  };

  const networkQuery = search.trim().toLowerCase();
  const shownNetworks = networkQuery
    ? networks.filter((network) =>
        [
          network.id,
          network.name,
          network.driver,
          network.scope,
          ...(network.container_names ?? []),
        ]
          .join(' ')
          .toLowerCase()
          .includes(networkQuery)
      )
    : networks;

  return (
    <div className="space-y-6">
      <div className={cardCls}>
        <div className="flex items-center gap-2 mb-4">
          <Network className="w-4 h-4 text-orange-500" />
          <h2 className="text-sm font-semibold">{t('Nouveau réseau', 'New network')}</h2>
        </div>
        <form onSubmit={create} className="grid grid-cols-1 md:grid-cols-4 gap-4">
          <div>
            <label className={labelCls}>{t('Nom', 'Name')}</label>
            <input
              className={inputCls}
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder={t('ex: backend-net', 'e.g. backend-net')}
            />
          </div>
          <div>
            <label className={labelCls}>{t('Driver', 'Driver')}</label>
            <select
              className={inputCls}
              value={form.driver}
              onChange={(e) => setForm({ ...form, driver: e.target.value })}
            >
              <option value="bridge">bridge</option>
              <option value="macvlan">macvlan</option>
              <option value="ipvlan">ipvlan</option>
              <option value="overlay">overlay</option>
            </select>
          </div>
          <div>
            <label className={labelCls}>{t('Sous-réseau (optionnel)', 'Subnet (optional)')}</label>
            <input
              className={inputCls}
              value={form.subnet}
              onChange={(e) => setForm({ ...form, subnet: e.target.value })}
              placeholder="172.30.0.0/24"
            />
          </div>
          <label className="flex items-end gap-2 pb-2 text-sm text-ink-soft">
            <input
              type="checkbox"
              checked={form.internal}
              onChange={(e) => setForm({ ...form, internal: e.target.checked })}
              className="accent-orange-500"
            />
            {t('Réseau interne', 'Internal network')}
          </label>
          <div className="md:col-span-4">
            <button type="submit" disabled={!canWrite || loading || !form.name.trim()} className={primaryBtn}>
              <Plus className="w-4 h-4" />{' '}
              {loading ? t('Création...', 'Creating...') : t('Créer le réseau', 'Create network')}
            </button>
          </div>
        </form>
        {error && <ErrorNote message={error} onClose={() => setError(null)} />}
        {success && <SuccessNote message={success} />}
      </div>

      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <h2 className="text-sm font-semibold">
            {t('Réseaux ({n})', 'Networks ({n})', { n: networks.length })}
          </h2>
          <div className="flex items-center gap-2">
            <button onClick={load} className={ghostBtn} type="button">
              <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
            </button>
            <button
              onClick={prune}
              disabled={!canWrite}
              className="inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-red-500/10 text-red-400 hover:bg-red-500/20 text-sm font-medium transition-colors disabled:opacity-40"
            >
              <Trash2 className="w-4 h-4" /> {t('Supprimer les inutilisés', 'Remove unused')}
            </button>
          </div>
        </div>
        <div className="overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className={tableHead}>
              <tr>
                <th className="p-3">{t('Nom', 'Name')}</th>
                <th className="p-3">{t('Driver', 'Driver')}</th>
                <th className="p-3">{t('Portée', 'Scope')}</th>
                <th className="p-3">{t('Conteneurs', 'Containers')}</th>
                <th className="p-3">{t('État', 'State')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {shownNetworks.length === 0 && (
                <tr>
                  <td colSpan={6} className="p-4 text-center text-faint text-xs">
                    {networkQuery ? t('Aucun réseau ne correspond à la recherche.', 'No network matches the search.') : t('Aucun réseau.', 'No network.')}
                  </td>
                </tr>
              )}
              {shownNetworks.map((n) => (
                <tr key={n.id} className="hover:bg-panel/70">
                  <td className="p-3 font-medium">
                    {n.name}
                    {n.internal && (
                      <span className="ml-2 px-1.5 py-0.5 rounded text-[10px] bg-control text-muted">
                        {t('interne', 'internal')}
                      </span>
                    )}
                    {n.virtual && (
                      <span className="ml-2 px-1.5 py-0.5 rounded text-[10px] bg-orange-500/15 text-orange-400">
                        {t('mode réseau', 'network mode')}
                      </span>
                    )}
                  </td>
                  <td className="p-3 font-mono text-xs text-muted">{n.driver}</td>
                  <td className="p-3 text-xs text-muted">{n.scope}</td>
                  <td
                    className="p-3 text-xs text-ink-soft"
                    title={n.container_names?.length ? n.container_names.join('\n') : undefined}
                  >
                    {n.containers > 0 ? (
                      <span className="cursor-help underline decoration-dotted decoration-stone-600">
                        {n.containers}
                      </span>
                    ) : (
                      0
                    )}
                  </td>
                  <td className="p-3">
                    <span
                      className={`px-2 py-0.5 rounded-full text-xs ${
                        n.in_use
                          ? 'bg-emerald-500/15 text-emerald-500'
                          : 'bg-control text-muted'
                      }`}
                    >
                      {n.in_use ? t('utilisé', 'in use') : t('inutilisé', 'unused')}
                    </span>
                  </td>
                  <td className="p-3 text-right">
                    <button
                      onClick={() => remove(n)}
                      disabled={!canWrite || n.in_use || n.virtual}
                      title={
                        n.virtual
                          ? t('Mode réseau (non supprimable)', 'Network mode (cannot be removed)')
                          : n.in_use
                          ? t('Réseau utilisé par un conteneur', 'Network used by a container')
                          : t('Supprimer', 'Remove')
                      }
                      className={dangerBtn}
                    >
                      <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Images                                                             */
/* ------------------------------------------------------------------ */

interface ImageItem {
  id: string;
  short_id: string;
  tags: string[] | null;
  size: number;
  created: number;
  dangling: boolean;
  in_use: boolean;
  containers: number;
}

export function ImagesPanel({ onChanged, base, search = '', canWrite = false }: { onChanged: () => void; base: string; search?: string; canWrite?: boolean }) {
  const [images, setImages] = useState<ImageItem[]>([]);
  const [onlyUnused, setOnlyUnused] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const { t } = useI18n();

  const load = useCallback(async () => {
    const res = await fetch(`${base}/images`, { cache: 'no-store' });
    if (res.ok) setImages((await res.json()) ?? []);
    else setError(await res.text());
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const remove = async (img: ImageItem) => {
    const label = img.tags?.filter((t) => t !== '<none>:<none>').join(', ') || img.short_id;
    if (
      !confirm(
        t(
          `Supprimer l'image « ${label} » (${formatBytes(img.size)}) ?`,
          `Remove image “${label}” (${formatBytes(img.size)})?`
        )
      )
    )
      return;
    setError(null);
    setSuccess(null);
    const res = await fetch(`${base}/images/${encodeURIComponent(img.id)}`, { method: 'DELETE' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    setSuccess(t(`Image ${img.short_id} supprimée.`, `Image ${img.short_id} removed.`));
    await load();
    onChanged();
  };

  const prune = async () => {
    if (
      !confirm(
        t(
          'Supprimer toutes les images non utilisées (y compris intermédiaires) ?',
          'Remove all unused images (including intermediate layers)?'
        )
      )
    )
      return;
    setBusy(true);
    setError(null);
    setSuccess(null);
    const res = await fetch(`${base}/images/prune`, { method: 'POST' });
    if (!res.ok) {
      setError(await res.text());
      setBusy(false);
      return;
    }
    const data = await res.json();
    setSuccess(
      data.deleted?.length
        ? t(
            `${data.deleted.length} image(s) supprimée(s) — ${formatBytes(
              data.space_reclaimed || 0
            )} libérés.`,
            `${data.deleted.length} image(s) removed — ${formatBytes(
              data.space_reclaimed || 0
            )} reclaimed.`
          )
        : t('Aucune image inutilisée à supprimer.', 'No unused image to remove.')
    );
    await load();
    onChanged();
    setBusy(false);
  };

  const unused = images.filter((i) => !i.in_use);
  const unusedSize = unused.reduce((sum, i) => sum + i.size, 0);
  const imageQuery = search.trim().toLowerCase();
  const imageBase = onlyUnused ? unused : images;
  const shown = imageQuery
    ? imageBase.filter((image) =>
        [image.id, image.short_id, ...(image.tags ?? [])]
          .join(' ')
          .toLowerCase()
          .includes(imageQuery)
      )
    : imageBase;

  return (
    <div className={cardCls}>
      <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
        <div className="flex items-center gap-2">
          <Layers className="w-4 h-4 text-orange-500" />
          <h2 className="text-sm font-semibold">
            {t('Images ({n})', 'Images ({n})', { n: images.length })}
          </h2>
          <span className="px-2 py-0.5 rounded-full text-[10px] bg-control text-ink-soft">
            {t('{n} inutilisée(s) · {size}', '{n} unused · {size}', {
              n: unused.length,
              size: formatBytes(unusedSize),
            })}
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <label className="inline-flex items-center gap-2 text-xs text-ink-soft mr-1">
            <input
              type="checkbox"
              checked={onlyUnused}
              onChange={(e) => setOnlyUnused(e.target.checked)}
              className="accent-orange-500"
            />
            {t('Inutilisées seulement', 'Unused only')}
          </label>
          <button onClick={load} className={ghostBtn} type="button">
            <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
          </button>
          <button
            onClick={prune}
            disabled={!canWrite || busy || unused.length === 0}
            className="inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-red-500/10 text-red-400 hover:bg-red-500/20 text-sm font-medium disabled:opacity-40 transition-colors"
          >
            <Trash2 className="w-4 h-4" />{' '}
            {busy ? t('Suppression...', 'Removing...') : t('Supprimer les inutilisées', 'Remove unused')}
          </button>
        </div>
      </div>

      <div className="overflow-x-auto rounded-lg border border-line">
        <table className="w-full text-left text-sm">
          <thead className={tableHead}>
            <tr>
              <th className="p-3">{t('Image', 'Image')}</th>
              <th className="p-3">ID</th>
              <th className="p-3">{t('Taille', 'Size')}</th>
              <th className="p-3">{t('Créée', 'Created')}</th>
              <th className="p-3">{t('Utilisation', 'Usage')}</th>
              <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-line/60">
            {shown.length === 0 && (
              <tr>
                <td colSpan={6} className="p-4 text-center text-faint text-xs">
                  {imageQuery
                    ? t('Aucune image ne correspond à la recherche.', 'No image matches the search.')
                    : onlyUnused && images.length > 0
                      ? t(
                          `Aucune image inutilisée — ${images.length} image(s) active(s) conservée(s).`,
                          `No unused image — ${images.length} active image(s) kept.`
                        )
                      : t('Aucune image.', 'No image.')}
                </td>
              </tr>
            )}
            {shown.map((img) => {
              const tags = (img.tags || []).filter((t) => t !== '<none>:<none>');
              return (
                <tr key={img.id} className="hover:bg-panel/70">
                  <td className="p-3 font-mono text-xs text-ink">
                    {tags.length ? tags.join(', ') : <span className="text-faint">&lt;none&gt;</span>}
                    {img.dangling && (
                      <span className="ml-2 px-1.5 py-0.5 rounded text-[10px] bg-orange-500/15 text-orange-400">
                        dangling
                      </span>
                    )}
                  </td>
                  <td className="p-3 font-mono text-xs text-faint">{img.short_id}</td>
                  <td className="p-3 text-xs text-ink-soft">{formatBytes(img.size)}</td>
                  <td className="p-3 text-xs text-muted">
                    {img.created ? new Date(img.created * 1000).toLocaleDateString() : '—'}
                  </td>
                  <td className="p-3">
                    <span
                      className={`px-2 py-0.5 rounded-full text-xs ${
                        img.in_use
                          ? 'bg-emerald-500/15 text-emerald-500'
                          : 'bg-control text-muted'
                      }`}
                    >
                      {img.in_use ? t('utilisée', 'in use') : t('inutilisée', 'unused')}
                    </span>
                  </td>
                  <td className="p-3 text-right">
                    <button
                      onClick={() => remove(img)}
                      disabled={!canWrite || img.in_use}
                      title={
                        img.in_use
                          ? t(
                              'Image utilisée par un conteneur — supprimez d’abord le conteneur',
                              'Image used by a container — remove the container first'
                            )
                          : t('Supprimer', 'Remove')
                      }
                      className={dangerBtn}
                    >
                      <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {error && <ErrorNote message={error} onClose={() => setError(null)} />}
      {success && <SuccessNote message={success} />}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Volumes (container scratch data)                                   */
/* ------------------------------------------------------------------ */

interface VolumeItem {
  name: string;
  driver: string;
  mountpoint: string;
  created_at: string;
  size: number;
  ref_count: number;
  in_use: boolean;
  scope: string;
}

export function VolumesPanel({ onChanged, base, search = '', canWrite = false }: { onChanged: () => void; base: string; search?: string; canWrite?: boolean }) {
  const [volumes, setVolumes] = useState<VolumeItem[]>([]);
  const [name, setName] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const { t } = useI18n();

  const load = useCallback(async () => {
    const res = await fetch(`${base}/volumes`, { cache: 'no-store' });
    if (res.ok) setVolumes((await res.json()) ?? []);
    else setError(await res.text());
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const create = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSuccess(null);
    setBusy(true);
    try {
      const res = await fetch(`${base}/volumes`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: name.trim() }),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      setSuccess(t(`Volume « ${name} » créé.`, `Volume “${name}” created.`));
      setName('');
      await load();
      onChanged();
    } finally {
      setBusy(false);
    }
  };

  const remove = async (v: VolumeItem) => {
    if (
      !confirm(
        t(
          `Supprimer le volume « ${v.name} » (${formatBytes(v.size)}) ?\nLes données seront perdues.`,
          `Remove volume “${v.name}” (${formatBytes(v.size)})?\nData will be lost.`
        )
      )
    )
      return;
    setError(null);
    setSuccess(null);
    const res = await fetch(`${base}/volumes/${encodeURIComponent(v.name)}?force=true`, {
      method: 'DELETE',
    });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    setSuccess(t(`Volume « ${v.name} » supprimé.`, `Volume “${v.name}” removed.`));
    await load();
    onChanged();
  };

  const prune = async () => {
    if (
      !confirm(
        t(
          'Supprimer tous les volumes non utilisés ? Les données seront perdues.',
          'Remove all unused volumes? Data will be lost.'
        )
      )
    )
      return;
    setBusy(true);
    setError(null);
    setSuccess(null);
    const res = await fetch(`${base}/volumes/prune`, { method: 'POST' });
    if (!res.ok) {
      setError(await res.text());
      setBusy(false);
      return;
    }
    const data = await res.json();
    setSuccess(
      data.deleted?.length
        ? t(
            `${data.deleted.length} volume(s) supprimé(s) — ${formatBytes(
              data.space_reclaimed || 0
            )} libérés.`,
            `${data.deleted.length} volume(s) removed — ${formatBytes(
              data.space_reclaimed || 0
            )} reclaimed.`
          )
        : t('Aucun volume inutilisé à supprimer.', 'No unused volume to remove.')
    );
    await load();
    onChanged();
    setBusy(false);
  };

  const unused = volumes.filter((v) => !v.in_use);
  const unusedSize = unused.reduce((sum, v) => sum + v.size, 0);

  const volumeQuery = search.trim().toLowerCase();
  const shownVolumes = volumeQuery
    ? volumes.filter((volume) =>
        [volume.name, volume.driver, volume.mountpoint, volume.scope]
          .join(' ')
          .toLowerCase()
          .includes(volumeQuery)
      )
    : volumes;

  return (
    <div className="space-y-6">
      <div className={cardCls}>
        <div className="flex items-center gap-2 mb-4">
          <Database className="w-4 h-4 text-orange-500" />
          <h2 className="text-sm font-semibold">{t('Nouveau volume', 'New volume')}</h2>
        </div>
        <form onSubmit={create} className="flex flex-wrap items-end gap-3">
          <div className="flex-1 min-w-[220px]">
            <label className={labelCls}>{t('Nom', 'Name')}</label>
            <input
              className={inputCls}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t('ex: app-data', 'e.g. app-data')}
            />
          </div>
          <button type="submit" disabled={!canWrite || busy || !name.trim()} className={primaryBtn}>
            <Plus className="w-4 h-4" /> {t('Créer le volume', 'Create volume')}
          </button>
        </form>
        {error && <ErrorNote message={error} onClose={() => setError(null)} />}
      </div>

      <div className={cardCls}>
        <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold">
              {t('Volumes ({n})', 'Volumes ({n})', { n: volumes.length })}
            </h2>
            <span className="px-2 py-0.5 rounded-full text-[10px] bg-control text-ink-soft">
              {t('{n} non utilisé(s) · {size}', '{n} unused · {size}', {
                n: unused.length,
                size: formatBytes(unusedSize),
              })}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <button onClick={load} className={ghostBtn} type="button">
              <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
            </button>
            <button
              onClick={prune}
              disabled={!canWrite || busy || unused.length === 0}
              className="inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-red-500/10 text-red-400 hover:bg-red-500/20 text-sm font-medium disabled:opacity-40 transition-colors"
            >
              <Trash2 className="w-4 h-4" /> {t('Supprimer les non utilisés', 'Remove unused')}
            </button>
          </div>
        </div>

        <div className="overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className={tableHead}>
              <tr>
                <th className="p-3">{t('Nom', 'Name')}</th>
                <th className="p-3">{t('Driver', 'Driver')}</th>
                <th className="p-3">{t('Taille', 'Size')}</th>
                <th className="p-3">{t('Montages', 'Mounts')}</th>
                <th className="p-3">{t('État', 'State')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {shownVolumes.length === 0 && (
                <tr>
                  <td colSpan={6} className="p-4 text-center text-faint text-xs">
                    {volumeQuery ? t('Aucun volume ne correspond à la recherche.', 'No volume matches the search.') : t('Aucun volume.', 'No volume.')}
                  </td>
                </tr>
              )}
              {shownVolumes.map((v) => (
                <tr key={v.name} className="hover:bg-panel/70">
                  <td className="p-3 font-medium font-mono text-xs">{v.name}</td>
                  <td className="p-3 font-mono text-xs text-muted">{v.driver}</td>
                  <td className="p-3 text-xs text-ink-soft">{formatBytes(v.size)}</td>
                  <td className="p-3 text-xs text-ink-soft">{v.ref_count}</td>
                  <td className="p-3">
                    <span
                      className={`px-2 py-0.5 rounded-full text-xs ${
                        v.in_use
                          ? 'bg-emerald-500/15 text-emerald-500'
                          : 'bg-control text-muted'
                      }`}
                    >
                      {v.in_use ? t('utilisé', 'in use') : t('inutilisé', 'unused')}
                    </span>
                  </td>
                  <td className="p-3 text-right">
                    <button
                      onClick={() => remove(v)}
                      disabled={!canWrite || v.in_use}
                      title={
                        v.in_use
                          ? t('Volume monté par un conteneur', 'Volume mounted by a container')
                          : t('Supprimer', 'Remove')
                      }
                      className={dangerBtn}
                    >
                      <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {success && <SuccessNote message={success} />}
      </div>
    </div>
  );
}
