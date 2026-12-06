import { invoke } from "@tauri-apps/api/core";
import { useRef, useState } from "react";
import { isGitHubPullRequestUrl } from "../runPullRequest";

type CreatePullRequestOutcome =
  | { kind: "published"; url: string }
  | { kind: "noChanges" };

type Result =
  | { kind: "published"; url: string; remembered: boolean }
  | { kind: "noChanges" }
  | { kind: "failure"; error: string };

function storageKey(repoPath: string, branch: string, runName: string): string {
  return "soft-factory.run-pull-request:" + JSON.stringify([repoPath, branch, runName]);
}

function readRememberedUrl(key: string): string | null {
  try {
    const url = window.localStorage.getItem(key);
    return url && isGitHubPullRequestUrl(url) ? url : null;
  } catch {
    return null;
  }
}

export function useCreatePullRequest() {
  const pendingBranches = useRef(new Set<string>());
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [results, setResults] = useState<Record<string, Result | undefined>>({});

  async function create(repoPath: string, branch: string, runName: string) {
    const branchKey = JSON.stringify([repoPath, branch]);
    if (pendingBranches.current.has(branchKey)) return;

    const key = storageKey(repoPath, branch, runName);
    pendingBranches.current.add(branchKey);
    setPending(new Set(pendingBranches.current));
    setResults((previous) => ({ ...previous, [key]: undefined }));

    let result: Result;
    try {
      const outcome = await invoke<CreatePullRequestOutcome>("agent_sandbox_create_pr", {
        path: repoPath,
        branch,
      });
      if (outcome.kind === "noChanges") {
        result = outcome;
      } else if (isGitHubPullRequestUrl(outcome.url)) {
        let remembered = true;
        try {
          window.localStorage.setItem(key, outcome.url);
        } catch {
          remembered = false;
        }
        result = { ...outcome, remembered };
      } else {
        result = { kind: "failure", error: "agent-sandbox returned an invalid GitHub pull request URL." };
      }
    } catch (error) {
      result = { kind: "failure", error: String(error) };
    } finally {
      pendingBranches.current.delete(branchKey);
      setPending(new Set(pendingBranches.current));
    }
    setResults((previous) => ({ ...previous, [key]: result }));
  }

  function forRun(repoPath: string, branch: string, runName: string) {
    const key = storageKey(repoPath, branch, runName);
    const result = results[key];
    return {
      pending: pending.has(JSON.stringify([repoPath, branch])),
      result,
      url: result?.kind === "published" ? result.url : readRememberedUrl(key),
    };
  }

  return { create, forRun };
}

export type CreatePullRequest = ReturnType<typeof useCreatePullRequest>;
