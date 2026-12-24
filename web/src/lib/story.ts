// The listening story (/story): which slides a period has. Pure; the data is
// loaded by components/story, the slides are drawn there.
import type {
  AlbumDateRatioItem,
  HistoryItem,
  HourOfDayItem,
  Session,
  SongsPerItem,
  SpokenShow,
  SpokenSummary,
  TimePerItem,
  TopAlbum,
  TopArtist,
  TopGenresResponse,
  TopSong,
} from "@/api/types";
import i18n from "@/i18n";
import { addDay, todayIn } from "./calendar";
import {
  DateFormatter,
  getDateZone,
  intervalToDisplay,
  localDate,
} from "./date";
import { formatDuration, formatNumber } from "./format";
import type { Interval, IntervalDetail } from "./intervals";

export type SlideId =
  | "opening"
  | "hours"
  | "day"
  | "streak"
  | "hour"
  | "artist"
  | "artists"
  | "song"
  | "songs"
  | "album"
  | "session"
  | "first"
  | "year"
  | "genres"
  | "podcasts"
  | "summary";

export interface Slide {
  id: SlideId;
  /** false: its data is still coming, and it may turn out to be left out. */
  ready: boolean;
}

/** Each answer: undefined while it loads, null when it cannot be had. */
export interface StoryData {
  /** songs_per by day: plays, streak, biggest day. */
  songs?: SongsPerItem[] | null;
  topSongs?: TopSong[] | null;
  /** time_per and songs_per by the bucket of the period. */
  time?: TimePerItem[] | null;
  counts?: SongsPerItem[] | null;
  /** time_per of the same length before, as one bucket. */
  previous?: TimePerItem[] | null;
  /** time_per by day, for the biggest day. */
  dayTime?: TimePerItem[] | null;
  hours?: HourOfDayItem[] | null;
  artists?: TopArtist[] | null;
  albums?: TopAlbum[] | null;
  sessions?: Session[] | null;
  first?: HistoryItem[] | null;
  years?: AlbumDateRatioItem[] | null;
  genres?: TopGenresResponse | null;
  podcasts?: SpokenSummary | null;
  shows?: SpokenShow[] | null;
}

export type Bucket = "day" | "month" | "year";

export interface StoryPeriod {
  start: Date;
  end: Date;
  /** First and last calendar day, in the statistics' time zone. */
  first: string;
  last: string;
  /** Calendar days from first to last. */
  days: number;
  bucket: Bucket;
}

const DAY_MS = 86_400_000;
const daysBetween = (a: string, b: string) =>
  Math.round((Date.parse(b) - Date.parse(a)) / DAY_MS) + 1;

export function storyBucket(
  start: Date,
  end: Date,
  zone = getDateZone(),
): Bucket {
  const a = todayIn(zone, start);
  const b = todayIn(zone, end);
  if (daysBetween(a, b) <= 45) return "day";
  const month = (d: string) =>
    Number(d.slice(0, 4)) * 12 + Number(d.slice(5, 7));
  return month(b) - month(a) < 24 ? "month" : "year";
}

export function storyPeriod(
  start: Date,
  end: Date,
  zone = getDateZone(),
): StoryPeriod {
  const first = todayIn(zone, start);
  const last = todayIn(zone, end);
  return {
    start,
    end,
    first,
    last,
    days: daysBetween(first, last),
    bucket: storyBucket(start, end, zone),
  };
}

/** What the copy calls the period: a year only for a calendar year. */
export function periodName(
  detail: IntervalDetail,
  interval: Interval,
  zone = getDateZone(),
): string {
  const first = todayIn(zone, interval.start);
  const last = todayIn(zone, interval.end);
  const year = first.slice(0, 4);
  if (
    (detail.type === "preset" && detail.name === "year") ||
    (first === `${year}-01-01` && last === `${year}-12-31`)
  )
    return year;
  if (detail.type === "preset" && detail.name === "month")
    return DateFormatter.monthYear(localDate(first));
  if (first === last) return DateFormatter.dayMonthYear(localDate(first));
  return intervalToDisplay(interval.start, interval.end);
}

/** Plays per calendar day ("YYYY-MM-DD"), only the days with plays. */
export function dailyPlays(rows: SongsPerItem[]): Map<string, number> {
  const map = new Map<string, number>();
  for (const r of rows) {
    if (!r._id?.year || !r._id.month || !r._id.day || !r.count) continue;
    const pad = (n: number) => String(n).padStart(2, "0");
    map.set(`${r._id.year}-${pad(r._id.month)}-${pad(r._id.day)}`, r.count);
  }
  return map;
}

export const totalPlays = (rows: SongsPerItem[]) =>
  rows.reduce((sum, r) => sum + r.count, 0);

export interface Run {
  start: string;
  end: string;
  days: number;
}

/** The longest row of days with music (the earliest of equals). */
export function longestRun(days: Map<string, number>): Run | null {
  let best: Run | null = null;
  let start = "";
  let previous = "";
  let length = 0;
  for (const day of [...days.keys()].sort()) {
    if (previous && addDay(previous, 1) === day) length += 1;
    else {
      start = day;
      length = 1;
    }
    previous = day;
    if (!best || length > best.days) best = { start, end: day, days: length };
  }
  return best;
}

/**
 * The days the streak circle draws: the whole period up to a year, else its
 * last 365 days, or the 365 ending with the longest run if that began earlier.
 */
export function discWindow(
  first: string,
  last: string,
  run: Run,
): [string, string] {
  if (daysBetween(first, last) <= 365) return [first, last];
  const from = addDay(last, -364);
  if (run.start >= from) return [from, last];
  const start = addDay(run.end, -364);
  return start < first ? [first, addDay(first, 364)] : [start, run.end];
}

function lasted(s: Session): number {
  const start = s.distanceToLast.distance[0]?.info.played_at;
  return start ? Date.parse(s.end) - Date.parse(start) : 0;
}

/**
 * The session that lasted longest. The top/sessions list is ranked without
 * the length of each session's last song, so it is not always item 0.
 */
export function longestSession(sessions: Session[]): Session | undefined {
  return sessions.reduce<Session | undefined>(
    (best, s) => (best && lasted(best) >= lasted(s) ? best : s),
    undefined,
  );
}

/** Its length in ms, 0 without one. */
export function sessionMs(sessions: Session[]): number {
  const s = longestSession(sessions);
  return s ? lasted(s) : 0;
}

/** Listening time as the story says it: no days, and from ten hours no minutes. */
export function storyDuration(ms: number): string {
  return ms < 36_000_000
    ? formatDuration(ms)
    : i18n.t("common:duration.hours", {
        n: formatNumber(Math.floor(ms / 3_600_000)),
      });
}

export const MIN_PLAYS = 10;

/**
 * The slides of a period, in order. A slide whose data is there but has
 * nothing to show is left out; one still loading is kept, not ready.
 */
export function storySlides(data: StoryData, period: StoryPeriod): Slide[] {
  const slides: Slide[] = [];
  const oneDay = period.days === 1;
  // null (cannot be had) leaves the slide out, undefined keeps it waiting.
  const add = (
    id: SlideId,
    needs: unknown[],
    show: () => boolean = () => true,
  ) => {
    if (needs.includes(null)) return;
    if (needs.includes(undefined)) slides.push({ id, ready: false });
    else if (show()) slides.push({ id, ready: true });
  };
  const days = () => dailyPlays(data.songs!);

  add("opening", [data.topSongs]);
  if (!oneDay) add("hours", [data.time, data.counts]);
  if (!oneDay)
    add("day", [data.songs, data.dayTime], () =>
      [...days().values()].some((n) => n >= 5),
    );
  if (period.days >= 14)
    add("streak", [data.songs], () => (longestRun(days())?.days ?? 0) >= 3);
  add("hour", [data.hours], () => data.hours!.some((h) => h.count > 0));
  add("artist", [data.artists], () => data.artists!.length > 0);
  add("artists", [data.artists], () => data.artists!.length >= 3);
  add("song", [data.topSongs], () => data.topSongs!.length > 0);
  add("songs", [data.topSongs], () => data.topSongs!.length >= 3);
  add("album", [data.albums], () => data.albums!.length > 0);
  add(
    "session",
    [data.sessions],
    () => sessionMs(data.sessions!) >= 30 * 60_000,
  );
  add("first", [data.first], () => data.first!.length > 0);
  add("year", [data.years], () => data.years![0]?.totalYear != null);
  add("genres", [data.genres], () => data.genres!.genres.length > 0);
  add(
    "podcasts",
    [data.podcasts, data.shows],
    () => data.podcasts!.ms >= 3_600_000,
  );
  // The summary waits for the figures it repeats.
  add(
    "summary",
    [data.songs, data.topSongs, data.time, data.artists, data.hours].map((d) =>
      d === null ? [] : d,
    ),
  );
  return slides;
}

export const SLIDE_ORDER: readonly SlideId[] = [
  "opening",
  "hours",
  "day",
  "streak",
  "hour",
  "artist",
  "artists",
  "song",
  "songs",
  "album",
  "session",
  "first",
  "year",
  "genres",
  "podcasts",
  "summary",
];

/**
 * Where a slide is now. One that was waited for and then left out gives way
 * to the next; slides before it dropping out does not move the view.
 */
export function slideIndex(slides: Slide[], id: SlideId): number {
  const rank = SLIDE_ORDER.indexOf(id);
  const at = slides.findIndex((s) => SLIDE_ORDER.indexOf(s.id) >= rank);
  return at < 0 ? slides.length - 1 : at;
}

/**
 * The slide at position n (from 1) of a reload, or null while one up to it
 * may still be left out.
 */
export function resolveSlide(slides: Slide[], n: number): SlideId | null {
  const index = Math.max(0, Math.min(slides.length - 1, n - 1));
  if (slides.slice(0, index + 1).some((s) => !s.ready)) return null;
  return slides[index]?.id ?? null;
}
