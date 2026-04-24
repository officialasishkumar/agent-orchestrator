"use client";

import type { ButtonHTMLAttributes, ReactNode } from "react";
import { cx } from "../lib/utils";
import styles from "./Button.module.css";

export interface ButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, "children"> {
  variant?: "primary" | "subtle" | "danger" | "ghost";
  size?: "sm" | "md";
  leadingIcon?: ReactNode;
  trailingIcon?: ReactNode;
  children?: ReactNode;
}

export function Button({
  variant = "subtle",
  size = "md",
  leadingIcon,
  trailingIcon,
  children,
  className,
  type,
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type ?? "button"}
      className={cx(
        styles.btn,
        styles[`v_${variant}`],
        styles[`s_${size}`],
        className
      )}
      {...rest}
    >
      {leadingIcon ? <span className={styles.icon}>{leadingIcon}</span> : null}
      {children ? <span className={styles.label}>{children}</span> : null}
      {trailingIcon ? <span className={styles.icon}>{trailingIcon}</span> : null}
    </button>
  );
}

export default Button;
