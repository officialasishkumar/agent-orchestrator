"use client";

import type { ButtonHTMLAttributes, ReactNode } from "react";
import { cx } from "../lib/utils";
import styles from "./IconButton.module.css";

export interface IconButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, "children"> {
  label: string;
  icon: ReactNode;
  variant?: "subtle" | "ghost" | "danger";
  size?: "sm" | "md";
}

export function IconButton({
  label,
  icon,
  variant = "subtle",
  size = "md",
  className,
  type,
  ...rest
}: IconButtonProps) {
  return (
    <button
      type={type ?? "button"}
      aria-label={label}
      title={label}
      className={cx(
        styles.btn,
        styles[`v_${variant}`],
        styles[`s_${size}`],
        className
      )}
      {...rest}
    >
      <span className={styles.icon}>{icon}</span>
    </button>
  );
}

export default IconButton;
