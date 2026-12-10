import type { UiMessage } from "./messages";
import { RUN_STATE } from "./runState";

export type RunState = (typeof RUN_STATE)[keyof typeof RUN_STATE];

export interface DesktopRun {
  id: string;
  repo: string;
  repoPath: string;
  branch: string;
  runId: string | null;
  directory: string | null;
  state: RunState;
  error: UiMessage | null;
  stopError: UiMessage | null;
  mode: "run" | "continue" | "resume";
  previousDirectories: string[];
  // Owned runs were started by this app (also when restored from storage);
  // adopted runs were found through `software-factory ps`.
  tracking: "owned" | "adopted";
  previousStopRequested: boolean;
  // stage_status.txt entries that existed before this launch (resume only).
  stageBaseline: number;
  // When the detached launch returned; 0 for restored or adopted runs.
  launchedAt: number;
}

export function isDesktopRunActive(run: DesktopRun): boolean {
  return run.state === RUN_STATE.STARTING
    || run.state === RUN_STATE.RUNNING
    || run.state === RUN_STATE.STOPPING;
}
