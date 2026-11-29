import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import {
  Plus,
  Trash2,
  RefreshCw,
  Copy,
  Check,
  Lock,
  AlertCircle,
  KeyRound,
  Bot,
  Server,
  Box,
  Save,
  ShieldAlert,
  Download,
  X,
  Pencil,
} from 'lucide-react';
import { useI18n } from '../i18n';

const cardCls = 'rounded-xl border border-[#2E2A27] bg-[#1C1A18]/40 p-5';
const inputCls =
  'w-full rounded-lg border border-[#2E2A27] bg-[#121110] px-3 py-2 text-sm text-stone-100 placeholder-stone-600 focus:border-orange-500 focus:outline-none';
const labelCls = 'block text-xs font-medium text-stone-400 mb-1';
const primaryBtn =
  'inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-orange-600 hover:bg-orange-500 text-sm font-medium disabled:opacity-50 transition-colors';
const dangerBtn =
  'inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-red-500/10 text-red-400 hover:bg-red-500/20 text-xs font-medium transition-colors disabled:opacity-40 disabled:cursor-not-allowed';
const ghostBtn =
  'inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-[#2E2A27] hover:bg-[#3a3531] text-sm transition-colors';

function ErrorNote({ message }: { message: string }) {
  return (
    <div className="mt-4 flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
      <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
      <pre className="whitespace-pre-wrap font-sans">{message}</pre>
    </div>
  );
}

// Copies text even in a non-secure context (plain http://), where
// navigator.clipboard is unavailable: falls back to a hidden textarea +
// document.execCommand('copy'), and reports failure instead of silently doing
// nothing.
function legacyCopy(value: string) {
  const ta = document.createElement('textarea');
  ta.value = value;
  ta.setAttribute('readonly', '');
  ta.style.position = 'fixed';
  ta.style.top = '-1000px';
  ta.style.left = '-1000px';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  ta.setSelectionRange(0, value.length);
  const ok = document.execCommand('copy');
  document.body.removeChild(ta);
  if (!ok) throw new Error('execCommand copy failed');
}

function CopyButton({ text }: { text: string }) {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle');
  const { t } = useI18n();

  const copy = async () => {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        legacyCopy(text);
      }
      setState('copied');
    } catch {
      try {
        legacyCopy(text);
        setState('copied');
      } catch {
        setState('failed');
      }
    }
    setTimeout(() => setState('idle'), 2500);
  };

  return (
    <div className="flex flex-col items-end gap-1">
      <button onClick={copy} className={ghostBtn} type="button">
        {state === 'copied' ? (
          <Check className="w-4 h-4 text-emerald-500" />
        ) : (
          <Copy className="w-4 h-4" />
        )}
        {state === 'copied' ? t('Copié', 'Copied') : t('Copier', 'Copy')}
      </button>
      {state === 'failed' && (
        <span className="max-w-40 text-right text-[10px] text-orange-400">
          {t(
            'Copie bloquée par le navigateur : sélectionnez le texte et faites Ctrl+C.',
            'Copy blocked by the browser: select the text and press Ctrl+C.'
          )}
        </span>
      )}
    </div>
  );
}

function SectionTitle({ icon: Icon, title, subtitle }: { icon: typeof Box; title: string; subtitle?: string }) {
  return (
    <div className="flex items-start gap-3 mb-4">
      <div className="p-2 rounded-lg bg-orange-500/10 text-orange-500">
        <Icon className="w-4 h-4" />
      </div>
      <div>
        <h2 className="font-semibold text-stone-100">{title}</h2>
        {subtitle && <p className="text-xs text-stone-500 mt-0.5">{subtitle}</p>}
      </div>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Docker & Podman agents                                              */
/* ------------------------------------------------------------------ */

interface AgentNode {
  id: number;
  name: string;
  kind?: string;
  created_at?: string;
  online: boolean;
  local?: boolean;
  enroll_token?: string;
}

interface CreatedAgent {
  name: string;
  token: string;
  runtime: 'docker' | 'podman';
  serverUrl: string;
}

interface CriticalCategoryDraft {
  id: string;
  label: string;
  enabled: boolean;
  patterns: string;
}

interface CriticalConfigDraft {
  enabled: boolean;
  inject_labels: boolean;
  categories: CriticalCategoryDraft[];
}

interface CriticalConfigAPI {
  enabled: boolean;
  inject_labels: boolean;
  categories: { id: string; label: string; enabled: boolean; patterns: string[] }[];
}

function criticalDraft(cfg: CriticalConfigAPI): CriticalConfigDraft {
  return {
    enabled: cfg.enabled,
    inject_labels: cfg.inject_labels,
    categories: (cfg.categories ?? []).map((c) => ({
      id: c.id,
      label: c.label,
      enabled: c.enabled,
      patterns: (c.patterns ?? []).join(', '),
    })),
  };
}

export function DockerSettings({ onNodesChanged }: { onNodesChanged?: () => void }) {
  const [nodes, setNodes] = useState<AgentNode[]>([]);
  const [name, setName] = useState('');
  const [runtime, setRuntime] = useState<'docker' | 'podman'>('podman');
  const [serverUrl, setServerUrl] = useState(window.location.origin);
  const [created, setCreated] = useState<CreatedAgent | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState('');
  const [renaming, setRenaming] = useState(false);
  const [critical, setCritical] = useState<CriticalConfigDraft | null>(null);
  const [criticalSaving, setCriticalSaving] = useState(false);
  const [criticalMsg, setCriticalMsg] = useState<string | null>(null);
  const [criticalError, setCriticalError] = useState<string | null>(null);
  const { t } = useI18n();

  const load = async () => {
    const res = await fetch('/api/nodes');
    if (res.ok) {
      const list = ((await res.json()) ?? []) as AgentNode[];
      // Proxmox-only agents are managed from the Proxmox tab.
      setNodes(list.filter((n) => n.kind !== 'proxmox'));
    }
  };

  const loadCritical = async () => {
    try {
      const res = await fetch('/api/settings/critical-types', { cache: 'no-store' });
      if (res.ok) {
        const data = await res.json();
        setCritical(criticalDraft(data.config));
      }
    } catch {
      /* ignore */
    }
  };

  useEffect(() => {
    load();
    loadCritical();
  }, []);

  const saveCritical = async () => {
    if (!critical) return;
    setCriticalSaving(true);
    setCriticalMsg(null);
    setCriticalError(null);
    try {
      const payload = {
        enabled: critical.enabled,
        inject_labels: critical.inject_labels,
        categories: critical.categories.map((c) => ({
          id: c.id.trim(),
          label: c.label.trim(),
          enabled: c.enabled,
          patterns: c.patterns
            .split(',')
            .map((p) => p.trim())
            .filter(Boolean),
        })),
      };
      const res = await fetch('/api/settings/critical-types', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const text = await res.text();
      if (!res.ok) {
        setCriticalError(text);
        return;
      }
      const data = JSON.parse(text);
      setCritical(criticalDraft(data.config));
      setCriticalMsg(t('Types critiques enregistrés.', 'Critical types saved.'));
    } catch (err) {
      setCriticalError(String(err));
    } finally {
      setCriticalSaving(false);
    }
  };

  const resetCritical = async () => {
    if (
      !confirm(
        t(
          'Rétablir les types critiques par défaut (DNS, auth, proxy, cloudflared, Homelab Guard) ?',
          'Restore the default critical types (DNS, auth, proxy, cloudflared, Homelab Guard)?'
        )
      )
    ) {
      return;
    }
    setCriticalSaving(true);
    setCriticalMsg(null);
    setCriticalError(null);
    try {
      const res = await fetch('/api/settings/critical-types/reset', { method: 'POST' });
      const text = await res.text();
      if (!res.ok) {
        setCriticalError(text);
        return;
      }
      const data = JSON.parse(text);
      setCritical(criticalDraft(data.config));
      setCriticalMsg(t('Types critiques réinitialisés.', 'Critical types reset.'));
    } catch (err) {
      setCriticalError(String(err));
    } finally {
      setCriticalSaving(false);
    }
  };

  const updateCategory = (id: string, patch: Partial<CriticalCategoryDraft>) => {
    setCritical((prev) =>
      prev
        ? { ...prev, categories: prev.categories.map((c) => (c.id === id ? { ...c, ...patch } : c)) }
        : prev
    );
  };

  const addCategory = () => {
    setCritical((prev) =>
      prev
        ? {
            ...prev,
            categories: [
              ...prev.categories,
              {
                id: `custom-${Date.now().toString(36)}`,
                label: t('Nouveau type', 'New type'),
                enabled: true,
                patterns: '',
              },
            ],
          }
        : prev
    );
  };

  const removeCategory = (id: string) => {
    setCritical((prev) =>
      prev ? { ...prev, categories: prev.categories.filter((c) => c.id !== id) } : prev
    );
  };

  const create = async (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    setLoading(true);
    setError(null);
    try {
      const res = await fetch('/api/nodes', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: name.trim() }),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const node = await res.json();
      setCreated({ name: node.name, token: node.enroll_token, runtime, serverUrl });
      setName('');
      await load();
      onNodesChanged?.();
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const remove = async (id: number) => {
    if (!confirm(t('Supprimer cet agent ? Cette action est irréversible.', 'Remove this agent? This cannot be undone.')))
      return;
    setError(null);
    const res = await fetch(`/api/nodes/${id}`, { method: 'DELETE' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    load();
    onNodesChanged?.();
  };

  const startRename = (node: AgentNode) => {
    setError(null);
    setEditingId(node.id);
    setEditName(node.name);
  };

  const cancelRename = () => {
    setEditingId(null);
    setEditName('');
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
      cancelRename();
      await load();
      onNodesChanged?.();
    } catch (err) {
      setError(String(err));
    } finally {
      setRenaming(false);
    }
  };

  const deployCmd = created
    ? [
        `${created.runtime} run -d --name homelab-guard-agent \\`,
        `  --restart unless-stopped \\`,
        `  -e GUARD_SERVER_URL=${created.serverUrl} \\`,
        `  -e GUARD_ENROLL_TOKEN=${created.token} \\`,
        `  ghcr.io/overyanosh/homelab-guard-agent:latest`,
      ].join('\n')
    : '';

  return (
    <div className="space-y-6 max-w-4xl">
      <div className={cardCls}>
        <SectionTitle
          icon={Box}
          title={t('Déployer un nouvel agent Docker / Podman', 'Deploy a new Docker / Podman agent')}
          subtitle={t(
            "Enregistre un nœud distant, puis déploie l'agent avec le jeton d'enrôlement généré.",
            'Registers a remote node, then deploys the agent with the generated enrollment token.'
          )}
        />
        <form onSubmit={create} className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <label className={labelCls}>{t('Nom du nœud', 'Node name')}</label>
            <input
              className={inputCls}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t('ex: nas-01', 'e.g. nas-01')}
            />
          </div>
          <div>
            <label className={labelCls}>{t('Runtime', 'Runtime')}</label>
            <select
              className={inputCls}
              value={runtime}
              onChange={(e) => setRuntime(e.target.value as 'docker' | 'podman')}
            >
              <option value="podman">Podman</option>
              <option value="docker">Docker</option>
            </select>
          </div>
          <div>
            <label className={labelCls}>{t('URL du serveur Guard', 'Guard server URL')}</label>
            <input
              className={inputCls}
              value={serverUrl}
              onChange={(e) => setServerUrl(e.target.value)}
              placeholder="http://192.0.2.10:9015"
            />
          </div>
          <div className="md:col-span-3">
            <button type="submit" disabled={loading || !name.trim()} className={primaryBtn}>
              <Plus className="w-4 h-4" />
              {loading ? t('Enregistrement...', 'Saving...') : t("Enregistrer l'agent", 'Save agent')}
            </button>
          </div>
        </form>

        {created && (
          <div className="mt-5 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-4">
            <p className="text-sm text-emerald-300 mb-2">
              {t('Agent', 'Agent')} <span className="font-semibold">{created.name}</span>{' '}
              {t(
                "enregistré. Jeton d'enrôlement (affiché une seule fois) :",
                'registered. Enrollment token (shown only once):'
              )}
            </p>
            <div className="flex items-start gap-3">
              <pre className="flex-1 font-mono text-xs text-stone-200 bg-[#121110] p-3 rounded-lg overflow-x-auto whitespace-pre">
                {deployCmd}
              </pre>
              <CopyButton text={deployCmd} />
            </div>
            <p className="text-xs text-stone-500 mt-2">
              {t(
                "Collez cette commande sur la machine cible. L'agent se connectera automatiquement au hub.",
                'Paste this command on the target machine. The agent will connect to the hub automatically.'
              )}
            </p>
          </div>
        )}

        {error && <ErrorNote message={error} />}
      </div>

      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <SectionTitle icon={Server} title={t('Agents enregistrés', 'Registered agents')} />
          <button onClick={load} className={ghostBtn} type="button">
            <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
          </button>
        </div>
        <div className="overflow-x-auto rounded-lg border border-[#2E2A27]">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-[#2E2A27] text-stone-400">
              <tr>
                <th className="p-3">{t('Nom', 'Name')}</th>
                <th className="p-3">{t('État', 'State')}</th>
                <th className="p-3">{t('Enregistré le', 'Registered')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#2E2A27]/60">
              {nodes.length === 0 && (
                <tr>
                  <td colSpan={4} className="p-4 text-center text-stone-500 text-xs">
                    {t('Aucun agent enregistré.', 'No registered agent.')}
                  </td>
                </tr>
              )}
              {nodes.map((n) => {
                const local = Boolean(n.local);
                return (
                  <tr key={n.id} className="hover:bg-[#1C1A18]/70">
                    <td className="p-3">
                      {editingId === n.id ? (
                        <div className="flex items-center gap-2">
                          <input
                            autoFocus
                            className="w-52 rounded-md border border-[#2E2A27] bg-[#121110] px-2 py-1 text-sm text-stone-100 focus:border-orange-500 focus:outline-none"
                            value={editName}
                            onChange={(e) => setEditName(e.target.value)}
                            onKeyDown={(e) => {
                              if (e.key === 'Enter') commitRename(n.id);
                              if (e.key === 'Escape') cancelRename();
                            }}
                          />
                          <button
                            onClick={() => commitRename(n.id)}
                            disabled={renaming || !editName.trim()}
                            className="p-1.5 rounded bg-emerald-500/15 text-emerald-400 hover:bg-emerald-500/25 disabled:opacity-40"
                            title={t('Valider le nouveau nom', 'Save the new name')}
                          >
                            <Check className="w-3.5 h-3.5" />
                          </button>
                          <button
                            onClick={cancelRename}
                            disabled={renaming}
                            className="p-1.5 rounded bg-[#2E2A27] text-stone-400 hover:bg-[#3a3531] disabled:opacity-40"
                            title={t('Annuler', 'Cancel')}
                          >
                            <X className="w-3.5 h-3.5" />
                          </button>
                        </div>
                      ) : (
                        <div className="flex items-center gap-2">
                          <span className="font-medium">{n.name}</span>
                          {local && (
                            <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] bg-[#2E2A27] text-stone-400">
                              <Lock className="w-3 h-3" /> {t('local', 'local')}
                            </span>
                          )}
                        </div>
                      )}
                    </td>
                    <td className="p-3">
                      <span
                        className={`px-2 py-0.5 rounded-full text-xs ${
                          n.online
                            ? 'bg-emerald-500/15 text-emerald-500'
                            : 'bg-[#2E2A27] text-stone-400'
                        }`}
                      >
                        {n.online ? t('en ligne', 'online') : t('hors ligne', 'offline')}
                      </span>
                    </td>
                    <td className="p-3 text-xs text-stone-500">{n.created_at || '—'}</td>
                    <td className="p-3 text-right">
                      <div className="inline-flex items-center gap-2">
                        {editingId !== n.id && (
                          <button
                            onClick={() => startRename(n)}
                            className={ghostBtn}
                            title={t("Renommer l'agent", 'Rename agent')}
                          >
                            <Pencil className="w-3.5 h-3.5" /> {t('Renommer', 'Rename')}
                          </button>
                        )}
                        <button
                          onClick={() => remove(n.id)}
                          disabled={local}
                          title={
                            local
                              ? t("L'agent local ne peut pas être supprimé", 'The local agent cannot be removed')
                              : t('Supprimer', 'Remove')
                          }
                          className={dangerBtn}
                        >
                          <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                        </button>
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
        <div className="flex flex-wrap items-start justify-between gap-3 mb-4">
          <SectionTitle
            icon={ShieldAlert}
            title={t('Types de services critiques automatiques', 'Automatic critical service types')}
            subtitle={t(
              'Détection par image, nom de conteneur ou nom de service. Les services détectés sont protégés immédiatement et reçoivent guard.critical dans les composes.',
              'Detection by image, container name or service name. Detected services are protected immediately and receive guard.critical in composes.'
            )}
          />
          <div className="flex items-center gap-2">
            <button onClick={resetCritical} disabled={criticalSaving} className={ghostBtn} type="button">
              <RefreshCw className="w-4 h-4" /> {t('Défauts', 'Defaults')}
            </button>
            <button
              onClick={saveCritical}
              disabled={criticalSaving || !critical}
              className={primaryBtn}
              type="button"
            >
              <Save className="w-4 h-4" />
              {criticalSaving ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
            </button>
          </div>
        </div>

        {!critical ? (
          <p className="text-xs text-stone-500">{t('Chargement…', 'Loading…')}</p>
        ) : (
          <>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 mb-4">
              <label className="flex items-start gap-2 rounded-lg border border-[#2E2A27] bg-[#121110] p-3 text-xs text-stone-300">
                <input
                  type="checkbox"
                  className="mt-0.5 h-4 w-4 accent-orange-500"
                  checked={critical.enabled}
                  onChange={(e) =>
                    setCritical((prev) => (prev ? { ...prev, enabled: e.target.checked } : prev))
                  }
                />
                <span>
                  <strong className="text-stone-100">
                    {t('Détection automatique', 'Automatic detection')}
                  </strong>
                  <br />
                  {t(
                    "Protège immédiatement les conteneurs dont l'image ou le nom correspond, même sans label.",
                    'Immediately protects containers whose image or name matches, even without a label.'
                  )}
                </span>
              </label>
              <label className="flex items-start gap-2 rounded-lg border border-[#2E2A27] bg-[#121110] p-3 text-xs text-stone-300">
                <input
                  type="checkbox"
                  className="mt-0.5 h-4 w-4 accent-orange-500"
                  checked={critical.inject_labels}
                  onChange={(e) =>
                    setCritical((prev) => (prev ? { ...prev, inject_labels: e.target.checked } : prev))
                  }
                />
                <span>
                  <strong className="text-stone-100">
                    {t('Déclarer dans les composes', 'Declare in composes')}
                  </strong>
                  <br />
                  {t('Ajoute ', 'Adds ')}
                  <code className="font-mono">guard.critical: "true"</code>{' '}
                  {t(
                    'aux composes enregistrés, déployés et aux définitions générées.',
                    'to saved, deployed and generated compose definitions.'
                  )}
                </span>
              </label>
            </div>

            <div className="overflow-x-auto rounded-lg border border-[#2E2A27]">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-[#2E2A27] text-stone-400">
                  <tr>
                    <th className="p-3 w-16">{t('Actif', 'Enabled')}</th>
                    <th className="p-3 w-48">{t('Type', 'Type')}</th>
                    <th className="p-3">{t('Motifs (séparés par des virgules)', 'Patterns (comma-separated)')}</th>
                    <th className="p-3 w-16 text-right">—</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#2E2A27]/60">
                  {critical.categories.map((c) => (
                    <tr key={c.id} className="align-top">
                      <td className="p-3">
                        <input
                          type="checkbox"
                          className="h-4 w-4 accent-orange-500"
                          checked={c.enabled}
                          onChange={(e) => updateCategory(c.id, { enabled: e.target.checked })}
                        />
                      </td>
                      <td className="p-3">
                        <input
                          className={inputCls}
                          value={c.label}
                          onChange={(e) => updateCategory(c.id, { label: e.target.value })}
                          placeholder="DNS"
                        />
                        <span className="mt-1 block font-mono text-[10px] text-stone-500">{c.id}</span>
                      </td>
                      <td className="p-3">
                        <input
                          className={`${inputCls} font-mono text-xs`}
                          value={c.patterns}
                          onChange={(e) => updateCategory(c.id, { patterns: e.target.value })}
                          placeholder="adguard, pihole, technitium"
                        />
                      </td>
                      <td className="p-3 text-right">
                        <button
                          onClick={() => removeCategory(c.id)}
                          className={dangerBtn}
                          title={t('Supprimer ce type', 'Remove this type')}
                          type="button"
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
              <button onClick={addCategory} className={ghostBtn} type="button">
                <Plus className="w-4 h-4" /> {t('Ajouter un type', 'Add a type')}
              </button>
              <p className="text-[11px] text-stone-500">
                {t(
                  'Un motif avec ',
                  'A pattern with '
                )}
                <code className="font-mono">*</code>{' '}
                {t(
                  'est un glob ; sinon il doit correspondre à un composant complet (image/nom découpés sur ',
                  'is a glob; otherwise it must match a complete component (image/name split on '
                )}
                <code className="font-mono">/ . : _ -</code>
                {t(
                  '), pas à une sous-chaîne arbitraire.',
                  '), not an arbitrary substring.'
                )}
              </p>
            </div>

            {criticalMsg && <p className="mt-3 text-xs text-emerald-300">{criticalMsg}</p>}
            {criticalError && <ErrorNote message={criticalError} />}
          </>
        )}
      </div>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Proxmox VE connections                                             */
/* ------------------------------------------------------------------ */

interface PveCluster {
  id: number;
  name: string;
  endpoint: string;
  node_id: number;
  token_id: string;
  insecure_tls: boolean;
}

interface PveAgent {
  id: number;
  name: string;
  kind?: string;
  local?: boolean;
  online: boolean;
}

interface CreatedPveConnection {
  name: string;
  container: string;
  endpoint: string;
  tokenID: string;
  tokenSecret: string;
  insecureTLS: boolean;
  runtime: 'docker' | 'podman';
  serverUrl: string;
  enrollToken: string;
}

function shellQuote(value: string) {
  return `'${value.replace(/'/g, "'\\''")}'`;
}

function agentContainerName(name: string) {
  const slug = name
    .toLowerCase()
    .replace(/[^a-z0-9_.-]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return `homelab-guard-agent-${slug || 'proxmox'}`.slice(0, 60);
}

// Pinned while 0.9.51 is under user validation; switch to :latest on release.
const proxmoxAgentImage = 'ghcr.io/overyanosh/homelab-guard-agent:0.9.51';

export function ProxmoxSettings() {
  const [clusters, setClusters] = useState<PveCluster[]>([]);
  const [agents, setAgents] = useState<PveAgent[]>([]);
  const [form, setForm] = useState({
    name: '',
    endpoint: '',
    token_id: '',
    token_secret: '',
    insecure_tls: true,
    runtime: 'podman' as 'docker' | 'podman',
    serverUrl: window.location.origin,
  });
  const [created, setCreated] = useState<CreatedPveConnection | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [testing, setTesting] = useState<number | null>(null);
  const [testResults, setTestResults] = useState<Record<number, string>>({});
  const { t } = useI18n();

  const load = async () => {
    const res = await fetch('/api/proxmox/clusters', { cache: 'no-store' });
    if (res.ok) setClusters((await res.json()) ?? []);
  };

  const loadAgents = async () => {
    const res = await fetch('/api/nodes', { cache: 'no-store' });
    if (res.ok) setAgents((await res.json()) ?? []);
  };

  useEffect(() => {
    load();
    loadAgents();
  }, []);

  const agentFor = (nodeID: number) => agents.find((a) => a.id === nodeID);

  const create = async (e: FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const res = await fetch('/api/proxmox/clusters', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: form.name.trim(),
          endpoint: form.endpoint.trim(),
          token_id: form.token_id.trim(),
          insecure_tls: form.insecure_tls,
        }),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const data = await res.json();
      setCreated({
        name: data.cluster?.name || form.name.trim(),
        container: agentContainerName(data.cluster?.name || form.name),
        endpoint: data.cluster?.endpoint || form.endpoint.trim(),
        tokenID: form.token_id.trim(),
        tokenSecret: form.token_secret,
        insecureTLS: form.insecure_tls,
        runtime: form.runtime,
        serverUrl: form.serverUrl.trim(),
        enrollToken: data.enroll_token,
      });
      setForm({
        ...form,
        name: '',
        endpoint: '',
        token_id: '',
        token_secret: '',
      });
      await load();
      await loadAgents();
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const remove = async (id: number) => {
    if (
      !confirm(
        t(
          'Supprimer cette connexion Proxmox VE et son agent ?',
          'Remove this Proxmox VE connection and its agent?'
        )
      )
    )
      return;
    setError(null);
    const res = await fetch(`/api/proxmox/clusters/${id}`, { method: 'DELETE' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    load();
    loadAgents();
  };

  const test = async (cluster: PveCluster) => {
    setTesting(cluster.id);
    setTestResults((prev) => ({ ...prev, [cluster.id]: '' }));
    try {
      const res = await fetch(`/api/proxmox/clusters/${cluster.id}/resources?type=node`, {
        cache: 'no-store',
      });
      const text = await res.text();
      if (!res.ok) {
        setTestResults((prev) => ({ ...prev, [cluster.id]: `❌ ${text}` }));
        return;
      }
      const resources = JSON.parse(text);
      const count = Array.isArray(resources) ? resources.length : 0;
      setTestResults((prev) => ({
        ...prev,
        [cluster.id]: count
          ? t(`✅ ${count} nœud(s) Proxmox joignable(s)`, `✅ ${count} Proxmox node(s) reachable`)
          : t('✅ API Proxmox joignable', '✅ Proxmox API reachable'),
      }));
    } catch (err) {
      setTestResults((prev) => ({ ...prev, [cluster.id]: `❌ ${String(err)}` }));
    } finally {
      setTesting(null);
    }
  };

  const deployCmd = created
    ? [
        `${created.runtime} run -d --name ${created.container} \\`,
        `  --restart unless-stopped \\`,
        `  -e GUARD_SERVER_URL=${shellQuote(created.serverUrl)} \\`,
        `  -e GUARD_ENROLL_TOKEN=${shellQuote(created.enrollToken)} \\`,
        `  -e GUARD_PROXMOX_URL=${shellQuote(created.endpoint)} \\`,
        `  -e GUARD_PROXMOX_TOKEN_ID=${shellQuote(created.tokenID)} \\`,
        `  -e GUARD_PROXMOX_TOKEN_SECRET=${shellQuote(created.tokenSecret)} \\`,
        ...(created.insecureTLS ? [`  -e GUARD_PROXMOX_INSECURE_TLS=true \\`] : []),
        `  ${proxmoxAgentImage}`,
      ].join('\n')
    : '';

  return (
    <div className="space-y-6 max-w-4xl">
      <div className={cardCls}>
        <SectionTitle
          icon={Server}
          title={t('Nouvelle connexion Proxmox VE', 'New Proxmox VE connection')}
          subtitle={t(
            "L'agent se connecte lui-même à Guard puis exécute les appels Proxmox : aucun port entrant requis.",
            'The agent connects outbound to Guard and then executes Proxmox API calls: no inbound port required.'
          )}
        />
        <form onSubmit={create} className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label className={labelCls}>{t('Nom du cluster Proxmox', 'Proxmox cluster name')}</label>
            <input
              className={inputCls}
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder={t('ex: pve-prod', 'e.g. pve-prod')}
            />
          </div>
          <div>
            <label className={labelCls}>{t('URL Proxmox', 'Proxmox URL')}</label>
            <input
              className={inputCls}
              value={form.endpoint}
              onChange={(e) => setForm({ ...form, endpoint: e.target.value })}
              placeholder="https://pve.local:8006"
            />
          </div>
          <div>
            <label className={labelCls}>Token ID</label>
            <input
              className={inputCls}
              value={form.token_id}
              onChange={(e) => setForm({ ...form, token_id: e.target.value })}
              placeholder="user@realm!tokenid"
            />
          </div>
          <div>
            <label className={labelCls}>Token Secret</label>
            <input
              type="password"
              className={inputCls}
              value={form.token_secret}
              onChange={(e) => setForm({ ...form, token_secret: e.target.value })}
              placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
            />
          </div>
          <div>
            <label className={labelCls}>{t('Runtime de l’agent', 'Agent runtime')}</label>
            <select
              className={inputCls}
              value={form.runtime}
              onChange={(e) => setForm({ ...form, runtime: e.target.value as 'docker' | 'podman' })}
            >
              <option value="podman">Podman</option>
              <option value="docker">Docker</option>
            </select>
          </div>
          <div>
            <label className={labelCls}>{t('URL du serveur Guard', 'Guard server URL')}</label>
            <input
              className={inputCls}
              value={form.serverUrl}
              onChange={(e) => setForm({ ...form, serverUrl: e.target.value })}
              placeholder="https://guard.example.com"
            />
          </div>
          <label className="md:col-span-2 flex items-center gap-2 text-sm text-stone-300">
            <input
              type="checkbox"
              checked={form.insecure_tls}
              onChange={(e) => setForm({ ...form, insecure_tls: e.target.checked })}
              className="accent-orange-500"
            />
            {t(
              'Ignorer la vérification TLS (certificat Proxmox auto-signé)',
              'Skip TLS verification (self-signed Proxmox certificate)'
            )}
          </label>
          <p className="md:col-span-2 text-[11px] text-stone-500">
            {t(
              "Le token Proxmox est intégré à la commande de déploiement, affichée une seule fois, sans passer par Guard.",
              'The Proxmox token is embedded in the one-time deployment command and never sent to Guard.'
            )}
          </p>
          <div className="md:col-span-2">
            <button
              type="submit"
              disabled={
                loading ||
                !form.name.trim() ||
                !form.endpoint.trim() ||
                !form.token_id.trim() ||
                !form.token_secret.trim()
              }
              className={primaryBtn}
            >
              <Plus className="w-4 h-4" />
              {loading
                ? t('Enregistrement...', 'Saving...')
                : t('Enregistrer la connexion', 'Save connection')}
            </button>
          </div>
        </form>

        {created && (
          <div className="mt-5 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-4">
            <p className="text-sm text-emerald-300 mb-2">
              {t('Connexion', 'Connection')} <span className="font-semibold">{created.name}</span>{' '}
              {t(
                'enregistrée. Déployez son agent avec cette commande (affichée une seule fois) :',
                'saved. Deploy its agent with this command (shown only once):'
              )}
            </p>
            <div className="flex items-start gap-3">
              <pre className="flex-1 font-mono text-xs text-stone-200 bg-[#121110] p-3 rounded-lg overflow-x-auto whitespace-pre">
                {deployCmd}
              </pre>
              <CopyButton text={deployCmd} />
            </div>
            <p className="text-xs text-stone-500 mt-2">
              {t(
                "Collez cette commande sur la machine qui peut joindre l'API Proxmox. L'agent se connectera à Guard et apparaîtra en ligne.",
                'Paste this command on the machine that can reach the Proxmox API. The agent will connect to Guard and appear online.'
              )}
            </p>
          </div>
        )}

        {error && <ErrorNote message={error} />}
      </div>

      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <SectionTitle icon={Server} title={t('Connexions enregistrées', 'Saved connections')} />
          <button
            onClick={() => {
              load();
              loadAgents();
            }}
            className={ghostBtn}
            type="button"
          >
            <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
          </button>
        </div>
        <div className="overflow-x-auto rounded-lg border border-[#2E2A27]">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-[#2E2A27] text-stone-400">
              <tr>
                <th className="p-3">{t('Cluster', 'Cluster')}</th>
                <th className="p-3">Proxmox</th>
                <th className="p-3">{t('Agent', 'Agent')}</th>
                <th className="p-3">Token</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#2E2A27]/60">
              {clusters.length === 0 && (
                <tr>
                  <td colSpan={5} className="p-4 text-center text-stone-500 text-xs">
                    {t('Aucune connexion Proxmox VE.', 'No Proxmox VE connection.')}
                  </td>
                </tr>
              )}
              {clusters.map((c) => {
                const agent = c.node_id > 0 ? agentFor(c.node_id) : undefined;
                return (
                  <tr key={c.id} className="hover:bg-[#1C1A18]/70 align-top">
                    <td className="p-3 font-medium">{c.name}</td>
                    <td className="p-3 font-mono text-xs text-stone-400">{c.endpoint}</td>
                    <td className="p-3 text-xs text-stone-300">
                      {c.node_id > 0 ? (
                        <span>
                          {agent ? `${agent.online ? '🟢' : '🟠'} ${agent.name}` : `Agent #${c.node_id}`}
                        </span>
                      ) : (
                        <span className="text-orange-400">
                          {t('⚠️ À recréer (accès direct supprimé)', '⚠️ Recreate (direct access removed)')}
                        </span>
                      )}
                    </td>
                    <td className="p-3 font-mono text-xs text-stone-400">{c.token_id}</td>
                    <td className="p-3 text-right whitespace-nowrap">
                      <div className="flex flex-col items-end gap-1">
                        <div className="flex items-center gap-2">
                          <button
                            onClick={() => test(c)}
                            disabled={testing === c.id || c.node_id <= 0}
                            className={ghostBtn}
                          >
                            <RefreshCw className={`w-3.5 h-3.5 ${testing === c.id ? 'animate-spin' : ''}`} />
                            {t('Tester', 'Test')}
                          </button>
                          <button onClick={() => remove(c.id)} className={dangerBtn}>
                            <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                          </button>
                        </div>
                        {testResults[c.id] && (
                          <span className="max-w-64 text-right text-[11px] text-stone-400 break-words">
                            {testResults[c.id]}
                          </span>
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
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* SSH bastion connections                                            */
/* ------------------------------------------------------------------ */

interface SshHost {
  id: number;
  name: string;
  host: string;
  port: number;
  username: string;
}

interface ViewedSshKey {
  name: string;
  publicKey: string;
  fingerprint: string;
}

export function SshSettings({ isAdmin = false }: { isAdmin?: boolean }) {
  const [hosts, setHosts] = useState<SshHost[]>([]);
  const [form, setForm] = useState({ name: '', host: '', port: 22, username: '' });
  const [createdKey, setCreatedKey] = useState<{ name: string; publicKey: string } | null>(null);
  const [viewedKey, setViewedKey] = useState<ViewedSshKey | null>(null);
  const [keyLoading, setKeyLoading] = useState<number | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { t } = useI18n();

  const load = async () => {
    const res = await fetch('/api/ssh/hosts');
    if (res.ok) setHosts((await res.json()) ?? []);
  };

  useEffect(() => {
    load();
  }, []);

  const create = async (e: FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const res = await fetch('/api/ssh/hosts', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...form, port: Number(form.port) || 22 }),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const host = await res.json();
      setCreatedKey({ name: host.name, publicKey: host.public_key || '' });
      setForm({ name: '', host: '', port: 22, username: '' });
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const remove = async (id: number) => {
    if (!confirm(t('Supprimer cet hôte SSH ?', 'Remove this SSH host?'))) return;
    setError(null);
    const res = await fetch(`/api/ssh/hosts/${id}`, { method: 'DELETE' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    load();
  };

  const showKey = async (h: SshHost) => {
    setError(null);
    setKeyLoading(h.id);
    try {
      const res = await fetch(`/api/ssh/hosts/${h.id}/public-key`, { cache: 'no-store' });
      const text = await res.text();
      if (!res.ok) {
        setError(text);
        return;
      }
      const data = JSON.parse(text);
      setViewedKey({
        name: data.name || h.name,
        publicKey: data.public_key || '',
        fingerprint: data.fingerprint || '',
      });
    } catch (err) {
      setError(String(err));
    } finally {
      setKeyLoading(null);
    }
  };

  const downloadKey = () => {
    if (!viewedKey) return;
    const value = viewedKey.publicKey.endsWith('\n')
      ? viewedKey.publicKey
      : viewedKey.publicKey + '\n';
    const blob = new Blob([value], { type: 'text/plain' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${viewedKey.name}.pub`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  return (
    <div className="space-y-6 max-w-4xl">
      <div className={cardCls}>
        <SectionTitle
          icon={KeyRound}
          title={t('Nouvelle connexion SSH', 'New SSH connection')}
          subtitle={t(
            "Une paire de clés Ed25519 est générée automatiquement pour l'hôte.",
            'An Ed25519 key pair is generated automatically for the host.'
          )}
        />
        <form onSubmit={create} className="grid grid-cols-1 md:grid-cols-4 gap-4">
          <div>
            <label className={labelCls}>{t('Nom', 'Name')}</label>
            <input
              className={inputCls}
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder={t('ex: web-01', 'e.g. web-01')}
            />
          </div>
          <div>
            <label className={labelCls}>{t('Hôte', 'Host')}</label>
            <input
              className={inputCls}
              value={form.host}
              onChange={(e) => setForm({ ...form, host: e.target.value })}
              placeholder="192.0.2.20"
            />
          </div>
          <div>
            <label className={labelCls}>Port</label>
            <input
              type="number"
              className={inputCls}
              value={form.port}
              onChange={(e) => setForm({ ...form, port: Number(e.target.value) })}
            />
          </div>
          <div>
            <label className={labelCls}>{t('Utilisateur', 'Username')}</label>
            <input
              className={inputCls}
              value={form.username}
              onChange={(e) => setForm({ ...form, username: e.target.value })}
              placeholder="root"
            />
          </div>
          <div className="md:col-span-4">
            <button
              type="submit"
              disabled={loading || !form.name.trim() || !form.host.trim() || !form.username.trim()}
              className={primaryBtn}
            >
              <Plus className="w-4 h-4" />
              {loading ? t('Enregistrement...', 'Saving...') : t("Enregistrer l'hôte", 'Save host')}
            </button>
          </div>
        </form>

        {createdKey && (
          <div className="mt-5 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-4">
            <p className="text-sm text-emerald-300 mb-2">
              {t('Hôte', 'Host')} <span className="font-semibold">{createdKey.name}</span>{' '}
              {t('créé. Ajoutez cette clé publique dans', 'created. Add this public key to')}{' '}
              <code className="font-mono">~/.ssh/authorized_keys</code> :
            </p>
            <div className="flex items-start gap-3">
              <pre className="flex-1 font-mono text-xs text-stone-200 bg-[#121110] p-3 rounded-lg overflow-x-auto whitespace-pre-wrap break-all">
                {createdKey.publicKey}
              </pre>
              <CopyButton text={createdKey.publicKey} />
            </div>
          </div>
        )}

        {error && <ErrorNote message={error} />}
      </div>

      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <SectionTitle icon={KeyRound} title={t('Hôtes enregistrés', 'Saved hosts')} />
          <button onClick={load} className={ghostBtn} type="button">
            <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
          </button>
        </div>
        <div className="overflow-x-auto rounded-lg border border-[#2E2A27]">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-[#2E2A27] text-stone-400">
              <tr>
                <th className="p-3">{t('Nom', 'Name')}</th>
                <th className="p-3">{t('Adresse', 'Address')}</th>
                <th className="p-3">{t('Utilisateur', 'Username')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#2E2A27]/60">
              {hosts.length === 0 && (
                <tr>
                  <td colSpan={4} className="p-4 text-center text-stone-500 text-xs">
                    {t('Aucun hôte SSH enregistré.', 'No SSH host saved.')}
                  </td>
                </tr>
              )}
              {hosts.map((h) => (
                <tr key={h.id} className="hover:bg-[#1C1A18]/70">
                  <td className="p-3 font-medium">{h.name}</td>
                  <td className="p-3 font-mono text-xs text-stone-400">
                    {h.host}:{h.port}
                  </td>
                  <td className="p-3 text-xs text-stone-300">{h.username}</td>
                  <td className="p-3 text-right">
                    <div className="inline-flex items-center gap-2">
                      {isAdmin && (
                        <button
                          onClick={() => showKey(h)}
                          disabled={keyLoading === h.id}
                          className={ghostBtn}
                          title={t('Réafficher la clé publique (admin)', 'Show public key again (admin)')}
                        >
                          {keyLoading === h.id ? (
                            <RefreshCw className="w-3.5 h-3.5 animate-spin" />
                          ) : (
                            <KeyRound className="w-3.5 h-3.5" />
                          )}
                          {t('Clé publique', 'Public key')}
                        </button>
                      )}
                      <button onClick={() => remove(h.id)} className={dangerBtn}>
                        <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!isAdmin && (
          <p className="mt-3 text-[11px] text-stone-500">
            {t(
              "L'affichage des clés publiques est réservé aux administrateurs OIDC.",
              'Public key display is restricted to OIDC administrators.'
            )}
          </p>
        )}
      </div>

      {viewedKey && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm"
          onClick={() => setViewedKey(null)}
        >
          <div
            className="flex max-h-[90vh] w-full max-w-2xl flex-col rounded-xl border border-[#2E2A27] bg-[#1C1A18] shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center gap-3 border-b border-[#2E2A27] p-4">
              <div className="rounded-lg bg-orange-500/10 p-2 text-orange-500">
                <KeyRound className="w-4 h-4" />
              </div>
              <div className="min-w-0">
                <h3 className="font-semibold text-stone-100">
                  {t('Clé publique — {name}', 'Public key — {name}', { name: viewedKey.name })}
                </h3>
                <p className="truncate font-mono text-[11px] text-stone-500">
                  {viewedKey.fingerprint}
                </p>
              </div>
              <button
                onClick={() => setViewedKey(null)}
                className="ml-auto text-stone-400 transition-colors hover:text-white"
                aria-label={t('Fermer', 'Close')}
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="min-h-0 flex-1 overflow-y-auto p-4">
              <p className="mb-3 text-xs text-stone-400">
                {t('Ajoutez cette clé dans', 'Add this key to')}{' '}
                <code className="font-mono">~/.ssh/authorized_keys</code>{' '}
                {t(
                  "de l'utilisateur cible sur l'hôte.",
                  'for the target user on the host.'
                )}
              </p>
              <pre className="max-h-60 overflow-auto whitespace-pre-wrap break-all rounded-lg border border-[#2E2A27] bg-[#121110] p-3 font-mono text-xs text-stone-200">
                {viewedKey.publicKey}
              </pre>
              <p className="mt-3 text-[11px] text-stone-500">
                {t('Empreinte SHA256 :', 'SHA256 fingerprint:')}{' '}
                <span className="font-mono">{viewedKey.fingerprint}</span>
              </p>
            </div>

            <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[#2E2A27] p-4">
              <CopyButton text={viewedKey.publicKey} />
              <button onClick={downloadKey} className={primaryBtn} type="button">
                <Download className="w-4 h-4" /> {t('Télécharger .pub', 'Download .pub')}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* AI Ops worker configuration                                        */
/* ------------------------------------------------------------------ */

interface AiConfig {
  worker_online: boolean;
  model: string;
  base_url: string;
}

export function AiSettings() {
  const [config, setConfig] = useState<AiConfig | null>(null);
  const [loading, setLoading] = useState(false);
  const { t } = useI18n();

  const load = async () => {
    setLoading(true);
    try {
      const res = await fetch('/api/ai/config');
      if (res.ok) setConfig(await res.json());
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  return (
    <div className="space-y-6 max-w-3xl">
      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <SectionTitle
            icon={Bot}
            title={t('Worker IA & Ops', 'AI & Ops worker')}
            subtitle={t(
              'État du worker local qui génère les stacks Compose et diagnostique les régressions.',
              'Status of the local worker that generates Compose stacks and diagnoses regressions.'
            )}
          />
          <button onClick={load} className={ghostBtn} type="button" disabled={loading}>
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} /> {t('Tester', 'Test')}
          </button>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div className="rounded-lg border border-[#2E2A27] bg-[#121110] p-4">
            <p className="text-xs text-stone-500 mb-1">{t('État du worker', 'Worker status')}</p>
            {config ? (
              <span
                className={`inline-flex items-center gap-2 px-2 py-0.5 rounded-full text-xs ${
                  config.worker_online
                    ? 'bg-emerald-500/15 text-emerald-500'
                    : 'bg-red-500/15 text-red-400'
                }`}
              >
                <span
                  className={`w-1.5 h-1.5 rounded-full ${
                    config.worker_online ? 'bg-emerald-500' : 'bg-red-500'
                  }`}
                />
                {config.worker_online ? t('en ligne', 'online') : t('hors ligne', 'offline')}
              </span>
            ) : (
              <span className="text-xs text-stone-500">—</span>
            )}
          </div>
          <div className="rounded-lg border border-[#2E2A27] bg-[#121110] p-4">
            <p className="text-xs text-stone-500 mb-1">{t('Modèle', 'Model')}</p>
            <p className="font-mono text-sm text-stone-200">{config?.model || '—'}</p>
          </div>
          <div className="rounded-lg border border-[#2E2A27] bg-[#121110] p-4 sm:col-span-2">
            <p className="text-xs text-stone-500 mb-1">
              {t('Endpoint du modèle (base URL)', 'Model endpoint (base URL)')}
            </p>
            <p className="font-mono text-xs text-stone-300 break-all">{config?.base_url || '—'}</p>
          </div>
        </div>

        <div className="mt-4 flex items-start gap-2 rounded-lg border border-[#2E2A27] bg-[#1C1A18]/60 p-3 text-xs text-stone-400">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0 text-orange-500" />
          <p>
            {t(
              "La configuration du worker IA (modèle, endpoint, clé API) se définit via les variables d'environnement du conteneur :",
              'The AI worker configuration (model, endpoint, API key) is set through the container environment variables:'
            )}{' '}
            <code className="font-mono">AI_BASE_URL</code>,{' '}
            <code className="font-mono">AI_MODEL</code>, <code className="font-mono">AI_API_KEY</code>.{' '}
            {t(
              'Modifiez ces variables puis redémarrez le conteneur pour les appliquer.',
              'Change these variables then restart the container to apply them.'
            )}
          </p>
        </div>
      </div>
    </div>
  );
}
