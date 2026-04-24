"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import type { InspectInfo } from "../lib/types";
import IconButton from "./IconButton";
import styles from "./InspectPanel.module.css";

export interface InspectPanelProps {
  info: InspectInfo | null;
}

function CopyIcon(): ReactNode {
  return (
    <svg
      width="14"
      height="14"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <rect x="9" y="9" width="11" height="11" rx="2" />
      <path d="M5 15V6a2 2 0 0 1 2-2h9" />
    </svg>
  );
}

export function InspectPanel({ info }: InspectPanelProps) {
  const [copied, setCopied] = useState<boolean>(false);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const clearTimer = useCallback(() => {
    if (timerRef.current !== null) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }
  }, []);

  useEffect(() => {
    return () => {
      clearTimer();
    };
  }, [clearTimer]);

  const handleCopy = useCallback(async () => {
    if (!info) return;
    try {
      await navigator.clipboard.writeText(info.attach_command);
      setCopied(true);
      clearTimer();
      timerRef.current = setTimeout(() => {
        setCopied(false);
        timerRef.current = null;
      }, 1500);
    } catch {
      // Clipboard API may fail (e.g. insecure context); silently ignore.
    }
  }, [info, clearTimer]);

  return (
    <section className={styles.card} aria-labelledby="inspect-panel-title">
      <h2 id="inspect-panel-title" className={styles.title}>
        Inspect
      </h2>

      {!info ? (
        <p className={styles.empty}>
          Click Inspect on a workspace to get a tmux attach command.
        </p>
      ) : (
        <>
          <dl className={styles.kvList}>
            <dt className={styles.kvLabel}>Workspace</dt>
            <dd className={styles.kvValue}>{info.feature_name}</dd>

            <dt className={styles.kvLabel}>Session</dt>
            <dd className={`${styles.kvValue} ${styles.kvMono}`}>{info.tmux_session}</dd>

            <dt className={styles.kvLabel}>Root</dt>
            <dd className={`${styles.kvValue} ${styles.kvMono}`}>{info.root_tmp_path}</dd>
          </dl>

          <div className={styles.attachSection}>
            <span className={styles.sectionLabel}>Copy attach command</span>
            <div className={styles.attachRow}>
              <pre className={styles.commandBlock}>
                <code>{info.attach_command}</code>
              </pre>
              <span className={styles.copyBtnWrap}>
                {copied ? (
                  <span className={styles.copiedChip} role="status" aria-live="polite">
                    Copied!
                  </span>
                ) : null}
                <IconButton
                  label="Copy attach command"
                  icon={<CopyIcon />}
                  variant="subtle"
                  size="md"
                  onClick={() => void handleCopy()}
                />
              </span>
            </div>
          </div>
        </>
      )}
    </section>
  );
}

export default InspectPanel;
