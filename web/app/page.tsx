"use client";

import Link from "next/link";
import { FormEvent, useEffect, useMemo, useState } from "react";

type RepoConfig = {
  key: string;
  path: string;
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

const apiBase = "/api/worktree";

export default function HomePage() {
  const [repos, setRepos] = useState<RepoConfig[]>([]);
  const [selectedRepoKeys, setSelectedRepoKeys] = useState<string[]>([]);
  const [features, setFeatures] = useState<FeatureRecord[]>([]);
  const [featureName, setFeatureName] = useState("");
  const [selectedFeature, setSelectedFeature] = useState<FeatureRecord | null>(null);
  const [inspectInfo, setInspectInfo] = useState<InspectInfo | null>(null);
  const [statusText, setStatusText] = useState("Ready");
  const [busy, setBusy] = useState(false);
  const [addRepoKey, setAddRepoKey] = useState("");

  const selectedCount = useMemo(() => selectedRepoKeys.length, [selectedRepoKeys]);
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
    setRepos(payload.repos || []);
  }

  async function loadFeatures() {
    const res = await fetch(`${apiBase}/features`);
    const payload = await res.json();
    if (!res.ok) {
      throw new Error(payload.error || "Failed to load features");
    }
    setFeatures(payload.features || []);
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
          repo_keys: selectedRepoKeys
        })
      });
      const payload = await res.json();
      if (!res.ok) {
        throw new Error(payload.error || "Failed to create feature");
      }
      setFeatureName("");
      setSelectedRepoKeys([]);
      await loadFeatures();
      setStatusText(`Created feature ${payload.feature.feature_name}`);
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
        throw new Error(payload.error || "Failed to inspect feature");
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
        throw new Error(payload.error || "Failed to get feature");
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
    const yes = window.confirm(`Delete feature "${name}" and clean tmux/worktrees?`);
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
        throw new Error(payload.error || "Failed to delete feature");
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
      setStatusText("No addable repository available for this feature");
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
        throw new Error(payload.error || "Failed to add repo to feature");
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
          <h1>Feature Sessions</h1>
          <p className="sub">API-backed orchestration for branch + worktree + tmux session creation.</p>
        </div>
        <div className="status">
          <span className={busy ? "dot busy" : "dot"} />
          <span>{statusText}</span>
        </div>
      </section>

      <section className="grid">
        <article className="card">
          <h2>Create Feature</h2>
          <form onSubmit={createFeature}>
            <label className="label">Feature Name</label>
            <input
              className="input"
              placeholder="feat/save-report-with-pr"
              value={featureName}
              onChange={(e) => setFeatureName(e.target.value)}
              required
            />

            <label className="label">Repos ({selectedCount} selected)</label>
            <div className="repoList">
              {repos.map((repo) => (
                <label key={repo.key} className="repoRow">
                  <input
                    type="checkbox"
                    checked={selectedRepoKeys.includes(repo.key)}
                    onChange={() => toggleRepo(repo.key)}
                  />
                  <span>{repo.key}</span>
                  <small>{repo.path}</small>
                </label>
              ))}
            </div>

            <button className="btn primary" type="submit" disabled={busy}>
              Create
            </button>
          </form>
        </article>

        <article className="card wide">
          <div className="cardHead">
            <h2>Features</h2>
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
          <h2>Feature Details</h2>
          {!selectedFeature ? (
            <p className="muted">Choose a feature from the table.</p>
          ) : (
            <div className="stack">
              <p>
                <strong>Name:</strong> {selectedFeature.feature_name}
              </p>
              <p>
                <strong>Root:</strong> {selectedFeature.root_tmp_path}
              </p>
              <p>
                <strong>Tmux:</strong> {selectedFeature.tmux_session_name || "-"}
              </p>
              <p>
                <strong>Claude Command:</strong> {selectedFeature.claude_launch_cmd || "-"}
              </p>
              <div className="stack">
                <label className="label">Add Repository To Feature</label>
                {addableRepos.length === 0 ? (
                  <p className="muted">All configured repos are already attached.</p>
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
            <p className="muted">Click Inspect on a feature to get session entry details.</p>
          ) : (
            <div className="stack">
              <p>
                <strong>Feature:</strong> {inspectInfo.feature_name}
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
    </main>
  );
}

function errorMessage(err: unknown): string {
  if (err instanceof Error) {
    return err.message;
  }
  return "Unknown error";
}
