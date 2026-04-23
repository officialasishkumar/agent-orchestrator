"use client";

import { forwardRef, useCallback, useEffect, useRef } from "react";
import type { InputHTMLAttributes, KeyboardEvent, MouseEvent } from "react";
import { cx } from "../lib/utils";
import styles from "./SearchBar.module.css";

export interface SearchBarProps
  extends Omit<InputHTMLAttributes<HTMLInputElement>, "onChange" | "value" | "size"> {
  value: string;
  onChange: (value: string) => void;
  onClear?: () => void;
  autoFocusOnMount?: boolean;
  fullWidth?: boolean;
}

const SearchBar = forwardRef<HTMLInputElement, SearchBarProps>(function SearchBar(
  {
    value,
    onChange,
    onClear,
    autoFocusOnMount,
    fullWidth,
    placeholder = "Search repositories",
    className,
    onKeyDown,
    ...rest
  },
  ref
) {
  const innerRef = useRef<HTMLInputElement | null>(null);

  const setRefs = useCallback(
    (node: HTMLInputElement | null) => {
      innerRef.current = node;
      if (typeof ref === "function") {
        ref(node);
      } else if (ref) {
        ref.current = node;
      }
    },
    [ref]
  );

  useEffect(() => {
    if (autoFocusOnMount) {
      innerRef.current?.focus();
    }
  }, [autoFocusOnMount]);

  const clear = useCallback(() => {
    onChange("");
    onClear?.();
  }, [onChange, onClear]);

  const handleKeyDown = useCallback(
    (event: KeyboardEvent<HTMLInputElement>) => {
      if (event.key === "Escape") {
        event.preventDefault();
        clear();
        innerRef.current?.focus();
      }
      onKeyDown?.(event);
    },
    [clear, onKeyDown]
  );

  const handleClearClick = useCallback(
    (event: MouseEvent<HTMLButtonElement>) => {
      event.preventDefault();
      clear();
      innerRef.current?.focus();
    },
    [clear]
  );

  const hasValue = value.length > 0;

  return (
    <div
      role="search"
      className={cx(styles.wrapper, fullWidth && styles.fullWidth, className)}
    >
      <span className={styles.leadingIcon} aria-hidden="true">
        <svg
          viewBox="0 0 24 24"
          width="18"
          height="18"
          fill="none"
          stroke="currentColor"
          strokeWidth={1.8}
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <circle cx="11" cy="11" r="7" />
          <line x1="20" y1="20" x2="16.2" y2="16.2" />
        </svg>
      </span>
      <input
        {...rest}
        ref={setRefs}
        type="search"
        className={styles.input}
        value={value}
        placeholder={placeholder}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={handleKeyDown}
      />
      {hasValue && (
        <button
          type="button"
          className={styles.clear}
          onClick={handleClearClick}
          aria-label="Clear search"
        >
          <svg
            viewBox="0 0 24 24"
            width="14"
            height="14"
            fill="none"
            stroke="currentColor"
            strokeWidth={1.8}
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
          >
            <line x1="6" y1="6" x2="18" y2="18" />
            <line x1="18" y1="6" x2="6" y2="18" />
          </svg>
        </button>
      )}
    </div>
  );
});

export { SearchBar };
export default SearchBar;
