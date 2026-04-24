"use client";

import type { GitHubStatus } from "../lib/types";
import { cx } from "../lib/utils";
import styles from "./ConnectionBadge.module.css";

export interface ConnectionBadgeProps {
  status: GitHubStatus | null;
  loading: boolean;
}

function Spinner() {
  return (
    <svg
      className={styles.spinner}
      width="12"
      height="12"
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="9" stroke="currentColor" strokeOpacity="0.25" strokeWidth="3" />
      <path
        d="M21 12a9 9 0 0 0-9-9"
        stroke="currentColor"
        strokeWidth="3"
        strokeLinecap="round"
      />
    </svg>
  );
}

function GitHubMark() {
  return (
    <svg
      width="14"
      height="14"
      viewBox="0 0 16 16"
      fill="currentColor"
      aria-hidden="true"
    >
      <path d="M8 .198C3.58.198 0 3.78 0 8.2c0 3.537 2.292 6.534 5.47 7.59.4.074.547-.173.547-.385 0-.19-.007-.693-.01-1.36-2.225.483-2.695-1.072-2.695-1.072-.364-.926-.89-1.173-.89-1.173-.726-.497.056-.486.056-.486.803.057 1.227.825 1.227.825.714 1.224 1.873.87 2.33.665.072-.517.279-.87.508-1.07-1.777-.201-3.644-.888-3.644-3.951 0-.873.312-1.587.823-2.147-.082-.203-.357-1.015.079-2.117 0 0 .67-.215 2.2.82a7.67 7.67 0 0 1 2.003-.269c.68.003 1.364.092 2.004.269 1.527-1.035 2.196-.82 2.196-.82.437 1.102.162 1.914.08 2.117.513.56.82 1.274.82 2.147 0 3.071-1.87 3.747-3.652 3.944.287.247.543.735.543 1.48 0 1.068-.01 1.93-.01 2.193 0 .213.144.462.55.383A8.001 8.001 0 0 0 16 8.199C16 3.78 12.418.198 8 .198Z" />
    </svg>
  );
}

export function ConnectionBadge({ status, loading }: ConnectionBadgeProps) {
  if (loading || status == null) {
    return (
      <span className={cx(styles.pill, styles.v_muted)} role="status" aria-live="polite">
        <Spinner />
        <span className={styles.text}>Checking GitHub…</span>
      </span>
    );
  }

  if (status.installed === false) {
    return (
      <span className={cx(styles.pill, styles.v_warn)} role="status">
        <GitHubMark />
        <span className={styles.text}>gh CLI not installed</span>
      </span>
    );
  }

  if (!status.authenticated) {
    return (
      <span className={cx(styles.pill, styles.v_warn)} role="status">
        <GitHubMark />
        <span className={styles.text}>gh not signed in</span>
      </span>
    );
  }

  const login = status.user?.login ?? "unknown";
  const avatar = status.user?.avatar_url;
  const orgCount = status.orgs?.length ?? 0;

  return (
    <span className={cx(styles.pill, styles.v_ok)} role="status">
      <GitHubMark />
      {avatar ? <img className={styles.avatar} src={avatar} alt="" width={20} height={20} /> : null}
      <span className={styles.text}>@{login}</span>
      {orgCount > 0 ? (
        <span className={styles.orgs}>
          <span aria-hidden="true" className={styles.dot}>
            ·
          </span>
          {orgCount} {orgCount === 1 ? "org" : "orgs"}
        </span>
      ) : null}
    </span>
  );
}

export default ConnectionBadge;
