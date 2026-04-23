"use client";

import type { ChangeEvent } from "react";
import type { FeatureRecord, RepoConfig } from "../lib/types";
import { cx } from "../lib/utils";
import Badge from "./Badge";
import Button from "./Button";
import styles from "./WorkspaceDetails.module.css";

export interface WorkspaceDetailsProps {
  feature: FeatureRecord | null;
  addableRepos: RepoConfig[];
  addRepoKey: string;
  onAddRepoKeyChange: (v: string) => void;
  onAttachRepo: () => void | Promise<void>;
  busy?: boolean;
}

export function WorkspaceDetails({
  feature,
  addableRepos,
  addRepoKey,
  onAddRepoKeyChange,
  onAttachRepo,
  busy = false
}: WorkspaceDetailsProps) {
  return (
    <section className={styles.card} aria-labelledby="workspace-details-title">
      <h2 id="workspace-details-title" className={styles.title}>
        Workspace details
      </h2>

      {!feature ? (
        <p className={styles.empty}>
          Select a workspace from the table to see its repos, paths, and session.
        </p>
      ) : (
        <>
          <dl className={styles.kvList}>
            <dt className={styles.kvLabel}>Workspace</dt>
            <dd className={cx(styles.kvValue, styles.kvBold)}>{feature.feature_name}</dd>

            <dt className={styles.kvLabel}>Root</dt>
            <dd className={cx(styles.kvValue, styles.kvMonoTiny)}>{feature.root_tmp_path}</dd>

            <dt className={styles.kvLabel}>Tmux session</dt>
            <dd className={styles.kvValue}>
              <code className={styles.codeBlock}>
                {feature.tmux_session_name || "—"}
              </code>
            </dd>

            <dt className={styles.kvLabel}>Provider</dt>
            <dd className={styles.kvValue}>{feature.session_provider ?? "claude"}</dd>

            <dt className={styles.kvLabel}>Launch cmd</dt>
            <dd className={cx(styles.kvValue, styles.kvMono)}>
              {feature.session_launch_cmd ?? feature.claude_launch_cmd ?? "—"}
            </dd>
          </dl>

          <div className={styles.attachSection}>
            <span className={styles.sectionLabel} id="attach-repo-label">
              Attach repository
            </span>
            {addableRepos.length === 0 ? (
              <p className={styles.empty}>All registered repos are already attached.</p>
            ) : (
              <div className={styles.attachRow}>
                <select
                  aria-labelledby="attach-repo-label"
                  className={styles.select}
                  value={addRepoKey}
                  onChange={(e: ChangeEvent<HTMLSelectElement>) =>
                    onAddRepoKeyChange(e.target.value)
                  }
                  disabled={busy}
                >
                  {addableRepos.map((repo) => (
                    <option key={repo.key} value={repo.key}>
                      {repo.key}
                    </option>
                  ))}
                </select>
                <Button
                  type="button"
                  variant="primary"
                  size="md"
                  onClick={() => void onAttachRepo()}
                  disabled={busy || addRepoKey.length === 0}
                >
                  Attach
                </Button>
              </div>
            )}
          </div>

          {feature.repos.length > 0 ? (
            <ul className={styles.repoList}>
              {feature.repos.map((repo) => (
                <li key={repo.repo_key} className={styles.repoRow}>
                  <Badge variant="accent" size="sm">
                    {repo.repo_key}
                  </Badge>
                  <code className={styles.repoPath} title={repo.worktree_path}>
                    {repo.worktree_path}
                  </code>
                  <Badge variant="muted" size="sm">
                    {repo.branch_name}
                  </Badge>
                </li>
              ))}
            </ul>
          ) : null}
        </>
      )}
    </section>
  );
}

export default WorkspaceDetails;
