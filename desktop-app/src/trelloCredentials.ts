import { invoke } from "@tauri-apps/api/core";

type TrelloCredentials = { apiKey: string; token: string };

export function getTrelloCredentialsStatus(): Promise<boolean> {
  return invoke("get_trello_credentials_status");
}

export function saveTrelloCredentials(credentials: TrelloCredentials | null): Promise<boolean> {
  return invoke("save_trello_credentials", { credentials });
}
