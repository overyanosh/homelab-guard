import { useRef, useState } from 'react';
import type { ReactNode } from 'react';
import ReactMarkdown from 'react-markdown';
import type { Components } from 'react-markdown';
import { Check, Copy } from 'lucide-react';
import remarkGfm from 'remark-gfm';
import { useI18n } from '../i18n';

function CodeBlock({ children }: { children?: ReactNode }) {
  const { t } = useI18n();
  const ref = useRef<HTMLPreElement>(null);
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    const text = ref.current?.innerText ?? '';
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      /* clipboard unavailable */
    }
  };

  return (
    <div className="group relative my-2">
      <pre
        ref={ref}
        className="overflow-x-auto rounded-lg border border-line bg-app p-3 text-[12px] leading-relaxed"
      >
        {children}
      </pre>
      <button
        type="button"
        onClick={() => void copy()}
        title={t('Copier le bloc', 'Copy block')}
        className="absolute right-2 top-2 rounded-md border border-line bg-panel/90 p-1.5 text-muted opacity-0 transition-opacity hover:text-orange-300 group-hover:opacity-100"
      >
        {copied ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
      </button>
    </div>
  );
}

const components: Components = {
  p: ({ children }) => <p className="my-1.5 whitespace-pre-wrap">{children}</p>,
  h1: ({ children }) => <h1 className="mb-1.5 mt-3 text-base font-semibold text-ink">{children}</h1>,
  h2: ({ children }) => <h2 className="mb-1.5 mt-3 text-sm font-semibold text-ink">{children}</h2>,
  h3: ({ children }) => <h3 className="mb-1 mt-2 text-sm font-semibold text-ink-soft">{children}</h3>,
  ul: ({ children }) => <ul className="my-1.5 list-disc space-y-0.5 pl-5">{children}</ul>,
  ol: ({ children }) => <ol className="my-1.5 list-decimal space-y-0.5 pl-5">{children}</ol>,
  li: ({ children }) => <li className="pl-0.5">{children}</li>,
  blockquote: ({ children }) => (
    <blockquote className="my-2 border-l-2 border-orange-500/50 pl-3 text-muted">{children}</blockquote>
  ),
  hr: () => <hr className="my-3 border-line" />,
  pre: ({ children }) => <CodeBlock>{children}</CodeBlock>,
  code: ({ className, children, ...props }) => {
    const block = Boolean(className) || String(children).includes('\n');
    return (
      <code
        className={
          block
            ? `font-mono ${className ?? ''}`
            : 'rounded bg-control px-1 py-0.5 font-mono text-[0.9em] text-orange-200'
        }
        {...props}
      >
        {children}
      </code>
    );
  },
  a: ({ href, children }) =>
    href ? (
      <a
        href={href}
        target="_blank"
        rel="noreferrer noopener"
        className="text-orange-400 underline decoration-orange-500/40 underline-offset-2 hover:text-orange-300"
      >
        {children}
      </a>
    ) : (
      <span>{children}</span>
    ),
  table: ({ children }) => (
    <div className="my-2 overflow-x-auto rounded-lg border border-line">
      <table className="w-full text-left text-xs">{children}</table>
    </div>
  ),
  thead: ({ children }) => <thead className="bg-control/60 text-faint">{children}</thead>,
  th: ({ children }) => <th className="border-b border-line px-2.5 py-1.5 font-medium">{children}</th>,
  td: ({ children }) => <td className="border-b border-line/50 px-2.5 py-1.5">{children}</td>,
  // Do not load remote images from model output (tracking / privacy).
  img: ({ alt, src }) => <span className="text-faint">[{alt || src || 'image'}]</span>,
};

function safeUrl(url: string) {
  return /^(https?:|mailto:)/i.test(url.trim()) ? url : '';
}

export function MarkdownMessage({ content }: { content: string }) {
  return (
    <div className="max-w-none text-sm leading-relaxed [&>*:first-child]:mt-0 [&>*:last-child]:mb-0">
      <ReactMarkdown remarkPlugins={[remarkGfm]} urlTransform={safeUrl} components={components}>
        {content}
      </ReactMarkdown>
    </div>
  );
}
