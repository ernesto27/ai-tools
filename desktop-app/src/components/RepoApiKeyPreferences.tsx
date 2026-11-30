import { useEffect, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { API_KEY_PROVIDERS, getRepoApiKeyPreferences, setRepoApiKeyPreferences } from "../desktopApiKeys";
import type { ProviderFlags } from "../desktopApiKeys";
import { Checkbox, OutlineButton, PrimaryButton, SectionHeading } from "./ui";

export function RepoApiKeyPreferences({ repoPath }: { repoPath: string }) {
  const { t } = useTranslation();
  const [saved, setSaved] = useState<ProviderFlags | null>(null);
  const [draft, setDraft] = useState<ProviderFlags | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [loadFailed, setLoadFailed] = useState(false);
  const [saving, setSaving] = useState(false);
  const [result, setResult] = useState<"saved" | "failed" | null>(null);

  useEffect(() => {
    let active = true;
    getRepoApiKeyPreferences(repoPath).then(
      (preferences) => {
        if (!active) return;
        setSaved(preferences);
        setDraft(preferences);
      },
      () => { if (active) setLoadFailed(true); },
    );
    return () => { active = false; };
  }, [repoPath, attempt]);

  const changed = draft && saved && (draft.codex !== saved.codex || draft.claude !== saved.claude);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!draft || !changed || saving) return;
    setSaving(true);
    setResult(null);
    try {
      const preferences = await setRepoApiKeyPreferences(repoPath, draft);
      setSaved(preferences);
      setDraft(preferences);
      setResult("saved");
    } catch {
      setResult("failed");
    } finally {
      setSaving(false);
    }
  }

  return (
    <section aria-labelledby="repo-api-keys-title" className="flex max-w-lg flex-col gap-3">
      <SectionHeading id="repo-api-keys-title">{t("desktopApiKeysTitle")}</SectionHeading>
      <p className="text-sm text-muted">{t("repoApiKeysHint")}</p>
      {loadFailed ? (
        <div className="flex items-center gap-3">
          <p role="alert" className="text-sm text-bad">{t("repoApiKeysLoadError")}</p>
          <OutlineButton onClick={() => { setLoadFailed(false); setAttempt((current) => current + 1); }}>
            {t("retry")}
          </OutlineButton>
        </div>
      ) : draft === null ? (
        <p role="status" className="text-sm text-muted">{t("loading")}</p>
      ) : (
        <form className="flex flex-col items-start gap-2" onSubmit={(event) => { void save(event); }}>
          {API_KEY_PROVIDERS.map(({ id, name }) => (
            <Checkbox key={id} id={"repo-api-key-" + id} checked={draft[id]} disabled={saving} onChange={(event) => {
              setDraft({ ...draft, [id]: event.target.checked });
              setResult(null);
            }}>
              {t("repoApiKeyUseSaved", { provider: name })}
            </Checkbox>
          ))}
          <PrimaryButton type="submit" data-testid="save-repo-api-key-preferences" disabled={!changed || saving}>
            {t(saving ? "saving" : "repoApiKeysSave")}
          </PrimaryButton>
          {result === "saved" && <p role="status" className="text-sm text-muted">{t("repoApiKeysSaved")}</p>}
          {result === "failed" && <p role="alert" className="text-sm text-bad">{t("repoApiKeysSaveError")}</p>}
        </form>
      )}
    </section>
  );
}
