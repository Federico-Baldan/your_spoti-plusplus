import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useRef, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  FileJson,
  Loader2,
  MoreHorizontal,
  Upload,
} from "lucide-react";
import { Trans, useTranslation } from "react-i18next";
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type { ImporterState, ImportStatus, ImportType } from "@/api/types";
import { Section } from "@/components/Section";
import { ErrorState, LoadingRows, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import i18n from "@/i18n";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";

// Label and text of each type are under importer.types.<key>.
const TYPES: Record<ImportType, { key: string; prefix: string }> = {
  privacy: { key: "privacy", prefix: "StreamingHistory" },
  "full-privacy": { key: "fullPrivacy", prefix: "Streaming_History_Audio" },
};

// Status → key under importer.status.
const STATUS: Record<ImportStatus, string> = {
  progress: "progress",
  success: "success",
  failure: "failure",
  "failure-removed": "failureRemoved",
};

function importErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "ALREADY_IMPORTING")
      return i18n.t("settings:importer.alreadyImporting");
    if (err.code === "IMPORT_INIT_FAILED")
      return i18n.t("settings:importer.initFailed");
  }
  return i18n.t("settings:importer.failed", { error: errorText(err) });
}

/** Import of Spotify data exports, with progress polling every 2 s while one runs. */
export default function Importer() {
  const { t } = useTranslation("settings");
  const queryClient = useQueryClient();
  const imports = useQuery({
    queryKey: ["imports"],
    queryFn: api.imports,
    refetchInterval: (q) => {
      const active = (q.state.data ?? []).filter(
        (i) => i.status === "progress",
      );
      if (active.length === 0) return false;
      // Nothing moves while it waits for Spotify's limit.
      return active.every((i) => i.waitingUntil) ? 30_000 : 2000;
    },
  });
  const [type, setType] = useState<ImportType>("privacy");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const inputId = useId();

  const list = [...(imports.data ?? [])].sort(
    (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
  );
  const running = list.find((i) => i.status === "progress");
  const def = TYPES[type];
  const wrong = files.filter((f) => !f.name.startsWith(def.prefix));

  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: ["imports"] });

  const start = async () => {
    if (files.length === 0) return;
    setBusy(true);
    try {
      if (type === "privacy") await api.importPrivacy(files);
      else await api.importFullPrivacy(files);
      toast.success(t("importer.started"));
      setFiles([]);
      if (inputRef.current) inputRef.current.value = "";
      await refresh();
    } catch (err) {
      toast.error(importErrorText(err));
    } finally {
      setBusy(false);
    }
  };

  const retry = async (st: ImporterState) => {
    try {
      await api.retryImport(st._id);
      toast.success(t("importer.retried"));
      await refresh();
    } catch (err) {
      toast.error(importErrorText(err));
    }
  };

  const clean = async (st: ImporterState) => {
    try {
      await api.cleanImport(st._id);
      toast.success(t("importer.cleaned"));
      await refresh();
    } catch (err) {
      toast.error(t("importer.cleanFailed", { error: errorText(err) }));
    }
  };

  return (
    <Section
      title={t("importer.title")}
      description={t("importer.description")}
    >
      {imports.isLoading && <LoadingRows rows={2} />}
      {imports.isError && (
        <ErrorState
          error={imports.error}
          retry={() => void imports.refetch()}
        />
      )}

      {running && (
        <div className="grid gap-2" role="status" aria-live="polite">
          <div className="text-ui flex flex-wrap items-baseline justify-between gap-3">
            <span className="font-semibold">{t("importer.running")}</span>
            <span className="tabular text-muted-foreground">
              {t("importer.progress", {
                current: formatNumber(running.current),
                total: formatNumber(running.total),
              })}
            </span>
          </div>
          <div
            className="bg-accent h-2 overflow-hidden rounded-[2px]"
            role="progressbar"
            aria-label={t("importer.progressLabel")}
            aria-valuemin={0}
            aria-valuemax={running.total}
            aria-valuenow={running.current}
          >
            <div
              className="bg-primary h-full transition-[width] duration-500"
              style={{
                width: `${running.total > 0 ? Math.min(100, (running.current / running.total) * 100) : 0}%`,
              }}
            />
          </div>
          <p className="text-meta text-muted-foreground">
            {running.waitingUntil
              ? t("importer.waiting", {
                  time: DateFormatter.dateTime(new Date(running.waitingUntil)),
                })
              : t("importer.refreshHint")}
          </p>
        </div>
      )}

      {imports.data && !running && (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-4">
          <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
            <span className="text-ui font-semibold" id={`${inputId}-type`}>
              {t("importer.exportType")}
            </span>
            <Select
              value={type}
              onValueChange={(v) => {
                setType(v as ImportType);
              }}
            >
              <SelectTrigger
                aria-labelledby={`${inputId}-type`}
                className="w-full max-w-md *:data-[slot=select-value]:block *:data-[slot=select-value]:truncate"
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent position="popper">
                {(Object.keys(TYPES) as ImportType[]).map((k) => (
                  <SelectItem key={k} value={k}>
                    {t(`importer.types.${TYPES[k].key}.label`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <p className="text-ui text-muted-foreground max-w-[65ch]">
            {t(`importer.types.${def.key}.text`)}{" "}
            <Trans
              t={t}
              i18nKey="importer.requestExport"
              components={{
                link: (
                  <a
                    href="https://www.spotify.com/account/privacy/"
                    target="_blank"
                    rel="noreferrer"
                    className="text-foreground underline underline-offset-4"
                  />
                ),
              }}
            />
          </p>

          <div className="grid grid-cols-[minmax(0,1fr)] gap-2">
            <input
              ref={inputRef}
              id={inputId}
              type="file"
              accept=".json,application/json"
              multiple
              // Success clears the selection: no new one during the upload.
              disabled={busy}
              className="peer sr-only"
              onChange={(e) => setFiles(Array.from(e.target.files ?? []))}
            />
            <label
              htmlFor={inputId}
              className="hover:bg-accent/50 border-input text-ui peer-focus-visible:outline-ring flex cursor-pointer items-center gap-3 rounded-md border border-dashed px-4 py-4 transition-colors peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-disabled:cursor-default peer-disabled:opacity-50"
            >
              <Upload
                className="text-muted-foreground size-5 shrink-0"
                aria-hidden
              />
              <span className="min-w-0 [overflow-wrap:anywhere]">
                <span className="font-semibold">
                  {files.length > 0
                    ? t("importer.filesSelected", { count: files.length })
                    : t("importer.chooseFiles")}
                </span>
                <span className="text-muted-foreground block">
                  {t("importer.filesHint", { prefix: def.prefix })}
                </span>
              </span>
            </label>
            {files.length > 0 && (
              <ul className="text-ui grid grid-cols-[minmax(0,1fr)] gap-1">
                {files.map((f) => (
                  <li key={f.name} className="flex items-center gap-2">
                    <FileJson
                      className="text-muted-foreground size-4 shrink-0"
                      aria-hidden
                    />
                    <span
                      className={cn(
                        "truncate",
                        !f.name.startsWith(def.prefix) && "text-bad",
                      )}
                    >
                      {f.name}
                    </span>
                  </li>
                ))}
              </ul>
            )}
            {files.length > 0 && wrong.length > 0 && (
              <p className="text-bad text-ui flex items-start gap-2">
                <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
                {t("importer.wrongPrefix", {
                  count: wrong.length,
                  prefix: def.prefix,
                })}
              </p>
            )}
            {files.length > 0 && wrong.length === 0 && (
              <p className="text-good text-ui flex items-center gap-2">
                <CheckCircle2 className="size-4 shrink-0" aria-hidden />
                {t("importer.namesMatch")}
              </p>
            )}
          </div>
          <div>
            <Button
              onClick={() => void start()}
              disabled={files.length === 0 || busy}
            >
              {busy && <Loader2 className="size-4 animate-spin" aria-hidden />}
              {t("importer.start")}
            </Button>
          </div>
        </div>
      )}

      {list.length > 0 && (
        <div className="mt-5 border-t pt-4">
          <h3 className="text-ui mb-2 font-semibold">
            {t("importer.history")}
          </h3>
          <ul>
            {list.map((st) => (
              <li
                key={st._id}
                className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 border-t py-2.5"
              >
                <div className="text-ui min-w-0 flex-1 basis-48">
                  <p className="tabular font-semibold">
                    {DateFormatter.listenedAt(new Date(st.createdAt))}
                  </p>
                  <p className="text-meta text-muted-foreground">
                    {TYPES[st.type]
                      ? t(`importer.types.${TYPES[st.type].key}.label`)
                      : st.type}
                  </p>
                </div>
                <div className="text-ui flex flex-wrap items-center gap-x-3">
                  <span
                    className={cn(
                      st.status === "failure" && "text-bad",
                      st.status === "success" && "text-good",
                    )}
                  >
                    {STATUS[st.status]
                      ? t(`importer.status.${STATUS[st.status]}`)
                      : st.status}
                  </span>
                  <span className="tabular text-muted-foreground">
                    {formatNumber(st.current)}/{formatNumber(st.total)}
                  </span>
                  {st.status === "failure" && (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={t("importer.actionsLabel")}
                        >
                          <MoreHorizontal className="size-4" />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => void retry(st)}>
                          {t("common:actions.retry")}
                        </DropdownMenuItem>
                        <DropdownMenuItem
                          variant="destructive"
                          onSelect={() => void clean(st)}
                        >
                          {t("importer.clean")}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </div>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Section>
  );
}
