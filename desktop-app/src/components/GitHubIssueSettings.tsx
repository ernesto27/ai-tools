import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { getGitHubIssueTokenStatus, saveGitHubIssueToken } from "../githubIssueToken";
import { Field, Input, OutlineButton, PrimaryButton } from "./ui";

export function GitHubIssueSettings() {
  const { t } = useTranslation();
  const [status, setStatus] = useState<"loading" | "saved" | "missing" | "error">("loading");
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState(false);
  const [token, setToken] = useState("");
  const busy = status === "loading" || saving;

  useEffect(() => {
    let active = true;
    void getGitHubIssueTokenStatus()
      .then((present) => { if (active) setStatus(present ? "saved" : "missing"); })
      .catch(() => { if (active) setStatus("error"); });
    return () => { active = false; };
  }, []);

  async function update(value: string | null) {
    setSaving(true);
    setSaveError(false);
    try {
      const present = await saveGitHubIssueToken(value);
      setStatus(present ? "saved" : "missing");
      setToken("");
    } catch {
      setSaveError(true);
    } finally {
      setSaving(false);
    }
  }

  return (
    <section aria-labelledby="github-issue-settings" className="flex max-w-sm flex-col gap-3">
      <h2 id="github-issue-settings" className="text-md font-medium">{t("githubIssue")}</h2>
      {status === "error" ? (
        <p role="alert" className="text-sm text-bad">{t("githubIssueTokenReadError")}</p>
      ) : (
        <p role="status" className="text-sm text-muted">
          {t(status === "loading" ? "githubIssueTokenLoading"
            : status === "saved" ? "githubIssueTokenSaved" : "githubIssueTokenMissing")}
        </p>
      )}
      <Field label={t("githubIssueToken")} hint={t("githubIssueTokenHint")}>
        <Input type="password" autoComplete="off" spellCheck={false} value={token}
          disabled={busy} onChange={(event) => setToken(event.target.value)} />
      </Field>
      <div className="flex flex-wrap gap-2">
        <PrimaryButton disabled={busy || !token.trim()}
          onClick={() => void update(token)}>{t("githubIssueTokenSave")}</PrimaryButton>
        <OutlineButton disabled={busy || status === "missing"}
          onClick={() => void update(null)}>{t("githubIssueTokenClear")}</OutlineButton>
      </div>
      {saveError && <p role="alert" className="text-sm text-bad">{t("githubIssueTokenWriteError")}</p>}
    </section>
  );
}
