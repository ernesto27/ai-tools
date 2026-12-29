import { useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";

export interface CustomPrompt {
  stage: string;
  path: string;
}

/** Informational only: a failed check looks the same as having no overrides. */
export function useCustomPrompts(repoPath: string | null): CustomPrompt[] {
  const [prompts, setPrompts] = useState<CustomPrompt[]>([]);

  useEffect(() => {
    setPrompts([]);
    if (repoPath === null) return;
    let active = true;
    invoke<CustomPrompt[]>("list_custom_prompts", { path: repoPath })
      .then((found) => { if (active) setPrompts(found); })
      .catch((error: unknown) => console.error("Could not check custom prompts:", error));
    return () => { active = false; };
  }, [repoPath]);

  return prompts;
}
