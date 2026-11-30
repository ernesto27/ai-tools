import { useEffect, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { API_KEY_PROVIDERS, getSavedApiKeyStatus, updateSavedApiKey } from "../desktopApiKeys";
import type { ApiKeyProvider, ProviderFlags } from "../desktopApiKeys";
import { Field, Input, OutlineButton, PrimaryButton, SectionHeading } from "./ui";

export function DesktopApiKeySettings() {
  const { t } = useTranslation();
  const [status, setStatus] = useState<ProviderFlags | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [loadFailed, setLoadFailed] = useState(false);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<{
    key: "desktopApiKeyInvalid" | "desktopApiKeysSaveError" | "desktopApiKeySaved" | "desktopApiKeyCleared";
    provider: string;
    error: boolean;
  } | null>(null);

  useEffect(() => {
    let active = true;
    getSavedApiKeyStatus().then(
      (value) => { if (active) setStatus(value); },
      () => { if (active) setLoadFailed(true); },
    );
    return () => { active = false; };
  }, [attempt]);

  async function write(provider: ApiKeyProvider, name: string, value: string | null, form?: HTMLFormElement) {
    if (!status || saving) return;
    setFeedback(null);
    const candidate = value?.trim() ?? null;
    if (candidate !== null && (!candidate || /\p{Cc}/u.test(candidate))) {
      setFeedback({ key: "desktopApiKeyInvalid", provider: name, error: true });
      return;
    }

    setSaving(true);
    try {
      setStatus(await updateSavedApiKey(provider, candidate));
      form?.reset();
      setFeedback({ key: candidate === null ? "desktopApiKeyCleared" : "desktopApiKeySaved", provider: name, error: false });
    } catch {
      setFeedback({ key: "desktopApiKeysSaveError", provider: name, error: true });
    } finally {
      setSaving(false);
    }
  }

  function submit(event: FormEvent<HTMLFormElement>, provider: ApiKeyProvider, name: string) {
    event.preventDefault();
    const form = event.currentTarget;
    const input = form.querySelector("input");
    if (input) void write(provider, name, input.value, form);
  }

  return (
    <section aria-labelledby="desktop-api-keys-title" className="flex max-w-lg flex-col gap-4">
      <SectionHeading id="desktop-api-keys-title">{t("desktopApiKeysTitle")}</SectionHeading>
      <p className="text-sm text-muted">{t("desktopApiKeysHint")}</p>
      {loadFailed ? (
        <div className="flex items-center gap-3">
          <p role="alert" className="text-sm text-bad">{t("desktopApiKeysLoadError")}</p>
          <OutlineButton onClick={() => { setLoadFailed(false); setAttempt((current) => current + 1); }}>
            {t("retry")}
          </OutlineButton>
        </div>
      ) : status === null ? (
        <p role="status" className="text-sm text-muted">{t("loading")}</p>
      ) : API_KEY_PROVIDERS.map(({ id, name }) => (
        <form key={id} data-testid={"desktop-api-key-" + id} className="flex min-w-0 flex-col gap-2"
          onSubmit={(event) => submit(event, id, name)}>
          <Field label={t("desktopApiKeyField", { provider: name })} htmlFor={"desktop-api-key-" + id}>
            <Input id={"desktop-api-key-" + id} type="password" autoComplete="off"
              spellCheck={false} autoCapitalize="off" disabled={saving} />
          </Field>
          <p className="text-sm text-muted" data-testid="key-status">
            {t(status[id] ? "desktopApiKeyPresent" : "desktopApiKeyMissing")}
          </p>
          <div className="flex flex-wrap gap-2">
            <PrimaryButton type="submit" disabled={saving}>
              {t(status[id] ? "desktopApiKeyReplace" : "desktopApiKeySave")}
            </PrimaryButton>
            <OutlineButton disabled={saving || !status[id]}
              onClick={(event) => { void write(id, name, null, event.currentTarget.form ?? undefined); }}>
              {t("desktopApiKeyClear")}
            </OutlineButton>
          </div>
        </form>
      ))}
      {feedback && (
        <p role={feedback.error ? "alert" : "status"} className={feedback.error ? "text-sm text-bad" : "text-sm text-muted"}>
          {t(feedback.key, { provider: feedback.provider })}
        </p>
      )}
    </section>
  );
}
