import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Disc3, RefreshCw } from "lucide-react";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { Release, ReleaseKind } from "@/api/types";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { OpenSpotify } from "@/components/OpenSpotify";
import { ArtistLinks } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { SpotifyReconnect } from "@/components/SpotifyReconnect";
import {
  EmptyState,
  ErrorState,
  LoadingRows,
  errorText,
} from "@/components/States";
import { Button } from "@/components/ui/button";
import { DateFormatter } from "@/lib/date";
import { releaseDate, releaseGroup, type ReleaseGroup } from "@/lib/releases";
import { Segmented } from "@/components/ui/segmented";

const PAGE = 50;
const GROUPS: ReleaseGroup[] = ["week", "month", "earlier"];

/** New releases of the artists the account follows on Spotify. */
export default function NewReleases() {
  const { t } = useTranslation("newReleases");
  const [kind, setKind] = useState<ReleaseKind>("");
  const queryClient = useQueryClient();
  // The visit before this one, once this one is recorded: "new" is measured
  // against it for as long as the page is open.
  const since = useRef<string | null | undefined>(undefined);
  const q = useInfiniteQuery({
    queryKey: ["new-releases", kind],
    queryFn: ({ pageParam }) =>
      api.newReleases(kind, PAGE, pageParam, since.current ?? undefined),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.more ? pages.length * PAGE : undefined,
    placeholderData: keepPreviousData,
    // Nothing of an earlier visit is shown with its old markers.
    gcTime: 0,
  });
  const first = q.data?.pages[0];
  const releases = q.data?.pages.flatMap((p) => p.releases) ?? [];

  useEffect(() => {
    if (!first || first.missingScope || since.current !== undefined) return;
    since.current = first.seenAt;
    api.markReleasesSeen().catch(() => {});
  }, [first]);

  const refresh = useMutation({
    mutationFn: api.refreshReleases,
    onSuccess: () => toast.success(t("refreshQueued")),
    onError: (err) => toast.error(errorText(err)),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: ["new-releases"] }),
  });

  return (
    <>
      <PageHeader
        title={t("title")}
        subtitle={t("subtitle")}
        showInterval={false}
      />
      {q.isLoading && <LoadingRows rows={8} />}
      {q.error && !first && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {first && (
        <div className="grid gap-10">
          {first.missingScope && (
            <SpotifyReconnect
              missingScopes={["user-follow-read"]}
              text={t("reconnect")}
            />
          )}
          <div className="grid gap-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <Segmented<ReleaseKind>
                label={t("kind.label")}
                value={kind}
                onChange={setKind}
                options={[
                  { value: "", label: t("kind.all") },
                  { value: "album", label: t("kind.album") },
                  { value: "single", label: t("kind.single") },
                ]}
              />
              {!first.missingScope && !first.off && (
                <div className="flex flex-wrap items-center gap-3">
                  {first.refreshAt && (
                    <span className="text-meta text-muted-foreground">
                      {t("refreshFrom", {
                        time: DateFormatter.hourDayMonthYear(
                          new Date(first.refreshAt),
                        ),
                      })}
                    </span>
                  )}
                  <Button
                    variant="outline"
                    onClick={() => refresh.mutate()}
                    disabled={refresh.isPending || first.refreshAt !== null}
                  >
                    <RefreshCw className="size-4" aria-hidden />
                    {t("refresh")}
                  </Button>
                </div>
              )}
            </div>
            {first.off && (
              <p className="text-ui border-input rounded-md border px-3 py-2">
                <Trans
                  t={t}
                  i18nKey={`off.${first.off}`}
                  components={{
                    settings: (
                      <Link
                        to="/settings/statistics"
                        className="underline underline-offset-4"
                      />
                    ),
                  }}
                />
              </p>
            )}
            {!first.missingScope && !first.off && (
              <p className="text-ui text-muted-foreground" role="status">
                {first.syncedAt === null
                  ? t("status.waiting")
                  : first.checked < first.followed
                    ? t("status.progress", {
                        checked: first.checked,
                        count: first.followed,
                      })
                    : t("status.done", { count: first.followed })}
                {first.capped && ` ${t("status.capped")}`}
              </p>
            )}
          </div>
          {releases.length === 0 && !first.missingScope && (
            <Section>
              <EmptyState
                icon={<Disc3 className="size-6" aria-hidden />}
                title={t("empty.title")}
              >
                {t("empty.body")}
              </EmptyState>
            </Section>
          )}
          {GROUPS.map((group) => (
            <Group
              key={group}
              title={t(`groups.${group}`)}
              releases={releases.filter(
                (r) =>
                  releaseGroup(r.releaseDate, r.precision, first.today) ===
                  group,
              )}
            />
          ))}
          {q.isFetchNextPageError && <ErrorState error={q.error} />}
          {q.hasNextPage && (
            <div>
              <Button
                variant="outline"
                onClick={() => void q.fetchNextPage()}
                disabled={q.isFetchingNextPage}
              >
                {t("loadMore")}
              </Button>
            </div>
          )}
          <p className="text-meta text-muted-foreground">{t("attribution")}</p>
        </div>
      )}
    </>
  );
}

function Group({ title, releases }: { title: string; releases: Release[] }) {
  const id = useId();
  if (releases.length === 0) return null;
  return (
    <Section id={id} title={title}>
      <ul className="grid grid-cols-2 gap-x-4 gap-y-8 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
        {releases.map((r) => (
          <Item key={r.id} release={r} />
        ))}
      </ul>
    </Section>
  );
}

/** Cover first, then what it is; nothing lies on the artwork. */
function Item({ release: r }: { release: Release }) {
  const { t } = useTranslation("newReleases");
  const { t: tc } = useTranslation("components");
  return (
    <li className="flex min-w-0 flex-col items-start">
      <SpotifyCover
        item="album"
        id={r.id}
        name={r.name}
        images={r.images}
        size={200}
        linkClassName="w-full"
        className="aspect-square h-auto! w-full!"
      />
      <p className="text-ui mt-2 font-semibold break-words hyphens-auto">
        <a
          href={r.url}
          rel="noreferrer"
          className="underline-offset-4 hover:underline"
        >
          {r.name}
        </a>
      </p>
      <p className="text-meta text-muted-foreground break-words">
        <ArtistLinks artists={r.artists} />
      </p>
      <p className="text-meta text-muted-foreground mb-2">
        {t(`type.${r.type}`)} · {releaseDate(r)}
        {/* Under the text, so the titles of one row stay level. */}
        {r.isNew && (
          <span className="block pt-1">
            <span className="border-ring text-ring inline-block rounded-md border px-2 font-semibold">
              {t("new")}
            </span>
          </span>
        )}
      </p>
      <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1">
        <PlayButton
          trackId={r.id}
          name={r.name}
          kind="album"
          label={t("play", { name: r.name })}
        />
        <OpenSpotify
          kind="album"
          id={r.id}
          label={tc("cover.openSpotify", { name: r.name })}
        />
      </div>
    </li>
  );
}
