import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { getJiraCredentialsStatus, saveJiraCredentials } from "../taskSourceCredentials";
import { Field, Input, OutlineButton, PrimaryButton } from "./ui";

const emptyDraft = { site: "", email: "", token: "" };

export function JiraSettings() {
  const { t } = useTranslation();
  const [savedSite, setSavedSite] = useState<string | null>(null);
  const [draft, setDraft] = useState(emptyDraft);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [readError, setReadError] = useState(false);
  const [writeError, setWriteError] = useState<"invalidJiraCredentials" | "jiraCredentialsWriteError" | null>(null);
  const busy = loading || saving;

  useEffect(() => {
    let active = true;
    void getJiraCredentialsStatus()
      .then((site) => { if (active) setSavedSite(site); })
      .catch(() => { if (active) setReadError(true); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  async function update(clear: boolean) {
    setSaving(true);
    setWriteError(null);
    try {
      setSavedSite(await saveJiraCredentials(clear ? null : draft));
      setReadError(false);
      setDraft(emptyDraft);
    } catch (error) {
      setWriteError(error === "invalidJiraCredentials" ? error : "jiraCredentialsWriteError");
    } finally {
      setSaving(false);
    }
  }

  return (
    <section aria-labelledby="jira-settings" className="flex min-w-0 flex-col gap-3">
      <h2 id="jira-settings" className="text-md font-medium">Jira</h2>
      {readError ? (
        <p role="alert" className="text-sm text-bad">{t("jiraCredentialsReadError")}</p>
      ) : (
        <p role="status" className="text-sm text-muted [overflow-wrap:anywhere]">
          {loading ? t("jiraCredentialsLoading")
            : savedSite ? t("jiraCredentialsSaved", { site: savedSite })
            : t("jiraCredentialsMissing")}
        </p>
      )}
      <Field label={t("jiraSite")}>
        <Input type="url" placeholder="https://your-team.atlassian.net" autoComplete="off" spellCheck={false}
          value={draft.site} disabled={busy}
          onChange={(event) => setDraft({ ...draft, site: event.target.value })} />
      </Field>
      <Field label={t("jiraEmail")}>
        <Input type="email" autoComplete="off" spellCheck={false}
          value={draft.email} disabled={busy}
          onChange={(event) => setDraft({ ...draft, email: event.target.value })} />
      </Field>
      <Field label={t("jiraApiToken")}>
        <Input type="password" autoComplete="off" spellCheck={false}
          value={draft.token} disabled={busy}
          onChange={(event) => setDraft({ ...draft, token: event.target.value })} />
      </Field>
      <div className="flex flex-wrap gap-2">
        <PrimaryButton disabled={busy || !draft.site.trim() || !draft.email.trim() || !draft.token.trim()}
          onClick={() => void update(false)}>{t("saveCredentials")}</PrimaryButton>
        <OutlineButton disabled={busy || (!savedSite && !readError)}
          onClick={() => void update(true)}>{t("clearCredentials")}</OutlineButton>
      </div>
      {writeError && <p role="alert" className="text-sm text-bad">{t(writeError)}</p>}
    </section>
  );
}
