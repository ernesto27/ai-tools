import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { openPath } from "@tauri-apps/plugin-opener";
import { writeText } from "@tauri-apps/plugin-clipboard-manager";
import { LinkButton, TextButton } from "./ui";

type CopyStatus = "idle" | "copying" | "copied";

export function AuditReportLink({ path }: { path: string }) {
  const { t } = useTranslation();
  const [error, setError] = useState<string | null>(null);
  const [copyStatus, setCopyStatus] = useState<CopyStatus>("idle");
  const [copyError, setCopyError] = useState<string | null>(null);
  const filename = path.split(/[\\/]/).pop() ?? path;

  useEffect(() => {
    if (copyStatus !== "copied") return;
    const timer = setTimeout(() => setCopyStatus("idle"), 2000);
    return () => clearTimeout(timer);
  }, [copyStatus]);

  async function openReport() {
    setError(null);
    try {
      await openPath(path);
    } catch (error) {
      setError(String(error));
    }
  }

  async function copyReportPath() {
    setCopyError(null);
    setCopyStatus("copying");
    try {
      await writeText(path);
      setCopyStatus("copied");
    } catch (error) {
      setCopyStatus("idle");
      setCopyError(String(error));
    }
  }

  return (
    <div className="w-full min-w-0 text-xs">
      <div className="flex min-w-0 items-start gap-2">
        <div role="status" className="min-w-0">
          <LinkButton
            title={path}
            aria-label={t("auditReportSaved", { path: filename })}
            className="max-w-full break-all text-left text-info focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-info"
            onClick={() => void openReport()}
          >
            {filename}
          </LinkButton>
        </div>
        <TextButton
          tone="muted"
          aria-label={t("copyAuditReportPath")}
          title={t("copyAuditReportPath")}
          disabled={copyStatus === "copying"}
          onClick={() => void copyReportPath()}
          className="flex size-5 shrink-0 items-center justify-center rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-info disabled:opacity-40"
        >
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" className="size-3.5">
            <rect x="8" y="8" width="12" height="12" rx="2" />
            <path d="M16 8V4H4v12h4" />
          </svg>
        </TextButton>
        <span role="status" className="text-muted">{copyStatus === "copied" ? t("copied") : ""}</span>
      </div>
      {error && (
        <p role="alert" className="mt-2 break-words text-bad">
          {t("couldNotOpenAuditReportError", { error })}
        </p>
      )}
      {copyError && (
        <p role="alert" className="mt-2 break-words text-bad">
          {t("couldNotCopyPathError", { error: copyError })}
        </p>
      )}
    </div>
  );
}
