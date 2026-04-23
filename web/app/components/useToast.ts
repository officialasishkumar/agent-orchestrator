"use client";

import { useContext } from "react";
import { ToastContext } from "./ToastProvider";

export interface PushOptions {
  kind?: "info" | "success" | "error";
  description?: string;
  duration?: number; // ms; 0 = sticky
}

export interface ToastApi {
  push: (title: string, options?: PushOptions) => string; // returns toast id
  dismiss: (id: string) => void;
}

export function useToast(): ToastApi {
  const ctx = useContext(ToastContext);
  if (!ctx) {
    throw new Error("useToast must be used within <ToastProvider>");
  }
  return ctx;
}

export default useToast;
