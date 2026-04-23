"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

import AppShell from "./components/AppShell";
import RepoGrid from "./components/RepoGrid";
import SearchBar from "./components/SearchBar";
import OwnerChips, { type OwnerOption } from "./components/OwnerChips";
import ImportDialog from "./components/ImportDialog";
import LinkLocalDisclosure, { type LinkLocalValues } from "./components/LinkLocalDisclosure";
import DirectoryPicker from "./components/DirectoryPicker";
import CreateWorkspaceCard from "./components/CreateWorkspaceCard";
import WorkspacesTable from "./components/WorkspacesTable";
import WorkspaceDetails from "./components/WorkspaceDetails";
import InspectPanel from "./components/InspectPanel";
import Button from "./components/Button";
import IconButton from "./components/IconButton";

import useToast from "./components/useToast";
import {
  addRepoToFeature,
  createFeature,
  createRepo,
  deleteFeature,
  deleteRepo,
  fetchDirectoryListing,
  fetchFeatures,
  fetchGitHubRepos,
  fetchGitHubStatus,
  fetchRepos,
  getFeature,
  importGitHubRepo,
  inspectFeature
} from "./lib/api";
import type {
  DirectoryListing,
  FeatureRecord,
  GitHubRepoView,
  GitHubStatus,
  ImportDraft,
  InspectInfo,
  OwnerFilter,
  RepoConfig
} from "./lib/types";
import { errorMessage, sanitizeRegistryKey } from "./lib/utils";

const EMPTY_LINK_LOCAL_VALUES: LinkLocalValues = {
  key: "",
  path: "",
  pre_start_script: "",
  run_script: "",
  readiness_check: ""
};

export default function HomePage() {
  const toast = useToast();

  // Registry / workspaces state.
  const [repos, setRepos] = useState<RepoConfig[]>([]);
  const [features, setFeatures] = useState<FeatureRecord[]>([]);
  const [selectedFeature, setSelectedFeature] = useState<FeatureRecord | null>(null);
  const [inspect, setInspect] = useState<InspectInfo | null>(null);
  const [addRepoKey, setAddRepoKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [statusText, setStatusText] = useState("Ready");

  // Workspace creation state.
  const [featureName, setFeatureName] = useState("");
  const [provider, setProvider] = useState("claude");
  const [selectedKeys, setSelectedKeys] = useState<string[]>([]);

  // GitHub state.
  const [ghStatus, setGhStatus] = useState<GitHubStatus | null>(null);
  const [ghStatusLoading, setGhStatusLoading] = useState(true);
  const [ghRepos, setGhRepos] = useState<GitHubRepoView[]>([]);
  const [ghReposLoading, setGhReposLoading] = useState(false);
  const [ghError, setGhError] = useState<string | null>(null);
  const [ghOwner, setGhOwner] = useState<OwnerFilter>("all");
  const [ghSearch, setGhSearch] = useState("");

  // Import dialog state.
  const [importDraft, setImportDraft] = useState<ImportDraft | null>(null);
  const [importBusy, setImportBusy] = useState(false);
  const [importError, setImportError] = useState<string | null>(null);

  // Link-local form state + its disclosure open state.
  const [linkLocalValues, setLinkLocalValues] = useState<LinkLocalValues>(EMPTY_LINK_LOCAL_VALUES);

  // Directory picker state.
  const [dirOpen, setDirOpen] = useState(false);
  const [dirListing, setDirListing] = useState<DirectoryListing | null>(null);
  const [dirSearch, setDirSearch] = useState("");
  const [dirShowHidden, setDirShowHidden] = useState(false);
  const [dirLoading, setDirLoading] = useState(false);
  const [dirError, setDirError] = useState<string | null>(null);

  const addableRepos = useMemo(() => {
    if (!selectedFeature) return [] as RepoConfig[];
    const attached = new Set(selectedFeature.repos.map((r) => r.repo_key));
    return repos.filter((r) => !attached.has(r.key));
  }, [repos, selectedFeature]);

  const filteredGhRepos = useMemo(() => {
    const q = ghSearch.trim().toLowerCase();
    if (!q) return ghRepos;
    return ghRepos.filter((r) => {
      const hay = `${r.name_with_owner} ${r.description ?? ""} ${r.language ?? ""}`.toLowerCase();
      return hay.includes(q);
    });
  }, [ghRepos, ghSearch]);

  const ownerOptions = useMemo<OwnerOption[]>(() => {
    const options: OwnerOption[] = [{ value: "all", label: "All" }];
    if (ghStatus?.user) {
      options.push({
        value: "mine",
        label: `@${ghStatus.user.login}`,
        avatarUrl: ghStatus.user.avatar_url
      });
    }
    for (const org of ghStatus?.orgs ?? []) {
      options.push({
        value: org.login,
        label: `@${org.login}`,
        avatarUrl: org.avatar_url
      });
    }
    return options;
  }, [ghStatus]);

  // Boot: load everything in parallel.
  useEffect(() => {
    void (async () => {
      try {
        const [r, f, s] = await Promise.all([fetchRepos(), fetchFeatures(), fetchGitHubStatus()]);
        setRepos(r);
        setFeatures(f);
        setGhStatus(s);
        setStatusText("Ready");
      } catch (err) {
        setStatusText(errorMessage(err));
        toast.push("Could not load data", { kind: "error", description: errorMessage(err) });
      } finally {
        setGhStatusLoading(false);
      }
    })();
  }, [toast]);

  // Keep selected repo list pruned.
  useEffect(() => {
    setSelectedKeys((prev) => {
      const allowed = new Set(repos.map((r) => r.key));
      return prev.filter((k) => allowed.has(k));
    });
  }, [repos]);

  // Refresh add-repo-to-workspace select when the addable list changes.
  useEffect(() => {
    if (addableRepos.length === 0) {
      setAddRepoKey("");
      return;
    }
    if (!addableRepos.some((r) => r.key === addRepoKey)) {
      setAddRepoKey(addableRepos[0].key);
    }
  }, [addableRepos, addRepoKey]);

  // Load GitHub repos whenever we are authenticated or owner filter changes.
  useEffect(() => {
    if (!ghStatus?.authenticated) {
      setGhRepos([]);
      return;
    }
    void loadGhRepos(ghOwner);
  }, [ghStatus?.authenticated, ghOwner]);

  const loadGhRepos = useCallback(
    async (owner: OwnerFilter) => {
      setGhReposLoading(true);
      setGhError(null);
      try {
        let scope: "all" | "mine" | "org" = "all";
        let org: string | undefined;
        if (owner === "mine") scope = "mine";
        else if (owner !== "all") {
          scope = "org";
          org = owner;
        }
        const list = await fetchGitHubRepos({ scope, org, limit: 300 });
        setGhRepos(list);
      } catch (err) {
        setGhError(errorMessage(err));
      } finally {
        setGhReposLoading(false);
      }
    },
    []
  );

  const refreshRegistry = useCallback(async () => {
    try {
      const [r, f] = await Promise.all([fetchRepos(), fetchFeatures()]);
      setRepos(r);
      setFeatures(f);
    } catch (err) {
      toast.push("Refresh failed", { kind: "error", description: errorMessage(err) });
    }
  }, [toast]);

  const refreshAll = useCallback(async () => {
    setBusy(true);
    try {
      const [r, f, s] = await Promise.all([fetchRepos(), fetchFeatures(), fetchGitHubStatus()]);
      setRepos(r);
      setFeatures(f);
      setGhStatus(s);
      if (s.authenticated) await loadGhRepos(ghOwner);
      setStatusText("Synced");
    } catch (err) {
      setStatusText(errorMessage(err));
      toast.push("Refresh failed", { kind: "error", description: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }, [ghOwner, loadGhRepos, toast]);

  // --- Actions -------------------------------------------------------------

  async function handleImportStart(repo: GitHubRepoView) {
    setImportError(null);
    setImportDraft({
      repo,
      key: sanitizeRegistryKey(repo.name),
      pre_start_script: "",
      run_script: "",
      readiness_check: ""
    });
  }

  async function submitImport() {
    if (!importDraft) return;
    setImportBusy(true);
    setImportError(null);
    try {
      await importGitHubRepo({
        owner: importDraft.repo.owner,
        name: importDraft.repo.name,
        key: importDraft.key.trim(),
        pre_start_script: importDraft.pre_start_script.trim(),
        run_script: importDraft.run_script.trim(),
        readiness_check: importDraft.readiness_check.trim()
      });
      toast.push("Repository imported", {
        kind: "success",
        description: `${importDraft.repo.name_with_owner} is ready for workspaces.`
      });
      setImportDraft(null);
      await refreshRegistry();
      await loadGhRepos(ghOwner);
    } catch (err) {
      setImportError(errorMessage(err));
    } finally {
      setImportBusy(false);
    }
  }

  async function handleUnlink(key: string) {
    const ok = window.confirm(`Remove "${key}" from the registry? The local clone is untouched.`);
    if (!ok) return;
    setBusy(true);
    try {
      await deleteRepo(key);
      toast.push("Removed from registry", { kind: "info", description: key });
      await refreshRegistry();
      if (ghStatus?.authenticated) await loadGhRepos(ghOwner);
    } catch (err) {
      toast.push("Unlink failed", { kind: "error", description: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  async function submitLinkLocal() {
    setBusy(true);
    try {
      await createRepo({
        key: linkLocalValues.key.trim(),
        path: linkLocalValues.path.trim(),
        pre_start_script: linkLocalValues.pre_start_script.trim(),
        run_script: linkLocalValues.run_script.trim(),
        readiness_check: linkLocalValues.readiness_check.trim()
      });
      toast.push("Repository linked", { kind: "success", description: linkLocalValues.key });
      setLinkLocalValues(EMPTY_LINK_LOCAL_VALUES);
      await refreshRegistry();
    } catch (err) {
      toast.push("Link failed", { kind: "error", description: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  async function submitCreateWorkspace() {
    setBusy(true);
    try {
      const next = await createFeature({
        feature_name: featureName.trim(),
        repo_keys: selectedKeys,
        session_provider: provider
      });
      toast.push("Workspace created", {
        kind: "success",
        description: next.feature_name
      });
      setFeatureName("");
      setSelectedKeys([]);
      await refreshRegistry();
    } catch (err) {
      toast.push("Workspace creation failed", { kind: "error", description: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  function toggleKey(key: string) {
    setSelectedKeys((prev) => (prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]));
  }

  async function handleViewDetails(name: string) {
    setBusy(true);
    try {
      const feature = await getFeature(name);
      setSelectedFeature(feature);
      setStatusText(`Loaded ${name}`);
    } catch (err) {
      toast.push("Could not load workspace", { kind: "error", description: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  async function handleInspect(name: string) {
    setBusy(true);
    try {
      const info = await inspectFeature(name);
      setInspect(info);
      setStatusText(`Inspect ready for ${name}`);
    } catch (err) {
      toast.push("Inspect failed", { kind: "error", description: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  async function handleDelete(name: string) {
    const ok = window.confirm(`Delete workspace "${name}" and clean tmux/worktrees?`);
    if (!ok) return;
    setBusy(true);
    try {
      await deleteFeature(name, true);
      if (selectedFeature?.feature_name === name) setSelectedFeature(null);
      if (inspect?.feature_name === name) setInspect(null);
      toast.push("Workspace deleted", { kind: "info", description: name });
      await refreshRegistry();
    } catch (err) {
      toast.push("Delete failed", { kind: "error", description: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  async function handleAttachRepo() {
    if (!selectedFeature || !addRepoKey) return;
    setBusy(true);
    try {
      const next = await addRepoToFeature(selectedFeature.feature_name, addRepoKey);
      setSelectedFeature(next);
      toast.push("Repository attached", {
        kind: "success",
        description: `${addRepoKey} → ${selectedFeature.feature_name}`
      });
      await refreshRegistry();
    } catch (err) {
      toast.push("Attach failed", { kind: "error", description: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  // --- Directory picker ----------------------------------------------------

  async function loadDirectory(pathValue?: string, overrideHidden?: boolean) {
    setDirLoading(true);
    setDirError(null);
    try {
      const listing = await fetchDirectoryListing(pathValue, overrideHidden ?? dirShowHidden);
      setDirListing(listing);
      setDirSearch("");
    } catch (err) {
      setDirError(errorMessage(err));
    } finally {
      setDirLoading(false);
    }
  }

  function openDirectoryPicker() {
    setDirOpen(true);
    void loadDirectory(linkLocalValues.path || undefined);
  }

  function handleToggleHidden() {
    const next = !dirShowHidden;
    setDirShowHidden(next);
    void loadDirectory(dirListing?.path, next);
  }

  function handleDirectoryChoose(pathValue: string) {
    setLinkLocalValues((prev) => ({ ...prev, path: pathValue }));
    setDirOpen(false);
    setStatusText(`Selected ${pathValue}`);
  }

  // --- Render --------------------------------------------------------------

  const ghConnected = Boolean(ghStatus?.authenticated);

  return (
    <AppShell
      statusText={statusText}
      statusBusy={busy}
      ghStatus={ghStatus}
      ghStatusLoading={ghStatusLoading}
    >
      <RepoPickerSection
        ghConnected={ghConnected}
        ghStatus={ghStatus}
        ghReposLoading={ghReposLoading}
        ghError={ghError}
        ghSearch={ghSearch}
        onGhSearchChange={setGhSearch}
        ghOwner={ghOwner}
        onGhOwnerChange={setGhOwner}
        ownerOptions={ownerOptions}
        repos={filteredGhRepos}
        onImport={handleImportStart}
        onUnlink={handleUnlink}
        busy={busy || importBusy}
        onRefresh={() => {
          void loadGhRepos(ghOwner);
        }}
      />

      <LinkLocalDisclosure
        values={linkLocalValues}
        onChange={setLinkLocalValues}
        onBrowse={openDirectoryPicker}
        onSubmit={submitLinkLocal}
        busy={busy}
      />

      <div className="twoColPanels">
        <CreateWorkspaceCard
          featureName={featureName}
          onFeatureNameChange={setFeatureName}
          provider={provider}
          onProviderChange={setProvider}
          repos={repos}
          selectedKeys={selectedKeys}
          onToggleKey={toggleKey}
          onRemoveKey={handleUnlink}
          onSubmit={submitCreateWorkspace}
          busy={busy}
        />
        <WorkspacesTable
          features={features}
          openHref={(name) => `/terminal/${encodeURIComponent(name)}`}
          onViewDetails={handleViewDetails}
          onInspect={handleInspect}
          onDelete={handleDelete}
          onRefresh={() => void refreshAll()}
          busy={busy}
        />
      </div>

      <div className="twoColPanels">
        <WorkspaceDetails
          feature={selectedFeature}
          addableRepos={addableRepos}
          addRepoKey={addRepoKey}
          onAddRepoKeyChange={setAddRepoKey}
          onAttachRepo={handleAttachRepo}
          busy={busy}
        />
        <InspectPanel info={inspect} />
      </div>

      <ImportDialog
        open={Boolean(importDraft)}
        draft={importDraft}
        onChange={setImportDraft}
        onSubmit={submitImport}
        onCancel={() => setImportDraft(null)}
        cloneRoot={ghStatus?.clone_root}
        busy={importBusy}
        error={importError}
      />

      <DirectoryPicker
        open={dirOpen}
        listing={dirListing}
        search={dirSearch}
        showHidden={dirShowHidden}
        loading={dirLoading}
        error={dirError}
        onNavigate={(path) => {
          void loadDirectory(path);
        }}
        onSearchChange={setDirSearch}
        onToggleHidden={handleToggleHidden}
        onChoose={handleDirectoryChoose}
        onClose={() => setDirOpen(false)}
      />
    </AppShell>
  );
}

type RepoPickerSectionProps = {
  ghConnected: boolean;
  ghStatus: GitHubStatus | null;
  ghReposLoading: boolean;
  ghError: string | null;
  ghSearch: string;
  onGhSearchChange: (v: string) => void;
  ghOwner: OwnerFilter;
  onGhOwnerChange: (v: OwnerFilter) => void;
  ownerOptions: OwnerOption[];
  repos: GitHubRepoView[];
  onImport: (repo: GitHubRepoView) => void;
  onUnlink: (key: string) => void;
  busy: boolean;
  onRefresh: () => void;
};

function RepoPickerSection({
  ghConnected,
  ghStatus,
  ghReposLoading,
  ghError,
  ghSearch,
  onGhSearchChange,
  ghOwner,
  onGhOwnerChange,
  ownerOptions,
  repos,
  onImport,
  onUnlink,
  busy,
  onRefresh
}: RepoPickerSectionProps) {
  return (
    <section className="panel panelPrimary">
      <header className="panelHead">
        <div>
          <p className="kicker">Repositories</p>
          <h2>Import from GitHub</h2>
          <p className="sub thin">
            Everything you can access — personal and org repos. Cloned into{" "}
            <code className="mono">{ghStatus?.clone_root ?? "~/repos"}/&lt;owner&gt;/&lt;name&gt;</code>.
          </p>
        </div>
        <IconButton
          label="Refresh repositories"
          icon={
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M21 12a9 9 0 0 1-15.5 6.36L3 17" />
              <path d="M3 12a9 9 0 0 1 15.5-6.36L21 7" />
              <path d="M21 3v4h-4" />
              <path d="M3 21v-4h4" />
            </svg>
          }
          variant="subtle"
          size="md"
          onClick={onRefresh}
          disabled={ghReposLoading || busy}
        />
      </header>

      {!ghConnected ? (
        <div className="emptyCallout">
          <h3>Connect to GitHub</h3>
          {!ghStatus?.installed ? (
            <p className="muted">
              The <code className="mono">gh</code> CLI isn&apos;t installed. Grab it from{" "}
              <a href="https://cli.github.com/" target="_blank" rel="noreferrer">cli.github.com</a>, then run{" "}
              <code className="mono">gh auth login</code>. We&apos;ll pick up the token automatically.
            </p>
          ) : (
            <p className="muted">
              Run <code className="mono">gh auth login</code> in a terminal and refresh this page.
              {ghStatus?.message ? ` ${ghStatus.message}` : ""}
            </p>
          )}
        </div>
      ) : (
        <>
          <div className="pickerToolbar">
            <SearchBar
              value={ghSearch}
              onChange={onGhSearchChange}
              placeholder="Search repositories"
              fullWidth
            />
            <OwnerChips
              value={ghOwner}
              onChange={(v) => onGhOwnerChange(v as OwnerFilter)}
              options={ownerOptions}
              ariaLabel="Filter by owner"
            />
          </div>
          <RepoGrid
            repos={repos}
            loading={ghReposLoading}
            error={ghError}
            onImport={onImport}
            onUnlink={onUnlink}
            busy={busy}
            emptyMessage={ghSearch ? "No repositories match your search." : "No repositories found."}
          />
        </>
      )}
    </section>
  );
}
