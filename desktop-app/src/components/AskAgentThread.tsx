import { invoke } from "@tauri-apps/api/core";
import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { OutlineButton, PrimaryButton, TextButton } from "./ui";
import { WalkthroughMarkdown } from "./Walkthrough";

const HOST_AGENTS = ["claude", "codex", "opencode", "pi"];

export type LineSelection = {
  filePath: string;
  lineRange: string;
  selectedLines: string;
  /** The whole file's changes, rather than a line range. */
  whole?: boolean;
};

type Phase =
  | { kind: "compose" }
  | { kind: "asking"; requestId: string; agent: string; question: string }
  | { kind: "answered"; agent: string; question: string; answer: string }
  | { kind: "failed"; agent: string; question: string; error: string };

interface Props {
  repoPath: string;
  branch: string;
  selection: LineSelection;
  onDismiss: () => void;
}

export type AskAgentMenuItem = { label: string; onSelect: () => void };

/** Right-click menu used by the diff selection and the changed-files list. */
export function AskAgentMenu({ x, y, items, onClose, trigger }: {
  x: number;
  y: number;
  items: AskAgentMenuItem[];
  onClose: () => void;
  /** Restored focus target when the menu closes and nothing else takes focus. */
  trigger?: HTMLButtonElement | null;
}) {
  const { t } = useTranslation();
  const menuRef = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    const menu = menuRef.current;
    if (!menu) return;
    const rect = menu.getBoundingClientRect();
    menu.style.left = `${Math.max(8, Math.min(x, window.innerWidth - rect.width - 8))}px`;
    menu.style.top = `${Math.max(8, Math.min(y, window.innerHeight - rect.height - 8))}px`;
    menu.querySelector<HTMLButtonElement>("[role=menuitem]")?.focus();
    const outside = (event: PointerEvent) => { if (!menu.contains(event.target as Node)) onClose(); };
    const dismiss = () => onClose();
    document.addEventListener("pointerdown", outside, true);
    window.addEventListener("resize", dismiss);
    window.addEventListener("scroll", dismiss, true);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      window.removeEventListener("resize", dismiss);
      window.removeEventListener("scroll", dismiss, true);
      if (trigger?.isConnected) trigger.focus();
    };
  }, [x, y, onClose, trigger]);

  const item = "min-h-9 w-full rounded px-3 text-left text-ink hover:bg-selected focus:bg-selected focus:outline-none";
  return createPortal(
    <div ref={menuRef} role="menu" aria-label={t("askAgentMenu")} style={{ left: x, top: y }}
      className="fixed z-50 min-w-56 rounded-md border border-line bg-panel p-1 font-sans text-md shadow-lg"
      onContextMenu={(event) => event.preventDefault()}
      onKeyDown={(event) => {
        const { key } = event;
        if (key === "Escape" || key === "Tab") {
          event.preventDefault();
          event.stopPropagation();
          onClose();
        } else if (["ArrowDown", "ArrowUp", "Home", "End"].includes(key)) {
          event.preventDefault();
          const buttons = [...event.currentTarget.querySelectorAll<HTMLButtonElement>("[role=menuitem]")];
          const current = buttons.indexOf(document.activeElement as HTMLButtonElement);
          const next = key === "Home" ? 0 : key === "End" ? buttons.length - 1
            : (current + (key === "ArrowDown" ? 1 : -1) + buttons.length) % buttons.length;
          buttons[next]?.focus();
        }
      }}>
      {items.map((menuItem, index) => (
        <button key={index} type="button" role="menuitem" className={item} onClick={menuItem.onSelect}>
          {menuItem.label}
        </button>
      ))}
    </div>,
    document.body,
  );
}

/** Inline, review-comment-style box that asks a host agent about the selected diff lines. */
export function AskAgentThread({ repoPath, branch, selection, onDismiss }: Props) {
  const { t } = useTranslation();
  const id = useId();
  const [agent, setAgent] = useState(HOST_AGENTS[0]);
  const [question, setQuestion] = useState(() => t("askAgentDefaultQuestion"));
  const [phase, setPhase] = useState<Phase>({ kind: "compose" });
  const runningRequest = useRef<string | null>(null);
  const questionInput = useRef<HTMLTextAreaElement>(null);
  const thread = useRef<HTMLDivElement>(null);

  // Stop a running agent when the box closes (new selection, file change, dismiss).
  useEffect(() => () => {
    if (runningRequest.current) void invoke("cancel_agent_question", { requestId: runningRequest.current });
  }, []);

  // Escape dismisses the thread even after the form unmounts on submit.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !event.defaultPrevented) {
        // Marks the key as handled so the full-screen Changes view stays open.
        event.preventDefault();
        onDismiss();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onDismiss]);

  useEffect(() => {
    if (phase.kind === "compose") questionInput.current?.focus();
    else thread.current?.focus();
  }, [phase.kind]);

  async function ask(asked: string) {
    const requestId = crypto.randomUUID();
    runningRequest.current = requestId;
    setPhase({ kind: "asking", requestId, agent, question: asked });
    try {
      const answer = await invoke<string>("ask_agent", {
        path: repoPath, branch, agent, requestId,
        question: { ...selection, question: asked },
      });
      if (runningRequest.current === requestId) setPhase({ kind: "answered", agent, question: asked, answer });
    } catch (error) {
      if (runningRequest.current === requestId) setPhase({ kind: "failed", agent, question: asked, error: String(error) });
    } finally {
      if (runningRequest.current === requestId) runningRequest.current = null;
    }
  }

  function cancel() {
    if (phase.kind !== "asking") return;
    runningRequest.current = null;
    void invoke("cancel_agent_question", { requestId: phase.requestId });
    setPhase({ kind: "compose" });
  }

  const context = (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap rounded-[4px] border border-field-line px-2 py-0.5 font-mono text-xs text-ink">
      {selection.filePath.split("/").pop()}{" "}
      <span className="font-semibold text-info">{selection.whole ? t("askAgentWholeFileChip") : selection.lineRange}</span>
    </span>
  );
  const readOnly = <span className="text-xs text-muted">{t("askAgentReadOnly")}</span>;

  return (
    <div role="group" ref={thread} tabIndex={-1}
      aria-label={selection.whole ? t("askAgentAboutFile") : t("askAgentAboutLines", { range: selection.lineRange })}
      className="sticky left-0 my-2 ml-[7.5rem] mr-3 flex flex-col gap-3 rounded-md border border-l-[3px] border-field-line border-l-info bg-canvas px-4 py-3.5 font-sans">
      {phase.kind === "compose" ? (
        <form className="flex flex-col gap-3" onSubmit={(event) => {
          event.preventDefault();
          if (question.trim()) void ask(question.trim());
        }}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            {context}
            <label className="flex items-center gap-2 text-sm text-muted">
              {t("askAgentAgent")}
              <select value={agent} onChange={(event) => setAgent(event.target.value)}
                className="min-h-9 rounded-md border border-field-line bg-canvas px-2 text-md text-ink">
                {HOST_AGENTS.map((name) => <option key={name} value={name}>{name}</option>)}
              </select>
            </label>
          </div>
          <label htmlFor={`${id}-question`} className="flex flex-col gap-1.5 text-sm text-muted">
            {t("askAgentQuestion")}
            <textarea id={`${id}-question`} ref={questionInput} rows={2} value={question}
              placeholder={t("askAgentQuestionPlaceholder")}
              onChange={(event) => setQuestion(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
                  event.preventDefault();
                  event.currentTarget.form?.requestSubmit();
                }
              }}
              className="w-full resize-y rounded-md border border-field-line bg-canvas px-3 py-2.5 text-md leading-[1.55] text-ink" />
          </label>
          <div className="flex flex-wrap items-center justify-between gap-2">
            {readOnly}
            <span className="flex items-center gap-3">
              <TextButton tone="muted" onClick={onDismiss}>{t("cancel")}</TextButton>
              <PrimaryButton type="submit" disabled={!question.trim()}>{t("askAgentAsk")}</PrimaryButton>
            </span>
          </div>
        </form>
      ) : (
        <>
          <p className="border-l-[3px] border-field-line pl-2.5 text-md text-ink-strong">{phase.question}</p>
          <div className="flex flex-wrap items-center gap-2.5 text-xs text-muted">{context}<span>{phase.agent}</span></div>
          {phase.kind === "asking" ? (
            <div role="status" aria-label={t("askAgentThinking", { agent: phase.agent })}
              className="flex items-center gap-2.5 text-md text-muted">
              <span className="stage-activity w-6" aria-hidden="true"><span /><span /><span /><span /></span>
              <TextButton tone="muted" onClick={cancel}>{t("cancel")}</TextButton>
            </div>
          ) : phase.kind === "failed" ? (
            <>
              <p role="alert" className="whitespace-pre-wrap break-words text-md text-bad">{t("askAgentError", { error: phase.error })}</p>
              <div className="flex gap-3">
                <OutlineButton onClick={() => void ask(phase.question)}>{t("askAgentRetry")}</OutlineButton>
                <TextButton tone="muted" onClick={onDismiss}>{t("askAgentDismiss")}</TextButton>
              </div>
            </>
          ) : (
            <>
              <WalkthroughMarkdown content={phase.answer} className="text-md" />
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs text-muted">{t("askAgentNotSaved")}</span>
                <span className="flex items-center gap-3">
                  <TextButton tone="muted" onClick={onDismiss}>{t("askAgentDismiss")}</TextButton>
                  <OutlineButton onClick={() => {
                    setQuestion(t("askAgentDefaultQuestion"));
                    setPhase({ kind: "compose" });
                  }}>{t("askAgentAnother")}</OutlineButton>
                </span>
              </div>
            </>
          )}
        </>
      )}
    </div>
  );
}
