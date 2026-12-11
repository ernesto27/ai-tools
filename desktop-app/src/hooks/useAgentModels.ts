import { useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";

export type AgentModelsState =
  | { status: "loading" | "empty" | "error" }
  | { status: "loaded"; models: string[] };

export function useAgentModels(command: string | undefined, enabled: boolean): AgentModelsState {
  const [state, setState] = useState<AgentModelsState>({ status: "loading" });

  useEffect(() => {
    if (!command || !enabled) return;

    let active = true;
    setState({ status: "loading" });

    invoke<string[]>(command)
      .then((models) => {
        if (active) setState(models.length ? { status: "loaded", models } : { status: "empty" });
      })
      .catch(() => {
        if (active) setState({ status: "error" });
      });

    return () => { active = false; };
  }, [command, enabled]);

  return state;
}
