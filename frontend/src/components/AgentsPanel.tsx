import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import {
  AlertCircle,
  Check,
  Copy,
  Plus,
  RefreshCw,
  Server,
  Trash2,
  Pencil,
  Lock,
  KeyRound,
  Box,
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
const dangerBtn =
  'inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-red-500/10 text-red-400 hover:bg-red-500/20 text-xs font-medium transition-colors disabled:opacity-40 disabled:cursor-not-allowed';

interface Heartbeat {
  hostname?: string;
  runtime?: string;
  version?: string;
  capabilities?: string[];
  swarm_active?: boolean;
  swarm_node_role?: string;
  containers?: number;
  timestamp?: number;
}

interface AgentNode {
  id: number;
  name: string;
  kind?: string;
  install_mode?: string;
  capabilities?: string[];
  local?: boolean;
  online?: boolean;
  has_key?: boolean;
  key_fingerprint?: string;
  last_heartbeat?: Heartbeat;
}

interface CreatedAgent {
  name: string;
  token: string;
  serverUrl: string;
  kind: 'docker' | 'linux';
}

function CopyButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  const { t } = useI18n();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      /* ignore */
    }
  };
  return (
    <button onClick={copy} className={ghostBtn} type="button" title={t('Copier', 'Copy')}>
      {copied ? <Check className="w-4 h-4 text-emerald-400" /> : <Copy className="w-4 h-4" />}
      {copied ? t('Copié', 'Copied') : t('Copier', 'Copy')}
    </button>
  );
}

function shortDate(value?: number) {
  if (!value) return '—';
  return new Date(value * 1000).toLocaleString();
}

function isPrivateServerURL(raw: string): boolean {
  try {
    const url = new URL(raw);
    const host = url.hostname.toLowerCase();
    if (!host || host === 'localhost' || host === '127.0.0.1' || host === '::1' || host.endsWith('.local')) {
      return true;
    }
    if (host.startsWith('10.') || host.startsWith('192.168.') || host.startsWith('169.254.')) {
      return true;
    }
    const match = /^172\.(\d+)\./.exec(host);
    if (match && Number(match[1]) >= 16 && Number(match[1]) <= 31) {
      return true;
    }
    return !host.includes('.');
  } catch {
    return true;
  }
}

export function AgentsPanel({
  canManage = false,
  onNodesChanged,
}: {
  canManage?: boolean;
  onNodesChanged?: () => void;
}) {
  const [nodes, setNodes] = useState<AgentNode[]>([]);
  const [name, setName] = useState('');
  const [agentKind, setAgentKind] = useState<'docker' | 'linux'>('docker');
  const [podmanUser, setPodmanUser] = useState('');
  const [serverUrl, setServerUrl] = useState(window.location.origin);
  const [created, setCreated] = useState<CreatedAgent | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState('');
  const [renaming, setRenaming] = useState(false);
  const { t } = useI18n();

  const load = async () => {
    const res = await fetch('/api/nodes', { cache: 'no-store' });
    if (res.ok) {
      const list = ((await res.json()) ?? []) as AgentNode[];
      setNodes(list);
    }
  };

  useEffect(() => {
    load();
  }, []);

  useEffect(() => {
    // Default the generated install command to the server's public URL. When
    // the console is opened through the LAN address, a remote agent would
    // otherwise be told to reach an unreachable private host.
    void (async () => {
      try {
        const res = await fetch('/api/version', { cache: 'no-store' });
        if (!res.ok) return;
        const data = (await res.json()) as { public_url?: string };
        const publicUrl = (data.public_url || '').trim();
        if (publicUrl) {
          setServerUrl((current) => (current === window.location.origin ? publicUrl : current));
        }
      } catch {
        /* keep the browser origin */
      }
    })();
  }, []);

  const create = async (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    setLoading(true);
    setError(null);
    try {
      const res = await fetch('/api/nodes', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: name.trim(), kind: agentKind }),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const node = await res.json();
      setCreated({ name: node.name, token: node.enroll_token, serverUrl, kind: agentKind });
      setName('');
      await load();
      onNodesChanged?.();
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const remove = async (node: AgentNode) => {
    if (!confirm(t(`Supprimer l'agent « ${node.name} » ? Cette action est irréversible.`, `Remove agent “${node.name}”? This cannot be undone.`))) return;
    setError(null);
    const res = await fetch(`/api/nodes/${node.id}`, { method: 'DELETE' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    await load();
    onNodesChanged?.();
  };

  const resetIdentity = async (node: AgentNode) => {
    if (
      !confirm(
        t(
          `Réinitialiser l'identité de « ${node.name} » ? Les secrets SSH enveloppés pour cet agent seront invalidés.`,
          `Reset “${node.name}” identity? SSH secrets enveloped for this agent will be invalidated.`
        )
      )
    )
      return;
    setError(null);
    const res = await fetch(`/api/nodes/${node.id}/reset-key`, { method: 'POST' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    await load();
    onNodesChanged?.();
  };

  const toggleDockerCapability = async (node: AgentNode) => {
    const caps = node.capabilities ?? [];
    const hasDocker = caps.includes('docker');
    const next = hasDocker
      ? caps.filter((cap) => cap !== 'docker' && cap !== 'exec')
      : Array.from(new Set([...caps, 'docker', 'exec']));
    if (
      !confirm(
        hasDocker
          ? t(
              `Désactiver Docker/Podman pour « ${node.name} » ? Le relais SSH et les autres capacités sont conservés.`,
              `Disable Docker/Podman for “${node.name}”? SSH relay and other capabilities are preserved.`
            )
          : t(
              `Autoriser Docker/Podman pour « ${node.name} » ?\n\nUn accès à un socket Docker rootful donne des privilèges équivalents à root sur l'hôte. L'agent doit aussi disposer des permissions système nécessaires.`,
              `Allow Docker/Podman for “${node.name}”?\n\nAccess to a rootful Docker socket grants root-equivalent privileges on the host. The agent must also have the required system permissions.`
            )
      )
    )
      return;
    setError(null);
    const res = await fetch(`/api/nodes/${node.id}/capabilities`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ capabilities: next }),
    });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    await load();
    onNodesChanged?.();
  };

  const commitRename = async (id: number) => {
    const value = editName.trim();
    if (!value) return;
    setRenaming(true);
    setError(null);
    try {
      const res = await fetch(`/api/nodes/${id}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: value }),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      setEditingId(null);
      setEditName('');
      await load();
      onNodesChanged?.();
    } catch (err) {
      setError(String(err));
    } finally {
      setRenaming(false);
    }
  };

  const dockerCmd = created
    ? [
        'docker run -d --name homelab-guard-agent --restart unless-stopped \\',
        '  --group-add "$(stat -c \'%g\' /var/run/docker.sock)" \\',
        '  -v /var/run/docker.sock:/var/run/docker.sock \\',
        '  -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \\',
        `  -e GUARD_SERVER_URL=${created.serverUrl} \\`,
        `  -e GUARD_ENROLL_TOKEN=${created.token} \\`,
        '  ghcr.io/overyanosh/homelab-guard-agent:latest',
      ].join('\n')
    : '';

  const podmanCmd = created
    ? [
        'podman run -d --name homelab-guard-agent --restart unless-stopped \\',
        '  --userns=keep-id:uid=65532,gid=65532 --group-add keep-groups \\',
        '  -v "$XDG_RUNTIME_DIR/podman/podman.sock:/var/run/docker.sock" \\',
        '  -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \\',
        `  -e GUARD_SERVER_URL=${created.serverUrl} \\`,
        `  -e GUARD_ENROLL_TOKEN=${created.token} \\`,
        '  ghcr.io/overyanosh/homelab-guard-agent:latest',
      ].join('\n')
    : '';

  const linuxCmd = created
    ? [
        `curl -fsSL ${created.serverUrl.replace(/\/+$/, '')}/install/linux-agent.sh | sh -s -- \\`,
        `  --server ${created.serverUrl} \\`,
        `  --enroll-token ${created.token}${podmanUser.trim() ? ` \\\n  --podman-user ${podmanUser.trim()}` : ''}`,
      ].join('\n')
    : '';

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold">{t('Agents', 'Agents')}</h1>
        <p className="mt-1 text-xs text-faint">
          {t(
            "Déploiement et gestion des agents. Un agent conteneurisé détecte Docker/Podman ; un agent Linux natif démarre en SSH et peut recevoir Docker/Podman ou Proxmox comme capacités explicites. Tous ouvrent un WebSocket sortant vers Guard.",
            'Agent deployment and management. A container agent detects Docker/Podman; a native Linux agent starts with SSH and can receive Docker/Podman or Proxmox as explicit capabilities. All open an outbound WebSocket to Guard.'
          )}
        </p>
      </div>

      {!canManage && (
        <div className="rounded-lg border border-amber-500/40 bg-amber-950/30 p-3 text-sm text-amber-200">
          <div className="flex items-center gap-2">
            <Lock className="w-4 h-4" />
            <span>
              {t(
                "La création, le renommage et la suppression des agents sont réservés aux administrateurs OIDC.",
                'Creating, renaming and removing agents is restricted to OIDC administrators.'
              )}
            </span>
          </div>
        </div>
      )}

      <div className={`${cardCls} max-w-5xl`}>
        <div className="mb-4 flex items-center gap-2">
          <Server className="w-4 h-4 text-orange-500" />
          <h2 className="text-sm font-semibold">{t('Déployer un agent', 'Deploy an agent')}</h2>
        </div>
        <form onSubmit={create} className="grid grid-cols-1 gap-4 md:grid-cols-4">
          <div>
            <label className={labelCls}>{t("Nom de l'agent", 'Agent name')}</label>
            <input
              className={inputCls}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t('ex: nas-01', 'e.g. nas-01')}
            />
          </div>
          <div>
            <label className={labelCls}>{t("Mode d'installation", 'Install mode')}</label>
            <select
              className={inputCls}
              value={agentKind}
              onChange={(e) => setAgentKind(e.target.value as 'docker' | 'linux')}
            >
              <option value="docker">{t('Conteneur Docker/Podman', 'Docker/Podman container')}</option>
              <option value="linux">{t('Linux natif (systemd)', 'Native Linux (systemd)')}</option>
            </select>
          </div>
          <div>
            <label className={labelCls}>{t('URL du serveur Guard', 'Guard server URL')}</label>
            <input
              className={inputCls}
              value={serverUrl}
              onChange={(e) => setServerUrl(e.target.value)}
              placeholder="https://guard.example.com"
            />
            {isPrivateServerURL(serverUrl) ? (
              <p className="mt-1 text-[11px] text-amber-300">
                {t(
                  "Adresse privée : un agent distant ne pourra pas la joindre. Utilisez l'URL publique Cloudflare (GUARD_PUBLIC_URL).",
                  'Private address: a remote agent cannot reach it. Use the public Cloudflare URL (GUARD_PUBLIC_URL).'
                )}
              </p>
            ) : (
              <p className="mt-1 text-[11px] text-faint">
                {t(
                  "L'agent utilise cette URL pour le téléchargement et le WebSocket /ws/agent.",
                  'The agent uses this URL for downloads and the /ws/agent WebSocket.'
                )}
              </p>
            )}
          </div>
          {agentKind === 'linux' && (
            <div className="md:col-span-2">
              <label className={labelCls}>
                {t('Utilisateur Podman rootless (optionnel)', 'Podman rootless user (optional)')}
              </label>
              <input
                className={inputCls}
                value={podmanUser}
                onChange={(e) => setPodmanUser(e.target.value)}
                placeholder={t('ex: podman-user', 'e.g. podman-user')}
              />
              <p className="mt-1 text-[11px] text-faint">
                {t(
                  "L'installateur vérifie que cet utilisateur possède et peut ouvrir le socket Podman rootless, puis fait tourner l'agent sous ce compte.",
                  'The installer checks that this user owns and can open the rootless Podman socket, then runs the agent under that account.'
                )}
              </p>
            </div>
          )}
          <div className="flex items-end">
            <button type="submit" disabled={!canManage || loading || !name.trim()} className={primaryBtn}>
              <Plus className="w-4 h-4" />
              {loading ? t('Enregistrement...', 'Saving...') : t("Créer le jeton d'agent", 'Create agent token')}
            </button>
          </div>
        </form>
        <p className="mt-3 text-[11px] text-faint">
          {t(
            "Choisissez le mode d'installation. L'agent Linux natif de base ne reçoit aucune permission Docker ; les capacités Docker/Podman s'ajoutent explicitement après installation.",
            'Choose the install mode. The base native Linux agent receives no Docker permission; Docker/Podman capabilities are added explicitly after installation.'
          )}
        </p>
        <p className="mt-1 text-[11px] text-faint">
          {t(
            "Pour un nœud Proxmox, configurez l'agent depuis Réglages → Proxmox VE : il apparaîtra ici comme agent Linux natif doté de la capacité Proxmox.",
            'For a Proxmox node, configure the agent from Settings → Proxmox VE: it will appear here as a native Linux agent with the Proxmox capability.'
          )}
        </p>

        {created && (
          <div className="mt-5 space-y-4 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-4">
            <p className="text-sm text-emerald-300">
              {t('Agent', 'Agent')} <span className="font-semibold">{created.name}</span>{' '}
              {t("créé. Jeton d'enrôlement affiché une seule fois.", 'created. Enrollment token shown only once.')}
            </p>
            {(created.kind === 'linux'
              ? [{ label: t('Linux natif (SSH)', 'Native Linux (SSH)'), cmd: linuxCmd }]
              : [
                  { label: 'Docker', cmd: dockerCmd },
                  { label: 'Podman rootless', cmd: podmanCmd },
                ]
            ).map(({ label, cmd }) => (
              <div key={label}>
                <div className="mb-2 flex items-center justify-between gap-3">
                  <span className="text-xs font-medium text-ink-soft">{label}</span>
                  <CopyButton text={cmd} />
                </div>
                <pre className="overflow-x-auto whitespace-pre-wrap rounded-lg bg-app p-3 font-mono text-[11px] text-ink">
                  {cmd}
                </pre>
              </div>
            ))}
            <p className="text-[11px] text-faint">
              {t(
                "La clé privée SSH reste dans Guard : l'agent relaie les sessions sans exposer de secret au navigateur.",
                'The SSH private key stays in Guard: the agent relays sessions without exposing secrets to the browser.'
              )}
            </p>
          </div>
        )}
        {error && (
          <div className="mt-4 flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            <pre className="whitespace-pre-wrap font-sans">{error}</pre>
          </div>
        )}
      </div>

      <div className={cardCls}>
        <div className="mb-4 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Server className="w-4 h-4 text-orange-500" />
            <h2 className="text-sm font-semibold">{t('Agents enregistrés', 'Registered agents')}</h2>
          </div>
          <button onClick={load} className={ghostBtn} type="button">
            <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
          </button>
        </div>
        <div className="overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-line text-muted">
              <tr>
                <th className="p-3">{t('Nom', 'Name')}</th>
                <th className="p-3">{t('Moteur', 'Engine')}</th>
                <th className="p-3">{t('Version', 'Version')}</th>
                <th className="p-3">{t('Capacités', 'Capabilities')}</th>
                <th className="p-3">{t('État', 'State')}</th>
                <th className="p-3">{t('Dernier heartbeat', 'Last heartbeat')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {nodes.length === 0 && (
                <tr>
                  <td colSpan={7} className="p-4 text-center text-xs text-faint">
                    {t('Aucun agent enregistré.', 'No agent registered.')}
                  </td>
                </tr>
              )}
              {nodes.map((node) => {
                const hb = node.last_heartbeat;
                const local = Boolean(node.local);
                return (
                  <tr key={node.id} className="hover:bg-panel/70">
                    <td className="p-3 font-medium">
                      {editingId === node.id ? (
                        <div className="flex items-center gap-2">
                          <input
                            autoFocus
                            className="w-40 rounded-md border border-line bg-app px-2 py-1 text-sm focus:border-orange-500 focus:outline-none"
                            value={editName}
                            onChange={(e) => setEditName(e.target.value)}
                            onKeyDown={(e) => {
                              if (e.key === 'Enter') commitRename(node.id);
                              if (e.key === 'Escape') setEditingId(null);
                            }}
                          />
                          <button
                            onClick={() => commitRename(node.id)}
                            disabled={renaming || !editName.trim()}
                            className={ghostBtn}
                            type="button"
                          >
                            <Check className="w-3.5 h-3.5" />
                          </button>
                        </div>
                      ) : (
                        <span>
                          {node.name}
                          {local && (
                            <span className="ml-2 rounded bg-control px-1.5 py-0.5 text-[9px] uppercase tracking-wide text-faint">
                              {t('local', 'local')}
                            </span>
                          )}
                          <span className="ml-2 rounded bg-control px-1.5 py-0.5 text-[9px] uppercase tracking-wide text-faint">
                            {node.kind === 'proxmox'
                              ? t('Linux natif · Proxmox', 'Native Linux · Proxmox')
                              : node.install_mode === 'native'
                                ? t('Linux natif', 'Native Linux')
                                : t('Conteneur', 'Container')}
                          </span>
                          <span
                            className={`ml-2 inline-flex items-center gap-1 text-[10px] ${node.has_key ? 'text-emerald-400' : 'text-amber-400'}`}
                            title={node.key_fingerprint || t('Aucune identité de chiffrement publiée', 'No encryption identity published')}
                          >
                            <KeyRound className="w-3 h-3" />
                            {node.has_key ? t('identité', 'identity') : t('sans clé', 'no key')}
                          </span>
                        </span>
                      )}
                    </td>
                    <td className="p-3 text-xs">
                      {hb?.runtime ? (
                        <span className="rounded bg-control px-2 py-0.5 font-mono">{hb.runtime}</span>
                      ) : (
                        <span className="text-faint">—</span>
                      )}
                    </td>
                    <td className="p-3 font-mono text-xs text-ink-soft">{hb?.version || '—'}</td>
                    <td className="p-3 text-xs text-ink-soft">
                      {(hb?.capabilities ?? []).length ? (hb?.capabilities ?? []).join(' · ') : '—'}
                    </td>
                    <td className="p-3 text-xs">
                      <span className={node.online ? 'text-emerald-400' : 'text-amber-400'}>
                        {node.online ? t('en ligne', 'online') : t('hors ligne', 'offline')}
                      </span>
                    </td>
                    <td className="p-3 text-xs text-faint">{shortDate(hb?.timestamp)}</td>
                    <td className="p-3 text-right">
                      <div className="inline-flex items-center gap-2">
                        {!local && canManage && editingId !== node.id && (
                          <button
                            onClick={() => {
                              setEditingId(node.id);
                              setEditName(node.name);
                            }}
                            className={ghostBtn}
                            type="button"
                            title={t("Renommer l'agent", 'Rename agent')}
                          >
                            <Pencil className="w-3.5 h-3.5" /> {t('Renommer', 'Rename')}
                          </button>
                        )}
                        {canManage && node.kind !== 'docker' && (
                          <button
                            onClick={() => toggleDockerCapability(node)}
                            className={ghostBtn}
                            type="button"
                            title={t('Activer ou désactiver Docker/Podman', 'Enable or disable Docker/Podman')}
                          >
                            <Box className="w-3.5 h-3.5" />
                            {node.capabilities?.includes('docker') ? t('Docker autorisé', 'Docker allowed') : t('Docker non autorisé', 'Docker not allowed')}
                          </button>
                        )}
                        {canManage && node.has_key && (
                          <button
                            onClick={() => resetIdentity(node)}
                            className={ghostBtn}
                            type="button"
                            title={t("Réinitialiser l'identité de chiffrement", 'Reset encryption identity')}
                          >
                            <KeyRound className="w-3.5 h-3.5" /> {t('Identité', 'Identity')}
                          </button>
                        )}
                        {!local && (
                          <button
                            onClick={() => remove(node)}
                            disabled={!canManage}
                            className={dangerBtn}
                            type="button"
                            title={t("Supprimer l'agent", 'Remove agent')}
                          >
                            <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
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
        <p className="mt-3 text-[11px] text-faint">
          {t(
            "Les agents Linux et Proxmox apparaissent ici. Le relais SSH utilise l'agent sélectionné sur chaque hôte ; les agents sans capacité Docker ne sont pas proposés pour gérer des conteneurs.",
            'Linux and Proxmox agents appear here. SSH relaying uses the agent selected for each host; agents without Docker capability are not offered for container management.'
          )}
        </p>
      </div>
    </div>
  );
}
