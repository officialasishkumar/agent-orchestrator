"use client";

import {
  createContext,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { ReactElement, ReactNode } from "react";
import type { ToastApi, PushOptions } from "./useToast";
import type { ToastKind } from "../lib/types";
import styles from "./ToastProvider.module.css";

export interface ToastProviderProps {
  children: ReactNode;
}

export const ToastContext = createContext<ToastApi | null>(null);

interface InternalToast {
  id: string;
  kind: ToastKind;
  title: string;
  description?: string;
  duration: number;
  createdAt: number;
  leaving: boolean;
  entered: boolean;
}

const EXIT_DURATION_MS = 150;

function generateId(): string {
  if (
    typeof globalThis !== "undefined" &&
    typeof globalThis.crypto !== "undefined" &&
    typeof globalThis.crypto.randomUUID === "function"
  ) {
    return globalThis.crypto.randomUUID();
  }
  return `${Date.now()}-${Math.random()}`;
}

function defaultDuration(kind: ToastKind): number {
  if (kind === "error") return 6000;
  return 4000;
}

function InfoIcon(): ReactElement {
  return (
    <svg
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="9" />
      <line x1="12" y1="11" x2="12" y2="16" />
      <line x1="12" y1="8" x2="12" y2="8" />
    </svg>
  );
}

function SuccessIcon(): ReactElement {
  return (
    <svg
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="9" />
      <polyline points="8 12.5 11 15.5 16 9.5" />
    </svg>
  );
}

function ErrorIcon(): ReactElement {
  return (
    <svg
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M12 3 L22 20 L2 20 Z" />
      <line x1="12" y1="10" x2="12" y2="14" />
      <line x1="12" y1="17" x2="12" y2="17" />
    </svg>
  );
}

function CloseIcon(): ReactElement {
  return (
    <svg
      width="14"
      height="14"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <line x1="6" y1="6" x2="18" y2="18" />
      <line x1="18" y1="6" x2="6" y2="18" />
    </svg>
  );
}

function iconFor(kind: ToastKind): ReactElement {
  if (kind === "success") return <SuccessIcon />;
  if (kind === "error") return <ErrorIcon />;
  return <InfoIcon />;
}

function iconClass(kind: ToastKind): string {
  if (kind === "success") return styles.icon_success;
  if (kind === "error") return styles.icon_error;
  return styles.icon_info;
}

function kindClass(kind: ToastKind): string {
  if (kind === "success") return styles.kind_success;
  if (kind === "error") return styles.kind_error;
  return styles.kind_info;
}

export function ToastProvider({ children }: ToastProviderProps) {
  const [toasts, setToasts] = useState<InternalToast[]>([]);
  const dismissTimersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(
    new Map()
  );
  const removeTimersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(
    new Map()
  );
  const enterTimersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(
    new Map()
  );

  const clearDismissTimer = useCallback((id: string) => {
    const t = dismissTimersRef.current.get(id);
    if (t !== undefined) {
      clearTimeout(t);
      dismissTimersRef.current.delete(id);
    }
  }, []);

  const clearRemoveTimer = useCallback((id: string) => {
    const t = removeTimersRef.current.get(id);
    if (t !== undefined) {
      clearTimeout(t);
      removeTimersRef.current.delete(id);
    }
  }, []);

  const clearEnterTimer = useCallback((id: string) => {
    const t = enterTimersRef.current.get(id);
    if (t !== undefined) {
      clearTimeout(t);
      enterTimersRef.current.delete(id);
    }
  }, []);

  const dismiss = useCallback(
    (id: string) => {
      clearDismissTimer(id);
      clearEnterTimer(id);
      setToasts((prev) =>
        prev.map((t) => (t.id === id ? { ...t, leaving: true } : t))
      );
      // Don't schedule twice if already scheduled.
      if (!removeTimersRef.current.has(id)) {
        const removeTimer = setTimeout(() => {
          removeTimersRef.current.delete(id);
          setToasts((prev) => prev.filter((t) => t.id !== id));
        }, EXIT_DURATION_MS);
        removeTimersRef.current.set(id, removeTimer);
      }
    },
    [clearDismissTimer, clearEnterTimer]
  );

  const push = useCallback(
    (title: string, options?: PushOptions): string => {
      const kind: ToastKind = options?.kind ?? "info";
      const duration =
        typeof options?.duration === "number"
          ? options.duration
          : defaultDuration(kind);
      const id = generateId();
      const entry: InternalToast = {
        id,
        kind,
        title,
        description: options?.description,
        duration,
        createdAt: Date.now(),
        leaving: false,
        entered: false,
      };
      setToasts((prev) => [entry, ...prev]);

      // Trigger enter animation on next frame.
      const enterTimer = setTimeout(() => {
        enterTimersRef.current.delete(id);
        setToasts((prev) =>
          prev.map((t) => (t.id === id ? { ...t, entered: true } : t))
        );
      }, 20);
      enterTimersRef.current.set(id, enterTimer);

      if (duration > 0) {
        const timer = setTimeout(() => {
          dismissTimersRef.current.delete(id);
          dismiss(id);
        }, duration);
        dismissTimersRef.current.set(id, timer);
      }

      return id;
    },
    [dismiss]
  );

  useEffect(() => {
    const dismissTimers = dismissTimersRef.current;
    const removeTimers = removeTimersRef.current;
    const enterTimers = enterTimersRef.current;
    return () => {
      dismissTimers.forEach((t) => clearTimeout(t));
      dismissTimers.clear();
      removeTimers.forEach((t) => clearTimeout(t));
      removeTimers.clear();
      enterTimers.forEach((t) => clearTimeout(t));
      enterTimers.clear();
    };
  }, []);

  const api = useMemo<ToastApi>(() => ({ push, dismiss }), [push, dismiss]);

  return (
    <ToastContext.Provider value={api}>
      {children}
      <div
        className={styles.container}
        aria-live="polite"
        role="status"
      >
        {toasts.map((t) => {
          const classes = [styles.toast, kindClass(t.kind)];
          if (t.entered && !t.leaving) classes.push(styles.enter);
          if (t.leaving) classes.push(styles.leave);
          return (
            <article
              key={t.id}
              className={classes.join(" ")}
              role={t.kind === "error" ? "alert" : undefined}
            >
              <span className={`${styles.icon} ${iconClass(t.kind)}`}>
                {iconFor(t.kind)}
              </span>
              <div className={styles.body}>
                <div className={styles.title}>{t.title}</div>
                {t.description ? (
                  <div className={styles.description}>{t.description}</div>
                ) : null}
              </div>
              <button
                type="button"
                className={styles.close}
                aria-label="Dismiss notification"
                title="Dismiss"
                onClick={() => dismiss(t.id)}
              >
                <CloseIcon />
              </button>
            </article>
          );
        })}
      </div>
    </ToastContext.Provider>
  );
}

export default ToastProvider;
