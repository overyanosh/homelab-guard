import { useEffect, useMemo, useState } from 'react';
import {
  Shield,
  Box,
  Cloud,
  Server,
  Terminal as TermIcon,
  Bot,
  RefreshCw,
  Play,
  Square,
  Camera,
  KeyRound,
  Eye,
  PackageCheck,
  Settings,
  ArrowLeft,
  FileCode,
  FileText,
  Plus,
  Rocket,
  Save,
  Network,
  Layers,
  Database,
  Loader2,
  Plug,
  AlertCircle,
  ShieldAlert,
  Trash2,
  Pause,
  ArrowUp,
  ArrowDown,
  ArrowUpDown,
  Cpu,
  MemoryStick,
  HardDrive,
  Tags,
  Copy,
  Search,
  ExternalLink,
  LayoutGrid,
  History,
  Boxes,
  RotateCcw,
  X,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { SshTerminal } from './components/SshTerminal';
import { AgentsPanel } from './components/AgentsPanel';
import { EventsPanel } from './components/EventsPanel';
import { CatalogPanel } from './components/CatalogPanel';
import { ContainerTerminal } from './components/ContainerTerminal';
import { CloudflarePanel } from './components/CloudflarePanel';
import { TailscalePanel } from './components/TailscalePanel';
import { AiConsole } from './components/AiConsole';
import { DockerSettings, ProxmoxSettings, SshSettings, AiSettings } from './components/SettingsPanels';
import {
  DiskUsageBar,
  NetworksPanel,
  ImagesPanel,
  VolumesPanel,
} from './components/DockerResources';
import {
  ComposeValidationPanel,
  EnvGapBadge,
  addEnvKeys,
  type ValidationResult,
} from './components/ComposeValidation';
import { StacksPanel, StackEditor } from './components/Stacks';
import { CodeEditor } from './components/CodeEditor';
import { LoginPage } from './components/LoginPage';
import { LanguageSwitcher } from './components/LanguageSwitcher';
import { ThemeSwitcher } from './components/ThemeSwitcher';
import { useI18n } from './i18n';
import { isJobAccepted, waitForJob, withAsync } from './jobs';

type Tab = 'docker' | 'events' | 'catalog' | 'agents' | 'proxmox' | 'cloudflare' | 'tailscale' | 'ssh' | 'ai';
type DockerTab = 'containers' | 'stacks' | 'networks' | 'images' | 'volumes';
type ContainerSortKey =
  | 'node'
  | 'name'
  | 'image'
  | 'state'
  | 'runtime'
  | 'networks'
  | 'ports'
  | 'guard'
  | 'update';

interface ContainerItem {
  id: string;
  names: string[];
  image: string;
  state: string;
  status: string;
  node_id?: number | 'local';
  node_name?: string;
  guard: {
    enabled: boolean;
    critical: boolean;
    critical_type?: string;
    stateful?: boolean;
    group: string;
    update_mode: string;
    test_strategy: string;
  };
  runtime: string;
  networks?: string[];
  ports?: string[];
  stack?: string;
  newer_version_available?: boolean;
}

// CompactCell shows a single value directly, or an icon with a hover tooltip
// listing every value when there are several.
function CompactCell({
  items,
  icon: Icon,
  mono = true,
}: {
  items?: string[];
  icon: LucideIcon;
  mono?: boolean;
}) {
  const list = items ?? [];
  if (list.length === 0) return <span className="text-xs text-faint">—</span>;
  if (list.length === 1) {
    return (
      <span className={`text-xs text-ink-soft ${mono ? 'font-mono' : ''}`} title={list[0]}>
        {list[0]}
      </span>
    );
  }
  return (
    <span
      title={list.join('\n')}
      className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-control text-ink-soft hover:bg-control-hover cursor-help transition-colors"
    >
      <Icon className="w-3 h-3 text-orange-400" />
      <span className="text-[11px] leading-none">…</span>
    </span>
  );
}

interface PveResource {
  id: string;
  type: string;
  node: string;
  vmid?: number;
  name?: string;
  status?: string;
  cpu?: number;
  maxcpu?: number;
  mem?: number;
  maxmem?: number;
  disk?: number;
  maxdisk?: number;
  uptime?: number;
  tags?: string;
}

interface PveIP {
  vmid: number;
  node: string;
  type: string;
  ips: string[];
  disk_used?: number;
  disk_total?: number;
  error?: string;
}

interface PveTagStyle {
  border: string;
  background: string;
  text: string;
  dot: string;
}

const PVE_TAG_PALETTE: PveTagStyle[] = [
  { border: 'rgba(249,115,22,0.45)', background: 'rgba(249,115,22,0.14)', text: '#fdba74', dot: '#f97316' },
  { border: 'rgba(245,158,11,0.45)', background: 'rgba(245,158,11,0.14)', text: '#fcd34d', dot: '#f59e0b' },
  { border: 'rgba(139,92,246,0.45)', background: 'rgba(139,92,246,0.14)', text: '#c4b5fd', dot: '#8b5cf6' },
  { border: 'rgba(217,70,239,0.45)', background: 'rgba(217,70,239,0.14)', text: '#f0abfc', dot: '#d946ef' },
  { border: 'rgba(236,72,153,0.45)', background: 'rgba(236,72,153,0.14)', text: '#f9a8d4', dot: '#ec4899' },
  { border: 'rgba(148,163,184,0.45)', background: 'rgba(148,163,184,0.14)', text: '#cbd5e1', dot: '#94a3b8' },
];

// Vendor keywords use the manufacturer's brand color. Other tags fall back to
// a deterministic, Proxmox-like palette.
const PVE_BRAND_TAGS: { keywords: string[]; style: PveTagStyle }[] = [
  {
    keywords: ['nvidia'],
    style: {
      border: 'rgba(118,185,0,0.55)',
      background: 'rgba(118,185,0,0.16)',
      text: '#b7f34a',
      dot: '#76B900',
    },
  },
  {
    keywords: ['amd', 'radeon'],
    style: {
      border: 'rgba(237,28,36,0.55)',
      background: 'rgba(237,28,36,0.16)',
      text: '#ff8a8f',
      dot: '#ED1C24',
    },
  },
  {
    keywords: ['intel', 'iris', 'igfx'],
    style: {
      border: 'rgba(0,113,197,0.55)',
      background: 'rgba(0,113,197,0.18)',
      text: '#62b8ff',
      dot: '#0071C5',
    },
  },
];

function pveTagStyle(tag: string): PveTagStyle {
  const words = tag.toLowerCase().split(/[^a-z0-9]+/).filter(Boolean);
  for (const brand of PVE_BRAND_TAGS) {
    if (brand.keywords.some((keyword) => words.includes(keyword))) {
      return brand.style;
    }
  }
  let hash = 0;
  for (let i = 0; i < tag.length; i += 1) {
    hash = (hash * 31 + tag.charCodeAt(i)) >>> 0;
  }
  return PVE_TAG_PALETTE[hash % PVE_TAG_PALETTE.length];
}

function updateReleaseURL(info?: { source_url?: string; reference_url?: string }) {
  const source = info?.source_url?.trim();
  if (source) {
    try {
      const parsed = new URL(source.replace(/\.git$/, ''));
      if (parsed.hostname === 'github.com' && !/\/releases(?:\/|$)/.test(parsed.pathname)) {
        parsed.pathname = `${parsed.pathname.replace(/\/$/, '')}/releases`;
        return parsed.toString();
      }
      return parsed.toString();
    } catch {
      return source;
    }
  }
  return info?.reference_url;
}

function pvePercent(used?: number, total?: number) {
  if (!total || total <= 0) return 0;
  return Math.min(100, Math.max(0, Math.round(((used ?? 0) / total) * 100)));
}

// shortImage keeps the beginning and the tag of a long image reference so the
// container table stays readable without widening the page.
function shortImage(image: string, max = 40) {
  const value = image || '';
  if (value.length <= max) return value;
  const head = Math.ceil((max - 1) * 0.6);
  const tail = max - 1 - head;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

function formatBytes(bytes?: number) {  if (!bytes || bytes <= 0) return '—';
  const units = ['o', 'Ko', 'Mo', 'Go', 'To'];
  let value = bytes;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index += 1;
  }
  const rounded = value >= 10 || index === 0 ? Math.round(value) : value.toFixed(1);
  return `${rounded} ${units[index]}`;
}

function Sparkline({
  id,
  values,
  color,
  fill,
}: {
  id: string;
  values: number[];
  color: string;
  fill: string;
}) {
  const width = 120;
  const height = 34;
  const data = values.length > 1 ? values : [0, ...(values.length ? values : [0])];
  const step = data.length > 1 ? width / (data.length - 1) : width;
  const points = data.map((value, index) => {
    const pct = Math.min(100, Math.max(0, value));
    return [index * step, height - 2 - (pct / 100) * (height - 4)] as const;
  });
  const line = points.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' ');
  const area = `0,${height} ${line} ${width},${height}`;
  const last = points[points.length - 1] ?? [0, height];
  const gradientId = `spark-${id.replace(/[^a-zA-Z0-9_-]/g, '-')}`;

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="none"
      className="w-full h-8"
      role="img"
    >
      <defs>
        <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={fill} stopOpacity="0.45" />
          <stop offset="100%" stopColor={fill} stopOpacity="0" />
        </linearGradient>
      </defs>
      <line
        x1="0"
        y1={height / 2}
        x2={width}
        y2={height / 2}
        stroke="#2E2A27"
        strokeWidth="1"
        strokeDasharray="3 4"
      />
      <polygon points={area} fill={`url(#${gradientId})`} />
      <polyline
        points={line}
        fill="none"
        stroke={color}
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        vectorEffect="non-scaling-stroke"
      />
      <circle cx={last[0]} cy={last[1]} r="2.4" fill={color} />
    </svg>
  );
}

function UsageBar({ percent, from, to }: { percent: number; from: string; to: string }) {
  return (
    <div className="h-1.5 rounded-full bg-control overflow-hidden">
      <div
        className="h-full rounded-full transition-all duration-500"
        style={{
          width: `${percent}%`,
          background: `linear-gradient(90deg, ${from}, ${to})`,
        }}
      />
    </div>
  );
}

interface SshHost {
  id: number;
  name: string;
  host: string;
  port: number;
  username: string;
}

interface AiEndpointInfo {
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
  endpoints: AiEndpointInfo[];
  default_endpoint_id: string;
}

type NavItem = { id: Tab; fr: string; en: string; icon: LucideIcon };

const NAV_ITEMS: NavItem[] = [
  { id: 'agents', fr: 'Agents', en: 'Agents', icon: Server },
  { id: 'docker', fr: 'Containers', en: 'Containers', icon: Box },
  { id: 'events', fr: 'Historique', en: 'History', icon: History },
  { id: 'catalog', fr: 'Catalogue', en: 'Catalog', icon: Boxes },
  { id: 'proxmox', fr: 'Proxmox VE', en: 'Proxmox VE', icon: Server },
  { id: 'cloudflare', fr: 'Cloudflare', en: 'Cloudflare', icon: Cloud },
  { id: 'tailscale', fr: 'Tailscale', en: 'Tailscale', icon: Network },
  { id: 'ssh', fr: 'Bastion SSH', en: 'SSH bastion', icon: TermIcon },
  { id: 'ai', fr: 'Agent IA Ops', en: 'AI Ops agent', icon: Bot },
];

const DEFAULT_NAV_ORDER: Tab[] = NAV_ITEMS.map((item) => item.id);
const DEFAULT_TAB: Tab = 'docker';

function normalizeNavOrder(raw: unknown): Tab[] {
  const valid = new Set<Tab>(DEFAULT_NAV_ORDER);
  const seen = new Set<Tab>();
  const out: Tab[] = [];
  if (Array.isArray(raw)) {
    for (const value of raw) {
      if (typeof value === 'string' && valid.has(value as Tab) && !seen.has(value as Tab)) {
        out.push(value as Tab);
        seen.add(value as Tab);
      }
    }
  }
  for (const id of DEFAULT_NAV_ORDER) {
    if (!seen.has(id)) out.push(id);
  }
  return out;
}

function loadNavOrder(): Tab[] {
  try {
    return normalizeNavOrder(JSON.parse(localStorage.getItem('hg.nav.order') || 'null'));
  } catch {
    return DEFAULT_NAV_ORDER;
  }
}

function loadDefaultTab(): Tab {
  try {
    const saved = localStorage.getItem('hg.nav.default');
    if (saved && (DEFAULT_NAV_ORDER as string[]).includes(saved)) return saved as Tab;
  } catch {
    /* ignore */
  }
  return DEFAULT_TAB;
}

const SETTINGS_LABEL: Record<Tab, { fr: string; en: string }> = {
  docker: { fr: 'Containers', en: 'Containers' },
  events: { fr: 'Historique', en: 'History' },
  catalog: { fr: 'Catalogue', en: 'Catalog' },
  agents: { fr: 'Agents', en: 'Agents' },
  proxmox: { fr: 'Proxmox VE', en: 'Proxmox VE' },
  cloudflare: { fr: 'Cloudflare & WARP', en: 'Cloudflare & WARP' },
  tailscale: { fr: 'Tailscale', en: 'Tailscale' },
  ssh: { fr: 'Bastion SSH', en: 'SSH bastion' },
  ai: { fr: 'Agent IA & Ops', en: 'AI & Ops agent' },
};

export default function App() {
  const { t } = useI18n();
  const [navOrder, setNavOrder] = useState<Tab[]>(loadNavOrder);
  const [defaultTab, setDefaultTab] = useState<Tab>(loadDefaultTab);
  const [tab, setTab] = useState<Tab>(loadDefaultTab);
  const [layoutOpen, setLayoutOpen] = useState(false);
  const [layoutDraft, setLayoutDraft] = useState<Tab[]>(loadNavOrder);
  const [layoutDefault, setLayoutDefault] = useState<Tab>(loadDefaultTab);
  const [settingsTab, setSettingsTab] = useState<Tab | null>(null);
  const orderedNav = useMemo(() => {
    const byId = new Map(NAV_ITEMS.map((item) => [item.id, item]));
    return navOrder.map((id) => byId.get(id)).filter((item): item is NavItem => Boolean(item));
  }, [navOrder]);
  const [dockerTab, setDockerTab] = useState<DockerTab>('containers');
  const [containerSearch, setContainerSearch] = useState('');
  const [sort, setSort] = useState<{ key: ContainerSortKey; dir: 'asc' | 'desc' }>(() => {
    try {
      const raw = localStorage.getItem('hg.containers.sort');
      if (raw) {
        const parsed = JSON.parse(raw);
        if (parsed?.key && (parsed.dir === 'asc' || parsed.dir === 'desc')) return parsed;
      }
    } catch {
      /* ignore */
    }
    return { key: 'name', dir: 'asc' };
  });
  const [resourceRefresh, setResourceRefresh] = useState(0);
  const [stackEditorOpen, setStackEditorOpen] = useState(false);
  const [nodes, setNodes] = useState<{ id: number; name: string; kind?: string; capabilities?: string[]; online: boolean; local?: boolean }[]>([]);
  const [selectedNode, setSelectedNode] = useState<string>('local');
  const [remoteContainers, setRemoteContainers] = useState<ContainerItem[]>([]);
  const [remoteError, setRemoteError] = useState<string | null>(null);
  const [serverVersion, setServerVersion] = useState<{ version: string; asset: string } | null>(null);
  const [staleBundle, setStaleBundle] = useState(false);
  const [auth, setAuth] = useState<{
    enabled: boolean;
    authenticated: boolean;
    email?: string;
    name?: string;
    admin?: boolean;
    role?: 'anonymous' | 'viewer' | 'user' | 'admin';
    admin_group?: string;
    permissions?: {
      read: boolean;
      compose_read: boolean;
      compose_validate: boolean;
      compose_write: boolean;
      exec: boolean;
      docker_write: boolean;
      agents_manage: boolean;
      ssh_create: boolean;
      ssh_connect: boolean;
      ssh_manage: boolean;
      cloudflare_write: boolean;
      adguard_write: boolean;
      tailscale_write: boolean;
      proxmox_write: boolean;
      settings_write: boolean;
      ai_compose: boolean;
      ai_console: boolean;
    };
  } | null>(null);
  const perms = auth?.permissions;
  const canDockerWrite = Boolean(perms?.docker_write);
  const canComposeRead = Boolean(perms?.compose_read);
  const canComposeWrite = Boolean(perms?.compose_write);
  const canExec = Boolean(perms?.exec);
  const canAgentsManage = Boolean(perms?.agents_manage);
  const canSshCreate = Boolean(perms?.ssh_create);
  const canSshConnect = Boolean(perms?.ssh_connect);
  const canSshManage = Boolean(perms?.ssh_manage);
  const canSettingsWrite = Boolean(perms?.settings_write);
  const canAIConsole = Boolean(perms?.ai_console);
  const [stackEditing, setStackEditing] = useState<string | null>(null);
  const [containers, setContainers] = useState<ContainerItem[]>([]);
  const [allContainers, setAllContainers] = useState<ContainerItem[]>([]);
  const [pveResources, setPveResources] = useState<PveResource[]>([]);
  const [pveIps, setPveIps] = useState<Record<number, PveIP>>({});
  const [pveCpuHistory, setPveCpuHistory] = useState<Record<string, number[]>>({});
  const [pveMemHistory, setPveMemHistory] = useState<Record<string, number[]>>({});
  const [pveClusterName, setPveClusterName] = useState('');
  const [pveUpdatedAt, setPveUpdatedAt] = useState<Date | null>(null);
  const [pveError, setPveError] = useState<string | null>(null);
  const [sshHosts, setSshHosts] = useState<SshHost[]>([]);
  const [activeSsh, setActiveSsh] = useState<SshHost | null>(null);
  const [sshSessions, setSshSessions] = useState<SshHost[]>([]);
  const [aiPrompt, setAiPrompt] = useState('');
  const [aiYaml, setAiYaml] = useState('');
  const [aiConfig, setAiConfig] = useState<AiConfigResponse | null>(null);
  const [aiEndpointID, setAiEndpointID] = useState('');
  const [aiModel, setAiModel] = useState('');
  const [aiModels, setAiModels] = useState<string[]>([]);
  const [aiCopied, setAiCopied] = useState(false);
  const [aiView, setAiView] = useState<'console' | 'compose'>('console');
  const [loading, setLoading] = useState(false);
  const [statusBanner, setStatusBanner] = useState<string | null>(null);

  // New state for logs and updates
  const [logsModalOpen, setLogsModalOpen] = useState(false);
  const [containerLogs, setContainerLogs] = useState('');
  const [execTarget, setExecTarget] = useState<{ node: string; id: string; name: string } | null>(null);
  const [checkingUpdates, setCheckingUpdates] = useState<Record<string, boolean>>({});
  const [newerVersions, setNewerVersions] = useState<Set<string>>(new Set());
  const [stackUpdating, setStackUpdating] = useState<string | null>(null);
  const [updateInfo, setUpdateInfo] = useState<Record<string, { current_tag?: string; latest_tag?: string; checked_at?: string; error?: string; source_url?: string; reference_url?: string; target_image?: string }>>({});

  // Compose viewer/editor state
  const [composeOpen, setComposeOpen] = useState(false);
  const [composeLoading, setComposeLoading] = useState(false);
  const [composeSaving, setComposeSaving] = useState(false);
  const [composeContainerId, setComposeContainerId] = useState('');
  const [composeNode, setComposeNode] = useState<string>('local');
  const [composeService, setComposeService] = useState('');
  const [composeYaml, setComposeYaml] = useState('');
  const [composeEnv, setComposeEnv] = useState('');
  const [composeEnvExists, setComposeEnvExists] = useState(false);
  const [composeTab, setComposeTab] = useState<'compose' | 'env'>('compose');
  const [composeSource, setComposeSource] = useState<'stored' | 'generated'>('generated');
  const [composeMsg, setComposeMsg] = useState<string | null>(null);
  const [applyService, setApplyService] = useState('');
  const [composeValidation, setComposeValidation] = useState<ValidationResult | null>(null);
  const [composeValidating, setComposeValidating] = useState(false);
  const [composeApplying, setComposeApplying] = useState(false);
  const [composeApplyResult, setComposeApplyResult] = useState<{
    status: string;
    message?: string;
    logs?: string;
    ai_diagnosis?: string;
  } | null>(null);

  // New container (compose without AI) state
  const [createOpen, setCreateOpen] = useState(false);
  const [createName, setCreateName] = useState('');
  const [createYaml, setCreateYaml] = useState('');
  const [createEnv, setCreateEnv] = useState('');
  const [createEnvExists, setCreateEnvExists] = useState(false);
  const [createTab, setCreateTab] = useState<'compose' | 'env'>('compose');
  const [createTouched, setCreateTouched] = useState(false);
  const [creating, setCreating] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);
  const [createResult, setCreateResult] = useState<{
    status: string;
    container_name?: string;
    message?: string;
    logs?: string;
    ai_diagnosis?: string;
  } | null>(null);

  // Live compose validation
  const [validation, setValidation] = useState<ValidationResult | null>(null);
  const [validating, setValidating] = useState(false);

  useEffect(() => {
    try {
      localStorage.setItem('hg.containers.sort', JSON.stringify(sort));
    } catch {
      /* ignore */
    }
  }, [sort]);

  const isAll = selectedNode === 'all';
  const isRemote = selectedNode !== 'local' && !isAll;
  const nodeBase = isAll ? '/api/docker' : isRemote ? `/api/nodes/${selectedNode}` : '/api/docker';
  const baseFor = (node: string) => (node === 'local' ? '/api/docker' : `/api/nodes/${node}`);
  const nodeOf = (c: ContainerItem): string =>
    c.node_id === undefined || c.node_id === 'local' ? 'local' : String(c.node_id);

  // Container lookup for the currently selected node/view. In the aggregated
  // view, `node` disambiguates identical short IDs across agents.
  const findContainer = (id: string, node?: string): ContainerItem | undefined => {
    const pool = isAll ? allContainers : selectedNode === 'local' ? containers : remoteContainers;
    return pool.find(
      (c) => c.id === id && (node === undefined || nodeOf(c) === node)
    );
  };

  // confirmCriticalAction adds a second, explicit confirmation for critical
  // services. The backend independently enforces the confirmation header.
  const confirmCriticalAction = (name: string, verb: string, requireExactName = false): boolean => {
    const ok = confirm(
      t(
        `⚠ SERVICE CRITIQUE\n\n« ${name} » est marqué guard.critical=true : son interruption ` +
          `peut impacter toute l'infrastructure (DNS, proxy, authentification…).\n\n` +
          `Confirmer : ${verb} ?`,
        `⚠ CRITICAL SERVICE\n\n“${name}” is labelled guard.critical=true: interrupting it ` +
          `may affect the whole infrastructure (DNS, proxy, authentication…).\n\n` +
          `Confirm: ${verb}?`
      )
    );
    if (!ok) return false;
    if (!requireExactName) return true;
    const typed = prompt(
      t(
        `Sécurité renforcée : tapez le nom exact « ${name} » pour confirmer.`,
        `Enhanced security: type the exact name “${name}” to confirm.`
      )
    );
    return typed === name;
  };

  const toggleSort = (key: ContainerSortKey) =>
    setSort((prev) => (prev.key === key ? { key, dir: prev.dir === 'asc' ? 'desc' : 'asc' } : { key, dir: 'asc' }));

  const sortedContainers = useMemo(() => {
    const factor = sort.dir === 'asc' ? 1 : -1;
    const valueOf = (c: ContainerItem): string | number => {
      switch (sort.key) {
        case 'node':
          return (c.node_name || nodeOf(c)).toLowerCase();
        case 'name':
          return (c.names[0] || '').replace(/^\//, '').toLowerCase();
        case 'image':
          return c.image.toLowerCase();
        case 'state':
          return c.state.toLowerCase();
        case 'runtime':
          return (c.runtime || '').toLowerCase();
        case 'networks':
          return (c.networks ?? []).join(',').toLowerCase();
        case 'ports':
          return (c.ports ?? []).join(',').toLowerCase();
        case 'guard':
          return c.guard.enabled ? `${c.guard.update_mode}/${c.guard.test_strategy}` : '';
        case 'update':
          return c.newer_version_available || newerVersions.has(c.id) ? 1 : 0;
        default:
          return '';
      }
    };
    const source = isAll ? allContainers : selectedNode === 'local' ? containers : remoteContainers;
    return [...source].sort((a, b) => {
      const va = valueOf(a);
      const vb = valueOf(b);
      if (va < vb) return -1 * factor;
      if (va > vb) return factor;
      return 0;
    });
  }, [containers, allContainers, remoteContainers, selectedNode, isAll, sort, newerVersions]);

  const displayedContainers = useMemo(() => {
    const query = containerSearch.trim().toLowerCase();
    if (!query) return sortedContainers;
    return sortedContainers.filter((container) => {
      const haystack = [
        ...(container.names ?? []),
        container.image,
        container.state,
        container.status,
        container.runtime,
        container.node_name,
        container.stack,
        ...(container.networks ?? []),
        ...(container.ports ?? []),
        container.guard?.group,
        container.guard?.update_mode,
        container.guard?.test_strategy,
      ]
        .filter(Boolean)
        .join(' ')
        .toLowerCase();
      return haystack.includes(query);
    });
  }, [sortedContainers, containerSearch]);

  const SortHeader = ({
    label,
    sortKey,
    className = '',
  }: {
    label: string;
    sortKey: ContainerSortKey;
    className?: string;
  }) => {
    const active = sort.key === sortKey;
    const Icon = !active ? ArrowUpDown : sort.dir === 'asc' ? ArrowUp : ArrowDown;
    return (
      <th className={`p-3 ${className}`}>
        <button
          type="button"
          onClick={() => toggleSort(sortKey)}
          title={`Trier par ${label}`}
          className={`inline-flex items-center gap-1 transition-colors ${
            active ? 'text-orange-400' : 'hover:text-ink'
          }`}
        >
          {label}
          <Icon className={`w-3 h-3 ${active ? '' : 'opacity-40'}`} />
        </button>
      </th>
    );
  };

  const loadNodes = async () => {
    try {
      const res = await fetch('/api/nodes', { cache: 'no-store' });
      if (res.ok) setNodes((await res.json()) ?? []);
    } catch {
      /* ignore */
    }
  };

  const loadRemoteContainers = async (nodeID: string) => {
    setRemoteError(null);
    setLoading(true);
    try {
      const res = await fetch(`/api/nodes/${nodeID}/containers`, { cache: 'no-store' });
      if (res.ok) {
        const data = await res.json();
        if (Array.isArray(data)) {
          const nodeName = nodes.find((n) => String(n.id) === nodeID)?.name || nodeID;
          setRemoteContainers(
            data.map((c) => ({ ...c, node_id: Number(nodeID), node_name: nodeName }))
          );
        } else {
          setRemoteContainers([]);
          setRemoteError(data?.error || t("réponse inattendue de l'agent", 'unexpected agent response'));
        }
      } else {
        setRemoteContainers([]);
        setRemoteError(await res.text());
      }
    } catch (err) {
      setRemoteError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const loadAllContainers = async () => {
    setRemoteError(null);
    setLoading(true);
    try {
      const localName = nodes.find((n) => n.local)?.name || 'Local Host';
      const localRes = await fetch('/api/docker/containers', { cache: 'no-store' });
      const localRaw = localRes.ok ? await localRes.json() : [];
      const localList: ContainerItem[] = Array.isArray(localRaw)
        ? localRaw.map((c) => ({ ...c, node_id: 'local', node_name: localName }))
        : [];
      const agentLists = await Promise.all(
        nodes
          .filter((n) => !n.local && (n.kind === 'docker' || (n.capabilities ?? []).includes('docker')))
          .map(async (n) => {
            try {
              const res = await fetch(`/api/nodes/${n.id}/containers`, { cache: 'no-store' });
              if (!res.ok) return [] as ContainerItem[];
              const data = await res.json();
              if (!Array.isArray(data)) return [] as ContainerItem[];
              return data.map((c) => ({ ...c, node_id: n.id, node_name: n.name })) as ContainerItem[];
            } catch {
              return [] as ContainerItem[];
            }
          })
      );
      const merged = [...localList, ...agentLists.flat()];
      setAllContainers(merged);
      await checkForNewerVersions(merged);
    } catch (err) {
      setRemoteError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const loadDocker = async () => {
    const res = await fetch('/api/docker/containers', { cache: 'no-store' });
    if (res.ok) {
      const data = await res.json();
      setContainers(data);

      // Check for newer versions after containers are loaded
      await checkForNewerVersions(data);
    }
  };

  const checkForNewerVersions = async (containersToCheck: ContainerItem[] = containers, force = false) => {
    const checks: Promise<{ id: string; hasUpdate: boolean; info: { current_tag?: string; latest_tag?: string; checked_at?: string; error?: string; source_url?: string; reference_url?: string; target_image?: string } }>[] = [];

    containersToCheck.forEach((c) => {
      if ((force || c.newer_version_available === undefined) && !checkingUpdates[c.id]) {
        setCheckingUpdates((prev) => ({ ...prev, [c.id]: true }));
        checks.push(
          fetch(`/api/docker/images/check-update${force ? '?force=true' : ''}`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ image_name: c.image, force }),
          })
            .then(async (res) => {
              const data = (await res.json()) as {
                has_update?: boolean;
                current_tag?: string;
                latest_tag?: string;
                checked_at?: string;
                error?: string;
                source_url?: string;
                reference_url?: string;
                target_image?: string;
              };
              return {
                id: c.id,
                hasUpdate: Boolean(data.has_update),
                info: {
                  current_tag: data.current_tag,
                  latest_tag: data.latest_tag,
                  checked_at: data.checked_at,
                  error: data.error,
                  source_url: data.source_url,
                  reference_url: data.reference_url,
                  target_image: data.target_image,
                },
              };
            })
            .catch((err) => ({
              id: c.id,
              hasUpdate: false,
              info: { error: String(err) },
            }))
            .finally(() => setCheckingUpdates((prev) => ({ ...prev, [c.id]: false })))
        );
      }
    });

    if (checks.length > 0) {
      const results = await Promise.all(checks);
      setNewerVersions((prev) => {
        const updated = new Set(prev);
        results.forEach((r) => {
          if (r.hasUpdate) {
            updated.add(r.id);
          } else {
            updated.delete(r.id);
          }
        });
        return updated;
      });
      setUpdateInfo((prev) => {
        const updated = { ...prev };
        results.forEach((r) => {
          updated[r.id] = r.info;
        });
        return updated;
      });
    }
  };

  const reloadCurrent = async (node?: string) => {
    if (selectedNode === 'all') {
      await loadAllContainers();
      return;
    }
    if (node && node !== 'local') {
      await loadRemoteContainers(node);
      return;
    }
    await loadDocker();
  };

  const openLogs = async (id: string, node: string = selectedNode) => {
    setLogsModalOpen(true);
    setLoading(true);
    try {
      const res =
        node !== 'local'
          ? await fetch(`/api/nodes/${node}/containers/${id}/logs?tail=200`, { cache: 'no-store' })
          : await fetch(`/api/docker/containers/${id}/logs`);
      if (res.ok) {
        const text = await res.text();
        setContainerLogs(text);
      } else {
        setContainerLogs(await res.text());
      }
    } catch (err) {
      console.error('Failed to load logs:', err);
    }
    setLoading(false);
  };

  const openExec = (id: string, name: string, node: string) => {
    setExecTarget({ id, name, node });
  };

  const errorLinesOf = (v: ValidationResult | null): number[] =>
    (v?.errors ?? []).map((e) => e.line ?? 0).filter((n) => n > 0);

  const composeTemplate = (name: string) => `services:
  ${name || 'mon-service'}:
    image: docker.io/library/nginx:alpine
    restart: unless-stopped
    ports:
      - "8080:80"
`;

  const openCreate = () => {
    if (isAll) return;
    setCreateOpen(true);
    setCreateName('');
    setCreateYaml(composeTemplate(''));
    setCreateEnv('');
    setCreateEnvExists(false);
    setCreateTab('compose');
    setCreateTouched(false);
    setCreateMsg(null);
    setCreateResult(null);
    setValidation(null);
  };

  const existingNames = new Set(
    containers.map((c) => (c.names[0] || '').replace(/^\//, '')).filter(Boolean)
  );
  const createNameTaken = createName.trim() !== '' && existingNames.has(createName.trim());
  const suggestName = (base: string) => {
    const clean = base.trim() || 'service';
    if (!existingNames.has(clean)) return clean;
    for (let i = 2; i < 100; i++) {
      const candidate = `${clean}-${i}`;
      if (!existingNames.has(candidate)) return candidate;
    }
    return `${clean}-new`;
  };

  const changeCreateName = (value: string) => {
    setCreateName(value);
    if (!createTouched) {
      setCreateYaml(composeTemplate(value.trim()));
    }
  };

  const createContainer = async () => {
    if (isAll || !createName.trim()) return;
    setCreating(true);
    setCreateMsg(null);
    setCreateResult(null);
    try {
      const res = await fetch(withAsync(`${nodeBase}/containers/compose`), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: createName.trim(),
          yaml: createYaml,
          env: createEnvExists ? createEnv : '',
        }),
      });
      if (res.ok) {
        const data = await res.json();
        const result = isJobAccepted(data)
          ? await waitForJob<{
              status: string;
              container_name?: string;
              message?: string;
              logs?: string;
              ai_diagnosis?: string;
            }>(data.job_id)
          : data;
        setCreateResult(result);
        reloadCurrent();
      } else {
        const text = await res.text();
        try {
          const parsed = JSON.parse(text);
          if (parsed && Array.isArray(parsed.errors)) {
            setValidation(parsed);
            setCreateMsg(t('Compose invalide — corrigez les erreurs signalées.', 'Invalid compose — fix the reported errors.'));
          } else {
            setCreateMsg(parsed.message || text);
          }
        } catch {
          setCreateMsg(text);
        }
      }
    } catch (err) {
      setCreateMsg(String(err));
    }
    setCreating(false);
  };

  // Debounced server-side validation of the compose being edited.
  useEffect(() => {
    if (!createOpen) return;
    const timer = setTimeout(async () => {
      setValidating(true);
      try {
        const res = await fetch('/api/docker/compose/validate', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ yaml: createYaml, env: createEnvExists ? createEnv : '' }),
        });
        if (res.ok) setValidation(await res.json());
      } catch {
        /* ignore transient errors while typing */
      } finally {
        setValidating(false);
      }
    }, 350);
    return () => clearTimeout(timer);
  }, [createOpen, createYaml, createEnv, createEnvExists]);

  useEffect(() => {
    const services = composeValidation?.services ?? [];
    if (services.length === 0) return;
    setApplyService((prev) => {
      if (prev && services.includes(prev)) return prev;
      const byName = services.find((s) => s === composeService);
      if (byName) return byName;
      return services.length === 1 ? services[0] : '';
    });
  }, [composeValidation, composeService]);

  // Debounced validation for the existing container's compose editor.
  useEffect(() => {
    if (!composeOpen || composeLoading) return;
    const timer = setTimeout(async () => {
      setComposeValidating(true);
      try {
        const res = await fetch('/api/docker/compose/validate', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            yaml: composeYaml,
            env: composeEnvExists ? composeEnv : '',
          }),
        });
        if (res.ok) setComposeValidation(await res.json());
      } catch {
        /* ignore transient errors while typing */
      } finally {
        setComposeValidating(false);
      }
    }, 350);
    return () => clearTimeout(timer);
  }, [composeOpen, composeLoading, composeYaml, composeEnv, composeEnvExists]);

  // Auto-add keys referenced by the compose but absent from .env.
  useEffect(() => {
    if (!composeOpen) return;
    const missing = composeValidation?.missing_env ?? [];
    if (missing.length === 0) return;
    setComposeEnvExists(true);
    setComposeEnv((prev) => addEnvKeys(prev, missing));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [composeOpen, composeValidation]);

  // Automatically add referenced-but-missing keys to the .env with an empty
  // value, so the user only has to fill in the value.
  useEffect(() => {
    if (!createOpen) return;
    const missing = validation?.missing_env ?? [];
    if (missing.length === 0) return;
    setCreateEnvExists(true);
    setCreateEnv((prev) => addEnvKeys(prev, missing));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [createOpen, validation]);

  const openCompose = async (id: string, node: string = selectedNode) => {
    setComposeNode(node);
    setComposeOpen(true);
    setComposeLoading(true);
    setComposeMsg(null);
    setComposeValidation(null);
    setComposeContainerId(id);
    setComposeYaml('');
    setComposeEnv('');
    setComposeEnvExists(false);
    setComposeTab('compose');
    setComposeApplyResult(null);
    try {
      const res = await fetch(`${baseFor(node)}/containers/${id}/compose`, { cache: 'no-store' });
      if (res.ok) {
        const data = await res.json();
        setComposeService(data.service);
        setComposeYaml(data.yaml);
        setComposeEnv(data.env || '');
        setComposeEnvExists(Boolean(data.env_exists));
        setComposeSource(data.source === 'stored' ? 'stored' : 'generated');
      } else {
        setComposeMsg(await res.text());
      }
    } catch (err) {
      setComposeMsg(String(err));
    }
    setComposeLoading(false);
  };

  const saveCompose = async () => {
    if (!composeContainerId) return;
    setComposeSaving(true);
    setComposeMsg(null);
    try {
      const res = await fetch(`${baseFor(composeNode)}/containers/${composeContainerId}/compose`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          service: applyService,
          yaml: composeYaml,
          env: composeEnvExists ? composeEnv : '',
        }),
      });
      if (res.ok) {
        const data = await res.json();
        setComposeSource('stored');
        setComposeEnvExists(Boolean(data.env_exists));
        if (!data.env_exists) setComposeTab('compose');
        setComposeMsg(t('Enregistré.', 'Saved.'));
      } else {
        setComposeMsg(await res.text());
      }
    } catch (err) {
      setComposeMsg(String(err));
    }
    setComposeSaving(false);
  };

  const applyCompose = async () => {
    if (!composeContainerId) return;
    const item = findContainer(composeContainerId, composeNode);
    const targetName = (item?.names[0] || composeService).replace(/^\//, '');
    const critical = Boolean(item?.guard?.critical);
    if (
      critical &&
      !confirmCriticalAction(
        targetName,
        t('recréer ce conteneur depuis le compose', 'recreate this container from the compose')
      )
    ) {
      return;
    }
    if (
      !critical &&
      !confirm(
        t(
          `Recréer le conteneur « ${composeService} » à partir de ce compose ?\n\n` +
            `Le conteneur actuel sera conservé en sauvegarde et restauré automatiquement ` +
            `si le nouveau ne démarre pas ou devient unhealthy.`,
          `Recreate container “${composeService}” from this compose?\n\n` +
            `The current container will be kept as a backup and restored automatically ` +
            `if the new one fails to start or becomes unhealthy.`
        )
      )
    ) {
      return;
    }
    setComposeApplying(true);
    setComposeMsg(null);
    setComposeApplyResult(null);
    try {
      const headers: Record<string, string> = { 'Content-Type': 'application/json' };
      if (critical) headers['X-Guard-Critical-Confirm'] = 'true';
      const res = await fetch(
        withAsync(`${baseFor(composeNode)}/containers/${composeContainerId}/compose/apply`),
        {
          method: 'POST',
          headers,
          body: JSON.stringify({
            service: applyService,
            yaml: composeYaml,
            env: composeEnvExists ? composeEnv : '',
          }),
        }
      );
      if (res.ok) {
        const data = await res.json();
        const result = isJobAccepted(data)
          ? await waitForJob<{
              status: string;
              message?: string;
              logs?: string;
              ai_diagnosis?: string;
            }>(data.job_id)
          : data;
        setComposeApplyResult(result);
        setComposeSource('stored');
        if (result.status === 'applied') setComposeMsg(t('Appliqué avec succès.', 'Applied successfully.'));
        reloadCurrent(composeNode);
      } else {
        const text = await res.text();
        try {
          const parsed = JSON.parse(text);
          if (parsed && Array.isArray(parsed.errors)) {
            setComposeValidation(parsed);
            setComposeMsg(t('Compose invalide — corrigez les erreurs signalées.', 'Invalid compose — fix the reported errors.'));
          } else {
            setComposeMsg(parsed.message || text);
          }
        } catch {
          setComposeMsg(text);
        }
      }
    } catch (err) {
      setComposeMsg(String(err));
    }
    setComposeApplying(false);
  };

  const loadProxmox = async () => {
    try {
      const clustersRes = await fetch('/api/proxmox/clusters', { cache: 'no-store' });
      if (!clustersRes.ok) {
        setPveError(await clustersRes.text());
        return;
      }
      const clusters = await clustersRes.json();
      if (!Array.isArray(clusters) || clusters.length === 0) {
        setPveResources([]);
        setPveClusterName('');
        setPveError(null);
        return;
      }
      const cluster = clusters[0];
      setPveClusterName(cluster.name || '');
      const res = await fetch(`/api/proxmox/clusters/${cluster.id}/resources`, {
        cache: 'no-store',
      });
      if (!res.ok) {
        setPveError(await res.text());
        return;
      }
      const list = ((await res.json()) ?? []) as PveResource[];
      setPveResources(list);
      setPveError(null);
      setPveUpdatedAt(new Date());
    } catch (err) {
      setPveError(String(err));
    }
  };

  const loadPveHistory = async () => {
    try {
      const clustersRes = await fetch('/api/proxmox/clusters', { cache: 'no-store' });
      if (!clustersRes.ok) return;
      const clusters = await clustersRes.json();
      if (!Array.isArray(clusters) || clusters.length === 0) {
        setPveCpuHistory({});
        setPveMemHistory({});
        return;
      }
      const res = await fetch(`/api/proxmox/clusters/${clusters[0].id}/history`, {
        cache: 'no-store',
      });
      if (!res.ok) return;
      const data = await res.json();
      const samples = Array.isArray(data.samples) ? data.samples : [];
      const cpu: Record<string, number[]> = {};
      const mem: Record<string, number[]> = {};
      for (const sample of samples) {
        for (const vm of sample.vms ?? []) {
          if (!vm.id) continue;
          cpu[vm.id] = [
            ...(cpu[vm.id] ?? []),
            Math.min(100, Math.max(0, Math.round((vm.cpu ?? 0) * 100))),
          ];
          mem[vm.id] = [...(mem[vm.id] ?? []), pvePercent(vm.mem, vm.maxmem)];
        }
      }
      setPveCpuHistory(cpu);
      setPveMemHistory(mem);
    } catch {
      /* history is optional */
    }
  };

  const loadProxmoxIps = async () => {
    try {
      const clustersRes = await fetch('/api/proxmox/clusters', { cache: 'no-store' });
      if (!clustersRes.ok) return;
      const clusters = await clustersRes.json();
      if (!Array.isArray(clusters) || clusters.length === 0) return;
      const res = await fetch(`/api/proxmox/clusters/${clusters[0].id}/ips`, {
        cache: 'no-store',
      });
      if (!res.ok) return;
      const rows = ((await res.json()) ?? []) as PveIP[];
      const map: Record<number, PveIP> = {};
      for (const row of rows) map[row.vmid] = row;
      setPveIps(map);
    } catch {
      /* IPs are optional */
    }
  };

  const loadSshHosts = async () => {
    const res = await fetch('/api/ssh/hosts');
    if (res.ok) setSshHosts((await res.json()) ?? []);
  };

  const openSshSession = (host: SshHost) => {
    setSshSessions((current) =>
      current.some((session) => session.id === host.id) ? current : [...current, host]
    );
    setActiveSsh(host);
  };

  const closeSshSession = (id: number) => {
    const remaining = sshSessions.filter((session) => session.id !== id);
    setSshSessions(remaining);
    setActiveSsh((current) => (current?.id === id ? remaining[remaining.length - 1] ?? null : current));
  };

  const chooseAiEndpoint = (id: string, configOverride?: AiConfigResponse | null) => {
    const source = configOverride ?? aiConfig;
    const endpoint = source?.endpoints.find((item) => item.id === id);
    setAiEndpointID(id);
    setAiModel(endpoint?.default_model || endpoint?.models?.[0] || '');
    setAiModels(endpoint?.models ?? []);
  };

  const loadAIConfig = async () => {
    try {
      const res = await fetch('/api/ai/config', { cache: 'no-store' });
      if (!res.ok) return;
      const data = (await res.json()) as AiConfigResponse;
      setAiConfig(data);
      const current = data.endpoints.find((item) => item.id === aiEndpointID) ||
        data.endpoints.find((item) => item.id === data.default_endpoint_id) ||
        data.endpoints[0];
      if (current) {
        if (!aiEndpointID || !data.endpoints.some((item) => item.id === aiEndpointID)) {
          chooseAiEndpoint(current.id, data);
        } else {
          setAiModels(current.models ?? []);
        }
      } else {
        setAiEndpointID('');
        setAiModel('');
        setAiModels([]);
      }
    } catch {
      /* AI configuration is optional */
    }
  };

  useEffect(() => {
    try {
      localStorage.setItem('hg.nav.order', JSON.stringify(navOrder));
    } catch {
      /* ignore */
    }
  }, [navOrder]);

  useEffect(() => {
    try {
      localStorage.setItem('hg.nav.default', defaultTab);
    } catch {
      /* ignore */
    }
  }, [defaultTab]);

  useEffect(() => {
    loadDocker();
    loadSshHosts();
    loadNodes();
    const timer = setInterval(loadNodes, 60000);
    return () => clearInterval(timer);
  }, []);

  useEffect(() => {
    if (tab !== 'ai') return;
    loadAIConfig();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab]);

  useEffect(() => {
    if (tab !== 'proxmox') return;
    setPveCpuHistory({});
    setPveMemHistory({});
    loadProxmox();
    loadPveHistory();
    loadProxmoxIps();
    // One minute is enough: Proxmox history is sampled server-side every 60 s.
    const timer = setInterval(() => {
      loadProxmox();
      loadPveHistory();
      loadProxmoxIps();
    }, 60000);
    return () => clearInterval(timer);
  }, [tab]);

  useEffect(() => {
    if (selectedNode === 'all') {
      setStackEditorOpen(false);
      setCreateOpen(false);
      setDockerTab('containers');
      loadAllContainers();
    } else if (selectedNode === 'local') {
      loadDocker();
    } else {
      // Remote agents only expose containers; the other tabs are local-only.
      setDockerTab('containers');
      loadRemoteContainers(selectedNode);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedNode]);

  // Optional OIDC gate: /auth/me tells whether a login page is required.
  useEffect(() => {
    let cancelled = false;
    const check = async () => {
      try {
        const res = await fetch('/auth/me', { cache: 'no-store' });
        if (!res.ok) return;
        const data = await res.json();
        if (!cancelled) setAuth(data);
      } catch {
        /* keep previous state */
      }
    };
    check();
    const timer = setInterval(check, 60000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, []);

  const logout = async () => {
    await fetch('/auth/logout', { method: 'POST' });
    window.location.replace('/');
  };

  // Detect an outdated frontend bundle (e.g. after a redeploy): the JS file name
  // referenced by the server's index.html differs from the one we are running.
  useEffect(() => {
    const currentScript = Array.from(document.querySelectorAll('script[src]'))
      .map((el) => (el as HTMLScriptElement).src)
      .map((src) => src.split('/').pop() || '')
      .find((name) => name.startsWith('index-')) || '';
    let cancelled = false;
    const check = async () => {
      try {
        const res = await fetch('/api/version', { cache: 'no-store' });
        if (!res.ok) return;
        const data = await res.json();
        if (cancelled) return;
        setServerVersion({ version: data.version, asset: data.asset });
        setStaleBundle(Boolean(currentScript && data.asset && data.asset !== currentScript));
      } catch {
        /* ignore */
      }
    };
    check();
    const timer = setInterval(check, 60000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, []);

  const containerAction = async (
    id: string,
    action: 'start' | 'stop' | 'pause' | 'unpause',
    node: string = selectedNode
  ) => {
    const item = findContainer(id, node);
    const name = (item?.names[0] || id).replace(/^\//, '');
    const disruptive = action !== 'start' && action !== 'unpause';
    const critical = Boolean(item?.guard?.critical) && disruptive;
    if (
      critical &&
      !confirmCriticalAction(name, action === 'stop' ? t('arrêter', 'stop') : t('suspendre', 'pause'))
    ) {
      return;
    }
    const headers: Record<string, string> = { 'Content-Type': 'application/json' };
    if (critical) headers['X-Guard-Critical-Confirm'] = 'true';
    const res =
      node !== 'local'
        ? await fetch(`/api/nodes/${node}/containers/${id}/action`, {
            method: 'POST',
            headers,
            body: JSON.stringify({ action }),
          })
        : await fetch(`/api/docker/containers/${id}/${action}`, { method: 'POST', headers });
    if (!res.ok) {
      alert(await res.text());
      return;
    }
    reloadCurrent(node);
  };

  const deleteContainer = async (id: string, name: string, node: string = selectedNode) => {
    const item = findContainer(id, node);
    const critical = Boolean(item?.guard?.critical);
    if (critical) {
      if (
        !confirmCriticalAction(
          name,
          t('supprimer définitivement ce conteneur', 'permanently delete this container'),
          true
        )
      )
        return;
    } else if (
      !confirm(
        t(
          `Supprimer le conteneur « ${name} » ? Cette action est irréversible.`,
          `Remove container “${name}”? This cannot be undone.`
        )
      )
    ) {
      return;
    }
    const headers: Record<string, string> = {};
    if (critical) headers['X-Guard-Critical-Confirm'] = 'true';
    const res =
      node !== 'local'
        ? await fetch(`/api/nodes/${node}/containers/${id}?force=true`, {
            method: 'DELETE',
            headers,
          })
        : await fetch(`/api/docker/containers/${id}?force=true`, { method: 'DELETE', headers });
    if (!res.ok) {
      alert(await res.text());
      return;
    }
    reloadCurrent(node);
  };

  const runUpgrade = async (
    id: string,
    node: string,
    targetImage?: string,
    confirmCritical = false
  ): Promise<{
    container_name?: string;
    container_id?: string;
    image?: string;
    status?: string;
    updated?: boolean;
    message?: string;
    ai_diagnosis?: string;
    error?: string;
  }> => {
    const url =
      node === 'local'
        ? `/api/docker/containers/${id}/upgrade?force=true&async=true`
        : `/api/nodes/${node}/containers/${id}/upgrade?force=true&async=true`;
    const send = (confirmed: boolean) =>
      fetch(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          ...(confirmed ? { 'X-Guard-Critical-Confirm': 'true' } : {}),
        },
        body: JSON.stringify({ target_image: targetImage || '' }),
      });
    let res = await send(confirmCritical);
    if (res.status === 409) {
      const payload = await res.json().catch(() => null);
      const critical: string[] = Array.isArray(payload?.critical) ? payload.critical : [];
      const ok =
        critical.length > 0 &&
        confirm(
          t(
            `⚠ SERVICE(S) CRITIQUE(S)\n\n${critical.join(', ')}\n\n` +
              `Le Test & Update va recréer ces conteneurs.\n\nConfirmer ?`,
            `⚠ CRITICAL SERVICE(S)\n\n${critical.join(', ')}\n\n` +
              `Test & Update will recreate these containers.\n\nConfirm?`
          )
        );
      if (!ok) {
        return {
          error: t(
            `service(s) critique(s) protégé(s) : ${critical.join(', ') || 'confirmation requise'}`,
            `protected critical service(s): ${critical.join(', ') || 'confirmation required'}`
          ),
        };
      }
      res = await send(true);
    }
    if (!res.ok) {
      return { error: (await res.text()).trim() || `HTTP ${res.status}` };
    }
    const data = await res.json();
    if (isJobAccepted(data)) {
      try {
        return await waitForJob<{
          container_name?: string;
          container_id?: string;
          image?: string;
          status?: string;
          updated?: boolean;
          ai_diagnosis?: string;
        }>(data.job_id);
      } catch (err) {
        return { error: err instanceof Error ? err.message : String(err) };
      }
    }
    return data;
  };

  const runRollback = async (
    id: string,
    node: string,
    confirmCritical = false
  ): Promise<{
    container_name?: string;
    container_id?: string;
    image?: string;
    status?: string;
    updated?: boolean;
    message?: string;
    ai_diagnosis?: string;
    error?: string;
  }> => {
    const url =
      node === 'local'
        ? `/api/docker/containers/${id}/rollback?async=true`
        : `/api/nodes/${node}/containers/${id}/rollback?async=true`;
    const send = (confirmed: boolean) =>
      fetch(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          ...(confirmed ? { 'X-Guard-Critical-Confirm': 'true' } : {}),
        },
        body: '{}',
      });
    let res = await send(confirmCritical);
    if (res.status === 409) {
      const payload = await res.json().catch(() => null);
      const critical: string[] = Array.isArray(payload?.critical) ? payload.critical : [];
      if (critical.length > 0) {
        const ok = confirm(
          t(
            `⚠ SERVICE(S) CRITIQUE(S)\n\n${critical.join(', ')}\n\nLe retour arrière va recréer ces conteneurs.\n\nConfirmer ?`,
            `⚠ CRITICAL SERVICE(S)\n\n${critical.join(', ')}\n\nRollback will recreate these containers.\n\nConfirm?`
          )
        );
        if (!ok) return { error: t('retour arrière annulé', 'rollback cancelled') };
        res = await send(true);
      } else {
        return { error: (await res.text()).trim() || t('aucune version précédente disponible', 'no previous version available') };
      }
    }
    if (!res.ok) {
      return { error: (await res.text()).trim() || `HTTP ${res.status}` };
    }
    const data = await res.json();
    if (isJobAccepted(data)) {
      try {
        return await waitForJob<{
          container_name?: string;
          container_id?: string;
          image?: string;
          status?: string;
          updated?: boolean;
          message?: string;
          ai_diagnosis?: string;
        }>(data.job_id);
      } catch (err) {
        return { error: err instanceof Error ? err.message : String(err) };
      }
    }
    return data;
  };

  const triggerRollback = async (id: string, node: string = selectedNode) => {
    const item = findContainer(id, node);
    const name = (item?.names[0] || id).replace(/^\//, '');
    if (
      !confirm(
        t(
          `Revenir à la version précédente de ${name} ?\n\nLe conteneur actuel sera conservé comme version précédente.\nUne migration de schéma déjà appliquée n'est pas annulée.`,
          `Roll back ${name} to the previous version?\n\nThe current container will be kept as the new previous version.\nA schema migration already applied is not undone.`
        )
      )
    ) {
      return;
    }
    const critical = Boolean(item?.guard?.critical);
    if (critical && !confirmCriticalAction(name, t('revenir à la version précédente', 'roll back'))) {
      return;
    }
    setLoading(true);
    setStatusBanner(t(`Retour arrière de ${name}...`, `Rolling back ${name}...`));
    try {
      const data = await runRollback(id, node, critical);
      if (data.error) {
        setStatusBanner(t(`Retour arrière impossible (${name}) : ${data.error}`, `Rollback failed (${name}): ${data.error}`));
        return;
      }
      setStatusBanner(
        data.status === 'rollback-failed'
          ? t(
              `Retour arrière échoué sur ${data.container_name} — ${data.message || data.ai_diagnosis || ''}`,
              `Rollback failed on ${data.container_name} — ${data.message || data.ai_diagnosis || ''}`
            )
          : t(
              `Retour arrière effectué sur ${data.container_name} (${data.image}).`,
              `Rollback completed on ${data.container_name} (${data.image}).`
            )
      );
      await refreshAfterUpgrade(node, id, item, data);
    } catch (err) {
      setStatusBanner(t(`Échec : ${String(err)}`, `Failed: ${String(err)}`));
    } finally {
      setLoading(false);
    }
  };

  // After a promotion the container is recreated with a new ID. Re-check the
  // freshly installed image so Guard compares the running version (not the
  // stale pre-update one) with the registry.
  const refreshAfterUpgrade = async (
    node: string,
    previousID: string,
    item: ContainerItem | undefined,
    data: { container_id?: string; image?: string; status?: string; updated?: boolean }
  ) => {
    const newID = data.container_id || previousID;
    setNewerVersions((prev) => {
      const next = new Set(prev);
      next.delete(previousID);
      next.delete(newID);
      return next;
    });
    setUpdateInfo((prev) => {
      const next = { ...prev };
      delete next[previousID];
      delete next[newID];
      return next;
    });
    await reloadCurrent(node);
    if (item && (data.updated || data.status === 'promoted' || data.status === 'up-to-date')) {
      await checkForNewerVersions(
        [{ ...item, id: newID, image: data.image || item.image }],
        true
      );
    }
  };

  const triggerUpgrade = async (id: string, node: string = selectedNode, targetImage?: string) => {
    const item = findContainer(id, node);
    const name = (item?.names[0] || id).replace(/^\//, '');
    const critical = Boolean(item?.guard?.critical);
    if (critical && !confirmCriticalAction(name, t('lancer le Test & Update', 'run Test & Update'))) {
      return;
    }
    setLoading(true);
    setStatusBanner(
      t(
        'Exécution du pipeline Sandbox & Non-Régression...',
        'Running the Sandbox & Non-Regression pipeline...'
      )
    );
    try {
      const data = await runUpgrade(id, node, targetImage, critical);
      if (data.error) {
        setStatusBanner(t(`Échec (${name}) : ${data.error}`, `Failed (${name}): ${data.error}`));
        return;
      }
      setStatusBanner(
        data.status === 'rolled-back'
          ? t(
              `Rollback effectué sur ${data.container_name} — ${data.message || data.ai_diagnosis || 'conteneur précédent restauré'}`,
              `Rollback completed on ${data.container_name} — ${data.message || data.ai_diagnosis || 'previous container restored'}`
            )
          : data.status === 'test-failed'
            ? t(
                `Mise à jour de ${data.container_name} non appliquée : test échoué — ${data.message || data.ai_diagnosis || ''}`,
                `Update of ${data.container_name} not applied: test failed — ${data.message || data.ai_diagnosis || ''}`
              )
            : data.status === 'up-to-date'
              ? t(
                  `${data.container_name} est déjà à jour (${data.image}).`,
                  `${data.container_name} is already up to date (${data.image}).`
                )
              : t(
                  `Résultat (${data.container_name}) : ${data.status}`,
                  `Result (${data.container_name}): ${data.status}`
                )
      );
      await refreshAfterUpgrade(node, id, item, data);
    } catch (err) {
      setStatusBanner(t(`Échec : ${String(err)}`, `Failed: ${String(err)}`));
    } finally {
      setLoading(false);
    }
  };

  // Stack update runs the same tested pipeline container by container instead
  // of a blind `compose up`: pull, sandbox test, promotion, then rewrite the
  // stored compose so the new tags survive a future redeploy.
  const updateStack = async (name: string): Promise<{ ok: boolean; message: string }> => {
    if (stackUpdating) {
      return { ok: false, message: t('Une mise à jour est déjà en cours.', 'An update is already running.') };
    }
    const stackNode = selectedNode === 'local' || isAll ? 'local' : selectedNode;
    const pool =
      stackNode === 'local'
        ? isAll
          ? allContainers.filter((c) => nodeOf(c) === 'local')
          : containers
        : remoteContainers;
    const members = pool.filter((c) => (c.stack || '') === name);
    if (members.length === 0) {
      return { ok: false, message: t('Aucun conteneur trouvé pour cette stack.', 'No container found for this stack.') };
    }
    setStackUpdating(name);
    try {
      const planned: { item: ContainerItem; target: string }[] = [];
      const skipped: string[] = [];
      const problems: string[] = [];
      const containerLabel = (c: ContainerItem) => (c.names[0] || c.id).replace(/^\//, '');

      await Promise.all(
        members.map(async (c) => {
          try {
            const res = await fetch('/api/docker/images/check-update?force=true', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ image_name: c.image, force: true }),
            });
            const data = await res.json();
            if (data?.has_update && data?.target_image) {
              planned.push({ item: c, target: data.target_image });
            } else if (data?.error) {
              problems.push(`${containerLabel(c)} : ${data.error}`);
            } else {
              skipped.push(containerLabel(c));
            }
          } catch (err) {
            problems.push(`${containerLabel(c)} : ${String(err)}`);
          }
        })
      );
      // Stateful services (databases) are updated first so an application is
      // never moved to a version that expects a schema its database rejected.
      planned.sort((a, b) => {
        const statefulA = a.item.guard?.stateful ? 0 : 1;
        const statefulB = b.item.guard?.stateful ? 0 : 1;
        if (statefulA !== statefulB) return statefulA - statefulB;
        return containerLabel(a.item).localeCompare(containerLabel(b.item));
      });

      if (planned.length === 0) {
        if (problems.length > 0) {
          return {
            ok: false,
            message: t(
              `Aucune mise à jour appliquée. ${problems.join(' ; ')}`,
              `No update applied. ${problems.join('; ')}`
            ),
          };
        }
        return {
          ok: true,
          message: t(
            `Stack « ${name} » déjà à jour (${skipped.length} conteneur(s) vérifié(s)).`,
            `Stack “${name}” already up to date (${skipped.length} container(s) checked).`
          ),
        };
      }

      const critical = planned
        .filter(({ item }) => item.guard?.critical)
        .map(({ item }) => containerLabel(item));
      if (critical.length > 0) {
        const ok = confirm(
          t(
            `⚠ SERVICE(S) CRITIQUE(S)\n\nLa stack « ${name} » contient : ${critical.join(', ')}.\n` +
              `La mise à jour va tester puis recréer ces conteneurs.\n\nConfirmer ?`,
            `⚠ CRITICAL SERVICE(S)\n\nThe stack “${name}” contains: ${critical.join(', ')}.\n` +
              `The update will test and recreate these containers.\n\nConfirm?`
          )
        );
        if (!ok) {
          return {
            ok: false,
            message: t(
              `Mise à jour annulée : service(s) critique(s) protégé(s) — ${critical.join(', ')}.`,
              `Update cancelled: protected critical service(s) — ${critical.join(', ')}.`
            ),
          };
        }
      }

      setStatusBanner(
        t(`Mise à jour de la stack « ${name} »...`, `Updating stack “${name}”...`)
      );
      const changed: { from: string; to: string }[] = [];
      const failedFrom = new Set<string>();
      let aborted = false;
      for (const { item, target } of planned) {
        const label = containerLabel(item);
        if (aborted) {
          problems.push(
            t(
              `${label} : non mis à jour, un service précédent a échoué`,
              `${label}: not updated, a previous service failed`
            )
          );
          continue;
        }
        try {
          const data = await runUpgrade(item.id, nodeOf(item), target, critical.includes(label));
          if (data.error) {
            failedFrom.add(item.image);
            problems.push(`${label} : ${data.error}`);
            aborted = true;
          } else if (data.updated || data.status === 'promoted') {
            changed.push({ from: item.image, to: data.image || target });
            skipped.push(`${label} → ${data.image || target}`);
          } else if (data.status === 'up-to-date') {
            skipped.push(label);
          } else if (data.status === 'rolled-back') {
            failedFrom.add(item.image);
            problems.push(`${label} : rollback (${data.message || data.ai_diagnosis || 'test échoué'})`);
            aborted = true;
          } else if (data.status === 'test-failed') {
            failedFrom.add(item.image);
            problems.push(`${label} : test échoué, version précédente conservée (${data.message || data.ai_diagnosis || ''})`);
            aborted = true;
          } else {
            failedFrom.add(item.image);
            problems.push(`${label} : ${data.message || data.status || 'non mis à jour'}`);
            aborted = true;
          }
        } catch (err) {
          failedFrom.add(item.image);
          problems.push(`${label} : ${String(err)}`);
          aborted = true;
        }
      }

      if (changed.length > 0) {
        try {
          const infoRes = await fetch(`${nodeBase}/stacks/${encodeURIComponent(name)}`, { cache: 'no-store' });
          if (infoRes.ok) {
            const info = await infoRes.json();
            let yamlDoc = String(info.yaml || '');
            for (const { from, to } of changed) {
              if (from && to && from !== to) yamlDoc = yamlDoc.split(from).join(to);
            }
            if (yamlDoc && yamlDoc !== info.yaml) {
              await fetch(`${nodeBase}/stacks/${encodeURIComponent(name)}`, {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ yaml: yamlDoc, env: info.env || '' }),
              });
            }
          }
        } catch {
          problems.push(t('compose stocké non mis à jour', 'stored compose not updated'));
        }
      }

      await reloadCurrent(stackNode === 'local' ? undefined : stackNode);
      const updated = changed.length;
      const summary = t(
        `${updated} conteneur(s) mis à jour${problems.length ? `, ${problems.length} échec(s)` : ''}.`,
        `${updated} container(s) updated${problems.length ? `, ${problems.length} failure(s)` : ''}.`
      );
      setStatusBanner(
        t(`Stack « ${name} » : ${summary}`, `Stack “${name}”: ${summary}`)
      );
      return {
        ok: problems.length === 0,
        message: problems.length > 0 ? `${summary} ${problems.join(' ; ')}` : summary,
      };
    } finally {
      setStackUpdating(null);
    }
  };

  const generateCompose = async () => {
    setLoading(true);
    const res = await fetch('/api/ai/generate-compose', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        prompt: aiPrompt,
        group: 'homelab',
        auto_update: true,
        endpoint_id: aiEndpointID,
        model: aiModel,
      }),
    });
    if (res.ok) {
      const data = await res.json();
      setAiYaml(data.compose_yaml);
    }
    setLoading(false);
  };

  const copyAiYaml = () => {
    if (!aiYaml) return;
    const area = document.createElement('textarea');
    area.value = aiYaml;
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    try {
      document.execCommand('copy');
      setAiCopied(true);
      window.setTimeout(() => setAiCopied(false), 2000);
    } finally {
      document.body.removeChild(area);
    }
  };

  const openSettings = (id: Tab) => setSettingsTab((prev) => (prev === id ? null : id));

  const openLayout = () => {
    setLayoutDraft(navOrder);
    setLayoutDefault(defaultTab);
    setLayoutOpen(true);
  };

  const moveLayoutItem = (index: number, direction: -1 | 1) => {
    setLayoutDraft((prev) => {
      const target = index + direction;
      if (target < 0 || target >= prev.length) return prev;
      const next = [...prev];
      [next[index], next[target]] = [next[target], next[index]];
      return next;
    });
  };

  const saveLayout = () => {
    const order = normalizeNavOrder(layoutDraft);
    setNavOrder(order);
    setDefaultTab(layoutDefault);
    setTab(layoutDefault);
    setLayoutOpen(false);
  };

  if (auth === null) {
    return (
      <div className="min-h-screen bg-app flex items-center justify-center text-sm text-faint">
        {t('Chargement…', 'Loading…')}
      </div>
    );
  }

  if (auth.enabled && !auth.authenticated) {
    return <LoginPage />;
  }

  return (
    <div className="min-h-screen bg-app text-ink flex">
      <aside className="w-64 border-r border-line bg-panel/70 p-4 flex flex-col gap-1.5">
        <div className="flex items-center gap-2.5 px-2 py-3 mb-4 border-b border-line">
          <Shield className="w-6 h-6 text-orange-500" />
          <span className="font-bold tracking-tight text-lg">
            HOMELAB<span className="text-orange-500"> GUARD</span>
          </span>
        </div>

        {orderedNav.map(({ id, fr, en, icon: Icon }) => {
          const label = t(fr, en);
          const activeMain = tab === id && settingsTab === null;
          const activeSettings = settingsTab === id;
          return (
            <div
              key={id}
              className={`flex items-center rounded-lg transition-colors ${
                activeMain ? 'bg-orange-500/15' : ''
              } ${activeSettings ? 'bg-control/70' : ''}`}
            >
              <button
                onClick={() => {
                  setTab(id);
                  setSettingsTab(null);
                }}
                className={`flex-1 flex items-center gap-3 px-3 py-2.5 rounded-l-lg text-sm font-medium ${
                  activeMain ? 'text-orange-500' : 'text-muted hover:bg-control'
                }`}
              >
                <Icon className="w-4 h-4" /> {label}
              </button>
              {id !== 'agents' && id !== 'events' && id !== 'catalog' && (
                <button
                  onClick={() => openSettings(id)}
                  title={t(`Réglages — ${label}`, `Settings — ${label}`)}
                  aria-label={t(`Réglages ${label}`, `Settings ${label}`)}
                  className={`mr-1 p-2 rounded-md transition-colors ${
                    activeSettings
                      ? 'text-orange-500 bg-orange-500/15'
                      : 'text-faint hover:text-orange-500 hover:bg-control'
                  }`}
                >
                  <Settings className="w-4 h-4" />
                </button>
              )}
            </div>
          );
        })}

        <div className="mt-auto pt-3 border-t border-line text-[10px] text-faint leading-relaxed">
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <ThemeSwitcher />
            <LanguageSwitcher />
            <button
              onClick={openLayout}
              title={t('Personnaliser le menu', 'Customize menu')}
              aria-label={t('Personnaliser le menu', 'Customize menu')}
              className="p-2 rounded-md bg-control hover:bg-orange-600 text-ink-soft hover:text-white transition-colors"
            >
              <LayoutGrid className="w-3.5 h-3.5" />
            </button>
          </div>
          {auth.enabled && auth.authenticated && (
            <div className="mb-2">
              <div className="flex items-center gap-1.5">
                <span className="truncate text-muted" title={auth.email}>
                  {auth.email || auth.name || t('connecté', 'signed in')}
                </span>
                <span
                  className={`shrink-0 px-1.5 py-0.5 rounded text-[9px] uppercase tracking-wide ${
                    auth.admin
                      ? 'bg-emerald-500/15 text-emerald-400'
                      : 'bg-control text-faint'
                  }`}
                  title={
                    auth.admin
                      ? t(
                          'Administrateur — accès en lecture aux fichiers compose/.env',
                          'Administrator — read access to compose/.env files'
                        )
                      : t(
                          `Accès aux fichiers réservé au groupe ${auth.admin_group || 'admin'}`,
                          `File access restricted to the ${auth.admin_group || 'admin'} group`
                        )
                  }
                >
                  {auth.admin ? 'admin' : 'user'}
                </span>
              </div>
              <button
                onClick={logout}
                className="mt-1 text-[10px] text-orange-400 hover:text-orange-300 transition-colors"
              >
                {t('Se déconnecter', 'Sign out')}
              </button>
            </div>
          )}
          <div>Homelab Guard {serverVersion?.version ? `v${serverVersion.version}` : ''}</div>
          <div className="truncate font-mono text-faint" title={serverVersion?.asset}>
            {serverVersion?.asset || t('bundle inconnu', 'unknown bundle')}
          </div>
        </div>
      </aside>

      <main className="flex-1 min-w-0 p-6 overflow-y-auto">
        {staleBundle && (
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-orange-500/40 bg-orange-950/30 p-3 text-sm text-orange-200">
            <span>
              {t('Une nouvelle version de l’interface est disponible (serveur', 'A new UI version is available (server')}
              {serverVersion?.version ? ` v${serverVersion.version}` : ''}
              {t(
                '). Votre navigateur affiche encore l’ancien bundle.',
                '). Your browser is still running the old bundle.'
              )}
            </span>
            <button
              onClick={() => {
                const url = new URL(window.location.href);
                url.searchParams.set('_v', Date.now().toString());
                window.location.replace(url.toString());
              }}
              className="px-3 py-1.5 rounded-md bg-orange-600 hover:bg-orange-500 text-white text-xs font-medium transition-colors"
            >
              {t('Recharger maintenant', 'Reload now')}
            </button>
          </div>
        )}
        {statusBanner && (
          <div className="mb-6 rounded-lg border border-orange-500/30 bg-orange-950/40 p-4 text-sm text-orange-200 flex justify-between items-start">
            <pre className="whitespace-pre-wrap font-sans">{statusBanner}</pre>
            <button
              onClick={() => setStatusBanner(null)}
              className="text-xs text-muted hover:text-ink ml-4"
            >
              {t('Fermer', 'Close')}
            </button>
          </div>
        )}

        {(auth?.role === 'viewer' || auth?.role === 'user') && (
          <div className="mb-6 rounded-lg border border-amber-500/40 bg-amber-950/30 p-3 text-sm text-amber-200">
            {auth?.role === 'viewer'
              ? t(
                  'Mode lecture seule : OIDC est désactivé. Consultation, journaux et générateur de compose IA sont disponibles ; les écritures, le compose, les agents, le terminal, le SSH et le déploiement sont bloqués.',
                  'Read-only mode: OIDC is disabled. Viewing, logs and the AI Compose generator are available; writes, compose, agents, terminal, SSH and deployment are blocked.'
                )
              : t(
                  'Mode lecture seule : rôle utilisateur OIDC. Consultation, journaux, compose en lecture seule et générateur de compose IA sont disponibles ; les écritures, les agents, le terminal, le SSH et la configuration sont réservés aux administrateurs.',
                  'Read-only mode: OIDC user role. Viewing, logs, read-only compose and the AI Compose generator are available; writes, agents, terminal, SSH and configuration are restricted to administrators.'
                )}
          </div>
        )}
        {settingsTab !== null ? (
          <div>
            <div className="flex items-center gap-3 mb-6">
              <button
                onClick={() => setSettingsTab(null)}
                className="inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-control hover:bg-control-hover text-sm transition-colors"
              >
                <ArrowLeft className="w-4 h-4" /> {t('Retour', 'Back')}
              </button>
              <h1 className="text-xl font-semibold">
                {t('Réglages', 'Settings')} —{' '}
                <span className="text-orange-500">
                  {t(SETTINGS_LABEL[settingsTab].fr, SETTINGS_LABEL[settingsTab].en)}
                </span>
              </h1>
            </div>
            {settingsTab === 'docker' && <DockerSettings onNodesChanged={loadNodes} canManageAgents={canAgentsManage} canSettingsWrite={canSettingsWrite} />}
            {settingsTab === 'proxmox' && <ProxmoxSettings canManage={canAgentsManage} canDelete={canSettingsWrite} />}
            {settingsTab === 'cloudflare' && (
              <CloudflarePanel view="settings" isAdmin={Boolean(perms?.cloudflare_write)} />
            )}
            {settingsTab === 'tailscale' && (
              <TailscalePanel view="settings" isAdmin={Boolean(perms?.tailscale_write)} />
            )}
            {settingsTab === 'ssh' && <SshSettings isAdmin={canSshManage} canCreate={canSshCreate} />}
            {settingsTab === 'ai' && <AiSettings isAdmin={canSettingsWrite} />}
          </div>
        ) : (
          <>
            {tab === 'agents' && (
              <AgentsPanel canManage={canAgentsManage} onNodesChanged={loadNodes} />
            )}

            {tab === 'events' && <EventsPanel />}

            {tab === 'catalog' && <CatalogPanel canManage={canSettingsWrite} />}

            {tab === 'docker' && (
              <section>
                <div className="flex justify-between items-center mb-4">
                  <h1 className="text-xl font-semibold">{t('Containers', 'Containers')}</h1>
                  <div className="flex items-center gap-2">
                    <select
                      value={selectedNode}
                      onChange={(e) => setSelectedNode(e.target.value)}
                      title={t('Nœud dont on affiche les conteneurs', 'Node whose containers are displayed')}
                      className="rounded-md border border-line bg-app px-2 py-1.5 text-sm text-ink focus:border-orange-500 focus:outline-none"
                    >
                      <option value="local">{`🟢 ${t('Hôte local', 'Local host')}`}</option>
                      <option value="all">{`🌐 ${t('Tous les nœuds', 'All nodes')}`}</option>
                      {nodes
                        .filter((n) => !n.local && (n.kind === 'docker' || (n.capabilities ?? []).includes('docker')))
                        .map((n) => (
                          <option key={n.id} value={String(n.id)}>
                            {`${n.online ? '🟢' : '🟠'} ${n.name}`}
                          </option>
                        ))}
                    </select>
                    {canDockerWrite && (<>
                    <button
                      onClick={() => {
                        setStackEditing(null);
                        setStackEditorOpen(true);
                      }}
                      disabled={isAll}
                      title={
                        isAll
                          ? t('Sélectionnez un nœud pour déployer une stack', 'Select a node to deploy a stack')
                          : t('Déployer un compose multi-services (stack)', 'Deploy a multi-service compose (stack)')
                      }
                      className="flex items-center gap-2 px-3 py-1.5 rounded-md border border-orange-500/60 text-orange-400 hover:bg-orange-500/15 text-sm font-medium transition-colors disabled:opacity-40 disabled:cursor-not-allowed"
                    >
                      <Layers className="w-4 h-4" /> Stacks
                    </button>
                    <button
                      onClick={openCreate}
                      disabled={isAll}
                      title={
                        isAll
                          ? t('Sélectionnez un nœud pour créer un conteneur', 'Select a node to create a container')
                          : t(
                              "Créer un conteneur simple à partir d'un compose (sans IA)",
                              'Create a single container from a compose (without AI)'
                            )
                      }
                      className="flex items-center gap-2 px-3 py-1.5 rounded-md bg-orange-600 hover:bg-orange-500 text-white text-sm font-medium transition-colors disabled:opacity-40 disabled:cursor-not-allowed"
                    >
                      <Plus className="w-4 h-4" /> {t('Nouveau', 'New')}
                    </button>
                    </>)}
                    <button
                      onClick={() => checkForNewerVersions(undefined, true)}
                      disabled={loading}
                      title={t(
                        'Vérifier les nouvelles versions d’images (mise en cache 24 h)',
                        'Check for new image versions (cached for 24 h)'
                      )}
                      className="flex items-center gap-2 px-3 py-1.5 rounded-md bg-control hover:bg-orange-600 text-sm transition-colors disabled:opacity-50"
                    >
                      <PackageCheck className="w-4 h-4" /> {t('Vérifier les MAJ', 'Check updates')}
                    </button>
                    <button
                      onClick={() => {
                        reloadCurrent();
                        setResourceRefresh((v) => v + 1);
                      }}
                      className="flex items-center gap-2 px-3 py-1.5 rounded-md bg-control hover:bg-orange-600 text-sm transition-colors"
                    >
                      <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />{' '}
                      {t('Actualiser', 'Refresh')}
                    </button>
                    <button
                      onClick={() => openSettings('docker')}
                      title={t('Réglages Containers', 'Container settings')}
                      className="p-2 rounded-md bg-control hover:bg-orange-600 text-ink-soft hover:text-white transition-colors"
                    >
                      <Settings className="w-4 h-4" />
                    </button>
                  </div>
                </div>

                <nav className="mb-6 flex flex-wrap items-center gap-1 border-b border-line">
                  <div className="flex flex-wrap items-center gap-1">
                    {(
                      [
                        { id: 'containers', fr: 'Conteneurs', en: 'Containers', icon: Box },
                        { id: 'stacks', fr: 'Stacks', en: 'Stacks', icon: Layers },
                        { id: 'networks', fr: 'Réseaux', en: 'Networks', icon: Network },
                        { id: 'images', fr: 'Images', en: 'Images', icon: Layers },
                        { id: 'volumes', fr: 'Volumes', en: 'Volumes', icon: Database },
                      ] as { id: DockerTab; fr: string; en: string; icon: LucideIcon }[]
                    ).map(({ id, fr, en, icon: Icon }) => (
                      <button
                        key={id}
                        onClick={() => setDockerTab(id)}
                        disabled={isAll && id !== 'containers'}
                        title={
                          isAll && id !== 'containers'
                            ? t('Sélectionnez un nœud pour gérer cette section', 'Select a node to manage this section')
                            : undefined
                        }
                        className={`inline-flex items-center gap-2 px-3.5 py-2.5 text-sm font-medium border-b-2 -mb-px transition-colors ${
                          dockerTab === id
                            ? 'border-orange-500 text-orange-500'
                            : 'border-transparent text-muted hover:text-ink'
                        } disabled:opacity-40 disabled:cursor-not-allowed`}
                      >
                        <Icon className="w-4 h-4" /> {t(fr, en)}
                      </button>
                    ))}
                  </div>
                  <div className="ml-auto flex items-center gap-2 pb-1.5">
                    <div className="relative">
                      <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-faint" />
                      <input
                        type="search"
                        value={containerSearch}
                        onChange={(e) => setContainerSearch(e.target.value)}
                        placeholder={t('Rechercher…', 'Search…')}
                        className="w-56 rounded-md border border-line bg-app py-1.5 pl-8 pr-8 text-xs text-ink placeholder-faint focus:border-orange-500 focus:outline-none"
                      />
                      {containerSearch && (
                        <button
                          type="button"
                          onClick={() => setContainerSearch('')}
                          title={t('Effacer la recherche', 'Clear search')}
                          className="absolute right-2 top-1/2 -translate-y-1/2 text-faint hover:text-ink"
                        >
                          <X className="h-3.5 w-3.5" />
                        </button>
                      )}
                    </div>
                    {dockerTab === 'containers' && (
                      <span className="whitespace-nowrap text-[11px] text-faint">
                        {displayedContainers.length}/{sortedContainers.length}
                      </span>
                    )}
                  </div>
                </nav>

                {(dockerTab === 'images' || dockerTab === 'volumes') && !isAll && (
                  <DiskUsageBar refreshKey={resourceRefresh} base={nodeBase} />
                )}

                {dockerTab === 'stacks' && !isAll && (
                  <StacksPanel
                    base={nodeBase}
                    refreshKey={resourceRefresh}
                    search={containerSearch}
                    onUpdate={canDockerWrite ? updateStack : undefined}
                    updating={canDockerWrite ? stackUpdating : null}
                    canWrite={canDockerWrite}
                    onEdit={(stackName) => {
                      setStackEditing(stackName);
                      setStackEditorOpen(true);
                    }}
                  />
                )}
                {dockerTab === 'networks' && !isAll && (
                  <NetworksPanel base={nodeBase} search={containerSearch} canWrite={canDockerWrite} onChanged={() => setResourceRefresh((v) => v + 1)} />
                )}
                {dockerTab === 'images' && !isAll && (
                  <ImagesPanel base={nodeBase} search={containerSearch} canWrite={canDockerWrite} onChanged={() => setResourceRefresh((v) => v + 1)} />
                )}
                {dockerTab === 'volumes' && !isAll && (
                  <VolumesPanel base={nodeBase} search={containerSearch} canWrite={canDockerWrite} onChanged={() => setResourceRefresh((v) => v + 1)} />
                )}

                {dockerTab === 'containers' && isAll && (
                  <div className="mb-4 flex flex-wrap items-center gap-2 rounded-lg border border-line bg-panel/60 p-3 text-xs text-muted">
                    <span className="font-medium text-ink">
                      🌐 {t('Tous les nœuds', 'All nodes')}
                    </span>
                    <span className="text-faint">
                      {t(
                        'Conteneurs de l\'hôte local et de tous les agents, avec routage des actions vers le bon nœud.',
                        'Containers from the local host and all agents, with actions routed to the right node.'
                      )}
                    </span>
                  </div>
                )}

                {dockerTab === 'containers' && isRemote && (
                  <div className="mb-4 flex flex-wrap items-center gap-2 rounded-lg border border-line bg-panel/60 p-3 text-xs text-muted">
                    <span className="font-medium text-ink">
                      {t('Agent distant :', 'Remote agent:')}{' '}
                      {nodes.find((n) => String(n.id) === selectedNode)?.name || selectedNode}
                    </span>
                    <span
                      className={`px-2 py-0.5 rounded-full ${
                        nodes.find((n) => String(n.id) === selectedNode)?.online
                          ? 'bg-emerald-500/15 text-emerald-500'
                          : 'bg-red-500/15 text-red-400'
                      }`}
                    >
                      {nodes.find((n) => String(n.id) === selectedNode)?.online
                        ? t('en ligne', 'online')
                        : t('hors ligne', 'offline')}
                    </span>
                    <span className="text-faint">
                      {t(
                        "Toutes les actions sont exécutées par l'agent : cycle de vie, logs, compose, Test & Update, suppression.",
                        'All actions are executed by the agent: lifecycle, logs, compose, Test & Update, removal.'
                      )}
                    </span>
                  </div>
                )}

                {dockerTab === 'containers' && remoteError && (
                  <div className="mb-4 flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/25 p-3 text-xs text-red-300">
                    <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
                    <pre className="whitespace-pre-wrap font-sans">{remoteError}</pre>
                  </div>
                )}

                {dockerTab === 'containers' && (
                <div className="overflow-x-auto rounded-xl border border-line bg-panel/40">
                  <table className="w-full text-left text-sm">
                    <thead className="border-b border-line text-muted">
                      <tr>
                        {isAll && <SortHeader label={t('Nœud', 'Node')} sortKey="node" />}
                        <SortHeader label={t('Service', 'Service')} sortKey="name" />
                        <SortHeader label={t('Image', 'Image')} sortKey="image" />
                        <SortHeader label={t('État', 'State')} sortKey="state" />
                        <SortHeader label={t('Moteur', 'Engine')} sortKey="runtime" />
                        <SortHeader label={t('Réseaux', 'Networks')} sortKey="networks" />
                        <SortHeader label={t('Ports', 'Ports')} sortKey="ports" />
                        <SortHeader label={t('Mode / Test', 'Mode / Test')} sortKey="guard" />
                        <th className="p-3">Compose</th>
                        <SortHeader label={t('Mise à jour', 'Update')} sortKey="update" />
                        <th className="p-3">{t('Logs & exec', 'Logs & exec')}</th>
                        <th className="p-3 text-right">{t('Actions', 'Actions')}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-line/60">
                      {displayedContainers.map((c) => (
                        <tr key={`${nodeOf(c)}:${c.id}`} className="hover:bg-panel/70">
                          {isAll && (
                            <td className="p-3 text-xs text-ink-soft">
                              {c.node_name || nodeOf(c)}
                            </td>
                          )}
                          <td className="p-3 font-medium">
                            <div className="flex items-center justify-between gap-2">
                              <span className="min-w-0 truncate" title={c.names[0]?.replace('/', '')}>
                                {c.names[0]?.replace('/', '')}
                              </span>
                              {c.guard.stateful && (
                                <span
                                  className="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded bg-sky-950/70 text-sky-400 ring-1 ring-sky-500/20"
                                  title={t(
                                    'Service avec état (base de données ou courtier) : la mise à jour conserve l’ancien conteneur jusqu’à validation et le restaure en cas d’échec. Une migration de schéma n’est pas annulée : sauvegardez avant.',
                                    'Stateful service (database or broker): the update keeps the previous container until validation and restores it on failure. A schema migration is not undone: back up first.'
                                  )}
                                  aria-label={t('Service avec état', 'Stateful service')}
                                >
                                  <Database className="w-3.5 h-3.5" />
                                </span>
                              )}
                              {c.guard.critical && (
                                <span
                                  className="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded bg-red-950/70 text-red-400 ring-1 ring-red-500/20"
                                  title={t(
                                    `Service critique${
                                      c.guard.critical_type
                                        ? ` — type ${c.guard.critical_type}`
                                        : ' (guard.critical=true)'
                                    } : confirmation explicite requise pour toute action destructive, jamais mis à jour automatiquement.`,
                                    `Critical service${
                                      c.guard.critical_type
                                        ? ` — type ${c.guard.critical_type}`
                                        : ' (guard.critical=true)'
                                    }: explicit confirmation required for any destructive action, never updated automatically.`
                                  )}
                                  aria-label={t('Service critique', 'Critical service')}
                                >
                                  <ShieldAlert className="w-3.5 h-3.5" />
                                </span>
                              )}
                            </div>
                          </td>
                          <td className="p-3 font-mono text-xs text-muted">
                            <div className="max-w-[40ch] truncate whitespace-nowrap" title={c.image}>
                              {shortImage(c.image, 40)}
                            </div>
                          </td>
                          <td className="p-3">
                            <span
                              className={`px-2 py-0.5 rounded-full text-xs ${
                                c.state === 'running'
                                  ? 'bg-emerald-500/15 text-emerald-500'
                                  : 'bg-control text-ink-soft'
                              }`}
                            >
                              {c.state}
                            </span>
                          </td>
                          <td className="p-3 text-xs text-ink-soft capitalize">
                            {c.runtime || t('inconnu', 'unknown')}
                          </td>
                          <td className="p-3">
                            <CompactCell items={c.networks} icon={Network} mono={false} />
                          </td>
                          <td className="p-3">
                            <CompactCell items={c.ports} icon={Plug} />
                          </td>
                          <td className="p-3 text-xs text-ink-soft">
                            {c.guard.enabled
                              ? `${c.guard.update_mode} (${c.guard.test_strategy})`
                              : t('Non géré', 'Unmanaged')}
                          </td>
                          <td className="p-3">
                            {canComposeRead && (
                              <button
                                onClick={() => openCompose(c.id, nodeOf(c))}
                                className="p-1.5 rounded bg-control hover:bg-orange-500/30 text-muted hover:text-orange-500 transition-colors"
                                title={t('Afficher / modifier le compose', 'View / edit compose')}
                              >
                                <FileCode className="w-3.5 h-3.5" />
                              </button>
                            )}
                          </td>
                          <td className="p-3">
                            <div className="flex flex-col items-start gap-1.5">
                              {c.newer_version_available || newerVersions.has(c.id) ? (
                                (() => {
                                  const info = updateInfo[c.id];
                                  const sameTag = Boolean(info?.latest_tag && info?.current_tag === info.latest_tag);
                                  const checked = info?.checked_at
                                    ? ` — ${new Date(info.checked_at).toLocaleString()}`
                                    : '';
                                  const title = sameTag
                                    ? t(
                                        `Le tag ${info?.current_tag} a été mis à jour dans le registre.${checked}`,
                                        `The ${info?.current_tag} tag was updated in the registry.${checked}`
                                      )
                                    : info?.latest_tag
                                      ? `${t('Version disponible', 'Available version')} : ${info.latest_tag}${checked}`
                                      : t('Une nouvelle version est disponible.', 'A new version is available.');
                                  const href = updateReleaseURL(info);
                                  const badge = (
                                    <span
                                      title={title}
                                      className="inline-flex max-w-[190px] items-center gap-1 truncate rounded-full bg-orange-500/15 px-2 py-0.5 text-xs text-orange-500"
                                    >
                                      <PackageCheck className="w-3 h-3 shrink-0" />{' '}
                                      <span className="truncate">
                                        {sameTag ? t('Nouvelle version', 'New version') : info?.latest_tag || t('Nouvelle version', 'New version')}
                                      </span>
                                    </span>
                                  );
                                  return (
                                    <>
                                      {href ? (
                                        <a
                                          href={href}
                                          target="_blank"
                                          rel="noreferrer"
                                          title={t('Ouvrir la page de la nouvelle version', 'Open the new version page')}
                                          className="inline-flex items-center gap-1 hover:opacity-80"
                                        >
                                          {badge}
                                          <ExternalLink className="w-3 h-3 text-orange-400" />
                                        </a>
                                      ) : badge}
                                      {c.stack && (
                                        <button
                                          type="button"
                                          onClick={() => {
                                            setContainerSearch(c.stack || '');
                                            setDockerTab('stacks');
                                          }}
                                          className="inline-flex items-center gap-1 text-[10px] text-muted hover:text-orange-300"
                                          title={t('Mettre à jour la stack', 'Update the stack')}
                                        >
                                          <Layers className="w-3 h-3" /> {t('Voir la stack', 'View stack')}
                                        </button>
                                      )}
                                    </>
                                  );
                                })()
                              ) : (
                                <span className="text-xs text-faint" title={updateInfo[c.id]?.error || undefined}>
                                  —
                                </span>
                              )}
                            </div>
                          </td>
                          <td className="p-3">
                            <div className="inline-flex items-center gap-1.5">
                              <button
                                onClick={() => openLogs(c.id, nodeOf(c))}
                                className="p-1.5 rounded bg-control hover:bg-orange-500/30 text-muted hover:text-orange-500 transition-colors"
                                title={t('Voir les logs', 'View logs')}
                              >
                                <Eye className="w-3.5 h-3.5" />
                              </button>
                              {canExec && (
                                <button
                                  onClick={() =>
                                    openExec(
                                      c.id,
                                      c.names[0]?.replace('/', '') || c.id,
                                      nodeOf(c)
                                    )
                                  }
                                  className="p-1.5 rounded bg-control hover:bg-emerald-500/30 text-muted hover:text-emerald-400 transition-colors"
                                  title={t('Ouvrir un terminal (exec)', 'Open a terminal (exec)')}
                                >
                                  <TermIcon className="w-3.5 h-3.5" />
                                </button>
                              )}
                            </div>
                          </td>
                          <td className="p-3 text-right">
                            {canDockerWrite && (
                            <div className="inline-flex items-center gap-1.5">
                              <button
                                onClick={() =>
                                  containerAction(c.id, c.state === 'paused' ? 'unpause' : 'start', nodeOf(c))
                                }
                                disabled={c.state === 'running' || c.state === 'restarting'}
                                title={c.state === 'paused' ? t('Reprendre', 'Resume') : t('Démarrer', 'Start')}
                                className="p-1.5 rounded bg-control text-emerald-400 hover:bg-emerald-500/20 transition-colors disabled:opacity-40 disabled:cursor-not-allowed"
                              >
                                <Play className="w-3.5 h-3.5" />
                              </button>
                              <button
                                onClick={() =>
                                  containerAction(c.id, c.state === 'paused' ? 'unpause' : 'pause', nodeOf(c))
                                }
                                disabled={c.state !== 'running' && c.state !== 'paused'}
                                title={c.state === 'paused' ? t('Reprendre', 'Resume') : t('Suspendre', 'Pause')}
                                className="p-1.5 rounded bg-control text-orange-400 hover:bg-orange-500/20 transition-colors disabled:opacity-40 disabled:cursor-not-allowed"
                              >
                                {c.state === 'paused' ? (
                                  <Play className="w-3.5 h-3.5" />
                                ) : (
                                  <Pause className="w-3.5 h-3.5" />
                                )}
                              </button>
                              <button
                                onClick={() =>
                                  containerAction(c.id, 'stop', nodeOf(c))
                                }
                                disabled={c.state !== 'running' && c.state !== 'paused'}
                                title={t('Arrêter', 'Stop')}
                                className="p-1.5 rounded bg-control text-red-400 hover:bg-red-500/20 transition-colors disabled:opacity-40 disabled:cursor-not-allowed"
                              >
                                <Square className="w-3.5 h-3.5" />
                              </button>
                              <button
                                disabled={loading}
                                onClick={() => triggerRollback(c.id, nodeOf(c))}
                                title={t('Revenir à la version précédente', 'Roll back to the previous version')}
                                className="p-1.5 rounded bg-control text-amber-400 hover:bg-amber-500/20 transition-colors disabled:opacity-40"
                              >
                                <RotateCcw className="w-3.5 h-3.5" />
                              </button>
                              <button
                                disabled={loading}
                                onClick={() => triggerUpgrade(c.id, nodeOf(c), updateInfo[c.id]?.target_image)}
                                className="px-2.5 py-1 rounded bg-orange-600 hover:bg-orange-500 text-xs font-medium disabled:opacity-50 transition-colors"
                              >
                                Test & Update
                              </button>
                              <button
                                onClick={() =>
                                  deleteContainer(c.id, (c.names[0] || '').replace(/^\//, ''), nodeOf(c))
                                }
                                title={t('Supprimer le conteneur', 'Remove container')}
                                className="p-1.5 rounded bg-red-500/10 text-red-400 hover:bg-red-500/20 transition-colors"
                              >
                                <Trash2 className="w-3.5 h-3.5" />
                              </button>
                            </div>
                            )}
                          </td>
                        </tr>
                      ))}
                      {displayedContainers.length === 0 && (
                        <tr>
                          <td colSpan={isAll ? 12 : 11} className="p-6 text-center text-sm text-faint">
                            {containerSearch
                              ? t('Aucun conteneur ne correspond à la recherche.', 'No container matches the search.')
                              : t('Aucun conteneur.', 'No container.')}
                          </td>
                        </tr>
                      )}
                    </tbody>
                  </table>
                </div>
                )}
              </section>
            )}

            {tab === 'proxmox' && (
              <section>
                <div className="flex flex-wrap justify-between items-start gap-4 mb-6">
                  <div>
                    <h1 className="text-xl font-semibold">
                      {t('Cluster Proxmox VE — Nœuds, VM & LXC', 'Proxmox VE cluster — Nodes, VMs & LXCs')}
                    </h1>
                    <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-faint">
                      {pveClusterName && <span className="text-muted">{pveClusterName}</span>}
                      <span className="inline-flex items-center gap-1.5">
                        <span className="relative flex h-2 w-2">
                          <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-60" />
                          <span className="relative inline-flex h-2 w-2 rounded-full bg-emerald-500" />
                        </span>
                        {t(
                          'CPU / RAM sur 60 min — échantillon toutes les 60 s',
                          'CPU / RAM over 60 min — sampled every 60 s'
                        )}
                      </span>
                      {pveUpdatedAt && (
                        <span className="font-mono">{pveUpdatedAt.toLocaleTimeString()}</span>
                      )}
                      {pveError && (
                        <span
                          className="inline-flex items-center gap-1 text-amber-400"
                          title={pveError}
                        >
                          <AlertCircle className="w-3 h-3" />
                          {t('actualisation en échec', 'refresh failed')}
                        </span>
                      )}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <button
                      onClick={() => {
                        loadProxmox();
                        loadPveHistory();
                        loadProxmoxIps();
                      }}
                      title={t('Actualiser maintenant', 'Refresh now')}
                      className="p-2 rounded-md bg-control hover:bg-control-hover text-ink-soft transition-colors"
                    >
                      <RefreshCw className="w-4 h-4" />
                    </button>
                    <button
                      onClick={() => openSettings('proxmox')}
                      title={t('Réglages Proxmox VE', 'Proxmox VE settings')}
                      className="p-2 rounded-md bg-control hover:bg-orange-600 text-ink-soft hover:text-white transition-colors"
                    >
                      <Settings className="w-4 h-4" />
                    </button>
                  </div>
                </div>

                {pveError && pveResources.length === 0 && (
                  <div className="mb-4 flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
                    <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
                    <pre className="whitespace-pre-wrap font-sans">{pveError}</pre>
                  </div>
                )}

                {pveResources.filter((r) => r.type === 'qemu' || r.type === 'lxc').length === 0 ? (
                  <div className="rounded-xl border border-line bg-panel/50 p-8 text-center text-sm text-faint">
                    {t(
                      'Aucune VM ou LXC. Vérifiez la connexion Proxmox dans les réglages.',
                      'No VM or LXC. Check the Proxmox connection in settings.'
                    )}
                  </div>
                ) : (
                  <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
                    {pveResources
                      .filter((r) => r.type === 'qemu' || r.type === 'lxc')
                      .map((vm) => {
                        const cpuPct = Math.min(
                          100,
                          Math.max(0, Math.round((vm.cpu ?? 0) * 100))
                        );
                        const memPct = pvePercent(vm.mem, vm.maxmem);
                        const ipInfo = vm.vmid ? pveIps[vm.vmid] : undefined;
                        const ips = ipInfo?.ips ?? [];
                        const diskUsed =
                          vm.disk && vm.disk > 0 ? vm.disk : (ipInfo?.disk_used ?? 0);
                        const diskTotal =
                          vm.maxdisk && vm.maxdisk > 0
                            ? vm.maxdisk
                            : (ipInfo?.disk_total ?? 0);
                        const diskPct = pvePercent(diskUsed, diskTotal);
                        const cpuHistory = pveCpuHistory[vm.id] ?? [cpuPct];
                        const memHistory = pveMemHistory[vm.id] ?? [memPct];
                        const tags = (vm.tags ?? '')
                          .split(/[;,]/)
                          .map((tag) => tag.trim())
                          .filter(Boolean);

                        return (
                          <div
                            key={vm.id}
                            className="rounded-xl border border-line bg-panel/50 p-4 flex flex-col gap-3"
                          >
                            <div className="flex items-start justify-between gap-2">
                              <div className="min-w-0">
                                <div className="flex items-center gap-2 min-w-0">
                                  <span className="font-semibold truncate">
                                    {vm.name || `VM ${vm.vmid}`}
                                  </span>
                                  <span className="shrink-0 text-xs text-faint">#{vm.vmid}</span>
                                </div>
                                <p className="mt-0.5 text-xs text-muted">
                                  {vm.node} • {vm.type.toUpperCase()}
                                </p>
                              </div>
                              <span
                                className={`shrink-0 text-xs px-2 py-0.5 rounded-full ${
                                  vm.status === 'running'
                                    ? 'bg-emerald-500/15 text-emerald-500'
                                    : vm.status === 'paused'
                                      ? 'bg-amber-500/15 text-amber-400'
                                      : 'bg-orange-500/15 text-orange-500'
                                }`}
                              >
                                {vm.status}
                              </span>
                            </div>

                            {tags.length > 0 && (
                              <div className="flex flex-wrap items-center gap-1">
                                <Tags className="w-3 h-3 text-faint" />
                                {tags.map((tag) => {
                                  const style = pveTagStyle(tag);
                                  return (
                                    <span
                                      key={tag}
                                      className="inline-flex items-center gap-1 rounded border px-1.5 py-0.5 text-[10px] font-medium"
                                      style={{
                                        borderColor: style.border,
                                        backgroundColor: style.background,
                                        color: style.text,
                                      }}
                                    >
                                      <span
                                        className="h-1.5 w-1.5 rounded-full"
                                        style={{ backgroundColor: style.dot }}
                                      />
                                      {tag}
                                    </span>
                                  );
                                })}
                              </div>
                            )}

                            <div className="space-y-3">
                              <div>
                                <div className="mb-0.5 flex items-center justify-between text-[11px]">
                                  <span className="inline-flex items-center gap-1 text-muted">
                                    <Cpu className="w-3 h-3 text-orange-400" /> CPU
                                  </span>
                                  <span className="font-mono text-orange-300">{cpuPct}%</span>
                                </div>
                                <Sparkline
                                  id={`${vm.id}-cpu`}
                                  values={cpuHistory}
                                  color="#fb923c"
                                  fill="#f97316"
                                />
                              </div>

                              <div>
                                <div className="mb-0.5 flex items-center justify-between text-[11px]">
                                  <span className="inline-flex items-center gap-1 text-muted">
                                    <MemoryStick className="w-3 h-3 text-emerald-400" /> RAM
                                  </span>
                                  <span className="font-mono text-emerald-300">{memPct}%</span>
                                </div>
                                <Sparkline
                                  id={`${vm.id}-mem`}
                                  values={memHistory}
                                  color="#34d399"
                                  fill="#10b981"
                                />
                                <div className="mt-0.5 flex justify-between font-mono text-[10px] text-faint">
                                  <span>{formatBytes(vm.mem)}</span>
                                  <span>{formatBytes(vm.maxmem)}</span>
                                </div>
                              </div>

                              <div>
                                <div className="mb-1 flex items-center justify-between text-[11px]">
                                  <span className="inline-flex items-center gap-1 text-muted">
                                    <HardDrive className="w-3 h-3 text-amber-400" />{' '}
                                    {t('Disque', 'Disk')}
                                  </span>
                                  <span className="font-mono text-amber-300">{diskPct}%</span>
                                </div>
                                <UsageBar percent={diskPct} from="#f97316" to="#fbbf24" />
                                <div className="mt-0.5 flex justify-between font-mono text-[10px] text-faint">
                                  <span>{formatBytes(diskUsed)}</span>
                                  <span>{formatBytes(diskTotal)}</span>
                                </div>
                              </div>

                              <div className="flex min-h-[22px] items-start gap-1.5 text-xs text-muted">
                                <Network className="mt-0.5 w-3 h-3 shrink-0 text-sky-400" />
                                {ips.length > 0 ? (
                                  <div className="flex flex-wrap gap-1">
                                    {ips.map((ip) => (
                                      <span
                                        key={ip}
                                        className="rounded border border-sky-500/20 bg-control/70 px-1.5 py-0.5 font-mono text-[11px] text-sky-200"
                                      >
                                        {ip}
                                      </span>
                                    ))}
                                  </div>
                                ) : (
                                  <span className="text-faint" title={ipInfo?.error}>
                                    {t('IP non reportée', 'IP not reported')}
                                  </span>
                                )}
                              </div>
                            </div>

                            <div className="flex gap-2 pt-2 border-t border-line/80">
                              <button
                                className="p-1.5 rounded bg-control hover:bg-emerald-500/30 text-emerald-500 transition-colors"
                                title={t('Démarrer', 'Start')}
                              >
                                <Play className="w-3.5 h-3.5" />
                              </button>
                              <button
                                className="p-1.5 rounded bg-control hover:bg-red-500/30 text-red-500 transition-colors"
                                title={t('Arrêter', 'Stop')}
                              >
                                <Square className="w-3.5 h-3.5" />
                              </button>
                              <button
                                className="p-1.5 rounded bg-control hover:bg-orange-500/30 text-orange-500 transition-colors"
                                title={t('Snapshot', 'Snapshot')}
                              >
                                <Camera className="w-3.5 h-3.5" />
                              </button>
                            </div>
                          </div>
                        );
                      })}
                  </div>
                )}
              </section>
            )}

            {tab === 'cloudflare' && (
              <section>
                <CloudflarePanel view="publications" isAdmin={Boolean(perms?.cloudflare_write)} />
              </section>
            )}

            {tab === 'tailscale' && (
              <section>
                <TailscalePanel view="info" isAdmin={Boolean(perms?.tailscale_write)} />
              </section>
            )}

            {tab === 'ssh' && (
              <section>
                <div className="flex justify-between items-center mb-4">
                  <h1 className="text-xl font-semibold">
                    {t('Bastion SSH Zero-Trust (Clés Ed25519)', 'Zero-Trust SSH bastion (Ed25519 keys)')}
                  </h1>
                  <div className="flex items-center gap-2">
                    <div className="flex items-center gap-2 rounded-md border border-line bg-panel px-2.5 py-1.5">
                      <KeyRound className="w-3.5 h-3.5 text-faint" />
                      <select
                        value={activeSsh?.id ?? ''}
                        disabled={!canSshConnect}
                        onChange={(e) => {
                          const id = Number(e.target.value);
                          const host = sshHosts.find((h) => h.id === id);
                          if (host) openSshSession(host);
                        }}
                        title={
                          canSshConnect
                            ? t('Sélectionner un système à joindre', 'Select a system to connect to')
                            : t('Connexion SSH réservée aux rôles utilisateur et administrateur', 'SSH connection is restricted to user and administrator roles')
                        }
                        className="min-w-[10rem] bg-transparent text-xs font-medium text-ink focus:outline-none"
                      >
                        <option value="" className="bg-panel text-muted">
                          {t('Sélectionner un système…', 'Select a system…')}
                        </option>
                        {sshHosts.map((h) => (
                          <option key={h.id} value={h.id} className="bg-panel text-ink">
                            {h.name}
                          </option>
                        ))}
                      </select>
                    </div>
                    <button
                      onClick={() => openSettings('ssh')}
                      title={t('Réglages Bastion SSH', 'SSH bastion settings')}
                      className="p-2 rounded-md bg-control hover:bg-orange-600 text-ink-soft hover:text-white transition-colors"
                    >
                      <Settings className="w-4 h-4" />
                    </button>
                  </div>
                </div>
                {sshSessions.length > 0 ? (
                  <div className="space-y-2">
                    <div className="flex flex-wrap items-center gap-1.5">
                      {sshSessions.map((session) => {
                        const isActive = activeSsh?.id === session.id;
                        return (
                          <div
                            key={session.id}
                            className={`inline-flex items-center rounded-lg border text-xs transition-colors ${
                              isActive
                                ? 'border-orange-500 bg-orange-500/10 text-orange-200'
                                : 'border-line bg-control text-ink-soft'
                            }`}
                          >
                            <button
                              type="button"
                              onClick={() => setActiveSsh(session)}
                              title={`${session.username}@${session.host}`}
                              className="px-2.5 py-1.5 font-medium hover:text-orange-300"
                            >
                              {session.name}
                            </button>
                            <button
                              type="button"
                              onClick={() => closeSshSession(session.id)}
                              title={t('Fermer la session', 'Close session')}
                              className="rounded-r-lg border-l border-line/60 px-1.5 py-1.5 text-muted hover:bg-red-500/10 hover:text-red-300"
                            >
                              <X className="h-3.5 w-3.5" />
                            </button>
                          </div>
                        );
                      })}
                    </div>
                    {sshSessions.map((session) => (
                      <div key={session.id} className={activeSsh?.id === session.id ? '' : 'hidden'}>
                        <SshTerminal
                          hostId={session.id}
                          hostLabel={`${session.username}@${session.host}`}
                          active={activeSsh?.id === session.id}
                          onDisconnect={() => closeSshSession(session.id)}
                        />
                      </div>
                    ))}
                  </div>
                ) : (
                  <div className="rounded-xl border border-dashed border-line p-12 text-center text-faint text-sm">
                    {t(
                      'Sélectionnez un hôte Linux enregistré pour ouvrir une session terminal chiffrée sans mot de passe.',
                      'Select a saved Linux host to open an encrypted passwordless terminal session.'
                    )}
                  </div>
                )}
              </section>
            )}

            {tab === 'ai' && (
              <section className="max-w-5xl">
                <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <h1 className="text-xl font-semibold">
                      {t('Agent IA Ops', 'AI Ops agent')}
                    </h1>
                    <p className="mt-1 text-xs text-faint">
                      {t(
                        'Console de gestion et générateur de stacks Compose via un endpoint OpenAI-compatible.',
                        'Management console and Compose stack generator through an OpenAI-compatible endpoint.'
                      )}
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <button
                      onClick={loadAIConfig}
                      title={t('Actualiser les endpoints et modèles', 'Refresh endpoints and models')}
                      className="p-2 rounded-md bg-control hover:bg-control-hover text-ink-soft transition-colors"
                    >
                      <RefreshCw className="w-4 h-4" />
                    </button>
                    {canSettingsWrite && (
                    <button
                      onClick={() => openSettings('ai')}
                      title={t('Réglages Agent IA & Ops', 'AI & Ops agent settings')}
                      className="p-2 rounded-md bg-control hover:bg-orange-600 text-ink-soft hover:text-white transition-colors"
                    >
                      <Settings className="w-4 h-4" />
                    </button>
                    )}
                  </div>
                </div>

                <div className="mb-4 inline-flex rounded-lg border border-line bg-panel/60 p-1">
                  {canAIConsole && (
                  <button
                    onClick={() => setAiView('console')}
                    className={`inline-flex items-center gap-2 rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
                      aiView === 'console' ? 'bg-orange-600 text-white' : 'text-muted hover:text-ink'
                    }`}
                  >
                    <Bot className="h-3.5 w-3.5" /> {t('Console', 'Console')}
                  </button>
                  )}
                  <button
                    onClick={() => setAiView('compose')}
                    className={`inline-flex items-center gap-2 rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
                      aiView === 'compose' ? 'bg-orange-600 text-white' : 'text-muted hover:text-ink'
                    }`}
                  >
                    <FileCode className="h-3.5 w-3.5" /> {t('Générateur Compose', 'Compose generator')}
                  </button>
                </div>

                {canAIConsole && aiView === 'console' ? (
                  <AiConsole
                    endpoints={aiConfig?.endpoints ?? []}
                    endpointID={aiEndpointID}
                    model={aiModel}
                    models={aiModels}
                    workerOnline={Boolean(aiConfig?.worker_online)}
                    onEndpointChange={chooseAiEndpoint}
                    onModelChange={setAiModel}
                    onRefresh={loadAIConfig}
                  />
                ) : (
                  <div className="space-y-4">
                    <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                      <div className="rounded-xl border border-line bg-panel/40 p-3">
                        <div className="text-[10px] uppercase tracking-wide text-faint">{t('Worker IA', 'AI worker')}</div>
                        <div className="mt-1 flex items-center gap-2 text-sm">
                          <span className={`h-2 w-2 rounded-full ${aiConfig?.worker_online ? 'bg-emerald-500' : 'bg-red-500'}`} />
                          {aiConfig?.worker_online ? t('en ligne', 'online') : t('hors ligne', 'offline')}
                        </div>
                      </div>
                      <div className="rounded-xl border border-line bg-panel/40 p-3">
                        <label className="text-[10px] uppercase tracking-wide text-faint">{t('Endpoint', 'Endpoint')}</label>
                        <select
                          value={aiEndpointID}
                          onChange={(e) => chooseAiEndpoint(e.target.value)}
                          className="mt-1 w-full rounded-md border border-line bg-app px-2 py-1.5 text-sm text-ink focus:border-orange-500 focus:outline-none"
                        >
                          {!aiConfig?.endpoints.length && <option value="">{t('Aucun endpoint', 'No endpoint')}</option>}
                          {aiConfig?.endpoints.map((endpoint) => (
                            <option key={endpoint.id} value={endpoint.id}>{endpoint.name}</option>
                          ))}
                        </select>
                      </div>
                      <div className="rounded-xl border border-line bg-panel/40 p-3">
                        <label className="text-[10px] uppercase tracking-wide text-faint">{t('Modèle', 'Model')}</label>
                        <input
                          list="ai-compose-models"
                          value={aiModel}
                          onChange={(e) => setAiModel(e.target.value)}
                          placeholder={t('modèle', 'model')}
                          className="mt-1 w-full rounded-md border border-line bg-app px-2 py-1.5 font-mono text-xs text-ink focus:border-orange-500 focus:outline-none"
                        />
                        <datalist id="ai-compose-models">
                          {aiModels.map((item) => <option key={item} value={item} />)}
                        </datalist>
                      </div>
                    </div>

                    {!aiConfig?.endpoints.length && (
                      <div className="flex flex-wrap items-center gap-3 rounded-lg border border-amber-500/30 bg-amber-950/20 p-3 text-sm text-amber-300">
                        <AlertCircle className="h-4 w-4" />
                        <span>{t('Ajoutez un endpoint IA dans Réglages → Agent IA.', 'Add an AI endpoint in Settings → AI agent.')}</span>
                        <button onClick={() => openSettings('ai')} className="rounded-md bg-amber-500/20 px-2.5 py-1 text-xs font-medium hover:bg-amber-500/30">
                          {t('Configurer', 'Configure')}
                        </button>
                      </div>
                    )}

                    <div className="rounded-xl border border-line bg-panel/40 p-4">
                      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                        <label className="text-xs font-medium text-muted">{t('Décrivez le service à générer', 'Describe the service to generate')}</label>
                        <div className="flex flex-wrap gap-1.5">
                          {[
                            t('Redis avec persistance AOF et healthcheck', 'Redis with AOF persistence and healthcheck'),
                            t('Nextcloud + PostgreSQL + Redis', 'Nextcloud + PostgreSQL + Redis'),
                            t('Reverse proxy Nginx avec labels guard.*', 'Nginx reverse proxy with guard.* labels'),
                          ].map((preset) => (
                            <button
                              key={preset}
                              type="button"
                              onClick={() => setAiPrompt(preset)}
                              className="rounded border border-line px-2 py-0.5 text-[10px] text-muted hover:border-orange-500/50 hover:text-orange-300"
                            >
                              {preset}
                            </button>
                          ))}
                        </div>
                      </div>
                      <textarea
                        rows={4}
                        value={aiPrompt}
                        onChange={(e) => setAiPrompt(e.target.value)}
                        placeholder={t(
                          'Ex: Déploie une instance Redis avec persistance AOF et healthcheck TCP...',
                          'E.g. Deploy a Redis instance with AOF persistence and a TCP healthcheck...'
                        )}
                        className="w-full rounded-lg border border-line bg-app p-3 text-sm focus:border-orange-500 focus:outline-none"
                      />
                      <div className="mt-3 flex flex-wrap items-center gap-3">
                        <button
                          disabled={loading || !aiPrompt.trim() || !aiEndpointID}
                          onClick={generateCompose}
                          className="inline-flex items-center gap-2 rounded-lg bg-orange-600 px-4 py-2 text-sm font-medium transition-colors hover:bg-orange-500 disabled:opacity-50"
                        >
                          {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Bot className="h-4 w-4" />}
                          {loading ? t('Génération en cours...', 'Generating...') : t('Générer le docker-compose.yml', 'Generate docker-compose.yml')}
                        </button>
                        <span className="text-[11px] text-faint">
                          {aiModel ? `${t('modèle', 'model')} : ${aiModel}` : t('aucun modèle sélectionné', 'no model selected')}
                        </span>
                      </div>
                    </div>

                    {aiYaml && (
                      <div className="rounded-xl border border-line bg-panel p-4">
                        <div className="mb-2 flex items-center justify-between gap-2">
                          <span className="text-xs font-medium text-muted">docker-compose.yml</span>
                          <button
                            type="button"
                            onClick={copyAiYaml}
                            className="inline-flex items-center gap-1.5 rounded-md bg-control px-2.5 py-1 text-xs text-ink-soft hover:bg-control-hover"
                          >
                            <Copy className="h-3.5 w-3.5" /> {aiCopied ? t('Copié', 'Copied') : t('Copier', 'Copy')}
                          </button>
                        </div>
                        <pre className="overflow-x-auto text-xs font-mono text-emerald-300">{aiYaml}</pre>
                      </div>
                    )}
                  </div>
                )}
              </section>
            )}
          </>
        )}

        <StackEditor
          base={nodeBase}
          canWrite={canComposeWrite}
          open={stackEditorOpen && !isAll}
          initialName={stackEditing}
          onClose={() => setStackEditorOpen(false)}
          onDeployed={() => {
            reloadCurrent();
            setResourceRefresh((v) => v + 1);
          }}
        />

        {/* New Container Modal (compose without AI) */}
        {createOpen && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4">
            <div className="flex max-h-[90vh] w-full max-w-3xl flex-col bg-panel rounded-xl border border-line shadow-2xl">
              <div className="flex shrink-0 flex-wrap items-center gap-3 p-4 border-b border-line">
                <div className="flex items-center gap-2">
                  <FileCode className="w-4 h-4 text-orange-500" />
                  <h3 className="text-lg font-semibold text-ink">
                    {t('Nouveau conteneur', 'New container')}
                  </h3>
                </div>
                <input
                  autoFocus
                  autoComplete="off"
                  spellCheck={false}
                  value={createName}
                  onChange={(e) => changeCreateName(e.target.value)}
                  placeholder={t('nom-du-conteneur', 'container-name')}
                  className="w-56 rounded-lg border border-line bg-app px-3 py-1.5 font-mono text-sm text-orange-400 placeholder-faint focus:border-orange-500 focus:outline-none"
                />
                <span className="px-2 py-0.5 rounded-full text-[10px] bg-orange-500/15 text-orange-400">
                  compose
                </span>
                <button
                  onClick={() => setCreateOpen(false)}
                  className="ml-auto text-muted hover:text-ink transition-colors"
                >
                  ✕
                </button>
              </div>

              <div className="min-h-0 flex-1 overflow-y-auto p-4">
                {createNameTaken && (
                  <div className="mb-3 flex flex-wrap items-center gap-3 rounded-lg border border-red-500/30 bg-red-950/25 p-3 text-xs text-red-300">
                    <AlertCircle className="w-4 h-4 shrink-0" />
                    <span>
                      {t('Un conteneur nommé', 'A container named')}{' '}
                      <code className="font-mono">{createName.trim()}</code>{' '}
                      {t('existe déjà.', 'already exists.')}
                    </span>
                    <button
                      onClick={() => changeCreateName(suggestName(createName.trim()))}
                      className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-orange-600 hover:bg-orange-500 text-white text-xs font-medium transition-colors"
                    >
                      {t('Utiliser « {name} »', 'Use “{name}”', { name: suggestName(createName.trim()) })}
                    </button>
                  </div>
                )}
                <div className="flex items-center gap-1 mb-3 border-b border-line">
                  <button
                    onClick={() => setCreateTab('compose')}
                    className={`inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 -mb-px transition-colors ${
                      createTab === 'compose'
                        ? 'border-orange-500 text-orange-500'
                        : 'border-transparent text-muted hover:text-ink'
                    }`}
                  >
                    <FileCode className="w-3.5 h-3.5" /> docker-compose.yml
                  </button>
                  {createEnvExists ? (
                    <button
                      onClick={() => setCreateTab('env')}
                      className={`inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 -mb-px transition-colors ${
                        createTab === 'env'
                          ? 'border-orange-500 text-orange-500'
                          : 'border-transparent text-muted hover:text-ink'
                      }`}
                    >
                      <FileText className="w-3.5 h-3.5" /> .env
                    </button>
                  ) : (
                    <button
                      onClick={() => {
                        setCreateEnvExists(true);
                        setCreateTab('env');
                      }}
                      title={t('Créer un fichier .env associé', 'Create an associated .env file')}
                      className="inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 border-transparent -mb-px text-faint hover:text-orange-500 transition-colors"
                    >
                      <Plus className="w-3.5 h-3.5" /> .env
                    </button>
                  )}
                  <EnvGapBadge validation={validation} />
                </div>

                {createTab === 'compose' ? (
                  <CodeEditor
                    value={createYaml}
                    onChange={(v) => {
                      setCreateYaml(v);
                      setCreateTouched(true);
                    }}
                    height="min(38vh, 420px)"
                    errorLines={errorLinesOf(validation)}
                  />
                ) : (
                  <CodeEditor
                    value={createEnv}
                    onChange={setCreateEnv}
                    placeholder={t('CLE=VALEUR', 'KEY=VALUE')}
                    tone="env"
                    height="min(38vh, 420px)"
                  />
                )}


                {(validation?.services.length ?? 0) > 1 && (
                  <div className="mt-3 flex items-start gap-2 rounded-lg border border-orange-500/30 bg-orange-950/20 p-3 text-xs text-orange-200">
                    <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
                    <span>
                      {t(
                        'Ce compose déclare {n} services. La création simple n’accepte qu’un seul conteneur : utilisez le bouton',
                        'This compose declares {n} services. Single-container creation accepts only one: use the',
                        { n: validation?.services.length ?? 0 }
                      )}{' '}
                      <button
                        onClick={() => {
                          setCreateOpen(false);
                          setStackEditing(null);
                          setStackEditorOpen(true);
                        }}
                        className="font-medium underline hover:text-orange-100"
                      >
                        Stacks
                      </button>{' '}
                      {t('pour les déployer ensemble.', 'button to deploy them together.')}
                    </span>
                  </div>
                )}

                {/* Compose validation feedback */}
                <ComposeValidationPanel
                  validation={validation}
                  validating={validating}
                  envText={createEnv}
                  onEnvChange={setCreateEnv}
                  onEnvUsed={() => setCreateEnvExists(true)}
                />

                {createResult && (
                  <div
                    className={`mt-3 rounded-lg border p-3 text-xs ${
                      createResult.status === 'created'
                        ? 'border-emerald-500/30 bg-emerald-950/20 text-emerald-300'
                        : 'border-red-500/30 bg-red-950/25 text-red-300'
                    }`}
                  >
                    <p className="font-medium mb-1">
                      {createResult.status === 'created'
                        ? t(
                            `Conteneur « ${createResult.container_name} » créé et démarré.`,
                            `Container “${createResult.container_name}” created and started.`
                          )
                        : t('Création échouée — conteneur supprimé.', 'Creation failed — container removed.')}
                    </p>
                    {createResult.message && (
                      <p className="opacity-80">{createResult.message}</p>
                    )}
                    {createResult.ai_diagnosis && (
                      <p className="mt-2 opacity-90">
                        <span className="font-medium">{t('Diagnostic IA :', 'AI diagnosis:')}</span>{' '}
                        {createResult.ai_diagnosis}
                      </p>
                    )}
                    {createResult.logs && (
                      <pre className="mt-2 max-h-32 overflow-auto rounded bg-app p-2 font-mono text-[10px] text-ink-soft whitespace-pre-wrap">
                        {createResult.logs}
                      </pre>
                    )}
                  </div>
                )}
              </div>

              <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-line p-4">
                <p className="text-xs text-faint">
                  {createTab === 'env'
                    ? t(
                        'Fichier .env associé (substitution ${VAR} dans le compose).',
                        'Associated .env file (${VAR} substitution in the compose).'
                      )
                    : t(
                        'Le nom saisi ci-dessus devient le nom du conteneur.',
                        'The name entered above becomes the container name.'
                      )}
                </p>
                <div className="flex items-center gap-3">
                  {createMsg && <span className="text-xs text-red-300">{createMsg}</span>}
                  <button
                    onClick={createContainer}
                    disabled={
                      creating ||
                      !createName.trim() ||
                      validating ||
                      (validation !== null && !validation.valid) ||
                      (validation?.services.length ?? 0) > 1 ||
                      createNameTaken
                    }
                    title={
                      validation && !validation.valid
                        ? t(
                            'Corrigez les erreurs de validation avant de créer le conteneur',
                            'Fix validation errors before creating the container'
                          )
                        : t('Créer et démarrer le conteneur', 'Create and start the container')
                    }
                    className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-orange-600 hover:bg-orange-500 text-sm font-medium disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
                  >
                    {creating || validating ? (
                      <Loader2 className="w-4 h-4 animate-spin" />
                    ) : (
                      <Rocket className="w-4 h-4" />
                    )}
                    {creating ? t('Création...', 'Creating...') : t('Créer le conteneur', 'Create container')}
                  </button>
                </div>
              </div>
            </div>
          </div>
        )}

        {/* Logs Modal */}
        {logsModalOpen && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm">
            <div className="w-full max-w-4xl bg-panel rounded-xl border border-line shadow-2xl">
              <div className="flex items-center justify-between p-4 border-b border-line">
                <h3 className="text-lg font-semibold text-ink">
                  {t('Logs du conteneur', 'Container logs')}
                </h3>
                <button
                  onClick={() => setLogsModalOpen(false)}
                  className="text-muted hover:text-ink transition-colors"
                >
                  ✕
                </button>
              </div>
              <div className="p-4 max-h-[60vh] overflow-y-auto">
                {loading ? (
                  <div className="flex items-center justify-center py-8">
                    <RefreshCw className="w-6 h-6 animate-spin text-orange-500" />
                    <span className="ml-2 text-muted">
                      {t('Chargement des logs...', 'Loading logs...')}
                    </span>
                  </div>
                ) : (
                  <pre className="font-mono text-xs text-emerald-300 whitespace-pre-wrap bg-app p-4 rounded-lg overflow-x-auto max-h-[400px]">
                    {containerLogs || t('Aucun log disponible', 'No log available')}
                  </pre>
                )}
              </div>
            </div>
          </div>
        )}

        {/* Container exec terminal */}
        {execTarget && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4">
            <div className="flex max-h-[92vh] w-full max-w-5xl flex-col bg-panel rounded-xl border border-line shadow-2xl">
              <div className="flex shrink-0 items-center justify-between p-4 border-b border-line">
                <h3 className="flex items-center gap-2 text-lg font-semibold text-ink">
                  <TermIcon className="w-4 h-4 text-orange-500" />
                  {t('Terminal conteneur', 'Container terminal')} —{' '}
                  <span className="font-mono text-orange-400">{execTarget.name}</span>
                </h3>
                <button
                  onClick={() => setExecTarget(null)}
                  className="text-muted hover:text-ink transition-colors"
                >
                  ✕
                </button>
              </div>
              <div className="min-h-0 p-4">
                <ContainerTerminal
                  node={execTarget.node}
                  containerId={execTarget.id}
                  containerName={execTarget.name}
                  height="calc(90vh - 150px)"
                />
              </div>
            </div>
          </div>
        )}

        {/* Compose Viewer / Editor Modal */}
        {composeOpen && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4">
            <div className="flex max-h-[90vh] w-full max-w-3xl flex-col bg-panel rounded-xl border border-line shadow-2xl">
              <div className="flex shrink-0 items-center justify-between p-4 border-b border-line">
                <div className="flex items-center gap-2">
                  <FileCode className="w-4 h-4 text-orange-500" />
                  <h3 className="text-lg font-semibold text-ink">
                    Compose — <span className="font-mono text-orange-500">{composeService}</span>
                  </h3>
                  <span
                    className={`px-2 py-0.5 rounded-full text-[10px] ${
                      composeSource === 'stored'
                        ? 'bg-emerald-500/15 text-emerald-500'
                        : 'bg-control text-muted'
                    }`}
                  >
                    {composeSource === 'stored' ? t('enregistré', 'stored') : t('généré', 'generated')}
                  </span>
                </div>
                <button
                  onClick={() => setComposeOpen(false)}
                  className="text-muted hover:text-ink transition-colors"
                >
                  ✕
                </button>
              </div>
              <div className="min-h-0 flex-1 overflow-y-auto p-4">
                {composeLoading ? (
                  <div className="flex items-center justify-center py-8">
                    <RefreshCw className="w-6 h-6 animate-spin text-orange-500" />
                    <span className="ml-2 text-muted">
                      {t('Chargement du compose...', 'Loading compose...')}
                    </span>
                  </div>
                ) : (
                  <>
                    <div className="flex items-center gap-1 mb-3 border-b border-line">
                      <button
                        onClick={() => setComposeTab('compose')}
                        className={`inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 -mb-px transition-colors ${
                          composeTab === 'compose'
                            ? 'border-orange-500 text-orange-500'
                            : 'border-transparent text-muted hover:text-ink'
                        }`}
                      >
                        <FileCode className="w-3.5 h-3.5" /> docker-compose.yml
                      </button>
                      {composeEnvExists ? (
                        <button
                          onClick={() => setComposeTab('env')}
                          className={`inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 -mb-px transition-colors ${
                            composeTab === 'env'
                              ? 'border-orange-500 text-orange-500'
                              : 'border-transparent text-muted hover:text-ink'
                          }`}
                        >
                          <FileText className="w-3.5 h-3.5" /> .env
                        </button>
                      ) : (
                        <button
                          onClick={() => {
                            setComposeEnvExists(true);
                            setComposeTab('env');
                          }}
                          title={t('Créer un fichier .env associé', 'Create an associated .env file')}
                          className="inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 border-transparent -mb-px text-faint hover:text-orange-500 transition-colors"
                        >
                          <Plus className="w-3.5 h-3.5" /> .env
                        </button>
                      )}
                      <EnvGapBadge validation={composeValidation} />
                      {(composeValidation?.services.length ?? 0) > 1 && (
                        <div className="ml-auto flex items-center gap-2 mb-1">
                          <span className="text-[11px] text-faint">{t('Service', 'Service')}</span>
                          <select
                            value={applyService}
                            onChange={(e) => setApplyService(e.target.value)}
                            className="rounded-md border border-line bg-app px-2 py-1 font-mono text-xs text-orange-300 focus:border-orange-500 focus:outline-none"
                          >
                            <option value="">{t('— sélectionner —', '— select —')}</option>
                            {composeValidation?.services.map((svc) => (
                              <option key={svc} value={svc}>
                                {svc}
                              </option>
                            ))}
                          </select>
                        </div>
                      )}
                    </div>

                    {composeTab === 'compose' ? (
                      <CodeEditor
                        value={composeYaml}
                        onChange={setComposeYaml}
                        height="min(38vh, 420px)"
                        errorLines={errorLinesOf(composeValidation)}
                      />
                    ) : (
                      <CodeEditor
                        value={composeEnv}
                        onChange={setComposeEnv}
                        placeholder={t('CLE=VALEUR', 'KEY=VALUE')}
                        tone="env"
                        height="min(38vh, 420px)"
                      />
                    )}

                    <ComposeValidationPanel
                      validation={composeValidation}
                      validating={composeValidating}
                      envText={composeEnv}
                      onEnvChange={setComposeEnv}
                      onEnvUsed={() => setComposeEnvExists(true)}
                    />


                    {composeApplyResult && (
                      <div
                        className={`mt-3 rounded-lg border p-3 text-xs ${
                          composeApplyResult.status === 'applied'
                            ? 'border-emerald-500/30 bg-emerald-950/20 text-emerald-300'
                            : 'border-red-500/30 bg-red-950/25 text-red-300'
                        }`}
                      >
                        <p className="font-medium mb-1">
                          {composeApplyResult.status === 'applied'
                            ? t('Conteneur recréé et démarré.', 'Container recreated and started.')
                            : t(
                                'Échec — conteneur précédent restauré (rollback).',
                                'Failure — previous container restored (rollback).'
                              )}
                        </p>
                        {composeApplyResult.message && <p className="opacity-80">{composeApplyResult.message}</p>}
                        {composeApplyResult.ai_diagnosis && (
                          <p className="mt-2 opacity-90">
                            <span className="font-medium">{t('Diagnostic IA :', 'AI diagnosis:')}</span>{' '}
                            {composeApplyResult.ai_diagnosis}
                          </p>
                        )}
                        {composeApplyResult.logs && (
                          <pre className="mt-2 max-h-32 overflow-auto rounded bg-app p-2 font-mono text-[10px] text-ink-soft whitespace-pre-wrap">
                            {composeApplyResult.logs}
                          </pre>
                        )}
                      </div>
                    )}
                  </>
                )}
              </div>

              <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-line p-4">
                <p className="text-xs text-faint">
                  {composeTab === 'env'
                    ? t(
                        'Fichier .env associé au service. Enregistrez pour le conserver.',
                        'Service .env file. Save to keep it.'
                      )
                    : composeSource === 'generated'
                    ? t(
                        'Aperçu généré depuis le conteneur. Enregistrez pour conserver vos modifications.',
                        'Preview generated from the container. Save to keep your changes.'
                      )
                    : t('Définition enregistrée pour ce service.', 'Saved definition for this service.')}
                </p>
                <div className="flex items-center gap-3">
                  {composeMsg && <span className="text-xs text-ink-soft">{composeMsg}</span>}
                  {canComposeWrite && (<>
                  <button
                    onClick={saveCompose}
                    disabled={composeSaving || composeApplying}
                    className="inline-flex items-center gap-2 px-3 py-2 rounded-lg bg-control hover:bg-control-hover text-sm font-medium disabled:opacity-50 transition-colors"
                  >
                    <Save className="w-4 h-4" />
                    {composeSaving ? t('Enregistrement...', 'Saving...') : t('Enregistrer', 'Save')}
                  </button>
                  <button
                    onClick={applyCompose}
                    disabled={
                      composeSaving ||
                      composeApplying ||
                      composeValidating ||
                      (composeValidation !== null && !composeValidation.valid) ||
                      ((composeValidation?.services.length ?? 0) > 1 && !applyService)
                    }
                    title={
                      composeValidation && !composeValidation.valid
                        ? t(
                            'Corrigez les erreurs de validation avant d’appliquer',
                            'Fix validation errors before applying'
                          )
                        : t(
                            'Enregistrer puis recréer le conteneur (rollback automatique)',
                            'Save then recreate the container (automatic rollback)'
                          )
                    }
                    className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-orange-600 hover:bg-orange-500 text-sm font-medium disabled:opacity-50 transition-colors"
                  >
                    <Rocket className={`w-4 h-4 ${composeApplying ? 'animate-pulse' : ''}`} />
                    {composeApplying
                      ? t('Application...', 'Applying...')
                      : t('Enregistrer et Appliquer', 'Save and apply')}
                  </button>
                  </>)}
                </div>
              </div>
            </div>
          </div>
        )}
        {layoutOpen && (
          <div
            className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm"
            onClick={() => setLayoutOpen(false)}
          >
            <div
              className="w-full max-w-lg rounded-xl border border-line bg-panel p-5 shadow-2xl"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="mb-4 flex items-start justify-between gap-3">
                <div>
                  <h3 className="flex items-center gap-2 text-lg font-semibold">
                    <LayoutGrid className="h-4 w-4 text-orange-500" />
                    {t('Disposition du menu', 'Menu layout')}
                  </h3>
                  <p className="mt-1 text-xs text-faint">
                    {t(
                      "Choisissez l'ordre des onglets et la vue affichée à l'ouverture.",
                      'Choose the tab order and the view shown on startup.'
                    )}
                  </p>
                </div>
                <button
                  onClick={() => setLayoutOpen(false)}
                  className="text-muted transition-colors hover:text-ink"
                  aria-label={t('Fermer', 'Close')}
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              <div className="space-y-2">
                {layoutDraft.map((id, index) => {
                  const item = NAV_ITEMS.find((entry) => entry.id === id);
                  if (!item) return null;
                  const Icon = item.icon;
                  return (
                    <div
                      key={id}
                      className="flex items-center gap-3 rounded-lg border border-line bg-app/60 px-3 py-2"
                    >
                      <Icon className="h-4 w-4 text-orange-500" />
                      <span className="flex-1 text-sm">{t(item.fr, item.en)}</span>
                      <button
                        onClick={() => moveLayoutItem(index, -1)}
                        disabled={index === 0}
                        className="rounded bg-control p-1.5 text-muted transition-colors hover:text-ink disabled:opacity-30"
                        title={t('Monter', 'Move up')}
                      >
                        <ArrowUp className="h-3.5 w-3.5" />
                      </button>
                      <button
                        onClick={() => moveLayoutItem(index, 1)}
                        disabled={index === layoutDraft.length - 1}
                        className="rounded bg-control p-1.5 text-muted transition-colors hover:text-ink disabled:opacity-30"
                        title={t('Descendre', 'Move down')}
                      >
                        <ArrowDown className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  );
                })}
              </div>

              <div className="mt-5">
                <label className="mb-1 block text-xs font-medium text-muted">
                  {t("Vue par défaut à l'ouverture", 'Default view on startup')}
                </label>
                <select
                  value={layoutDefault}
                  onChange={(e) => setLayoutDefault(e.target.value as Tab)}
                  className="w-full rounded-lg border border-line bg-app px-3 py-2 text-sm text-ink focus:border-orange-500 focus:outline-none"
                >
                  {layoutDraft.map((id) => {
                    const item = NAV_ITEMS.find((entry) => entry.id === id);
                    if (!item) return null;
                    return (
                      <option key={id} value={id}>
                        {t(item.fr, item.en)}
                      </option>
                    );
                  })}
                </select>
              </div>

              <div className="mt-5 flex flex-wrap items-center justify-between gap-3">
                <button
                  onClick={() => {
                    setLayoutDraft(DEFAULT_NAV_ORDER);
                    setLayoutDefault(DEFAULT_TAB);
                  }}
                  className="inline-flex items-center gap-2 rounded-md bg-control px-3 py-1.5 text-sm transition-colors hover:bg-control-hover"
                >
                  <RefreshCw className="h-4 w-4" /> {t('Réinitialiser', 'Reset')}
                </button>
                <div className="flex items-center gap-2">
                  <button
                    onClick={() => setLayoutOpen(false)}
                    className="rounded-md bg-control px-3 py-1.5 text-sm transition-colors hover:bg-control-hover"
                  >
                    {t('Annuler', 'Cancel')}
                  </button>
                  <button
                    onClick={saveLayout}
                    className="inline-flex items-center gap-2 rounded-md bg-orange-600 px-4 py-1.5 text-sm font-medium text-white transition-colors hover:bg-orange-500"
                  >
                    <Save className="h-4 w-4" /> {t('Enregistrer', 'Save')}
                  </button>
                </div>
              </div>
            </div>
          </div>
        )}

      </main>
    </div>
  );
}
