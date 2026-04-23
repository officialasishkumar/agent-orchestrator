"use client";

import {
  useCallback,
  useEffect,
  useRef,
  type KeyboardEvent as ReactKeyboardEvent
} from "react";
import { cx } from "../lib/utils";
import styles from "./OwnerChips.module.css";

export interface OwnerOption {
  value: string;
  label: string;
  avatarUrl?: string;
  badge?: string | number;
}

export interface OwnerChipsProps {
  value: string;
  onChange: (next: string) => void;
  options: OwnerOption[];
  ariaLabel?: string;
}

export function OwnerChips({ value, onChange, options, ariaLabel }: OwnerChipsProps) {
  const listRef = useRef<HTMLDivElement | null>(null);
  const chipRefs = useRef<Array<HTMLButtonElement | null>>([]);

  useEffect(() => {
    chipRefs.current = chipRefs.current.slice(0, options.length);
  }, [options.length]);

  const focusChipAt = useCallback(
    (index: number) => {
      if (options.length === 0) return;
      const normalized = (index + options.length) % options.length;
      const target = chipRefs.current[normalized];
      if (target) {
        target.focus();
      }
    },
    [options.length]
  );

  const handleKeyDown = useCallback(
    (event: ReactKeyboardEvent<HTMLButtonElement>, index: number, option: OwnerOption) => {
      switch (event.key) {
        case "ArrowRight":
        case "ArrowDown":
          event.preventDefault();
          focusChipAt(index + 1);
          break;
        case "ArrowLeft":
        case "ArrowUp":
          event.preventDefault();
          focusChipAt(index - 1);
          break;
        case "Home":
          event.preventDefault();
          focusChipAt(0);
          break;
        case "End":
          event.preventDefault();
          focusChipAt(options.length - 1);
          break;
        case "Enter":
        case " ":
        case "Spacebar":
          event.preventDefault();
          onChange(option.value);
          break;
        default:
          break;
      }
    },
    [focusChipAt, onChange, options.length]
  );

  const activeIndex = options.findIndex((opt) => opt.value === value);
  const focusableIndex = activeIndex >= 0 ? activeIndex : 0;

  return (
    <div
      ref={listRef}
      role="tablist"
      aria-label={ariaLabel ?? "Filter by owner"}
      className={styles.tablist}
    >
      {options.map((option, index) => {
        const active = option.value === value;
        const isFocusable = index === focusableIndex;
        return (
          <button
            key={option.value}
            ref={(node) => {
              chipRefs.current[index] = node;
            }}
            type="button"
            role="tab"
            aria-selected={active}
            tabIndex={isFocusable ? 0 : -1}
            className={cx(styles.chip, active && styles.active)}
            onClick={() => onChange(option.value)}
            onKeyDown={(event) => handleKeyDown(event, index, option)}
          >
            {option.avatarUrl ? (
              <img
                src={option.avatarUrl}
                width={16}
                height={16}
                alt=""
                aria-hidden="true"
                className={styles.avatar}
              />
            ) : null}
            <span>{option.label}</span>
            {option.badge !== undefined && option.badge !== null && option.badge !== "" ? (
              <span className={styles.badge} aria-hidden="true">
                {option.badge}
              </span>
            ) : null}
          </button>
        );
      })}
    </div>
  );
}

export default OwnerChips;
