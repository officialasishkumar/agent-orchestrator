"use client";

import type { MouseEvent } from "react";
import Button from "./Button";
import styles from "./LinkLocalDisclosure.module.css";

export interface LinkLocalValues {
  key: string;
  path: string;
  pre_start_script: string;
  run_script: string;
  readiness_check: string;
}

export interface LinkLocalDisclosureProps {
  values: LinkLocalValues;
  onChange: (next: LinkLocalValues) => void;
  onBrowse: () => void;
  onSubmit: () => void | Promise<void>;
  busy?: boolean;
  open?: boolean;
  onToggle?: (open: boolean) => void;
}

function ChevronIcon() {
  return (
    <svg
      className={styles.chevron}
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
      <polyline points="9 18 15 12 9 6" />
    </svg>
  );
}

function FolderIcon() {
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
      <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z" />
    </svg>
  );
}

export function LinkLocalDisclosure({
  values,
  onChange,
  onBrowse,
  onSubmit,
  busy = false,
  open,
  onToggle,
}: LinkLocalDisclosureProps) {
  const isControlled = typeof open === "boolean";

  const update = <K extends keyof LinkLocalValues>(key: K, value: LinkLocalValues[K]) => {
    onChange({ ...values, [key]: value });
  };

  const handleSummaryClick = (e: MouseEvent<HTMLElement>) => {
    if (isControlled) {
      e.preventDefault();
      onToggle?.(!open);
    }
  };

  const canSubmit = !busy && values.key.trim().length > 0 && values.path.trim().length > 0;

  const detailsProps = isControlled ? { open } : {};

  return (
    <details className={styles.details} {...detailsProps}>
      <summary className={styles.summary} onClick={handleSummaryClick}>
        <span className={styles.summaryLeft}>
          <ChevronIcon />
          <span>Link local repository</span>
        </span>
        <span className={styles.pill}>Advanced</span>
      </summary>
      <form
        className={styles.form}
        onSubmit={(e) => {
          e.preventDefault();
          if (canSubmit) {
            void onSubmit();
          }
        }}
      >
        <p className={styles.hint}>
          Use this when the repo lives outside GitHub, or it&apos;s already cloned locally and you
          don&apos;t want to duplicate it.
        </p>
        <div className={styles.gridTwo}>
          <label className={styles.field}>
            <span className={styles.label}>Key</span>
            <input
              className={styles.input}
              type="text"
              value={values.key}
              onChange={(e) => update("key", e.target.value)}
              placeholder="api"
              spellCheck={false}
              autoComplete="off"
            />
          </label>
          <label className={styles.field}>
            <span className={styles.label}>Path</span>
            <div className={styles.pathRow}>
              <input
                className={styles.input}
                type="text"
                value={values.path}
                onChange={(e) => update("path", e.target.value)}
                placeholder="/home/ashish/code/api"
                spellCheck={false}
                autoComplete="off"
              />
              <Button
                type="button"
                variant="subtle"
                onClick={onBrowse}
                leadingIcon={<FolderIcon />}
              >
                Browse
              </Button>
            </div>
          </label>
        </div>
        <div className={styles.gridThree}>
          <label className={styles.field}>
            <span className={styles.label}>Pre-start</span>
            <input
              className={styles.input}
              type="text"
              value={values.pre_start_script}
              onChange={(e) => update("pre_start_script", e.target.value)}
              placeholder="npm install"
              spellCheck={false}
              autoComplete="off"
            />
          </label>
          <label className={styles.field}>
            <span className={styles.label}>Run</span>
            <input
              className={styles.input}
              type="text"
              value={values.run_script}
              onChange={(e) => update("run_script", e.target.value)}
              placeholder="npm run dev"
              spellCheck={false}
              autoComplete="off"
            />
          </label>
          <label className={styles.field}>
            <span className={styles.label}>Readiness</span>
            <input
              className={styles.input}
              type="text"
              value={values.readiness_check}
              onChange={(e) => update("readiness_check", e.target.value)}
              placeholder="curl -fsS http://localhost:3000"
              spellCheck={false}
              autoComplete="off"
            />
          </label>
        </div>
        <div className={styles.actions}>
          <Button type="submit" variant="primary" disabled={!canSubmit}>
            {busy ? "Linking…" : "Link repository"}
          </Button>
        </div>
      </form>
    </details>
  );
}

export default LinkLocalDisclosure;
