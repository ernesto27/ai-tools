import { AppMessageError, toUiMessage, messageText, type UiMessage } from "../messages";
import { useTranslation } from "react-i18next";
import { useEffect, useMemo, useRef, useState } from "react";
import { AGENTS, CONFIG_STAGES } from "../data";
import { Checkbox, Crumb, Field, Input, OutlineButton, PrimaryButton, SectionHeading, Select, Title } from "../components/ui";
import { open } from "@tauri-apps/plugin-dialog";
import { invoke } from "@tauri-apps/api/core";
import { DeleteConfirmationDialog } from "../components/DeleteConfirmationDialog";
import { Dot } from "../components/Dot";
import { FactoryProfileSelect } from "../components/FactoryProfileSelect";
import { ProfileNameDialog } from "../components/ProfileNameDialog";
import { StatusMessage } from "../components/StatusMessage";
import { ModelAutocomplete } from "../components/ModelAutocomplete";
import { SkillAutocomplete } from "../components/SkillAutocomplete";
import { TextAutocomplete } from "../components/TextAutocomplete";
import { agentModelSources } from "../agentModelSources";
import { useAgentModels } from "../hooks/useAgentModels";
import { useCustomPrompts } from "../hooks/useCustomPrompts";
import { useSkills } from "../hooks/useSkills";
import { configToForm, formToConfig, invalidReviewerNames, mergeConfigEdits, withReviewers } from "../config";
import type { FactoryConfig, StageSettings } from "../config";
import { loadGlobalConfiguration, loadRepositoryConfiguration, useFactoryProfiles, type FactoryProfile } from "../factoryProfiles";

const FLAGS = [
  { key: "push", hint: "commitPush" },
  { key: "pr", hint: "openAPr" },
  { key: "hn", hint: "hostNetwork" },
] as const;

type FlagKey = (typeof FLAGS)[number]["key"];

const EFFORT_OPTIONS = ["low", "medium", "high", "xhigh"] as const;

const FORM_GRID = "grid grid-cols-1 gap-4 pt-5 pb-8 @min-[400px]:grid-cols-2 @min-[800px]:grid-cols-4";

type Props = { scope: "global" } | { scope: "repository"; repo: string; repoPath: string };

interface BaseImageSuggestions {
  names: string[];
  emptyMessage: "loadingBaseImages" | "noMatchingBaseImages" | "couldNotLoadBaseImages";
}

type ProfileDialog = { trigger: HTMLButtonElement } & (
  { action: "create" } | { action: "rename" | "delete"; id: string }
);

export function Config(props: Props) {
  const { t } = useTranslation();
  const isGlobal = props.scope === "global";
  const repoPath = props.scope === "repository" ? props.repoPath : null;
  const skills = useSkills(repoPath);
  const customPrompts = new Map(useCustomPrompts(repoPath).map(({ stage, path }) => [stage, path]));
  const [agent, setAgent] = useState("codex");
  const [model, setModel] = useState("");
  const [effort, setEffort] = useState("medium");
  const [baseImage, setBaseImage] = useState("");
  const [baseImages, setBaseImages] = useState<BaseImageSuggestions>({
    names: [], emptyMessage: "loadingBaseImages",
  });
  const [stageSettings, setStageSettings] = useState<Record<string, StageSettings>>(() =>
    Object.fromEntries(CONFIG_STAGES.map((s) => [s.key, { agent: s.agent, model: "", effort: "medium", customSkill: s.skill }])),
  );
  const [flags, setFlags] = useState<Record<FlagKey, boolean>>({ push: false, pr: false, hn: false });
  const [off, setOff] = useState<Record<string, boolean>>({});
  const [saveFindings, setSaveFindings] = useState(false);
  const [documents, setDocuments] = useState<string[]>([]);
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [saveError, setSaveError] = useState<UiMessage | null>(null);
  const [saveMessage, setSaveMessage] = useState<UiMessage | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<UiMessage | null>(null);
  const [loadAttempt, setLoadAttempt] = useState(0);
  const [loadedConfig, setLoadedConfig] = useState<FactoryConfig | null>(null);
  const [initialConfig, setInitialConfig] = useState<FactoryConfig | null>(null);
  const [profileId, setProfileId] = useState("");
  const [profileDialog, setProfileDialog] = useState<ProfileDialog | null>(null);
  const renamedProfileId = useRef<string | null>(null);
  const confirmingDiscard = useRef(false);
  const newProfileButton = useRef<HTMLButtonElement>(null);
  const focusNewProfile = useRef(false);
  const profileList = useFactoryProfiles(null, isGlobal);
  const hasSelection = !isGlobal || profileId !== "";
  const usesOpenCode = agent === "opencode" || CONFIG_STAGES.some(
    ({ key }) => !off[key] && stageSettings[key].agent === "opencode",
  );
  const openCodeModels = useAgentModels(
    agentModelSources.get("opencode")?.command,
    hasSelection && !loading && !loadError && usesOpenCode,
  );
  const [reviewerDraft, setReviewerDraft] = useState<string | null>(null);
  const profileLabel = profileList.profiles.find(({ id }) => id === profileId)?.name ?? profileId;

  useEffect(() => {
    let active = true;
    invoke<{ name: string }[]>("list_docker_images")
      .then((images) => {
        if (active) setBaseImages({ names: [...new Set(images.map(({ name }) => name))].sort(), emptyMessage: "noMatchingBaseImages" });
      })
      .catch(() => {
        if (active) setBaseImages({ names: [], emptyMessage: "couldNotLoadBaseImages" });
      });
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (renamedProfileId.current === profileId) {
      renamedProfileId.current = null;
      return;
    }
    let active = true;
    setLoading(true);
    setLoadError(null);
    setSaveError(null);
    setSaveMessage(null);
    setLoadedConfig(null);
    setDirty(false);
    setReviewerDraft(null);

    const configuration = repoPath !== null
      ? loadRepositoryConfiguration(repoPath)
      : profileId ? loadGlobalConfiguration(profileId) : Promise.resolve(null);
    configuration
      .then((config) => {
        if (!active) return;
        const form = configToForm(config);
        setAgent(form.agent);
        setModel(form.model);
        setEffort(form.effort);
        setBaseImage(form.baseImage);
        setStageSettings(form.stageSettings);
        setFlags(form.flags);
        setOff(form.off);
        setSaveFindings(form.saveFindings);
        setDocuments(form.documents);
        setLoadedConfig(config);
        setInitialConfig(formToConfig(form));
        setSaved(config !== null);
      })
      .catch((error) => {
        if (active) setLoadError(toUiMessage(error));
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => { active = false; };
  }, [repoPath, profileId, loadAttempt]);

  useEffect(() => {
    if (!loading && !profileDialog && focusNewProfile.current) {
      focusNewProfile.current = false;
      newProfileButton.current?.focus({ preventScroll: true });
    }
  }, [loading, profileDialog]);

  async function replaceDraft(action: () => void) {
    if (confirmingDiscard.current) return;
    confirmingDiscard.current = true;
    try {
      // The Tauri dialog plugin makes window.confirm asynchronous in the desktop app.
      if (!dirty || await window.confirm(t("discardFactoryProfileEdits"))) action();
    } catch (error) {
      setSaveError(toUiMessage(error));
    } finally {
      confirmingDiscard.current = false;
    }
  }

  function selectProfile(id: string) {
    if (id === profileId) return;
    setLoading(true);
    setProfileId(id);
  }

  async function submitProfileName(name: string) {
    if (profileDialog?.action === "rename") {
      const profile = await invoke<FactoryProfile>("rename_global_factory_profile", { id: profileDialog.id, name });
      if (profile.id !== profileId) {
        if (loadError) {
          focusNewProfile.current = true;
          selectProfile(profile.id);
        } else {
          renamedProfileId.current = profile.id;
          setProfileId(profile.id);
        }
      }
    } else {
      const profile = await invoke<FactoryProfile>("create_global_factory_profile", {
        name, config: formToConfig(configToForm(null)),
      });
      focusNewProfile.current = true;
      selectProfile(profile.id);
    }
    profileList.reload();
  }

  async function deleteProfile(id: string) {
    try {
      await invoke("delete_global_factory_profile", { id });
    } catch (error) {
      if (typeof error === "object" && error !== null && "schedules" in error
        && Array.isArray(error.schedules) && error.schedules.every((name) => typeof name === "string")) {
        throw new AppMessageError({
          key: "factoryProfileInSchedules",
          values: { schedules: error.schedules.join(", ") },
        });
      }
      throw error;
    }
    focusNewProfile.current = true;
    selectProfile("");
    profileList.reload();
  }

  // Every edit marks the form dirty until Save is pressed.
  const edit = <T,>(fn: (v: T) => void) => (v: T) => {
    fn(v);
    setDirty(true);
    setSaveMessage(null);
  };

  const editStage = (key: string, field: keyof StageSettings, value: string) => {
    setStageSettings((current) => ({ ...current, [key]: { ...current[key], [field]: value } }));
    setDirty(true);
    setSaveMessage(null);
  };

  async function addDocument() {
    const path = await open({
      directory: false,
      multiple: false,
    });

    if (!path) return;

    setDocuments((current) =>
      current.includes(path) ? current : [...current, path],
    );
    setDirty(true);
    setSaveMessage(null);
  }

  const formConfig = useMemo(() => formToConfig({ agent, model, effort, baseImage, stageSettings, flags, off, saveFindings, documents }),
    [agent, model, effort, baseImage, stageSettings, flags, off, saveFindings, documents]);
  const mergedConfig = loadedConfig && initialConfig
    ? mergeConfigEdits(loadedConfig, initialConfig, formConfig) : formConfig;
  const savedReviewers = loadedConfig?.agentSandbox?.run?.reviewers?.join(", ") ?? "";
  const badReviewers = reviewerDraft === null ? [] : invalidReviewerNames(reviewerDraft);
  const config = isGlobal && reviewerDraft !== null ? withReviewers(mergedConfig, reviewerDraft) : mergedConfig;
  const saveDisabled = !hasSelection || saving || loading || !!loadError || badReviewers.length > 0;
  const json = JSON.stringify(config, null, 2);

  async function saveConfig() {
    if (saveDisabled) return;
    setSaving(true);
    setSaveError(null);
    setSaveMessage(null);

    try {
      if (repoPath === null) {
        await invoke("update_global_factory_profile", { id: profileId, config });
        setSaveMessage({ key: "factoryProfileSaved" });
      } else {
        await invoke(loadedConfig ? "update_factory_config" : "create_factory_config", { path: repoPath, config });
        setSaveMessage({ key: "softwareFactoryJsonSavedInPath", values: { path: repoPath } });
      }
      setLoadedConfig(config);
      setReviewerDraft(null);
      setInitialConfig(formConfig);
      setSaved(true);
      setDirty(false);
    } catch (error) {
      setSaveError(toUiMessage(error));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="config-form flex w-full min-w-0 flex-col gap-9">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-col gap-1">
          {props.scope === "repository" && <Crumb>{props.repo} · {props.repoPath}</Crumb>}
          <Title>{t("config")}</Title>
        </div>
        <div className="flex items-center gap-4 text-md">
          {hasSelection && (
            <span role="status" className="text-muted">{loading ? t("loading") : loadError ? t("couldNotLoad") : saving ? t("saving") : dirty ? t("unsavedChanges") : saved ? t("saved") : t("notSaved")}</span>
          )}
          <PrimaryButton disabled={saveDisabled} onClick={saveConfig}>{saving ? t("saving") : t("save")}</PrimaryButton>
        </div>
      </header>
      {isGlobal ? (
        <div className="flex min-w-0 flex-col gap-2">
          <div className="flex flex-wrap items-center gap-3">
            <FactoryProfileSelect profiles={profileList.profiles} value={profileId} disabled={saving || loading}
              leading={[{ value: "", label: t("chooseFactoryProfile"), disabled: true }]}
              fallbackLabel={profileId || undefined}
              onChange={(id) => { void replaceDraft(() => selectProfile(id)); }} />
            <OutlineButton ref={newProfileButton} disabled={saving || loading} onClick={(event) => {
              const trigger = event.currentTarget;
              void replaceDraft(() => setProfileDialog({ action: "create", trigger }));
            }}>+ {t("newFactoryProfile")}</OutlineButton>
            {profileId && (
              <>
                <OutlineButton disabled={saving || loading} onClick={(event) =>
                  setProfileDialog({ action: "rename", id: profileId, trigger: event.currentTarget })
                }>{t("renameFactoryProfile")}</OutlineButton>
                <OutlineButton disabled={saving || loading} onClick={(event) =>
                  setProfileDialog({ action: "delete", id: profileId, trigger: event.currentTarget })
                }>{t("deleteFactoryProfile")}</OutlineButton>
              </>
            )}
          </div>
          {!profileList.loading && !profileList.error && profileList.profiles.length === 0 && (
            <p role="status" className="text-sm text-muted">{t("noGlobalFactoryProfiles")}</p>
          )}
          {profileList.error && (
            <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-bad">
              <span>{t("couldNotListFactoryProfiles")} {messageText(profileList.error, t)}</span>
              <OutlineButton onClick={profileList.reload}>{t("retry")}</OutlineButton>
            </div>
          )}
        </div>
      ) : (
        <p className="text-sm text-muted">{t("editingRepositoryFactoryConfig")}</p>
      )}
      {profileDialog?.action === "delete" && (
        <DeleteConfirmationDialog name={profileDialog.id} title={t("deleteFactoryProfile")}
          description={t("deleteFactoryProfileDescription", { name: profileDialog.id })}
          pendingLabel={t("deletingFactoryProfile")} trigger={profileDialog.trigger}
          onDelete={() => deleteProfile(profileDialog.id)} onClose={() => setProfileDialog(null)} />
      )}
      {profileDialog && profileDialog.action !== "delete" && (
        <ProfileNameDialog title={t(profileDialog.action === "rename" ? "renameFactoryProfile" : "newFactoryProfile")}
          initialName={profileDialog.action === "rename" ? profileDialog.id : ""} trigger={profileDialog.trigger}
          onSubmit={submitProfileName} onClose={() => setProfileDialog(null)} />
      )}
      {saveMessage && <StatusMessage message={messageText(saveMessage, t)} />}
      {saveError && <p role="alert" className="text-sm text-bad">{messageText(saveError, t)}</p>}
      {loadError && (
        <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-bad">
          <span>{messageText(loadError, t)}</span>
          <OutlineButton disabled={loading} onClick={() => {
            setLoading(true);
            setLoadAttempt((attempt) => attempt + 1);
          }}>{t("retry")}</OutlineButton>
        </div>
      )}

      {skills.loading && <p id="skills-loading" role="status" className="text-sm text-muted">{t("loadingSkills")}</p>}
      {skills.error && (
        <div id="skills-error" role="alert" className="flex flex-wrap items-center gap-3 text-sm text-bad">
          <span>{t("couldNotLoadSkills")} {skills.error}</span>
          <OutlineButton onClick={skills.retry}>{t("retry")}</OutlineButton>
        </div>
      )}

      {hasSelection && <div className="flex flex-wrap items-start gap-8">
        <fieldset disabled={saving || loading || !!loadError} className="@container m-0 flex min-w-0 flex-[1.2_1_520px] flex-col border-0 p-0">
          <SectionHeading>{t("agentDefaults")}</SectionHeading>
          <div className={FORM_GRID}>
            <Field label={t("agent")}>
              <Select value={agent} onChange={(e) => edit(setAgent)(e.target.value)}>
                {!AGENTS.includes(agent) && <option value={agent}>{agent || t("agentDefault")}</option>}
                {AGENTS.map((a) => (
                  <option key={a} value={a}>
                    {a}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t("model")} htmlFor="default-model">
              <ModelAutocomplete
                key={agent}
                id="default-model"
                agent={agent}
                openCodeModels={openCodeModels}
                value={model}
                placeholder={t("agentDefaultPlaceholder")}
                disabled={saving || loading || !!loadError}
                onChange={edit(setModel)}
              />
            </Field>
            <Field label={t("effort")}>
              <Select value={effort} onChange={(e) => edit(setEffort)(e.target.value)}>
                {!EFFORT_OPTIONS.some((value) => value === effort) && <option value={effort}>{effort}</option>}
                {EFFORT_OPTIONS.map((value) => (
                  <option key={value} value={value}>{t(value)}</option>
                ))}
              </Select>
            </Field>
            <Field label={t("baseImage")} htmlFor="base-image">
              <TextAutocomplete
                id="base-image"
                label={t("baseImage")}
                suggestionsLabel={t("baseImageSuggestions")}
                emptyMessage={t(baseImages.emptyMessage)}
                options={baseImages.names}
                value={baseImage}
                placeholder={t("optional")}
                disabled={saving || loading || !!loadError}
                mono
                onChange={edit(setBaseImage)}
              />
            </Field>
          </div>

          {isGlobal && (
            <div className="flex flex-col gap-2 pb-8">
              <Field label={t("prReviewersOptional")} hint={t("prReviewersHint")}>
                <Input className="w-full" placeholder="alice, bob" value={reviewerDraft ?? savedReviewers}
                  autoCapitalize="none" spellCheck={false}
                  aria-invalid={badReviewers.length > 0 || undefined}
                  onChange={(event) => edit(setReviewerDraft)(event.target.value)} />
              </Field>
              {badReviewers.length > 0 && (
                <p role="alert" className="text-sm break-words text-bad">
                  {t("prReviewersInvalid", { names: badReviewers.join(", ") })}
                </p>
              )}
            </div>
          )}

          <SectionHeading>Git</SectionHeading>
          <div className="flex flex-wrap gap-x-8 gap-y-2 pt-4 pb-8 text-base">
            {FLAGS.map((f) => (
              <Checkbox key={f.key} checked={flags[f.key]} onChange={() => edit(setFlags)({ ...flags, [f.key]: !flags[f.key] })}>
                <span className="font-mono">{f.key}</span>
                <span className="text-sm text-muted">{t(f.hint)}</span>
              </Checkbox>
            ))}
          </div>

          <SectionHeading>{t("stages")}</SectionHeading>
          <p className="pt-3 pb-5 text-sm text-muted">{t("setOverridesForEachStageEmptyAgentAndModelValuesUseTheDefaultsAbove")}</p>
          <div className="flex flex-col gap-4 pb-8">
            {CONFIG_STAGES.map((s) => (
              <div key={s.key} className={`flex flex-col gap-4 rounded-lg border border-line p-5 ${off[s.key] ? "bg-canvas" : "bg-field"}`}>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="text-base font-medium">{t(s.label)}</h3>
                  <div className="flex flex-wrap items-center gap-4">
                    {s.key === "securityReview" && (
                      <Checkbox tight className="text-sm" disabled={!!off[s.key]} checked={saveFindings} onChange={() => edit(setSaveFindings)(!saveFindings)}>
                        {t("saveFindings")}
                      </Checkbox>
                    )}
                    <Checkbox
                      tight
                      className="text-sm"
                      aria-label={t("disableStage", { stage: t(s.label) })}
                      checked={!!off[s.key]}
                      onChange={() => edit(setOff)({ ...off, [s.key]: !off[s.key] })}
                    >
                      {t("disabled")}
                    </Checkbox>
                  </div>
                </div>
                {customPrompts.has(s.key) && (
                  <p id={`${s.key}-custom-prompt`} className={`-mt-2 flex min-w-0 flex-wrap items-center gap-x-2 text-sm text-info ${off[s.key] ? "opacity-50" : ""}`}>
                    <Dot color="var(--color-info)" />
                    <span>{t("customPrompt")} ·</span>
                    <code className="min-w-0 break-all">{customPrompts.get(s.key)}</code>
                  </p>
                )}
                <fieldset disabled={!!off[s.key]} aria-label={t("stageSettings", { stage: t(s.label) })} className="m-0 grid min-w-0 grid-cols-1 gap-4 border-0 p-0 disabled:opacity-50 @min-[400px]:grid-cols-2 @min-[800px]:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)_minmax(0,0.8fr)_minmax(0,1.2fr)]">
                  <Field label={t("agent")}>
                    <Select className="min-w-0 w-full" value={stageSettings[s.key].agent} onChange={(e) => editStage(s.key, "agent", e.target.value)}>
                      <option value="">{t("useSharedAgent")}</option>
                      {stageSettings[s.key].agent && !AGENTS.includes(stageSettings[s.key].agent) && <option value={stageSettings[s.key].agent}>{stageSettings[s.key].agent}</option>}
                      {AGENTS.map((a) => <option key={a} value={a}>{a}</option>)}
                    </Select>
                  </Field>
                  <Field label={t("model")} htmlFor={`${s.key}-model`}>
                    <ModelAutocomplete
                      key={stageSettings[s.key].agent || agent}
                      id={`${s.key}-model`}
                      agent={stageSettings[s.key].agent || agent}
                      openCodeModels={openCodeModels}
                      value={stageSettings[s.key].model}
                      disabled={saving || loading || !!loadError || !!off[s.key]}
                      onChange={(value) => editStage(s.key, "model", value)}
                    />
                  </Field>
                  <Field label={t("effort")}>
                    <Select className="min-w-0 w-full" value={stageSettings[s.key].effort} onChange={(e) => editStage(s.key, "effort", e.target.value)}>
                      {!EFFORT_OPTIONS.some((value) => value === stageSettings[s.key].effort) && <option value={stageSettings[s.key].effort}>{stageSettings[s.key].effort}</option>}
                      {EFFORT_OPTIONS.map((value) => (
                        <option key={value} value={value}>{t(value)}</option>
                      ))}
                    </Select>
                  </Field>
                  {s.key !== "implementation" && (
                    <Field label={t("customSkill")} htmlFor={`${s.key}-skill`}>
                      {isGlobal ? (
                        <Input id={`${s.key}-skill`} className="w-full" value={stageSettings[s.key].customSkill}
                          disabled={saving || loading || !!loadError || !!off[s.key]}
                          onChange={(event) => editStage(s.key, "customSkill", event.target.value)} />
                      ) : (
                        <SkillAutocomplete
                          key={`${repoPath}-${s.key}`}
                          id={`${s.key}-skill`}
                          value={stageSettings[s.key].customSkill}
                          names={skills.names}
                          disabled={saving || loading || !!loadError || !!off[s.key] || skills.loading || !!skills.error}
                          onChange={(value) => editStage(s.key, "customSkill", value)}
                        />
                      )}
                    </Field>
                  )}
                </fieldset>
              </div>
            ))}
          </div>

          <SectionHeading>{t("documents")}</SectionHeading>
          <div className="flex flex-col font-mono text-md">
            {documents.map((doc) => (
              <div key={doc} className="flex min-h-11 items-center justify-between border-b border-line">
                {doc}
                <button
                  type="button"
                  aria-label={t("removeDocument", { document: doc })}
                  className="size-9 text-xl text-muted hover:text-ink"
                  onClick={() => edit(setDocuments)(documents.filter((d) => d !== doc))}
                >
                  ×
                </button>
              </div>
            ))}
            {documents.length === 0 && <p className="py-3 font-sans text-sm text-muted">{t("noDocumentsAdded")}</p>}
            <button
              type="button"
              onClick={addDocument}
              className="min-h-10 self-start font-sans text-md underline-offset-4 hover:underline"
            >
              {t("addDocument")}
            </button>
          </div>
        </fieldset>

        <aside aria-labelledby="json-h" className="sticky top-0 flex min-w-0 flex-[1_1_440px] flex-col gap-2.5">
          <h2 id="json-h" className="font-mono text-sm font-normal break-words text-muted">
            {profileId ? profileLabel : "software-factory.json"}
          </h2>
          <pre className="overflow-x-auto rounded-md bg-panel p-4 font-mono text-sm leading-[1.7] whitespace-pre">{loading ? t("loadingConfiguration") : loadError ? t("configurationUnavailable") : json}</pre>
        </aside>
      </div>}
    </div>
  );
}
