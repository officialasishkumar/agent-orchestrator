"use client";

import type { FormEvent, KeyboardEvent } from "react";
import type { RepoConfig } from "../lib/types";
import { branchNameFromWorkspaceName, cx } from "../lib/utils";
import Badge from "./Badge";
import Button from "./Button";
import IconButton from "./IconButton";
import styles from "./CreateWorkspaceCard.module.css";

export interface CreateWorkspaceCardProps {
  featureName: string;
  onFeatureNameChange: (v: string) => void;
  provider: string;
  onProviderChange: (v: string) => void;
  repos: RepoConfig[];
  selectedKeys: string[];
  onToggleKey: (key: string) => void;
  onRemoveKey: (key: string) => void;
  onSubmit: () => void | Promise<void>;
  busy?: boolean;
}

const PROVIDER_OPTIONS: Array<{ value: string; label: string }> = [
  { value: "claude", label: "Claude" },
  { value: "codex", label: "Codex" }
];

function CloseIcon() {
  return (
    <svg
      width="14"
      height="14"
      viewBox="0 0 14 14"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M3 3l8 8M11 3l-8 8" />
    </svg>
  );
}

export function CreateWorkspaceCard({
  featureName,
  onFeatureNameChange,
  provider,
  onProviderChange,
  repos,
  selectedKeys,
  onToggleKey,
  onRemoveKey,
  onSubmit,
  busy = false
}: CreateWorkspaceCardProps) {
  const trimmedName = featureName.trim();
  const branchPreview = branchNameFromWorkspaceName(featureName);
  const selectedSet = new Set(selectedKeys);
  const disabled = busy || selectedKeys.length === 0 || trimmedName.length === 0;

  const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!busy && !disabled) {
      void onSubmit();
    }
  };

  const handleProviderKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    e.preventDefault();
    const currentIndex = PROVIDER_OPTIONS.findIndex((p) => p.value === provider);
    const resolved = currentIndex === -1 ? 0 : currentIndex;
    const delta = e.key === "ArrowRight" ? 1 : -1;
    const nextIndex =
      (resolved + delta + PROVIDER_OPTIONS.length) % PROVIDER_OPTIONS.length;
    onProviderChange(PROVIDER_OPTIONS[nextIndex].value);
  };

  return (
    <section className={styles.card} aria-labelledby="create-workspace-title">
      <header className={styles.header}>
        <div className={styles.headerText}>
          <h2 id="create-workspace-title" className={styles.title}>
            Create Workspace
          </h2>
          <p className={styles.subtitle}>Branch + worktree + tmux session</p>
        </div>
        <div className={styles.headerBadge}>
          <Badge variant="accent" size="sm">
            {selectedKeys.length} selected
          </Badge>
        </div>
      </header>

      <form className={styles.form} onSubmit={handleSubmit} noValidate>
        <div className={styles.field}>
          <label className={styles.label} htmlFor="cw-feature-name">
            Workspace name
          </label>
          <input
            id="cw-feature-name"
            className={styles.input}
            type="text"
            placeholder="feat/save-report-with-pr"
            value={featureName}
            onChange={(e) => onFeatureNameChange(e.target.value)}
            autoComplete="off"
            spellCheck={false}
            disabled={busy}
          />
          {trimmedName.length > 0 ? (
            <p className={styles.previewLine}>
              Branch: <code className={styles.previewCode}>{branchPreview}</code>
            </p>
          ) : null}
        </div>

        <div className={styles.field}>
          <span className={styles.label} id="cw-provider-label">
            Session provider
          </span>
          <div
            className={styles.segmented}
            role="radiogroup"
            aria-label="Session provider"
            aria-labelledby="cw-provider-label"
          >
            {PROVIDER_OPTIONS.map((option) => {
              const active = option.value === provider;
              return (
                <button
                  key={option.value}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  tabIndex={active ? 0 : -1}
                  className={cx(
                    styles.segment,
                    active ? styles.segmentActive : styles.segmentInactive
                  )}
                  onClick={() => onProviderChange(option.value)}
                  onKeyDown={handleProviderKeyDown}
                  disabled={busy}
                >
                  {option.label}
                </button>
              );
            })}
          </div>
        </div>

        <div className={styles.field}>
          <span className={styles.label} id="cw-repos-label">
            Repositories
          </span>
          {repos.length === 0 ? (
            <div className={styles.empty} role="note" aria-labelledby="cw-repos-label">
              Import a repo from GitHub or link a local one above to get started.
            </div>
          ) : (
            <div
              className={styles.repoList}
              role="group"
              aria-labelledby="cw-repos-label"
            >
              {repos.map((repo) => {
                const selected = selectedSet.has(repo.key);
                const ownerLabel =
                  repo.github_owner && repo.github_name
                    ? `${repo.github_owner}/${repo.github_name}`
                    : null;
                const inputId = `cw-repo-${repo.key}`;
                return (
                  <label
                    key={repo.key}
                    htmlFor={inputId}
                    className={cx(
                      styles.repoRow,
                      selected ? styles.repoRowChecked : undefined
                    )}
                  >
                    <input
                      id={inputId}
                      type="checkbox"
                      className={styles.checkbox}
                      checked={selected}
                      onChange={() => onToggleKey(repo.key)}
                      disabled={busy}
                    />
                    <div className={styles.repoInfo}>
                      <div className={styles.repoTitleRow}>
                        <span className={styles.repoKey}>{repo.key}</span>
                        {ownerLabel ? (
                          <Badge variant="accent" size="sm">
                            {ownerLabel}
                          </Badge>
                        ) : null}
                      </div>
                      <span
                        className={styles.repoPath}
                        title={repo.path}
                      >
                        {repo.path}
                      </span>
                    </div>
                    <div className={styles.repoAction}>
                      <IconButton
                        label={`Remove ${repo.key}`}
                        icon={<CloseIcon />}
                        variant="ghost"
                        size="sm"
                        onClick={(e) => {
                          e.preventDefault();
                          e.stopPropagation();
                          onRemoveKey(repo.key);
                        }}
                        disabled={busy}
                      />
                    </div>
                  </label>
                );
              })}
            </div>
          )}
        </div>

        <div className={styles.actions}>
          <Button
            type="submit"
            variant="primary"
            size="md"
            disabled={disabled}
            className={styles.submit}
          >
            {busy ? "Creating…" : "Create workspace"}
          </Button>
        </div>
      </form>
    </section>
  );
}

export default CreateWorkspaceCard;
