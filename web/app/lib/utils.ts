// Small utilities used across components. Keep pure and dependency-free.

const LANGUAGE_COLORS: Record<string, string> = {
  go: "#00ADD8",
  typescript: "#3178c6",
  javascript: "#f1e05a",
  python: "#3572A5",
  rust: "#dea584",
  java: "#b07219",
  c: "#555555",
  "c++": "#f34b7d",
  "c#": "#178600",
  ruby: "#701516",
  php: "#4F5D95",
  swift: "#F05138",
  kotlin: "#A97BFF",
  shell: "#89e051",
  html: "#e34c26",
  css: "#563d7c",
  dart: "#00B4AB",
  lua: "#000080",
  elixir: "#6e4a7e",
  scala: "#c22d40",
  vue: "#41b883",
  svelte: "#ff3e00"
};

export function languageColor(lang?: string): string | null {
  if (!lang) return null;
  const hit = LANGUAGE_COLORS[lang.toLowerCase()];
  if (hit) return hit;
  let hash = 0;
  for (let i = 0; i < lang.length; i++) {
    hash = (hash * 31 + lang.charCodeAt(i)) | 0;
  }
  const hue = Math.abs(hash) % 360;
  return `hsl(${hue}, 55%, 55%)`;
}

export function relativeTime(iso: string): string {
  if (!iso) return "";
  const then = new Date(iso).getTime();
  if (!Number.isFinite(then)) return "";
  const delta = Math.max(1, (Date.now() - then) / 1000);
  if (delta < 60) return `${Math.round(delta)}s ago`;
  if (delta < 3600) return `${Math.round(delta / 60)}m ago`;
  if (delta < 86400) return `${Math.round(delta / 3600)}h ago`;
  if (delta < 30 * 86400) return `${Math.round(delta / 86400)}d ago`;
  if (delta < 365 * 86400) return `${Math.round(delta / (30 * 86400))}mo ago`;
  return `${Math.round(delta / (365 * 86400))}y ago`;
}

export function sanitizeRegistryKey(input: string): string {
  return (
    input
      .replace(/[^A-Za-z0-9._-]+/g, "-")
      .replace(/^[-._]+|[-._]+$/g, "")
      .slice(0, 64) || "repo"
  );
}

export function branchNameFromWorkspaceName(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return "";
  return trimmed.includes("/") ? trimmed : `feature/${trimmed}`;
}

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "string") return err;
  return "Unknown error";
}

// classnames helper — joins truthy string args.
export function cx(...args: Array<string | false | null | undefined>): string {
  return args.filter(Boolean).join(" ");
}

export function formatStarCount(count: number): string {
  if (count >= 10000) return `${(count / 1000).toFixed(1)}k`;
  if (count >= 1000) return `${(count / 1000).toFixed(1)}k`;
  return String(count);
}

// formatNameLabel turns a slash-separated feature name into a space-friendly label.
export function shortWorkspaceLabel(featureName: string): string {
  return featureName.replace(/[_-]/g, " ");
}
