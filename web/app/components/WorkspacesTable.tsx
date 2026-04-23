"use client";

import Link from "next/link";
import type { FeatureRecord } from "../lib/types";
import { cx } from "../lib/utils";
import Badge from "./Badge";
import Button from "./Button";
import IconButton from "./IconButton";
import styles from "./WorkspacesTable.module.css";

export interface WorkspacesTableProps {
  features: FeatureRecord[];
  openHref: (featureName: string) => string;
  onViewDetails: (featureName: string) => void;
  onInspect: (featureName: string) => void;
  onDelete: (featureName: string) => void;
  onRefresh?: () => void;
  busy?: boolean;
}

function RefreshIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M21 12a9 9 0 1 1-3.35-6.99" />
      <polyline points="21 4 21 10 15 10" />
    </svg>
  );
}

function GhostIcon() {
  return (
    <svg
      width="40"
      height="40"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M5 21v-9a7 7 0 0 1 14 0v9l-2.5-2-2.5 2-2-2-2 2-2.5-2L5 21z" />
      <circle cx="9.5" cy="11" r="0.9" fill="currentColor" />
      <circle cx="14.5" cy="11" r="0.9" fill="currentColor" />
    </svg>
  );
}

export function WorkspacesTable({
  features,
  openHref,
  onViewDetails,
  onInspect,
  onDelete,
  onRefresh,
  busy = false
}: WorkspacesTableProps) {
  const isEmpty = features.length === 0;

  return (
    <section className={styles.panel} aria-labelledby="workspaces-heading">
      <header className={styles.header}>
        <div className={styles.headerText}>
          <h2 id="workspaces-heading" className={styles.title}>
            Workspaces
          </h2>
          <p className={styles.subtitle}>Tmux-backed branch worktrees</p>
        </div>
        {onRefresh ? (
          <IconButton
            label="Refresh"
            variant="subtle"
            size="sm"
            icon={<RefreshIcon />}
            onClick={onRefresh}
            disabled={busy}
            className={cx(busy && styles.spinning)}
          />
        ) : null}
      </header>

      {isEmpty ? (
        <div className={styles.empty} role="status">
          <span className={styles.emptyIcon}>
            <GhostIcon />
          </span>
          <p className={styles.emptyText}>
            No workspaces yet. Pick repos on the left and create one.
          </p>
        </div>
      ) : (
        <div className={styles.tableWrap}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th scope="col" className={styles.th}>
                  Name
                </th>
                <th scope="col" className={styles.th}>
                  Repos
                </th>
                <th scope="col" className={styles.th}>
                  Tmux
                </th>
                <th scope="col" className={cx(styles.th, styles.thActions)}>
                  Actions
                </th>
              </tr>
            </thead>
            <tbody>
              {features.map((feature) => {
                const provider = (feature.session_provider ?? "claude").toUpperCase();
                const tmux = feature.tmux_session_name || "—";
                return (
                  <tr key={feature.feature_name} className={styles.row}>
                    <td className={styles.td}>
                      <div className={styles.name}>{feature.feature_name}</div>
                      <div className={styles.provider}>{provider}</div>
                    </td>
                    <td className={styles.td}>
                      <div className={styles.repos}>
                        {feature.repos.map((repo) => (
                          <Badge
                            key={`${feature.feature_name}:${repo.repo_key}`}
                            variant="muted"
                            size="sm"
                          >
                            {repo.repo_key}
                          </Badge>
                        ))}
                      </div>
                    </td>
                    <td className={styles.td}>
                      <code className={styles.tmux} title={tmux}>
                        {tmux}
                      </code>
                    </td>
                    <td className={cx(styles.td, styles.tdActions)}>
                      <div className={styles.actions}>
                        <Link
                          href={openHref(feature.feature_name)}
                          className={styles.openLink}
                        >
                          <span className={styles.openLabel}>Open</span>
                        </Link>
                        <Button
                          variant="subtle"
                          size="sm"
                          onClick={() => onViewDetails(feature.feature_name)}
                        >
                          Details
                        </Button>
                        <Button
                          variant="subtle"
                          size="sm"
                          onClick={() => onInspect(feature.feature_name)}
                        >
                          Inspect
                        </Button>
                        <Button
                          variant="danger"
                          size="sm"
                          onClick={() => onDelete(feature.feature_name)}
                        >
                          Delete
                        </Button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export default WorkspacesTable;
