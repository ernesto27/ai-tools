import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { getTrelloCredentialsStatus, saveTrelloCredentials } from "../trelloCredentials";
import { Field, Input, OutlineButton, PrimaryButton } from "./ui";

export function TrelloSettings() {
  const { t } = useTranslation();
  const [configured, setConfigured] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [statusError, setStatusError] = useState(false);
  const [saveError, setSaveError] = useState(false);
  const [apiKey, setApiKey] = useState("");
  const [token, setToken] = useState("");

  useEffect(() => {
    let active = true;
    void getTrelloCredentialsStatus()
      .then((present) => { if (active) setConfigured(present); })
      .catch(() => { if (active) setStatusError(true); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  async function update(clear: boolean) {
    setSaving(true);
    setSaveError(false);
    try {
      setConfigured(await saveTrelloCredentials(clear ? null : { apiKey, token }));
      setStatusError(false);
      setApiKey("");
      setToken("");
    } catch {
      setSaveError(true);
    } finally {
      setSaving(false);
    }
  }

  return (
    <section aria-labelledby="trello-settings" className="flex max-w-sm flex-col gap-3">
      <h2 id="trello-settings" className="text-md font-medium">{t("trello")}</h2>
      {statusError ? (
        <p role="alert" className="text-sm text-bad">{t("trelloCredentialsReadError")}</p>
      ) : (
        <p role="status" className="text-sm text-muted">
          {t(loading ? "trelloCredentialsLoading" : configured ? "trelloCredentialsSaved" : "trelloCredentialsMissing")}
        </p>
      )}
      <Field label={t("trelloApiKey")}>
        <Input type="password" autoComplete="off" spellCheck={false} value={apiKey}
          disabled={loading || saving} onChange={(event) => setApiKey(event.target.value)} />
      </Field>
      <Field label={t("trelloApiToken")}>
        <Input type="password" autoComplete="off" spellCheck={false} value={token}
          disabled={loading || saving} onChange={(event) => setToken(event.target.value)} />
      </Field>
      <div className="flex flex-wrap gap-2">
        <PrimaryButton disabled={loading || saving || !apiKey.trim() || !token.trim()}
          onClick={() => void update(false)}>{t("trelloCredentialsSave")}</PrimaryButton>
        <OutlineButton disabled={loading || saving || (!configured && !statusError)}
          onClick={() => void update(true)}>{t("trelloCredentialsClear")}</OutlineButton>
      </div>
      {saveError && <p role="alert" className="text-sm text-bad">{t("trelloCredentialsWriteError")}</p>}
    </section>
  );
}
