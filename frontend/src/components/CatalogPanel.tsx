import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { FormEvent, PointerEvent as ReactPointerEvent } from 'react';
import { AlertCircle, Boxes, ExternalLink, Magnet, Maximize2, Network, RefreshCw, Search, Trash2, X, ZoomIn, ZoomOut } from 'lucide-react';
import { useI18n } from '../i18n';

interface CatalogService {
  id: string;
  node: string;
  name: string;
  service?: string;
  stack?: string;
  group?: string;
  image: string;
  state: string;
  role?: string;
  status?: string;
  runtime?: string;
  networks?: string[];
  ports?: string[];
  urls?: string[];
  critical: boolean;
  stateful: boolean;
  managed: boolean;
  availability?: 'available' | 'degraded' | 'down' | 'unknown';
  availability_cause?: string;
  availability_blocked_by?: string[];
}

interface CatalogDependency {
  id?: number;
  source: string;
  target: string;
  origin: string;
  confidence: string;
  note?: string;
  bidirectional?: boolean;
  optional?: boolean;
}

interface CatalogResponse {
  generated_at: string;
  services: CatalogService[];
  dependencies: CatalogDependency[];
  warnings?: string[];
}

const inputCls =
  'rounded-lg border border-line bg-app px-3 py-2 text-sm text-ink placeholder-faint focus:border-orange-500 focus:outline-none';
const ghostBtn =
  'inline-flex items-center gap-2 px-3 py-2 rounded-lg bg-control hover:bg-control-hover text-sm transition-colors disabled:opacity-50';

const GRID = 20;
const CATALOG_REFRESH_MS = 10_000;

const ORIGIN_LABELS: Record<string, { fr: string; en: string }> = {
  manual: { fr: 'Manuel', en: 'Manual' },
  label: { fr: 'Label', en: 'Label' },
  compose: { fr: 'Compose', en: 'Compose' },
  env: { fr: 'Environnement', en: 'Environment' },
  ingress: { fr: 'Proxy NPM', en: 'NPM proxy' },
  'ingress-path': { fr: 'Chaîne d’exposition', en: 'Ingress path' },
};

const ORIGIN_STYLES: Record<string, string> = {
  manual: 'bg-orange-500/10 text-orange-300',
  label: 'bg-emerald-500/10 text-emerald-300',
  compose: 'bg-sky-500/10 text-sky-300',
  env: 'bg-violet-500/10 text-violet-300',
  ingress: 'bg-cyan-500/10 text-cyan-300',
  'ingress-path': 'bg-cyan-500/10 text-cyan-300',
};

const AVAILABILITY_COLORS: Record<string, string> = {
  available: '#22c55e',
  degraded: '#f59e0b',
  down: '#ef4444',
  unknown: '#a8a29e',
};

const AVAILABILITY_LABELS: Record<string, { fr: string; en: string }> = {
  available: { fr: 'Disponible', en: 'Available' },
  degraded: { fr: 'Dégradé', en: 'Degraded' },
  down: { fr: 'Indisponible', en: 'Unavailable' },
  unknown: { fr: 'Inconnu', en: 'Unknown' },
};

function shortName(id: string) {
  const idx = id.indexOf('/');
  return idx >= 0 ? id.slice(idx + 1) : id;
}

function nodeOf(id: string) {
  const idx = id.indexOf('/');
  return idx >= 0 ? id.slice(0, idx) : '';
}

type Translate = (fr: string, en: string, vars?: Record<string, string | number>) => string;

function availabilityInfo(service: CatalogService, t: Translate) {
  const status = service.availability ?? 'unknown';
  const color = AVAILABILITY_COLORS[status] ?? AVAILABILITY_COLORS.unknown;
  const labels = AVAILABILITY_LABELS[status] ?? AVAILABILITY_LABELS.unknown;
  const blocked = (service.availability_blocked_by ?? []).map(shortName).join(', ');
  let detail: string;
  switch (status) {
    case 'degraded':
      if (service.availability_cause === 'starting') {
        detail = t('Démarrage en cours', 'Starting up');
      } else if (service.availability_cause === 'optional') {
        detail = blocked
          ? t('Dépendance non bloquante indisponible : {blocked}', 'Non-blocking dependency unavailable: {blocked}', { blocked })
          : t('Dépendance non bloquante indisponible', 'Non-blocking dependency unavailable');
      } else if (blocked) {
        detail = t(
          'Non joignable de l’extérieur : {blocked} indisponible',
          'Not reachable from outside: {blocked} unavailable',
          { blocked }
        );
      } else {
        detail = t('Service dégradé', 'Degraded service');
      }
      break;
    case 'down':
      if (service.availability_cause === 'dependency') {
        detail = blocked
          ? t('Dépendance indisponible : {blocked}', 'Unavailable dependency: {blocked}', { blocked })
          : t('Dépendance indisponible', 'Unavailable dependency');
      } else if (service.availability_cause === 'unhealthy') {
        detail = t('Conteneur unhealthy', 'Unhealthy container');
      } else if (service.availability_cause === 'stopped') {
        detail = t('Conteneur arrêté', 'Container stopped');
      } else {
        detail = t('Conteneur non démarré', 'Container not running');
      }
      break;
    case 'available':
      detail = t('Service et dépendances opérationnels', 'Service and dependencies operational');
      break;
    default:
      detail = t('État non communiqué', 'State not reported');
  }
  const label = t(labels.fr, labels.en);
  return { color, label, detail, title: `${label} — ${detail}` };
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

function reachable(start: string, edges: Map<string, string[]>): string[] {
  const seen = new Set<string>();
  const queue = [...(edges.get(start) ?? [])];
  while (queue.length > 0) {
    const current = queue.shift() as string;
    if (seen.has(current) || current === start) continue;
    seen.add(current);
    for (const next of edges.get(current) ?? []) queue.push(next);
  }
  return Array.from(seen);
}

// edgePath connects the two sides of the cards that face each other, whatever
// their position after a manual drag. Cards side by side use left/right
// (flipped when the target is on the left); cards stacked in the same column use
// top/bottom. The curve leaves each card perpendicular to its border.
function edgePath(
  from: { x: number; y: number },
  to: { x: number; y: number },
  width: number,
  height: number
) {
  const fromCx = from.x + width / 2;
  const fromCy = from.y + height / 2;
  const toCx = to.x + width / 2;
  const toCy = to.y + height / 2;
  const horizontalOverlap = Math.min(from.x + width, to.x + width) - Math.max(from.x, to.x);

  if (horizontalOverlap <= 0) {
    const dir = toCx >= fromCx ? 1 : -1;
    const x1 = dir > 0 ? from.x + width : from.x;
    const y1 = fromCy;
    const x2 = dir > 0 ? to.x : to.x + width;
    const y2 = toCy;
    const bend = Math.min(Math.abs(x2 - x1) / 2, 140);
    return `M ${x1} ${y1} C ${x1 + dir * bend} ${y1}, ${x2 - dir * bend} ${y2}, ${x2} ${y2}`;
  }

  const dir = toCy >= fromCy ? 1 : -1;
  const x1 = fromCx;
  const y1 = dir > 0 ? from.y + height : from.y;
  const x2 = toCx;
  const y2 = dir > 0 ? to.y : to.y + height;
  const bend = Math.min(Math.abs(y2 - y1) / 2, 120);
  return `M ${x1} ${y1} C ${x1} ${y1 + dir * bend}, ${x2} ${y2 - dir * bend}, ${x2} ${y2}`;
}

function topologicalOrder(ids: string[], dependencies: CatalogDependency[]) {
  const dependenciesOf = new Map<string, Set<string>>();
  for (const id of ids) dependenciesOf.set(id, new Set());
  for (const dependency of dependencies) {
    if (dependency.source === dependency.target) continue;
    if (!dependenciesOf.has(dependency.source) || !dependenciesOf.has(dependency.target)) continue;
    dependenciesOf.get(dependency.source)?.add(dependency.target);
    // A reciprocal edge is still a restart deadlock: both services stay in the
    // cycle instead of pretending one starts before the other.
    if (dependency.bidirectional) dependenciesOf.get(dependency.target)?.add(dependency.source);
  }
  const order: string[] = [];
  const done = new Set<string>();
  let progressed = true;
  while (progressed) {
    progressed = false;
    for (const id of ids) {
      if (done.has(id)) continue;
      const pending = Array.from(dependenciesOf.get(id) ?? []).filter((target) => !done.has(target));
      if (pending.length === 0) {
        done.add(id);
        order.push(id);
        progressed = true;
      }
    }
  }
  const cycles = ids.filter((id) => !done.has(id));
  return { order, cycles };
}

function GraphView({
  services,
  dependencies,
  selectedIds,
  onSelect,
  onSelectMany,
}: {
  services: CatalogService[];
  dependencies: CatalogDependency[];
  selectedIds: string[];
  onSelect: (id: string, additive: boolean) => void;
  onSelectMany: (ids: string[], additive: boolean) => void;
}) {
  const { t } = useI18n();
  const [full, setFull] = useState(false);
  const [zoom, setZoom] = useState(1);
  const [pan, setPan] = useState({ x: 24, y: 24 });
  const [panning, setPanning] = useState(false);
  const [snap, setSnap] = useState<boolean>(() => {
    try {
      return localStorage.getItem('hg.catalog.snap') !== 'false';
    } catch {
      return true;
    }
  });
  const [lassoRect, setLassoRect] = useState<{ x1: number; y1: number; x2: number; y2: number } | null>(null);
  const lassoDragRef = useRef<{ pointerId: number; startX: number; startY: number; additive: boolean } | null>(null);
  const viewRef = useRef({ zoom: 1, pan: { x: 24, y: 24 } });
  const panDragRef = useRef<{
    pointerId: number;
    startClientX: number;
    startClientY: number;
    originX: number;
    originY: number;
  } | null>(null);
  const [overrides, setOverrides] = useState<Record<string, { x: number; y: number }>>(() => {
    try {
      const raw = localStorage.getItem('hg.catalog.positions');
      if (!raw) return {};
      const parsed = JSON.parse(raw) as Record<string, { x?: unknown; y?: unknown }>;
      const out: Record<string, { x: number; y: number }> = {};
      for (const [id, value] of Object.entries(parsed)) {
        if (value && typeof value.x === 'number' && typeof value.y === 'number' && Number.isFinite(value.x) && Number.isFinite(value.y)) {
          out[id] = { x: value.x, y: value.y };
        }
      }
      return out;
    } catch {
      return {};
    }
  });
  const [draggingId, setDraggingId] = useState<string | null>(null);
  const overridesRef = useRef(overrides);
  const dragRef = useRef<{
    id: string;
    pointerId: number;
    startX: number;
    startY: number;
    origins: { id: string; x: number; y: number }[];
    moved: boolean;
  } | null>(null);
  const svgRef = useRef<SVGSVGElement | null>(null);

  useEffect(() => {
    overridesRef.current = overrides;
  }, [overrides]);

  useEffect(() => {
    try {
      localStorage.setItem('hg.catalog.snap', String(snap));
    } catch {
      /* storage unavailable */
    }
  }, [snap]);

  useEffect(() => {
    viewRef.current = { zoom, pan };
  }, [zoom, pan]);

  const selectionSet = useMemo(() => new Set(selectedIds), [selectedIds]);

  const visible = useMemo(() => {
    if (full || selectedIds.length === 0) return services;
    const keep = new Set<string>(selectedIds);
    for (const dependency of dependencies) {
      if (keep.has(dependency.source) || keep.has(dependency.target)) {
        keep.add(dependency.source);
        keep.add(dependency.target);
      }
    }
    return services.filter((service) => keep.has(service.id));
  }, [services, dependencies, selectedIds, full]);

  const visibleIds = useMemo(() => new Set(visible.map((service) => service.id)), [visible]);
  const edges = useMemo(
    () => dependencies.filter((dependency) => visibleIds.has(dependency.source) && visibleIds.has(dependency.target)),
    [dependencies, visibleIds]
  );

  const layout = useMemo(() => {
    const byId = new Map(visible.map((service) => [service.id, service]));
    const outgoing = new Map<string, string[]>();
    for (const service of visible) outgoing.set(service.id, []);
    for (const edge of edges) outgoing.get(edge.source)?.push(edge.target);

    const levels = new Map<string, number>();
    const visiting = new Set<string>();
    const compute = (id: string): number => {
      if (levels.has(id)) return levels.get(id) as number;
      if (visiting.has(id)) return 0;
      visiting.add(id);
      const targets = outgoing.get(id) ?? [];
      const level = targets.length === 0 ? 0 : Math.max(...targets.map((target) => compute(target))) + 1;
      visiting.delete(id);
      levels.set(id, level);
      return level;
    };
    for (const service of visible) compute(service.id);

    const columns = new Map<number, string[]>();
    for (const service of visible) {
      const level = levels.get(service.id) ?? 0;
      if (!columns.has(level)) columns.set(level, []);
      columns.get(level)?.push(service.id);
    }
    for (const column of columns.values()) column.sort();

    const width = 190;
    const height = 52;
    const gapX = 70;
    const gapY = 48;
    const positions = new Map<string, { x: number; y: number }>();
    let maxRows = 1;
    for (const [level, ids] of columns) {
      maxRows = Math.max(maxRows, ids.length);
      ids.forEach((id, index) => {
        positions.set(id, {
          x: GRID + level * (width + gapX),
          y: GRID + index * (height + gapY),
        });
      });
    }
    const svgWidth = 2 * GRID + (Math.max(...Array.from(columns.keys()), 0) + 1) * (width + gapX);
    const svgHeight = 2 * GRID + maxRows * (height + gapY);
    return { positions, byId, svgWidth, svgHeight, width, height };
  }, [visible, edges]);

  const positions = useMemo(() => {
    const merged = new Map(layout.positions);
    for (const [id, position] of Object.entries(overrides)) {
      if (merged.has(id)) merged.set(id, position);
    }
    return merged;
  }, [layout.positions, overrides]);

  const canvas = useMemo(() => {
    let width = layout.svgWidth;
    let height = layout.svgHeight;
    for (const position of positions.values()) {
      width = Math.max(width, position.x + layout.width + 40);
      height = Math.max(height, position.y + layout.height + 40);
    }
    return { width, height };
  }, [positions, layout]);

  const clampZoom = (value: number) => Math.min(3, Math.max(0.2, value));

  const toGraphPoint = (event: ReactPointerEvent) => {
    const svg = svgRef.current;
    const current = viewRef.current;
    if (!svg) return { x: 0, y: 0 };
    const rect = svg.getBoundingClientRect();
    return {
      x: (event.clientX - rect.left - current.pan.x) / current.zoom,
      y: (event.clientY - rect.top - current.pan.y) / current.zoom,
    };
  };

  const fitView = useCallback(() => {
    const svg = svgRef.current;
    if (!svg) return;
    const rect = svg.getBoundingClientRect();
    if (rect.width < 10 || rect.height < 10) return;
    const padding = 40;
    const nextZoom = clampZoom(
      Math.min((rect.width - padding * 2) / canvas.width, (rect.height - padding * 2) / canvas.height, 1.4)
    );
    const nextPan = {
      x: (rect.width - canvas.width * nextZoom) / 2,
      y: (rect.height - canvas.height * nextZoom) / 2,
    };
    viewRef.current = { zoom: nextZoom, pan: nextPan };
    setZoom(nextZoom);
    setPan(nextPan);
  }, [canvas.width, canvas.height]);

  const zoomBy = (factor: number) => {
    const svg = svgRef.current;
    if (!svg) return;
    const rect = svg.getBoundingClientRect();
    const current = viewRef.current;
    const nextZoom = clampZoom(current.zoom * factor);
    const cx = rect.width / 2;
    const cy = rect.height / 2;
    const gx = (cx - current.pan.x) / current.zoom;
    const gy = (cy - current.pan.y) / current.zoom;
    const nextPan = { x: cx - gx * nextZoom, y: cy - gy * nextZoom };
    viewRef.current = { zoom: nextZoom, pan: nextPan };
    setZoom(nextZoom);
    setPan(nextPan);
  };

  useEffect(() => {
    const svg = svgRef.current;
    if (!svg) return;
    const onWheel = (event: WheelEvent) => {
      event.preventDefault();
      const rect = svg.getBoundingClientRect();
      const current = viewRef.current;
      const factor = event.deltaY < 0 ? 1.12 : 1 / 1.12;
      const nextZoom = clampZoom(current.zoom * factor);
      if (nextZoom === current.zoom) return;
      const cursorX = event.clientX - rect.left;
      const cursorY = event.clientY - rect.top;
      const gx = (cursorX - current.pan.x) / current.zoom;
      const gy = (cursorY - current.pan.y) / current.zoom;
      const nextPan = { x: cursorX - gx * nextZoom, y: cursorY - gy * nextZoom };
      viewRef.current = { zoom: nextZoom, pan: nextPan };
      setZoom(nextZoom);
      setPan(nextPan);
    };
    svg.addEventListener('wheel', onWheel, { passive: false });
    return () => svg.removeEventListener('wheel', onWheel);
  }, [visible.length]);

  useEffect(() => {
    const frame = window.requestAnimationFrame(() => fitView());
    return () => window.cancelAnimationFrame(frame);
    // Fit only when the visible graph shape changes, not while dragging cards.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [visible.length, full, selectedIds.join('|')]);

  const startDrag = (event: ReactPointerEvent<SVGGElement>, id: string) => {
    if (event.button !== 0) return;
    const svg = svgRef.current;
    if (!svg) return;
    const dragIds = selectionSet.has(id) ? Array.from(selectionSet) : [id];
    const origins = dragIds
      .map((dragId) => {
        const position = positions.get(dragId);
        return position ? { id: dragId, x: position.x, y: position.y } : null;
      })
      .filter((origin): origin is { id: string; x: number; y: number } => Boolean(origin));
    if (origins.length === 0) return;
    event.preventDefault();
    svg.setPointerCapture(event.pointerId);
    const point = toGraphPoint(event);
    dragRef.current = {
      id,
      pointerId: event.pointerId,
      startX: point.x,
      startY: point.y,
      origins,
      moved: false,
    };
    setDraggingId(id);
  };

  const startPan = (event: ReactPointerEvent<SVGElement>) => {
    if (event.button !== 0 && event.button !== 1) return;
    const svg = svgRef.current;
    if (!svg) return;
    event.preventDefault();
    svg.setPointerCapture(event.pointerId);
    panDragRef.current = {
      pointerId: event.pointerId,
      startClientX: event.clientX,
      startClientY: event.clientY,
      originX: pan.x,
      originY: pan.y,
    };
    setPanning(true);
  };

  const startLasso = (event: ReactPointerEvent<SVGElement>) => {
    if (event.button !== 0) return;
    const svg = svgRef.current;
    if (!svg) return;
    event.preventDefault();
    svg.setPointerCapture(event.pointerId);
    const point = toGraphPoint(event);
    lassoDragRef.current = {
      pointerId: event.pointerId,
      startX: point.x,
      startY: point.y,
      additive: event.ctrlKey || event.metaKey || event.shiftKey,
    };
    setLassoRect({ x1: point.x, y1: point.y, x2: point.x, y2: point.y });
  };

  const moveDrag = (event: ReactPointerEvent<SVGSVGElement>) => {
    const lassoDrag = lassoDragRef.current;
    if (lassoDrag && event.pointerId === lassoDrag.pointerId) {
      const point = toGraphPoint(event);
      setLassoRect({ x1: lassoDrag.startX, y1: lassoDrag.startY, x2: point.x, y2: point.y });
      return;
    }
    const panDrag = panDragRef.current;
    if (panDrag && event.pointerId === panDrag.pointerId) {
      setPan({
        x: panDrag.originX + (event.clientX - panDrag.startClientX),
        y: panDrag.originY + (event.clientY - panDrag.startClientY),
      });
      return;
    }
    const drag = dragRef.current;
    if (!drag || event.pointerId !== drag.pointerId) return;
    const point = toGraphPoint(event);
    const dx = point.x - drag.startX;
    const dy = point.y - drag.startY;
    if (Math.abs(dx) + Math.abs(dy) > 2) drag.moved = true;
    const snapCoordinate = (value: number) => Math.max(0, Math.round(value / GRID) * GRID);
    setOverrides((current) => {
      const next = { ...current };
      for (const origin of drag.origins) {
        next[origin.id] = snap
          ? { x: snapCoordinate(origin.x + dx), y: snapCoordinate(origin.y + dy) }
          : { x: Math.max(8, origin.x + dx), y: Math.max(8, origin.y + dy) };
      }
      overridesRef.current = next;
      return next;
    });
  };

  const endDrag = (event: ReactPointerEvent<SVGSVGElement>) => {
    const lassoDrag = lassoDragRef.current;
    if (lassoDrag && event.pointerId === lassoDrag.pointerId) {
      lassoDragRef.current = null;
      setLassoRect(null);
      try {
        svgRef.current?.releasePointerCapture(event.pointerId);
      } catch {
        /* pointer already released */
      }
      const point = toGraphPoint(event);
      const minX = Math.min(lassoDrag.startX, point.x);
      const maxX = Math.max(lassoDrag.startX, point.x);
      const minY = Math.min(lassoDrag.startY, point.y);
      const maxY = Math.max(lassoDrag.startY, point.y);
      const hits = visible
        .filter((service) => {
          const position = positions.get(service.id);
          if (!position) return false;
          return (
            position.x < maxX &&
            position.x + layout.width > minX &&
            position.y < maxY &&
            position.y + layout.height > minY
          );
        })
        .map((service) => service.id);
      onSelectMany(hits, lassoDrag.additive);
      return;
    }
    const panDrag = panDragRef.current;
    if (panDrag && event.pointerId === panDrag.pointerId) {
      panDragRef.current = null;
      setPanning(false);
      try {
        svgRef.current?.releasePointerCapture(event.pointerId);
      } catch {
        /* pointer already released */
      }
      return;
    }
    const drag = dragRef.current;
    if (!drag) return;
    dragRef.current = null;
    setDraggingId(null);
    try {
      svgRef.current?.releasePointerCapture(event.pointerId);
    } catch {
      /* pointer already released */
    }
    if (!drag.moved) {
      onSelect(drag.id, event.ctrlKey || event.metaKey || event.shiftKey);
      return;
    }
    try {
      localStorage.setItem('hg.catalog.positions', JSON.stringify(overridesRef.current));
    } catch {
      /* storage unavailable */
    }
  };

  const resetLayout = () => {
    setOverrides({});
    overridesRef.current = {};
    try {
      localStorage.removeItem('hg.catalog.positions');
    } catch {
      /* storage unavailable */
    }
    window.requestAnimationFrame(() => fitView());
  };

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold flex items-center gap-2">
          <Network className="w-4 h-4 text-orange-500" />
          {t('Graphe des dépendances', 'Dependency graph')}
        </h2>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setSnap((value) => !value)}
            aria-pressed={snap}
            title={t('Aimant : aligner les cartouches sur la grille', 'Magnet: snap cards to the grid')}
            className={`inline-flex items-center gap-2 rounded-lg border px-2.5 py-1.5 text-xs transition-colors ${
              snap
                ? 'border-orange-500 bg-orange-500/10 text-orange-300'
                : 'border-line bg-control text-muted hover:text-orange-300'
            }`}
          >
            <Magnet className="w-4 h-4" />
            {t('Aimant', 'Snap')}
          </button>
          <div className="flex items-center rounded-lg border border-line bg-control">
            <button type="button" className="p-1.5 text-muted hover:text-orange-400" onClick={() => zoomBy(1 / 1.2)} title={t('Zoom arrière', 'Zoom out')}>
              <ZoomOut className="w-4 h-4" />
            </button>
            <span className="px-1 text-[11px] text-faint w-10 text-center">{Math.round(zoom * 100)}%</span>
            <button type="button" className="p-1.5 text-muted hover:text-orange-400" onClick={() => zoomBy(1.2)} title={t('Zoom avant', 'Zoom in')}>
              <ZoomIn className="w-4 h-4" />
            </button>
            <button type="button" className="p-1.5 text-muted hover:text-orange-400 border-l border-line" onClick={fitView} title={t('Ajuster la vue', 'Fit view')}>
              <Maximize2 className="w-4 h-4" />
            </button>
          </div>
          {Object.keys(overrides).length > 0 && (
            <button type="button" className={ghostBtn} onClick={resetLayout}>
              {t('Réinitialiser la disposition', 'Reset layout')}
            </button>
          )}
          <button type="button" className={ghostBtn} onClick={() => setFull((value) => !value)}>
            {full || selectedIds.length === 0 ? t('Voisinage', 'Neighborhood') : t('Vue complète', 'Full view')}
          </button>
        </div>
      </div>
      <p className="text-[11px] text-faint">
        {t(
          'La flèche va du service vers ce dont il dépend et se raccorde au côté le plus proche de l’autre cartouche. Les réseaux Docker ne sont pas des dépendances. Le proxy et cloudflared sont détectés automatiquement. Molette pour zoomer, glisser le fond pour sélectionner au lasso (Ctrl/Cmd/Maj pour ajouter), clic milieu pour déplacer la vue, glisser un cartouche pour le placer ; l’aimant aligne les cartouches sur la grille et la disposition est mémorisée. Un lien en pointillé fin est une dépendance non bloquante (label guard.depends_on avec un « ? »).',
          'The arrow goes from a service to what it depends on and connects to the side of the other card that is closest. Docker networks are not dependencies. The proxy and cloudflared are detected automatically. Wheel to zoom, drag the background to lasso-select (Ctrl/Cmd/Shift to add), middle-click to pan, drag a card to place it; the magnet snaps cards to the grid and the layout is remembered. A finely dashed link is a non-blocking dependency (guard.depends_on label with a “?”).'
        )}
      </p>
      <div className="flex flex-wrap items-center gap-3 text-[10px] text-faint">
        {(['available', 'degraded', 'down', 'unknown'] as const).map((status) => (
          <span key={status} className="inline-flex items-center gap-1.5">
            <span
              className="inline-block h-2 w-2 rounded-full"
              style={{ backgroundColor: AVAILABILITY_COLORS[status] }}
            />
            {t(AVAILABILITY_LABELS[status].fr, AVAILABILITY_LABELS[status].en)}
          </span>
        ))}
      </div>
      <div className="rounded-xl border border-line bg-panel/20 overflow-hidden h-[560px]">
        {visible.length === 0 ? (
          <div className="p-8 text-center text-faint">{t('Aucun service à afficher.', 'No service to display.')}</div>
        ) : (
          <svg
            ref={svgRef}
            width="100%"
            height="100%"
            className="select-none touch-none"
            onPointerMove={moveDrag}
            onPointerUp={endDrag}
            onPointerCancel={endDrag}
            onPointerDown={(event) => {
              if (event.button === 1) {
                event.preventDefault();
                startPan(event);
              }
            }}
            onMouseDown={(event) => {
              if (event.button === 1) event.preventDefault();
            }}
            onAuxClick={(event) => event.preventDefault()}
          >
            <defs>
              <marker id="catalog-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
                <path d="M 0 0 L 10 5 L 0 10 z" fill="#78716c" />
              </marker>
              <pattern id="catalog-grid-minor" width={GRID} height={GRID} patternUnits="userSpaceOnUse">
                <path d={`M ${GRID} 0 L 0 0 0 ${GRID}`} fill="none" stroke="#292524" strokeWidth={0.6} />
              </pattern>
              <pattern id="catalog-grid-major" width={GRID * 5} height={GRID * 5} patternUnits="userSpaceOnUse">
                <rect width={GRID * 5} height={GRID * 5} fill="url(#catalog-grid-minor)" />
                <path d={`M ${GRID * 5} 0 L 0 0 0 ${GRID * 5}`} fill="none" stroke="#3f3f46" strokeWidth={0.8} />
              </pattern>
            </defs>
            <rect
              x={0}
              y={0}
              width="100%"
              height="100%"
              fill="transparent"
              onPointerDown={(event) => {
                if (event.button !== 0) return;
                startLasso(event);
              }}
              className={panning ? 'cursor-grabbing' : 'cursor-crosshair'}
            />
            <g transform={`translate(${pan.x}, ${pan.y}) scale(${zoom})`}>
            <rect
              x={0}
              y={0}
              width={canvas.width}
              height={canvas.height}
              fill="url(#catalog-grid-major)"
              pointerEvents="none"
            />
            {edges.map((edge) => {
              const from = positions.get(edge.source);
              const to = positions.get(edge.target);
              if (!from || !to) return null;
              return (
                <path
                  key={`${edge.source}-${edge.target}-${edge.origin}`}
                  d={edgePath(from, to, layout.width, layout.height)}
                  fill="none"
                  stroke={edge.origin === 'manual' ? '#f97316' : '#78716c'}
                  strokeWidth={edge.origin === 'manual' ? 1.8 : 1.2}
                  strokeDasharray={edge.optional ? '2 3' : edge.origin === 'env' ? '4 3' : undefined}
                  strokeOpacity={edge.optional ? 0.8 : undefined}
                  markerStart={edge.bidirectional ? 'url(#catalog-arrow)' : undefined}
                  markerEnd="url(#catalog-arrow)"
                >
                  <title>{`${shortName(edge.source)} ${edge.bidirectional ? '↔' : '→'} ${shortName(edge.target)} (${edge.origin}${edge.optional ? t(', non bloquante', ', non-blocking') : ''})`}</title>
                </path>
              );
            })}
            {lassoRect && (
              <rect
                x={Math.min(lassoRect.x1, lassoRect.x2)}
                y={Math.min(lassoRect.y1, lassoRect.y2)}
                width={Math.abs(lassoRect.x2 - lassoRect.x1)}
                height={Math.abs(lassoRect.y2 - lassoRect.y1)}
                fill="#f9731622"
                stroke="#f97316"
                strokeWidth={1.2}
                strokeDasharray="6 3"
                pointerEvents="none"
              />
            )}
            {visible.map((service) => {
              const position = positions.get(service.id);
              if (!position) return null;
              const isSelected = selectionSet.has(service.id);
              const availability = availabilityInfo(service, t);
              return (
                <g
                  key={service.id}
                  transform={`translate(${position.x}, ${position.y})`}
                  onPointerDown={(event) => startDrag(event, service.id)}
                  className={draggingId === service.id ? 'cursor-grabbing' : 'cursor-grab'}
                >
                  <title>{`${service.name} — ${availability.title}`}</title>
                  <rect
                    width={layout.width}
                    height={layout.height}
                    rx={9}
                    fill={isSelected ? '#f9731622' : '#1c1917'}
                    stroke={isSelected ? '#f97316' : service.critical ? '#ef4444' : '#3f3f46'}
                    strokeWidth={isSelected ? 2 : 1}
                  />
                  <text x={10} y={21} fill="#e7e5e4" fontSize={12} fontWeight={600}>
                    {service.name.length > 24 ? `${service.name.slice(0, 23)}…` : service.name}
                  </text>
                  <text x={10} y={38} fill="#a8a29e" fontSize={10}>
                    {service.node}
                    {service.stack ? ` · ${service.stack}` : ''}
                  </text>
                  <circle cx={layout.width - 12} cy={12} r={4} fill={availability.color} />
                </g>
              );
            })}
            </g>
          </svg>
        )}
      </div>
    </div>
  );
}

export function CatalogPanel({ canManage = false }: { canManage?: boolean }) {
  const { t } = useI18n();
  const [data, setData] = useState<CatalogResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [node, setNode] = useState('');
  const [showStopped, setShowStopped] = useState(false);
  const [selected, setSelected] = useState<string | null>(null);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const loadingRef = useRef(false);

  const selectService = (id: string, additive: boolean) => {
    if (!additive) {
      setSelectedIds([id]);
      setSelected(id);
      return;
    }
    setSelectedIds((current) => {
      const exists = current.includes(id);
      const next = exists ? current.filter((value) => value !== id) : [...current, id];
      setSelected(next.includes(id) ? id : next[next.length - 1] ?? null);
      return next;
    });
  };

  const selectMany = (ids: string[], additive: boolean) => {
    if (!additive) {
      setSelectedIds(ids);
      setSelected(ids[0] ?? null);
      return;
    }
    if (ids.length === 0) return;
    setSelectedIds((current) => {
      const next = Array.from(new Set([...current, ...ids]));
      setSelected(next[next.length - 1] ?? null);
      return next;
    });
  };

  const load = async () => {
    if (loadingRef.current) return;
    loadingRef.current = true;
    setLoading(true);
    setError('');
    try {
      const res = await fetch('/api/catalog', { cache: 'no-store' });
      if (!res.ok) throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
      setData((await res.json()) as CatalogResponse);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      loadingRef.current = false;
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
    const refresh = () => {
      if (document.visibilityState === 'visible') void load();
    };
    const id = window.setInterval(refresh, CATALOG_REFRESH_MS);
    document.addEventListener('visibilitychange', refresh);
    window.addEventListener('focus', refresh);
    return () => {
      window.clearInterval(id);
      document.removeEventListener('visibilitychange', refresh);
      window.removeEventListener('focus', refresh);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const services = data?.services ?? [];
  const dependencies = data?.dependencies ?? [];

  const nodes = useMemo(() => Array.from(new Set(services.map((service) => service.node))).sort(), [services]);

  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return services.filter((service) => {
      if (node && service.node !== node) return false;
      if (!needle) return true;
      return [service.name, service.service, service.image, service.stack, service.group, ...(service.urls ?? [])]
        .filter(Boolean)
        .some((value) => String(value).toLowerCase().includes(needle));
    });
  }, [services, node, query]);

  const filteredIds = useMemo(() => new Set(filtered.map((service) => service.id)), [filtered]);
  const visibleDependencies = useMemo(
    () => dependencies.filter((dependency) => filteredIds.has(dependency.source) && filteredIds.has(dependency.target)),
    [dependencies, filteredIds]
  );

  // Exited/dead/created containers are noise in the dependency graph: they are
  // historical rollbacks or one-shot jobs and rarely carry useful edges. The
  // table still lists them; the graph hides them unless the operator opts in.
  const graphServices = useMemo(
    () =>
      showStopped
        ? filtered
        : filtered.filter(
            (service) =>
              service.state !== 'exited' && service.state !== 'dead' && service.state !== 'created'
          ),
    [filtered, showStopped]
  );
  const graphIds = useMemo(() => new Set(graphServices.map((service) => service.id)), [graphServices]);
  const graphDependencies = useMemo(
    () => dependencies.filter((dependency) => graphIds.has(dependency.source) && graphIds.has(dependency.target)),
    [dependencies, graphIds]
  );

  const reverseEdges = useMemo(() => {
    const map = new Map<string, string[]>();
    for (const dependency of dependencies) {
      if (!map.has(dependency.target)) map.set(dependency.target, []);
      map.get(dependency.target)?.push(dependency.source);
      if (dependency.bidirectional) {
        if (!map.has(dependency.source)) map.set(dependency.source, []);
        map.get(dependency.source)?.push(dependency.target);
      }
    }
    return map;
  }, [dependencies]);

  const forwardEdges = useMemo(() => {
    const map = new Map<string, string[]>();
    for (const dependency of dependencies) {
      if (!map.has(dependency.source)) map.set(dependency.source, []);
      map.get(dependency.source)?.push(dependency.target);
      if (dependency.bidirectional) {
        if (!map.has(dependency.target)) map.set(dependency.target, []);
        map.get(dependency.target)?.push(dependency.source);
      }
    }
    return map;
  }, [dependencies]);

  const order = useMemo(() => topologicalOrder(services.map((service) => service.id), dependencies), [services, dependencies]);
  const orderIndex = useMemo(() => new Map(order.order.map((id, index) => [id, index])), [order.order]);

  const selectedServices = services.filter((service) => selectedIds.includes(service.id));
  const current = selected ? services.find((service) => service.id === selected) : undefined;
  const currentAvailability = current ? availabilityInfo(current, t) : null;
  const currentDependencies = current
    ? dependencies.filter(
        (dependency) =>
          dependency.source === current.id || (dependency.bidirectional && dependency.target === current.id)
      )
    : [];
  const impacted = current ? reachable(current.id, reverseEdges) : [];
  const transitiveDependencies = current ? reachable(current.id, forwardEdges) : [];

  const addDependency = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!current) return;
    const form = event.currentTarget;
    const target = (form.elements.namedItem('target') as HTMLSelectElement).value;
    const note = (form.elements.namedItem('note') as HTMLInputElement).value;
    if (!target) return;
    setBusy(true);
    try {
      const res = await fetch('/api/catalog/dependencies', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ source: current.id, target, note }),
      });
      if (!res.ok) throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
      form.reset();
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const removeDependency = async (id?: number) => {
    if (!id || !confirm(t('Supprimer cette dépendance manuelle ?', 'Delete this manual dependency?'))) return;
    setBusy(true);
    try {
      const res = await fetch(`/api/catalog/dependencies/${id}`, { method: 'DELETE' });
      if (!res.ok) throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const counts = useMemo(
    () => ({
      total: services.length,
      running: services.filter((service) => service.state === 'running').length,
      nodes: new Set(services.map((service) => service.node)).size,
      stacks: new Set(services.map((service) => service.stack).filter(Boolean)).size,
      dependencies: dependencies.length,
    }),
    [services, dependencies]
  );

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
              "Services de tous les nœuds et dépendances dirigées : labels guard.depends_on, Compose, variables d’environnement, upstreams NPM et corrections manuelles. Les réseaux partagés ne sont plus traités comme des dépendances.",
              'Services across nodes and directed dependencies: guard.depends_on labels, Compose, environment variables, NPM upstreams and manual overrides. Shared networks are no longer treated as dependencies.'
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
          { label: t('Dépendances', 'Dependencies'), value: counts.dependencies },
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
          <button type="button" className="ml-auto" onClick={() => setError('')}>
            <X className="w-4 h-4" />
          </button>
        </div>
      )}

      <GraphView services={graphServices} dependencies={graphDependencies} selectedIds={selectedIds} onSelect={selectService} onSelectMany={selectMany} />

      <div className="grid lg:grid-cols-3 gap-5">
        <div className="lg:col-span-2 space-y-4">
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
            <label className="flex items-center gap-2 pb-2 text-xs text-muted">
              <input
                type="checkbox"
                className="h-4 w-4 accent-orange-500"
                checked={showStopped}
                onChange={(event) => setShowStopped(event.target.checked)}
              />
              {t('Afficher les conteneurs arrêtés', 'Show stopped containers')}
            </label>
            <label className="flex flex-col gap-1 flex-1 min-w-[220px]">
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
                    <th className="text-left px-4 py-3">{t('Stack', 'Stack')}</th>
                    <th className="text-left px-4 py-3">{t('État', 'State')}</th>
                    <th className="text-left px-4 py-3">{t('Dépend de', 'Depends on')}</th>
                    <th className="text-left px-4 py-3">{t('Impact', 'Impact')}</th>
                    <th className="text-left px-4 py-3">URL</th>
                  </tr>
                </thead>
                <tbody>
                  {filtered.map((service) => {
                    const direct = dependencies.filter(
                      (dependency) =>
                        dependency.source === service.id || (dependency.bidirectional && dependency.target === service.id)
                    ).length;
                    const impact = reachable(service.id, reverseEdges).length;
                    const availability = availabilityInfo(service, t);
                    return (
                      <tr
                        key={service.id}
                        onClick={(event) =>
                          selectService(
                            service.id,
                            event.ctrlKey || event.metaKey || event.shiftKey
                          )
                        }
                        className={`border-t border-line/60 cursor-pointer ${
                          selectedIds.includes(service.id) ? 'bg-orange-500/10' : 'hover:bg-control/30'
                        }`}
                      >
                        <td className="px-4 py-2.5">
                          <div className="flex items-center gap-2 font-medium">
                            <span
                              className="h-2 w-2 shrink-0 rounded-full"
                              style={{ backgroundColor: availability.color }}
                              title={availability.title}
                            />
                            {service.name}
                            {service.critical && (
                              <span className="px-1.5 py-0.5 rounded bg-red-500/10 text-red-300 text-[10px]">
                                {t('critique', 'critical')}
                              </span>
                            )}
                            {service.role === 'proxy' && (
                              <span className="px-1.5 py-0.5 rounded bg-cyan-500/10 text-cyan-300 text-[10px]">
                                {t('proxy', 'proxy')}
                              </span>
                            )}
                            {service.role === 'tunnel' && (
                              <span className="px-1.5 py-0.5 rounded bg-cyan-500/10 text-cyan-300 text-[10px]">
                                {t('tunnel', 'tunnel')}
                              </span>
                            )}
                          </div>
                          <div className="text-[11px] text-faint">{service.image}</div>
                        </td>
                        <td className="px-4 py-2.5 whitespace-nowrap">{service.node}</td>
                        <td className="px-4 py-2.5 text-muted">{service.stack || '—'}</td>
                        <td className="px-4 py-2.5">
                          <span className={`inline-flex px-2 py-0.5 rounded-md text-[11px] ${stateStyle(service.state)}`}>
                            {service.state}
                          </span>
                        </td>
                        <td className="px-4 py-2.5 text-muted">{direct}</td>
                        <td className="px-4 py-2.5">
                          <span className={impact > 0 ? 'text-amber-300 font-medium' : 'text-faint'}>{impact}</span>
                        </td>
                        <td className="px-4 py-2.5">
                          {(service.urls ?? []).slice(0, 1).map((url) => (
                            <a
                              key={url}
                              href={url}
                              target="_blank"
                              rel="noreferrer"
                              onClick={(event) => event.stopPropagation()}
                              className="inline-flex items-center gap-1 text-orange-400 hover:underline"
                            >
                              {url.replace(/^https?:\/\//, '')}
                              <ExternalLink className="w-3 h-3" />
                            </a>
                          ))}
                          {(!service.urls || service.urls.length === 0) && '—'}
                        </td>
                      </tr>
                    );
                  })}
                  {!loading && filtered.length === 0 && (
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

          <div className="rounded-xl border border-line overflow-hidden bg-panel/20">
            <div className="px-4 py-3 border-b border-line flex items-center justify-between">
              <h2 className="text-sm font-semibold">{t('Dépendances', 'Dependencies')}</h2>
              <span className="text-[11px] text-faint">{visibleDependencies.length}</span>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="bg-control/60 text-xs uppercase tracking-wide text-faint">
                  <tr>
                    <th className="text-left px-4 py-3">{t('Source', 'Source')}</th>
                    <th className="text-left px-4 py-3">{t('Cible', 'Target')}</th>
                    <th className="text-left px-4 py-3">{t('Origine', 'Origin')}</th>
                    <th className="text-left px-4 py-3">{t('Confiance', 'Confidence')}</th>
                    <th className="text-left px-4 py-3">{t('Note', 'Note')}</th>
                    <th className="px-4 py-3" />
                  </tr>
                </thead>
                <tbody>
                  {visibleDependencies.map((dependency) => (
                    <tr key={`${dependency.source}-${dependency.target}-${dependency.origin}`} className="border-t border-line/60">
                      <td className="px-4 py-2.5">{shortName(dependency.source)}</td>
                      <td className="px-4 py-2.5 text-muted">
                        <span className="inline-flex items-center gap-1">
                          {shortName(dependency.target)}
                          {dependency.bidirectional && (
                            <span className="text-cyan-300" title={t('Dépendance réciproque', 'Reciprocal dependency')}>
                              ↔
                            </span>
                          )}
                        </span>
                      </td>
                      <td className="px-4 py-2.5">
                        <span className="inline-flex flex-wrap items-center gap-1">
                          <span className={`px-2 py-0.5 rounded-md text-[11px] ${ORIGIN_STYLES[dependency.origin] ?? 'bg-control'}`}>
                            {(ORIGIN_LABELS[dependency.origin] && t(ORIGIN_LABELS[dependency.origin].fr, ORIGIN_LABELS[dependency.origin].en)) || dependency.origin}
                          </span>
                          {dependency.optional && (
                            <span
                              className="px-1.5 py-0.5 rounded-md bg-control text-[10px] text-faint"
                              title={t(
                                'Une panne de cette dépendance dégrade le service sans le rendre indisponible',
                                'A failure of this dependency degrades the service without making it unavailable'
                              )}
                            >
                              {t('non bloquante', 'non-blocking')}
                            </span>
                          )}
                        </span>
                      </td>
                      <td className="px-4 py-2.5">
                        <span className={dependency.confidence === 'high' ? 'text-emerald-300' : 'text-amber-300'}>
                          {dependency.confidence}
                        </span>
                      </td>
                      <td className="px-4 py-2.5 text-faint">{dependency.note || '—'}</td>
                      <td className="px-4 py-2.5 text-right">
                        {canManage && dependency.origin === 'manual' && dependency.id && (
                          <button
                            type="button"
                            onClick={() => void removeDependency(dependency.id)}
                            className="p-1.5 rounded bg-red-500/10 text-red-400 hover:bg-red-500/20"
                            title={t('Supprimer', 'Delete')}
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                  {!loading && visibleDependencies.length === 0 && (
                    <tr>
                      <td colSpan={6} className="px-4 py-8 text-center text-faint">
                        {t('Aucune dépendance inférée ou déclarée.', 'No inferred or declared dependency.')}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <aside className="space-y-4">
          <div className="rounded-xl border border-line bg-panel/40 p-4">
            <h2 className="text-sm font-semibold mb-2">{t('Détail du service', 'Service detail')}</h2>
            {!current ? (
              <p className="text-xs text-faint">
                {t('Sélectionne un service dans le tableau ou le graphe.', 'Select a service in the table or the graph.')}
              </p>
            ) : (
              <div className="space-y-3 text-sm">
                {selectedIds.length > 1 && (
                  <div className="rounded-lg border border-line bg-app p-2">
                    <div className="text-[11px] text-muted mb-1">
                      {t(`${selectedIds.length} services sélectionnés`, `${selectedIds.length} services selected`)}
                    </div>
                    <div className="flex flex-wrap gap-1">
                      {selectedServices.map((service) => (
                        <button
                          key={service.id}
                          type="button"
                          onClick={() => selectService(service.id, false)}
                          className="px-1.5 py-0.5 rounded bg-control text-[10px] text-ink-soft hover:text-orange-300"
                        >
                          {service.name}
                        </button>
                      ))}
                    </div>
                  </div>
                )}
                <div>
                  <div className="font-semibold">{current.name}</div>
                  <div className="text-[11px] text-faint">
                    {current.node}
                    {current.stack ? ` · ${current.stack}` : ''}
                    {current.service ? ` · ${current.service}` : ''}
                  </div>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <span className={`px-2 py-0.5 rounded-md text-[11px] ${stateStyle(current.state)}`}>{current.state}</span>
                  {current.critical && <span className="px-2 py-0.5 rounded-md bg-red-500/10 text-red-300 text-[11px]">{t('critique', 'critical')}</span>}
                  {current.stateful && <span className="px-2 py-0.5 rounded-md bg-amber-500/10 text-amber-300 text-[11px]">{t('avec état', 'stateful')}</span>}
                  {(current.role === 'proxy' || current.role === 'tunnel') && (
                    <span className="px-2 py-0.5 rounded-md bg-cyan-500/10 text-cyan-300 text-[11px]">
                      {current.role === 'proxy' ? t('proxy d’entrée', 'ingress proxy') : t('tunnel', 'tunnel')}
                    </span>
                  )}
                  {orderIndex.has(current.id) ? (
                    <span className="px-2 py-0.5 rounded-md bg-sky-500/10 text-sky-300 text-[11px]">
                      {t('redémarrage', 'restart')} #{(orderIndex.get(current.id) ?? 0) + 1}/{services.length}
                    </span>
                  ) : (
                    <span className="px-2 py-0.5 rounded-md bg-red-500/10 text-red-300 text-[11px]">
                      {t('cycle de dépendances', 'dependency cycle')}
                    </span>
                  )}
                </div>

                {currentAvailability && (
                  <div className="rounded-lg border border-line bg-app p-2">
                    <div className="flex items-center gap-2 text-xs">
                      <span
                        className="h-2.5 w-2.5 rounded-full"
                        style={{ backgroundColor: currentAvailability.color }}
                      />
                      <span className="font-medium" style={{ color: currentAvailability.color }}>
                        {currentAvailability.label}
                      </span>
                    </div>
                    <div className="mt-1 text-[11px] text-faint">{currentAvailability.detail}</div>
                  </div>
                )}

                <div>
                  <div className="text-xs font-medium text-muted mb-1">
                    {t('Dépend de', 'Depends on')} ({currentDependencies.length})
                  </div>
                  <ul className="space-y-1">
                    {currentDependencies.map((dependency) => {
                      const other = dependency.source === current.id ? dependency.target : dependency.source;
                      return (
                        <li key={other} className="flex items-center justify-between gap-2">
                          <span className="truncate">
                            {shortName(other)}
                            {dependency.bidirectional && <span className="ml-1 text-cyan-300">↔</span>}
                          </span>
                          <span className="flex shrink-0 items-center gap-1">
                            {dependency.optional && (
                              <span
                                className="text-[10px] text-faint"
                                title={t('Dépendance non bloquante', 'Non-blocking dependency')}
                              >
                                ~
                              </span>
                            )}
                            <span className={`px-1.5 py-0.5 rounded text-[10px] ${ORIGIN_STYLES[dependency.origin] ?? 'bg-control'}`}>
                              {dependency.origin}
                            </span>
                          </span>
                        </li>
                      );
                    })}
                    {currentDependencies.length === 0 && <li className="text-faint text-xs">{t('Aucune directe', 'None direct')}</li>}
                  </ul>
                  {transitiveDependencies.length > currentDependencies.length && (
                    <div className="text-[11px] text-faint mt-1">
                      {t(
                        `${transitiveDependencies.length} dépendances transitives`,
                        `${transitiveDependencies.length} transitive dependencies`
                      )}
                    </div>
                  )}
                </div>

                <div>
                  <div className="text-xs font-medium text-muted mb-1">
                    {t('Impacté si panne', 'Impacted if down')} ({impacted.length})
                  </div>
                  <ul className="space-y-1 max-h-40 overflow-auto">
                    {impacted.map((id) => (
                      <li key={id} className="truncate text-amber-200">
                        {shortName(id)}
                        <span className="text-[10px] text-faint"> · {nodeOf(id)}</span>
                      </li>
                    ))}
                    {impacted.length === 0 && <li className="text-faint text-xs">{t('Aucun service dépendant', 'No dependent service')}</li>}
                  </ul>
                </div>

                {canManage && (
                  <form onSubmit={addDependency} className="border-t border-line pt-3 space-y-2">
                    <div className="text-xs font-medium text-muted">{t('Ajouter une dépendance manuelle', 'Add a manual dependency')}</div>
                    <select name="target" className={`${inputCls} w-full`} defaultValue="">
                      <option value="">{t('Cible…', 'Target…')}</option>
                      {services
                        .filter((service) => service.id !== current.id)
                        .map((service) => (
                          <option key={service.id} value={service.id}>
                            {service.name} · {service.node}
                          </option>
                        ))}
                    </select>
                    <input name="note" className={`${inputCls} w-full`} placeholder={t('Note (optionnel)', 'Note (optional)')} maxLength={512} />
                    <button type="submit" className={ghostBtn} disabled={busy}>
                      {t('Ajouter', 'Add')}
                    </button>
                  </form>
                )}
              </div>
            )}
          </div>
        </aside>
      </div>
    </div>
  );
}
