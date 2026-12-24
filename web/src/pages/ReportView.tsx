import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router";
import { ArrowLeft, Maximize2, Share2, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { ReportDetail, ReportEntry } from "@/api/types";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { ErrorState, PageLoading, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { UploadZipButton } from "@/components/reports/UploadZipButton";
import { relativeTime } from "@/lib/date";
import {
  REPORT_ALLOW,
  formatBytes,
  formatReportPeriod,
  reportSandbox,
} from "@/lib/reports";
import { ConfirmDialog, CopyField } from "@/pages/settings/parts";

export default function ReportView() {
  const { t } = useTranslation("reports");
  const { id = "" } = useParams();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  // Set after a delete: stops the detail query from loading it again.
  const [deleted, setDeleted] = useState(false);
  // The view URL carries a signed token; a refetch would reload the iframe,
  // so the detail is only refetched after own changes.
  const q = useQuery({
    queryKey: ["reports", id],
    queryFn: () => api.report(id),
    enabled: !deleted,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  });
  const frame = useRef<HTMLIFrameElement>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const w = q.data;

  /** Takes over changed fields without a new view URL (iframe stays). */
  const merge = (entry: ReportEntry) => {
    queryClient.setQueryData<ReportDetail>(["reports", id], (old) =>
      old ? { ...old, ...entry } : old,
    );
    void queryClient.invalidateQueries({
      queryKey: ["reports"],
      exact: true,
    });
  };

  if (deleted) return null;
  if (q.isLoading) return <PageLoading />;
  if (q.isError || !w)
    return <ErrorState error={q.error} retry={() => void q.refetch()} />;

  const period = formatReportPeriod(w.periodFrom, w.periodTo);
  return (
    <>
      <Button
        asChild
        variant="ghost"
        className="text-muted-foreground -ml-3 mb-2"
      >
        <Link to="/reports" aria-label={t("view.backLabel")}>
          <ArrowLeft className="size-4" aria-hidden />
          {t("view.backTitle")}
        </Link>
      </Button>
      <PageHeader
        title={w.title}
        showInterval={false}
        subtitle={[
          period,
          w.createdBy ? t("byline.by", { name: w.createdBy }) : null,
          t("byline.updated", { time: relativeTime(new Date(w.updatedAt)) }),
        ]
          .filter(Boolean)
          .join(" · ")}
        actions={
          <Button
            variant="outline"
            onClick={() => void frame.current?.requestFullscreen?.()}
          >
            <Maximize2 className="size-4" aria-hidden />
            {t("view.fullscreen")}
          </Button>
        }
      />

      <div className="grid gap-8">
        {w.summary && <p className="max-w-[65ch]">{w.summary}</p>}

        <div className="overflow-hidden border bg-black">
          <iframe
            ref={frame}
            key={w.viewUrl}
            src={w.viewUrl}
            title={w.title}
            sandbox={reportSandbox(w.viewUrl)}
            allow={REPORT_ALLOW}
            allowFullScreen
            className="block h-[min(85dvh,920px)] w-full border-0"
          />
        </div>

        <div className="cols cols-2 items-start">
          <SharePanel entry={w} onChange={merge} />
          <Section
            title={t("view.files")}
            description={t("view.filesDescription", {
              count: w.fileCount,
              size: formatBytes(w.sizeBytes),
            })}
          >
            <ul className="max-h-48 overflow-y-auto" tabIndex={0}>
              {w.files.map((f) => (
                <li
                  key={f.path}
                  className="text-meta flex justify-between gap-3 border-t py-1"
                >
                  <span className="truncate">{f.path}</span>
                  <span className="tabular text-muted-foreground shrink-0">
                    {formatBytes(f.size)}
                  </span>
                </li>
              ))}
            </ul>
            <div className="mt-4 flex flex-wrap gap-2">
              <UploadZipButton
                id={w.id}
                label={t("view.replaceZip")}
                onDone={() => {
                  void queryClient.invalidateQueries({ queryKey: ["reports"] });
                }}
              />
              <Button
                variant="destructive"
                onClick={() => setConfirmDelete(true)}
              >
                <Trash2 className="size-4" aria-hidden />
                {t("common:actions.delete")}
              </Button>
            </div>
          </Section>
        </div>
      </div>

      <ConfirmDialog
        open={confirmDelete}
        title={t("view.confirmDeleteTitle")}
        description={t("view.confirmDeleteDescription", { title: w.title })}
        confirmLabel={t("common:actions.delete")}
        destructive
        onClose={() => setConfirmDelete(false)}
        onConfirm={async () => {
          try {
            await api.deleteReport(w.id);
            toast.success(t("view.deleted"));
            setDeleted(true);
            navigate("/reports");
            queryClient.removeQueries({ queryKey: ["reports", id] });
            void queryClient.invalidateQueries({
              queryKey: ["reports"],
              exact: true,
            });
          } catch (err) {
            toast.error(t("view.deleteFailed", { error: errorText(err) }));
          }
        }}
      />
    </>
  );
}

function SharePanel({
  entry,
  onChange,
}: {
  entry: ReportEntry;
  onChange: (entry: ReportEntry) => void;
}) {
  const { t } = useTranslation("reports");
  const [busy, setBusy] = useState(false);
  const canShare = typeof navigator !== "undefined" && "share" in navigator;

  const toggle = async (enabled: boolean) => {
    setBusy(true);
    try {
      const res = await api.setReportShared(entry.id, enabled);
      onChange(res);
      toast.success(enabled ? t("share.linkOn") : t("share.linkOff"));
    } catch (err) {
      toast.error(t("share.changeFailed", { error: errorText(err) }));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Section title={t("share.title")} description={t("share.description")}>
      <div className="grid gap-4">
        <label className="text-ui flex min-h-11 items-center justify-between gap-4 border-t font-semibold">
          {t("share.publicLink")}
          <Switch
            checked={entry.shared}
            disabled={busy}
            onCheckedChange={(v) => void toggle(v)}
          />
        </label>
        {entry.shared && entry.shareUrl && (
          <>
            <CopyField value={entry.shareUrl} label={t("share.linkLabel")} />
            {canShare && (
              <Button
                variant="outline"
                className="justify-self-start"
                onClick={() =>
                  void navigator
                    .share({ title: entry.title, url: entry.shareUrl })
                    .catch(() => undefined)
                }
              >
                <Share2 className="size-4" aria-hidden />
                {t("share.shareButton")}
              </Button>
            )}
            <p className="text-meta text-muted-foreground">{t("share.hint")}</p>
          </>
        )}
      </div>
    </Section>
  );
}
