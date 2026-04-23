"use client";

import type { GitHubRepoView } from "../lib/types";
import RepoCard from "./RepoCard";
import styles from "./RepoGrid.module.css";

export interface RepoGridProps {
  repos: GitHubRepoView[];
  loading?: boolean;
  error?: string | null;
  onImport: (repo: GitHubRepoView) => void;
  onUnlink?: (registryKey: string) => void;
  busy?: boolean;
  emptyMessage?: string;
  skeletonCount?: number;
}

export function RepoGrid({
  repos,
  loading = false,
  error = null,
  onImport,
  onUnlink,
  busy = false,
  emptyMessage,
  skeletonCount = 6,
}: RepoGridProps) {
  if (loading && repos.length === 0) {
    return (
      <div className={styles.root}>
        {Array.from({ length: skeletonCount }).map((_, idx) => (
          <div
            key={`skeleton-${idx}`}
            className={styles.skeleton}
            aria-hidden="true"
          >
            <div className={`${styles.line} ${styles.lineA}`} />
            <div className={`${styles.line} ${styles.lineB}`} />
            <div className={`${styles.line} ${styles.lineC}`} />
          </div>
        ))}
      </div>
    );
  }

  if (error) {
    return (
      <div className={styles.root}>
        <div
          className={`${styles.callout} ${styles.calloutError}`}
          role="alert"
        >
          <span
            className={`${styles.calloutIcon} ${styles.calloutIconError}`}
            aria-hidden="true"
          >
            <svg
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <circle cx="12" cy="12" r="10" />
              <line x1="12" y1="8" x2="12" y2="13" />
              <line x1="12" y1="16.5" x2="12" y2="16.5" />
            </svg>
          </span>
          <span className={styles.calloutText}>{error}</span>
        </div>
      </div>
    );
  }

  if (repos.length === 0) {
    return (
      <div className={styles.root}>
        <div className={styles.callout} role="status">
          <span className={styles.calloutIcon} aria-hidden="true">
            <svg
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
            </svg>
          </span>
          <span className={styles.calloutText}>
            {emptyMessage ?? "No repositories match your filters."}
          </span>
        </div>
      </div>
    );
  }

  return (
    <div className={styles.root}>
      {repos.map((r) => (
        <RepoCard
          key={r.name_with_owner}
          repo={r}
          onImport={onImport}
          onUnlink={onUnlink}
          busy={busy}
        />
      ))}
    </div>
  );
}

export default RepoGrid;
