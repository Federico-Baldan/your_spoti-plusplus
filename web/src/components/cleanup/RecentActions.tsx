import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { Loader2, Undo2 } from "lucide-react";
import { api } from "@/api/endpoints";
import type { CleanupAction } from "@/api/types";
import { Cover } from "@/components/Cover";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import { DateFormatter, relativeTime } from "@/lib/date";
import { imageFromUrl, joinNames } from "@/lib/format";
import { playlistName } from "@/lib/backups";

/** "Letzte Aktionen" with undo (GET /api/cleanup/actions, newest first, max. 50). */
export function RecentActions({
  onUndo,
}: {
  onUndo: (actionId: number) => Promise<void>;
}) {
  const { t } = useTranslation("cleanup");
  const actions = useQuery({
    queryKey: ["cleanup-actions"],
    queryFn: api.cleanupActions,
  });
  const [busy, setBusy] = useState<number | null>(null);

  const undo = async (id: number) => {
    setBusy(id);
    try {
      await onUndo(id);
    } finally {
      setBusy(null);
    }
  };

  return (
    <Section
      id="cleanup-actions"
      title={t("recentActions.title")}
      description={t("recentActions.description")}
    >
      {actions.isLoading && <LoadingRows rows={2} />}
      {actions.isError && (
        <ErrorState
          error={actions.error}
          retry={() => void actions.refetch()}
        />
      )}
      {actions.data && actions.data.length === 0 && (
        <EmptyState title={t("recentActions.emptyTitle")}>
          {t("recentActions.empty")}
        </EmptyState>
      )}
      {actions.data && actions.data.length > 0 && (
        <ul>
          {actions.data.map((a) => (
            <ActionRow
              key={a.id}
              action={a}
              busy={busy === a.id}
              disabled={busy !== null}
              onUndo={() => void undo(a.id)}
            />
          ))}
        </ul>
      )}
    </Section>
  );
}

function ActionRow({
  action: a,
  busy,
  disabled,
  onUndo,
}: {
  action: CleanupAction;
  busy: boolean;
  disabled: boolean;
  onUndo: () => void;
}) {
  const { t } = useTranslation("cleanup");
  const created = new Date(a.createdAt);
  const n = a.tracks.length;
  const names = a.tracks.slice(0, 3).map((track) =>
    t("recentActions.trackWithArtists", {
      name: track.name,
      artists: joinNames(track.artists),
    }),
  );
  const rest = n - names.length;
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t py-3">
      <div className="flex shrink-0 gap-1" aria-hidden>
        {a.tracks.slice(0, 3).map((t, i) => (
          <Cover
            key={`${t.id}-${i}`}
            images={imageFromUrl(t.album.image)}
            size={36}
          />
        ))}
      </div>
      <div className="min-w-0 flex-1 basis-64">
        <p className="text-ui">
          <Trans
            t={t}
            i18nKey={
              a.archive ? "recentActions.moved" : "recentActions.removed"
            }
            count={n}
            values={{
              source: playlistName(a.source),
              archive: a.archive?.name,
            }}
            components={{ strong: <strong className="font-semibold" /> }}
          />
        </p>
        <p
          className="text-meta text-muted-foreground truncate"
          title={a.tracks.map((t) => t.name).join(", ")}
        >
          {names.join(", ")}
          {rest > 0 && ` ${t("recentActions.more", { n: rest })}`}
        </p>
        {a.incomplete && !a.undoneAt && (
          <p className="text-meta text-bad font-semibold">
            {t("recentActions.incomplete")}
          </p>
        )}
        <p className="text-meta text-muted-foreground">
          <time dateTime={a.createdAt} title={DateFormatter.dateTime(created)}>
            {relativeTime(created)}
          </time>
          {a.undoneAt && (
            <>
              {" "}
              ·{" "}
              {t("recentActions.undoneAt", {
                time: relativeTime(new Date(a.undoneAt)),
              })}
            </>
          )}
        </p>
      </div>
      {!a.undoneAt && (
        <Button variant="outline" onClick={onUndo} disabled={disabled}>
          {busy ? (
            <Loader2 className="size-4 animate-spin" aria-hidden />
          ) : (
            <Undo2 className="size-4" aria-hidden />
          )}
          {t("common:actions.undo")}
        </Button>
      )}
    </li>
  );
}
