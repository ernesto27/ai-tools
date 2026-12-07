import { invoke } from "@tauri-apps/api/core";
import { useEffect, useState } from "react";
import { parseFactoryConfig, type FactoryConfig } from "./config";
import { toUiMessage, type UiMessage } from "./messages";

export interface FactoryProfile {
  id: string;
  name: string;
}

export interface FactoryTaskInputs {
  task: string;
  file: string[];
  taskFolder: string;
  jiraUrl: string;
  trelloUrl: string;
}

export type LaunchConfiguration =
  | { source: "repository"; config: FactoryConfig }
  | { source: "global"; id: string; inputs: FactoryTaskInputs | null };

export async function loadRepositoryConfiguration(path: string): Promise<FactoryConfig | null> {
  const value = await invoke<unknown>("load_factory_config", { path });
  return value === null ? null : parseFactoryConfig(value);
}

export async function loadGlobalConfiguration(id: string): Promise<FactoryConfig> {
  return parseFactoryConfig(await invoke<unknown>("load_global_factory_profile", { id }));
}

export function useFactoryProfiles(path: string | null = null, enabled = true) {
  const [profiles, setProfiles] = useState<FactoryProfile[]>([]);
  const [loading, setLoading] = useState(enabled);
  const [error, setError] = useState<UiMessage | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!enabled) return;
    let active = true;
    setLoading(true);
    setError(null);
    const command = path === null ? "list_global_factory_profiles" : "list_factory_profiles";
    invoke<FactoryProfile[]>(command, path === null ? {} : { path })
      .then((rows) => { if (active) setProfiles(rows); })
      .catch((failure) => { if (active) setError(toUiMessage(failure)); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [path, enabled, attempt]);

  return { profiles, loading, error, reload: () => setAttempt((value) => value + 1) };
}
