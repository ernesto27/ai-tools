import { invoke } from "@tauri-apps/api/core";

type JiraCredentials = { site: string; email: string; token: string };
type TrelloCredentials = { apiKey: string; token: string };

export function getJiraCredentialsStatus(): Promise<string | null> {
  return invoke("get_jira_credentials_status");
}

export function saveJiraCredentials(credentials: JiraCredentials | null): Promise<string | null> {
  return invoke("save_jira_credentials", { credentials });
}

export function getTrelloCredentialsStatus(): Promise<boolean> {
  return invoke("get_trello_credentials_status");
}

export function saveTrelloCredentials(credentials: TrelloCredentials | null): Promise<boolean> {
  return invoke("save_trello_credentials", { credentials });
}

export function getGitHubIssueTokenStatus(): Promise<boolean> {
  return invoke("get_github_issue_token_status");
}

export function saveGitHubIssueToken(token: string | null): Promise<boolean> {
  return invoke("save_github_issue_token", { token });
}
