import { useTranslation } from "react-i18next";
import { readDirtyWorktreeError, type BranchWorktree } from "../worktrees";
import { useCallback, useEffect, useRef, useState, type ComponentProps, type CSSProperties } from "react";
import { STATUS_COLOR } from "../data";
import { RUN_MODE, type Navigate, type Route } from "../router";
import { Dot } from "./Dot";
import { cx, Input } from "./ui";
import { RepoContextMenu } from "./RepoContextMenu";
import { DeleteConfirmationDialog } from "./DeleteConfirmationDialog";
import { Icon } from "./Icon";
import { version } from "../../package.json";
import appIcon from "../../src-tauri/icons/128x128.png";

interface Props {
  hidden?: boolean;
  width?: number | null;
  repos: SavedRepo[];
  branchesByPath: Record<string, BranchWorktree[]>;
  onRefreshBranches: (path: string) => Promise<void>;
  route: Route;
  navigate: Navigate;
  onDeleteRepo: (repo: SavedRepo) => Promise<void>;
  onDeleteWorktree: (repo: SavedRepo, branch: string, force?: boolean) => Promise<void>;
}

export interface SavedRepo {
  name: string;
  path: string;
}

type MenuTarget =
  | { kind: "repo"; repo: SavedRepo }
  | { kind: "worktree"; repo: SavedRepo; branch: string };

type MenuSelection = { target: MenuTarget; trigger: HTMLButtonElement };

function NavItem({ tall, className, ...props }: ComponentProps<"button"> & { tall?: boolean }) {
  return (
    <button
      type="button"
      className={cx(
        "nav-item flex w-full items-center gap-2 rounded-md px-2 text-left text-muted hover:bg-hover hover:text-ink",
        tall ? "min-h-9" : "min-h-8",
        "aria-expanded:text-ink aria-[current=page]:bg-selected aria-[current=page]:font-medium aria-[current=page]:text-ink",
        className,
      )}
      {...props}
    />
  );
}

export function Sidebar({ hidden = false, width = null, repos, branchesByPath, onRefreshBranches, route, navigate, onDeleteRepo, onDeleteWorktree }: Props) {
  const { t } = useTranslation();
  const activeRepo = "repo" in route ? route.repo : null;
  const activeBranch = "branch" in route ? route.branch : null;
  const [openRepo, setOpenRepo] = useState("");
  const [openBranch, setOpenBranch] = useState<{ repo: string; branch: string } | null>(null);
  const [search, setSearch] = useState("");
  const [searchOpenBranch, setSearchOpenBranch] = useState<{ repo: string; branch: string } | null>(null);
  const searchInput = useRef<HTMLInputElement>(null);
  const query = search.trim().toLowerCase();
  const searching = query.length > 0;

  const updateSearch = (value: string) => {
    if (!searching && value.trim().length > 0) setSearchOpenBranch(openBranch);
    setSearch(value);
  };

  const clearSearch = () => {
    updateSearch("");
    searchInput.current?.focus();
  };

  const visibleRepos = repos.map((saved) => {
    const branches = (branchesByPath[saved.path] ?? []).map((entry) => ({
      name: entry.branch,
      status: "idle" as const,
    }));
    const visibleBranches = !searching || saved.name.toLowerCase().includes(query)
      ? branches
      : branches.filter((branch) => branch.name.toLowerCase().includes(query));
    return { saved, branches, visibleBranches };
  }).filter(({ saved, visibleBranches }) =>
    !searching || saved.name.toLowerCase().includes(query) || visibleBranches.length > 0,
  );

  const [repoMenu, setRepoMenu] = useState<(MenuSelection & { x: number; y: number }) | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MenuSelection | null>(null);
  const closeRepoMenu = useCallback(() => setRepoMenu(null), []);
  const menuBranch = repoMenu?.target.kind === "worktree" ? repoMenu.target.branch : undefined;

  function menuTriggerProps(target: MenuTarget): Pick<
    ComponentProps<"button">, "aria-haspopup" | "onContextMenu" | "onKeyDown"
  > {
    return {
      "aria-haspopup": "menu",
      onContextMenu(event) {
        event.preventDefault();
        setRepoMenu({ target, trigger: event.currentTarget, x: event.clientX, y: event.clientY });
      },
      onKeyDown(event) {
        if (event.key !== "ContextMenu" && !(event.shiftKey && event.key === "F10")) return;
        event.preventDefault();
        const { left, bottom } = event.currentTarget.getBoundingClientRect();
        setRepoMenu({ target, trigger: event.currentTarget, x: left, y: bottom });
      },
    };
  }

  const deleteFromMenu = () => {
    if (!repoMenu) return;
    const { target, trigger } = repoMenu;
    setDeleteTarget({ target, trigger });
    closeRepoMenu();
  };

  let confirmation = null;
  if (deleteTarget) {
    const { target, trigger } = deleteTarget;
    const { repo } = target;
    const isWorktree = target.kind === "worktree";
    confirmation = (
      <DeleteConfirmationDialog
        name={isWorktree ? target.branch : repo.name}
        title={t(isWorktree ? "deleteWorktree" : "removeRepository")}
        description={isWorktree
          ? t("confirmDeleteWorktree", { branch: target.branch, repo: repo.name })
          : t("confirmRemoveRepository", { name: repo.name })}
        pendingLabel={t(isWorktree ? "deletingWorktree" : "removingRepository")}
        trigger={trigger}
        onDelete={() => isWorktree ? onDeleteWorktree(repo, target.branch) : onDeleteRepo(repo)}
        forceDelete={isWorktree ? {
          label: t("forceDeleteWorktree"),
          warning: t("forceDeleteWorktreeWarning"),
          readError: readDirtyWorktreeError,
          onDelete: () => onDeleteWorktree(repo, target.branch, true),
        } : undefined}
        onClose={() => setDeleteTarget(null)}
      />
    );
  }

  useEffect(() => {
    const paths = new Set(repos.map((repo) => repo.path));
    const names = new Set(repos.map((repo) => repo.name));
    setOpenRepo((previous) => names.has(previous) ? previous : "");
    setOpenBranch((previous) => previous && names.has(previous.repo) ? previous : null);
    setSearchOpenBranch((previous) => previous && names.has(previous.repo) ? previous : null);
    setRepoMenu((previous) => previous && paths.has(previous.target.repo.path) ? previous : null);
  }, [repos]);

  // Which branch sub-item (Runs / Continue / Resume) is current.
  const sub = route.screen === "newRun" ? route.mode : "runs";

  return (
    <nav id="main-sidebar" hidden={hidden} data-testid="main-nav" aria-label={t("main")} style={width === null ? undefined : { "--sidebar-width": `${width}px` } as CSSProperties} className="app-sidebar flex flex-none flex-col overflow-hidden border-r border-line px-4 py-6 text-base">
      <div className="flex shrink-0 items-center gap-3 px-2 pb-7">
        <img src={appIcon} alt="" width={36} height={36} className="size-9 shrink-0" />
        <span className="font-display text-2xl font-bold tracking-[0.01em] text-ink-strong">soft·factory</span>
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto">
        <NavItem tall aria-current={route.screen === "addRepo" ? "page" : undefined} onClick={() => navigate({ screen: "addRepo" })}>
          <Icon name="plus" className="shrink-0" />
          {t("addRepository")}
        </NavItem>

        <span className="flex items-center justify-between px-2 pt-7 pb-3 font-display text-xs font-bold tracking-[0.14em] text-muted uppercase">
          {t("repositories")}
          <span className="text-faint tabular-nums">{repos.length}</span>
        </span>
        <div className="flex items-center gap-1 px-2 pb-3">
          <Input
            ref={searchInput}
            id="sidebar-search"
            type="text"
            className="min-w-0 w-full flex-1"
            aria-label={t("searchRepositoriesAndBranches")}
            placeholder={t("searchRepositoriesAndBranches")}
            autoComplete="off"
            spellCheck={false}
            value={search}
            onChange={(event) => updateSearch(event.currentTarget.value)}
            onKeyDown={(event) => {
              if (event.key !== "Escape") return;
              event.preventDefault();
              event.stopPropagation();
              clearSearch();
            }}
          />
          {search.length > 0 && (
            <button
              type="button"
              data-testid="sidebar-search-clear"
              aria-label={t("clearSidebarSearch")}
              title={t("clearSidebarSearch")}
              className="flex size-9 shrink-0 items-center justify-center rounded-md text-muted hover:bg-hover hover:text-ink"
              onClick={clearSearch}
            >
              <span aria-hidden="true">×</span>
            </button>
          )}
        </div>
        {searching && visibleRepos.length === 0 && (
          <p role="status" data-testid="sidebar-search-empty" className="px-2 py-2 text-sm text-muted">
            {t("noMatchingRepositoriesOrBranches")}
          </p>
        )}
        <div className="flex flex-col gap-2">
          {visibleRepos.map(({ saved, branches, visibleBranches }) => {
            const repo = { name: saved.name, status: "idle" as const, branches };
            const isOpen = searching || openRepo === repo.name;
            return (
              <div key={saved.path} data-sidebar-repo={saved.path} className="flex flex-col">
                <button
                  type="button"
                  {...menuTriggerProps({ kind: "repo", repo: saved })}
                  aria-expanded={isOpen}
                  onClick={() => {
                    if (!searching) setOpenRepo(isOpen ? "" : repo.name);
                  }}
                  className="repo-nav flex min-h-10 w-full items-center justify-between rounded-md px-2 text-left text-muted hover:bg-hover hover:text-ink aria-expanded:font-medium aria-expanded:text-ink"
                >
                  <span className="flex min-w-0 items-center gap-2">
                    <svg
                      aria-hidden="true"
                      viewBox="0 0 16 16"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      className={cx("size-3.5 shrink-0", isOpen && "rotate-90")}
                    >
                      <path d="m6 4 4 4-4 4" />
                    </svg>
                    <span className="min-w-0 truncate" title={repo.name}>
                      {repo.name}
                    </span>
                  </span>
                  <Dot color={STATUS_COLOR[repo.status]} />
                </button>

                {isOpen && (
                  <div className="ml-3 flex flex-col gap-px border-l border-line pl-3">
                    <NavItem
                      className="text-md"
                      aria-current={route.screen === "config" && route.repoPath === saved.path ? "page" : undefined}
                      onClick={() => navigate({ screen: "config", repoPath: saved.path })}
                    >
                      {t("config")}
                    </NavItem>
                    <NavItem
                      className="text-md"
                      aria-current={route.screen === "newRun" && route.mode === RUN_MODE.RUN && route.repo === repo.name ? "page" : undefined}
                      onClick={() => {
                        void onRefreshBranches(saved.path);
                        navigate({ screen: "newRun", repo: repo.name, branch: repo.branches[0]?.name ?? "factory-task", mode: RUN_MODE.RUN });
                      }}
                    >
                      {t("newRun")}
                    </NavItem>
                    <NavItem
                      className="text-md"
                      aria-current={route.screen === "schedules" && route.repoPath === saved.path ? "page" : undefined}
                      onClick={() => navigate({ screen: "schedules", repoPath: saved.path })}
                    >
                      {t("schedules")}
                    </NavItem>
                    {repo.branches.length === 0 && <span className="px-2 py-1 text-sm text-faint">{t("noBranchesYet")}</span>}
                    {visibleBranches.map((b) => {
                      const currentOpenBranch = searching ? searchOpenBranch : openBranch;
                      const expanded = currentOpenBranch?.repo === repo.name && currentOpenBranch?.branch === b.name;
                      const isActive = activeRepo === repo.name && activeBranch === b.name;
                      const at = { repo: repo.name, branch: b.name };
                      return (
                        <div key={b.name} className="flex flex-col">
                          <NavItem
                            className="font-mono text-sm"
                            title={b.name}
                            {...menuTriggerProps({ kind: "worktree", repo: saved, branch: b.name })}
                            aria-expanded={expanded}
                            onClick={() => {
                              if (searching) setSearchOpenBranch(expanded ? null : at);
                              else setOpenBranch(expanded ? null : at);
                              if (!expanded) navigate({ screen: "branch", ...at });
                            }}
                          >
                            <svg
                              aria-hidden="true"
                              viewBox="0 0 16 16"
                              fill="none"
                              stroke="currentColor"
                              strokeWidth="1.5"
                              strokeLinecap="round"
                              strokeLinejoin="round"
                              className={cx("size-3.5 shrink-0", expanded && "rotate-90")}
                            >
                              <path d="m6 4 4 4-4 4" />
                            </svg>
                            <Dot color={STATUS_COLOR[b.status]} />
                            <span className="min-w-0 truncate">{b.name}</span>
                          </NavItem>
                          {expanded && (
                            <div className="ml-[11px] flex flex-col gap-px border-l border-line pl-2.5 text-md">
                              <NavItem aria-current={isActive && sub === "runs" ? "page" : undefined} onClick={() => navigate({ screen: "branch", ...at })}>
                                {t("runs")}
                              </NavItem>
                              <NavItem
                                aria-current={isActive && sub === RUN_MODE.CONTINUE ? "page" : undefined}
                                onClick={() => navigate({ screen: "newRun", ...at, mode: RUN_MODE.CONTINUE })}
                              >
                                {t("continue")}
                              </NavItem>
                              <NavItem
                                aria-current={isActive && sub === RUN_MODE.RESUME ? "page" : undefined}
                                onClick={() => navigate({ screen: "newRun", ...at, mode: RUN_MODE.RESUME })}
                              >
                                {t("resume")}
                              </NavItem>
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </div>
      <div className="mt-5 flex shrink-0 flex-col gap-2 border-t border-line pt-3">
        <NavItem tall data-testid="nav-global-config"
          aria-current={route.screen === "globalConfig" ? "page" : undefined}
          onClick={() => navigate({ screen: "globalConfig" })}>
          <Icon name="file" className="shrink-0" />
          {t("config")}
        </NavItem>
        <NavItem tall data-testid="nav-settings"
          aria-current={route.screen === "settings" ? "page" : undefined}
          onClick={() => navigate({ screen: "settings" })}>
          <Icon name="settings" className="shrink-0" />
          {t("settings")}
        </NavItem>
        <p className="px-2 text-left text-xs text-muted">v{version}</p>
      </div>
      {repoMenu && (
        <RepoContextMenu
          key={JSON.stringify([repoMenu.target.repo.path, menuBranch])}
          label={menuBranch ?? repoMenu.target.repo.name}
          deleteLabel={repoMenu.target.kind === "worktree" ? t("deleteWorktree") : undefined}
          x={repoMenu.x}
          y={repoMenu.y}
          trigger={repoMenu.trigger}
          onDelete={deleteFromMenu}
          onClose={closeRepoMenu}
        />
      )}
      {confirmation}
    </nav>
  );
}
