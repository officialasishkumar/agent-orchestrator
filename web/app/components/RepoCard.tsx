"use client";

import type { ReactNode } from "react";
import type { GitHubRepoView } from "../lib/types";
import { formatStarCount, languageColor, relativeTime } from "../lib/utils";
import Badge from "./Badge";
import Button from "./Button";
import styles from "./RepoCard.module.css";

export interface RepoCardProps {
  repo: GitHubRepoView;
  onImport: (repo: GitHubRepoView) => void;
  onUnlink?: (registryKey: string) => void;
  busy?: boolean;
}

function LockIcon(): ReactNode {
  return (
    <svg
      width="12"
      height="12"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <rect x="3" y="7" width="10" height="7" rx="1.5" />
      <path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2" />
    </svg>
  );
}

function GlobeIcon(): ReactNode {
  return (
    <svg
      width="12"
      height="12"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <circle cx="8" cy="8" r="6" />
      <path d="M2 8h12" />
      <path d="M8 2c2 2.2 2 9.8 0 12" />
      <path d="M8 2c-2 2.2-2 9.8 0 12" />
    </svg>
  );
}

function StarIcon(): ReactNode {
  return (
    <svg
      width="12"
      height="12"
      viewBox="0 0 16 16"
      fill="currentColor"
      aria-hidden="true"
    >
      <path d="M8 1.6l2.06 4.17 4.6.67-3.33 3.25.79 4.58L8 12.11l-4.12 2.16.79-4.58L1.34 6.44l4.6-.67L8 1.6z" />
    </svg>
  );
}

function CheckIcon(): ReactNode {
  return (
    <svg
      width="10"
      height="10"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M3 8.5l3.2 3.2L13 4.8" />
    </svg>
  );
}

export function RepoCard({ repo, onImport, onUnlink, busy }: RepoCardProps) {
  const lang = repo.language;
  const dotColor = languageColor(lang);
  const timestamp = repo.pushed_at || repo.updated_at;

  return (
    <article className={styles.card}>
      <header className={styles.header}>
        <div className={styles.avatarWrap} aria-hidden="true">
          {repo.owner_avatar ? (
            <img
              className={styles.avatar}
              src={repo.owner_avatar}
              alt=""
              loading="lazy"
            />
          ) : (
            <span className={styles.avatarFallback}>
              {repo.owner.charAt(0).toUpperCase()}
            </span>
          )}
        </div>

        <div className={styles.titles}>
          <a
            className={styles.titleLink}
            href={repo.html_url}
            target="_blank"
            rel="noreferrer"
          >
            <span className={styles.owner}>{repo.owner}/</span>
            <strong className={styles.name}>{repo.name}</strong>
          </a>

          <div className={styles.badgeRow}>
            <Badge
              variant={repo.private ? "private" : "public"}
              leading={repo.private ? <LockIcon /> : <GlobeIcon />}
            >
              {repo.private ? "Private" : "Public"}
            </Badge>
            {repo.fork ? <Badge variant="muted">Fork</Badge> : null}
            {repo.archived ? <Badge variant="muted">Archived</Badge> : null}
            {repo.already_imported && repo.registry_key ? (
              <Badge variant="imported" leading={<CheckIcon />}>
                Imported as {repo.registry_key}
              </Badge>
            ) : null}
          </div>
        </div>

        <div className={styles.action}>
          {repo.already_imported && repo.registry_key ? (
            <Button
              variant="subtle"
              size="sm"
              onClick={() => onUnlink?.(repo.registry_key as string)}
              disabled={busy}
            >
              Unlink
            </Button>
          ) : (
            <Button
              variant="primary"
              size="sm"
              onClick={() => onImport(repo)}
              disabled={busy}
            >
              Import
            </Button>
          )}
        </div>
      </header>

      {repo.description ? (
        <p className={styles.description}>{repo.description}</p>
      ) : null}

      <div className={styles.meta}>
        {lang ? (
          <span className={styles.metaItem}>
            <span
              className={styles.langDot}
              style={dotColor ? { background: dotColor } : undefined}
              aria-hidden="true"
            />
            <span>{lang}</span>
          </span>
        ) : null}
        <span className={styles.metaItem}>
          <StarIcon />
          <span>{formatStarCount(repo.stars)}</span>
        </span>
        {timestamp ? (
          <span className={styles.metaItem}>
            <span>Updated {relativeTime(timestamp)}</span>
          </span>
        ) : null}
      </div>
    </article>
  );
}

export default RepoCard;
