import { invoke } from "@tauri-apps/api/core";
import { useEffect, useMemo, useRef, useState } from "react";
import { AskAgentMenu, AskAgentThread, type LineSelection } from "./AskAgentThread";
import { useTranslation } from "react-i18next";
import { Icon } from "./Icon";
import { OutlineButton } from "./ui";

type ChangedFile = { path: string; patch: string | null };
type DiffState =
  | { status: "idle" | "loading" }
  | { status: "failed"; error: string }
  | { status: "ready"; files: ChangedFile[] };

interface Props {
  repoPath: string;
  branch: string;
  active: boolean;
  live: boolean;
}

export function RunChanges({ repoPath, branch, active, live }: Props) {
  const { t } = useTranslation();
  const [state, setState] = useState<DiffState>({ status: "idle" });
  const [selected, setSelected] = useState(0);
  const [expanded, setExpanded] = useState(false);
  const expandTrigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);

  async function load() {
    setExpanded(false);
    setState({ status: "loading" });
    try {
      const files = await invoke<ChangedFile[]>("load_git_diff", { path: repoPath, branch });
      setSelected(0);
      setState({ status: "ready", files });
    } catch (error) {
      setState({ status: "failed", error: String(error) });
    }
  }

  // Load the diff once per activation or branch once the run is not live.
  useEffect(() => {
    if (!active || live) return;
    void load();
  }, [active, live, repoPath, branch]);

  useEffect(() => {
    if (expanded) panel.current?.focus();
  }, [expanded]);

  useEffect(() => {
    if (!expanded) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      if (panel.current?.querySelector('[role="group"]') || document.querySelector('[role="menu"]')) return;
      collapse();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [expanded]);

  function collapse() {
    setExpanded(false);
    expandTrigger.current?.focus({ preventScroll: true });
  }

  if (!active) return null;

  const { status } = state;
  return (
    <>
      {status === "ready" && state.files.length > 0 && (
        <div className="flex shrink-0 flex-wrap items-center gap-3">
          <OutlineButton ref={expandTrigger} aria-haspopup="dialog" onClick={() => setExpanded(true)}>
            {t("expandChanges")}
          </OutlineButton>
        </div>
      )}
      {live ? <p role="status" className="text-muted">{t("changesWaiting")}</p>
        : status === "loading" ? <p role="status" className="text-muted">{t("changesLoading")}</p>
        : status === "failed" ? (
          <div className="flex flex-wrap items-center gap-3">
            <p role="alert" className="whitespace-pre-wrap break-words text-bad">
              {t("changesLoadError", { error: state.error })}
            </p>
            <OutlineButton onClick={() => void load()}>{t("retry")}</OutlineButton>
          </div>
        )
        : status === "ready" && (state.files.length
          ? (
            <div role={expanded ? "dialog" : undefined} aria-modal={expanded ? true : undefined}
              aria-label={expanded ? t("changes") : undefined}
              className={expanded
                ? "fixed inset-0 z-40 flex items-center justify-center bg-black/60"
                : "flex min-h-0 min-w-0 flex-1 flex-col"}>
              <div ref={panel} tabIndex={expanded ? -1 : undefined}
                className={expanded
                  ? "flex h-[calc(100%-2rem)] w-[calc(100%-2rem)] min-h-0 flex-col overflow-hidden rounded-lg border border-field-line bg-panel text-ink shadow-2xl focus:outline-none"
                  : "flex min-h-0 min-w-0 flex-1 flex-col"}>
                {expanded && (
                  <header className="flex shrink-0 items-center justify-between gap-4 border-b border-line px-5 py-3 sm:px-8">
                    <h2 className="text-lg font-semibold text-ink-strong">{t("changes")}</h2>
                    <OutlineButton onClick={collapse}>{t("closeChangesFullScreen")}</OutlineButton>
                  </header>
                )}
                <FileDiff files={state.files} selected={selected} setSelected={setSelected} repoPath={repoPath} branch={branch} />
              </div>
            </div>
          )
          : <p role="status" className="text-muted">{t("noChangesFound")}</p>)}
    </>
  );
}

function FileDiff({ files, selected, setSelected, repoPath, branch }: {
  files: ChangedFile[];
  selected: number;
  setSelected: (index: number) => void;
  repoPath: string;
  branch: string;
}) {
  const { t } = useTranslation();
  const file = files[selected];
  const entries = useMemo(() => groupFiles(files), [files]);
  const [menu, setMenu] = useState<{ x: number; y: number; file: number; trigger: HTMLButtonElement } | null>(null);
  const [wholeRequest, setWholeRequest] = useState<{ file: number; n: number } | null>(null);
  const requestCount = useRef(0);

  return (
    <div className="grid min-h-0 min-w-0 flex-1 grid-rows-[minmax(0,1fr)_minmax(0,2fr)] gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)] md:grid-rows-1">
      <nav aria-label={t("changedFiles")} className="min-h-0 overflow-auto rounded-md bg-panel p-2">
        <FileList entries={entries} selected={selected} onSelect={setSelected}
          onContextMenu={(index, x, y, trigger) => setMenu({ x, y, file: index, trigger })} />
      </nav>
      <FilePanel key={selected} file={file} repoPath={repoPath} branch={branch}
        wholeRequest={wholeRequest?.file === selected ? wholeRequest.n : 0} />
      {menu && (
        <AskAgentMenu x={menu.x} y={menu.y} trigger={menu.trigger} onClose={() => setMenu(null)}
          items={[{
            label: t("askAgentWholeFile"),
            onSelect: () => {
              setSelected(menu.file);
              requestCount.current += 1;
              setWholeRequest({ file: menu.file, n: requestCount.current });
              setMenu(null);
            },
          }]} />
      )}
    </div>
  );
}

type RowRange = { anchor: number; start: number; end: number; whole?: boolean };

function FilePanel({ file, repoPath, branch, wholeRequest }: {
  file: ChangedFile;
  repoPath: string;
  branch: string;
  wholeRequest: number;
}) {
  const { t } = useTranslation();
  const patch = useMemo(() => file.patch === null ? null : parsePatch(file.patch), [file.patch]);
  const [range, setRange] = useState<RowRange | null>(null);
  const wholeRows = patch && patch.rows.some((row) => "text" in row && row.text.trim()) ? patch.rows.length : 0;

  useEffect(() => {
    if (!wholeRequest || !wholeRows) return;
    setRange({ anchor: 0, start: 0, end: wholeRows - 1, whole: true });
  }, [wholeRequest, wholeRows]);

  return (
    <section aria-label={t("changesForFile", { filename: file.path })} tabIndex={0}
      className="min-h-0 min-w-0 overflow-auto rounded-md bg-panel">
      <header className="sticky left-0 top-0 z-10 flex items-baseline justify-between gap-3 border-b border-line bg-panel px-3 py-2 font-mono text-sm">
        <h3 className="min-w-0 break-all">{file.path}</h3>
        {patch && (patch.added > 0 || patch.removed > 0) && (
          <span className="flex shrink-0 gap-2 tabular-nums"
            aria-label={t("diffLineTotals", { added: patch.added, removed: patch.removed })}>
            <span className="text-ok">+{patch.added}</span>
            <span className="text-bad">−{patch.removed}</span>
          </span>
        )}
      </header>
      {patch ? <PatchRows rows={patch.rows} filePath={file.path} repoPath={repoPath} branch={branch}
        range={range} setRange={setRange} />
        : <p role="status" className="px-3 py-2 text-muted">{t("diffTooLarge")}</p>}
    </section>
  );
}

/** Rows of the selected text, when the browser selection starts and ends inside `container`'s diff rows. */
function selectedRows(container: HTMLElement | null, target: Node) {
  const selection = window.getSelection();
  if (!container || !selection || selection.isCollapsed || !selection.rangeCount) return null;
  if (!selection.containsNode(target, true)) return null;
  const range = selection.getRangeAt(0);
  const row = (node: Node) => (node instanceof Element ? node : node.parentElement)?.closest<HTMLElement>("[data-row]");
  const first = row(range.startContainer);
  const last = row(range.endContainer);
  if (!first || !last || !container.contains(first) || !container.contains(last)) return null;
  const start = Number(first.dataset.row);
  const end = Number(last.dataset.row);
  return { start: Math.min(start, end), end: Math.max(start, end) };
}

/**
 * Diff rows. Dragging over the line numbers, or right-clicking selected text,
 * selects lines to ask an agent about.
 */
function PatchRows({ rows, filePath, repoPath, branch, range, setRange }: {
  rows: DiffRow[];
  filePath: string;
  repoPath: string;
  branch: string;
  range: RowRange | null;
  setRange: (range: RowRange | null) => void;
}) {
  const { t } = useTranslation();
  const [dragging, setDragging] = useState(false);
  const [menu, setMenu] = useState<{ x: number; y: number; start: number; end: number } | null>(null);
  const container = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!dragging) return;
    const stop = () => setDragging(false);
    window.addEventListener("mouseup", stop);
    return () => window.removeEventListener("mouseup", stop);
  }, [dragging]);

  function extend(index: number, anchor: number) {
    setRange({ anchor, start: Math.min(anchor, index), end: Math.max(anchor, index) });
  }

  const selection = range && !dragging ? describeSelection(rows, range.start, range.end, filePath, range.whole) : null;
  const isSelected = (index: number) => !!range && index >= range.start && index <= range.end;
  const renderRows = (from: number, to: number) => (
    <pre className="w-max min-w-full py-1 font-mono text-sm leading-6"><code className="block">
      {rows.slice(from, to).map((row, offset) => {
        const index = from + offset;
        const gutter = {
          title: t("askAgentSelectHint"),
          onMouseDown: (event: React.MouseEvent) => {
            if (event.button !== 0) return;
            event.preventDefault();
            if (event.shiftKey && range) extend(index, range.anchor);
            else { extend(index, index); setDragging(true); }
          },
          onMouseEnter: () => { if (dragging && range) extend(index, range.anchor); },
        };
        return (
          <span key={index} data-row={index} data-diff-line={row.kind} aria-selected={"text" in row && isSelected(index) ? "true" : undefined}
            className={"grid grid-cols-[3.5rem_3.5rem_1.5rem_1fr] " + diffRowTone[row.kind]
              + ("text" in row && isSelected(index) ? " !bg-info/15 shadow-[inset_3px_0_0_var(--color-info)]" : "")}>
            {"text" in row ? (
              <>
                <span {...gutter} className="cursor-pointer border-r border-line px-2 text-right text-muted tabular-nums select-none hover:text-ink">{row.old}</span>
                <span {...gutter} className="cursor-pointer border-r border-line px-2 text-right text-muted tabular-nums select-none hover:text-ink">{row.new}</span>
                <span className="text-center select-none">{row.marker}</span>
                <span className="pr-3 text-ink">{row.text}</span>
              </>
            ) : <span className="col-span-4 px-3">{row.label}</span>}
          </span>
        );
      })}
    </code></pre>
  );

  const thread = selection && range && (
    <AskAgentThread key={`${range.start}-${range.end}-${!!range.whole}`} repoPath={repoPath} branch={branch}
      selection={selection} onDismiss={() => setRange(null)} />
  );
  // The whole-file thread opens above the diff; a line thread opens under its last line.
  const split = range?.whole ? 0 : range ? range.end + 1 : rows.length;

  return (
    <div ref={container} onContextMenu={(event) => {
      if ((event.target as Element).closest('[role="group"]')) return;
      const found = selectedRows(container.current, event.target as Node);
      if (!found) return;
      event.preventDefault();
      setMenu({ x: event.clientX, y: event.clientY, ...found });
    }}>
      {thread ? (
        <>
          {split > 0 && renderRows(0, split)}
          {thread}
          {split < rows.length && renderRows(split, rows.length)}
        </>
      ) : renderRows(0, rows.length)}
      {menu && (
        <AskAgentMenu x={menu.x} y={menu.y} onClose={() => setMenu(null)}
          items={[{
            label: t("askAgentSelection"),
            onSelect: () => {
              window.getSelection()?.removeAllRanges();
              setRange({ anchor: menu.start, start: menu.start, end: menu.end });
              setMenu(null);
            },
          }]} />
      )}
    </div>
  );
}

/** Upper bound on diff lines sent to the agent, so the prompt stays under OS argument limits. */
const MAX_PROMPT_LINES = 1500;

function describeSelection(rows: DiffRow[], start: number, end: number, filePath: string, whole = false): LineSelection | null {
  const lines = rows.slice(start, end + 1).filter((row) => "text" in row);
  if (!lines.length) return null;
  if (lines.every((row) => !("text" in row) || row.text.trim() === "")) return null;
  const number = (row: (typeof lines)[number]) => ("text" in row ? row.new ?? row.old : undefined);
  const first = number(lines[0]);
  const last = number(lines[lines.length - 1]);
  const text = lines.slice(0, MAX_PROMPT_LINES).map((row) => "text" in row
    ? (row.kind === "addition" ? "+" : row.kind === "deletion" ? "-" : " ") + row.text : "");
  if (lines.length > MAX_PROMPT_LINES) text.push(`… ${lines.length - MAX_PROMPT_LINES} more lines; read the file in the worktree.`);
  return {
    filePath,
    lineRange: whole ? "all changed lines in the file" : first === last ? `L${first}` : `L${first}–${last}`,
    selectedLines: text.join("\n"),
    whole,
  };
}

type DiffRow =
  | { kind: "hunk" | "note"; label: string }
  | { kind: "addition" | "deletion" | "context"; old?: number; new?: number; marker: string; text: string };

const diffRowTone = {
  hunk: "bg-info/10 text-info",
  note: "text-muted",
  context: "",
  addition: "bg-ok/10 text-ok",
  deletion: "bg-bad/10 text-bad",
};

function parsePatch(patch: string) {
  const rows: DiffRow[] = [];
  const metadata: DiffRow[] = [];
  let oldLine = 0;
  let newLine = 0;
  let added = 0;
  let removed = 0;

  for (const line of patch.replace(/\n$/, "").split("\n")) {
    const hunk = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/.exec(line);
    if (hunk) {
      oldLine = Number(hunk[1]);
      newLine = Number(hunk[2]);
      rows.push({ kind: "hunk", label: line });
    } else if (rows.length === 0) {
      metadata.push({ kind: "note", label: line });
    } else if (line.startsWith("+")) {
      rows.push({ kind: "addition", new: newLine++, marker: "+", text: line.slice(1) });
      added++;
    } else if (line.startsWith("-")) {
      rows.push({ kind: "deletion", old: oldLine++, marker: "−", text: line.slice(1) });
      removed++;
    } else if (line.startsWith(" ") || line === "") {
      rows.push({ kind: "context", old: oldLine++, new: newLine++, marker: "", text: line.slice(1) });
    } else {
      rows.push({ kind: "note", label: line });
    }
  }

  return { rows: rows.length ? rows : metadata, added, removed };
}

type FileEntry = { name: string; path: string; index: number };
type FolderEntry = { name: string; children: FileEntries };
type FileEntries = Map<string, FileEntry | FolderEntry>;

function groupFiles(files: ChangedFile[]): FileEntries {
  const root: FileEntries = new Map();
  files.forEach(({ path }, index) => {
    const parts = path.split("/");
    const name = parts.pop()!;
    let entries = root;
    for (const folderName of parts) {
      const key = `folder:${folderName}`;
      const existing = entries.get(key);
      const folder = existing && "children" in existing ? existing : { name: folderName, children: new Map() };
      entries.set(key, folder);
      entries = folder.children;
    }
    // Git can report a file replaced by a folder at the same path.
    entries.set(`file:${index}`, { name, path, index });
  });
  return root;
}

interface FileListProps {
  entries: FileEntries;
  selected: number;
  onSelect: (index: number) => void;
  onContextMenu: (index: number, x: number, y: number, trigger: HTMLButtonElement) => void;
  nested?: boolean;
}

const fileRow = "flex w-full min-w-0 items-center gap-2 rounded-sm px-2 py-1.5 text-left font-mono text-sm hover:bg-selected focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-info";

function FileList({ entries, selected, onSelect, onContextMenu, nested }: FileListProps) {
  return (
    <ul className={nested ? "ml-4 border-l border-line pl-1" : undefined}>
      {Array.from(entries, ([key, entry]) => (
        <li key={key}>
          {"children" in entry ? (
            <FolderRow entry={entry} selected={selected} onSelect={onSelect} onContextMenu={onContextMenu} />
          ) : (
            <button type="button" title={entry.path} aria-current={entry.index === selected ? "true" : undefined}
              className={`${fileRow} aria-[current=true]:bg-selected`}
              onClick={() => onSelect(entry.index)}
              onContextMenu={(event) => {
                event.preventDefault();
                onContextMenu(entry.index, event.clientX, event.clientY, event.currentTarget);
              }}>
              <Icon name="file" className="size-4 shrink-0 text-muted" />
              <span className="truncate">{entry.name}</span>
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}

function FolderRow({ entry, selected, onSelect, onContextMenu }: {
  entry: FolderEntry;
} & Pick<FileListProps, "selected" | "onSelect" | "onContextMenu">) {
  const [expanded, setExpanded] = useState(true);
  return (
    <>
      <button type="button" title={entry.name} aria-expanded={expanded} className={fileRow}
        onClick={() => setExpanded(!expanded)}>
        <Icon name={expanded ? "folder-open" : "folder"} className="size-4 shrink-0 text-muted" />
        <span className="truncate">{entry.name}</span>
      </button>
      <div hidden={!expanded}>
        <FileList entries={entry.children} selected={selected} onSelect={onSelect}
          onContextMenu={onContextMenu} nested />
      </div>
    </>
  );
}
