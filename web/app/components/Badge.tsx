"use client";

import type { ReactNode } from "react";
import { cx } from "../lib/utils";
import styles from "./Badge.module.css";

export interface BadgeProps {
  variant?: "muted" | "accent" | "private" | "public" | "imported" | "success" | "danger";
  size?: "sm" | "md";
  leading?: ReactNode;
  children: ReactNode;
  className?: string;
}

export function Badge({
  variant = "muted",
  size = "sm",
  leading,
  children,
  className
}: BadgeProps) {
  return (
    <span
      className={cx(
        styles.badge,
        styles[`v_${variant}`],
        styles[`s_${size}`],
        className
      )}
    >
      {leading ? <span className={styles.leading}>{leading}</span> : null}
      <span className={styles.label}>{children}</span>
    </span>
  );
}

export default Badge;
