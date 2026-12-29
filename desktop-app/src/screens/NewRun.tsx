import { toUiMessage, messageText, type UiMessage } from "../messages";
import { useTranslation } from "react-i18next";
import { useEffect, useRef, useState } from "react";
import { applyTaskInputs, invalidReviewerNames, withResumeBranch, type FactoryConfig } from "../config";
import {
  loadGlobalConfiguration, loadRepositoryConfiguration, useFactoryProfiles, type LaunchConfiguration,
} from "../factoryProfiles";
import { CONFIG_STAGES } from "../data";
import { Dot } from "../components/Dot";
import { FactoryProfileSelect } from "../components/FactoryProfileSelect";
import { useBranchRuns } from "../hooks/useBranchRuns";
import { useCustomPrompts } from "../hooks/useCustomPrompts";
import { stageLabel, statusClass, statusLabel } from "../runStatus";
import { RunTaskInput, createTaskFiles, type TaskFile, type TaskSource, type TaskValues } from "../components/RunTaskInput";
import type { DesktopRuns } from "../hooks/useDesktopRuns";
import { RUN_MODE, type Navigate, type NewRunMode } from "../router";
import { getTrelloCredentialsStatus } from "../taskSourceCredentials";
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

const repositoryOption = "/";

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

function isGitHubIssueUrl(value: string): boolean {
  const origin = /^https:\/\/github\.com(?=\/)/i.exec(value);
  if (!origin || /[\u0000-\u001f\u007f]/.test(value)) return false;
  const path = value.slice(origin[0].length).split(/[?#]/, 1)[0];
  const issue = /^\/[A-Za-z0-9_-]+\/([A-Za-z0-9_.-]+)\/issues\/[1-9][0-9]*\/?$/.exec(path);
  const fragment = value.indexOf("#");
  return !!issue && issue[1] !== "." && issue[1] !== ".."
    && (fragment < 0 || !/%(?![0-9a-f]{2})/i.test(value.slice(fragment + 1)));
}

function extraBranchSuffix(name: string): string {
  const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
  return slug || "profile";
}

type TrelloStatus = "loading" | "ready" | "missing" | "error";

export function NewRun({ repo, repoPath, branch, mode, onModeChange, navigate, desktopRuns }: Props) {
  const { t } = useTranslation();
  const [loadSavedInputs] = useState(mode !== RUN_MODE.RUN);
  const draftInitialized = useRef(false);
  const [source, setSource] = useState<TaskSource>("task");
  const [imageFiles, setImageFiles] = useState<TaskFile[]>(() => createTaskFiles([]));
  const [runBranch, setRunBranch] = useState("");
  const [reviewerEdit, setReviewerEdit] = useState<string | null>(null);
  const [verification, setVerification] = useState({ mode, skip: false });
  const [taskValues, setTaskValues] = useState<TaskValues>(() => ({
    task: "", file: createTaskFiles([]), folder: "", jira: "", trello: "", github: "",
  }));
  const [selectedRunName, setSelectedRunName] = useState<string | null>(null);
  const [extraOpen, setExtraOpen] = useState(false);
  const [extraChoice, setExtraChoice] = useState("");
  const branchRuns = useBranchRuns(repoPath, branch);
  const customPrompts = useCustomPrompts(repoPath);
  const resumableRuns = branchRuns.entries.filter((entry) => {
    const lastStatus = entry.stages[entry.stages.length - 1]?.status;
    return !entry.error && lastStatus !== undefined && RESUMABLE_STATUSES.has(lastStatus);
  }).reverse();
  const selectedRun = resumableRuns.find((entry) => entry.name === selectedRunName);
  const [loaded, setLoaded] = useState<{ selection: string; config: FactoryConfig | null } | null>(null);
  const [loadingConfig, setLoadingConfig] = useState(false);
  const [configError, setConfigError] = useState<UiMessage | null>(null);
  const [saveError, setSaveError] = useState<UiMessage | null>(null);
  const [loadAttempt, setLoadAttempt] = useState(0);
  const [choice, setChoice] = useState<string | null>(null);
  const [repository, setRepository] = useState<
    | { state: "loading" | "missing" }
    | { state: "ready"; config: FactoryConfig }
    | { state: "error"; error: UiMessage }
  >({ state: "loading" });
  const [repoAttempt, setRepoAttempt] = useState(0);
  const profileList = useFactoryProfiles();
  const hasRepositoryOption = repository.state === "ready" || repository.state === "error";
  const selected = choice ?? (hasRepositoryOption ? repositoryOption : "");
  const profileId = selected === repositoryOption ? "" : selected;
  const repoLoading = !profileId && repository.state === "loading";
  const repoError = repository.state === "error" ? repository.error : null;
  const selectedRepositoryConfig = selected === repositoryOption && repository.state === "ready"
    ? repository.config : null;
  const loadedConfig = loaded?.selection === selected ? loaded.config : null;
  const configurationError = selected === repositoryOption ? repoError : configError;
  const waitingForConfiguration = repoLoading || loadingConfig
    || (!!selected && loaded?.selection !== selected && !configurationError);
  const configurationReady = !waitingForConfiguration && !configurationError && loadedConfig !== null;
  // The CLI never reads the prompt file of a disabled stage.
  const activePrompts = configurationReady && mode !== RUN_MODE.RESUME
    ? CONFIG_STAGES.flatMap(({ key, label }) => {
      const prompt = customPrompts.find(({ stage }) => stage === key);
      return prompt && !loadedConfig?.stages?.[key]?.disabled ? [{ key, label, path: prompt.path }] : [];
    })
    : [];

  useEffect(() => {
    let active = true;
    loadRepositoryConfiguration(repoPath)
      .then((config) => {
        if (!active) return;
        setRepository(config === null ? { state: "missing" } : { state: "ready", config });
        if (config === null) setChoice((current) => current === repositoryOption ? null : current);
      })
      .catch((error) => {
        if (active) setRepository({ state: "error", error: toUiMessage(error) });
      });
    return () => { active = false; };
  }, [repoPath, repoAttempt]);

  useEffect(() => {
    let active = true;

    setLoadingConfig(true);
    setConfigError(null);
    setLoaded(null);
    setSaveError(null);

    const configuration = profileId
      ? loadGlobalConfiguration(profileId) : Promise.resolve(selectedRepositoryConfig);
    configuration
      .then((config) => {
        if (!active) return;

        setLoaded({ selection: selected, config });
        if (config === null || draftInitialized.current) return;
        draftInitialized.current = true;

        const defaults = loadSavedInputs ? config : null;
        setRunBranch(defaults?.agentSandbox?.branch ?? "");
        setReviewerEdit(null);
        const values: TaskValues = {
          task: defaults?.agentSandbox?.run?.query ?? "",
          file: createTaskFiles(defaults?.agentSandbox?.run?.filePrompt ?? []),
          folder: defaults?.taskFolder ?? "",
          jira: defaults?.jiraUrl ?? "",
          trello: defaults?.trelloUrl ?? "",
          github: "",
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
  }, [profileId, selected, selectedRepositoryConfig, loadAttempt, loadSavedInputs]);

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
  const reviewers = profileId ? savedReviewers : reviewerEdit ?? (loadSavedInputs ? savedReviewers : "");
  const invalidReviewers = mode === RUN_MODE.RUN ? invalidReviewerNames(reviewers) : [];
  const hasInvalidReviewers = invalidReviewers.length > 0;
  const pullRequestsDisabled = (loadedConfig?.agentSandbox?.run?.pr ?? loadedConfig?.agentSandbox?.pr) === false;
  const jiraUrl = source === "jira" ? taskValues.jira.trim() : "";
  const trelloUrl = source === "trello" ? taskValues.trello.trim() : "";
  const choosingGitHub = mode !== RUN_MODE.RESUME && source === "github";
  const githubIssueUrl = choosingGitHub ? taskValues.github.trim() : "";
  const invalidGitHubIssueUrl = !!githubIssueUrl && !isGitHubIssueUrl(githubIssueUrl);
  const activeTask = {
    task: source === "task" ? taskValues.task : "",
    file: source === "file" ? taskValues.file.map(({ path }) => path).filter((path) => path.trim()) : [],
    folder: source === "folder" ? taskValues.folder : "",
    jira: jiraUrl,
    trello: trelloUrl,
  };
  const inputConfig = applyTaskInputs(loadedConfig, {
    ...activeTask,
    ...(mode === RUN_MODE.RUN ? {
      branch: targetBranch,
      reviewers: profileId ? undefined : reviewers,
    } : {}),
  });
  const taskConfig = mode === RUN_MODE.CONTINUE ? withResumeBranch(inputConfig, branch) : inputConfig;
  const resumeConfig = withResumeBranch(loadedConfig, branch);
  const globalInputs = {
    task: activeTask.task,
    file: activeTask.file,
    taskFolder: activeTask.folder,
    jiraUrl,
    trelloUrl,
  };
  const extraProfiles = profileList.profiles.filter(({ id }) => id !== profileId);
  const extraRepositoryAvailable = repository.state === "ready" && selected !== repositoryOption;
  const extraValid = extraChoice === repositoryOption
    ? extraRepositoryAvailable
    : extraProfiles.some(({ id }) => id === extraChoice);
  const extraActive = mode === RUN_MODE.RUN && extraOpen && extraValid;
  const extraSuffix = extraChoice === repositoryOption ? "repo-default"
    : extraBranchSuffix(extraProfiles.find(({ id }) => id === extraChoice)?.name ?? extraChoice);
  const extraBranch = extraActive && targetBranch ? `${targetBranch}-${extraSuffix}` : "";
  const imagePaths = imageFiles.map((file) => file.path).filter((path) => path.trim());
  const extraConfiguration: LaunchConfiguration | null = !extraBranch ? null
    : extraChoice === repositoryOption
      ? repository.state === "ready"
        ? { source: "repository", config: applyTaskInputs(repository.config, { ...activeTask, branch: extraBranch }) }
        : null
      : { source: "global", id: extraChoice, inputs: globalInputs };
  const missingExtraProfile = mode === RUN_MODE.RUN && extraOpen && !extraValid;
  const missingRemoteUrl = mode !== RUN_MODE.RESUME
    && ((source === "jira" && !jiraUrl) || (choosingTrello && !trelloUrl)
      || (choosingGitHub && !githubIssueUrl));
  const missingTaskInput = mode === RUN_MODE.RUN && configurationReady
    && !activeTask.task.trim() && !activeTask.file.length && !activeTask.folder.trim()
    && !jiraUrl && !trelloUrl && !githubIssueUrl;
  const trelloBlocked = choosingTrello && trelloStatus !== "ready";
  const startDisabled = !configurationReady || missingRunBranch
    || hasInvalidReviewers || missingRemoteUrl || missingTaskInput || trelloBlocked
    || invalidGitHubIssueUrl || missingExtraProfile;

  function startRun() {
    if (mode === RUN_MODE.RESUME || startDisabled) return;
    setSaveError(null);

    try {
      const id = desktopRuns.start({
        mode,
        repo, repoPath, branch: targetBranch,
        configuration: profileId
          ? { source: "global", id: profileId, inputs: globalInputs }
          : { source: "repository", config: taskConfig },
        jiraUrl: jiraUrl || null,
        trelloUrl: trelloUrl || null,
        githubIssueUrl: githubIssueUrl || null,
        imagePaths,
        noVerification,
      });
      if (extraConfiguration) {
        try {
          desktopRuns.start({
            mode, repo, repoPath, branch: extraBranch, configuration: extraConfiguration,
            jiraUrl: jiraUrl || null, trelloUrl: trelloUrl || null,
            githubIssueUrl: githubIssueUrl || null, imagePaths, noVerification,
          });
        } catch (error) {
          console.error("Could not start the extra profile run:", error);
        }
      }
      navigate({ screen: "run", repo, branch: targetBranch, runId: id });
    } catch (error) {
      setSaveError(toUiMessage(error));
    }
  }

  const resumeDisabled = !configurationReady || !selectedRun || branchRuns.loading || !!branchRuns.error;

  function resumeRun() {
    if (resumeDisabled || !selectedRun) return;
    setSaveError(null);

    try {
      const id = desktopRuns.resume({
        repo, repoPath, branch, run: selectedRun,
        configuration: profileId
          ? { source: "global", id: profileId, inputs: null }
          : { source: "repository", config: resumeConfig },
      });
      navigate({ screen: "run", repo, branch, runId: id });
    } catch (error) {
      setSaveError(toUiMessage(error));
    }
  }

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

          <div className="flex min-w-0 flex-col gap-2">
            <div className="flex min-w-0 flex-wrap items-center gap-3">
              <FactoryProfileSelect profiles={profileList.profiles} value={selected}
                leading={[
                  { value: "", label: t("chooseFactoryConfiguration"), disabled: true },
                  ...(hasRepositoryOption ? [{ value: repositoryOption, label: t("repositoryDefaultProfile") }] : []),
                ]}
                fallbackLabel={profileId || undefined}
                onChange={(value) => {
                  if (value === selected) return;
                  if (value === extraChoice) setExtraChoice("");
                  setLoadingConfig(true);
                  setConfigError(null);
                  setChoice(value);
                }} />
              {mode === RUN_MODE.RUN && (
                <OutlineButton disabled={!configurationReady || extraOpen} onClick={() => setExtraOpen(true)}>
                  {t("runAlsoWithAnotherProfile")}
                </OutlineButton>
              )}
            </div>
            {mode === RUN_MODE.RUN && extraOpen && (
              <div className="flex min-w-0 flex-col gap-1.5">
                <div className="flex min-w-0 flex-wrap items-center gap-3">
                  <FactoryProfileSelect id="extra-factory-profile-select" label={t("alsoRunWith")}
                    profiles={extraProfiles} value={extraValid ? extraChoice : ""}
                    leading={[
                      { value: "", label: t("chooseExtraProfile"), disabled: true },
                      ...(extraRepositoryAvailable ? [{ value: repositoryOption, label: t("repositoryDefaultProfile") }] : []),
                    ]}
                    onChange={(value) => {
                      setExtraChoice(value);
                      setSaveError(null);
                    }} />
                  <OutlineButton aria-label={t("removeExtraProfile")}
                    onClick={() => {
                      setExtraOpen(false);
                      setExtraChoice("");
                    }}>
                    {t("removeShort")}
                  </OutlineButton>
                </div>
                {extraBranch && (
                  <p className="text-sm text-muted">
                    {t("extraRunBranch")} <span id="extra-run-branch" className="font-mono break-all text-ink">{extraBranch}</span>
                  </p>
                )}
                {missingExtraProfile && (
                  <p id="extra-profile-required" className="text-sm text-muted">{t("chooseExtraProfileOrRemove")}</p>
                )}
              </div>
            )}
            {!profileList.loading && !profileList.error && repository.state === "missing" && !selected && (
              <div className="flex flex-wrap items-center gap-3">
                <p role="status" className="text-sm text-muted">{t("chooseGlobalFactoryProfileToLaunch")}</p>
                {profileList.profiles.length === 0 && (
                  <OutlineButton onClick={() => navigate({ screen: "globalConfig" })}>{t("openGlobalFactoryConfig")}</OutlineButton>
                )}
              </div>
            )}
            {profileList.error && (
              <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-bad">
                <span>{t("couldNotListFactoryProfiles")} {messageText(profileList.error, t)}</span>
                <OutlineButton onClick={profileList.reload}>{t("retry")}</OutlineButton>
              </div>
            )}
          </div>

          {activePrompts.length > 0 && (
            <div id="custom-prompts" className="flex min-w-0 flex-col gap-1.5 text-sm">
              <p id="custom-prompts-h" className="flex items-center gap-2 text-info">
                <Dot color="var(--color-info)" />
                {t("customPromptsReplaceDefault")}
              </p>
              <ul aria-labelledby="custom-prompts-h" className="m-0 flex list-none flex-col gap-1 p-0 pl-3.5">
                {activePrompts.map(({ key, label, path }) => (
                  <li key={key} data-stage={key} className="flex min-w-0 flex-wrap gap-x-3">
                    <span>{t(label)}</span>
                    <code className="min-w-0 break-all text-muted">{path}</code>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {waitingForConfiguration && (
            <p role="status" className="text-sm text-muted">{t("loadingConfiguration")}</p>
          )}

          {repoError && (
            <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-bad">
              <span>{messageText(repoError, t)}</span>
              <OutlineButton onClick={() => {
                setRepository({ state: "loading" });
                setRepoAttempt((value) => value + 1);
              }}>{t("retry")}</OutlineButton>
            </div>
          )}

          {configError && (
            <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-bad">
              <span>{messageText(configError, t)}</span>
              <OutlineButton onClick={() => {
                setConfigError(null);
                setLoadingConfig(true);
                setLoadAttempt((value) => value + 1);
              }}>{t("retry")}</OutlineButton>
            </div>
          )}

          {mode !== RUN_MODE.RESUME && (
            <div className="flex flex-col gap-3">
              <fieldset disabled={!configurationReady} className="m-0 flex min-w-0 flex-col gap-5 border-0 p-0">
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
                  invalid={invalidGitHubIssueUrl}
                  onSourceChange={selectSource}
                  values={taskValues}
                  imageFiles={imageFiles}
                  onImageFilesChange={setImageFiles}
                  onChange={(source, value) => {
                    setTaskValues((current) => ({ ...current, [source]: value }));
                    setSaveError(null);
                  }}
                />
                {invalidGitHubIssueUrl && (
                  <p id="github-issue-url-error" role="alert" className="text-sm text-bad">
                    {t("githubIssueUrlInvalid")}
                  </p>
                )}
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
                      <Input className="w-full" placeholder="alice, bob" value={reviewers} readOnly={!!profileId}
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
              disabled={mode === RUN_MODE.RESUME ? resumeDisabled : startDisabled}
              aria-describedby={missingRemoteUrl || missingTaskInput ? "task-input-required"
                : trelloBlocked ? "trello-launch-status"
                : missingExtraProfile ? "extra-profile-required" : undefined}
              onClick={mode === RUN_MODE.RESUME ? resumeRun : startRun}
            >
              {t(cta)}
            </PrimaryButton>
          </div>
        </div>

        {configurationReady && (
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
