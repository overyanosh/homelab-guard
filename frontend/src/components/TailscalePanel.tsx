import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  Copy,
  KeyRound,
  Lock,
  Network,
  Play,
  Plus,
  Pencil,
  RefreshCw,
  RotateCw,
  Save,
  Server,
  ShieldCheck,
  Square,
  Trash2,
  UserCheck,
  UserX,
  Wifi,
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

interface TailscaleContainerConfig {
  node_id: number;
  label: string;
  container_name: string;
  hostname: string;
}

interface TailscaleNode {
  id: number;
  name: string;
  kind?: string;
  capabilities?: string[];
  local?: boolean;
  online?: boolean;
}

const tailscaleNodeHasDocker = (node: TailscaleNode) =>
  node.kind === 'docker' || (node.capabilities ?? []).includes('docker');

interface TailscaleConfig {
  tailnet: string;
  containers: TailscaleContainerConfig[];
  container_name?: string;
  has_api_key: boolean;
}

interface TsDevice {
  id: string;
  nodeId: string;
  name: string;
  hostname: string;
  os: string;
  user: string;
  addresses: string[];
  tags?: string[];
  authorized: boolean;
  connectedToControl: boolean;
  keyExpiryDisabled: boolean;
  lastSeen: string;
  created: string;
  expires: string;
  clientVersion: string;
  advertisedRoutes?: string[];
  enabledRoutes?: string[];
}

interface TsContainerStatus {
  config: TailscaleContainerConfig;
  node_id: number;
  node_name: string;
  label: string;
  container_name: string;
  hostname: string;
  name?: string;
  image?: string;
  status?: string;
  running?: boolean;
  started_at?: string;
  restart_policy?: string;
  network_mode?: string;
  ts_env?: Record<string, string>;
  error?: string;
}

interface TsStatus {
  config: { tailnet: string; containers?: TailscaleContainerConfig[]; container_name?: string };
  devices: TsDevice[];
  containers?: TsContainerStatus[];
  container?: TsContainerStatus;
  container_error?: string;
  api_error?: string;
}

interface TsKey {
  id: string;
  keyType: string;
  description: string;
  created: string;
  expires: string;
  expirySeconds: number;
  reusable: boolean;
  ephemeral: boolean;
  preauthorized: boolean;
  scopes?: string[];
}

interface TsDNS {
  nameservers?: string[];
  search_paths?: string[];
  split_dns?: Record<string, string[]>;
  magic_dns?: boolean;
  override_local_dns?: boolean;
}

interface CreatedKey extends TsKey {
  key: string;
}

function shortDate(value?: string) {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString();
}

function hostnameForLabel(label: string) {
  const slug = label
    .toLowerCase()
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return `homelab-guard-${slug || 'node'}`;
}

function routeSet(device: TsDevice) {
  return new Set(device.enabledRoutes ?? []);
}

function advertisedRoutes(device: TsDevice) {
  return new Set(device.advertisedRoutes ?? []);
}

function hasExitNode(device: TsDevice) {
  const routes = routeSet(device);
  return routes.has('0.0.0.0/0') || routes.has('::/0');
}

function exitNodeAdvertised(device: TsDevice) {
  const routes = advertisedRoutes(device);
  return routes.has('0.0.0.0/0') || routes.has('::/0');
}

export function TailscalePanel({ isAdmin, view }: { isAdmin: boolean; view: 'info' | 'settings' }) {
  const { t } = useI18n();
  const [status, setStatus] = useState<TsStatus | null>(null);
  const [config, setConfig] = useState<TailscaleConfig | null>(null);
  const [keys, setKeys] = useState<TsKey[]>([]);
  const [acl, setAcl] = useState('');
  const [dns, setDns] = useState<TsDNS | null>(null);
  const [form, setForm] = useState({
    tailnet: '-',
    containers: [
      { node_id: 0, label: 'NAS', container_name: 'homelab-guard-tailscale', hostname: 'homelab-guard-node-a' },
    ] as TailscaleContainerConfig[],
    api_key: '',
  });
  const [nodes, setNodes] = useState<TailscaleNode[]>([]);
  const [createKey, setCreateKey] = useState({
    description: 'guard-generated',
    expiry_hours: 24,
    reusable: false,
    ephemeral: false,
    preauthorized: true,
    tags: '',
  });
  const [createdKey, setCreatedKey] = useState<CreatedKey | null>(null);
  const [dnsForm, setDnsForm] = useState({ domain: '', nameservers: '' });
  const [dnsConfig, setDnsConfig] = useState({
    nameservers: '',
    search_paths: '',
    magic_dns: true,
    override_local_dns: false,
  });
  const [aclEtag, setAclEtag] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = async () => {
    setLoading(true);
    try {
      const statusRes = await fetch('/api/tailscale/status', { cache: 'no-store' });
      if (!statusRes.ok) throw new Error(await statusRes.text());
      setStatus((await statusRes.json()) as TsStatus);
      if (view === 'info') {
        const [keysRes, aclRes, dnsRes] = await Promise.all([
          fetch('/api/tailscale/keys', { cache: 'no-store' }),
          fetch('/api/tailscale/acl', { cache: 'no-store' }),
          fetch('/api/tailscale/dns', { cache: 'no-store' }),
        ]);
        if (keysRes.ok) setKeys((await keysRes.json()) as TsKey[]);
        if (aclRes.ok) {
          setAcl(await aclRes.text());
          setAclEtag(aclRes.headers.get('etag') || '');
        }
        if (dnsRes.ok) setDns((await dnsRes.json()) as TsDNS);
      } else {
        const [configRes, nodesRes, dnsRes] = await Promise.all([
          fetch('/api/tailscale/config', { cache: 'no-store' }),
          fetch('/api/nodes', { cache: 'no-store' }),
          fetch('/api/tailscale/dns', { cache: 'no-store' }),
        ]);
        if (!configRes.ok) throw new Error(await configRes.text());
        const cfg = (await configRes.json()) as TailscaleConfig;
        setConfig(cfg);
        if (nodesRes.ok) setNodes(((await nodesRes.json()) ?? []) as TailscaleNode[]);
        const containers = cfg.containers?.length
          ? cfg.containers
          : [
              {
                node_id: 0,
                label: 'NAS',
                container_name: cfg.container_name || 'homelab-guard-tailscale',
                hostname: 'homelab-guard-node-a',
              },
            ];
        setForm({ tailnet: cfg.tailnet, containers, api_key: '' });
        if (dnsRes.ok) {
          const current = (await dnsRes.json()) as TsDNS;
          setDns(current);
          setDnsConfig({
            nameservers: (current.nameservers ?? []).join(', '),
            search_paths: (current.search_paths ?? []).join(', '),
            magic_dns: current.magic_dns ?? true,
            override_local_dns: current.override_local_dns ?? false,
          });
          const entries = Object.entries(current.split_dns ?? {});
          if (entries.length) {
            const [domain, servers] = entries[0];
            setDnsForm({ domain, nameservers: servers.join(', ') });
          }
        }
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

  const applySplitDNS = async () => {
    const domain = dnsForm.domain.trim();
    const nameservers = dnsForm.nameservers
      .split(',')
      .map((x) => x.trim())
      .filter(Boolean);
    if (!domain || nameservers.length === 0) {
      setError(t('Renseignez un domaine et au moins un serveur DNS.', 'Enter a domain and at least one DNS server.'));
      return;
    }
    setBusy('split-dns');
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/tailscale/dns/split', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domain, nameservers }),
      });
      if (!res.ok) throw new Error(await res.text());
      setDns((await res.json()) as TsDNS);
      setMessage(t('Split DNS Tailscale appliqué.', 'Tailscale split DNS applied.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const updateContainer = (index: number, patch: Partial<TailscaleContainerConfig>) => {
    setForm((prev) => ({
      ...prev,
      containers: prev.containers.map((item, i) => (i === index ? { ...item, ...patch } : item)),
    }));
  };

  const setContainerNode = (index: number, nodeID: number) => {
    const node = nodes.find((n) => (nodeID === 0 ? n.local : n.id === nodeID));
    const label = nodeID === 0 ? 'NAS' : node?.name || `Node ${nodeID}`;
    setForm((prev) => {
      const current = prev.containers[index];
      const autoHostname = current.hostname === hostnameForLabel(current.label);
      return {
        ...prev,
        containers: prev.containers.map((item, i) =>
          i === index
            ? {
                ...item,
                node_id: nodeID,
                label,
                hostname: autoHostname ? hostnameForLabel(label) : item.hostname,
              }
            : item
        ),
      };
    });
  };

  const addContainer = () => {
    setForm((prev) => {
      const used = new Set(prev.containers.map((item) => item.node_id));
      const remote = nodes.find((n) => !n.local && tailscaleNodeHasDocker(n) && !used.has(n.id));
      const local = nodes.find((n) => n.local);
      const nodeID = remote ? remote.id : 0;
      const label = remote?.name || (local ? 'NAS' : 'Nouveau nœud');
      let hostname = hostnameForLabel(label);
      let suffix = 2;
      while (prev.containers.some((item) => item.hostname === hostname)) {
        hostname = `${hostnameForLabel(label)}-${suffix++}`;
      }
      return {
        ...prev,
        containers: [
          ...prev.containers,
          { node_id: nodeID, label, container_name: 'homelab-guard-tailscale', hostname },
        ],
      };
    });
  };

  const removeContainer = (index: number) => {
    setForm((prev) => ({
      ...prev,
      containers: prev.containers.filter((_, i) => i !== index),
    }));
  };

  const saveConfig = async () => {
    setSaving(true);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/tailscale/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(form),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Configuration Tailscale enregistrée.', 'Tailscale configuration saved.'));
      setForm((prev) => ({ ...prev, api_key: '' }));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setSaving(false);
    }
  };

  const test = async () => {
    setTesting(true);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/tailscale/test', { method: 'POST' });
      const text = await res.text();
      if (!res.ok) throw new Error(text);
      const data = JSON.parse(text);
      setMessage(Object.entries(data).map(([k, v]) => `${k}: ${String(v)}`).join(' · '));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setTesting(false);
    }
  };

  const setRoutes = async (device: TsDevice, routes: string[]) => {
    setBusy(`routes:${device.id}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/tailscale/devices/${device.id}/routes`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ routes }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Routes Tailscale mises à jour.', 'Tailscale routes updated.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const approveAllRoutes = (device: TsDevice) => {
    const routes = Array.from(advertisedRoutes(device));
    if (routes.length) setRoutes(device, routes);
  };

  const toggleExitNode = (device: TsDevice) => {
    const routes = routeSet(device);
    if (hasExitNode(device)) {
      setRoutes(device, Array.from(routes).filter((r) => r !== '0.0.0.0/0' && r !== '::/0'));
    } else {
      setRoutes(device, Array.from(new Set([...routes, '0.0.0.0/0', '::/0'])));
    }
  };

  const setAuthorized = async (device: TsDevice, authorized: boolean) => {
    setBusy(`auth:${device.id}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/tailscale/devices/${device.id}/authorized`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ authorized }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(
        authorized
          ? t('Appareil autorisé.', 'Device authorized.')
          : t('Appareil désautorisé.', 'Device deauthorized.')
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const setKeyExpiry = async (device: TsDevice, disabled: boolean) => {
    setBusy(`key:${device.id}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/tailscale/devices/${device.id}/key`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ key_expiry_disabled: disabled }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(
        disabled
          ? t('Expiration de clé désactivée.', 'Key expiry disabled.')
          : t('Expiration de clé réactivée.', 'Key expiry re-enabled.')
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const renameDevice = async (device: TsDevice) => {
    const name = prompt(
      t('Nouveau nom Tailscale :', 'New Tailscale name:'),
      device.hostname || device.name
    );
    if (!name || name.trim() === (device.hostname || '')) return;
    setBusy(`rename:${device.id}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/tailscale/devices/${device.id}/name`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: name.trim() }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Appareil renommé.', 'Device renamed.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const deleteDevice = async (device: TsDevice) => {
    if (
      !confirm(
        t(
          `Supprimer définitivement ${device.hostname || device.name} du tailnet ?`,
          `Permanently delete ${device.hostname || device.name} from the tailnet?`
        )
      )
    )
      return;
    setBusy(`delete:${device.id}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/tailscale/devices/${device.id}`, { method: 'DELETE' });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Appareil supprimé du tailnet.', 'Device removed from the tailnet.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const saveACL = async () => {
    setBusy('acl');
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/tailscale/acl', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ acl, etag: aclEtag }),
      });
      if (!res.ok) throw new Error(await res.text());
      const data = (await res.json()) as { etag?: string };
      if (data.etag) setAclEtag(data.etag);
      setMessage(t('ACL Tailscale enregistrée.', 'Tailscale ACL saved.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const saveDNSConfig = async () => {
    setBusy('dns-config');
    setMessage(null);
    setError(null);
    try {
      const split = (value: string) =>
        value
          .split(',')
          .map((x) => x.trim())
          .filter(Boolean);
      const res = await fetch('/api/tailscale/dns', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          nameservers: split(dnsConfig.nameservers),
          search_paths: split(dnsConfig.search_paths),
          magic_dns: dnsConfig.magic_dns,
          override_local_dns: dnsConfig.override_local_dns,
        }),
      });
      if (!res.ok) throw new Error(await res.text());
      setDns((await res.json()) as TsDNS);
      setMessage(t('DNS Tailscale enregistré.', 'Tailscale DNS saved.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const containerAction = async (action: 'start' | 'stop' | 'restart', target?: TailscaleContainerConfig) => {
    const label = target?.label || '';
    setBusy(`container:${label}:${action}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/tailscale/container/${action}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          node_id: target?.node_id ?? 0,
          container_name: target?.container_name ?? '',
        }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(
        target
          ? t(`Conteneur Tailscale ${label} : ${action}.`, `Tailscale container ${label}: ${action}.`)
          : t(`Conteneur Tailscale : ${action}.`, `Tailscale container: ${action}.`)
      );
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const createAuthKey = async (e: FormEvent) => {
    e.preventDefault();
    setBusy('create-key');
    setMessage(null);
    setError(null);
    setCreatedKey(null);
    try {
      const res = await fetch('/api/tailscale/keys', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          description: createKey.description,
          expiry_seconds: createKey.expiry_hours * 3600,
          reusable: createKey.reusable,
          ephemeral: createKey.ephemeral,
          preauthorized: createKey.preauthorized,
          tags: createKey.tags.split(',').map((x) => x.trim()).filter(Boolean),
        }),
      });
      if (!res.ok) throw new Error(await res.text());
      setCreatedKey((await res.json()) as CreatedKey);
      setMessage(t('Clé d’authentification créée. Copiez-la maintenant.', 'Auth key created. Copy it now.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const revokeKey = async (key: TsKey) => {
    if (!confirm(t(`Révoquer la clé ${key.description || key.id} ?`, `Revoke key ${key.description || key.id}?`))) return;
    setBusy(`key:${key.id}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch(`/api/tailscale/keys/${key.id}`, { method: 'DELETE' });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Clé révoquée.', 'Key revoked.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const copyCreatedKey = async () => {
    if (!createdKey) return;
    try {
      await navigator.clipboard.writeText(createdKey.key);
      setMessage(t('Clé copiée.', 'Key copied.'));
    } catch {
      setError(t('Copie impossible : sélectionnez la clé manuellement.', 'Copy failed: select the key manually.'));
    }
  };

  if (!isAdmin) {
    const readOnlyDevices = status?.devices ?? [];
    return (
      <div className="space-y-4">
        <div className="rounded-lg border border-amber-500/40 bg-amber-950/30 p-3 text-sm text-amber-200">
          <div className="flex items-center gap-2">
            <Lock className="w-4 h-4" />
            <span>
              {t(
                'Lecture seule : l’état Tailscale est visible, les modifications sont réservées aux administrateurs.',
                'Read-only: Tailscale state is visible, changes are restricted to administrators.'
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
        ) : (
          <>
            <div className={cardCls}>
              <h3 className="mb-3 text-sm font-semibold">{t('Configuration Tailscale', 'Tailscale configuration')}</h3>
              <dl className="grid grid-cols-1 gap-2 text-sm md:grid-cols-2">
                <div><dt className="text-xs text-faint">Tailnet</dt><dd className="font-mono text-xs">{config?.tailnet || status?.config?.tailnet || '—'}</dd></div>
                <div><dt className="text-xs text-faint">Clé API</dt><dd className="text-xs">{config ? (config.has_api_key ? t('configurée', 'configured') : t('absente', 'not set')) : '—'}</dd></div>
                <div><dt className="text-xs text-faint">Conteneurs gérés</dt><dd className="text-xs">{String((config?.containers ?? status?.config?.containers ?? []).length)}</dd></div>
                <div><dt className="text-xs text-faint">MagicDNS</dt><dd className="text-xs">{dns?.magic_dns ? t('activé', 'enabled') : t('désactivé', 'disabled')}</dd></div>
              </dl>
            </div>
            <div className={cardCls}>
              <h3 className="mb-3 text-sm font-semibold">{t('Appareils du tailnet', 'Tailnet devices')}</h3>
              {readOnlyDevices.length === 0 ? (
                <p className="text-xs text-faint">{t('Aucun appareil visible.', 'No device visible.')}</p>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead className="border-b border-line text-faint">
                      <tr><th className="py-2 pr-3">Nom</th><th className="py-2 pr-3">Adresses</th><th className="py-2 pr-3">OS</th><th className="py-2">État</th></tr>
                    </thead>
                    <tbody className="divide-y divide-line/60">
                      {readOnlyDevices.map((device) => (
                        <tr key={device.id}>
                          <td className="py-2 pr-3">{device.name || device.hostname || '—'}</td>
                          <td className="py-2 pr-3 font-mono">{(device.addresses ?? []).join(', ') || '—'}</td>
                          <td className="py-2 pr-3">{device.os || '—'}</td>
                          <td className="py-2">{device.authorized ? t('autorisé', 'authorized') : t('non autorisé', 'unauthorized')} · {device.connectedToControl ? t('en ligne', 'online') : t('hors ligne', 'offline')}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </>
        )}
      </div>
    );
  }

  const devices = status?.devices ?? [];
  const containerStatuses: TsContainerStatus[] = status?.containers?.length
    ? status.containers
    : status?.container
      ? [status.container]
      : [];
  const managedHostnames = new Set(
    containerStatuses
      .map((item) => (item.hostname || item.ts_env?.TS_HOSTNAME || '').toLowerCase())
      .filter(Boolean)
  );
  const deviceForContainer = (item: TsContainerStatus) => {
    const hostname = (item.hostname || item.ts_env?.TS_HOSTNAME || '').toLowerCase();
    return devices.find((device) => device.hostname.toLowerCase() === hostname);
  };
  const isManagedDevice = (device: TsDevice) => managedHostnames.has(device.hostname.toLowerCase());
  const authKeys = keys.filter((k) => k.keyType === 'auth');
  const canAddContainer =
    form.containers.length === 0 ||
    !form.containers.some((item) => item.node_id === 0) ||
    nodes.some(
      (node) => !node.local && tailscaleNodeHasDocker(node) && !form.containers.some((item) => item.node_id === node.id)
    );

  if (view === 'settings') {
    return (
      <div className="space-y-6">
        <div className="flex justify-end">
          <button onClick={load} disabled={loading} className={ghostBtn}>
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} /> {t('Actualiser', 'Refresh')}
          </button>
        </div>
        {message && (
          <div className="flex items-start gap-2 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-3 text-sm text-emerald-300">
            <CheckCircle2 className="w-4 h-4 mt-0.5 shrink-0" /><pre className="whitespace-pre-wrap font-sans">{message}</pre>
          </div>
        )}
        {error && (
          <div className="flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
            <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" /><pre className="whitespace-pre-wrap font-sans">{error}</pre>
          </div>
        )}
        <div className={cardCls}>
          <div className="mb-4 flex items-center gap-2">
            <Network className="w-5 h-5 text-orange-500" />
            <h2 className="font-semibold text-ink">{t('Connexion Tailscale', 'Tailscale connection')}</h2>
          </div>
          <div className="grid grid-cols-1 gap-4">
            <div>
              <label className={labelCls}>{t('Tailnet', 'Tailnet')}</label>
              <input className={inputCls} value={form.tailnet} onChange={(e) => setForm({ ...form, tailnet: e.target.value })} placeholder="-" />
            </div>
            <div className="md:col-span-2">
              <label className={labelCls}>API Access Token</label>
              <input
                type="password"
                className={inputCls}
                value={form.api_key}
                onChange={(e) => setForm({ ...form, api_key: e.target.value })}
                placeholder={config?.has_api_key ? t('laisser vide pour conserver', 'leave blank to keep') : ''}
              />
              <p className="mt-1 text-[11px] text-faint">
                {t(
                  'Token API Tailscale avec accès au tailnet. Stocké chiffré dans Guard.',
                  'Tailscale API token with tailnet access. Stored encrypted in Guard.'
                )}
              </p>
            </div>
          </div>
          <div className="mt-4 flex flex-wrap gap-2">
            <button onClick={saveConfig} disabled={saving} className={primaryBtn}>
              <Save className="w-4 h-4" /> {saving ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
            </button>
            <button onClick={test} disabled={testing} className={ghostBtn}>
              <ShieldCheck className="w-4 h-4" /> {testing ? t('Test...', 'Testing...') : t('Tester', 'Test')}
            </button>
          </div>
        </div>
        <div className={cardCls}>
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Server className="w-5 h-5 text-orange-500" />
              <h2 className="font-semibold text-ink">{t('Conteneurs Tailscale', 'Tailscale containers')}</h2>
            </div>
            <button onClick={addContainer} disabled={!canAddContainer} className={ghostBtn}>
              <Plus className="w-4 h-4" /> {t('Ajouter un nœud', 'Add a node')}
            </button>
          </div>
          <div className="space-y-3">
            {form.containers.map((item, index) => (
              <div key={`${index}-${item.node_id}-${item.container_name}`} className="rounded-lg border border-line bg-app/40 p-3">
                <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                  <div>
                    <label className={labelCls}>{t('Nœud', 'Node')}</label>
                    <select
                      className={inputCls}
                      value={item.node_id}
                      onChange={(e) => setContainerNode(index, Number(e.target.value))}
                    >
                      <option value={0}>NAS (local)</option>
                      {nodes
                        .filter((n) => !n.local && tailscaleNodeHasDocker(n))
                        .map((n) => (
                          <option key={n.id} value={n.id}>
                            {n.name}
                            {n.online === false ? ` — ${t('hors ligne', 'offline')}` : ''}
                          </option>
                        ))}
                      {item.node_id !== 0 && !nodes.some((n) => n.id === item.node_id) && (
                        <option value={item.node_id}>Node {item.node_id}</option>
                      )}
                    </select>
                  </div>
                  <div>
                    <label className={labelCls}>{t('Nom affiché', 'Display name')}</label>
                    <input
                      className={inputCls}
                      value={item.label}
                      onChange={(e) => updateContainer(index, { label: e.target.value })}
                      placeholder="Dockerbay"
                    />
                  </div>
                  <div>
                    <label className={labelCls}>{t('Nom du conteneur', 'Container name')}</label>
                    <input
                      className={inputCls}
                      value={item.container_name}
                      onChange={(e) => updateContainer(index, { container_name: e.target.value })}
                      placeholder="homelab-guard-tailscale"
                    />
                  </div>
                  <div>
                    <label className={labelCls}>{t('Hostname Tailscale', 'Tailscale hostname')}</label>
                    <input
                      className={inputCls}
                      value={item.hostname}
                      onChange={(e) => updateContainer(index, { hostname: e.target.value })}
                      placeholder="homelab-guard-node-b"
                    />
                  </div>
                </div>
                <div className="mt-2 flex justify-end">
                  <button
                    onClick={() => removeContainer(index)}
                    disabled={form.containers.length <= 1}
                    className="inline-flex items-center gap-2 rounded-md border border-red-500/30 px-3 py-1.5 text-xs text-red-300 transition-colors hover:bg-red-950/30 disabled:opacity-40"
                  >
                    <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                  </button>
                </div>
              </div>
            ))}
          </div>
          <p className="mt-3 text-[11px] text-faint">
            {t(
              'Un conteneur Tailscale par nœud. Le hostname doit correspondre au TS_HOSTNAME du conteneur pour associer le bon appareil Tailscale.',
              'One Tailscale container per node. The hostname must match the container TS_HOSTNAME to associate the right Tailscale device.'
            )}
          </p>
        </div>
        <div className={cardCls}>
          <div className="mb-3 flex items-center gap-2">
            <Wifi className="w-5 h-5 text-orange-500" />
            <h2 className="font-semibold text-ink">{t('DNS Tailscale', 'Tailscale DNS')}</h2>
          </div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div>
              <label className={labelCls}>{t('Serveurs DNS globaux', 'Global DNS servers')}</label>
              <input
                className={inputCls}
                value={dnsConfig.nameservers}
                onChange={(e) => setDnsConfig({ ...dnsConfig, nameservers: e.target.value })}
                placeholder="2a07:a8c0::c3:9dab"
              />
            </div>
            <div>
              <label className={labelCls}>{t('Domaines de recherche', 'Search paths')}</label>
              <input
                className={inputCls}
                value={dnsConfig.search_paths}
                onChange={(e) => setDnsConfig({ ...dnsConfig, search_paths: e.target.value })}
                placeholder="example.com"
              />
            </div>
          </div>
          <div className="mt-3 flex flex-wrap gap-4">
            <label className="flex items-center gap-2 text-xs text-ink-soft">
              <input
                type="checkbox"
                checked={dnsConfig.magic_dns}
                onChange={(e) => setDnsConfig({ ...dnsConfig, magic_dns: e.target.checked })}
                className="accent-orange-500"
              />
              MagicDNS
            </label>
            <label className="flex items-center gap-2 text-xs text-ink-soft">
              <input
                type="checkbox"
                checked={dnsConfig.override_local_dns}
                onChange={(e) => setDnsConfig({ ...dnsConfig, override_local_dns: e.target.checked })}
                className="accent-orange-500"
              />
              {t('Remplacer le DNS local', 'Override local DNS')}
            </label>
          </div>
          <div className="mt-3">
            <button onClick={saveDNSConfig} disabled={busy === 'dns-config'} className={primaryBtn}>
              <Save className="w-4 h-4" /> {busy === 'dns-config' ? t('Enregistrement...', 'Saving...') : t('Enregistrer le DNS', 'Save DNS')}
            </button>
          </div>
        </div>
        <div className={cardCls}>
          <div className="mb-3 flex items-center gap-2">
            <Wifi className="w-5 h-5 text-orange-500" />
            <h2 className="font-semibold text-ink">{t('DNS interne (split DNS)', 'Internal DNS (split DNS)')}</h2>
          </div>
          <p className="mb-3 text-[11px] text-faint">
            {t(
              'Envoie les noms d’un domaine aux DNS AdGuard pour les clients Tailscale. Exemple : example.com → 192.0.2.20.',
              'Routes a domain to AdGuard DNS for Tailscale clients. Example: example.com → 192.0.2.20.'
            )}
          </p>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div>
              <label className={labelCls}>{t('Domaine', 'Domain')}</label>
              <input className={inputCls} value={dnsForm.domain} onChange={(e) => setDnsForm({ ...dnsForm, domain: e.target.value })} placeholder="example.com" />
            </div>
            <div>
              <label className={labelCls}>{t('Serveurs DNS', 'DNS servers')}</label>
              <input className={inputCls} value={dnsForm.nameservers} onChange={(e) => setDnsForm({ ...dnsForm, nameservers: e.target.value })} placeholder="192.0.2.20" />
            </div>
          </div>
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <button onClick={applySplitDNS} disabled={busy === 'split-dns' || !dnsForm.domain.trim() || !dnsForm.nameservers.trim()} className={primaryBtn}>
              <Save className="w-4 h-4" /> {busy === 'split-dns' ? t('Application...', 'Applying...') : t('Appliquer le split DNS', 'Apply split DNS')}
            </button>
            {dns?.split_dns && Object.keys(dns.split_dns).length > 0 && (
              <span className="font-mono text-[11px] text-faint">
                {Object.entries(dns.split_dns).map(([domain, servers]) => `${domain} → ${servers.join(', ')}`).join(' · ')}
              </span>
            )}
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">{t('Tailscale', 'Tailscale')}</h1>
          <p className="mt-1 text-xs text-faint">
            {status?.config?.tailnet || '-'} · {devices.length} {t('appareils', 'devices')} ·{' '}
            {devices.filter((d) => d.connectedToControl).length} {t('en ligne', 'online')}
          </p>
        </div>
        <button onClick={load} disabled={loading} className={ghostBtn}>
          <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} /> {t('Actualiser', 'Refresh')}
        </button>
      </div>

      {message && (
        <div className="flex items-start gap-2 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-3 text-sm text-emerald-300">
          <CheckCircle2 className="w-4 h-4 mt-0.5 shrink-0" /><pre className="whitespace-pre-wrap font-sans">{message}</pre>
        </div>
      )}
      {error && (
        <div className="flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" /><pre className="whitespace-pre-wrap font-sans">{error}</pre>
        </div>
      )}
      {status?.api_error && (
        <div className="flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-950/20 p-3 text-sm text-amber-300">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" /><pre className="whitespace-pre-wrap font-sans">{status.api_error}</pre>
        </div>
      )}

      {containerStatuses.map((item) => {
        const device = deviceForContainer(item);
        const running = Boolean(item.running);
        const busyPrefix = `container:${item.label}:`;
        return (
          <div key={`${item.node_id}-${item.container_name}`} className={cardCls}>
            <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Server className="w-5 h-5 text-orange-500" />
                <div>
                  <h2 className="font-semibold text-ink">{item.label}</h2>
                  <p className="mt-0.5 text-[11px] text-faint">
                    {item.node_name} · <span className="font-mono">{item.container_name}</span> · <span className="font-mono">{item.hostname}</span>
                  </p>
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  onClick={() => containerAction('start', item.config)}
                  disabled={Boolean(item.error) || running || busy === `${busyPrefix}start`}
                  className={ghostBtn}
                >
                  <Play className="w-4 h-4" /> {t('Démarrer', 'Start')}
                </button>
                <button
                  onClick={() => containerAction('stop', item.config)}
                  disabled={!running || busy === `${busyPrefix}stop`}
                  className={ghostBtn}
                >
                  <Square className="w-4 h-4" /> {t('Arrêter', 'Stop')}
                </button>
                <button
                  onClick={() => containerAction('restart', item.config)}
                  disabled={Boolean(item.error) || busy === `${busyPrefix}restart`}
                  className={ghostBtn}
                >
                  <RotateCw className="w-4 h-4" /> {t('Redémarrer', 'Restart')}
                </button>
              </div>
            </div>
            {item.error ? (
              <div className="flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
                <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
                <pre className="whitespace-pre-wrap font-sans">{item.error}</pre>
              </div>
            ) : (
              <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3 text-sm">
                <div><span className="text-faint">{t('État', 'State')} : </span>{item.status || '—'}</div>
                <div><span className="text-faint">{t('Image', 'Image')} : </span><span className="font-mono text-xs">{item.image || '—'}</span></div>
                <div><span className="text-faint">{t('IP', 'IP')} : </span><span className="font-mono text-xs">{device?.addresses?.join(', ') || '—'}</span></div>
                <div><span className="text-faint">{t('Nom', 'Name')} : </span><span className="font-mono text-xs">{device?.name || item.hostname || '—'}</span></div>
                <div className="md:col-span-2"><span className="text-faint">{t('Routes', 'Routes')} : </span><span className="font-mono text-xs">{(device?.enabledRoutes || []).join(', ') || '—'}</span></div>
                <div><span className="text-faint">{t('Exit node', 'Exit node')} : </span>{device && hasExitNode(device) ? '✅' : '—'}</div>
                <div><span className="text-faint">{t('Expiration', 'Expiry')} : </span>{device?.keyExpiryDisabled ? t('désactivée', 'disabled') : shortDate(device?.expires)}</div>
              </div>
            )}
          </div>
        );
      })}
      {containerStatuses.length === 0 && (
        <div className={cardCls}>
          <p className="text-sm text-faint">
            {status?.container_error || t('Aucun conteneur Tailscale géré.', 'No managed Tailscale container.')}
          </p>
        </div>
      )}

      <div className={cardCls}>
        <h2 className="mb-3 font-semibold text-ink">{t('Appareils', 'Devices')}</h2>
        <div className="overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-line text-muted">
              <tr>
                <th className="p-3">{t('Appareil', 'Device')}</th>
                <th className="p-3">OS</th>
                <th className="p-3">{t('État', 'State')}</th>
                <th className="p-3">IP</th>
                <th className="p-3">{t('Routes', 'Routes')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {devices.map((device) => {
                const routes = routeSet(device);
                const advertised = advertisedRoutes(device);
                const canApprove = Array.from(advertised).some((r) => !routes.has(r));
                return (
                  <tr key={device.id} className="align-top hover:bg-panel/70">
                    <td className="p-3">
                      <div className="font-medium text-ink">{device.hostname || device.name}</div>
                      <div className="font-mono text-[10px] text-faint">{device.name}</div>
                      {!!device.tags?.length && (
                        <div className="mt-1 flex flex-wrap gap-1">
                          {device.tags.map((tag) => (
                            <span key={tag} className="rounded border border-sky-500/30 bg-sky-500/15 px-1.5 py-0.5 text-[10px] text-sky-300">{tag}</span>
                          ))}
                        </div>
                      )}
                    </td>
                    <td className="p-3 text-xs capitalize text-ink-soft">{device.os}</td>
                    <td className="p-3">
                      <span className={`inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px] ${device.connectedToControl ? 'bg-emerald-500/15 text-emerald-400' : 'bg-control text-muted'}`}>
                        <Wifi className="w-3 h-3" /> {device.connectedToControl ? t('en ligne', 'online') : t('hors ligne', 'offline')}
                      </span>
                      <div className="mt-1 text-[10px] text-faint">{shortDate(device.lastSeen)}</div>
                      {!device.authorized && (
                        <div className="mt-1 inline-flex rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">
                          {t('non autorisé', 'unauthorized')}
                        </div>
                      )}
                    </td>
                    <td className="p-3 font-mono text-[11px] text-ink-soft">{device.addresses?.join(', ')}</td>
                    <td className="p-3">
                      <div className="flex flex-wrap gap-1">
                        {Array.from(routes).map((route) => (
                          <span key={route} className="rounded border border-orange-500/30 bg-orange-500/10 px-1.5 py-0.5 font-mono text-[10px] text-orange-300">{route}</span>
                        ))}
                        {routes.size === 0 && <span className="text-[11px] text-faint">—</span>}
                      </div>
                    </td>
                    <td className="p-3 text-right">
                      <div className="inline-flex flex-wrap justify-end gap-1.5">
                        {!isManagedDevice(device) && (
                          <button
                            onClick={() => setAuthorized(device, !device.authorized)}
                            disabled={busy === `auth:${device.id}`}
                            className={ghostBtn}
                          >
                            {device.authorized ? <UserX className="w-3.5 h-3.5" /> : <UserCheck className="w-3.5 h-3.5" />}
                            {device.authorized ? t('Désautoriser', 'Deauthorize') : t('Autoriser', 'Authorize')}
                          </button>
                        )}
                        <button onClick={() => renameDevice(device)} disabled={busy === `rename:${device.id}`} className={ghostBtn}>
                          <Pencil className="w-3.5 h-3.5" /> {t('Renommer', 'Rename')}
                        </button>
                        <button
                          onClick={() => setKeyExpiry(device, !device.keyExpiryDisabled)}
                          disabled={busy === `key:${device.id}`}
                          className={ghostBtn}
                        >
                          <KeyRound className="w-3.5 h-3.5" />
                          {device.keyExpiryDisabled ? t('Activer expiration', 'Enable expiry') : t('Désactiver expiration', 'Disable expiry')}
                        </button>
                        {!isManagedDevice(device) && (
                          <button onClick={() => deleteDevice(device)} disabled={busy === `delete:${device.id}`} className={ghostBtn}>
                            <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Delete')}
                          </button>
                        )}
                        {canApprove && (
                          <button onClick={() => approveAllRoutes(device)} disabled={busy === `routes:${device.id}`} className={ghostBtn}>
                            <CheckCircle2 className="w-3.5 h-3.5" /> {t('Approuver', 'Approve')}
                          </button>
                        )}
                        {exitNodeAdvertised(device) && (
                          <button onClick={() => toggleExitNode(device)} disabled={busy === `routes:${device.id}`} className={ghostBtn}>
                            <Network className="w-3.5 h-3.5" /> {hasExitNode(device) ? t('Retirer exit', 'Remove exit') : t('Activer exit', 'Enable exit')}
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      <div className={cardCls}>
        <div className="mb-4 flex items-center gap-2">
          <KeyRound className="w-5 h-5 text-orange-500" />
          <h2 className="font-semibold text-ink">{t('Clés d’authentification', 'Auth keys')}</h2>
        </div>
        <form onSubmit={createAuthKey} className="grid grid-cols-1 md:grid-cols-4 gap-3">
          <div className="md:col-span-2">
            <label className={labelCls}>{t('Description', 'Description')}</label>
            <input className={inputCls} value={createKey.description} onChange={(e) => setCreateKey({ ...createKey, description: e.target.value })} />
          </div>
          <div>
            <label className={labelCls}>{t('Expiration (heures)', 'Expiry (hours)')}</label>
            <input type="number" min={1} className={inputCls} value={createKey.expiry_hours} onChange={(e) => setCreateKey({ ...createKey, expiry_hours: Number(e.target.value) })} />
          </div>
          <div>
            <label className={labelCls}>{t('Tags', 'Tags')}</label>
            <input className={inputCls} value={createKey.tags} onChange={(e) => setCreateKey({ ...createKey, tags: e.target.value })} placeholder="tag:homelab" />
          </div>
          <label className="flex items-center gap-2 text-xs text-ink-soft">
            <input type="checkbox" checked={createKey.reusable} onChange={(e) => setCreateKey({ ...createKey, reusable: e.target.checked })} className="accent-orange-500" />
            {t('Réutilisable', 'Reusable')}
          </label>
          <label className="flex items-center gap-2 text-xs text-ink-soft">
            <input type="checkbox" checked={createKey.ephemeral} onChange={(e) => setCreateKey({ ...createKey, ephemeral: e.target.checked })} className="accent-orange-500" />
            {t('Éphémère', 'Ephemeral')}
          </label>
          <label className="flex items-center gap-2 text-xs text-ink-soft">
            <input type="checkbox" checked={createKey.preauthorized} onChange={(e) => setCreateKey({ ...createKey, preauthorized: e.target.checked })} className="accent-orange-500" />
            {t('Pré-autorisée', 'Preauthorized')}
          </label>
          <button type="submit" disabled={busy === 'create-key'} className={primaryBtn}>
            <Plus className="w-4 h-4" /> {busy === 'create-key' ? t('Création...', 'Creating...') : t('Créer la clé', 'Create key')}
          </button>
        </form>
        {createdKey && (
          <div className="mt-4 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-3">
            <p className="text-xs text-emerald-300">{t('Clé affichée une seule fois :', 'Key shown only once:')}</p>
            <div className="mt-2 flex items-start gap-2">
              <pre className="flex-1 overflow-x-auto rounded bg-app p-2 font-mono text-xs text-ink">{createdKey.key}</pre>
              <button onClick={copyCreatedKey} className={ghostBtn}><Copy className="w-3.5 h-3.5" /> {t('Copier', 'Copy')}</button>
            </div>
          </div>
        )}
        <div className="mt-4 overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-line text-muted">
              <tr>
                <th className="p-3">{t('Clé', 'Key')}</th>
                <th className="p-3">{t('Type', 'Type')}</th>
                <th className="p-3">{t('Expiration', 'Expiry')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {authKeys.length === 0 && (
                <tr><td colSpan={4} className="p-3 text-center text-xs text-faint">{t('Aucune clé d’authentification.', 'No auth key.')}</td></tr>
              )}
              {authKeys.map((key) => (
                <tr key={key.id} className="hover:bg-panel/70">
                  <td className="p-3">
                    <div className="text-sm text-ink">{key.description || key.id}</div>
                    <div className="font-mono text-[10px] text-faint">{key.id}</div>
                  </td>
                  <td className="p-3 text-xs text-ink-soft">
                    {key.reusable ? t('réutilisable', 'reusable') : t('usage unique', 'one-time')}
                    {key.ephemeral ? ' · éphémère' : ''}
                    {key.preauthorized ? ' · pré-autorisée' : ''}
                  </td>
                  <td className="p-3 text-xs text-muted">{shortDate(key.expires)}</td>
                  <td className="p-3 text-right">
                    <button onClick={() => revokeKey(key)} disabled={busy === `key:${key.id}`} className={ghostBtn}>
                      <Trash2 className="w-3.5 h-3.5" /> {t('Révoquer', 'Revoke')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className={cardCls}>
          <h2 className="mb-3 font-semibold text-ink">{t('DNS Tailscale', 'Tailscale DNS')}</h2>
          <div className="space-y-2 text-xs text-ink-soft">
            <div><span className="text-faint">{t('Serveurs', 'Servers')} : </span><span className="font-mono">{(dns?.nameservers || []).join(', ') || '—'}</span></div>
            <div><span className="text-faint">{t('Domaines de recherche', 'Search paths')} : </span><span className="font-mono">{(dns?.search_paths || []).join(', ') || '—'}</span></div>
            <div><span className="text-faint">{t('Split DNS', 'Split DNS')} : </span><span className="font-mono">{dns?.split_dns && Object.keys(dns.split_dns).length ? Object.entries(dns.split_dns).map(([d, s]) => `${d} → ${s.join(', ')}`).join(' · ') : '—'}</span></div>
            <div><span className="text-faint">MagicDNS : </span>{dns?.magic_dns ? '✅' : '—'}</div>
            <div><span className="text-faint">{t('Remplacer DNS local', 'Override local DNS')} : </span>{dns?.override_local_dns ? '✅' : '—'}</div>
          </div>
        </div>
        <div className={cardCls}>
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="font-semibold text-ink">{t('ACL Tailscale', 'Tailscale ACL')}</h2>
            <button onClick={saveACL} disabled={busy === 'acl' || !acl} className={ghostBtn}>
              <Save className="w-3.5 h-3.5" /> {busy === 'acl' ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
            </button>
          </div>
          <textarea
            className="h-64 w-full rounded bg-app p-3 font-mono text-[11px] text-ink-soft focus:border-orange-500 focus:outline-none"
            value={acl}
            onChange={(e) => setAcl(e.target.value)}
            placeholder={t('ACL indisponible.', 'ACL unavailable.')}
            spellCheck={false}
          />
          <p className="mt-2 text-[10px] text-faint">
            {t(
              'Format HuJSON. La modification est optimiste : un conflit est signalé si l’ACL a changé entre-temps.',
              'HuJSON format. Updates are optimistic: a conflict is reported if the ACL changed meanwhile.'
            )}
          </p>
        </div>
      </div>
    </div>
  );
}
