import { useEffect, useRef, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import { join } from "@tauri-apps/api/path";
import { RUN_STATE } from "../runState";
import type { ActiveProcessesSnapshot } from "./useActiveProcesses";

interface AuditTarget {
  repoPath: string;
  directory: string;
  filename: string;
}

type AuditState = (typeof RUN_STATE)[keyof typeof RUN_STATE];

interface DesktopAudit {
  state: AuditState;
  logPath: string;
  reportPath: string | null;
  error: string | null;
  stopError: string | null;
  startedAt: number;
  finishedAt: number | null;
  // When the detached launch returned; 0 for adopted audits.
  launchedAt: number;
}

interface AuditOutcome {
  state: typeof RUN_STATE.SUCCEEDED | typeof RUN_STATE.FAILED | typeof RUN_STATE.INTERRUPTED;
  reportPath: string | null;
  error: string | null;
}

function targetKey(target: AuditTarget): string {
  return JSON.stringify([target.repoPath, target.directory, target.filename]);
}

function isActive(audit: DesktopAudit | undefined): boolean {
  return audit?.state === RUN_STATE.STARTING || audit?.state === RUN_STATE.RUNNING
    || audit?.state === RUN_STATE.STOPPING;
}

// App owns this hook so audit results survive screen changes.
export function useDesktopAudits(snapshot: ActiveProcessesSnapshot | null) {
  const sessions = useRef<Record<string, DesktopAudit>>({});
  const [audits, setAudits] = useState<Record<string, DesktopAudit>>({});
  const finishing = useRef(new Set<string>());

  function update(key: string, patch: Partial<DesktopAudit>) {
    sessions.current = { ...sessions.current, [key]: { ...sessions.current[key], ...patch } };
    setAudits(sessions.current);
  }

  async function finish(key: string) {
    const audit = sessions.current[key];
    if (!audit || finishing.current.has(key)) return;
    finishing.current.add(key);
    try {
      const outcome = await invoke<AuditOutcome>("finish_factory_audit", {
        logPath: audit.logPath, since: audit.startedAt,
        stopRequested: audit.state === RUN_STATE.STOPPING,
      });
      if (sessions.current[key]?.startedAt !== audit.startedAt) return;
      update(key, { ...outcome, stopError: null, finishedAt: Date.now() });
    } catch (error) {
      if (sessions.current[key]?.startedAt !== audit.startedAt) return;
      update(key, { state: RUN_STATE.FAILED, error: String(error), stopError: null, finishedAt: Date.now() });
    } finally {
      finishing.current.delete(key);
    }
  }

  useEffect(() => {
    if (!snapshot) return;
    const active = new Set(snapshot.audits.map(targetKey));
    for (const [key, audit] of Object.entries(sessions.current)) {
      // A snapshot requested before the launch returned may not list it yet.
      if ((audit.state === RUN_STATE.RUNNING || audit.state === RUN_STATE.STOPPING)
        && audit.launchedAt < snapshot.requestedAt && !active.has(key)) void finish(key);
    }
    for (const entry of snapshot.audits) {
      const key = targetKey(entry);
      const current = sessions.current[key];
      if (isActive(current) || (current?.finishedAt ?? 0) >= snapshot.requestedAt) continue;
      update(key, {
        state: RUN_STATE.RUNNING, logPath: entry.logPath, reportPath: null, error: null,
        stopError: null, startedAt: Date.now(), finishedAt: null, launchedAt: 0,
      });
    }
  }, [snapshot]);

  function start(target: AuditTarget) {
    const key = targetKey(target);
    if (isActive(sessions.current[key])) return;
    const startedAt = Date.now();
    update(key, {
      state: RUN_STATE.STARTING, logPath: "", reportPath: null, error: null,
      stopError: null, startedAt, finishedAt: null, launchedAt: 0,
    });

    void (async () => {
      try {
        const logPath = await join(target.directory, target.filename);
        update(key, { logPath });
        // Returns once the detached audit holds its activity lock.
        await invoke<void>("start_factory_audit", { path: target.repoPath, logPath });
        if (sessions.current[key]?.startedAt === startedAt) {
          update(key, { state: RUN_STATE.RUNNING, launchedAt: Date.now() });
        }
      } catch (error) {
        if (sessions.current[key]?.startedAt === startedAt) {
          update(key, { state: RUN_STATE.FAILED, error: String(error), stopError: null, finishedAt: Date.now() });
        }
      }
    })();
  }

  async function stop(target: AuditTarget): Promise<void> {
    const key = targetKey(target);
    const audit = sessions.current[key];
    if (audit?.state !== RUN_STATE.RUNNING) return;

    update(key, { state: RUN_STATE.STOPPING, stopError: null });
    try {
      // `--wait` returns once the audit has exited, so finalize now.
      await invoke<void>("stop_factory_audit", { path: target.repoPath, logPath: audit.logPath });
      await finish(key);
    } catch (error) {
      // The audit may finish, or the 60 s wait may time out, before this settles.
      const current = sessions.current[key];
      if (current?.startedAt === audit.startedAt && current.state === RUN_STATE.STOPPING) {
        update(key, { state: RUN_STATE.RUNNING, stopError: String(error) });
      }
    }
  }

  return {
    start,
    stop,
    find: (target: AuditTarget) => audits[targetKey(target)],
  };
}

export type DesktopAudits = ReturnType<typeof useDesktopAudits>;
