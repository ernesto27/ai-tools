import { useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";

export type PiModelsState =
  | { status: "loading" }
  | { status: "loaded"; models: string[] }
  | { status: "empty" }
  | { status: "error" };

export function usePiModels(enabled: boolean): PiModelsState {
  const [state, setState] = useState<PiModelsState>({ status: "loading" });

  useEffect(() => {
    if (!enabled) return;
    let active = true;
    invoke<string[]>("list_pi_models")
      .then((models) => {
        if (active) setState(models.length > 0 ? { status: "loaded", models } : { status: "empty" });
      })
      .catch(() => {
        if (active) setState({ status: "error" });
      });
    return () => { active = false; };
  }, [enabled]);

  return state;
}
