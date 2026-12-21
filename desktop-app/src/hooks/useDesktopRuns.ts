import { AppMessageError, toUiMessage } from "../messages";
import type { BranchWorktree } from "../worktrees";
import { useEffect, useRef, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import type { LaunchConfiguration } from "../factoryProfiles";
import type { RunEntry } from "./useBranchRuns";
import type { FactoryRunMode } from "../router";
import { notifyRunCompletion } from "../notifications";
import { RUN_STATE } from "../runState";
import { readDesktopRuns, writeDesktopRuns, type SavedDesktopRun } from "../desktopRunStorage";
import { useRunDiscovery } from "./useRunDiscovery";
import { isDesktopRunActive, type DesktopRun } from "../desktopRun";
import type { ActiveRun, ActiveProcessesSnapshot } from "./useActiveProcesses";

export { isDesktopRunActive, type DesktopRun, type RunState } from "../desktopRun";

export { RUN_STATE } from "../runState";

type RunOutcome = typeof RUN_STATE.SUCCEEDED | typeof RUN_STATE.FAILED | typeof RUN_STATE.INTERRUPTED;

export interface StartDesktopRun {
  mode: FactoryRunMode;
  repo: string;
  repoPath: string;
  branch: string;
  configuration: LaunchConfiguration;
  jiraUrl: string | null;
  trelloUrl: string | null;
  githubIssueUrl: string | null;
  imagePaths: string[];
  noVerification: boolean;
}

export interface ResumeDesktopRun {
  repo: string;
  repoPath: string;
  branch: string;
  configuration: LaunchConfiguration;
  run: RunEntry;
}

function branchKey(repoPath: string, branch: string): string {
  return JSON.stringify([repoPath, branch]);
}

// Run directories are `<mode>-<timestamp>`; order by the timestamp only.
function newestRunEntry(entries: RunEntry[]): RunEntry | undefined {
  const stamp = (entry: RunEntry) => entry.name.slice(entry.name.indexOf("-") + 1);
  return [...entries].sort((a, b) => stamp(a).localeCompare(stamp(b))).pop();
}

// Launched runs whose process may still be listed by `software-factory ps`.
function isTracked(run: DesktopRun): boolean {
  return run.state === RUN_STATE.RUNNING || run.state === RUN_STATE.STOPPING;
}

export function useDesktopRuns(
  snapshot: ActiveProcessesSnapshot | null,
  onBranchCreated: (path: string, worktree: BranchWorktree) => void,
  isDeletingWorktree: (path: string, branch: string) => boolean,
) {
  const [initial] = useState(() => {
    const saved = readDesktopRuns();
    const runs: Record<string, DesktopRun> = Object.fromEntries(saved.runs.map((run) => [run.id, {
      ...run, state: RUN_STATE.RUNNING, error: null, stopError: null,
      tracking: "owned", previousStopRequested: run.state === RUN_STATE.STOPPING,
      stageBaseline: run.stageBaseline ?? 0, launchedAt: 0,
    }]));
    return { runs, warning: saved.warning };
  });
  const sessions = useRef(initial.runs);
  const [runs, setRuns] = useState(initial.runs);
  const [supportsStop, setSupportsStop] = useState(false);
  const lifecycle = useRef({ active: true, leaving: false });
  const finishing = useRef(new Set<string>());
  const adopting = useRef(new Set<string>());
  const finishedAt = useRef(new Map<string, number>());

  useEffect(() => {
    if (initial.warning) console.warn("Run recovery storage:", initial.warning);
    lifecycle.current.active = true;
    function leave() {
      if (lifecycle.current.leaving) return;
      lifecycle.current.leaving = true;
      persist(sessions.current);
    }
    window.addEventListener("beforeunload", leave);
    window.addEventListener("pagehide", leave);
    return () => {
      lifecycle.current.active = false;
      window.removeEventListener("beforeunload", leave);
      window.removeEventListener("pagehide", leave);
    };
  }, []);

  useEffect(() => {
    let active = true;

    invoke<boolean>("supports_factory_stop")
      .then((supported) => {
        if (active) setSupportsStop(supported);
      })
      .catch(() => {
        if (active) setSupportsStop(false);
      });

    return () => {
      active = false;
    };
  }, []);

  function persist(next: Record<string, DesktopRun>): string | null {
    const saved: SavedDesktopRun[] = [];
    for (const run of Object.values(next)) {
      // Adopted runs are found again through `ps`; only app-started runs are saved.
      if (run.tracking !== "owned" || !isTracked(run)) continue;
      saved.push({
        id: run.id, repo: run.repo, repoPath: run.repoPath, branch: run.branch,
        runId: run.runId, directory: run.directory,
        state: run.previousStopRequested || run.state === RUN_STATE.STOPPING ? "stopping" : "running",
        mode: run.mode, previousDirectories: run.previousDirectories, stageBaseline: run.stageBaseline,
      });
    }
    return writeDesktopRuns(saved);
  }

  function publish(next: Record<string, DesktopRun>) {
    if (!lifecycle.current.active || lifecycle.current.leaving) return;
    sessions.current = next;
    setRuns(next);
    const warning = persist(next);
    if (warning) console.warn("Run recovery storage:", warning);
  }

  function add(run: DesktopRun) {
    publish({ ...sessions.current, [run.id]: run });
  }

  function update(id: string, patch: Partial<DesktopRun>) {
    if (!lifecycle.current.active || lifecycle.current.leaving) return;
    const previous = sessions.current[id];
    if (!previous) return;
    const next = { ...previous, ...patch };
    publish({ ...sessions.current, [id]: next });

    if (
      previous.tracking === "owned"
      && isDesktopRunActive(previous)
      && (next.state === RUN_STATE.SUCCEEDED || next.state === RUN_STATE.FAILED)
    ) {
      void notifyRunCompletion({
        repo: next.repo,
        branch: next.branch,
        state: next.state,
      });
    }
  }

  const discovery = useRunDiscovery(sessions, update, onBranchCreated, lifecycle);

  // Native configuration preparation failures happen before the CLI starts, so
  // a new run must not keep any run directory seen meanwhile.
  function profileLaunchFailed(id: string, error: unknown, patch: Partial<DesktopRun> = {}): boolean {
    if (typeof error !== "object" || error === null || !("profileError" in error)) return false;
    update(id, { ...patch, state: RUN_STATE.FAILED, error: String(error.profileError), stopError: null });
    return true;
  }

  async function finish(id: string) {
    if (finishing.current.has(id)) return;
    finishing.current.add(id);
    try {
      // A short run can finish before the discovery loop binds its directory.
      await discovery.finish(id);
      const run = sessions.current[id];
      if (!run || !isTracked(run)) return;
      finishedAt.current.set(branchKey(run.repoPath, run.branch), Date.now());
      if (!run.runId) {
        update(id, { state: RUN_STATE.FAILED, error: run.error ?? { key: "runLogDirectoryNotFound" }, stopError: null });
        return;
      }
      const outcome = await invoke<RunOutcome>("finish_factory_run", {
        path: run.repoPath, branch: run.branch, runId: run.runId, mode: run.mode,
        stageBaseline: run.stageBaseline,
        stopRequested: run.state === RUN_STATE.STOPPING || run.previousStopRequested,
      });
      update(id, {
        state: outcome, stopError: null,
        error: outcome === RUN_STATE.FAILED ? { key: "runFailedCheckLogs" } : null,
      });
    } catch (error) {
      update(id, { state: RUN_STATE.FAILED, error: toUiMessage(error), stopError: null });
    } finally {
      finishing.current.delete(id);
    }
  }

  async function adopt(entry: ActiveRun, requestedAt: number) {
    const key = branchKey(entry.repoPath, entry.branch);
    if (adopting.current.has(key) || (finishedAt.current.get(key) ?? 0) >= requestedAt) return;
    adopting.current.add(key);
    try {
      const entries = await invoke<RunEntry[]>("list_branch_runs", { path: entry.repoPath, branch: entry.branch });
      const newest = newestRunEntry(entries);
      if (!newest || !lifecycle.current.active || lifecycle.current.leaving) return;
      if (Object.values(sessions.current).some((run) =>
        run.repoPath === entry.repoPath && run.branch === entry.branch && isDesktopRunActive(run))) return;
      add({
        id: `desktop:${crypto.randomUUID()}`, repo: entry.repo, repoPath: entry.repoPath, branch: entry.branch,
        runId: newest.name, directory: newest.directory, state: RUN_STATE.RUNNING, error: null,
        stopError: null, mode: newest.name.startsWith("continue-") ? "continue" : "run",
        previousDirectories: [], tracking: "adopted", previousStopRequested: false,
        stageBaseline: 0, launchedAt: 0,
      });
    } catch (error) {
      console.error("Could not adopt active run:", error);
    } finally {
      adopting.current.delete(key);
    }
  }

  useEffect(() => {
    if (!snapshot || !lifecycle.current.active || lifecycle.current.leaving) return;
    const active = new Set(snapshot.runs.map((entry) => branchKey(entry.repoPath, entry.branch)));
    for (const run of Object.values(sessions.current)) {
      // A snapshot requested before the launch returned may not list it yet.
      if (isTracked(run) && run.launchedAt < snapshot.requestedAt
        && !active.has(branchKey(run.repoPath, run.branch))) void finish(run.id);
    }
    for (const entry of snapshot.runs) {
      const tracked = Object.values(sessions.current).some((run) =>
        run.repoPath === entry.repoPath && run.branch === entry.branch && isDesktopRunActive(run));
      if (!tracked) void adopt(entry, snapshot.requestedAt);
    }
  }, [snapshot]);

  function checkWorktreeDeletion(repoPath: string, branch: string) {
    if (isDeletingWorktree(repoPath, branch)) {
      throw new AppMessageError({ key: "worktreeDeletionInProgress" });
    }
  }

  function start(input: StartDesktopRun): string {
    checkWorktreeDeletion(input.repoPath, input.branch);
    const id = `desktop:${crypto.randomUUID()}`;
    add({
      id, repo: input.repo, repoPath: input.repoPath, branch: input.branch,
      runId: null, directory: null, state: RUN_STATE.STARTING, error: null,
      stopError: null, mode: input.mode, previousDirectories: [],
      tracking: "owned", previousStopRequested: false, stageBaseline: 0, launchedAt: 0,
    });

    void (async () => {
      try {
        const previous = await invoke<RunEntry[]>("list_branch_runs", {
          path: input.repoPath, branch: input.branch,
        });
        if (!lifecycle.current.active || lifecycle.current.leaving) return;
        update(id, { previousDirectories: previous.map((entry) => entry.directory) });
        // Returns once the detached workflow holds its activity lock.
        await invoke<void>("start_factory_run", {
          path: input.repoPath,
          jiraUrl: input.jiraUrl,
          trelloUrl: input.trelloUrl,
          githubIssueUrl: input.githubIssueUrl,
          mode: input.mode,
          branch: input.branch,
          imagePaths: input.imagePaths,
          noVerification: input.noVerification,
          configuration: input.configuration,
        });
        update(id, { state: RUN_STATE.RUNNING, launchedAt: Date.now() });
      } catch (error) {
        if (!profileLaunchFailed(id, error, { runId: null, directory: null })) {
          update(id, { state: RUN_STATE.FAILED, error: toUiMessage(error), stopError: null });
        }
      }
    })();
    return id;
  }

  function resume(input: ResumeDesktopRun): string {
    checkWorktreeDeletion(input.repoPath, input.branch);
    const id = `desktop:${crypto.randomUUID()}`;
    add({
      id, repo: input.repo, repoPath: input.repoPath, branch: input.branch,
      runId: input.run.name, directory: input.run.directory, state: RUN_STATE.STARTING, error: null,
      stopError: null, mode: "resume", previousDirectories: [],
      tracking: "owned", previousStopRequested: false,
      stageBaseline: input.run.stages.length, launchedAt: 0,
    });

    void (async () => {
      try {
        await invoke<void>("resume_factory_run", {
          path: input.repoPath, branch: input.branch, runId: input.run.name,
          configuration: input.configuration,
        });
        update(id, { state: RUN_STATE.RUNNING, launchedAt: Date.now() });
      } catch (error) {
        if (!profileLaunchFailed(id, error)) {
          update(id, { state: RUN_STATE.FAILED, error: toUiMessage(error), stopError: null });
        }
      }
    })();
    return id;
  }

  async function stop(id: string): Promise<void> {
    const run = sessions.current[id];
    if (!supportsStop || !run || run.state !== RUN_STATE.RUNNING) return;

    update(id, { state: RUN_STATE.STOPPING, stopError: null });
    try {
      // `--wait` returns once the workflow has exited, so finalize now.
      await invoke<void>("stop_factory_run", { path: run.repoPath, branch: run.branch });
      await finish(id);
    } catch (error) {
      // The run may have finished, or the 60 s wait timed out after SIGTERM.
      if (sessions.current[id]?.state === RUN_STATE.STOPPING) {
        update(id, {
          state: RUN_STATE.RUNNING,
          stopError: { key: "couldNotStopRunError", values: { error: String(error) } },
        });
      }
    }
  }

  return {
    runs,
    supportsStop,
    start,
    resume,
    stop,
    find: (repoPath: string, branch: string, runId: string) => Object.values(runs).reverse().find((run) =>
      run.repoPath === repoPath && run.branch === branch && (run.id === runId || (run.runId === runId
        && run.directory?.split(/[\\/]/).slice(-2)[0] === branch.replace(/[^a-zA-Z0-9._-]/g, "-")))),
  };
}

export type DesktopRuns = ReturnType<typeof useDesktopRuns>;
