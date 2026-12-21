import { invoke } from "@tauri-apps/api/core";

export function getGitHubIssueTokenStatus(): Promise<boolean> {
  return invoke("get_github_issue_token_status");
}

export function saveGitHubIssueToken(token: string | null): Promise<boolean> {
  return invoke("save_github_issue_token", { token });
}
