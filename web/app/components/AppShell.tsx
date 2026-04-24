"use client";

import type { ReactNode } from "react";
import type { GitHubStatus } from "../lib/types";
import { cx } from "../lib/utils";
import { ConnectionBadge } from "./ConnectionBadge";
import styles from "./AppShell.module.css";

export interface AppShellProps {
  statusText: string;
  statusBusy?: boolean;
  ghStatus: GitHubStatus | null;
  ghStatusLoading: boolean;
  children: ReactNode;
}

export function AppShell({
  statusText,
  statusBusy = false,
  ghStatus,
  ghStatusLoading,
  children
}: AppShellProps) {
  return (
    <main className={styles.page}>
      <header className={styles.hero}>
        <div className={styles.heroLeft}>
          <span className={styles.kicker}>Worktree Control Plane</span>
          <h1 className={styles.title}>Branch Workspaces</h1>
          <p className={styles.subtitle}>
            Pick repos from GitHub, spin up isolated worktree workspaces, launch Claude or Codex in
            tmux.
          </p>
        </div>
        <div className={styles.heroRight}>
          <span
            className={cx(styles.statusPill, statusBusy && styles.statusPillBusy)}
            role="status"
            aria-live="polite"
          >
            <span className={cx(styles.statusDot, statusBusy && styles.statusDotBusy)} aria-hidden="true" />
            <span className={styles.statusText}>{statusText}</span>
          </span>
          <ConnectionBadge status={ghStatus} loading={ghStatusLoading} />
        </div>
      </header>
      <div className={styles.body}>{children}</div>
    </main>
  );
}

export default AppShell;
