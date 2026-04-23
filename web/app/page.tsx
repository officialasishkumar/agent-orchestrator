"use client";

import Link from "next/link";
import { FormEvent, useEffect, useMemo, useState } from "react";

type RepoConfig = {
  key: string;
  path: string;
  pre_start_script?: string;
  run_script?: string;
  readiness_check?: string;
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

const apiBase = "/api/worktree";

export default function HomePage() {
  const [repos, setRepos] = useState<RepoConfig[]>([]);
  const [selectedRepoKeys, setSelectedRepoKeys] = useState<string[]>([]);
  const [newRepoKey, setNewRepoKey] = useState("");
  const [newRepoPath, setNewRepoPath] = useState("");
  const [newRepoPreStartScript, setNewRepoPreStartScript] = useState("");
  const [newRepoRunScript, setNewRepoRunScript] = useState("");
  const [newRepoReadinessCheck, setNewRepoReadinessCheck] = useState("");
  const [features, setFeatures] = useState<FeatureRecord[]>([]);
  const [featureName, setFeatureName] = useState("");
  const [sessionProvider, setSessionProvider] = useState("claude");
  const [selectedFeature, setSelectedFeature] = useState<FeatureRecord | null>(null);
  const [inspectInfo, setInspectInfo] = useState<InspectInfo | null>(null);
  const [statusText, setStatusText] = useState("Ready");
  const [busy, setBusy] = useState(false);
  const [addRepoKey, setAddRepoKey] = useState("");
  const [directoryDialogOpen, setDirectoryDialogOpen] = useState(false);
  const [directoryPath, setDirectoryPath] = useState("");
  const [directoryParentPath, setDirectoryParentPath] = useState<string | null>(null);
  const [directoryHomePath, setDirectoryHomePath] = useState("");
  const [directoryEntries, setDirectoryEntries] = useState<DirectoryEntry[]>([]);
  const [directoryLoading, setDirectoryLoading] = useState(false);
  const [directoryError, setDirectoryError] = useState("");
  const [showHiddenDirectories, setShowHiddenDirectories] = useState(false);
  const [directorySearch, setDirectorySearch] = useState("");

  const selectedCount = useMemo(() => selectedRepoKeys.length, [selectedRepoKeys]);
  const branchNamePreview = useMemo(() => branchNameFromWorkspaceName(featureName), [featureName]);
  const filteredDirectoryEntries = useMemo(() => {
    const query = directorySearch.trim().toLowerCase();
    if (!query) {
      return directoryEntries;
    }
    return directoryEntries.filter((entry) => {
      return entry.name.toLowerCase().includes(query) || entry.path.toLowerCase().includes(query);
    });
  }, [directoryEntries, directorySearch]);
  const addableRepos = useMemo(() => {
    if (!selectedFeature) {
      return [] as RepoConfig[];
    }
    const alreadyAttached = new Set(selectedFeature.repos.map((r) => r.repo_key));
    return repos.filter((r) => !alreadyAttached.has(r.key));
  }, [repos, selectedFeature]);

  useEffect(() => {
    void refreshAll();
  }, []);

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
    if (!res.ok) {
      throw new Error(payload.error || "Failed to load repos");
    }
    const nextRepos: RepoConfig[] = payload.repos || [];
    setRepos(nextRepos);
    setSelectedRepoKeys((prev) => {
      const allowed = new Set(nextRepos.map((repo) => repo.key));
      return prev.filter((key) => allowed.has(key));
    });
  }

  async function loadFeatures() {
    const res = await fetch(`${apiBase}/features`);
    const payload = await res.json();
    if (!res.ok) {
      throw new Error(payload.error || "Failed to load features");
    }
    setFeatures(payload.features || []);
  }

  async function loadDirectory(pathValue?: string, showHidden = showHiddenDirectories) {
    setDirectoryLoading(true);
    setDirectoryError("");

    try {
      const params = new URLSearchParams();
      const trimmedPath = pathValue?.trim();
      if (trimmedPath) {
        params.set("path", trimmedPath);
      }
      if (showHidden) {
        params.set("show_hidden", "true");
      }

      const query = params.toString();
      const res = await fetch(`/api/fs/dirs${query ? `?${query}` : ""}`);
      const payload = await res.json();
      if (!res.ok) {
        throw new Error(payload.error || "Failed to load folders");
      }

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
    const nextValue = !showHiddenDirectories;
    setShowHiddenDirectories(nextValue);
    void loadDirectory(directoryPath || newRepoPath, nextValue);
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
      if (!res.ok) {
        throw new Error(payload.error || "Failed to create workspace");
      }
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
      if (!res.ok) {
        throw new Error(payload.error || "Failed to create repo");
      }
      setNewRepoKey("");
      setNewRepoPath("");
      setNewRepoPreStartScript("");
      setNewRepoRunScript("");
      setNewRepoReadinessCheck("");
      await loadRepos();
      setStatusText(`Added repo ${payload.repo.key}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function deleteRepo(repoKey: string) {
    const yes = window.confirm(`Delete repository "${repoKey}" from registry?`);
    if (!yes) {
      return;
    }

    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/repos?key=${encodeURIComponent(repoKey)}`, {
        method: "DELETE"
      });
      const payload = await res.json();
      if (!res.ok) {
        throw new Error(payload.error || "Failed to delete repo");
      }
      await loadRepos();
      setStatusText(`Deleted repo ${repoKey}`);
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
      if (!res.ok) {
        throw new Error(payload.error || "Failed to inspect workspace");
      }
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
      if (!res.ok) {
        throw new Error(payload.error || "Failed to get workspace");
      }
      setSelectedFeature(payload.feature);
      setStatusText(`Loaded ${name}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function deleteFeature(name: string) {
    const yes = window.confirm(`Delete workspace "${name}" and clean tmux/worktrees?`);
    if (!yes) {
      return;
    }
    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/feature?name=${encodeURIComponent(name)}&force=true`, {
        method: "DELETE"
      });
      const payload = await res.json();
      if (!res.ok) {
        throw new Error(payload.error || "Failed to delete workspace");
      }
      if (selectedFeature?.feature_name === name) {
        setSelectedFeature(null);
      }
      if (inspectInfo?.feature_name === name) {
        setInspectInfo(null);
      }
      await loadFeatures();
      setStatusText(`Deleted ${name}`);
    } catch (err) {
      setStatusText(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function addRepoToFeature() {
    if (!selectedFeature) {
      return;
    }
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
      if (!res.ok) {
        throw new Error(payload.error || "Failed to add repo to workspace");
      }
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

  return (
    <main className="page">
      <section className="hero">
        <div>
          <p className="kicker">Worktree Control Plane</p>
          <h1>Branch Workspaces</h1>
          <p className="sub">API-backed orchestration for branch + worktree + tmux session creation.</p>
        </div>
        <div className="status">
          <span className={busy ? "dot busy" : "dot"} />
          <span>{statusText}</span>
        </div>
      </section>

      <section className="grid">
        <article className="card">
          <h2>Repository Registry</h2>
          <form onSubmit={createRepo} className="stack">
            <label className="label">Repo Key</label>
            <input
              className="input"
              placeholder="api"
              value={newRepoKey}
              onChange={(e) => setNewRepoKey(e.target.value)}
              required
            />
            <label className="label">Repo Path</label>
            <div className="pathField">
              <input
                className="input"
                placeholder="/home/ashish/code/api"
                value={newRepoPath}
                onChange={(e) => setNewRepoPath(e.target.value)}
                required
              />
              <button className="btn subtle" type="button" onClick={openDirectoryDialog} disabled={busy}>
                Browse
              </button>
            </div>
            <label className="label">Pre-Start Script Path (optional)</label>
            <input
              className="input"
              placeholder="scripts/pre-start.sh"
              value={newRepoPreStartScript}
              onChange={(e) => setNewRepoPreStartScript(e.target.value)}
            />
            <label className="label">Run Script Path (optional)</label>
            <input
              className="input"
              placeholder="scripts/run.sh"
              value={newRepoRunScript}
              onChange={(e) => setNewRepoRunScript(e.target.value)}
            />
            <label className="label">Readiness Check Script Path (optional)</label>
            <input
              className="input"
              placeholder="scripts/readiness.sh"
              value={newRepoReadinessCheck}
              onChange={(e) => setNewRepoReadinessCheck(e.target.value)}
            />
            <button className="btn primary" type="submit" disabled={busy}>
              Add Repo
            </button>
          </form>
          <label className="label">Registered Repos</label>
          <div className="repoList">
            {repos.length === 0 ? (
              <p className="muted">No repos registered yet.</p>
            ) : (
              repos.map((repo) => (
                <div key={repo.key} className="repoRow">
                  <span>{repo.key}</span>
                  <small>{repo.path}</small>
                  {repo.pre_start_script ? <small>pre-start: {repo.pre_start_script}</small> : null}
                  {repo.run_script ? <small>run: {repo.run_script}</small> : null}
                  {repo.readiness_check ? <small>readiness: {repo.readiness_check}</small> : null}
                  <button
                    className="btn danger"
                    type="button"
                    onClick={() => void deleteRepo(repo.key)}
                    disabled={busy}
                  >
                    Delete
                  </button>
                </div>
              ))
            )}
          </div>
        </article>

        <article className="card">
          <h2>Create Branch Workspace</h2>
          <form onSubmit={createFeature}>
            <label className="label">Branch / Workspace Name</label>
            <input
              className="input"
              placeholder="feat/save-report-with-pr"
              value={featureName}
              onChange={(e) => setFeatureName(e.target.value)}
              required
            />
            {branchNamePreview ? <small className="formHint">Branch: {branchNamePreview}</small> : null}
            <label className="label">Session Provider</label>
            <select
              className="input"
              value={sessionProvider}
              onChange={(e) => setSessionProvider(e.target.value)}
              required
            >
              <option value="claude">claude</option>
              <option value="codex">codex</option>
            </select>

            <label className="label">Repos ({selectedCount} selected)</label>
            <div className="repoList">
              {repos.length === 0 ? (
                <p className="muted">Add repos in Repository Registry first.</p>
              ) : (
                repos.map((repo) => (
                  <label key={repo.key} className="repoRow">
                    <input
                      type="checkbox"
                      checked={selectedRepoKeys.includes(repo.key)}
                      onChange={() => toggleRepo(repo.key)}
                    />
                    <span>{repo.key}</span>
                    <small>{repo.path}</small>
                  </label>
                ))
              )}
            </div>

            <button className="btn primary" type="submit" disabled={busy}>
              Create
            </button>
          </form>
        </article>

        <article className="card wide">
          <div className="cardHead">
            <h2>Workspaces</h2>
            <button className="btn subtle" onClick={() => void refreshAll()} disabled={busy}>
              Refresh
            </button>
          </div>
          <div className="tableWrap">
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Repos</th>
                  <th>Tmux</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                {features.map((f) => (
                  <tr key={f.feature_name}>
                    <td>{f.feature_name}</td>
                    <td>{f.repos.map((r) => r.repo_key).join(", ")}</td>
                    <td>{f.tmux_session_name || "-"}</td>
                    <td className="actions">
                      <button className="btn subtle" onClick={() => void viewFeature(f.feature_name)}>
                        View
                      </button>
                      <Link className="btn subtle" href={`/terminal/${encodeURIComponent(f.feature_name)}`}>
                        Open
                      </Link>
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
        </article>

        <article className="card">
          <h2>Workspace Details</h2>
          {!selectedFeature ? (
            <p className="muted">Choose a workspace from the table.</p>
          ) : (
            <div className="stack">
              <p>
                <strong>Workspace:</strong> {selectedFeature.feature_name}
              </p>
              <p>
                <strong>Root:</strong> {selectedFeature.root_tmp_path}
              </p>
              <p>
                <strong>Tmux:</strong> {selectedFeature.tmux_session_name || "-"}
              </p>
              <p>
                <strong>Session Provider:</strong> {selectedFeature.session_provider || "claude"}
              </p>
              <p>
                <strong>Session Command:</strong> {selectedFeature.session_launch_cmd || selectedFeature.claude_launch_cmd || "-"}
              </p>
              <div className="stack">
                <label className="label">Add Repository To Workspace</label>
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
                      {addableRepos.map((repo) => (
                        <option key={repo.key} value={repo.key}>
                          {repo.key}
                        </option>
                      ))}
                    </select>
                    <button
                      className="btn primary"
                      type="button"
                      onClick={() => void addRepoToFeature()}
                      disabled={busy}
                    >
                      Add Repo
                    </button>
                  </div>
                )}
              </div>
              <ul>
                {selectedFeature.repos.map((repo) => (
                  <li key={repo.repo_key}>
                    {repo.repo_key} {"->"} {repo.worktree_path}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </article>

        <article className="card">
          <h2>Inspect Output</h2>
          {!inspectInfo ? (
            <p className="muted">Click Inspect on a workspace to get session entry details.</p>
          ) : (
            <div className="stack">
              <p>
                <strong>Workspace:</strong> {inspectInfo.feature_name}
              </p>
              <p>
                <strong>Session:</strong> {inspectInfo.tmux_session}
              </p>
              <p>
                <strong>Root:</strong> {inspectInfo.root_tmp_path}
              </p>
              <p>
                <strong>Attach:</strong> <code>{inspectInfo.attach_command}</code>
              </p>
            </div>
          )}
        </article>
      </section>

      {directoryDialogOpen ? (
        <div className="dialogBackdrop" role="presentation" onClick={() => setDirectoryDialogOpen(false)}>
          <section
            className="directoryDialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="directoryDialogTitle"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="dialogHead">
              <div>
                <h2 id="directoryDialogTitle">Select Repository Folder</h2>
                <code className="pathCrumb">{directoryPath || "-"}</code>
              </div>
              <button
                className="iconBtn"
                type="button"
                aria-label="Close directory picker"
                title="Close"
                onClick={() => setDirectoryDialogOpen(false)}
              >
                x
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
                Use This Folder
              </button>
            </div>

            <div className="directorySearchRow">
              <input
                className="input"
                type="search"
                placeholder="Search folders"
                value={directorySearch}
                onChange={(event) => setDirectorySearch(event.target.value)}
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
                <p className="muted">Loading...</p>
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

function errorMessage(err: unknown): string {
  if (err instanceof Error) {
    return err.message;
  }
  return "Unknown error";
}

function branchNameFromWorkspaceName(name: string) {
  const trimmed = name.trim();
  if (!trimmed) {
    return "";
  }
  return trimmed.includes("/") ? trimmed : `feature/${trimmed}`;
}
