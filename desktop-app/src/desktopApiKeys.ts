import { invoke } from "@tauri-apps/api/core";

export const API_KEY_PROVIDERS = [
  { id: "codex", name: "Codex" },
  { id: "claude", name: "Claude" },
] as const;

export type ApiKeyProvider = (typeof API_KEY_PROVIDERS)[number]["id"];
export type ProviderFlags = Record<ApiKeyProvider, boolean>;

export function getSavedApiKeyStatus() {
  return invoke<ProviderFlags>("get_saved_api_key_status");
}

export function updateSavedApiKey(provider: ApiKeyProvider, value: string | null) {
  return invoke<ProviderFlags>("update_saved_api_key", { provider, value });
}

export function getRepoApiKeyPreferences(path: string) {
  return invoke<ProviderFlags>("get_repo_api_key_preferences", { path });
}

export function setRepoApiKeyPreferences(path: string, preferences: ProviderFlags) {
  return invoke<ProviderFlags>("set_repo_api_key_preferences", { path, preferences });
}
