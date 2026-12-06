import { toUiMessage, messageText, type UiMessage } from "../messages";
import { useTranslation } from "react-i18next";
import { useEffect, useState } from "react";
import { applyTaskInputs, invalidReviewerNames, withResumeBranch, type FactoryConfig } from "../config";
import { loadFactoryConfiguration, useFactoryProfiles } from "../factoryProfiles";
import { FactoryProfileSelect } from "../components/FactoryProfileSelect";
import { useBranchRuns } from "../hooks/useBranchRuns";
import { stageLabel, statusClass, statusLabel } from "../runStatus";
import { RunTaskInput, createTaskFiles, type TaskFile, type TaskSource, type TaskValues } from "../components/RunTaskInput";
import type { DesktopRuns } from "../hooks/useDesktopRuns";
import { RUN_MODE, type Navigate, type NewRunMode } from "../router";
import { getTrelloCredentialsStatus } from "../trelloCredentials";
import {
  Checkbox,
  Crumb,
  Field,
  Input,
  OutlineButton,
  PrimaryButton,
  SectionHeading,
  Tabs,
  Title,
} from "../components/ui";

const MODES = [
  [RUN_MODE.RUN, "run"],
  [RUN_MODE.CONTINUE, "continue"],
  [RUN_MODE.RESUME, "resume"],
] as const;

const RESUMABLE_STATUSES = new Set(["FAILED", "INTERRUPTED"]);

const MODE_DESC: Record<NewRunMode, string> = {
  [RUN_MODE.RUN]: "fullWorkflowImplementReviewClassifyRiskExplain",
  [RUN_MODE.CONTINUE]: "rerunImplementationAndLaterStagesOnTheExistingResumeBranchWorktree",
  [RUN_MODE.RESUME]: "pickUpAnInterruptedRunFromItsLogFolder",
};

interface Props {
  desktopRuns: DesktopRuns;
  repo: string;
  branch: string;
  mode: NewRunMode;
  onModeChange: (mode: NewRunMode) => void;
  navigate: Navigate;
  repoPath: string;
}

function savedTaskSource(values: TaskValues, configured: unknown): TaskSource {
  const savedSource = (["task", "file", "folder", "jira", "trello"] as const)
    .find((source) => source === configured);
  if (savedSource) return savedSource;
  if (values.task.trim()) return "task";
  if (values.file.some(({ path }) => path.trim())) return "file";
  if (values.folder.trim()) return "folder";
  if (values.jira.trim()) return "jira";
  return values.trello.trim() ? "trello" : "task";
}

type TrelloStatus = "loading" | "ready" | "missing" | "error";

export function NewRun({ repo, repoPath, branch, mode, onModeChange, navigate, desktopRuns }: Props) {
  const { t } = useTranslation();
  const [loadSavedInputs, setLoadSavedInputs] = useState(mode !== RUN_MODE.RUN);
  const [source, setSource] = useState<TaskSource>("task");
  const [imageFiles, setImageFiles] = useState<TaskFile[]>(() => createTaskFiles([]));
  const [runBranch, setRunBranch] = useState("");
  const [reviewerEdit, setReviewerEdit] = useState<string | null>(null);
  const [verification, setVerification] = useState({ mode, skip: false });
  const [taskValues, setTaskValues] = useState<TaskValues>(() => ({
    task: "", file: createTaskFiles([]), folder: "", jira: "", trello: "",
  }));
  const [selectedRunName, setSelectedRunName] = useState<string | null>(null);
  const branchRuns = useBranchRuns(repoPath, branch);
  const resumableRuns = branchRuns.entries.filter((entry) => {
    const lastStatus = entry.stages[entry.stages.length - 1]?.status;
    return !entry.error && lastStatus !== undefined && RESUMABLE_STATUSES.has(lastStatus);
  }).reverse();
  const selectedRun = resumableRuns.find((entry) => entry.name === selectedRunName);
  const [loadedConfig, setLoadedConfig] = useState<FactoryConfig | null>(null);
  const [loadingConfig, setLoadingConfig] = useState(true);
  const [configError, setConfigError] = useState<UiMessage | null>(null);
  const [saveError, setSaveError] = useState<UiMessage | null>(null);
  const [loadAttempt, setLoadAttempt] = useState(0);
  const [profileId, setProfileId] = useState("");
  const profileList = useFactoryProfiles(repoPath);

  useEffect(() => {
    let active = true;

    setLoadingConfig(true);
    setConfigError(null);
    setLoadedConfig(null);
    setSaveError(null);

    loadFactoryConfiguration(repoPath, profileId)
      .then((config) => {
        if (!active) return;

        setLoadedConfig(config);
        const defaults = loadSavedInputs ? config : null;
        setRunBranch(defaults?.agentSandbox?.branch ?? "");
        setReviewerEdit(null);
        const values: TaskValues = {
          task: defaults?.agentSandbox?.run?.query ?? "",
          file: createTaskFiles(defaults?.agentSandbox?.run?.filePrompt ?? []),
          folder: defaults?.taskFolder ?? "",
          jira: defaults?.jiraUrl ?? "",
          trello: defaults?.trelloUrl ?? "",
        };
        setTaskValues(values);
        setSource(savedTaskSource(values, defaults?.desktopTaskSource));
      })
      .catch((error) => {
        if (active) setConfigError(toUiMessage(error));
      })
      .finally(() => {
        if (active) setLoadingConfig(false);
      });

    return () => {
      active = false;
    };
  }, [repoPath, profileId, loadAttempt, loadSavedInputs]);

  const [trelloStatus, setTrelloStatus] = useState<TrelloStatus>("loading");
  const choosingTrello = mode !== RUN_MODE.RESUME && source === "trello";

  useEffect(() => {
    setTrelloStatus("loading");
    if (!choosingTrello) return;
    let active = true;
    void getTrelloCredentialsStatus()
      .then((present) => { if (active) setTrelloStatus(present ? "ready" : "missing"); })
      .catch(() => { if (active) setTrelloStatus("error"); });
    return () => { active = false; };
  }, [choosingTrello]);

  function selectSource(next: TaskSource) {
    if (next === "trello" && next !== source) setTrelloStatus("loading");
    setSource(next);
    setSaveError(null);
  }

  const noVerification = verification.mode === mode && verification.skip;
  if (verification.mode !== mode) {
    setVerification({ mode, skip: false });
  }

  const targetBranch = mode === RUN_MODE.RUN ? runBranch.trim() : branch;
  const missingRunBranch = mode === RUN_MODE.RUN && !targetBranch;
  const savedReviewers = loadedConfig?.agentSandbox?.run?.reviewers?.join(", ") ?? "";
  const reviewers = reviewerEdit ?? (loadSavedInputs ? savedReviewers : "");
  const preserveProfileInputs = profileId !== "";
  const effectiveReviewers = reviewerEdit ?? (preserveProfileInputs ? savedReviewers : reviewers);
  const invalidReviewers = mode === RUN_MODE.RUN ? invalidReviewerNames(effectiveReviewers) : [];
  const hasInvalidReviewers = invalidReviewers.length > 0;
  const pullRequestsDisabled = (loadedConfig?.agentSandbox?.run?.pr ?? loadedConfig?.agentSandbox?.pr) === false;
  const jiraUrl = source === "jira" ? taskValues.jira.trim() : "";
  const trelloUrl = source === "trello" ? taskValues.trello.trim() : "";
  const activeTask = {
    task: source === "task" ? taskValues.task : "",
    file: source === "file" ? taskValues.file.map(({ path }) => path).filter((path) => path.trim()) : [],
    folder: source === "folder" ? taskValues.folder : "",
    jira: jiraUrl,
    trello: trelloUrl,
  };
  const inputConfig = applyTaskInputs(loadedConfig, {
    ...activeTask,
    folder: preserveProfileInputs && source !== "folder" ? undefined : activeTask.folder,
    jira: preserveProfileInputs && source !== "jira" ? undefined : activeTask.jira,
    trello: preserveProfileInputs && source !== "trello" ? undefined : activeTask.trello,
    ...(mode === RUN_MODE.RUN ? {
      branch: targetBranch,
      reviewers: preserveProfileInputs ? reviewerEdit ?? undefined : reviewers,
    } : {}),
  });
  const missingRemoteUrl = mode !== RUN_MODE.RESUME
    && ((source === "jira" && !jiraUrl) || (choosingTrello && !trelloUrl));
  const missingTaskInput = mode === RUN_MODE.RUN && !loadingConfig && !configError
    && !activeTask.task.trim() && !activeTask.file.length && !activeTask.folder.trim()
    && !jiraUrl && !trelloUrl;
  const trelloBlocked = choosingTrello && trelloStatus !== "ready";
  const startDisabled = loadingConfig || !!configError || missingRunBranch
    || hasInvalidReviewers || missingRemoteUrl || missingTaskInput || trelloBlocked;

  const launchConfig = preserveProfileInputs ? { ...inputConfig, desktopTaskSource: source } : inputConfig;
  const taskConfig = mode === RUN_MODE.CONTINUE
    ? withResumeBranch(launchConfig, branch)
    : launchConfig;

  const resumeConfig = withResumeBranch(loadedConfig, branch);

  function startRun() {
    if (mode === RUN_MODE.RESUME || startDisabled) return;
    setSaveError(null);

    try {
      const id = desktopRuns.start({
        mode,
        repo, repoPath, branch: targetBranch, config: taskConfig,
        createConfig: loadedConfig === null && !profileId,
        profileId: profileId || null,
        jiraUrl: jiraUrl || null,
        trelloUrl: trelloUrl || null,
        imagePaths: imageFiles.map((file) => file.path).filter((path) => path.trim()),
        noVerification,
      });
      navigate({ screen: "run", repo, branch: targetBranch, runId: id });
    } catch (error) {
      setSaveError(toUiMessage(error));
    }
  }

  function resumeRun() {
    if (!selectedRun || !loadedConfig || loadingConfig || configError
      || branchRuns.loading || branchRuns.error) return;
    setSaveError(null);

    try {
      const id = desktopRuns.resume({
        repo, repoPath, branch, config: resumeConfig, run: selectedRun,
        profileId: profileId || null,
      });
      navigate({ screen: "run", repo, branch, runId: id });
    } catch (error) {
      setSaveError(toUiMessage(error));
    }
  }

  const resumeDisabled = !loadedConfig || !selectedRun || branchRuns.loading || !!branchRuns.error;
  const cta = mode === RUN_MODE.RUN ? "startRun" : mode === RUN_MODE.CONTINUE ? "continue" : "resume";

  return (
    <div className="@container flex h-full w-full min-w-0 flex-col gap-8">
      <header className="flex flex-col gap-1">
        <Crumb>
          {repo} / {branch}
        </Crumb>
        <Title>{t("newRun")}</Title>
      </header>

      <div className="grid min-h-0 min-w-0 flex-1 grid-cols-1 items-start gap-8 @min-[900px]:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-8">
          <fieldset className="m-0 min-w-0 border-0 p-0">
            <Tabs label={t("mode")} items={MODES.map(([key, label]) => [key, t(label)] as const)} value={mode} onChange={onModeChange} />
          </fieldset>
          <p className="-mt-3 text-base text-muted">{t(MODE_DESC[mode])}</p>

          {(profileId || profileList.profiles.length > 0 || profileList.error) && (
            <div className="flex min-w-0 flex-col gap-2">
              {(profileId || profileList.profiles.length > 0) && (
                <FactoryProfileSelect profiles={profileList.profiles} value={profileId} disabled={loadingConfig}
                  onChange={(id) => {
                    if (id === profileId) return;
                    setLoadingConfig(true);
                    if (mode === RUN_MODE.RUN) setLoadSavedInputs(false);
                    setSource("task");
                    setImageFiles(createTaskFiles([]));
                    setProfileId(id);
                  }} />
              )}
              {profileId && <p className="text-sm text-muted">{t("factoryProfileSavesOnLaunch")}</p>}
              {profileList.error && (
                <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-bad">
                  <span>{t("couldNotListFactoryProfiles")} {messageText(profileList.error, t)}</span>
                  <OutlineButton onClick={profileList.reload}>{t("retry")}</OutlineButton>
                </div>
              )}
            </div>
          )}

          {(loadingConfig || (!configError && !loadedConfig)) && (
            <p role="status" className="text-sm text-muted">
              {loadingConfig
                ? t("loadingConfiguration")
                : mode === RUN_MODE.RESUME
                  ? t("noConfigurationFoundConfigureThisRepositoryBeforeResumingARun")
                  : t("noConfigurationYetSavingWillCreateSoftwareFactoryJson")}
            </p>
          )}

          {configError && (
            <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-bad">
              <span>{messageText(configError, t)}</span>
              {profileId && <OutlineButton disabled={loadingConfig} onClick={() => {
                setLoadingConfig(true);
                setLoadAttempt((attempt) => attempt + 1);
              }}>{t("retry")}</OutlineButton>}
            </div>
          )}

          {mode !== RUN_MODE.RESUME && (
            <div className="flex flex-col gap-3">
              <fieldset disabled={loadingConfig || !!configError} className="m-0 flex min-w-0 flex-col gap-5 border-0 p-0">
                {mode === RUN_MODE.RUN && (
                  <Field label={t("branchName")} hint={t("branchNameRequiredForRun")}>
                    <Input required mono large className="w-full" placeholder="feature/my-task" value={runBranch}
                      onChange={(event) => {
                        setRunBranch(event.target.value);
                        setSaveError(null);
                      }} />
                  </Field>
                )}
                <RunTaskInput
                  source={source}
                  onSourceChange={selectSource}
                  values={taskValues}
                  imageFiles={imageFiles}
                  onImageFilesChange={setImageFiles}
                  onChange={(source, value) => {
                    setTaskValues((current) => ({ ...current, [source]: value }));
                    setSaveError(null);
                  }}
                />
                {(missingRemoteUrl || missingTaskInput) && (
                  <p id="task-input-required" className="text-sm text-muted">
                    {t(missingRemoteUrl ? "taskSourceUrlRequired" : "taskInputRequired")}
                  </p>
                )}
                {trelloBlocked && (
                  <div className="flex flex-wrap items-center gap-2">
                    <p id="trello-launch-status" role="status" className="text-sm text-muted">
                      {t(trelloStatus === "loading" ? "trelloCredentialsLoading"
                        : trelloStatus === "error" ? "trelloCredentialsReadError" : "trelloLaunchNeedsCredentials")}
                    </p>
                    {trelloStatus !== "loading" && (
                      <OutlineButton onClick={() => navigate({ screen: "settings" })}>{t("openSettings")}</OutlineButton>
                    )}
                  </div>
                )}
                {mode === RUN_MODE.RUN && (
                  <div className="flex flex-col gap-1.5">
                    <Field label={t("prReviewersOptional")} hint={t("prReviewersHint")}>
                      <Input className="w-full" placeholder="alice, bob" value={reviewers}
                        autoCapitalize="none" spellCheck={false}
                        aria-invalid={hasInvalidReviewers || undefined}
                        aria-describedby={hasInvalidReviewers ? "pr-reviewers-error" : undefined}
                        onChange={(event) => {
                          setReviewerEdit(event.target.value);
                          setSaveError(null);
                        }} />
                    </Field>
                    {hasInvalidReviewers && (
                      <p id="pr-reviewers-error" role="alert" className="text-sm break-words text-bad">
                        {t("prReviewersInvalid", { names: invalidReviewers.join(", ") })}
                      </p>
                    )}
                    {pullRequestsDisabled && (
                      <p className="text-xs text-muted">{t("prReviewersPrDisabled")}</p>
                    )}
                  </div>
                )}
                <Checkbox
                  checked={noVerification}
                  onChange={(event) => setVerification({ mode, skip: event.target.checked })}
                >
                  {t("skipVerification")}
                </Checkbox>
              </fieldset>
            </div>
          )}

          {mode === RUN_MODE.RESUME && (
            <section aria-labelledby="rs-h" className="flex flex-col">
              <SectionHeading id="rs-h">{t("failedOrInterruptedRuns")}</SectionHeading>
              {branchRuns.loading && (
                <p role="status" className="py-4 text-muted">{t("loadingRuns")}</p>
              )}
              {branchRuns.error && (
                <p role="alert" className="py-4 text-bad">{branchRuns.error}</p>
              )}
              {!branchRuns.loading && !branchRuns.error && resumableRuns.length === 0 && (
                <p className="py-4 text-muted">{t("noFailedOrInterruptedRunsRecordedForThisBranch")}</p>
              )}
              {resumableRuns.map((entry) => {
                const last = entry.stages[entry.stages.length - 1];

                return (
                  <label key={entry.name} className="flex min-h-14 cursor-pointer items-center gap-3 border-b border-line py-3">
                    <input type="radio" name="resume" className="m-0 size-4 accent-ink"
                      checked={selectedRun?.name === entry.name}
                      onChange={() => setSelectedRunName(entry.name)} />
                    <span className="flex min-w-0 grow flex-col">
                      <span className="font-mono text-sm break-all">{entry.name}</span>
                      {entry.error ? (
                        <span className="text-sm text-bad">{entry.error}</span>
                      ) : (
                        <span className="text-sm text-muted">
                          {last ? t("lastRecordedStageStage", { stage: stageLabel(last.stage, t) }) : t("noStageResultsRecorded")}
                        </span>
                      )}
                    </span>
                    {last && <span className={statusClass(last.status)}>{statusLabel(last.status, t)}</span>}
                  </label>
                );
              })}
            </section>
          )}

          {saveError && <p role="alert" className="text-sm whitespace-pre-wrap break-words text-bad">{messageText(saveError, t)}</p>}

          <div className="flex border-t border-line pt-4 pb-12">
            <PrimaryButton
              size="lg"
              className="self-start"
              disabled={mode === RUN_MODE.RESUME ? resumeDisabled || loadingConfig || !!configError : startDisabled}
              aria-describedby={missingRemoteUrl || missingTaskInput ? "task-input-required"
                : trelloBlocked ? "trello-launch-status" : undefined}
              onClick={mode === RUN_MODE.RESUME ? resumeRun : startRun}
            >
              {t(cta)}
            </PrimaryButton>
          </div>
        </div>

        {!loadingConfig && !configError && (
          <section aria-labelledby="config-preview-h" className="flex h-[70dvh] min-h-[320px] min-w-0 flex-col gap-3 @min-[900px]:h-full @min-[900px]:min-h-0">
            <SectionHeading id="config-preview-h" plain>{t("softwareFactoryJsonPreview")}</SectionHeading>
            <pre className="min-h-0 flex-1 overflow-auto rounded-md bg-panel p-4 font-mono text-md whitespace-pre-wrap break-words">
              <code>{JSON.stringify(mode === RUN_MODE.RESUME ? resumeConfig : taskConfig, null, 2)}</code>
            </pre>
          </section>
        )}
      </div>
    </div>
  );
}
