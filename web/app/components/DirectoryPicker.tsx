"use client";

import { useEffect, useId, useMemo } from "react";
import type { DirectoryListing } from "../lib/types";
import { Button } from "./Button";
import { IconButton } from "./IconButton";
import styles from "./DirectoryPicker.module.css";

export interface DirectoryPickerProps {
  open: boolean;
  listing: DirectoryListing | null;
  search: string;
  showHidden: boolean;
  loading: boolean;
  error: string | null;
  onNavigate: (path?: string) => void;
  onSearchChange: (v: string) => void;
  onToggleHidden: () => void;
  onChoose: (path: string) => void;
  onClose: () => void;
}

/**
 * Inline SVGs are kept small and use `currentColor` so parents control color.
 */
function CloseIcon() {
  return (
    <svg
      aria-hidden="true"
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M18 6 6 18" />
      <path d="m6 6 12 12" />
    </svg>
  );
}

function HomeIcon() {
  return (
    <svg
      aria-hidden="true"
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
      <polyline points="9 22 9 12 15 12 15 22" />
    </svg>
  );
}

function ArrowUpIcon() {
  return (
    <svg
      aria-hidden="true"
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M12 19V5" />
      <path d="m5 12 7-7 7 7" />
    </svg>
  );
}

function FolderIcon() {
  return (
    <svg
      aria-hidden="true"
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M20 20H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2Z" />
    </svg>
  );
}

export function DirectoryPicker({
  open,
  listing,
  search,
  showHidden,
  loading,
  error,
  onNavigate,
  onSearchChange,
  onToggleHidden,
  onChoose,
  onClose
}: DirectoryPickerProps) {
  const titleId = useId();

  // Close on Escape. Always enabled — close is allowed even while loading.
  useEffect(() => {
    if (!open) return;
    function handleKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.stopPropagation();
        onClose();
      }
    }
    window.addEventListener("keydown", handleKey);
    return () => window.removeEventListener("keydown", handleKey);
  }, [open, onClose]);

  const filteredEntries = useMemo(() => {
    if (!listing) return [];
    const query = search.trim().toLowerCase();
    if (!query) return listing.entries;
    return listing.entries.filter((entry) => {
      const name = entry.name.toLowerCase();
      const path = entry.path.toLowerCase();
      return name.includes(query) || path.includes(query);
    });
  }, [listing, search]);

  if (!open) return null;

  const homePath = listing?.home_path ?? "";
  const parentPath = listing?.parent_path ?? null;
  const canGoHome = Boolean(homePath) && !loading;
  const canGoParent = Boolean(parentPath) && !loading;
  const canChoose = Boolean(listing) && !loading;

  function handleBackdropClick() {
    onClose();
  }

  // Stop clicks inside the dialog from bubbling up to the backdrop.
  function handleDialogClick(event: React.MouseEvent<HTMLDivElement>) {
    event.stopPropagation();
  }

  return (
    <div
      className={styles.backdrop}
      onClick={handleBackdropClick}
      role="presentation"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className={styles.dialog}
        onClick={handleDialogClick}
      >
        {/* 1. Head */}
        <div className={styles.head}>
          <div className={styles.headMain}>
            <span className={styles.kicker}>Select folder</span>
            <h2 id={titleId} className={styles.title}>
              Choose a directory
            </h2>
            <p className={styles.crumb}>{listing?.path || "—"}</p>
          </div>
          <IconButton
            label="Close"
            icon={<CloseIcon />}
            variant="ghost"
            onClick={onClose}
          />
        </div>

        {/* 2. Toolbar */}
        <div className={styles.toolbar}>
          <Button
            variant="subtle"
            size="sm"
            leadingIcon={<HomeIcon />}
            onClick={() => onNavigate(homePath || undefined)}
            disabled={!canGoHome}
          >
            Home
          </Button>
          <Button
            variant="subtle"
            size="sm"
            leadingIcon={<ArrowUpIcon />}
            onClick={() => onNavigate(parentPath ?? undefined)}
            disabled={!canGoParent}
          >
            Parent
          </Button>
          <span className={styles.spacer} />
          <Button
            variant="primary"
            size="sm"
            onClick={() => {
              if (listing) onChoose(listing.path);
            }}
            disabled={!canChoose}
          >
            Use this folder
          </Button>
        </div>

        {/* 3. Search row */}
        <div className={styles.searchRow}>
          <input
            type="text"
            className={styles.input}
            placeholder="Filter folders"
            value={search}
            onChange={(event) => onSearchChange(event.target.value)}
            aria-label="Filter folders"
          />
          <label className={styles.toggle}>
            <input
              type="checkbox"
              checked={showHidden}
              onChange={onToggleHidden}
            />
            <span>Show dot folders</span>
          </label>
        </div>

        {/* 4. Error */}
        {error ? <p className={styles.error}>{error}</p> : null}

        {/* 5. List */}
        <div className={styles.list}>
          {loading ? (
            <div className={styles.skeleton}>
              <div className={styles.skelRow} />
              <div className={styles.skelRow} />
              <div className={styles.skelRow} />
              <div className={styles.skelRow} />
            </div>
          ) : !listing || filteredEntries.length === 0 ? (
            <p className={styles.muted}>No folders found.</p>
          ) : (
            filteredEntries.map((entry) => (
              <button
                key={entry.path}
                type="button"
                className={styles.row}
                onClick={() => onNavigate(entry.path)}
              >
                <span className={styles.rowIcon} aria-hidden="true">
                  <FolderIcon />
                </span>
                <span className={styles.rowName}>{entry.name}</span>
                <span className={styles.rowPath}>{entry.path}</span>
              </button>
            ))
          )}
        </div>
      </div>
    </div>
  );
}

export default DirectoryPicker;
