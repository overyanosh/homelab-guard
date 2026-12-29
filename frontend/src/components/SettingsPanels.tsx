import { useEffect, useMemo, useState } from 'react';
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
  ShieldCheck,
  Download,
  X,
  Pencil,
  Search,
  Clock,
  RotateCcw,
} from 'lucide-react';
import { useI18n } from '../i18n';

const cardCls = 'rounded-xl border border-line bg-panel/40 p-5';
const inputCls =
  'w-full rounded-lg border border-line bg-app px-3 py-2 text-sm text-ink placeholder-faint focus:border-orange-500 focus:outline-none';
const labelCls = 'block text-xs font-medium text-muted mb-1';
const primaryBtn =
  'inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-orange-600 hover:bg-orange-500 text-sm font-medium disabled:opacity-50 transition-colors';
const dangerBtn =
  'inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-red-500/10 text-red-400 hover:bg-red-500/20 text-xs font-medium transition-colors disabled:opacity-40 disabled:cursor-not-allowed';
const ghostBtn =
  'inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-control hover:bg-control-hover text-sm transition-colors';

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
        <h2 className="font-semibold text-ink">{title}</h2>
        {subtitle && <p className="text-xs text-faint mt-0.5">{subtitle}</p>}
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
  install_mode?: string;
  capabilities?: string[];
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

interface UpdateWindowResult {
  node: string;
  container?: string;
  status: string;
  message?: string;
}

interface UpdateWindowRun {
  started_at: string;
  finished_at?: string;
  occurrence: string;
  results?: UpdateWindowResult[];
  updated: number;
  failed: number;
}

interface UpdateWindowConfig {
  enabled: boolean;
  days: number[];
  start: string;
  duration_minutes: number;
  include_stateful: boolean;
  remote: boolean;
}

interface UpdateWindowStatus {
  active: boolean;
  occurrence?: string;
  running?: boolean;
  last_run?: UpdateWindowRun | null;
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

interface ExportStackItem {
  name: string;
  total: number;
  services?: { service: string }[];
}

interface ExportContainerItem {
  id: string;
  names: string[];
  stack?: string;
  state?: string;
}

const nodeHasDocker = (node: AgentNode) =>
  node.kind === 'docker' || (node.capabilities ?? []).includes('docker');

export function DockerSettings({ onNodesChanged, canManageAgents = false, canSettingsWrite = false, showAgents = false }: { onNodesChanged?: () => void; canManageAgents?: boolean; canSettingsWrite?: boolean; showAgents?: boolean }) {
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
  const [updateWindow, setUpdateWindow] = useState<UpdateWindowConfig | null>(null);
  const [updateWindowStatus, setUpdateWindowStatus] = useState<UpdateWindowStatus | null>(null);
  const [updateWindowSaving, setUpdateWindowSaving] = useState(false);
  const [updateWindowMsg, setUpdateWindowMsg] = useState<string | null>(null);
  const [updateWindowError, setUpdateWindowError] = useState<string | null>(null);
  const [rollbackDays, setRollbackDays] = useState<number | null>(null);
  const [rollbackSaving, setRollbackSaving] = useState(false);
  const [rollbackMsg, setRollbackMsg] = useState<string | null>(null);
  const [rollbackError, setRollbackError] = useState<string | null>(null);
  const [rollbackCleaning, setRollbackCleaning] = useState(false);
  const [rollbackRemoved, setRollbackRemoved] = useState<string[]>([]);
  const [exportNode, setExportNode] = useState('0');
  const [exportStacks, setExportStacks] = useState<ExportStackItem[]>([]);
  const [exportContainers, setExportContainers] = useState<ExportContainerItem[]>([]);
  const [exportMode, setExportMode] = useState<'all' | 'selection'>('all');
  const [selectedExportStacks, setSelectedExportStacks] = useState<Record<string, boolean>>({});
  const [selectedExportContainers, setSelectedExportContainers] = useState<Record<string, boolean>>({});
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState<string | null>(null);
  const [exportNotice, setExportNotice] = useState<string | null>(null);
  const { t } = useI18n();

  const load = async () => {
    const res = await fetch('/api/nodes');
    if (res.ok) {
      const list = ((await res.json()) ?? []) as AgentNode[];
      // Only agents allowed to manage a container engine are relevant here.
      setNodes(list.filter((n) => nodeHasDocker(n)));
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

  const loadRollback = async () => {
    try {
      const res = await fetch('/api/settings/rollback', { cache: 'no-store' });
      if (res.ok) {
        const data = await res.json();
        setRollbackDays(Number(data.retention_days ?? 0));
      }
    } catch {
      /* ignore */
    }
  };

  const loadUpdateWindow = async () => {
    try {
      const res = await fetch('/api/settings/update-window', { cache: 'no-store' });
      if (res.ok) {
        const data = await res.json();
        setUpdateWindow(data.config ?? null);
        setUpdateWindowStatus(data.status ?? null);
      }
    } catch {
      /* ignore */
    }
  };

  const loadExportItems = async (nodeId: string) => {
    try {
      const base = nodeId === '0' ? '/api/docker' : `/api/nodes/${nodeId}`;
      const [stacksRes, containersRes] = await Promise.all([
        fetch(`${base}/stacks`, { cache: 'no-store' }),
        fetch(`${base}/containers`, { cache: 'no-store' }),
      ]);
      if (stacksRes.ok) {
        setExportStacks(((await stacksRes.json()) ?? []) as ExportStackItem[]);
      }
      if (containersRes.ok) {
        const containers = ((await containersRes.json()) ?? []) as ExportContainerItem[];
        setExportContainers(containers.filter((c) => !c.stack));
      }
    } catch {
      /* ignore: the export card still shows the all/selection buttons */
    }
  };

  useEffect(() => {
    load();
    loadCritical();
    loadUpdateWindow();
    loadRollback();
  }, []);

  useEffect(() => {
    loadExportItems(exportNode);
    setSelectedExportStacks({});
    setSelectedExportContainers({});
    setExportNotice(null);
    setExportError(null);
  }, [exportNode]);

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

  const saveUpdateWindow = async () => {
    if (!updateWindow) return;
    setUpdateWindowSaving(true);
    setUpdateWindowMsg(null);
    setUpdateWindowError(null);
    try {
      const res = await fetch('/api/settings/update-window', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(updateWindow),
      });
      const text = await res.text();
      if (!res.ok) {
        setUpdateWindowError(text);
        return;
      }
      const data = JSON.parse(text);
      setUpdateWindow(data.config ?? updateWindow);
      if (data.status) setUpdateWindowStatus(data.status);
      setUpdateWindowMsg(t('Créneau de mise à jour enregistré.', 'Update window saved.'));
    } catch (err) {
      setUpdateWindowError(String(err));
    } finally {
      setUpdateWindowSaving(false);
    }
  };

  const saveRollback = async () => {
    if (rollbackDays === null) return;
    setRollbackSaving(true);
    setRollbackMsg(null);
    setRollbackError(null);
    try {
      const res = await fetch('/api/settings/rollback', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ retention_days: rollbackDays }),
      });
      const text = await res.text();
      if (!res.ok) {
        setRollbackError(text);
        return;
      }
      const data = JSON.parse(text);
      setRollbackDays(Number(data.retention_days ?? rollbackDays));
      setRollbackMsg(t('Durée de conservation enregistrée.', 'Retention saved.'));
    } catch (err) {
      setRollbackError(String(err));
    } finally {
      setRollbackSaving(false);
    }
  };

  const cleanupRollbacks = async () => {
    setRollbackCleaning(true);
    setRollbackMsg(null);
    setRollbackError(null);
    setRollbackRemoved([]);
    try {
      const res = await fetch('/api/settings/rollback/cleanup', { method: 'POST' });
      const text = await res.text();
      if (!res.ok) {
        setRollbackError(text);
        return;
      }
      const data = JSON.parse(text);
      const removed = Array.isArray(data.removed) ? (data.removed as string[]) : [];
      setRollbackRemoved(removed);
      setRollbackMsg(
        t(
          `${removed.length} rollback(s) supprimé(s).`,
          `${removed.length} rollback(s) removed.`
        )
      );
    } catch (err) {
      setRollbackError(String(err));
    } finally {
      setRollbackCleaning(false);
    }
  };

  const toggleUpdateWindowDay = (day: number) => {
    setUpdateWindow((prev) => {
      if (!prev) return prev;
      const days = prev.days.includes(day)
        ? prev.days.filter((value) => value !== day)
        : [...prev.days, day].sort((a, b) => a - b);
      return { ...prev, days };
    });
  };

  const exportConfigurations = async () => {    const stacks = Object.entries(selectedExportStacks)
      .filter(([, selected]) => selected)
      .map(([name]) => name);
    const containers = Object.entries(selectedExportContainers)
      .filter(([, selected]) => selected)
      .map(([id]) => id);
    if (exportMode === 'selection' && stacks.length === 0 && containers.length === 0) {
      setExportError(t('Sélectionnez au moins une configuration.', 'Select at least one configuration.'));
      return;
    }
    setExporting(true);
    setExportError(null);
    setExportNotice(null);
    try {
      const params = new URLSearchParams();
      if (exportNode !== '0') params.set('node', exportNode);
      if (exportMode === 'all') {
        params.set('all', 'true');
      } else {
        if (stacks.length > 0) params.set('stacks', stacks.join(','));
        if (containers.length > 0) params.set('containers', containers.join(','));
      }
      const res = await fetch(`/api/docker/config/export?${params.toString()}`, { cache: 'no-store' });
      if (!res.ok) {
        setExportError(await res.text());
        return;
      }
      const blob = await res.blob();
      const disposition = res.headers.get('Content-Disposition') || '';
      const match = disposition.match(/filename="?([^"]+)"?/i);
      const filename = match?.[1] || 'homelab-guard-configs.zip';
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
      setExportNotice(
        t(
          'Archive exportée. Elle peut contenir des secrets : conservez-la de façon protégée.',
          'Archive exported. It may contain secrets: store it securely.'
        )
      );
    } catch (err) {
      setExportError(String(err));
    } finally {
      setExporting(false);
    }
  };

  const selectAllExportItems = () => {
    setSelectedExportStacks(Object.fromEntries(exportStacks.map((stack) => [stack.name, true])));
    setSelectedExportContainers(
      Object.fromEntries(exportContainers.map((container) => [container.id, true]))
    );
  };

  const clearExportSelection = () => {
    setSelectedExportStacks({});
    setSelectedExportContainers({});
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

  const updateWindowDayOptions = [
    { value: 1, fr: 'Lun', en: 'Mon' },
    { value: 2, fr: 'Mar', en: 'Tue' },
    { value: 3, fr: 'Mer', en: 'Wed' },
    { value: 4, fr: 'Jeu', en: 'Thu' },
    { value: 5, fr: 'Ven', en: 'Fri' },
    { value: 6, fr: 'Sam', en: 'Sat' },
    { value: 0, fr: 'Dim', en: 'Sun' },
  ];

  const updateResultLabel = (status: string) => {
    switch (status) {
      case 'promoted':
      case 'updated':
        return t('mis à jour', 'updated');
      case 'rolled-back':
        return t('restauré', 'rolled back');
      case 'test-failed':
        return t('test échoué', 'test failed');
      case 'failed':
        return t('échec', 'failed');
      case 'critical-hold':
        return t('critique, ignoré', 'critical, held');
      case 'stateful-hold':
        return t('avec état, ignoré', 'stateful, held');
      case 'schedule-hold':
        return t('hors horaire', 'outside schedule');
      case 'up-to-date':
        return t('déjà à jour', 'up to date');
      case 'error':
        return t('erreur', 'error');
      default:
        return status;
    }
  };

  return (
    <div className="space-y-6 max-w-4xl">
      {showAgents && (<>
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
            <button type="submit" disabled={!canManageAgents || loading || !name.trim()} className={primaryBtn}>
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
              <pre className="flex-1 font-mono text-xs text-ink bg-app p-3 rounded-lg overflow-x-auto whitespace-pre">
                {deployCmd}
              </pre>
              <CopyButton text={deployCmd} />
            </div>
            <p className="text-xs text-faint mt-2">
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
        <div className="overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-line text-muted">
              <tr>
                <th className="p-3">{t('Nom', 'Name')}</th>
                <th className="p-3">{t('État', 'State')}</th>
                <th className="p-3">{t('Enregistré le', 'Registered')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {nodes.length === 0 && (
                <tr>
                  <td colSpan={4} className="p-4 text-center text-faint text-xs">
                    {t('Aucun agent enregistré.', 'No registered agent.')}
                  </td>
                </tr>
              )}
              {nodes.map((n) => {
                const local = Boolean(n.local);
                return (
                  <tr key={n.id} className="hover:bg-panel/70">
                    <td className="p-3">
                      {editingId === n.id ? (
                        <div className="flex items-center gap-2">
                          <input
                            autoFocus
                            className="w-52 rounded-md border border-line bg-app px-2 py-1 text-sm text-ink focus:border-orange-500 focus:outline-none"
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
                            className="p-1.5 rounded bg-control text-muted hover:bg-control-hover disabled:opacity-40"
                            title={t('Annuler', 'Cancel')}
                          >
                            <X className="w-3.5 h-3.5" />
                          </button>
                        </div>
                      ) : (
                        <div className="flex items-center gap-2">
                          <span className="font-medium">{n.name}</span>
                          {local && (
                            <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] bg-control text-muted">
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
                            : 'bg-control text-muted'
                        }`}
                      >
                        {n.online ? t('en ligne', 'online') : t('hors ligne', 'offline')}
                      </span>
                    </td>
                    <td className="p-3 text-xs text-faint">{n.created_at || '—'}</td>
                    <td className="p-3 text-right">
                      <div className="inline-flex items-center gap-2">
                        {canManageAgents && editingId !== n.id && (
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
                          disabled={!canManageAgents || local}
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

      </>)}

      <div className={cardCls}>
        <div className="flex flex-wrap items-start justify-between gap-3 mb-4">
          <SectionTitle
            icon={Download}
            title={t('Exporter les configurations Docker', 'Export Docker configurations')}
            subtitle={t(
              "Télécharge une archive ZIP avec les fichiers docker-compose.yml et .env, en local ou depuis un agent, pour une ou plusieurs stacks ou conteneurs.",
              'Download a ZIP archive with docker-compose.yml and .env files, locally or from an agent, for one or more stacks or containers.'
            )}
          />
        </div>

        {!canSettingsWrite ? (
          <p className="text-xs text-amber-400">
            {t(
              "L'export des configurations est réservé aux administrateurs OIDC.",
              'Configuration export is restricted to OIDC administrators.'
            )}
          </p>
        ) : (
          <>
            <div className="rounded-lg border border-amber-500/30 bg-amber-950/20 p-3 text-xs text-amber-300">
              {t(
                "L'archive peut contenir des secrets présents dans les fichiers .env. Conservez-la de façon protégée et ne la committez jamais.",
                'The archive may contain secrets from .env files. Store it securely and never commit it.'
              )}
            </div>

            <div className="mt-4 flex flex-wrap items-center gap-3">
              <label className="text-xs font-medium text-muted" htmlFor="export-node">
                {t('Environnement', 'Environment')}
              </label>
              <select
                id="export-node"
                className={`${inputCls} max-w-xs`}
                value={exportNode}
                onChange={(e) => setExportNode(e.target.value)}
              >
                <option value="0">{t('Local', 'Local')}</option>
                {nodes
                  .filter((node) => !node.local)
                  .map((node) => (
                    <option key={node.id} value={node.id}>
                      {node.name}
                      {node.online === false ? ` (${t('hors ligne', 'offline')})` : ''}
                    </option>
                  ))}
              </select>
            </div>

            <div className="mt-4 flex flex-wrap gap-4 text-sm text-ink-soft">
              <label className="inline-flex items-center gap-2">
                <input
                  type="radio"
                  name="export-mode"
                  checked={exportMode === 'all'}
                  onChange={() => setExportMode('all')}
                  className="h-4 w-4 accent-orange-500"
                />
                {t('Exportation totale', 'Full export')}
              </label>
              <label className="inline-flex items-center gap-2">
                <input
                  type="radio"
                  name="export-mode"
                  checked={exportMode === 'selection'}
                  onChange={() => setExportMode('selection')}
                  className="h-4 w-4 accent-orange-500"
                />
                {t('Exportation partielle', 'Partial export')}
              </label>
            </div>

            {exportMode === 'selection' && (
              <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
                <div>
                  <div className="mb-2 flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-muted">
                      {t('Stacks ({n})', 'Stacks ({n})', { n: exportStacks.length })}
                    </span>
                    <div className="flex gap-2">
                      <button type="button" onClick={selectAllExportItems} className={ghostBtn}>
                        {t('Tout', 'All')}
                      </button>
                      <button type="button" onClick={clearExportSelection} className={ghostBtn}>
                        {t('Vider', 'Clear')}
                      </button>
                    </div>
                  </div>
                  <div className="max-h-64 overflow-y-auto rounded-lg border border-line bg-app p-2">
                    {exportStacks.length === 0 ? (
                      <p className="p-2 text-xs text-faint">{t('Aucune stack disponible.', 'No stack available.')}</p>
                    ) : (
                      exportStacks.map((stack) => (
                        <label key={stack.name} className="flex items-center gap-2 rounded px-2 py-1.5 text-sm hover:bg-panel/60">
                          <input
                            type="checkbox"
                            className="h-4 w-4 accent-orange-500"
                            checked={Boolean(selectedExportStacks[stack.name])}
                            onChange={(e) =>
                              setSelectedExportStacks((prev) => ({ ...prev, [stack.name]: e.target.checked }))
                            }
                          />
                          <span className="min-w-0 flex-1 truncate">{stack.name}</span>
                          <span className="text-[10px] text-faint">{stack.total}</span>
                        </label>
                      ))
                    )}
                  </div>
                </div>

                <div>
                  <div className="mb-2 flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-muted">
                      {t('Conteneurs hors stack ({n})', 'Standalone containers ({n})', { n: exportContainers.length })}
                    </span>
                  </div>
                  <div className="max-h-64 overflow-y-auto rounded-lg border border-line bg-app p-2">
                    {exportContainers.length === 0 ? (
                      <p className="p-2 text-xs text-faint">{t('Aucun conteneur hors stack.', 'No standalone container.')}</p>
                    ) : (
                      exportContainers.map((container) => {
                        const containerName = container.names?.[0]?.replace(/^\//, '') || container.id;
                        return (
                          <label key={container.id} className="flex items-center gap-2 rounded px-2 py-1.5 text-sm hover:bg-panel/60">
                            <input
                              type="checkbox"
                              className="h-4 w-4 accent-orange-500"
                              checked={Boolean(selectedExportContainers[container.id])}
                              onChange={(e) =>
                                setSelectedExportContainers((prev) => ({ ...prev, [container.id]: e.target.checked }))
                              }
                            />
                            <span className="min-w-0 flex-1 truncate">{containerName}</span>
                            <span className="text-[10px] text-faint">{container.state || ''}</span>
                          </label>
                        );
                      })
                    )}
                  </div>
                </div>
              </div>
            )}

            <div className="mt-4 flex flex-wrap items-center gap-3">
              <button
                type="button"
                onClick={exportConfigurations}
                disabled={exporting || !canSettingsWrite}
                className={primaryBtn}
              >
                <Download className="w-4 h-4" />
                {exporting ? t('Export en cours...', 'Exporting...') : t('Exporter (.zip)', 'Export (.zip)')}
              </button>
              {exportNotice && <span className="text-xs text-emerald-400">{exportNotice}</span>}
            </div>
            {exportError && <ErrorNote message={exportError} />}
          </>
        )}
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
            <button onClick={resetCritical} disabled={!canSettingsWrite || criticalSaving} className={ghostBtn} type="button">
              <RefreshCw className="w-4 h-4" /> {t('Défauts', 'Defaults')}
            </button>
            <button
              onClick={saveCritical}
              disabled={!canSettingsWrite || criticalSaving || !critical}
              className={primaryBtn}
              type="button"
            >
              <Save className="w-4 h-4" />
              {criticalSaving ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
            </button>
          </div>
        </div>

        {!critical ? (
          <p className="text-xs text-faint">{t('Chargement…', 'Loading…')}</p>
        ) : (
          <>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 mb-4">
              <label className="flex items-start gap-2 rounded-lg border border-line bg-app p-3 text-xs text-ink-soft">
                <input
                  type="checkbox"
                  className="mt-0.5 h-4 w-4 accent-orange-500"
                  checked={critical.enabled}
                  onChange={(e) =>
                    setCritical((prev) => (prev ? { ...prev, enabled: e.target.checked } : prev))
                  }
                />
                <span>
                  <strong className="text-ink">
                    {t('Détection automatique', 'Automatic detection')}
                  </strong>
                  <br />
                  {t(
                    "Protège immédiatement les conteneurs dont l'image ou le nom correspond, même sans label.",
                    'Immediately protects containers whose image or name matches, even without a label.'
                  )}
                </span>
              </label>
              <label className="flex items-start gap-2 rounded-lg border border-line bg-app p-3 text-xs text-ink-soft">
                <input
                  type="checkbox"
                  className="mt-0.5 h-4 w-4 accent-orange-500"
                  checked={critical.inject_labels}
                  onChange={(e) =>
                    setCritical((prev) => (prev ? { ...prev, inject_labels: e.target.checked } : prev))
                  }
                />
                <span>
                  <strong className="text-ink">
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

            <div className="overflow-x-auto rounded-lg border border-line">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-line text-muted">
                  <tr>
                    <th className="p-3 w-16">{t('Actif', 'Enabled')}</th>
                    <th className="p-3 w-48">{t('Type', 'Type')}</th>
                    <th className="p-3">{t('Motifs (séparés par des virgules)', 'Patterns (comma-separated)')}</th>
                    <th className="p-3 w-16 text-right">—</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line/60">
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
                        <span className="mt-1 block font-mono text-[10px] text-faint">{c.id}</span>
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
                        {canSettingsWrite && (
                          <button
                            onClick={() => removeCategory(c.id)}
                            className={dangerBtn}
                            title={t('Supprimer ce type', 'Remove this type')}
                            type="button"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        )}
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
              <p className="text-[11px] text-faint">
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

      <div className={cardCls}>
        <div className="flex flex-wrap items-start justify-between gap-3 mb-4">
          <SectionTitle
            icon={Clock}
            title={t('Créneau de mise à jour automatique', 'Automatic update window')}
            subtitle={t(
              "Fenêtre pendant laquelle Guard applique les mises à jour des conteneurs marqués guard.update.mode=auto. Les services critiques sont toujours exclus, et les services avec état (bases de données) seulement si vous l'autorisez.",
              'Window during which Guard applies updates to containers labelled guard.update.mode=auto. Critical services are always excluded, and stateful services (databases) only if you allow it.'
            )}
          />
          <button
            onClick={saveUpdateWindow}
            disabled={!canSettingsWrite || updateWindowSaving || !updateWindow}
            className={primaryBtn}
            type="button"
          >
            <Save className="w-4 h-4" />
            {updateWindowSaving ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
          </button>
        </div>

        {!updateWindow ? (
          <p className="text-xs text-faint">{t('Chargement…', 'Loading…')}</p>
        ) : (
          <>
            <label className="flex items-start gap-2 rounded-lg border border-line bg-app p-3 text-xs text-ink-soft">
              <input
                type="checkbox"
                className="mt-0.5 h-4 w-4 accent-orange-500"
                checked={updateWindow.enabled}
                onChange={(e) =>
                  setUpdateWindow((prev) => (prev ? { ...prev, enabled: e.target.checked } : prev))
                }
              />
              <span>
                <strong className="text-ink">
                  {t('Activer le créneau automatique', 'Enable the automatic window')}
                </strong>
                <br />
                {t(
                  "Une seule exécution par créneau. Un échec restaure automatiquement la version précédente et n'interrompt pas les services suivants.",
                  'One run per window. A failure automatically restores the previous version and stops the remaining services.'
                )}
              </span>
            </label>

            <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
              <div>
                <label className={labelCls}>{t('Jours', 'Days')}</label>
                <div className="flex flex-wrap gap-2">
                  {updateWindowDayOptions.map((day) => {
                    const selected = updateWindow.days.includes(day.value);
                    return (
                      <button
                        key={day.value}
                        type="button"
                        onClick={() => toggleUpdateWindowDay(day.value)}
                        className={`px-2.5 py-1 rounded-md text-xs font-medium transition-colors ${
                          selected
                            ? 'bg-orange-600 text-white'
                            : 'bg-control text-muted hover:bg-control-hover'
                        }`}
                      >
                        {t(day.fr, day.en)}
                      </button>
                    );
                  })}
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className={labelCls}>{t('Début', 'Start')}</label>
                  <input
                    type="time"
                    className={inputCls}
                    value={updateWindow.start}
                    onChange={(e) =>
                      setUpdateWindow((prev) => (prev ? { ...prev, start: e.target.value } : prev))
                    }
                  />
                </div>
                <div>
                  <label className={labelCls}>{t('Durée (min)', 'Duration (min)')}</label>
                  <input
                    type="number"
                    min={5}
                    max={1440}
                    step={5}
                    className={inputCls}
                    value={updateWindow.duration_minutes}
                    onChange={(e) =>
                      setUpdateWindow((prev) =>
                        prev ? { ...prev, duration_minutes: Number(e.target.value) } : prev
                      )
                    }
                  />
                </div>
              </div>
            </div>

            <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2">
              <label className="flex items-start gap-2 rounded-lg border border-line bg-app p-3 text-xs text-ink-soft">
                <input
                  type="checkbox"
                  className="mt-0.5 h-4 w-4 accent-orange-500"
                  checked={updateWindow.include_stateful}
                  onChange={(e) =>
                    setUpdateWindow((prev) =>
                      prev ? { ...prev, include_stateful: e.target.checked } : prev
                    )
                  }
                />
                <span>
                  <strong className="text-ink">
                    {t('Inclure les services avec état', 'Include stateful services')}
                  </strong>
                  <br />
                  {t(
                    'Bases de données et courtiers de messages. Une migration de schéma n’est pas annulée par un rollback : sauvegardez avant.',
                    'Databases and message brokers. A schema migration is not undone by a rollback: back up first.'
                  )}
                </span>
              </label>
              <label className="flex items-start gap-2 rounded-lg border border-line bg-app p-3 text-xs text-ink-soft">
                <input
                  type="checkbox"
                  className="mt-0.5 h-4 w-4 accent-orange-500"
                  checked={updateWindow.remote}
                  onChange={(e) =>
                    setUpdateWindow((prev) => (prev ? { ...prev, remote: e.target.checked } : prev))
                  }
                />
                <span>
                  <strong className="text-ink">
                    {t('Inclure les agents distants', 'Include remote agents')}
                  </strong>
                  <br />
                  {t(
                    'Les agents connectés appliquent le même créneau sur leurs propres conteneurs.',
                    'Connected agents apply the same window to their own containers.'
                  )}
                </span>
              </label>
            </div>

            <div className="mt-4 rounded-lg border border-line bg-app p-3 text-xs text-ink-soft">
              <p>
                {t('Seuls les conteneurs portant ', 'Only containers with ')}
                <code className="font-mono">guard.enable: "true"</code>{' '}
                {t('et ', 'and ')}
                <code className="font-mono">guard.update.mode: "auto"</code>{' '}
                {t(
                  'sont mis à jour. Le label guard.update.schedule permet de restreindre encore la fenêtre.',
                  'are updated. The guard.update.schedule label can narrow the window further.'
                )}
              </p>
              {updateWindowStatus?.active && (
                <p className="mt-2 text-emerald-400">
                  {updateWindowStatus.running
                    ? t('Créneau actif : mise à jour en cours…', 'Window active: update running…')
                    : t(
                        'Créneau actif : exécution planifiée pour cette occurrence.',
                        'Window active: run scheduled for this occurrence.'
                      )}
                </p>
              )}
            </div>

            {updateWindowStatus?.last_run && (
              <div className="mt-4">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <span className="text-xs font-medium text-muted">
                    {t('Dernière exécution', 'Last run')} —{' '}
                    {updateWindowStatus.last_run.started_at}
                  </span>
                  <span className="text-xs text-faint">
                    {t('{updated} mis à jour, {failed} échec(s)', '{updated} updated, {failed} failed', {
                      updated: updateWindowStatus.last_run.updated,
                      failed: updateWindowStatus.last_run.failed,
                    })}
                  </span>
                </div>
                <div className="max-h-52 overflow-y-auto rounded-lg border border-line bg-app">
                  <table className="w-full text-left text-xs">
                    <tbody className="divide-y divide-line/60">
                      {(updateWindowStatus.last_run.results ?? []).map((result, index) => (
                        <tr key={`${result.node}-${result.container}-${index}`}>
                          <td className="p-2 font-mono text-faint">{result.node}</td>
                          <td className="p-2 font-medium">{result.container || '—'}</td>
                          <td className="p-2">{updateResultLabel(result.status)}</td>
                          <td className="p-2 text-faint">{result.message || ''}</td>
                        </tr>
                      ))}
                      {(updateWindowStatus.last_run.results ?? []).length === 0 && (
                        <tr>
                          <td className="p-3 text-center text-faint" colSpan={4}>
                            {t('Aucun conteneur éligible.', 'No eligible container.')}
                          </td>
                        </tr>
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            )}

            {updateWindowMsg && <p className="mt-3 text-xs text-emerald-300">{updateWindowMsg}</p>}
            {updateWindowError && <ErrorNote message={updateWindowError} />}
          </>
        )}
      </div>

      <div className={cardCls}>
        <div className="flex flex-wrap items-start justify-between gap-3 mb-4">
          <SectionTitle
            icon={RotateCcw}
            title={t('Rollbacks et versions précédentes', 'Rollbacks and previous versions')}
            subtitle={t(
              "Guard conserve une seule version précédente par conteneur. Les rollbacks plus anciens sont supprimés automatiquement. La durée ci-dessous s'applique au rollback conservé, sur le serveur et les agents.",
              'Guard keeps one previous version per container. Older rollbacks are removed automatically. The duration below applies to the kept rollback, on the server and agents.'
            )}
          />
        </div>
        <div className="flex flex-wrap items-end gap-3">
          <label className="flex flex-col gap-1">
            <span className="text-xs text-muted">{t('Conservation (jours)', 'Retention (days)')}</span>
            <input
              type="number"
              min={0}
              max={3650}
              className={`${inputCls} w-32`}
              value={rollbackDays ?? 0}
              onChange={(e) => setRollbackDays(Math.max(0, Math.min(3650, Number(e.target.value) || 0)))}
              disabled={!canSettingsWrite}
            />
          </label>
          <button
            onClick={saveRollback}
            disabled={!canSettingsWrite || rollbackSaving || rollbackDays === null}
            className={primaryBtn}
            type="button"
          >
            <Save className="w-4 h-4" />
            {rollbackSaving ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
          </button>
          <button
            onClick={cleanupRollbacks}
            disabled={!canSettingsWrite || rollbackCleaning}
            className={ghostBtn}
            type="button"
          >
            <Trash2 className="w-4 h-4" />
            {rollbackCleaning ? t('Nettoyage...', 'Cleaning...') : t('Nettoyer maintenant', 'Clean now')}
          </button>
        </div>
        <p className="mt-2 text-[11px] text-faint">
          {t(
            '0 = conservation illimitée (un seul rollback par conteneur reste garanti). La purge s’exécute au démarrage puis toutes les 6 heures.',
            '0 = unlimited retention (one rollback per container is still guaranteed). Cleanup runs at startup and every 6 hours.'
          )}
        </p>
        {rollbackRemoved.length > 0 && (
          <p className="mt-2 text-[11px] text-faint break-words">
            {t('Supprimés : ', 'Removed: ')}
            {rollbackRemoved.join(', ')}
          </p>
        )}
        {rollbackMsg && <p className="mt-3 text-xs text-emerald-300">{rollbackMsg}</p>}
        {rollbackError && <ErrorNote message={rollbackError} />}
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
  endpoint: string;
  tokenID: string;
  tokenSecret: string;
  insecureTLS: boolean;
  serverUrl: string;
  enrollToken: string;
}

function shellQuote(value: string) {
  return `'${value.replace(/'/g, "'\\''")}'`;
}

export function ProxmoxSettings({ canManage = false, canDelete = false }: { canManage?: boolean; canDelete?: boolean }) {
  const [clusters, setClusters] = useState<PveCluster[]>([]);
  const [agents, setAgents] = useState<PveAgent[]>([]);
  const [form, setForm] = useState({
    name: '',
    endpoint: '',
    token_id: '',
    token_secret: '',
    insecure_tls: true,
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
        endpoint: data.cluster?.endpoint || form.endpoint.trim(),
        tokenID: form.token_id.trim(),
        tokenSecret: form.token_secret,
        insecureTLS: form.insecure_tls,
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
    ? (() => {
        const base = created.serverUrl.replace(/\/+$/, '');
        const lines = [
          `curl -fsSL ${shellQuote(`${base}/install/proxmox-agent.sh`)} | sh -s --`,
          `  --server ${shellQuote(created.serverUrl)}`,
          `  --enroll-token ${shellQuote(created.enrollToken)}`,
          `  --proxmox-url ${shellQuote(created.endpoint)}`,
          `  --proxmox-token-id ${shellQuote(created.tokenID)}`,
          `  --proxmox-token-secret ${shellQuote(created.tokenSecret)}`,
        ];
        if (created.insecureTLS) lines.push('  --insecure-tls');
        return lines.join(' \\\n');
      })()
    : '';

  return (
    <div className="space-y-6 max-w-4xl">
      <div className={cardCls}>
        <SectionTitle
          icon={Server}
          title={t('Nouvel agent Linux natif · Proxmox VE', 'New native Linux agent · Proxmox VE')}
          subtitle={t(
            "L'agent Linux natif installé sur le nœud Proxmox reçoit la capacité Proxmox. Aucun Docker/Podman requis ; l'agent se connecte à Guard en sortie.",
            'The native Linux agent installed on the Proxmox node receives the Proxmox capability. No Docker/Podman required; the agent connects outbound to Guard.'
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
            {form.endpoint.trim().toLowerCase().startsWith('http://') && (
              <p className="mt-1 text-[11px] text-orange-400">
                {t(
                  'Proxmox VE utilise généralement https://…:8006. Vérifiez le schéma avant d’installer l’agent.',
                  'Proxmox VE usually uses https://…:8006. Check the scheme before installing the agent.'
                )}
              </p>
            )}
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
            <label className={labelCls}>{t('URL du serveur Guard', 'Guard server URL')}</label>
            <input
              className={inputCls}
              value={form.serverUrl}
              onChange={(e) => setForm({ ...form, serverUrl: e.target.value })}
              placeholder="https://guard.example.com"
            />
          </div>
          <label className="md:col-span-2 flex items-center gap-2 text-sm text-ink-soft">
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
          <p className="md:col-span-2 text-[11px] text-faint">
            {t(
              "Le token Proxmox est intégré à la commande d'installation, affichée une seule fois, sans passer par Guard.",
              'The Proxmox token is embedded in the one-time install command and never sent to Guard.'
            )}
          </p>
          <div className="md:col-span-2">
            <button
              type="submit"
              disabled={
                !canManage ||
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
                "enregistrée. Installez l'agent sur le nœud Proxmox avec cette commande (affichée une seule fois) :",
                'saved. Install the agent on the Proxmox node with this command (shown only once):'
              )}
            </p>
            <div className="flex items-start gap-3">
              <pre className="flex-1 font-mono text-xs text-ink bg-app p-3 rounded-lg overflow-x-auto whitespace-pre">
                {deployCmd}
              </pre>
              <CopyButton text={deployCmd} />
            </div>
            <p className="text-xs text-faint mt-2">
              {t(
                "Collez cette commande en root sur le nœud Proxmox (ou une machine qui joint l'API Proxmox). L'agent apparaîtra en ligne dans Guard.",
                'Paste this command as root on the Proxmox node (or a machine that can reach the Proxmox API). The agent will appear online in Guard.'
              )}
            </p>
          </div>
        )}

        {error && <ErrorNote message={error} />}
      </div>

      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <SectionTitle icon={Server} title={t('Agents Proxmox (Linux natif)', 'Proxmox agents (native Linux)')} />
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
        <div className="overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-line text-muted">
              <tr>
                <th className="p-3">{t('Cluster', 'Cluster')}</th>
                <th className="p-3">Proxmox</th>
                <th className="p-3">{t('Agent', 'Agent')}</th>
                <th className="p-3">Token</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {clusters.length === 0 && (
                <tr>
                  <td colSpan={5} className="p-4 text-center text-faint text-xs">
                    {t('Aucune connexion Proxmox VE.', 'No Proxmox VE connection.')}
                  </td>
                </tr>
              )}
              {clusters.map((c) => {
                const agent = c.node_id > 0 ? agentFor(c.node_id) : undefined;
                return (
                  <tr key={c.id} className="hover:bg-panel/70 align-top">
                    <td className="p-3 font-medium">{c.name}</td>
                    <td className="p-3 font-mono text-xs text-muted">{c.endpoint}</td>
                    <td className="p-3 text-xs text-ink-soft">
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
                    <td className="p-3 font-mono text-xs text-muted">{c.token_id}</td>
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
                          <button onClick={() => remove(c.id)} disabled={!canDelete} className={dangerBtn}>
                            <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                          </button>
                        </div>
                        {testResults[c.id] && (
                          <span className="max-w-64 text-right text-[11px] text-muted break-words">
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
  node_id?: number;
  host_key_fingerprint?: string;
  expected_host_key_fingerprint?: string;
  host_key_first_seen?: string;
}

interface ViewedSshKey {
  name: string;
  publicKey: string;
  fingerprint: string;
}

// The saved-hosts table lives in a narrow settings column. Keep the full
// fingerprint in the tooltip and display only its first 13 characters.
const compactHostFingerprint = (fingerprint: string) => fingerprint.slice(0, 13);

interface RelayNode {
  id: number;
  name: string;
  kind?: string;
  local?: boolean;
}

export function SshSettings({ isAdmin = false, canCreate = false }: { isAdmin?: boolean; canCreate?: boolean }) {
  const [hosts, setHosts] = useState<SshHost[]>([]);
  const [nodes, setNodes] = useState<RelayNode[]>([]);
  const [form, setForm] = useState({
    name: '',
    host: '',
    port: 22,
    username: '',
    node_id: 0,
    expectedFingerprint: '',
  });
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

  const loadNodes = async () => {
    const res = await fetch('/api/nodes', { cache: 'no-store' });
    if (res.ok) setNodes(((await res.json()) ?? []) as RelayNode[]);
  };

  useEffect(() => {
    load();
    loadNodes();
  }, []);

  const create = async (e: FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const res = await fetch('/api/ssh/hosts', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: form.name,
          host: form.host,
          port: Number(form.port) || 22,
          username: form.username,
          node_id: form.node_id,
          expected_host_key_fingerprint: form.expectedFingerprint.trim(),
        }),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const host = await res.json();
      setCreatedKey({ name: host.name, publicKey: host.public_key || '' });
      setForm({ name: '', host: '', port: 22, username: '', node_id: 0, expectedFingerprint: '' });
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

  const resetHostKey = async (id: number) => {
    if (
      !confirm(
        t(
          "Oublier la clé d'hôte ? La prochaine connexion refera un TOFU.",
          'Forget the host key? The next connection will re-run TOFU.'
        )
      )
    )
      return;
    setError(null);
    const res = await fetch(`/api/ssh/hosts/${id}/host-key`, { method: 'DELETE' });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    load();
  };

  const updateRelay = async (host: SshHost, nodeID: number) => {
    const current = host.node_id || 0;
    if (nodeID !== current) {
      const ok = confirm(
        t(
          "Changer l'agent relais génère une nouvelle paire de clés SSH pour cet hôte. Vous devrez ajouter la nouvelle clé publique sur la cible avant de reconnecter. Continuer ?",
          'Changing the relay agent generates a new SSH key pair for this host. You must add the new public key on the target before reconnecting. Continue?'
        )
      );
      if (!ok) return;
    }
    setError(null);
    const res = await fetch(`/api/ssh/hosts/${host.id}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ node_id: nodeID }),
    });
    if (!res.ok) {
      setError(await res.text());
      return;
    }
    const data = await res.json().catch(() => ({}));
    if (data?.changed && data?.public_key) {
      try {
        await navigator.clipboard.writeText(data.public_key);
      } catch {
        /* clipboard may be unavailable */
      }
      alert(
        t(
          `Nouvelle clé publique pour « ${host.name} » (copiée si possible) :

${data.public_key}

Ajoutez-la dans ~/.ssh/authorized_keys de la cible.`,
          `New public key for “${host.name}” (copied when possible):

${data.public_key}

Add it to ~/.ssh/authorized_keys on the target.`
        )
      );
    }
    await load();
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
        {!canCreate && (
          <p className="mb-4 text-xs text-amber-400">
            {t(
              "La création d'un hôte SSH est réservée aux administrateurs.",
              'Creating an SSH host is restricted to administrators.'
            )}
          </p>
        )}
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
          <div>
            <label className={labelCls}>{t('Agent relais', 'Relay agent')}</label>
            <select
              className={inputCls}
              value={form.node_id}
              onChange={(e) => setForm({ ...form, node_id: Number(e.target.value) })}
              title={t('Agent qui ouvre la connexion SSH vers la cible', 'Agent opening the SSH connection to the target')}
            >
              <option value={0}>{t('Agent local par défaut', 'Local agent by default')}</option>
              {nodes.map((n) => (
                <option key={n.id} value={n.id}>{n.name}</option>
              ))}
            </select>
          </div>
          <div className="md:col-span-4">
            <label className={labelCls}>
              {t('Empreinte SHA256 attendue (optionnel)', 'Expected SHA256 fingerprint (optional)')}
            </label>
            <input
              className={inputCls}
              value={form.expectedFingerprint}
              onChange={(e) => setForm({ ...form, expectedFingerprint: e.target.value })}
              placeholder="SHA256:..."
              spellCheck={false}
            />
            <p className="mt-1 text-[11px] text-faint">
              {t(
                'Laissez vide pour un TOFU : la clé sera mémorisée à la première connexion réussie.',
                'Leave empty for TOFU: the key will be pinned on the first successful connection.'
              )}
            </p>
          </div>
          <div className="md:col-span-4">
            <button
              type="submit"
              disabled={!canCreate || loading || !form.name.trim() || !form.host.trim() || !form.username.trim()}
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
              <pre className="flex-1 font-mono text-xs text-ink bg-app p-3 rounded-lg overflow-x-auto whitespace-pre-wrap break-all">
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
        <div className="overflow-x-auto rounded-lg border border-line">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-line text-muted">
              <tr>
                <th className="p-3">{t('Nom', 'Name')}</th>
                <th className="p-3">{t('Adresse', 'Address')}</th>
                <th className="p-3">{t('Utilisateur', 'Username')}</th>
                <th className="p-3">{t('Relais', 'Relay')}</th>
                <th className="p-3">{t("Clé d'hôte", 'Host key')}</th>
                <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {hosts.length === 0 && (
                <tr>
                  <td colSpan={6} className="p-4 text-center text-faint text-xs">
                    {t('Aucun hôte SSH enregistré.', 'No SSH host saved.')}
                  </td>
                </tr>
              )}
              {hosts.map((h) => (
                <tr key={h.id} className="hover:bg-panel/70">
                  <td className="p-3 font-medium">{h.name}</td>
                  <td className="p-3 font-mono text-xs text-muted">
                    {h.host}:{h.port}
                  </td>
                  <td className="p-3 text-xs text-ink-soft">{h.username}</td>
                  <td className="p-3 text-xs text-ink-soft">
                    {isAdmin ? (
                      <select
                        value={h.node_id || 0}
                        onChange={(e) => updateRelay(h, Number(e.target.value))}
                        className="rounded-md border border-line bg-app px-2 py-1 text-xs text-ink focus:border-orange-500 focus:outline-none"
                        title={t("Changer l'agent relais SSH", 'Change the SSH relay agent')}
                      >
                        <option value={0}>{t('Agent local par défaut', 'Local agent by default')}</option>
                        {nodes.map((n) => (
                          <option key={n.id} value={n.id}>{n.name}</option>
                        ))}
                      </select>
                    ) : (
                      nodes.find((n) => n.id === h.node_id)?.name || t('agent local', 'local agent')
                    )}
                  </td>
                  <td className="p-3">
                    {h.host_key_fingerprint ? (
                      <span
                        className="inline-flex items-center gap-1.5 font-mono text-[11px] text-emerald-400"
                        title={h.host_key_fingerprint}
                      >
                        <ShieldCheck className="w-3.5 h-3.5 shrink-0" />
                        <span className="max-w-[13ch] truncate">
                          {compactHostFingerprint(h.host_key_fingerprint)}
                        </span>
                      </span>
                    ) : h.expected_host_key_fingerprint ? (
                      <span
                        className="inline-flex items-center gap-1.5 font-mono text-[11px] text-orange-400"
                        title={h.expected_host_key_fingerprint}
                      >
                        <ShieldAlert className="w-3.5 h-3.5 shrink-0" />
                        {t('Épinglée (en attente)', 'Pinned (pending)')}
                      </span>
                    ) : (
                      <span
                        className="inline-flex items-center gap-1.5 text-[11px] text-faint"
                        title={t(
                          'Aucune clé mémorisée : TOFU à la prochaine connexion',
                          'No key pinned yet: TOFU on the next connection'
                        )}
                      >
                        <ShieldAlert className="w-3.5 h-3.5 shrink-0" />
                        {t('TOFU (1ʳᵉ connexion)', 'TOFU (first connection)')}
                      </span>
                    )}
                  </td>
                  <td className="p-3 text-right">
                    <div className="inline-flex flex-wrap items-center justify-end gap-2">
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
                      {isAdmin && (h.host_key_fingerprint || h.expected_host_key_fingerprint) && (
                        <button
                          onClick={() => resetHostKey(h.id)}
                          className={ghostBtn}
                          title={t("Oublier la clé d'hôte (admin)", 'Forget host key (admin)')}
                        >
                          <RefreshCw className="w-3.5 h-3.5" />
                          {t('Oublier la clé', 'Forget key')}
                        </button>
                      )}
                      {isAdmin && (
                        <button onClick={() => remove(h.id)} className={dangerBtn}>
                          <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Remove')}
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="mt-3 text-[11px] text-faint">
          {t(
            "La clé d'hôte est vérifiée en TOFU : mémorisée à la première connexion, puis comparée strictement.",
            'Host keys use TOFU: pinned on the first connection, then strictly verified.'
          )}
        </p>
        {!isAdmin && (
          <p className="mt-1 text-[11px] text-faint">
            {t(
              "L'affichage des clés publiques et la réinitialisation de la clé d'hôte sont réservés aux administrateurs OIDC.",
              'Public key display and host-key reset are restricted to OIDC administrators.'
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
            className="flex max-h-[90vh] w-full max-w-2xl flex-col rounded-xl border border-line bg-panel shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center gap-3 border-b border-line p-4">
              <div className="rounded-lg bg-orange-500/10 p-2 text-orange-500">
                <KeyRound className="w-4 h-4" />
              </div>
              <div className="min-w-0">
                <h3 className="font-semibold text-ink">
                  {t('Clé publique — {name}', 'Public key — {name}', { name: viewedKey.name })}
                </h3>
                <p className="truncate font-mono text-[11px] text-faint">
                  {viewedKey.fingerprint}
                </p>
              </div>
              <button
                onClick={() => setViewedKey(null)}
                className="ml-auto text-muted transition-colors hover:text-ink"
                aria-label={t('Fermer', 'Close')}
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="min-h-0 flex-1 overflow-y-auto p-4">
              <p className="mb-3 text-xs text-muted">
                {t('Ajoutez cette clé dans', 'Add this key to')}{' '}
                <code className="font-mono">~/.ssh/authorized_keys</code>{' '}
                {t(
                  "de l'utilisateur cible sur l'hôte.",
                  'for the target user on the host.'
                )}
              </p>
              <pre className="max-h-60 overflow-auto whitespace-pre-wrap break-all rounded-lg border border-line bg-app p-3 font-mono text-xs text-ink">
                {viewedKey.publicKey}
              </pre>
              <p className="mt-3 text-[11px] text-faint">
                {t('Empreinte SHA256 :', 'SHA256 fingerprint:')}{' '}
                <span className="font-mono">{viewedKey.fingerprint}</span>
              </p>
            </div>

            <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line p-4">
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

interface AiEndpoint {
  id: string;
  name: string;
  base_url: string;
  models_path?: string;
  default_model: string;
  models?: string[];
  enabled: boolean;
  has_api_key?: boolean;
}

interface AiConfigResponse {
  worker_online: boolean;
  model: string;
  base_url: string;
  endpoints: AiEndpoint[];
  default_endpoint_id: string;
}

interface AiDraft extends AiEndpoint {
  api_key: string;
}

function aiDraftFromEndpoint(endpoint: AiEndpoint): AiDraft {
  return {
    ...endpoint,
    models: endpoint.models ?? [],
    models_path: endpoint.models_path || '/models',
    api_key: '',
  };
}

/**
 * Searchable, alphabetically sorted model picker. OpenRouter exposes hundreds
 * of models, so a native select/datalist is unusable; this keeps the selected
 * value editable while making the list filterable.
 */
function ModelPicker({
  models,
  value,
  onChange,
}: {
  models: string[];
  value: string;
  onChange: (model: string) => void;
}) {
  const { t } = useI18n();
  const [query, setQuery] = useState('');

  const sorted = useMemo(
    () => [...models].sort((a, b) => a.localeCompare(b, undefined, { sensitivity: 'base' })),
    [models]
  );
  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase();
    if (!needle) return sorted;
    return sorted.filter((model) => model.toLowerCase().includes(needle));
  }, [sorted, query]);
  const visible = filtered.slice(0, 200);

  return (
    <div className="mt-3 overflow-hidden rounded-lg border border-line bg-app">
      <div className="flex items-center gap-2 border-b border-line px-3 py-2">
        <Search className="h-3.5 w-3.5 shrink-0 text-faint" aria-hidden="true" />
        <input
          className="min-w-0 flex-1 bg-transparent text-xs text-ink placeholder-faint focus:outline-none"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t('Filtrer les modèles (A→Z)…', 'Filter models (A→Z)…')}
          aria-label={t('Filtrer les modèles', 'Filter models')}
        />
        <span className="shrink-0 font-mono text-[10px] text-faint">
          {filtered.length}/{models.length}
        </span>
        {query && (
          <button
            type="button"
            onClick={() => setQuery('')}
            className="shrink-0 text-faint transition-colors hover:text-ink"
            aria-label={t('Effacer le filtre', 'Clear filter')}
          >
            <X className="h-3.5 w-3.5" />
          </button>
        )}
      </div>

      <div className="max-h-56 overflow-y-auto p-1">
        {visible.length === 0 ? (
          <p className="px-2 py-3 text-center text-[11px] text-faint">
            {t('Aucun modèle ne correspond au filtre.', 'No model matches the filter.')}
          </p>
        ) : (
          visible.map((model) => {
            const selected = model === value;
            return (
              <button
                key={model}
                type="button"
                onClick={() => onChange(model)}
                className={`flex w-full items-center gap-2 rounded px-2 py-1 text-left font-mono text-[11px] transition-colors ${
                  selected
                    ? 'bg-orange-500/15 text-orange-400'
                    : 'text-ink-soft hover:bg-control hover:text-ink'
                }`}
                title={model}
              >
                {selected ? <Check className="h-3 w-3 shrink-0" /> : <span className="w-3 shrink-0" />}
                <span className="truncate">{model}</span>
              </button>
            );
          })
        )}
        {filtered.length > visible.length && (
          <p className="px-2 py-2 text-center text-[10px] text-faint">
            {t(
              `${filtered.length - visible.length} autre(s) — affinez le filtre.`,
              `${filtered.length - visible.length} more — refine the filter.`
            )}
          </p>
        )}
      </div>
    </div>
  );
}

export function AiSettings({ isAdmin = true }: { isAdmin?: boolean }) {
  const [config, setConfig] = useState<AiConfigResponse | null>(null);
  const [drafts, setDrafts] = useState<AiDraft[]>([]);
  const [defaultEndpointID, setDefaultEndpointID] = useState('');
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const { t } = useI18n();

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await fetch('/api/ai/config', { cache: 'no-store' });
      if (!res.ok) throw new Error(await res.text());
      const data = (await res.json()) as AiConfigResponse;
      setConfig(data);
      setDefaultEndpointID(data.default_endpoint_id || '');
      setDrafts((data.endpoints ?? []).map(aiDraftFromEndpoint));
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (isAdmin) load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isAdmin]);

  const updateDraft = (index: number, patch: Partial<AiDraft>) => {
    setDrafts((prev) => prev.map((item, i) => (i === index ? { ...item, ...patch } : item)));
  };

  const addEndpoint = () => {
    setDrafts((prev) => [
      ...prev,
      {
        id: '',
        name: 'Nouvel endpoint',
        base_url: '',
        models_path: '/models',
        default_model: '',
        models: [],
        enabled: true,
        has_api_key: false,
        api_key: '',
      },
    ]);
  };

  const saveEndpoint = async (index: number) => {
    const draft = drafts[index];
    if (!draft.name.trim() || !draft.base_url.trim()) {
      setError(t('Renseignez un nom et une URL d’endpoint.', 'Enter an endpoint name and URL.'));
      return;
    }
    setBusy(`save:${index}`);
    setMessage(null);
    setError(null);
    try {
      const body = {
        name: draft.name.trim(),
        base_url: draft.base_url.trim(),
        models_path: draft.models_path || '/models',
        default_model: draft.default_model.trim(),
        api_key: draft.api_key,
        enabled: draft.enabled,
      };
      const res = await fetch(draft.id ? `/api/ai/endpoints/${draft.id}` : '/api/ai/endpoints', {
        method: draft.id ? 'PUT' : 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Endpoint IA enregistré.', 'AI endpoint saved.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const fetchModels = async (index: number) => {
    const draft = drafts[index];
    setBusy(`models:${index}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/ai/models', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          endpoint_id: draft.id,
          base_url: draft.base_url,
          models_path: draft.models_path || '/models',
          api_key: draft.api_key,
        }),
      });
      if (!res.ok) throw new Error(await res.text());
      const data = (await res.json()) as { models?: string[] };
      const models = data.models ?? [];
      setDrafts((prev) =>
        prev.map((item, i) =>
          i === index
            ? { ...item, models, default_model: item.default_model || models[0] || '' }
            : item
        )
      );
      setMessage(
        t(`${models.length} modèle(s) trouvé(s).`, `${models.length} model(s) found.`)
      );
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const setDefaultEndpoint = async (index: number) => {
    const draft = drafts[index];
    if (!draft.id) {
      setError(t('Enregistrez l’endpoint avant de le définir par défaut.', 'Save the endpoint before setting it as default.'));
      return;
    }
    setBusy(`default:${index}`);
    setMessage(null);
    setError(null);
    try {
      const res = await fetch('/api/ai/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ default_endpoint_id: draft.id, model: draft.default_model }),
      });
      if (!res.ok) throw new Error(await res.text());
      setMessage(t('Endpoint IA par défaut mis à jour.', 'Default AI endpoint updated.'));
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const deleteEndpoint = async (index: number) => {
    const draft = drafts[index];
    if (draft.id && !confirm(t(`Supprimer l’endpoint ${draft.name} ?`, `Delete endpoint ${draft.name}?`))) {
      return;
    }
    setBusy(`delete:${index}`);
    setMessage(null);
    setError(null);
    try {
      if (draft.id) {
        const res = await fetch(`/api/ai/endpoints/${draft.id}`, { method: 'DELETE' });
        if (!res.ok) throw new Error(await res.text());
        setMessage(t('Endpoint IA supprimé.', 'AI endpoint deleted.'));
        await load();
      } else {
        setDrafts((prev) => prev.filter((_, i) => i !== index));
      }
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  if (!isAdmin) {
    return (
      <div className={cardCls}>
        <div className="flex items-center gap-2 text-amber-400">
          <Lock className="w-4 h-4" />
          <span className="text-sm">
            {t('Accès administrateur requis pour les endpoints IA.', 'Administrator access required for AI endpoints.')}
          </span>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6 max-w-4xl">
      <div className={cardCls}>
        <div className="flex items-center justify-between mb-4">
          <SectionTitle
            icon={Bot}
            title={t('Worker IA & Ops', 'AI & Ops worker')}
            subtitle={t(
              'Endpoints OpenAI-compatibles, modèles et endpoint par défaut.',
              'OpenAI-compatible endpoints, models and default endpoint.'
            )}
          />
          <button onClick={load} className={ghostBtn} type="button" disabled={loading}>
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} /> {t('Tester', 'Test')}
          </button>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div className="rounded-lg border border-line bg-app p-4">
            <p className="text-xs text-faint mb-1">{t('État du worker', 'Worker status')}</p>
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
              <span className="text-xs text-faint">—</span>
            )}
          </div>
          <div className="rounded-lg border border-line bg-app p-4">
            <p className="text-xs text-faint mb-1">{t('Endpoint par défaut', 'Default endpoint')}</p>
            <p className="font-mono text-sm text-ink">
              {config?.endpoints.find((e) => e.id === defaultEndpointID)?.name ||
                config?.endpoints[0]?.name ||
                '—'}
            </p>
          </div>
        </div>

        {message && (
          <div className="mt-4 flex items-start gap-2 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-3 text-sm text-emerald-300">
            <Check className="w-4 h-4 mt-0.5 shrink-0" />
            <pre className="whitespace-pre-wrap font-sans">{message}</pre>
          </div>
        )}
        {error && <ErrorNote message={error} />}
      </div>

      <div className={cardCls}>
        <div className="mb-4 flex items-center justify-between gap-2">
          <div>
            <h2 className="font-semibold text-ink">{t('Endpoints IA', 'AI endpoints')}</h2>
            <p className="mt-1 text-xs text-faint">
              {t(
                'LiteLLM, OpenRouter, Open WebUI, Ollama ou tout endpoint OpenAI-compatible.',
                'LiteLLM, OpenRouter, Open WebUI, Ollama or any OpenAI-compatible endpoint.'
              )}
            </p>
          </div>
          <button onClick={addEndpoint} className={primaryBtn} type="button">
            <Plus className="w-4 h-4" /> {t('Ajouter un endpoint', 'Add endpoint')}
          </button>
        </div>

        {drafts.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center text-sm text-faint">
            {t(
              'Aucun endpoint IA. Ajoutez LiteLLM, OpenRouter, Open WebUI ou Ollama.',
              'No AI endpoint. Add LiteLLM, OpenRouter, Open WebUI or Ollama.'
            )}
          </div>
        ) : (
          <div className="space-y-4">
            {drafts.map((draft, index) => {
              const isDefault = Boolean(draft.id) && draft.id === defaultEndpointID;
              return (
                <div key={`${draft.id || 'new'}-${index}`} className="rounded-xl border border-line bg-app/50 p-4">
                  <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <Server className="w-4 h-4 text-orange-500" />
                      <span className="font-medium text-ink">{draft.name || t('Nouvel endpoint', 'New endpoint')}</span>
                      {isDefault && (
                        <span className="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-400">
                          {t('par défaut', 'default')}
                        </span>
                      )}
                      {draft.has_api_key && (
                        <span className="rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] text-sky-300">
                          {t('clé enregistrée', 'key stored')}
                        </span>
                      )}
                    </div>
                    <label className="inline-flex items-center gap-2 text-xs text-muted">
                      <input
                        type="checkbox"
                        checked={draft.enabled}
                        onChange={(e) => updateDraft(index, { enabled: e.target.checked })}
                        className="accent-orange-500"
                      />
                      {t('actif', 'enabled')}
                    </label>
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                    <div>
                      <label className={labelCls}>{t('Nom', 'Name')}</label>
                      <input
                        className={inputCls}
                        value={draft.name}
                        onChange={(e) => updateDraft(index, { name: e.target.value })}
                        placeholder="LiteLLM"
                      />
                    </div>
                    <div>
                      <label className={labelCls}>{t('URL de base', 'Base URL')}</label>
                      <input
                        className={inputCls}
                        value={draft.base_url}
                        onChange={(e) => updateDraft(index, { base_url: e.target.value })}
                        placeholder="https://litellm.example.com/v1"
                      />
                    </div>
                    <div>
                      <label className={labelCls}>{t('Chemin des modèles', 'Models path')}</label>
                      <input
                        className={inputCls}
                        value={draft.models_path || '/models'}
                        onChange={(e) => updateDraft(index, { models_path: e.target.value })}
                        placeholder="/models"
                      />
                    </div>
                    <div>
                      <label className={labelCls}>{t('Modèle par défaut', 'Default model')}</label>
                      <input
                        className={inputCls}
                        value={draft.default_model}
                        onChange={(e) => updateDraft(index, { default_model: e.target.value })}
                        placeholder="qwen2.5-coder:14b"
                      />
                    </div>
                    <div className="md:col-span-2">
                      <label className={labelCls}>API Key</label>
                      <input
                        type="password"
                        className={inputCls}
                        value={draft.api_key}
                        onChange={(e) => updateDraft(index, { api_key: e.target.value })}
                        placeholder={draft.has_api_key ? t('laisser vide pour conserver', 'leave blank to keep') : 'sk-...'}
                      />
                    </div>
                  </div>

                  {(draft.models?.length ?? 0) > 0 && (
                    <ModelPicker
                      models={draft.models ?? []}
                      value={draft.default_model}
                      onChange={(model) => updateDraft(index, { default_model: model })}
                    />
                  )}

                  <div className="mt-3 flex flex-wrap items-center gap-2">
                    <button onClick={() => saveEndpoint(index)} disabled={busy === `save:${index}`} className={primaryBtn} type="button">
                      <Save className="w-4 h-4" /> {busy === `save:${index}` ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
                    </button>
                    <button onClick={() => fetchModels(index)} disabled={busy === `models:${index}`} className={ghostBtn} type="button">
                      <RefreshCw className={`w-4 h-4 ${busy === `models:${index}` ? 'animate-spin' : ''}`} /> {t('Récupérer les modèles', 'Fetch models')}
                    </button>
                    <button
                      onClick={() => setDefaultEndpoint(index)}
                      disabled={!draft.id || !draft.enabled || busy === `default:${index}`}
                      className={ghostBtn}
                      type="button"
                    >
                      <Check className="w-4 h-4" /> {t('Définir par défaut', 'Set default')}
                    </button>
                    <button onClick={() => deleteEndpoint(index)} disabled={busy === `delete:${index}`} className={dangerBtn} type="button">
                      <Trash2 className="w-3.5 h-3.5" /> {t('Supprimer', 'Delete')}
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}

        <div className="mt-4 flex items-start gap-2 rounded-lg border border-line bg-panel/60 p-3 text-xs text-muted">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0 text-orange-500" />
          <p>
            {t(
              'Les clés API sont stockées chiffrées dans Guard. Le worker reçoit l’endpoint et le modèle au moment de la génération ; les variables AI_* ne servent plus qu’au premier démarrage.',
              'API keys are stored encrypted in Guard. The worker receives the endpoint and model at generation time; AI_* variables are only used for initial bootstrap.'
            )}
          </p>
        </div>
      </div>
    </div>
  );
}
