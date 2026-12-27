import { useCallback, useEffect, useState } from 'react';
import {
  Layers,
  Plus,
  RefreshCw,
  Rocket,
  Trash2,
  FileCode,
  FileText,
  Loader2,
  PlayCircle,
  Save,
  AlertCircle,
} from 'lucide-react';
import { CodeEditor } from './CodeEditor';
import { useI18n } from '../i18n';
import { isJobAccepted, waitForJob, withAsync } from '../jobs';
import {
  ComposeValidationPanel,
  EnvGapBadge,
  addEnvKeys,
  type ValidationResult,
} from './ComposeValidation';

const cardCls = 'rounded-xl border border-line bg-panel/40 p-5';
const ghostBtn =
  'inline-flex items-center gap-2 px-3 py-1.5 rounded-md bg-control hover:bg-control-hover text-sm transition-colors';
const dangerBtn =
  'inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-red-500/10 text-red-400 hover:bg-red-500/20 text-xs font-medium transition-colors disabled:opacity-40 disabled:cursor-not-allowed';

const STACK_TEMPLATE = `services:
  web:
    image: docker.io/library/nginx:alpine
    restart: unless-stopped
    ports:
      - "8080:80"
  cache:
    image: docker.io/library/redis:7-alpine
    restart: unless-stopped
`;

interface StackService {
  service: string;
  container_name: string;
  state: string;
}

interface StackItem {
  name: string;
  services: StackService[];
  total: number;
  running: number;
}

interface DeployServiceResult {
  service: string;
  container_name: string;
  status: string;
  message?: string;
  logs?: string;
}

interface DeployResult {
  stack?: string;
  services?: DeployServiceResult[];
}

/* ------------------------------------------------------------------ */
/* Stack list                                                          */
/* ------------------------------------------------------------------ */

export function StacksPanel({
  refreshKey,
  onEdit,
  base,
  search = '',
  onUpdate,
  updating,
  canWrite = true,
}: {
  refreshKey: number;
  onEdit: (name: string) => void;
  base: string;
  search?: string;
  onUpdate?: (name: string) => Promise<{ ok: boolean; message: string }>;
  updating?: string | null;
  canWrite?: boolean;
}) {
  const [stacks, setStacks] = useState<StackItem[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const { t } = useI18n();

  const load = useCallback(async () => {
    try {
      const res = await fetch(`${base}/stacks`, { cache: 'no-store' });
      if (res.ok) setStacks((await res.json()) ?? []);
      else setError(await res.text());
    } catch (err) {
      setError(String(err));
    }
  }, []);

  useEffect(() => {
    load();
  }, [load, refreshKey]);

  const down = async (name: string) => {
    if (
      !confirm(
        t(
          `Arrêter et supprimer tous les conteneurs de la stack « ${name} » ?`,
          `Stop and remove all containers of the stack “${name}”?`
        )
      )
    )
      return;
    setBusy(name);
    setError(null);
    setNotice(null);
    try {
      const url = withAsync(`${base}/stacks/${encodeURIComponent(name)}`);
      let res = await fetch(url, { method: 'DELETE' });
      // Critical services in the stack are protected server-side: 409 lists
      // them, and we only retry with the confirmation header after an explicit
      // second confirmation.
      if (res.status === 409) {
        const data = await res.json().catch(() => null);
        const critical: string[] = Array.isArray(data?.critical) ? data.critical : [];
        const ok =
          critical.length > 0 &&
          confirm(
            t(
              `⚠ SERVICE(S) CRITIQUE(S)\n\nLa stack « ${name} » contient : ${critical.join(', ')}.\n` +
                `Leur interruption peut impacter toute l'infrastructure.\n\n` +
                `Confirmer la suppression de la stack ?`,
              `⚠ CRITICAL SERVICE(S)\n\nThe stack “${name}” contains: ${critical.join(', ')}.\n` +
                `Interrupting them may affect the whole infrastructure.\n\n` +
                `Confirm stack removal?`
            )
          );
        if (!ok) {
          setError(
            t(
              `Suppression annulée : service(s) critique(s) protégé(s) — ${
                critical.join(', ') || 'confirmation requise'
              }.`,
              `Removal cancelled: protected critical service(s) — ${
                critical.join(', ') || 'confirmation required'
              }.`
            )
          );
          return;
        }
        res = await fetch(url, {
          method: 'DELETE',
          headers: { 'X-Guard-Critical-Confirm': 'true' },
        });
      }
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const data = await res.json();
      const result: { removed?: string[]; failed?: string[] } = isJobAccepted(data)
        ? await waitForJob<{ removed?: string[]; failed?: string[] }>(data.job_id)
        : data;
      const removed = result.removed ?? [];
      const failed = result.failed ?? [];
      if (failed.length > 0) {
        setError(
          t(
            `${removed.length} conteneur(s) supprimé(s), ${failed.length} échec(s) : ${failed.join(' ; ')}`,
            `${removed.length} container(s) removed, ${failed.length} failure(s): ${failed.join('; ')}`
          )
        );
      } else {
        setNotice(
          removed.length > 0
            ? t(
                `${removed.length} conteneur(s) supprimé(s) : ${removed.join(', ')}`,
                `${removed.length} container(s) removed: ${removed.join(', ')}`
              )
            : t('Aucun conteneur associé à supprimer.', 'No container to remove.')
        );
      }
      await load();
    } finally {
      setBusy(null);
    }
  };

  const update = async (name: string) => {
    setBusy(`update:${name}`);
    setError(null);
    setNotice(null);
    try {
      const infoRes = await fetch(`${base}/stacks/${encodeURIComponent(name)}`, { cache: 'no-store' });
      if (!infoRes.ok) {
        setError(await infoRes.text());
        return;
      }
      const info = await infoRes.json();
      const body = JSON.stringify({
        name,
        yaml: info.yaml || '',
        env: info.env || '',
      });
      const deployUrl = withAsync(`${base}/stacks`);
      let res = await fetch(deployUrl, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body,
      });
      if (res.status === 409) {
        const data = await res.json().catch(() => null);
        const critical: string[] = Array.isArray(data?.critical) ? data.critical : [];
        const ok =
          critical.length > 0 &&
          confirm(
            t(
              `⚠ SERVICE(S) CRITIQUE(S)\n\nLa stack « ${name} » contient : ${critical.join(', ')}.\n` +
                `La mise à jour va recréer ces conteneurs.\n\nConfirmer la mise à jour ?`,
              `⚠ CRITICAL SERVICE(S)\n\nThe stack “${name}” contains: ${critical.join(', ')}.\n` +
                `The update will recreate these containers.\n\nConfirm the update?`
            )
          );
        if (!ok) {
          setError(
            t(
              `Mise à jour annulée : service(s) critique(s) protégé(s) — ${critical.join(', ') || 'confirmation requise'}.`,
              `Update cancelled: protected critical service(s) — ${critical.join(', ') || 'confirmation required'}.`
            )
          );
          return;
        }
        res = await fetch(deployUrl, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-Guard-Critical-Confirm': 'true' },
          body,
        });
      }
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const data = await res.json();
      const result: DeployResult = isJobAccepted(data)
        ? await waitForJob<DeployResult>(data.job_id)
        : data;
      const services = Array.isArray(result.services) ? result.services : [];
      const failed = services.filter(
        (service) => service.status === 'failed' || service.status === 'rolled-back' || service.status === 'skipped'
      );
      if (failed.length > 0) {
        setError(
          t(
            `${failed.length} service(s) en échec : ${failed
              .map((s) => (s.message ? `${s.service} (${s.message})` : s.service))
              .join(', ')}`,
            `${failed.length} service(s) failed: ${failed
              .map((s) => (s.message ? `${s.service} (${s.message})` : s.service))
              .join(', ')}`
          )
        );
      } else {
        setNotice(
          t(
            `Stack « ${name} » mise à jour — ${services.length} service(s) recréé(s).`,
            `Stack “${name}” updated — ${services.length} service(s) recreated.`
          )
        );
      }
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const runUpdate = async (name: string) => {
    if (!onUpdate) {
      await update(name);
      return;
    }
    setBusy(`update:${name}`);
    setError(null);
    setNotice(null);
    try {
      const result = await onUpdate(name);
      if (result.ok) {
        setNotice(result.message);
      } else {
        setError(result.message);
      }
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(null);
    }
  };

  const query = search.trim().toLowerCase();
  const shownStacks = query
    ? stacks.filter((stack) =>
        [
          stack.name,
          ...stack.services.flatMap((service) => [service.service, service.container_name, service.state]),
        ]
          .join(' ')
          .toLowerCase()
          .includes(query)
      )
    : stacks;

  return (
    <div className={cardCls}>
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-2">
          <Layers className="w-4 h-4 text-orange-500" />
          <h2 className="text-sm font-semibold">
            {t('Stacks déployées ({n})', 'Deployed stacks ({n})', { n: stacks.length })}
          </h2>
        </div>
        <button onClick={load} className={ghostBtn} type="button">
          <RefreshCw className="w-4 h-4" /> {t('Actualiser', 'Refresh')}
        </button>
      </div>

      {shownStacks.length === 0 ? (
        <div className="rounded-lg border border-dashed border-line p-8 text-center text-xs text-faint">
          {query
            ? t('Aucune stack ne correspond à la recherche.', 'No stack matches the search.')
            : t(
                'Aucune stack déployée. Utilisez le bouton « Stacks » pour déployer un compose multi-services.',
                'No deployed stack. Use the “Stacks” button to deploy a multi-service compose.'
              )}
        </div>
      ) : (
        <div className="space-y-3">
          {shownStacks.map((s) => (
            <div key={s.name} className="rounded-lg border border-line bg-app p-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-2">
                  <span className="font-semibold text-sm">{s.name}</span>
                  <span
                    className={`px-2 py-0.5 rounded-full text-[10px] ${
                      s.running === s.total
                        ? 'bg-emerald-500/15 text-emerald-500'
                        : 'bg-orange-500/15 text-orange-400'
                    }`}
                  >
                    {t('{running}/{total} actif(s)', '{running}/{total} running', {
                      running: s.running,
                      total: s.total,
                    })}
                  </span>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {canWrite && (<>
                  <button
                    onClick={() => runUpdate(s.name)}
                    disabled={busy === `update:${s.name}` || busy === s.name || updating === s.name}
                    className="inline-flex items-center gap-1.5 rounded-md bg-orange-600 px-2.5 py-1 text-xs font-medium text-white transition-colors hover:bg-orange-500 disabled:opacity-40 disabled:cursor-not-allowed"
                    type="button"
                    title={t(
                      'Tester puis mettre à jour chaque conteneur de la stack',
                      'Test then update each container of the stack'
                    )}
                  >
                    <RefreshCw
                      className={`w-3.5 h-3.5 ${
                        busy === `update:${s.name}` || updating === s.name ? 'animate-spin' : ''
                      }`}
                    />
                    {busy === `update:${s.name}` || updating === s.name
                      ? t('Mise à jour…', 'Updating…')
                      : t('Mettre à jour', 'Update')}
                  </button>
                  <button onClick={() => onEdit(s.name)} className={ghostBtn} type="button">
                    <FileCode className="w-4 h-4" /> {t('Modifier / Redéployer', 'Edit / Redeploy')}
                  </button>
                  <button
                    onClick={() => down(s.name)}
                    disabled={busy === s.name || busy === `update:${s.name}`}
                    className={dangerBtn}
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                    {busy === s.name
                      ? t('Suppression…', 'Removing…')
                      : t('Arrêter et supprimer', 'Stop and remove')}
                  </button>
                  </>)}
                </div>
              </div>
              <div className="mt-3 flex flex-wrap gap-2">
                {s.services.map((svc) => (
                  <span
                    key={svc.container_name}
                    className="inline-flex items-center gap-1.5 px-2 py-1 rounded-md bg-panel border border-line text-[11px] text-ink-soft"
                    title={svc.container_name}
                  >
                    <span
                      className={`w-1.5 h-1.5 rounded-full ${
                        svc.state === 'running' ? 'bg-emerald-500' : 'bg-red-500'
                      }`}
                    />
                    {svc.service}
                    <span className="text-faint font-mono">{svc.container_name}</span>
                  </span>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
      {notice && (
        <div className="mt-4 flex items-start gap-2 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-3 text-xs text-emerald-300">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
          <span>{notice}</span>
        </div>
      )}
      {error && (
        <div className="mt-4 flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-xs text-red-300">
          <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
          <pre className="whitespace-pre-wrap font-sans flex-1">{error}</pre>
        </div>
      )}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Stack editor modal                                                  */
/* ------------------------------------------------------------------ */

export function StackEditor({
  open,
  initialName,
  onClose,
  onDeployed,
  base,
  canWrite = true,
}: {
  open: boolean;
  initialName: string | null;
  onClose: () => void;
  onDeployed: () => void;
  base: string;
  canWrite?: boolean;
}) {
  const [name, setName] = useState('');
  const [yamlDoc, setYamlDoc] = useState('');
  const [env, setEnv] = useState('');
  const [envExists, setEnvExists] = useState(false);
  const [tab, setTab] = useState<'compose' | 'env'>('compose');
  const [source, setSource] = useState<'stored' | 'filesystem' | 'generated' | null>(null);
  const [filesAllowed, setFilesAllowed] = useState<boolean | null>(null);
  const [validation, setValidation] = useState<ValidationResult | null>(null);
  const [validating, setValidating] = useState(false);
  const [deploying, setDeploying] = useState(false);
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [results, setResults] = useState<
    { service: string; container_name: string; status: string; message?: string; logs?: string }[] | null
  >(null);
  const { t } = useI18n();

  // Load an existing stack for edit, or start from the template.
  useEffect(() => {
    if (!open) return;
    setMsg(null);
    setResults(null);
    setValidation(null);
    setSource(null);
    setNotice(null);
    setTab('compose');
    if (!initialName) {
      setName('');
      setYamlDoc(STACK_TEMPLATE);
      setEnv('');
      setEnvExists(false);
      return;
    }
    setName(initialName);
    (async () => {
      const res = await fetch(`${base}/stacks/${encodeURIComponent(initialName)}`, {
        cache: 'no-store',
      });
      if (res.ok) {
        const data = await res.json();
        setYamlDoc(data.yaml || STACK_TEMPLATE);
        setEnv(data.env || '');
        setEnvExists(Boolean((data.env || '').trim()));
        setSource(
          data.source === 'generated'
            ? 'generated'
            : data.source === 'filesystem'
            ? 'filesystem'
            : 'stored'
        );
        setFilesAllowed(typeof data.files_allowed === 'boolean' ? data.files_allowed : null);
      } else {
        setYamlDoc(STACK_TEMPLATE);
        setSource(null);
      }
    })();
  }, [open, initialName]);

  // Debounced validation.
  useEffect(() => {
    if (!open) return;
    const timer = setTimeout(async () => {
      setValidating(true);
      try {
        const res = await fetch('/api/docker/compose/validate', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ yaml: yamlDoc, env: envExists ? env : '' }),
        });
        if (res.ok) setValidation(await res.json());
      } catch {
        /* ignore */
      } finally {
        setValidating(false);
      }
    }, 350);
    return () => clearTimeout(timer);
  }, [open, yamlDoc, env, envExists]);

  // Auto-add missing .env keys.
  useEffect(() => {
    if (!open) return;
    const missing = validation?.missing_env ?? [];
    if (missing.length === 0) return;
    setEnvExists(true);
    setEnv((prev) => addEnvKeys(prev, missing));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, validation]);

  const save = async () => {
    if (!name.trim()) return;
    setSaving(true);
    setMsg(null);
    setNotice(null);
    try {
      const res = await fetch(`${base}/stacks/${encodeURIComponent(name.trim())}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ yaml: yamlDoc, env: envExists ? env : '' }),
      });
      const text = await res.text();
      if (res.ok) {
        setSource('stored');
        setNotice(
          t(
            'Définition enregistrée. Les conteneurs en cours ne sont pas modifiés — utilisez « Déployer la stack » pour appliquer.',
            'Definition saved. Running containers are unchanged — use “Deploy stack” to apply it.'
          )
        );
      } else {
        try {
          const parsed = JSON.parse(text);
          if (parsed && Array.isArray(parsed.errors)) {
            setValidation(parsed);
            setMsg(t('Compose invalide — corrigez les erreurs signalées.', 'Invalid compose — fix the reported errors.'));
          } else {
            setMsg(parsed.message || text);
          }
        } catch {
          setMsg(text);
        }
      }
    } catch (err) {
      setMsg(String(err));
    }
    setSaving(false);
  };

  const deploy = async () => {
    if (!name.trim()) return;
    setDeploying(true);
    setMsg(null);
    setNotice(null);
    setResults(null);
    try {
      const url = withAsync(`${base}/stacks`);
      const body = JSON.stringify({ name: name.trim(), yaml: yamlDoc, env: envExists ? env : '' });
      let res = await fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body,
      });
      // A re-deploy that recreates critical services is protected server-side.
      if (res.status === 409) {
        const data = await res.json().catch(() => null);
        const critical: string[] = Array.isArray(data?.critical) ? data.critical : [];
        const ok =
          critical.length > 0 &&
          confirm(
            t(
              `⚠ SERVICE(S) CRITIQUE(S)\n\nLa stack « ${name.trim()} » contient : ${critical.join(', ')}.\n` +
                `Le redéploiement va recréer ces services et peut impacter toute l'infrastructure.\n\n` +
                `Confirmer le redéploiement ?`,
              `⚠ CRITICAL SERVICE(S)\n\nThe stack “${name.trim()}” contains: ${critical.join(', ')}.\n` +
                `Redeploying will recreate these services and may affect the whole infrastructure.\n\n` +
                `Confirm redeploy?`
            )
          );
        if (!ok) {
          setMsg(
            t(
              `Déploiement annulé : service(s) critique(s) protégé(s) — ${
                critical.join(', ') || 'confirmation requise'
              }.`,
              `Deployment cancelled: protected critical service(s) — ${
                critical.join(', ') || 'confirmation required'
              }.`
            )
          );
          return;
        }
        res = await fetch(url, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-Guard-Critical-Confirm': 'true',
          },
          body,
        });
      }
      if (res.ok) {
        const data = await res.json();
        const result: DeployResult = isJobAccepted(data)
          ? await waitForJob<DeployResult>(data.job_id)
          : data;
        setResults(result.services || []);
        onDeployed();
      } else {
        const text = await res.text();
        try {
          const parsed = JSON.parse(text);
          if (parsed && Array.isArray(parsed.errors)) {
            setValidation(parsed);
            setMsg(t('Compose invalide — corrigez les erreurs signalées.', 'Invalid compose — fix the reported errors.'));
          } else {
            setMsg(parsed.message || text);
          }
        } catch {
          setMsg(text);
        }
      }
    } catch (err) {
      setMsg(String(err));
    }
    setDeploying(false);
  };

  if (!open) return null;

  const invalid = validation !== null && !validation.valid;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4">
      <div className="flex max-h-[90vh] w-full max-w-3xl flex-col bg-panel rounded-xl border border-line shadow-2xl">
        <div className="flex shrink-0 flex-wrap items-center gap-3 p-4 border-b border-line">
          <div className="flex items-center gap-2">
            <Layers className="w-4 h-4 text-orange-500" />
            <h3 className="text-lg font-semibold text-ink">{t('Stack', 'Stack')}</h3>
          </div>
          <input
            autoFocus
            autoComplete="off"
            spellCheck={false}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('nom-de-la-stack', 'stack-name')}
            className="w-56 rounded-lg border border-line bg-app px-3 py-1.5 font-mono text-sm text-orange-400 placeholder-faint focus:border-orange-500 focus:outline-none"
          />
          <span className="px-2 py-0.5 rounded-full text-[10px] bg-orange-500/15 text-orange-400">
            {t('multi-services', 'multi-service')}
          </span>
          <button onClick={onClose} className="ml-auto text-muted hover:text-ink transition-colors">
            ✕
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          {source === 'filesystem' && (
            <div className="mb-3 flex items-start gap-2 rounded-lg border border-emerald-500/30 bg-emerald-950/20 p-3 text-xs text-emerald-300">
              <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
              <span>
                {t('Définition lue depuis les', 'Definition read from the')}{' '}
                <strong>{t("fichiers d'origine", 'original project files')}</strong>{' '}
                {t(
                  "du projet (docker-compose.yml et .env sur l'hôte).",
                  '(docker-compose.yml and .env on the host).'
                )}
              </span>
            </div>
          )}
          {source === 'generated' && (
            <div className="mb-3 flex items-start gap-2 rounded-lg border border-orange-500/30 bg-orange-950/20 p-3 text-xs text-orange-200">
              <AlertCircle className="w-4 h-4 mt-0.5 shrink-0" />
              <span>
                {t('Compose ', 'Compose ')}
                <strong>
                  {t('reconstruit depuis les conteneurs en cours', 'rebuilt from the running containers')}
                </strong>{' '}
                {t(
                  "— le fichier",
                  '— the original'
                )}{' '}
                <code className="font-mono">.env</code>{' '}
                {t(
                  "d'origine n'est pas disponible (seuls les secrets résolus, masqués, sont repris).",
                  'file is not available (only resolved secrets, masked, are kept).'
                )}{' '}
                {filesAllowed === false &&
                  t(
                    "L'accès en lecture aux fichiers compose/.env est réservé aux administrateurs OIDC.",
                    'Read access to compose/.env files is restricted to OIDC administrators.'
                  )}
              </span>
            </div>
          )}
          <div className="flex items-center gap-1 mb-3 border-b border-line">
            <button
              onClick={() => setTab('compose')}
              className={`inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 -mb-px transition-colors ${
                tab === 'compose'
                  ? 'border-orange-500 text-orange-500'
                  : 'border-transparent text-muted hover:text-ink'
              }`}
            >
              <FileCode className="w-3.5 h-3.5" /> docker-compose.yml
            </button>
            {envExists ? (
              <button
                onClick={() => setTab('env')}
                className={`inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 -mb-px transition-colors ${
                  tab === 'env'
                    ? 'border-orange-500 text-orange-500'
                    : 'border-transparent text-muted hover:text-ink'
                }`}
              >
                <FileText className="w-3.5 h-3.5" /> .env
              </button>
            ) : (
              <button
                onClick={() => {
                  setEnvExists(true);
                  setTab('env');
                }}
                className="inline-flex items-center gap-2 px-3 py-2 text-xs font-medium border-b-2 border-transparent -mb-px text-faint hover:text-orange-500 transition-colors"
              >
                <Plus className="w-3.5 h-3.5" /> .env
              </button>
            )}
            <EnvGapBadge validation={validation} />
            <span className="ml-auto text-[11px] text-faint">
              {t('{n} service(s)', '{n} service(s)', { n: validation?.services.length ?? 0 })}
            </span>
          </div>

          {tab === 'compose' ? (
            <CodeEditor
              value={yamlDoc}
              onChange={setYamlDoc}
              height="min(38vh, 420px)"
              errorLines={(validation?.errors ?? []).map((e) => e.line ?? 0).filter((n) => n > 0)}
            />
          ) : (
            <CodeEditor
              value={env}
              onChange={setEnv}
              placeholder={t('CLE=VALEUR', 'KEY=VALUE')}
              tone="env"
              height="min(38vh, 420px)"
            />
          )}

          <ComposeValidationPanel
            validation={validation}
            validating={validating}
            envText={env}
            onEnvChange={setEnv}
            onEnvUsed={() => setEnvExists(true)}
          />


          {results && (
            <div className="mt-3 rounded-lg border border-line bg-app p-3 text-xs">
              <p className="font-medium text-ink mb-2 flex items-center gap-2">
                <PlayCircle className="w-4 h-4 text-orange-500" />{' '}
                {t('Résultat du déploiement', 'Deployment result')}
              </p>
              <ul className="space-y-1">
                {results.map((r) => (
                  <li key={r.container_name} className="flex flex-wrap items-center gap-2">
                    <span
                      className={`w-1.5 h-1.5 rounded-full ${
                        r.status === 'failed' || r.status === 'rolled-back'
                          ? 'bg-red-500'
                          : r.status === 'skipped'
                            ? 'bg-orange-500'
                            : 'bg-emerald-500'
                      }`}
                    />
                    <code className="font-mono text-[11px] text-ink">{r.service}</code>
                    <span className="text-faint font-mono text-[11px]">{r.container_name}</span>
                    <span
                      className={
                        r.status === 'failed' || r.status === 'rolled-back'
                          ? 'text-red-300 text-[11px]'
                          : r.status === 'skipped'
                            ? 'text-orange-300 text-[11px]'
                            : 'text-emerald-300 text-[11px]'
                      }
                    >
                      {r.status}
                    </span>
                    {r.message && <span className="text-faint text-[11px]">— {r.message}</span>}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>

        <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-line p-4">
          <p className="text-xs text-faint">
            {t('Chaque service devient un conteneur, étiqueté', 'Each service becomes a container labelled')}{' '}
            <code className="font-mono">guard.stack</code>.
          </p>
          <div className="flex flex-wrap items-center justify-end gap-3">
            {notice && (
              <span className="max-w-sm text-xs text-emerald-300">{notice}</span>
            )}
            {msg && <span className="text-xs text-red-300">{msg}</span>}
            {initialName && canWrite && (
              <button
                onClick={save}
                disabled={saving || deploying || validating || invalid || !name.trim()}
                title={
                  invalid
                    ? t(
                        'Corrigez les erreurs de validation avant d’enregistrer',
                        'Fix validation errors before saving'
                      )
                    : t(
                        'Enregistrer la définition sans recréer les conteneurs',
                        'Save the definition without recreating containers'
                      )
                }
                className="inline-flex items-center gap-2 rounded-lg bg-control px-4 py-2 text-sm font-medium text-ink transition-colors hover:bg-control-hover disabled:cursor-not-allowed disabled:opacity-50"
              >
                {saving ? (
                  <Loader2 className="w-4 h-4 animate-spin" />
                ) : (
                  <Save className="w-4 h-4" />
                )}
                {saving
                  ? t('Enregistrement...', 'Saving...')
                  : t('Enregistrer', 'Save')}
              </button>
            )}
            {canWrite && (
              <button
                onClick={deploy}
                disabled={deploying || saving || validating || invalid || !name.trim()}
                title={
                  invalid
                    ? t(
                        'Corrigez les erreurs de validation avant de déployer',
                        'Fix validation errors before deploying'
                      )
                    : t('Déployer la stack', 'Deploy stack')
                }
                className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-orange-600 hover:bg-orange-500 text-sm font-medium disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
              >
                {deploying ? (
                  <Loader2 className="w-4 h-4 animate-spin" />
                ) : (
                  <Rocket className="w-4 h-4" />
                )}
                {deploying ? t('Déploiement...', 'Deploying...') : t('Déployer la stack', 'Deploy stack')}
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
