"use client";

import {
  useCallback,
  useEffect,
  useId,
  useRef,
  type ChangeEvent,
  type FormEvent,
  type MouseEvent,
} from "react";
import type { ImportDraft } from "../lib/types";
import Button from "./Button";
import IconButton from "./IconButton";
import styles from "./ImportDialog.module.css";

export interface ImportDialogProps {
  open: boolean;
  draft: ImportDraft | null;
  onChange: (next: ImportDraft) => void;
  onSubmit: () => void | Promise<void>;
  onCancel: () => void;
  cloneRoot?: string;
  busy?: boolean;
  error?: string | null;
}

function CloseIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M4 4l8 8M12 4l-8 8" />
    </svg>
  );
}

function AlertIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <circle cx="8" cy="8" r="6.25" />
      <path d="M8 4.75v3.75" />
      <path d="M8 11.25h.005" />
    </svg>
  );
}

export function ImportDialog({
  open,
  draft,
  onChange,
  onSubmit,
  onCancel,
  cloneRoot,
  busy = false,
  error = null,
}: ImportDialogProps) {
  const titleId = useId();
  const keyInputRef = useRef<HTMLInputElement | null>(null);

  const handleEscape = useCallback(
    (event: KeyboardEvent) => {
      if (event.key === "Escape" && !busy) {
        event.stopPropagation();
        onCancel();
      }
    },
    [busy, onCancel]
  );

  useEffect(() => {
    if (!open) {
      return;
    }
    document.addEventListener("keydown", handleEscape);
    return () => {
      document.removeEventListener("keydown", handleEscape);
    };
  }, [open, handleEscape]);

  useEffect(() => {
    if (open && draft) {
      const frame = window.requestAnimationFrame(() => {
        keyInputRef.current?.focus();
        keyInputRef.current?.select();
      });
      return () => {
        window.cancelAnimationFrame(frame);
      };
    }
    return;
  }, [open, draft]);

  if (!open || !draft) {
    return null;
  }

  const updateField = <K extends keyof ImportDraft>(field: K, value: ImportDraft[K]) => {
    onChange({ ...draft, [field]: value });
  };

  const handleBackdropClick = (event: MouseEvent<HTMLDivElement>) => {
    if (event.target === event.currentTarget && !busy) {
      onCancel();
    }
  };

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!busy && draft.key.trim().length > 0) {
      void onSubmit();
    }
  };

  const clonePath = cloneRoot
    ? `${cloneRoot.replace(/\/+$/, "")}/${draft.repo.owner}/${draft.repo.name}`
    : `${draft.repo.owner}/${draft.repo.name}`;

  const disableSubmit = busy || draft.key.trim().length === 0;

  return (
    <div
      className={styles.backdrop}
      onClick={handleBackdropClick}
      data-busy={busy ? "true" : undefined}
    >
      <div
        className={styles.dialog}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
      >
        <div className={styles.header}>
          <div className={styles.headerMain}>
            <span className={styles.kicker}>Import repository</span>
            <h2 id={titleId} className={styles.title}>
              {draft.repo.name_with_owner}
            </h2>
            <p className={styles.subtitle}>
              Will clone into <code>{clonePath}</code>
            </p>
          </div>
          <IconButton
            label="Close"
            icon={<CloseIcon />}
            variant="ghost"
            size="sm"
            onClick={onCancel}
            disabled={busy}
          />
        </div>

        <hr className={styles.divider} />

        <form className={styles.form} onSubmit={handleSubmit}>
          <div className={styles.field}>
            <label className={styles.label} htmlFor={`${titleId}-key`}>
              Registry key
            </label>
            <input
              id={`${titleId}-key`}
              ref={keyInputRef}
              className={styles.input}
              type="text"
              value={draft.key}
              onChange={(event: ChangeEvent<HTMLInputElement>) =>
                updateField("key", event.target.value)
              }
              disabled={busy}
              autoComplete="off"
              spellCheck={false}
            />
            <p className={styles.help}>
              Used as the <code>repo_key</code> when creating workspaces.
            </p>
          </div>

          <div className={styles.grid3}>
            <div className={styles.field}>
              <label className={styles.label} htmlFor={`${titleId}-pre`}>
                Pre-start script
              </label>
              <input
                id={`${titleId}-pre`}
                className={styles.input}
                type="text"
                value={draft.pre_start_script}
                onChange={(event: ChangeEvent<HTMLInputElement>) =>
                  updateField("pre_start_script", event.target.value)
                }
                placeholder="scripts/pre-start.sh"
                disabled={busy}
                autoComplete="off"
                spellCheck={false}
              />
            </div>
            <div className={styles.field}>
              <label className={styles.label} htmlFor={`${titleId}-run`}>
                Run script
              </label>
              <input
                id={`${titleId}-run`}
                className={styles.input}
                type="text"
                value={draft.run_script}
                onChange={(event: ChangeEvent<HTMLInputElement>) =>
                  updateField("run_script", event.target.value)
                }
                placeholder="scripts/run.sh"
                disabled={busy}
                autoComplete="off"
                spellCheck={false}
              />
            </div>
            <div className={styles.field}>
              <label className={styles.label} htmlFor={`${titleId}-readiness`}>
                Readiness check
              </label>
              <input
                id={`${titleId}-readiness`}
                className={styles.input}
                type="text"
                value={draft.readiness_check}
                onChange={(event: ChangeEvent<HTMLInputElement>) =>
                  updateField("readiness_check", event.target.value)
                }
                placeholder="scripts/readiness.sh"
                disabled={busy}
                autoComplete="off"
                spellCheck={false}
              />
            </div>
          </div>

          {error ? (
            <div className={styles.callout} role="alert">
              <span className={styles.calloutIcon}>
                <AlertIcon />
              </span>
              <span>{error}</span>
            </div>
          ) : null}

          <div className={styles.footer}>
            <Button variant="ghost" onClick={onCancel} disabled={busy} type="button">
              Cancel
            </Button>
            <Button variant="primary" type="submit" disabled={disableSubmit}>
              {busy ? "Cloning…" : "Clone & register"}
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}

export default ImportDialog;
