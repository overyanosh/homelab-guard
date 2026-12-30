import { useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  Bot,
  Check,
  Loader2,
  RefreshCw,
  Send,
  ShieldCheck,
  Trash2,
  Wrench,
  X,
} from 'lucide-react';
import { useI18n } from '../i18n';
import { MarkdownMessage } from './MarkdownMessage';

interface AiConsoleEndpoint {
  id: string;
  name: string;
  base_url: string;
  default_model: string;
  models?: string[];
  enabled: boolean;
  has_api_key?: boolean;
}

interface ChatMessage {
  role: string;
  content?: string;
  name?: string;
  tool_calls?: unknown[];
  tool_call_id?: string;
}

interface PendingAction {
  id: string;
  tool: string;
  summary: string;
  arguments: Record<string, unknown>;
}

interface AiConsoleProps {
  endpoints: AiConsoleEndpoint[];
  endpointID: string;
  model: string;
  models: string[];
  workerOnline: boolean;
  onEndpointChange: (id: string) => void;
  onModelChange: (model: string) => void;
  onRefresh: () => void | Promise<void>;
}

const AI_CONVERSATION_KEY = 'hg.ai.console.v1';

function loadStoredMessages(): ChatMessage[] {
  try {
    const raw = sessionStorage.getItem(AI_CONVERSATION_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as { messages?: unknown };
    return Array.isArray(parsed.messages) ? (parsed.messages as ChatMessage[]) : [];
  } catch {
    return [];
  }
}

function maskedArguments(args: Record<string, unknown>) {
  return Object.fromEntries(
    Object.entries(args ?? {}).map(([key, value]) => [
      key,
      /key|secret|password|token/i.test(key) ? '***' : value,
    ])
  );
}

export function AiConsole({
  endpoints,
  endpointID,
  model,
  models,
  workerOnline,
  onEndpointChange,
  onModelChange,
  onRefresh,
}: AiConsoleProps) {
  const { t } = useI18n();
  const [messages, setMessages] = useState<ChatMessage[]>(loadStoredMessages);
  const [pending, setPending] = useState<PendingAction | null>(null);
  const [input, setInput] = useState('');
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    scrollRef.current?.scrollTo({ top: scrollRef.current.scrollHeight, behavior: 'smooth' });
  }, [messages, pending]);

  // Keep the conversation across the Guard tab/window switches, browser
  // reloads and the "run this command myself" detour. sessionStorage is scoped
  // to this browser tab and is cleared by the explicit Clear button.
  useEffect(() => {
    try {
      sessionStorage.setItem(AI_CONVERSATION_KEY, JSON.stringify({ messages }));
    } catch {
      /* storage full or unavailable */
    }
  }, [messages]);

  const chat = async (body: Record<string, unknown>) => {
    setSending(true);
    setError(null);
    try {
      const res = await fetch('/api/ai/chat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...body, endpoint_id: endpointID, model }),
      });
      if (!res.ok) {
        const text = await res.text();
        let message = text;
        try {
          const payload = JSON.parse(text) as {
            error?: string;
            message?: string;
            detail?: string | { error?: string; provider_response?: string };
          };
          if (typeof payload.detail === 'string') {
            message = payload.detail;
          } else if (payload.detail && typeof payload.detail === 'object') {
            message = payload.detail.error || text;
            if (payload.detail.provider_response) {
              message += ` — ${payload.detail.provider_response}`;
            }
          } else if (payload.message) {
            message = payload.message;
          } else if (payload.error) {
            message = payload.error;
          }
        } catch {
          /* keep the raw text when the proxy returns something else */
        }
        if (message.trim().startsWith('<')) {
          message = `HTTP ${res.status}`;
        }
        throw new Error(message.length > 1200 ? `${message.slice(0, 1200)}…` : message);
      }
      const data = (await res.json()) as { messages: ChatMessage[]; pending_action?: PendingAction | null };
      setMessages(data.messages ?? []);
      setPending(data.pending_action ?? null);
    } catch (err) {
      setError(String(err));
    } finally {
      setSending(false);
    }
  };

  const send = async () => {
    const text = input.trim();
    if (!text || sending || !endpointID) return;
    const next = [...messages, { role: 'user', content: text } as ChatMessage];
    setMessages(next);
    setInput('');
    await chat({ messages: next });
  };

  const approve = async (approved: boolean) => {
    if (!pending || sending) return;
    await chat({
      messages,
      approval: { action_id: pending.id, approved },
    });
  };

  const clear = () => {
    setMessages([]);
    setPending(null);
    setError(null);
    try {
      sessionStorage.removeItem(AI_CONVERSATION_KEY);
    } catch {
      /* storage unavailable */
    }
  };

  const quickPrompts = [
    t("Résumé de l'infrastructure", 'Infrastructure summary'),
    t('Conteneurs arrêtés', 'Stopped containers'),
    t('Profils WARP et réseaux', 'WARP profiles and networks'),
    t('Appareils et routes Tailscale', 'Tailscale devices and routes'),
    t('Hôtes SSH', 'SSH hosts'),
    t('Endpoints IA', 'AI endpoints'),
  ];

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2 rounded-xl border border-line bg-panel/40 p-3">
        <div className="flex items-center gap-2 text-xs">
          <span className={`h-2 w-2 rounded-full ${workerOnline ? 'bg-emerald-500' : 'bg-red-500'}`} />
          <span className="text-muted">{workerOnline ? t('worker en ligne', 'worker online') : t('worker hors ligne', 'worker offline')}</span>
        </div>
        <div className="h-4 w-px bg-control" />
        <select
          value={endpointID}
          onChange={(e) => onEndpointChange(e.target.value)}
          className="rounded-md border border-line bg-app px-2 py-1.5 text-xs text-ink focus:border-orange-500 focus:outline-none"
        >
          {!endpoints.length && <option value="">{t('Aucun endpoint', 'No endpoint')}</option>}
          {endpoints.map((endpoint) => (
            <option key={endpoint.id} value={endpoint.id}>
              {endpoint.name}
            </option>
          ))}
        </select>
        <input
          list="ai-console-models"
          value={model}
          onChange={(e) => onModelChange(e.target.value)}
          placeholder={t('modèle', 'model')}
          className="w-48 rounded-md border border-line bg-app px-2 py-1.5 font-mono text-xs text-ink focus:border-orange-500 focus:outline-none"
        />
        <datalist id="ai-console-models">
          {models.map((item) => (
            <option key={item} value={item} />
          ))}
        </datalist>
        <div className="ml-auto flex items-center gap-1.5">
          <button
            onClick={() => onRefresh()}
            title={t('Actualiser les endpoints', 'Refresh endpoints')}
            className="rounded-md bg-control p-1.5 text-muted hover:text-ink"
          >
            <RefreshCw className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={clear}
            title={t('Vider la conversation', 'Clear conversation')}
            className="rounded-md bg-control p-1.5 text-muted hover:text-red-300"
          >
            <Trash2 className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {!endpoints.length && (
        <div className="flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-950/20 p-3 text-sm text-amber-300">
          <AlertCircle className="h-4 w-4" />
          {t(
            'Configurez un endpoint IA dans Réglages → Agent IA & Ops.',
            'Configure an AI endpoint in Settings → AI & Ops agent.'
          )}
        </div>
      )}

      <div
        ref={scrollRef}
        className="h-[calc(100vh-390px)] min-h-[300px] space-y-3 overflow-y-auto rounded-xl border border-line bg-app p-4"
      >
        {messages.length === 0 && (
          <div className="mx-auto max-w-xl py-10 text-center">
            <Bot className="mx-auto h-10 w-10 text-orange-500" />
            <h2 className="mt-3 text-lg font-semibold text-ink">
              {t('Console Homelab Guard', 'Homelab Guard console')}
            </h2>
            <p className="mt-1 text-sm text-faint">
              {t(
                'Posez une question ou demandez une action sur Guard : conteneurs, WARP, Tailscale, SSH, endpoints IA…',
                'Ask a question or request an action on Guard: containers, WARP, Tailscale, SSH, AI endpoints…'
              )}
            </p>
            <div className="mt-4 flex flex-wrap justify-center gap-1.5">
              {quickPrompts.map((prompt) => (
                <button
                  key={prompt}
                  onClick={() => setInput(prompt)}
                  className="rounded-full border border-line px-2.5 py-1 text-[11px] text-muted hover:border-orange-500/50 hover:text-orange-300"
                >
                  {prompt}
                </button>
              ))}
            </div>
          </div>
        )}

        {messages
          .filter((message) => message.role === 'user' || message.role === 'assistant')
          .map((message, index) => {
            if (!message.content?.trim()) return null;
            const isUser = message.role === 'user';
            return (
              <div key={`${message.role}-${index}`} className={`flex ${isUser ? 'justify-end' : 'justify-start'}`}>
                <div
                  className={`max-w-[85%] rounded-xl px-3 py-2 text-sm ${
                    isUser
                      ? 'whitespace-pre-wrap bg-orange-600/90 text-white'
                      : 'border border-line bg-panel text-ink'
                  }`}
                >
                  {isUser ? message.content : <MarkdownMessage content={message.content} />}
                </div>
              </div>
            );
          })}

        {pending && (
          <div className="rounded-xl border border-amber-500/40 bg-amber-950/20 p-4">
            <div className="flex items-center gap-2 text-sm font-medium text-amber-300">
              <ShieldCheck className="h-4 w-4" /> {t('Action en attente d’approbation', 'Action awaiting approval')}
            </div>
            <p className="mt-2 text-sm text-ink">{pending.summary}</p>
            <div className="mt-2 flex items-center gap-2 text-[11px] text-faint">
              <Wrench className="h-3.5 w-3.5" />
              <span className="font-mono">{pending.tool}</span>
            </div>
            <pre className="mt-2 max-h-40 overflow-auto rounded bg-app p-2 font-mono text-[10px] text-muted">
              {JSON.stringify(maskedArguments(pending.arguments), null, 2)}
            </pre>
            <div className="mt-3 flex flex-wrap gap-2">
              <button
                onClick={() => approve(true)}
                disabled={sending}
                className="inline-flex items-center gap-1.5 rounded-md bg-emerald-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-emerald-500 disabled:opacity-50"
              >
                <Check className="h-4 w-4" /> {t('Approuver', 'Approve')}
              </button>
              <button
                onClick={() => approve(false)}
                disabled={sending}
                className="inline-flex items-center gap-1.5 rounded-md bg-control px-3 py-1.5 text-sm text-ink-soft hover:bg-red-600 hover:text-white disabled:opacity-50"
              >
                <X className="h-4 w-4" /> {t('Refuser', 'Reject')}
              </button>
            </div>
          </div>
        )}

        {sending && (
          <div className="flex items-center gap-2 text-xs text-faint">
            <Loader2 className="h-4 w-4 animate-spin text-orange-500" />
            {t('Guard réfléchit…', 'Guard is thinking…')}
          </div>
        )}
      </div>

      {error && (
        <div className="flex items-start gap-2 rounded-lg border border-red-500/30 bg-red-950/30 p-3 text-sm text-red-300">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
          <pre className="whitespace-pre-wrap font-sans">{error}</pre>
        </div>
      )}

      <div className="rounded-xl border border-line bg-panel/40 p-3">
        <div className="flex items-end gap-2">
          <textarea
            rows={2}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                send();
              }
            }}
            placeholder={t(
              'Ex: quels conteneurs sont arrêtés ? Ajoute 192.0.2.0/24 aux réseaux inclus WARP…',
              'E.g. which containers are stopped? Add 192.0.2.0/24 to WARP included networks…'
            )}
            className="min-h-16 flex-1 resize-none rounded-lg border border-line bg-app p-3 text-sm text-ink placeholder-faint focus:border-orange-500 focus:outline-none"
          />
          <button
            onClick={send}
            disabled={sending || !input.trim() || !endpointID}
            className="inline-flex h-10 items-center gap-2 rounded-lg bg-orange-600 px-4 text-sm font-medium text-white hover:bg-orange-500 disabled:opacity-50"
          >
            {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
            {t('Envoyer', 'Send')}
          </button>
        </div>
        <p className="mt-2 text-[10px] text-faint">
          {t(
            'Entrée pour envoyer, Maj+Entrée pour une nouvelle ligne. Les actions d’écriture demandent une approbation.',
            'Enter to send, Shift+Enter for a new line. Write actions require approval.'
          )}
        </p>
      </div>
    </div>
  );
}
