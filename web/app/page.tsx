"use client";

import Link from "next/link";
import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";

type RepoConfig = {
  key: string;
  path: string;
  pre_start_script?: string;
  run_script?: string;
  readiness_check?: string;
  github_owner?: string;
  github_name?: string;
  github_url?: string;
};

type RepoWorktree = {
  repo_key: string;
  source_repo_path: string;
  worktree_path: string;
  branch_name: string;
};

type FeatureRecord = {
  feature_name: string;
  created_at: string;
  root_tmp_path: string;
  tmux_session_name?: string;
  session_provider?: string;
  session_launch_cmd?: string;
  claude_launch_cmd?: string;
  tmux_session_ready?: boolean;
  repos: RepoWorktree[];
};

type InspectInfo = {
  feature_name: string;
  tmux_session: string;
  attach_command: string;
  root_tmp_path: string;
};

type DirectoryEntry = {
  name: string;
  path: string;
};

type DirectoryListing = {
  path: string;
  parent_path: string | null;
  home_path: string;
  entries: DirectoryEntry[];
};

type GitHubUser = { login: string; name?: string; avatar_url?: string };
type GitHubOrg = { login: string; avatar_url?: string };

type GitHubStatus = {
  installed: boolean;
  authenticated: boolean;
  user?: GitHubUser;
  orgs?: GitHubOrg[];
  message?: string;
  clone_root: string;
};

type GitHubRepoView = {
  name_with_owner: string;
  owner: string;
  name: string;
  description?: string;
  private: boolean;
  fork: boolean;
  archived: boolean;
  language?: string;
  stars: number;
  updated_at: string;
  pushed_at: string;
  default_branch?: string;
  html_url: string;
  ssh_url?: string;
  clone_url?: string;
  owner_avatar?: string;
  already_imported?: boolean;
  registry_key?: string;
  local_path?: string;
};

type OwnerFilter = "all" | "mine" | string;

type ImportDraft = {
  repo: GitHubRepoView;
  key: string;
  pre_start_script: string;
  run_script: string;
  readiness_check: string;
};

const apiBase = "/api/worktree";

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
  scala: "#c22d40"
};

function languageColor(lang?: string): string | null {
  if (!lang) return null;
  const hit = LANGUAGE_COLORS[lang.toLowerCase()];
  if (hit) return hit;
  let hash = 0;
  for (let i = 0; i < lang.length; i++) hash = (hash * 31 + lang.charCodeAt(i)) | 0;
  const hue = Math.abs(hash) % 360;
  return `hsl(${hue}, 55%, 55%)`;
}

function relativeTime(iso: string): string {
  if (!iso) return "";
  const then = new Date(iso).getTime();
  if (!Number.isFinite(then)) return "";
  const delta = (Date.now() - then) / 1000;
  const buckets: [number, string][] = [
    [60, "s"],
    [3600, "min"],
    [86400, "h"],
    [30 * 86400, "d"],
    [365 * 86400, "mo"]
  ];
  let last: [number, string] = [60, "s"];
  for (const b of buckets) {
    if (delta < b[0]) {
      const unit = b[1];
      const divisor = unit === "s" ? 1 : last[0];
      const value = Math.max(1, Math.round(delta / divisor));
      return `${value}${unit} ago`;
    }
    last = b;
  }
  const years = Math.round(delta / (365 * 86400));
  return `${Math.max(1, years)}y ago`;
}

function sanitizeKey(input: string): string {
  return (
    input
      .replace(/[^A-Za-z0-9._-]+/g, "-")
      .replace(/^[-._]+|[-._]+$/g, "")
      .slice(0, 64) || "repo"
  );
}

export default function HomePage() {
  const [repos, setRepos] = useState<RepoConfig[]>([]);
  const [selectedRepoKeys, setSelectedRepoKeys] = useState<string[]>([]);
  const [features, setFeatures] = useState<FeatureRecord[]>([]);
  const [featureName, setFeatureName] = useState("");
  const [sessionProvider, setSessionProvider] = useState("claude");
  const [selectedFeature, setSelectedFeature] = useState<FeatureRecord | null>(null);
  const [inspectInfo, setInspectInfo] = useState<InspectInfo | null>(null);
  const [statusText, setStatusText] = useState("Ready");
  const [busy, setBusy] = useState(false);
  const [addRepoKey, setAddRepoKey] = useState("");

  // Local-path registration state (now inside the advanced disclosure).
  const [newRepoKey, setNewRepoKey] = useState("");
  const [newRepoPath, setNewRepoPath] = useState("");
  const [newRepoPreStartScript, setNewRepoPreStartScript] = useState("");
  const [newRepoRunScript, setNewRepoRunScript] = useState("");
  const [newRepoReadinessCheck, setNewRepoReadinessCheck] = useState("");

  // Directory picker state (unchanged).
  const [directoryDialogOpen, setDirectoryDialogOpen] = useState(false);
  const [directoryPath, setDirectoryPath] = useState("");
  const [directoryParentPath, setDirectoryParentPath] = useState<string | null>(null);
  const [directoryHomePath, setDirectoryHomePath] = useState("");
  const [directoryEntries, setDirectoryEntries] = useState<DirectoryEntry[]>([]);
  const [directoryLoading, setDirectoryLoading] = useState(false);
  const [directoryError, setDirectoryError] = useState("");
  const [showHiddenDirectories, setShowHiddenDirectories] = useState(false);
  const [directorySearch, setDirectorySearch] = useState("");

  // GitHub state.
  const [ghStatus, setGhStatus] = useState<GitHubStatus | null>(null);
  const [ghStatusLoading, setGhStatusLoading] = useState(true);
  const [ghRepos, setGhRepos] = useState<GitHubRepoView[]>([]);
  const [ghReposLoading, setGhReposLoading] = useState(false);
  const [ghError, setGhError] = useState("");
  const [ghSearch, setGhSearch] = useState("");
  const [ghOwner, setGhOwner] = useState<OwnerFilter>("all");
  const [importDraft, setImportDraft] = useState<ImportDraft | null>(null);
  const [importBusy, setImportBusy] = useState(false);
  const [importError, setImportError] = useState("");

  const selectedCount = useMemo(() => selectedRepoKeys.length, [selectedRepoKeys]);
  const branchNamePreview = useMemo(() => branchNameFromWorkspaceName(featureName), [featureName]);
  const filteredDirectoryEntries = useMemo(() => {
    const query = directorySearch.trim().toLowerCase();
    if (!query) return directoryEntries;
    return directoryEntries.filter(
      (entry) =>
        entry.name.toLowerCase().includes(query) || entry.path.toLowerCase().includes(query)
    );
  }, [directoryEntries, directorySearch]);
  const addableRepos = useMemo(() => {
    if (!selectedFeature) return [] as RepoConfig[];
    const already = new Set(selectedFeature.repos.map((r) => r.repo_key));
    return repos.filter((r) => !already.has(r.key));
  }, [repos, selectedFeature]);

  const filteredGhRepos = useMemo(() => {
    const q = ghSearch.trim().toLowerCase();
    if (!q) return ghRepos;
    return ghRepos.filter((r) => {
      const hay = `${r.name_with_owner} ${r.description ?? ""} ${r.language ?? ""}`.toLowerCase();
      return hay.includes(q);
    });
  }, [ghRepos, ghSearch]);

  useEffect(() => {
    void refreshAll();
    void loadGhStatus();
  }, []);

  useEffect(() => {
    if (!ghStatus?.authenticated) return;
    void loadGhRepos(ghOwner);
  }, [ghStatus?.authenticated, ghOwner]);

  useEffect(() => {
    if (addableRepos.length === 0) {
      setAddRepoKey("");
      return;
    }
    if (!addableRepos.some((r) => r.key === addRepoKey)) {
      setAddRepoKey(addableRepos[0].key);
    }
  }, [addableRepos, addRepoKey]);

  async function refreshAll() {
    setBusy(true);
    try {
      await loadRepos();
      await loadFeatures();
      setStatusText("Synced");
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function loadRepos() {
    const res = await fetch(`${apiBase}/repos`);
    const payload = await res.json();
    if (!res.ok) throw new Error(payload.error || "Failed to load repos");
    const nextRepos: RepoConfig[] = payload.repos || [];
    setRepos(nextRepos);
    setSelectedRepoKeys((prev) => {
      const allowed = new Set(nextRepos.map((r) => r.key));
      return prev.filter((k) => allowed.has(k));
    });
  }

  async function loadFeatures() {
    const res = await fetch(`${apiBase}/features`);
    const payload = await res.json();
    if (!res.ok) throw new Error(payload.error || "Failed to load features");
    setFeatures(payload.features || []);
  }

  async function loadGhStatus() {
    setGhStatusLoading(true);
    try {
      const res = await fetch(`${apiBase}/github/status`);
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to check GitHub status");
      setGhStatus(payload.status as GitHubStatus);
      setGhError("");
    } catch (err) {
      setGhError(errorMessage(err));
    } finally {
      setGhStatusLoading(false);
    }
  }

  const loadGhRepos = useCallback(async (owner: OwnerFilter) => {
    setGhReposLoading(true);
    setGhError("");
    try {
      const params = new URLSearchParams();
      if (owner === "all") params.set("scope", "all");
      else if (owner === "mine") params.set("scope", "mine");
      else {
        params.set("scope", "org");
        params.set("org", owner);
      }
      params.set("limit", "300");
      const res = await fetch(`${apiBase}/github/repos?${params.toString()}`);
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to load GitHub repos");
      setGhRepos((payload.repos || []) as GitHubRepoView[]);
    } catch (err) {
      setGhError(errorMessage(err));
    } finally {
      setGhReposLoading(false);
    }
  }, []);

  async function loadDirectory(pathValue?: string, showHidden = showHiddenDirectories) {
    setDirectoryLoading(true);
    setDirectoryError("");
    try {
      const params = new URLSearchParams();
      const trimmed = pathValue?.trim();
      if (trimmed) params.set("path", trimmed);
      if (showHidden) params.set("show_hidden", "true");
      const qs = params.toString();
      const res = await fetch(`/api/fs/dirs${qs ? `?${qs}` : ""}`);
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to load folders");
      const listing = payload as DirectoryListing;
      setDirectoryPath(listing.path);
      setDirectoryParentPath(listing.parent_path);
      setDirectoryHomePath(listing.home_path);
      setDirectoryEntries(listing.entries || []);
      setDirectorySearch("");
    } catch (err) {
      setDirectoryError(errorMessage(err));
    } finally {
      setDirectoryLoading(false);
    }
  }

  function openDirectoryDialog() {
    setDirectoryDialogOpen(true);
    void loadDirectory(newRepoPath);
  }

  function toggleHiddenDirectories() {
    const next = !showHiddenDirectories;
    setShowHiddenDirectories(next);
    void loadDirectory(directoryPath || newRepoPath, next);
  }

  function chooseDirectory(pathValue: string) {
    setNewRepoPath(pathValue);
    setDirectoryDialogOpen(false);
    setStatusText(`Selected ${pathValue}`);
  }

  async function createFeature(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setInspectInfo(null);
    try {
      const res = await fetch(`${apiBase}/features`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          feature_name: featureName.trim(),
          repo_keys: selectedRepoKeys,
          session_provider: sessionProvider
        })
      });
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to create workspace");
      setFeatureName("");
      setSelectedRepoKeys([]);
      await loadFeatures();
      setStatusText(`Created workspace ${payload.feature.feature_name}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function createRepo(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/repos`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          key: newRepoKey.trim(),
          path: newRepoPath.trim(),
          pre_start_script: newRepoPreStartScript.trim(),
          run_script: newRepoRunScript.trim(),
          readiness_check: newRepoReadinessCheck.trim()
        })
      });
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to create repo");
      setNewRepoKey("");
      setNewRepoPath("");
      setNewRepoPreStartScript("");
      setNewRepoRunScript("");
      setNewRepoReadinessCheck("");
      await loadRepos();
      setStatusText(`Linked repo ${payload.repo.key}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function deleteRepo(repoKey: string) {
    const ok = window.confirm(`Remove "${repoKey}" from the registry? (Clone files on disk are untouched.)`);
    if (!ok) return;
    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/repos?key=${encodeURIComponent(repoKey)}`, { method: "DELETE" });
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to remove repo");
      await loadRepos();
      await loadGhRepos(ghOwner); // refresh imported badges
      setStatusText(`Removed ${repoKey}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function inspectFeature(name: string) {
    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/feature/inspect?name=${encodeURIComponent(name)}`);
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to inspect workspace");
      setInspectInfo(payload.inspect);
      setStatusText(`Inspect ready for ${name}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function viewFeature(name: string) {
    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/feature?name=${encodeURIComponent(name)}`);
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to get workspace");
      setSelectedFeature(payload.feature);
      setStatusText(`Loaded ${name}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function deleteFeature(name: string) {
    const ok = window.confirm(`Delete workspace "${name}" and clean tmux/worktrees?`);
    if (!ok) return;
    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/feature?name=${encodeURIComponent(name)}&force=true`, {
        method: "DELETE"
      });
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to delete workspace");
      if (selectedFeature?.feature_name === name) setSelectedFeature(null);
      if (inspectInfo?.feature_name === name) setInspectInfo(null);
      await loadFeatures();
      setStatusText(`Deleted ${name}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function addRepoToFeature() {
    if (!selectedFeature) return;
    if (!addRepoKey) {
      setStatusText("No addable repository available for this workspace");
      return;
    }
    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/feature/repo`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          feature_name: selectedFeature.feature_name,
          repo_key: addRepoKey
        })
      });
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to add repo to workspace");
      setSelectedFeature(payload.feature);
      await loadFeatures();
      setStatusText(`Added ${addRepoKey} to ${selectedFeature.feature_name}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  function toggleRepo(repoKey: string) {
    setSelectedRepoKeys((prev) =>
      prev.includes(repoKey) ? prev.filter((k) => k !== repoKey) : [...prev, repoKey]
    );
  }

  function openImport(repo: GitHubRepoView) {
    setImportError("");
    setImportDraft({
      repo,
      key: sanitizeKey(repo.name),
      pre_start_script: "",
      run_script: "",
      readiness_check: ""
    });
  }

  async function submitImport(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!importDraft) return;
    setImportBusy(true);
    setImportError("");
    try {
      const res = await fetch(`${apiBase}/github/import`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          owner: importDraft.repo.owner,
          name: importDraft.repo.name,
          key: importDraft.key.trim(),
          pre_start_script: importDraft.pre_start_script.trim(),
          run_script: importDraft.run_script.trim(),
          readiness_check: importDraft.readiness_check.trim()
        })
      });
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error || "Failed to import");
      setImportDraft(null);
      await loadRepos();
      await loadGhRepos(ghOwner);
      setStatusText(`Imported ${importDraft.repo.name_with_owner}`);
    } catch (err) {
      setImportError(errorMessage(err));
    } finally {
      setImportBusy(false);
    }
  }

  return (
    <main className="page">
      <section className="hero">
        <div>
          <p className="kicker">Worktree Control Plane</p>
          <h1>Branch Workspaces</h1>
          <p className="sub">
            Pick repos from GitHub, spin up isolated worktree workspaces, and launch Claude or Codex in tmux.
          </p>
        </div>
        <div className="heroRight">
          <div className="status">
            <span className={busy ? "dot busy" : "dot"} />
            <span>{statusText}</span>
          </div>
          <GhConnectionBadge status={ghStatus} loading={ghStatusLoading} />
        </div>
      </section>

      <section className="panel panelPrimary">
        <div className="panelHead">
          <div>
            <h2>Import from GitHub</h2>
            <p className="sub thin">
              Everything you have access to — personal repos and org repos — one click to clone into{" "}
              <code className="mono">{ghStatus?.clone_root ?? "~/repos"}</code>.
            </p>
          </div>
          <button
            className="btn subtle"
            type="button"
            onClick={() => {
              void loadGhStatus();
              void loadGhRepos(ghOwner);
            }}
            disabled={ghReposLoading}
            title="Refresh"
          >
            ↻ Refresh
          </button>
        </div>

        {!ghStatus || !ghStatus.installed || !ghStatus.authenticated ? (
          <GhConnectEmpty status={ghStatus} loading={ghStatusLoading} error={ghError} />
        ) : (
          <div className="ghStack">
            <div className="ghToolbar">
              <label className="searchWrap">
                <span aria-hidden className="searchIcon">⌕</span>
                <input
                  className="input searchInput"
                  type="search"
                  placeholder="Search your repositories"
                  value={ghSearch}
                  onChange={(e) => setGhSearch(e.target.value)}
                />
              </label>
              <div className="chipRow" role="tablist" aria-label="Owner filter">
                <OwnerChip
                  active={ghOwner === "all"}
                  onClick={() => setGhOwner("all")}
                  label="All"
                />
                <OwnerChip
                  active={ghOwner === "mine"}
                  onClick={() => setGhOwner("mine")}
                  label={ghStatus.user ? `@${ghStatus.user.login}` : "Me"}
                />
                {(ghStatus.orgs ?? []).map((o) => (
                  <OwnerChip
                    key={o.login}
                    active={ghOwner === o.login}
                    onClick={() => setGhOwner(o.login)}
                    label={`@${o.login}`}
                  />
                ))}
              </div>
            </div>

            {ghError ? <p className="errText">{ghError}</p> : null}

            <div className="repoGrid" aria-busy={ghReposLoading}>
              {ghReposLoading ? (
                <GhRepoSkeleton count={6} />
              ) : filteredGhRepos.length === 0 ? (
                <p className="muted">
                  {ghSearch ? "No repositories match your search." : "No repositories found."}
                </p>
              ) : (
                filteredGhRepos.map((repo) => (
                  <article key={repo.name_with_owner} className="repoCard">
                    <div className="repoCardHead">
                      {repo.owner_avatar ? (
                        // eslint-disable-next-line @next/next/no-img-element
                        <img className="avatar" src={repo.owner_avatar} alt={`${repo.owner} avatar`} />
                      ) : (
                        <span className="avatarFallback">{repo.owner.slice(0, 1).toUpperCase()}</span>
                      )}
                      <div className="repoCardTitles">
                        <a className="repoName" href={repo.html_url} target="_blank" rel="noreferrer">
                          <span className="repoOwner">{repo.owner}/</span>
                          <strong>{repo.name}</strong>
                        </a>
                        <div className="repoBadges">
                          <span className={`badge ${repo.private ? "private" : "public"}`}>
                            {repo.private ? "Private" : "Public"}
                          </span>
                          {repo.fork ? <span className="badge muted">Fork</span> : null}
                          {repo.archived ? <span className="badge muted">Archived</span> : null}
                          {repo.already_imported ? (
                            <span className="badge imported" title={`Imported as ${repo.registry_key}`}>
                              ✓ Imported as {repo.registry_key}
                            </span>
                          ) : null}
                        </div>
                      </div>
                      {repo.already_imported ? (
                        <button
                          className="btn subtle"
                          type="button"
                          onClick={() => repo.registry_key && void deleteRepo(repo.registry_key)}
                          disabled={busy}
                          title="Remove from registry"
                        >
                          Unlink
                        </button>
                      ) : (
                        <button
                          className="btn primary"
                          type="button"
                          onClick={() => openImport(repo)}
                          disabled={busy || importBusy}
                        >
                          Import
                        </button>
                      )}
                    </div>
                    {repo.description ? <p className="repoDesc">{repo.description}</p> : null}
                    <div className="repoMeta">
                      {repo.language ? (
                        <span className="metaItem">
                          <span
                            className="langDot"
                            style={{ background: languageColor(repo.language) ?? "#888" }}
                          />
                          {repo.language}
                        </span>
                      ) : null}
                      <span className="metaItem">★ {repo.stars}</span>
                      <span className="metaItem">Updated {relativeTime(repo.pushed_at || repo.updated_at)}</span>
                    </div>
                  </article>
                ))
              )}
            </div>
          </div>
        )}

        <details className="disclosure">
          <summary>Link a local repository instead</summary>
          <form onSubmit={createRepo} className="stack">
            <p className="muted thin">
              Use this when the repo lives outside GitHub (another host, or already cloned
              somewhere you want to keep).
            </p>
            <div className="twoCol">
              <div>
                <label className="label">Registry key</label>
                <input
                  className="input"
                  placeholder="api"
                  value={newRepoKey}
                  onChange={(e) => setNewRepoKey(e.target.value)}
                  required
                />
              </div>
              <div>
                <label className="label">Repo path</label>
                <div className="pathField">
                  <input
                    className="input"
                    placeholder="/home/ashish/code/api"
                    value={newRepoPath}
                    onChange={(e) => setNewRepoPath(e.target.value)}
                    required
                  />
                  <button
                    className="btn subtle"
                    type="button"
                    onClick={openDirectoryDialog}
                    disabled={busy}
                  >
                    Browse
                  </button>
                </div>
              </div>
            </div>
            <div className="threeCol">
              <div>
                <label className="label">Pre-start script (optional)</label>
                <input
                  className="input"
                  placeholder="scripts/pre-start.sh"
                  value={newRepoPreStartScript}
                  onChange={(e) => setNewRepoPreStartScript(e.target.value)}
                />
              </div>
              <div>
                <label className="label">Run script (optional)</label>
                <input
                  className="input"
                  placeholder="scripts/run.sh"
                  value={newRepoRunScript}
                  onChange={(e) => setNewRepoRunScript(e.target.value)}
                />
              </div>
              <div>
                <label className="label">Readiness check (optional)</label>
                <input
                  className="input"
                  placeholder="scripts/readiness.sh"
                  value={newRepoReadinessCheck}
                  onChange={(e) => setNewRepoReadinessCheck(e.target.value)}
                />
              </div>
            </div>
            <button className="btn primary" type="submit" disabled={busy}>
              Link repository
            </button>
          </form>
        </details>
      </section>

      <section className="grid twoCol">
        <article className="panel">
          <div className="panelHead">
            <h2>Create Workspace</h2>
            <span className="pillInline">{selectedCount} selected</span>
          </div>
          <form onSubmit={createFeature} className="stack">
            <label className="label">Branch / workspace name</label>
            <input
              className="input"
              placeholder="feat/save-report-with-pr"
              value={featureName}
              onChange={(e) => setFeatureName(e.target.value)}
              required
            />
            {branchNamePreview ? <small className="formHint">Branch: {branchNamePreview}</small> : null}

            <label className="label">Session provider</label>
            <div className="segmented">
              <button
                className={`segment ${sessionProvider === "claude" ? "active" : ""}`}
                type="button"
                onClick={() => setSessionProvider("claude")}
              >
                Claude
              </button>
              <button
                className={`segment ${sessionProvider === "codex" ? "active" : ""}`}
                type="button"
                onClick={() => setSessionProvider("codex")}
              >
                Codex
              </button>
            </div>

            <label className="label">Pick repositories</label>
            {repos.length === 0 ? (
              <p className="muted">
                No repositories registered yet. Import one from GitHub or link a local one above.
              </p>
            ) : (
              <div className="repoPickList">
                {repos.map((repo) => {
                  const checked = selectedRepoKeys.includes(repo.key);
                  return (
                    <label
                      key={repo.key}
                      className={`repoPickRow ${checked ? "active" : ""}`}
                      title={repo.path}
                    >
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => toggleRepo(repo.key)}
                      />
                      <span className="repoPickKey">{repo.key}</span>
                      {repo.github_owner && repo.github_name ? (
                        <span className="badge ghSmall">
                          {repo.github_owner}/{repo.github_name}
                        </span>
                      ) : null}
                      <small className="repoPickPath">{repo.path}</small>
                      <button
                        className="iconBtn danger"
                        type="button"
                        aria-label={`Remove ${repo.key}`}
                        title="Remove from registry"
                        onClick={(e) => {
                          e.preventDefault();
                          void deleteRepo(repo.key);
                        }}
                        disabled={busy}
                      >
                        ×
                      </button>
                    </label>
                  );
                })}
              </div>
            )}

            <button className="btn primary" type="submit" disabled={busy || selectedRepoKeys.length === 0}>
              Create workspace
            </button>
          </form>
        </article>

        <article className="panel">
          <div className="panelHead">
            <h2>Workspaces</h2>
            <button className="btn subtle" onClick={() => void refreshAll()} disabled={busy}>
              ↻
            </button>
          </div>
          {features.length === 0 ? (
            <p className="muted">No workspaces yet. Pick repos on the left and create one.</p>
          ) : (
            <div className="tableWrap">
              <table>
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Repos</th>
                    <th>Tmux</th>
                    <th className="rightCol">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {features.map((f) => (
                    <tr key={f.feature_name}>
                      <td>
                        <strong>{f.feature_name}</strong>
                        <div className="workspaceMeta">{f.session_provider ?? "claude"}</div>
                      </td>
                      <td>
                        <div className="repoChips">
                          {f.repos.map((r) => (
                            <span key={r.repo_key} className="badge muted">{r.repo_key}</span>
                          ))}
                        </div>
                      </td>
                      <td>
                        <code className="mono tiny">{f.tmux_session_name || "-"}</code>
                      </td>
                      <td className="actions rightCol">
                        <Link className="btn primary" href={`/terminal/${encodeURIComponent(f.feature_name)}`}>
                          Open
                        </Link>
                        <button className="btn subtle" onClick={() => void viewFeature(f.feature_name)}>
                          Details
                        </button>
                        <button className="btn subtle" onClick={() => void inspectFeature(f.feature_name)}>
                          Inspect
                        </button>
                        <button className="btn danger" onClick={() => void deleteFeature(f.feature_name)}>
                          Delete
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </article>
      </section>

      <section className="grid twoCol">
        <article className="panel">
          <h2>Workspace Details</h2>
          {!selectedFeature ? (
            <p className="muted">Choose a workspace from the table to see its repos + paths.</p>
          ) : (
            <div className="stack">
              <KeyValueList
                rows={[
                  ["Workspace", selectedFeature.feature_name],
                  ["Root", selectedFeature.root_tmp_path],
                  ["Tmux", selectedFeature.tmux_session_name || "-"],
                  ["Provider", selectedFeature.session_provider || "claude"],
                  [
                    "Launch cmd",
                    selectedFeature.session_launch_cmd || selectedFeature.claude_launch_cmd || "-"
                  ]
                ]}
              />
              <div className="stack">
                <label className="label">Add repository to workspace</label>
                {addableRepos.length === 0 ? (
                  <p className="muted">All registered repos are already attached.</p>
                ) : (
                  <div className="actions">
                    <select
                      className="input"
                      value={addRepoKey}
                      onChange={(e) => setAddRepoKey(e.target.value)}
                      disabled={busy}
                    >
                      {addableRepos.map((r) => (
                        <option key={r.key} value={r.key}>
                          {r.key}
                        </option>
                      ))}
                    </select>
                    <button
                      className="btn primary"
                      type="button"
                      onClick={() => void addRepoToFeature()}
                      disabled={busy}
                    >
                      Attach
                    </button>
                  </div>
                )}
              </div>
              <ul className="repoPathList">
                {selectedFeature.repos.map((r) => (
                  <li key={r.repo_key}>
                    <span className="badge muted">{r.repo_key}</span>
                    <code className="mono tiny">{r.worktree_path}</code>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </article>

        <article className="panel">
          <h2>Inspect</h2>
          {!inspectInfo ? (
            <p className="muted">Click Inspect on a workspace to grab a tmux attach command.</p>
          ) : (
            <KeyValueList
              rows={[
                ["Workspace", inspectInfo.feature_name],
                ["Session", inspectInfo.tmux_session],
                ["Root", inspectInfo.root_tmp_path],
                ["Attach", inspectInfo.attach_command]
              ]}
              mono
            />
          )}
        </article>
      </section>

      {importDraft ? (
        <div
          className="dialogBackdrop"
          role="presentation"
          onClick={() => (!importBusy ? setImportDraft(null) : null)}
        >
          <section
            className="modalDialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="importDialogTitle"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="dialogHead">
              <div>
                <p className="kicker">Import repository</p>
                <h2 id="importDialogTitle">{importDraft.repo.name_with_owner}</h2>
                <p className="sub thin">
                  Will clone into <code className="mono">{ghStatus?.clone_root}/{importDraft.repo.owner}/{importDraft.repo.name}</code>
                </p>
              </div>
              <button
                className="iconBtn"
                type="button"
                aria-label="Close"
                onClick={() => setImportDraft(null)}
                disabled={importBusy}
              >
                ×
              </button>
            </div>
            <form className="stack" onSubmit={submitImport}>
              <label className="label">Registry key (used in workspace creation)</label>
              <input
                className="input"
                value={importDraft.key}
                onChange={(e) => setImportDraft({ ...importDraft, key: e.target.value })}
                required
              />
              <div className="threeCol">
                <div>
                  <label className="label">Pre-start (optional)</label>
                  <input
                    className="input"
                    placeholder="scripts/pre-start.sh"
                    value={importDraft.pre_start_script}
                    onChange={(e) => setImportDraft({ ...importDraft, pre_start_script: e.target.value })}
                  />
                </div>
                <div>
                  <label className="label">Run (optional)</label>
                  <input
                    className="input"
                    placeholder="scripts/run.sh"
                    value={importDraft.run_script}
                    onChange={(e) => setImportDraft({ ...importDraft, run_script: e.target.value })}
                  />
                </div>
                <div>
                  <label className="label">Readiness (optional)</label>
                  <input
                    className="input"
                    placeholder="scripts/readiness.sh"
                    value={importDraft.readiness_check}
                    onChange={(e) => setImportDraft({ ...importDraft, readiness_check: e.target.value })}
                  />
                </div>
              </div>
              {importError ? <p className="errText">{importError}</p> : null}
              <div className="actions">
                <button
                  className="btn subtle"
                  type="button"
                  onClick={() => setImportDraft(null)}
                  disabled={importBusy}
                >
                  Cancel
                </button>
                <button className="btn primary" type="submit" disabled={importBusy}>
                  {importBusy ? "Cloning…" : "Clone & register"}
                </button>
              </div>
            </form>
          </section>
        </div>
      ) : null}

      {directoryDialogOpen ? (
        <div className="dialogBackdrop" role="presentation" onClick={() => setDirectoryDialogOpen(false)}>
          <section
            className="modalDialog directoryDialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="directoryDialogTitle"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="dialogHead">
              <div>
                <h2 id="directoryDialogTitle">Select folder</h2>
                <code className="pathCrumb mono">{directoryPath || "-"}</code>
              </div>
              <button
                className="iconBtn"
                type="button"
                aria-label="Close"
                onClick={() => setDirectoryDialogOpen(false)}
              >
                ×
              </button>
            </div>
            <div className="directoryToolbar">
              <button
                className="btn subtle"
                type="button"
                onClick={() => void loadDirectory(directoryHomePath)}
                disabled={!directoryHomePath || directoryLoading}
              >
                Home
              </button>
              <button
                className="btn subtle"
                type="button"
                onClick={() => void loadDirectory(directoryParentPath || undefined)}
                disabled={!directoryParentPath || directoryLoading}
              >
                Parent
              </button>
              <button
                className="btn primary"
                type="button"
                onClick={() => chooseDirectory(directoryPath)}
                disabled={!directoryPath || directoryLoading}
              >
                Use this folder
              </button>
            </div>
            <div className="directorySearchRow">
              <input
                className="input"
                type="search"
                placeholder="Filter folders"
                value={directorySearch}
                onChange={(e) => setDirectorySearch(e.target.value)}
              />
              <label className="toggleRow">
                <input
                  type="checkbox"
                  checked={showHiddenDirectories}
                  onChange={toggleHiddenDirectories}
                  disabled={directoryLoading}
                />
                <span>Show dot folders</span>
              </label>
            </div>
            {directoryError ? <p className="errText">{directoryError}</p> : null}
            <div className="directoryList" aria-busy={directoryLoading}>
              {directoryLoading ? (
                <p className="muted">Loading…</p>
              ) : filteredDirectoryEntries.length === 0 ? (
                <p className="muted">No folders found.</p>
              ) : (
                filteredDirectoryEntries.map((entry) => (
                  <button
                    key={entry.path}
                    className="directoryRow"
                    type="button"
                    onClick={() => void loadDirectory(entry.path)}
                  >
                    <span className="folderIcon" aria-hidden="true" />
                    <span>{entry.name}</span>
                    <small>{entry.path}</small>
                  </button>
                ))
              )}
            </div>
          </section>
        </div>
      ) : null}
    </main>
  );
}

function OwnerChip({
  active,
  onClick,
  label
}: {
  active: boolean;
  onClick: () => void;
  label: string;
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      className={`chip ${active ? "active" : ""}`}
      onClick={onClick}
    >
      {label}
    </button>
  );
}

function GhConnectionBadge({
  status,
  loading
}: {
  status: GitHubStatus | null;
  loading: boolean;
}) {
  if (loading && !status) {
    return <div className="connBadge muted">Checking gh…</div>;
  }
  if (!status?.installed) {
    return <div className="connBadge warn">gh not installed</div>;
  }
  if (!status.authenticated) {
    return <div className="connBadge warn">gh not authenticated</div>;
  }
  return (
    <div className="connBadge ok">
      {status.user?.avatar_url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img className="avatarTiny" src={status.user.avatar_url} alt="" />
      ) : null}
      <span>@{status.user?.login}</span>
      {status.orgs && status.orgs.length > 0 ? (
        <span className="connBadgeSub">· {status.orgs.length} org{status.orgs.length === 1 ? "" : "s"}</span>
      ) : null}
    </div>
  );
}

function GhConnectEmpty({
  status,
  loading,
  error
}: {
  status: GitHubStatus | null;
  loading: boolean;
  error: string;
}) {
  if (loading) return <p className="muted">Checking your GitHub connection…</p>;
  if (error) return <p className="errText">{error}</p>;
  if (!status?.installed) {
    return (
      <div className="emptyCallout">
        <h3>Install the GitHub CLI to get started</h3>
        <p className="muted">
          Grab it from <a href="https://cli.github.com/" target="_blank" rel="noreferrer">cli.github.com</a>,
          then run <code className="mono">gh auth login</code>. We&apos;ll pick up the token automatically.
        </p>
      </div>
    );
  }
  return (
    <div className="emptyCallout">
      <h3>Sign in to GitHub</h3>
      <p className="muted">Run <code className="mono">gh auth login</code> in a terminal — refresh this page when done.</p>
      {status.message ? <p className="muted thin">{status.message}</p> : null}
    </div>
  );
}

function GhRepoSkeleton({ count }: { count: number }) {
  return (
    <>
      {Array.from({ length: count }).map((_, i) => (
        <div key={i} className="repoCard skeleton" aria-hidden="true">
          <div className="skelLine" style={{ width: "55%" }} />
          <div className="skelLine" style={{ width: "80%" }} />
          <div className="skelLine" style={{ width: "30%" }} />
        </div>
      ))}
    </>
  );
}

function KeyValueList({ rows, mono = false }: { rows: [string, string][]; mono?: boolean }) {
  return (
    <dl className={`kvList ${mono ? "mono" : ""}`}>
      {rows.map(([k, v]) => (
        <div key={k} className="kvRow">
          <dt>{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  );
}

function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  return "Unknown error";
}

function branchNameFromWorkspaceName(name: string) {
  const trimmed = name.trim();
  if (!trimmed) return "";
  return trimmed.includes("/") ? trimmed : `feature/${trimmed}`;
}
