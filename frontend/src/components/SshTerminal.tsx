import { useEffect, useRef } from 'react';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { useI18n } from '../i18n';
import '@xterm/xterm/css/xterm.css';

interface SshTerminalProps {
  hostId: number;
  hostLabel: string;
  /** CSS height of the terminal frame (defaults to fill the viewport). */
  height?: string;
}

export function SshTerminal({ hostId, hostLabel, height = 'calc(100vh - 210px)' }: SshTerminalProps) {
  const { t } = useI18n();
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!containerRef.current) return;

    const term = new Terminal({
      cursorBlink: true,
      fontFamily: 'JetBrains Mono, Fira Code, monospace',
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
    const ws = new WebSocket(`${proto}//${window.location.host}/ws/ssh/${hostId}`);
    ws.binaryType = 'arraybuffer';

    // Tell the server the real PTY size: without it, full-screen programs
    // (nano, vi, htop) redraw with a wrong buffer and show garbage.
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

    // xterm emits onResize whenever fit() changes the geometry.
    term.onResize(() => sendResize());

    ws.onopen = () => {
      term.writeln(
        `\x1b[32m[Homelab Guard]\x1b[0m ` +
          t(
            `Connexion à ${hostLabel} via le coffre Ed25519 chiffré…`,
            `Connected to ${hostLabel} via the encrypted Ed25519 vault…`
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
          t('Session SSH fermée.', 'SSH session closed.')
      );
    };

    // Keyboard input is sent as BINARY frames (text frames are control).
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
  }, [hostId, hostLabel]);

  return (
    <div
      className="flex flex-col overflow-hidden rounded-lg border border-[#2E2A27] bg-[#121110] p-2 shadow-inner"
      style={{ height, minHeight: '280px' }}
    >
      <div ref={containerRef} className="min-h-0 w-full flex-1" />
    </div>
  );
}
