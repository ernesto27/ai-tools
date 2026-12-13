import { useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";

export interface ActiveRun {
  repo: string;
  repoPath: string;
  branch: string;
}

export interface ActiveAudit {
  repoPath: string;
  branch: string;
  logPath: string;
  directory: string;
  filename: string;
}

export interface ActiveProcessesSnapshot {
  runs: ActiveRun[];
  audits: ActiveAudit[];
  // Anything launched after this moment may be missing from the lists.
  requestedAt: number;
}

const POLL_INTERVAL_MS = 2000;

// App owns this hook so runs and audits share one `ps` round trip.
export function useActiveProcesses(): ActiveProcessesSnapshot | null {
  const [snapshot, setSnapshot] = useState<ActiveProcessesSnapshot | null>(null);

  useEffect(() => {
    let active = true;
    let timer: ReturnType<typeof setTimeout> | undefined;

    async function poll() {
      const requestedAt = Date.now();
      try {
        const result = await invoke<Omit<ActiveProcessesSnapshot, "requestedAt">>(
          "list_active_factory_processes",
        );
        if (active) setSnapshot({ ...result, requestedAt });
      } catch (error) {
        if (active) console.error("Could not list active Software Factory processes:", error);
      }
      if (active) timer = setTimeout(() => void poll(), POLL_INTERVAL_MS);
    }

    void poll();
    return () => {
      active = false;
      if (timer !== undefined) clearTimeout(timer);
    };
  }, []);

  return snapshot;
}
