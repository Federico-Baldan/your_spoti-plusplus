import {
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import {
  Check,
  ExternalLink,
  ListPlus,
  Mic2,
  MoreHorizontal,
  Music2,
  Play,
  X,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuLabel,
  ContextMenuTrigger,
} from "@/components/ui/context-menu";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { usePlay } from "@/hooks/use-play";
import {
  applySelection,
  modeFromEvent,
  type SelectMode,
} from "@/lib/selection";
import { spotifyUrl } from "@/lib/spotify-url";
import { cn } from "@/lib/utils";

/**
 * Selection state of a track list; resets when `resetKey` changes (e.g. interval).
 * `toggle`: a click (or tap) adds/removes the row instead of replacing the selection.
 * `rowKeys`: names of the rows; when the list changes without a new `resetKey`
 * (a reload), the same rows stay selected.
 */
export function useTrackSelection(
  trackIds: string[],
  resetKey: unknown,
  { toggle = false, rowKeys }: { toggle?: boolean; rowKeys?: string[] } = {},
) {
  const [selected, setSelected] = useState<number[]>([]);
  const [lastKey, setLastKey] = useState(resetKey);
  const [lastRows, setLastRows] = useState(rowKeys);
  const pointerType = useRef<string>("mouse");
  const moved =
    rowKeys !== undefined &&
    lastRows !== undefined &&
    (rowKeys.length !== lastRows.length ||
      rowKeys.some((k, i) => k !== lastRows[i]));

  // Reset during render when the key changes (no effect, no extra paint with a stale selection).
  if (lastKey !== resetKey) {
    setLastKey(resetKey);
    setLastRows(rowKeys);
    setSelected([]);
  } else if (moved) {
    const at = new Map(rowKeys.map((k, i) => [k, i]));
    setLastRows(rowKeys);
    setSelected(selected.flatMap((i) => at.get(lastRows[i] ?? "") ?? []));
  }

  const select = (index: number, mode: SelectMode) =>
    setSelected((s) => applySelection(s, index, mode));

  const ids: string[] = [];
  for (const i of selected) {
    const id = trackIds[i];
    if (id && !ids.includes(id)) ids.push(id);
  }

  return {
    selected,
    selectedIds: ids,
    isSelected: (i: number) => selected.includes(i),
    clear: () => setSelected([]),
    /** For a row's check box: adds or removes that row. */
    toggleIndex: (i: number) => select(i, "add"),
    /** Replaces the selection (e.g. "alle Treffer auswählen"). */
    selectIndices: (indices: number[]) => setSelected(indices),
    rowProps: (index: number) => ({
      "aria-selected": selected.includes(index),
      tabIndex: 0,
      onPointerDown: (e: React.PointerEvent) => {
        pointerType.current = e.pointerType;
      },
      // Shift+click selects a range of rows: keep the browser from also
      // selecting text. Text stays selectable and copyable otherwise.
      onMouseDown: (e: MouseEvent) => {
        if (e.shiftKey) e.preventDefault();
      },
      onClick: (e: MouseEvent) => {
        if (pointerType.current === "touch" && !toggle) return;
        if ((e.target as HTMLElement).closest('a,button,[role="menuitem"]'))
          return;
        select(index, modeFromEvent(e, undefined, toggle));
      },
      onKeyDown: (e: KeyboardEvent) => {
        if (e.target !== e.currentTarget) return;
        if (e.key === " " || e.key === "Enter") {
          e.preventDefault();
          select(index, modeFromEvent(e, undefined, toggle));
        } else if (e.key === "Escape") {
          setSelected([]);
        } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
          e.preventDefault();
          const rows = (e.currentTarget.parentElement?.querySelectorAll(
            '[role="row"][tabindex]',
          ) ?? []) as NodeListOf<HTMLElement>;
          const list = Array.from(rows);
          const pos = list.indexOf(e.currentTarget as HTMLElement);
          list[pos + (e.key === "ArrowDown" ? 1 : -1)]?.focus();
        }
      },
      onContextMenu: () => select(index, "ifNotSelected"),
    }),
  };
}

interface ListProps {
  /** Accessible name of the list. */
  label: string;
  selection: ReturnType<typeof useTrackSelection>;
  header?: ReactNode;
  children: ReactNode;
  className?: string;
}

/**
 * Track rows with multi-select (click, Ctrl/Cmd+click, Shift+click, Space),
 * a context menu "Zur Playlist hinzufügen" and a selection bar.
 */
export function SelectableTrackList({
  label,
  selection,
  header,
  children,
  className,
}: ListProps) {
  const { t } = useTranslation("components");
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const count = selection.selectedIds.length;

  const addToPlaylist = () => {
    if (count === 0) return;
    openPlaylist({ type: "specific", songIds: selection.selectedIds });
  };

  const list = (
    <div
      role="grid"
      aria-label={label}
      aria-multiselectable
      className={className}
    >
      {header}
      <div role="rowgroup">{children}</div>
    </div>
  );

  return (
    <>
      {guest ? (
        list
      ) : (
        <ContextMenu>
          <ContextMenuTrigger asChild>{list}</ContextMenuTrigger>
          <ContextMenuContent>
            <ContextMenuLabel>
              {t("trackSelection.selected", { count })}
            </ContextMenuLabel>
            <ContextMenuItem onSelect={addToPlaylist} disabled={count === 0}>
              <ListPlus aria-hidden /> {t("trackSelection.addToPlaylist")}
            </ContextMenuItem>
          </ContextMenuContent>
        </ContextMenu>
      )}
      {count > 0 && (
        <div className="sticky bottom-[calc(4.25rem+env(safe-area-inset-bottom))] z-20 mt-4 flex justify-center lg:bottom-4">
          <div
            role="status"
            className="bg-popover text-popover-foreground border-input shadow-overlay text-ui flex items-center gap-2 rounded-xl border py-1.5 pr-1.5 pl-4 sm:gap-3"
          >
            <span className="tabular font-semibold whitespace-nowrap max-sm:sr-only">
              {t("trackSelection.selected", { count })}
            </span>
            {/* Phones: the number alone keeps the bar in one row. */}
            <span
              className="tabular flex items-center gap-1 font-semibold sm:hidden"
              aria-hidden
            >
              <Check className="size-4" />
              {count}
            </span>
            {!guest && (
              <Button onClick={addToPlaylist}>
                <ListPlus className="size-4 max-[24rem]:hidden" aria-hidden />
                {t("trackSelection.addToPlaylist")}
              </Button>
            )}
            <Button
              size="icon"
              variant="ghost"
              onClick={selection.clear}
              aria-label={t("trackSelection.clearSelection")}
            >
              <X className="size-4" aria-hidden />
            </Button>
          </div>
        </div>
      )}
    </>
  );
}

/** Row classes for a selectable row: a hairline above, a tint when selected. */
export function selectableRowClass(selected: boolean) {
  return cn(
    "group/row relative border-t transition-colors outline-offset-2",
    // The tint reaches past the row, so the text does not touch its edge.
    selected
      ? "bg-signal-soft shadow-[0.5rem_0_0_var(--signal-soft),-0.25rem_0_0_var(--signal-soft),-0.5rem_0_0_var(--signal)]"
      : "hover:bg-accent/50",
  );
}

/** "…" menu of a track row: play, add to playlist, open song/artist. */
export function TrackOptions({
  track,
  artistId,
}: {
  track: { id: string; name: string };
  artistId?: string;
}) {
  const { t } = useTranslation("components");
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const play = usePlay();
  const navigate = useNavigate();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="text-muted-foreground size-11"
          aria-label={t("trackSelection.options", { name: track.name })}
        >
          <MoreHorizontal className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {!guest && (
          <DropdownMenuItem onSelect={() => void play(track.id, track.name)}>
            <Play aria-hidden /> {t("common:actions.play")}
          </DropdownMenuItem>
        )}
        {!guest && (
          <DropdownMenuItem
            onSelect={() =>
              openPlaylist({ type: "specific", songIds: [track.id] })
            }
          >
            <ListPlus aria-hidden /> {t("trackSelection.addToPlaylist")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem onSelect={() => navigate(`/song/${track.id}`)}>
          <Music2 aria-hidden /> {t("trackSelection.songStats")}
        </DropdownMenuItem>
        {artistId && (
          <DropdownMenuItem onSelect={() => navigate(`/artist/${artistId}`)}>
            <Mic2 aria-hidden /> {t("trackSelection.artistStats")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem asChild>
          <a
            href={spotifyUrl("track", track.id)}
            target="_blank"
            rel="noreferrer"
          >
            <ExternalLink aria-hidden /> {t("trackSelection.openSpotify")}
          </a>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
