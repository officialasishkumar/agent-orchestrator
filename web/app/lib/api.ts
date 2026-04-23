import type {
  DirectoryListing,
  FeatureRecord,
  GitHubRepoView,
  GitHubStatus,
  InspectInfo,
  RepoConfig
} from "./types";

export const apiBase = "/api/worktree";

async function parseJsonOrThrow(res: Response, fallbackMessage: string): Promise<any> {
  const text = await res.text();
  let payload: any = {};
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = { error: text };
    }
  }
  if (!res.ok) {
    const msg =
      payload?.error ||
      payload?.message ||
      `${fallbackMessage} (HTTP ${res.status})`;
    throw new Error(msg);
  }
  return payload;
}

export async function fetchRepos(): Promise<RepoConfig[]> {
  const res = await fetch(`${apiBase}/repos`, { cache: "no-store" });
  const payload = await parseJsonOrThrow(res, "Failed to load repos");
  return (payload.repos || []) as RepoConfig[];
}

export async function createRepo(input: {
  key: string;
  path: string;
  pre_start_script?: string;
  run_script?: string;
  readiness_check?: string;
}): Promise<RepoConfig> {
  const res = await fetch(`${apiBase}/repos`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input)
  });
  const payload = await parseJsonOrThrow(res, "Failed to link repo");
  return payload.repo as RepoConfig;
}

export async function deleteRepo(key: string): Promise<void> {
  const res = await fetch(`${apiBase}/repos?key=${encodeURIComponent(key)}`, {
    method: "DELETE"
  });
  await parseJsonOrThrow(res, "Failed to remove repo");
}

export async function fetchFeatures(): Promise<FeatureRecord[]> {
  const res = await fetch(`${apiBase}/features`, { cache: "no-store" });
  const payload = await parseJsonOrThrow(res, "Failed to load workspaces");
  return (payload.features || []) as FeatureRecord[];
}

export async function createFeature(input: {
  feature_name: string;
  repo_keys: string[];
  session_provider: string;
}): Promise<FeatureRecord> {
  const res = await fetch(`${apiBase}/features`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input)
  });
  const payload = await parseJsonOrThrow(res, "Failed to create workspace");
  return payload.feature as FeatureRecord;
}

export async function getFeature(name: string): Promise<FeatureRecord> {
  const res = await fetch(`${apiBase}/feature?name=${encodeURIComponent(name)}`, { cache: "no-store" });
  const payload = await parseJsonOrThrow(res, "Failed to get workspace");
  return payload.feature as FeatureRecord;
}

export async function deleteFeature(name: string, force = true): Promise<void> {
  const res = await fetch(
    `${apiBase}/feature?name=${encodeURIComponent(name)}&force=${force ? "true" : "false"}`,
    { method: "DELETE" }
  );
  await parseJsonOrThrow(res, "Failed to delete workspace");
}

export async function addRepoToFeature(feature_name: string, repo_key: string): Promise<FeatureRecord> {
  const res = await fetch(`${apiBase}/feature/repo`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ feature_name, repo_key })
  });
  const payload = await parseJsonOrThrow(res, "Failed to attach repo to workspace");
  return payload.feature as FeatureRecord;
}

export async function inspectFeature(name: string): Promise<InspectInfo> {
  const res = await fetch(`${apiBase}/feature/inspect?name=${encodeURIComponent(name)}`, { cache: "no-store" });
  const payload = await parseJsonOrThrow(res, "Failed to inspect workspace");
  return payload.inspect as InspectInfo;
}

export async function fetchGitHubStatus(): Promise<GitHubStatus> {
  const res = await fetch(`${apiBase}/github/status`, { cache: "no-store" });
  const payload = await parseJsonOrThrow(res, "Failed to check GitHub");
  return payload.status as GitHubStatus;
}

export async function fetchGitHubRepos(opts: {
  scope: "all" | "mine" | "org";
  org?: string;
  limit?: number;
}): Promise<GitHubRepoView[]> {
  const params = new URLSearchParams();
  params.set("scope", opts.scope);
  if (opts.org) params.set("org", opts.org);
  if (opts.limit) params.set("limit", String(opts.limit));
  const res = await fetch(`${apiBase}/github/repos?${params.toString()}`, { cache: "no-store" });
  const payload = await parseJsonOrThrow(res, "Failed to load GitHub repositories");
  return (payload.repos || []) as GitHubRepoView[];
}

export async function importGitHubRepo(input: {
  owner: string;
  name: string;
  key: string;
  pre_start_script?: string;
  run_script?: string;
  readiness_check?: string;
}): Promise<RepoConfig> {
  const res = await fetch(`${apiBase}/github/import`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input)
  });
  const payload = await parseJsonOrThrow(res, "Failed to import repository");
  return payload.repo as RepoConfig;
}

export async function fetchDirectoryListing(
  pathValue?: string,
  showHidden = false
): Promise<DirectoryListing> {
  const params = new URLSearchParams();
  if (pathValue) params.set("path", pathValue);
  if (showHidden) params.set("show_hidden", "true");
  const qs = params.toString();
  const res = await fetch(`/api/fs/dirs${qs ? `?${qs}` : ""}`, { cache: "no-store" });
  const payload = await parseJsonOrThrow(res, "Failed to load folders");
  return payload as DirectoryListing;
}
