import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { ArrowDown, ArrowRightLeft, ArrowUp, ShieldCheck } from "lucide-react";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { InfiniteSentinel } from "@/components/InfiniteSentinel";
import {
  selectableRowClass,
  useTrackSelection,
} from "@/components/TrackSelection";
import { Checkbox } from "@/components/ui/checkbox";
import { DateFormatter, relativeTime } from "@/lib/date";
import {
  DEFAULT_DIR,
  likedElsewhereHint,
  likedElsewhereLabel,
  skipNumbers,
  type EvaluatedTrack,
  type SortDir,
  type SortKey,
} from "@/lib/cleanup";
import { formatNumber, imageFromUrl, joinNames } from "@/lib/format";
import { cn } from "@/lib/utils";

/** Rows rendered per step; more appear while scrolling (1000+ songs stay smooth). */
const STEP = 100;

// Below 900px: check box, cover, title, play; the values follow on their own
// line, each with its label. From 900px: one column per value.
const GRID =
  "grid items-center gap-x-3 grid-cols-[2.75rem_40px_minmax(0,1fr)_2.75rem] min-[56.25rem]:grid-cols-[2.75rem_2rem_40px_minmax(0,1fr)_6rem_6.5rem_7rem_2.75rem] xl:grid-cols-[2.75rem_2rem_40px_minmax(0,1fr)_6rem_6.5rem_7rem_6rem_2.75rem]";

const WIDE = "hidden min-[56.25rem]:block";

function SortHeader({
  label,
  sortKey,
  sort,
  onSort,
  className,
}: {
  label: string;
  sortKey: SortKey;
  sort: { key: SortKey; dir: SortDir };
  onSort: (s: { key: SortKey; dir: SortDir }) => void;
  className?: string;
}) {
  const active = sort.key === sortKey;
  const Icon = sort.dir === "asc" ? ArrowUp : ArrowDown;
  return (
    <span
      role="columnheader"
      aria-sort={
        active ? (sort.dir === "asc" ? "ascending" : "descending") : "none"
      }
      className={className}
    >
      <button
        type="button"
        onClick={() =>
          onSort(
            active
              ? { key: sortKey, dir: sort.dir === "asc" ? "desc" : "asc" }
              : { key: sortKey, dir: DEFAULT_DIR[sortKey] },
          )
        }
        className={cn(
          "hover:text-foreground hit-44 inline-flex min-h-9 cursor-pointer items-center gap-1 rounded-md whitespace-nowrap",
          active && "text-foreground font-semibold",
          className?.includes("text-right") && "flex-row-reverse",
        )}
      >
        {label}
        {active && <Icon className="size-3" aria-hidden />}
      </button>
    </span>
  );
}

// Why a song is listed: neutral badges, told apart by icon and words.
function Chip({
  children,
  tone = "reason",
  title,
}: {
  children: ReactNode;
  tone?: "reason" | "protect" | "elsewhere";
  title?: string;
}) {
  return (
    <span
      title={title}
      className={cn(
        "border-input text-meta inline-flex items-center gap-1 rounded-md border px-2",
        tone === "reason" && "text-foreground font-medium",
        tone === "protect" && "text-muted-foreground",
        tone === "elsewhere" && "text-foreground border-dashed",
      )}
    >
      {children}
    </span>
  );
}

interface Props {
  rows: EvaluatedTrack[];
  sort: { key: SortKey; dir: SortDir };
  onSort: (s: { key: SortKey; dir: SortDir }) => void;
  selection: ReturnType<typeof useTrackSelection>;
  skipOnlySource: boolean;
  skipIncludeHistory: boolean;
  /** since when the source of plays is known (for the "hier/woanders" line) */
  contextSince: string | null;
}

/** Songs of the source with reason chips; multi-select like the other track lists. */
export function CleanupTable({
  rows,
  sort,
  onSort,
  selection,
  skipOnlySource,
  skipIncludeHistory,
  contextSince,
}: Props) {
  const { t } = useTranslation("cleanup");
  const [limit, setLimit] = useState(STEP);
  const shown = rows.slice(0, limit);

  return (
    <>
      <div
        role="grid"
        aria-label={t("table.label")}
        aria-multiselectable
        aria-rowcount={rows.length}
      >
        <div
          role="row"
          className="text-meta text-muted-foreground min-[56.25rem]:grid min-[56.25rem]:grid-cols-[2.75rem_2rem_40px_minmax(0,1fr)_6rem_6.5rem_7rem_2.75rem] flex flex-wrap items-center gap-x-4 pb-2 min-[56.25rem]:items-end min-[56.25rem]:gap-x-3 xl:grid-cols-[2.75rem_2rem_40px_minmax(0,1fr)_6rem_6.5rem_7rem_6rem_2.75rem]"
        >
          <span role="columnheader" className={WIDE}>
            <span className="sr-only">{t("table.select")}</span>
          </span>
          <SortHeader
            label={t("table.number")}
            sortKey="position"
            sort={sort}
            onSort={onSort}
          />
          <span role="columnheader" className={WIDE}>
            <span className="sr-only">{t("table.cover")}</span>
          </span>
          <span role="columnheader" className={WIDE}>
            {t("table.title")}
          </span>
          <SortHeader
            label={t("table.added")}
            sortKey="added"
            sort={sort}
            onSort={onSort}
          />
          <SortHeader
            label={t("table.plays")}
            sortKey="plays"
            sort={sort}
            onSort={onSort}
            className="min-[56.25rem]:text-right"
          />
          <SortHeader
            label={t("table.lastPlayed")}
            sortKey="lastPlayed"
            sort={sort}
            onSort={onSort}
          />
          <span role="columnheader" className="hidden text-right xl:block">
            {t("table.skips")}
          </span>
          <span role="columnheader" className={WIDE}>
            <span className="sr-only">{t("table.play")}</span>
          </span>
        </div>
        <div role="rowgroup">
          {shown.map((row, index) => (
            <Row
              key={`${row.item.position}-${row.item.track.id}`}
              row={row}
              selected={selection.isSelected(index)}
              onToggle={() => selection.toggleIndex(index)}
              rowProps={selection.rowProps(index)}
              skipOnlySource={skipOnlySource}
              skipIncludeHistory={skipIncludeHistory}
              contextSince={contextSince}
            />
          ))}
        </div>
      </div>
      <InfiniteSentinel
        hasMore={rows.length > limit}
        loading={false}
        error={null}
        onVisible={() => setLimit((l) => Math.min(rows.length, l + STEP))}
      />
    </>
  );
}

function Row({
  row,
  selected,
  onToggle,
  rowProps,
  skipOnlySource,
  skipIncludeHistory,
  contextSince,
}: {
  row: EvaluatedTrack;
  selected: boolean;
  onToggle: () => void;
  rowProps: ReturnType<ReturnType<typeof useTrackSelection>["rowProps"]>;
  skipOnlySource: boolean;
  skipIncludeHistory: boolean;
  contextSince: string | null;
}) {
  const { t } = useTranslation("cleanup");
  const { item, reasons } = row;
  const { track } = item;
  const skip = skipNumbers(item, skipOnlySource, skipIncludeHistory);
  const sourceKnown = item.sourcePlays + item.otherPlays > 0;
  const hint = likedElsewhereHint();
  const added = item.addedAt ? new Date(item.addedAt) : null;
  const last = item.lastPlayedAt ? new Date(item.lastPlayedAt) : null;

  const addedText = added ? (
    <time dateTime={item.addedAt!}>{DateFormatter.dayMonthYear(added)}</time>
  ) : (
    "–"
  );
  const lastText = last ? (
    <time dateTime={item.lastPlayedAt!} title={DateFormatter.dateTime(last)}>
      {relativeTime(last)}
    </time>
  ) : (
    t("table.never")
  );
  const sinceAdded = t("table.playsSinceAddedShort", {
    n: formatNumber(item.playsSinceAdded),
  });
  const skipText =
    skip.events > 0 ? (
      <span
        title={t(
          skipIncludeHistory ? "table.skipTitleHistory" : "table.skipTitle",
          { skips: skip.skips, events: skip.events },
        )}
      >
        {t("table.skipCount", { skips: skip.skips, events: skip.events })}
      </span>
    ) : (
      "–"
    );

  return (
    <div
      role="row"
      {...rowProps}
      className={cn(GRID, selectableRowClass(selected), "min-h-14 py-2")}
    >
      <span role="gridcell" className="flex justify-center">
        <Checkbox
          checked={selected}
          onCheckedChange={onToggle}
          aria-label={t("table.selectSong", { name: track.name })}
        />
      </span>
      <span
        role="gridcell"
        className={cn("tabular text-meta text-muted-foreground", WIDE)}
      >
        {item.position + 1}
      </span>
      <span role="gridcell">
        <SpotifyCover
          item="track"
          id={track.id}
          name={track.name}
          images={imageFromUrl(track.album.image)}
          size={40}
        />
      </span>
      <span role="gridcell" className="min-w-0">
        {/* new tab: selection and filters of the cleanup stay */}
        <span className="text-ui block truncate font-semibold">
          <Link
            to={`/song/${encodeURIComponent(track.id)}`}
            target="_blank"
            rel="noreferrer"
            className="hover:underline"
            title={t("table.openSong", { name: track.name })}
          >
            {track.name}
          </Link>
        </span>
        <span
          className="text-meta text-muted-foreground block truncate"
          title={joinNames(track.artists)}
        >
          {joinNames(track.artists)}
        </span>
        {sourceKnown && (
          <span
            className="tabular text-meta text-muted-foreground block truncate"
            title={
              contextSince
                ? t("table.sourcePlaysSince", {
                    date: DateFormatter.dayMonthYear(new Date(contextSince)),
                    here: item.sourcePlays,
                    other: item.otherPlays,
                  })
                : t("table.sourcePlays", {
                    here: item.sourcePlays,
                    other: item.otherPlays,
                  })
            }
          >
            {t("table.hereElsewhere", {
              here: formatNumber(item.sourcePlays),
              other: formatNumber(item.otherPlays),
            })}
          </span>
        )}
        {(reasons.length > 0 || row.elsewhereNote) && (
          <span className="mt-1 flex flex-wrap gap-1">
            {reasons.map((r) => (
              <Chip
                key={r.kind}
                title={r.kind === "likedElsewhere" ? hint : undefined}
              >
                {r.label}
              </Chip>
            ))}
            {row.elsewhereNote && (
              <Chip tone="elsewhere" title={hint}>
                <ArrowRightLeft className="size-3.5" aria-hidden />
                {likedElsewhereLabel(item)}
              </Chip>
            )}
            {row.protected && (
              <Chip tone="protect">
                <ShieldCheck className="size-3.5" aria-hidden />
                {t("table.protected")}
              </Chip>
            )}
          </span>
        )}
      </span>
      <span
        role="gridcell"
        className={cn("text-meta text-muted-foreground tabular", WIDE)}
      >
        {addedText}
      </span>
      <span role="gridcell" className={cn("text-right", WIDE)}>
        <span className="figure text-figure block">
          {formatNumber(item.plays)}
        </span>
        <span
          className="tabular text-meta text-muted-foreground block"
          title={t("table.playsSinceAdded")}
        >
          {sinceAdded}
        </span>
      </span>
      <span
        role="gridcell"
        className={cn("text-meta text-muted-foreground", WIDE)}
      >
        {lastText}
      </span>
      <span
        role="gridcell"
        className="tabular text-meta text-muted-foreground hidden text-right xl:block"
      >
        {skipText}
      </span>
      <span role="gridcell">
        <PlayButton trackId={track.id} name={track.name} />
      </span>
      <span
        role="gridcell"
        className="text-meta text-muted-foreground col-span-full flex flex-wrap gap-x-4 pl-14 min-[56.25rem]:hidden"
      >
        <span>
          {t("table.added")}: {addedText}
        </span>
        <span title={t("table.playsSinceAdded")}>
          {t("table.plays")}: {formatNumber(item.plays)} ({sinceAdded})
        </span>
        <span>
          {t("table.lastPlayed")}: {lastText}
        </span>
        {skip.events > 0 && (
          <span>
            {t("table.skips")}: {skipText}
          </span>
        )}
      </span>
    </div>
  );
}
