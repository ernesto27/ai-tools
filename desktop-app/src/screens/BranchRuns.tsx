import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { WorktreePath } from "../components/WorktreePath";
import { RUN_MODE, type Navigate } from "../router";
import { STAGES } from "../runProgress";
import { STAGE_STATUS, stageLabel, statusLabel } from "../runStatus";
import { useBranchRuns, type RunEntry, type StageStatus } from "../hooks/useBranchRuns";
import { Crumb, OutlineButton, PrimaryButton, Title } from "../components/ui";

interface Props {
  repo: string;
  repoPath: string;
  branch: string;
  worktreePath?: string;
  navigate: Navigate;
}

const STAGE_CODE_KEYS: Record<string, string> = {
  implementation: "stageCodeImplementation",
  codeReview: "stageCodeCodeReview",
  securityReview: "stageCodeSecurityReview",
  riskClassification: "stageCodeRiskClassification",
  reviewChanges: "stageCodeReviewChanges",
};

const RUN_NAME = /^run-(\d{4})-(\d{2})-(\d{2})_(\d{2})-(\d{2})-(\d{2})$/;

/** Display-only: reads the start date and time encoded in a run ID such as run-2026-12-04_10-12-40. */
function runStart(name: string, language: string) {
  const match = RUN_NAME.exec(name);
  if (!match) return null;
  const [, year, month, day, hour, minute] = match;
  const date = new Intl.DateTimeFormat(language, { day: "2-digit", month: "short", year: "numeric" })
    .format(new Date(Number(year), Number(month) - 1, Number(day)));
  return { time: `${hour}:${minute}`, date };
}

/** Display-only: one state for the whole run, derived from its recorded stage statuses. */
function overallStatus(stages: StageStatus[]): string | undefined {
  const statuses = stages.map((stage) => stage.status);
  if (statuses.includes(STAGE_STATUS.FAILED)) return STAGE_STATUS.FAILED;
  if (statuses.includes(STAGE_STATUS.RUNNING)) return STAGE_STATUS.RUNNING;
  if (statuses.includes(STAGE_STATUS.STARTED)) return STAGE_STATUS.STARTED;
  return statuses[statuses.length - 1];
}

function stageStatus(stages: StageStatus[], id: string): string | undefined {
  const matches = stages.filter((stage) => stage.stage === id);
  return matches[matches.length - 1]?.status;
}

/** A tile flips only when it mounts after the board first settled, i.e. when its state changed. */
function useFlipOnMount(flip: boolean) {
  const [flipOnMount] = useState(flip);
  return flipOnMount ? "" : undefined;
}

function StageFlap({ id, status, flip, t }: { id: string; status: string | undefined; flip: boolean; t: TFunction }) {
  const flipped = useFlipOnMount(flip);
  const label = t("stageTileLabel", { stage: stageLabel(id, t), status: status ? statusLabel(status, t) : t("pending") });
  return (
    <span
      role="img"
      aria-label={label}
      title={label}
      data-state={status ?? "PENDING"}
      data-flip={flipped}
      className="flap"
    >
      {t(STAGE_CODE_KEYS[id])}
    </span>
  );
}

function StatusFlap({ status, flip, t }: { status: string; flip: boolean; t: TFunction }) {
  const flipped = useFlipOnMount(flip);
  return <span data-state={status} data-flip={flipped} className="flap flap-wide">{statusLabel(status, t)}</span>;
}

function RunRow({ entry, flip, onOpen }: { entry: RunEntry; flip: boolean; onOpen: () => void }) {
  const { t, i18n } = useTranslation();
  const start = runStart(entry.name, i18n.language);
  const status = overallStatus(entry.stages);

  return (
    <div role="row" data-state={status} className="board-entry">
      <button
        type="button"
        aria-label={t("openRunName", { name: entry.name })}
        title={entry.name}
        onClick={onOpen}
        className="absolute inset-0 z-10 cursor-pointer rounded-[5px] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-info"
      />
      <div className="board-row">
        <div role="cell" className="board-cell board-cell-lamp" aria-hidden="true"><span className="board-lamp" data-state={status} /></div>
        <div role="cell" className="board-cell board-cell-start">
          {start ? (
            <>
              <span className="board-time">{start.time}</span>
              <span className="font-display text-xs font-semibold tracking-[0.1em] text-muted uppercase">{start.date}</span>
            </>
          ) : (
            <span className="font-mono text-md break-all text-ink">{entry.name}</span>
          )}
        </div>
        <div role="cell" className="board-cell board-cell-stages board-stages flex-wrap gap-1.5">
          {entry.stages.length === 0 && !entry.error ? (
            <span className="text-sm text-muted">{t("noStageResultsRecordedYet")}</span>
          ) : (
            STAGES.map((stage) => (
              <StageFlap key={`${stage.id}:${stageStatus(entry.stages, stage.id) ?? "pending"}`} id={stage.id} status={stageStatus(entry.stages, stage.id)} flip={flip} t={t} />
            ))
          )}
        </div>
        <div role="cell" className="board-cell board-cell-status">
          {status && (
            <StatusFlap key={status} status={status} flip={flip} t={t} />
          )}
        </div>
      </div>
      {entry.error && <p role="alert" className="board-reason text-sm break-words">{entry.error}</p>}
    </div>
  );
}

export function BranchRuns({ repo, repoPath, branch, worktreePath, navigate }: Props) {
  const { t } = useTranslation();
  const { entries, loading, error, refresh } = useBranchRuns(repoPath, branch);
  const at = { repo, branch };
  // Tiles shown when a load (first visit, branch change, Refresh) completes stay still; later state changes remount a tile, which then flips.
  const [flipReady, setFlipReady] = useState(false);
  useEffect(() => {
    if (loading) setFlipReady(false);
    else if (!flipReady) setFlipReady(true);
  }, [loading, flipReady]);

  return (
    <div className="flex max-w-[1180px] flex-col gap-9" aria-busy={loading}>
      <header className="flex min-w-0 flex-wrap items-end justify-between gap-x-8 gap-y-5">
        <div className="flex min-w-0 max-w-full flex-1 flex-col gap-2">
          <Crumb>{repo} / {t("branchLowercase")}</Crumb>
          <Title><span className="break-words">{branch}</span></Title>
          {worktreePath !== undefined && <WorktreePath key={worktreePath} path={worktreePath} />}
        </div>
        <div className="flex flex-wrap items-center gap-3 pb-1">
          <OutlineButton onClick={refresh} disabled={loading}>{loading ? t("loading") : t("refresh")}</OutlineButton>
          <OutlineButton onClick={() => navigate({ screen: "newRun", ...at, mode: RUN_MODE.CONTINUE })}>{t("continue")}</OutlineButton>
          <PrimaryButton size="lg" onClick={() => navigate({ screen: "newRun", ...at, mode: RUN_MODE.RUN })}>{t("newRun")}</PrimaryButton>
        </div>
      </header>

      <section aria-labelledby="runs-heading" className="flex min-w-0 flex-col gap-3">
        <div className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-2">
          <h2 id="runs-heading" className="font-display text-2xl font-bold tracking-[0.04em] text-ink-strong">
            {loading ? t("runs") : t(entries.length === 1 ? "runCountOne" : "runCountOther", { count: entries.length })}
          </h2>
          <dl className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted">
            {STAGES.map((stage) => (
              <div key={stage.id} className="flex items-center gap-1.5">
                <dt className="font-display font-bold tracking-[0.06em] text-ink">{t(STAGE_CODE_KEYS[stage.id])}</dt>
                <dd>{stageLabel(stage.id, t)}</dd>
              </div>
            ))}
          </dl>
        </div>

        {loading && <p role="status" className="py-4 text-muted">{t("loadingRuns")}</p>}
        {error && <p role="alert" className="py-4 text-bad">{error}</p>}
        {!loading && !error && entries.length === 0 && (
          <p className="board px-5 py-8 text-muted">{t("noRunsRecordedForThisBranch")}</p>
        )}
        {entries.length > 0 && (
          <div role="table" aria-labelledby="runs-heading" className="board">
            <div role="row" className="board-row board-head">
              <span role="columnheader" aria-hidden="true" className="board-cell board-cell-lamp" />
              <span role="columnheader" className="board-cell">{t("boardStart")}</span>
              <span role="columnheader" className="board-cell">{t("boardStages")}</span>
              <span role="columnheader" className="board-cell board-cell-status">{t("boardStatus")}</span>
            </div>
            <div role="rowgroup">
              {entries.map((entry) => (
                <RunRow
                  key={entry.directory}
                  entry={entry}
                  flip={flipReady}
                  onOpen={() => navigate({ screen: "run", ...at, runId: entry.name })}
                />
              ))}
            </div>
          </div>
        )}
      </section>
    </div>
  );
}
