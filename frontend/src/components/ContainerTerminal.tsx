import { useEffect, useRef } from 'react';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { useI18n } from '../i18n';
import { TERMINAL_FONT_FAMILY } from '../terminal';
import '@xterm/xterm/css/xterm.css';

interface ContainerTerminalProps {
  node: string;
  containerId: string;
  containerName: string;
  /** CSS height of the terminal frame. */
  height?: string;
}

export function ContainerTerminal({
  node,
  containerId,
  containerName,
  height = 'calc(100vh - 240px)',
}: ContainerTerminalProps) {
  const { t } = useI18n();
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!containerRef.current) return;

    const term = new Terminal({
      cursorBlink: true,
      fontFamily: TERMINAL_FONT_FAMILY,
      fontSize: 13,
      scrollback: 5000,
      theme: {
        background: '#121110',
        foreground: '#f5f2ef',
        cursor: '#f97316',
        selectionBackground: '#f9731640',
      },
    });
    const fitAddon = new FitAddon();
    term.loadAddon(fitAddon);
    term.open(containerRef.current);

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(
      `${proto}//${window.location.host}/ws/exec/${encodeURIComponent(node)}/${encodeURIComponent(containerId)}`
    );
    ws.binaryType = 'arraybuffer';

    const sendResize = () => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }));
      }
    };

    const refit = () => {
      try {
        fitAddon.fit();
        sendResize();
      } catch {
        /* container not measurable yet */
      }
    };

    term.onResize(() => sendResize());

    ws.onopen = () => {
      term.writeln(
        `\x1b[32m[Homelab Guard]\x1b[0m ` +
          t(
            `Terminal dans ${containerName} (interactif, quittez avec exit)…`,
            `Terminal in ${containerName} (interactive, type exit to leave)…`
          )
      );
      refit();
    };

    ws.onmessage = (event) => {
      if (event.data instanceof ArrayBuffer) {
        term.write(new Uint8Array(event.data));
      } else {
        term.write(event.data);
      }
    };

    ws.onclose = () => {
      term.writeln(
        '\r\n\x1b[31m[Disconnected]\x1b[0m ' +
          t('Session terminée.', 'Session closed.')
      );
    };

    term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(new TextEncoder().encode(data));
      }
    });

    refit();

    const observer = new ResizeObserver(() => refit());
    observer.observe(containerRef.current);
    window.addEventListener('resize', refit);

    return () => {
      observer.disconnect();
      window.removeEventListener('resize', refit);
      ws.close();
      term.dispose();
    };
  }, [node, containerId, containerName]);

  return (
    <div
      className="flex flex-col overflow-hidden rounded-lg border border-line bg-app p-2 shadow-inner"
      style={{ height, minHeight: '280px' }}
    >
      <div ref={containerRef} className="min-h-0 w-full flex-1" />
    </div>
  );
}
