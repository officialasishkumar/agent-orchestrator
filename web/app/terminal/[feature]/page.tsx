"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { FormEvent, KeyboardEvent as ReactKeyboardEvent, useEffect, useRef, useState } from "react";

type InspectInfo = {
  feature_name: string;
  tmux_session: string;
  attach_command: string;
  root_tmp_path: string;
};

type WSMessage = {
  type: string;
  content: string;
};

const apiBase = "/api/worktree";
const HISTORY_INITIAL_LINES = 1000;
const HISTORY_STEP_LINES = 2000;
const HISTORY_MAX_LINES = 200000;
const HISTORY_TOP_TRIGGER_PX = 24;

export default function TerminalPage() {
  const params = useParams<{ feature: string }>();
  const featureName = decodeURIComponent(params.feature || "");

  const [inspectInfo, setInspectInfo] = useState<InspectInfo | null>(null);
  const [terminalOutput, setTerminalOutput] = useState("");
  const [terminalInput, setTerminalInput] = useState("");
  const [status, setStatus] = useState<"connecting" | "open" | "closed">("connecting");
  const [statusText, setStatusText] = useState("Connecting...");
  const [wsTarget, setWSTarget] = useState("");
  const [historyLines, setHistoryLines] = useState(HISTORY_INITIAL_LINES);
  const [autoFollow, setAutoFollow] = useState(true);
  const [loadingHistory, setLoadingHistory] = useState(false);

  const wsRef = useRef<WebSocket | null>(null);
  const triedTargetsRef = useRef<string[]>([]);
  const terminalRef = useRef<HTMLPreElement | null>(null);
  const loadingHistoryRef = useRef(false);
  const preserveScrollRef = useRef<{ top: number; height: number } | null>(null);

  useEffect(() => {
    loadingHistoryRef.current = loadingHistory;
  }, [loadingHistory]);

  useEffect(() => {
    if (!featureName) {
      return;
    }
    void loadInspect(featureName);
    connect(featureName);
    return () => disconnect();
  }, [featureName]);

  useEffect(() => {
    if (!terminalRef.current) {
      return;
    }
    if (preserveScrollRef.current) {
      const prev = preserveScrollRef.current;
      const newHeight = terminalRef.current.scrollHeight;
      terminalRef.current.scrollTop = Math.max(0, prev.top+(newHeight-prev.height));
      preserveScrollRef.current = null;
      if (loadingHistoryRef.current) {
        setLoadingHistory(false);
      }
      return;
    }
    if (autoFollow) {
      terminalRef.current.scrollTop = terminalRef.current.scrollHeight;
    }
  }, [terminalOutput, autoFollow]);

  async function loadInspect(name: string) {
    try {
      const res = await fetch(`${apiBase}/feature/inspect?name=${encodeURIComponent(name)}`);
      const payload = await res.json();
      if (!res.ok) {
        throw new Error(payload.error || "Failed to inspect feature");
      }
      setInspectInfo(payload.inspect);
    } catch (err) {
      setStatusText(errorMessage(err));
    }
  }

  function connect(name: string) {
    disconnect();
    setStatus("connecting");
    setStatusText(`Connecting to ${name}...`);
    setHistoryLines(HISTORY_INITIAL_LINES);
    setAutoFollow(true);
    setLoadingHistory(false);
    preserveScrollRef.current = null;
    triedTargetsRef.current = [];
    tryConnectWithFallback(name);
  }

  function tryConnectWithFallback(name: string) {
    const targets = resolveWSCandidates();
    const base = targets.find((t) => !triedTargetsRef.current.includes(t));
    if (!base) {
      setStatus("closed");
      setStatusText(`Unable to connect websocket. Tried: ${triedTargetsRef.current.join(", ")}`);
      return;
    }
    triedTargetsRef.current.push(base);

    const target = `${base}/api/ws/feature?name=${encodeURIComponent(name)}`;
    setWSTarget(target);
    setStatusText(`Connecting via ${base}...`);

    const ws = new WebSocket(target);
    wsRef.current = ws;
    let opened = false;

    ws.onopen = () => {
      opened = true;
      setStatus("open");
      setStatusText(`Connected to ${name}`);
    };

    ws.onmessage = (event) => {
      try {
        const msg = JSON.parse(event.data) as WSMessage;
        if (msg.type === "terminal") {
          setTerminalOutput(sanitizeTerminalText(msg.content || ""));
          return;
        }
        if (msg.type === "status" || msg.type === "error") {
          setStatusText(msg.content || msg.type);
        }
      } catch {
        setStatusText("Invalid websocket message");
      }
    };

    ws.onerror = () => {
      setStatusText(`Websocket error via ${base}`);
    };

    ws.onclose = () => {
      if (wsRef.current === ws) {
        wsRef.current = null;
      }
      if (!opened) {
        tryConnectWithFallback(name);
        return;
      }
      setStatus("closed");
      setStatusText((prev) =>
        prev && prev.toLowerCase().includes("error") ? prev : `Disconnected from ${name}`
      );
    };
  }

  function disconnect() {
    if (wsRef.current) {
      wsRef.current.close();
      wsRef.current = null;
    }
  }

  function requestOlderLogs(trigger: "manual" | "scroll" = "manual") {
    if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
      setStatusText("Websocket is not connected");
      return;
    }
    if (loadingHistoryRef.current || historyLines >= HISTORY_MAX_LINES) {
      return;
    }
    if (terminalRef.current) {
      preserveScrollRef.current = {
        top: terminalRef.current.scrollTop,
        height: terminalRef.current.scrollHeight
      };
    }
    const next = Math.min(historyLines + HISTORY_STEP_LINES, HISTORY_MAX_LINES);
    wsRef.current.send(
      JSON.stringify({
        type: "history",
        content: String(next)
      })
    );
    setLoadingHistory(true);
    setHistoryLines(next);
    if (trigger === "manual") {
      setStatusText(`Loading last ${next} lines...`);
    }
  }

  function sendCommand(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
      setStatusText("Websocket is not connected");
      return;
    }

    wsRef.current.send(
      JSON.stringify({
        type: "command",
        content: terminalInput
      })
    );
    setTerminalInput("");
  }

  function onTerminalScroll() {
    if (!terminalRef.current) {
      return;
    }
    const el = terminalRef.current;
    const distanceFromBottom = el.scrollHeight - (el.scrollTop + el.clientHeight);
    setAutoFollow(distanceFromBottom < 24);
    if (el.scrollTop <= HISTORY_TOP_TRIGGER_PX) {
      requestOlderLogs("scroll");
    }
  }

  function jumpToBottom() {
    if (!terminalRef.current) {
      return;
    }
    terminalRef.current.scrollTop = terminalRef.current.scrollHeight;
    setAutoFollow(true);
  }

  function sendKey(event: ReactKeyboardEvent<HTMLInputElement>) {
    if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
      return;
    }
    if ("isComposing" in event.nativeEvent && event.nativeEvent.isComposing) {
      return;
    }
    if (isPasteShortcut(event)) {
      // Let the browser paste into the input field.
      return;
    }
    const tmuxKey = mapKeyToTmux(event);
    if (!tmuxKey) {
      return;
    }
    event.preventDefault();
    wsRef.current.send(
      JSON.stringify({
        type: "key",
        content: tmuxKey
      })
    );
  }

  return (
    <main className="terminalPage">
      <section className="terminalHero">
        <div>
          <p className="kicker">Live Session</p>
          <h1>{featureName || "Unknown Feature"}</h1>
          <p className="sub">{statusText}</p>
          {wsTarget ? <p className="sub">WS: {wsTarget}</p> : null}
        </div>
        <div className="actions">
          <Link className="btn subtle" href="/">
            Back
          </Link>
          <button className="btn subtle" onClick={() => connect(featureName)}>
            Reconnect
          </button>
          <button className="btn danger" onClick={disconnect}>
            Disconnect
          </button>
        </div>
      </section>

      <section className="terminalLayout">
        <article className="card terminalPanel">
          <div className="cardHead">
            <h2>Claude tmux terminal</h2>
            <div className="actions">
              <button
                className="btn subtle"
                type="button"
                onClick={() => requestOlderLogs("manual")}
                disabled={status !== "open" || historyLines >= HISTORY_MAX_LINES || loadingHistory}
              >
                {loadingHistory ? "Loading..." : "Load Older Logs"}
              </button>
              <button
                className="btn subtle"
                type="button"
                onClick={jumpToBottom}
                disabled={status !== "open"}
              >
                {autoFollow ? "Following" : "Jump To Latest"}
              </button>
              <span className="pill">{status}</span>
            </div>
          </div>
          <pre className="terminal fullscreen" ref={terminalRef} onScroll={onTerminalScroll}>
            {terminalOutput || "Waiting for terminal output..."}
          </pre>
          <form className="terminalForm" onSubmit={sendCommand}>
            <input
              className="input mono"
              placeholder="Type here (keys are forwarded live) or paste command and click Send"
              value={terminalInput}
              onChange={(e) => setTerminalInput(e.target.value)}
              onKeyDown={sendKey}
            />
            <button className="btn primary" type="submit" disabled={status !== "open"}>
              Send
            </button>
          </form>
        </article>

        <article className="card">
          <h2>Session Info</h2>
          {!inspectInfo ? (
            <p className="muted">No inspect data yet.</p>
          ) : (
            <div className="stack">
              <p>
                <strong>Feature:</strong> {inspectInfo.feature_name}
              </p>
              <p>
                <strong>Session:</strong> {inspectInfo.tmux_session}
              </p>
              <p>
                <strong>Root:</strong> {inspectInfo.root_tmp_path}
              </p>
              <p>
                <strong>Attach:</strong> <code>{inspectInfo.attach_command}</code>
              </p>
            </div>
          )}
        </article>
      </section>
    </main>
  );
}

function resolveWSBase(): string {
  const fromEnv = process.env.NEXT_PUBLIC_WS_BASE;
  if (fromEnv && fromEnv.trim()) {
    return fromEnv.replace(/\/+$/, "");
  }
  if (typeof window !== "undefined") {
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    return `${protocol}//127.0.0.1:52291`;
  }
  return "ws://127.0.0.1:52291";
}

function resolveWSCandidates(): string[] {
  const set = new Set<string>();
  const fromEnv = process.env.NEXT_PUBLIC_WS_BASE;
  if (fromEnv && fromEnv.trim()) {
    set.add(fromEnv.trim().replace(/\/+$/, ""));
  }
  if (typeof window !== "undefined") {
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    const host = window.location.hostname;
    set.add(`${protocol}//${host}:52291`);
    set.add(`${protocol}//localhost:52291`);
    set.add(`${protocol}//127.0.0.1:52291`);
  } else {
    set.add(resolveWSBase());
  }
  return Array.from(set);
}

function errorMessage(err: unknown): string {
  if (err instanceof Error) {
    return err.message;
  }
  return "Unknown error";
}

function sanitizeTerminalText(value: string): string {
  let out = value
    .replace(/\u001b\][^\u0007\u001b]*(?:\u0007|\u001b\\)/g, "")
    .replace(/\u001bP[^\u001b]*(?:\u001b\\)/g, "")
    .replace(/\u001b\[[0-?]*[ -/]*[@-~]/g, "")
    .replace(/\u001b[@-_]/g, "");

  out = out.replace(/\r\n/g, "\n").replace(/\r/g, "\n");
  out = collapseBackspaces(out);
  out = out.replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, "");
  return out;
}

function collapseBackspaces(value: string): string {
  if (!value.includes("\b")) {
    return value;
  }
  const out: string[] = [];
  for (const ch of Array.from(value)) {
    if (ch === "\b") {
      out.pop();
      continue;
    }
    out.push(ch);
  }
  return out.join("");
}

function mapKeyToTmux(event: ReactKeyboardEvent<HTMLInputElement>): string | null {
  const key = event.key;

  if (key === "Shift" || key === "Control" || key === "Alt" || key === "Meta") {
    return null;
  }

  if (key === "Enter") return "C-m";
  if (key === "Backspace") return "BSpace";
  if (key === "Tab") return "Tab";
  if (key === "Escape") return "Escape";
  if (key === "ArrowUp") return "Up";
  if (key === "ArrowDown") return "Down";
  if (key === "ArrowLeft") return "Left";
  if (key === "ArrowRight") return "Right";
  if (key === "Delete") return "DC";
  if (key === "Home") return "Home";
  if (key === "End") return "End";
  if (key === "PageUp") return "PageUp";
  if (key === "PageDown") return "PageDown";
  if (key === " ") return "Space";

  if (key.length !== 1) {
    return null;
  }

  const normalized = key.toLowerCase();
  if (event.ctrlKey || event.metaKey) {
    return `C-${normalized}`;
  }
  if (event.altKey) {
    return `M-${normalized}`;
  }
  return key;
}

function isPasteShortcut(event: ReactKeyboardEvent<HTMLInputElement>): boolean {
  const key = event.key.toLowerCase();
  if ((event.ctrlKey || event.metaKey) && key === "v") {
    return true;
  }
  if (event.shiftKey && key === "insert") {
    return true;
  }
  return false;
}
