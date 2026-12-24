// What each slide says and shows. The data is there: lib/story decides which
// slides exist.
import type { ReactNode } from "react";
import { Link } from "react-router";
import { useTranslation } from "react-i18next";
import type { TopAlbum, TopArtist, TopSong } from "@/api/types";
import { Button } from "@/components/ui/button";
import { dayToLocalDate } from "@/lib/calendar";
import { DateFormatter } from "@/lib/date";
import { formatNumber, formatRatio } from "@/lib/format";
import {
  dailyPlays,
  discWindow,
  longestRun,
  totalPlays,
  type SlideId,
  longestSession,
  storyDuration,
} from "@/lib/story";
import {
  buildFromDateId,
  fillBuckets,
  formatBucketLong,
  getPercentMore,
  type SeriesPoint,
} from "@/lib/stats";
import { axisLabel, axisTicks } from "@/lib/time-axis";
import {
  SessionLine,
  StoryColumns,
  StoryDial,
  StreakDisc,
  YearRuler,
} from "./charts";
import type { SlideProps } from "./context";
import { Art, Layout, Mosaic, Ranking, Sentence, type ArtItem } from "./parts";

const HOUR_MS = 3_600_000;

/** "24 April", with the year where the period spans more than one. */
function proseDate(day: string, p: SlideProps) {
  const date = dayToLocalDate(day);
  return p.period.first.slice(0, 4) === p.period.last.slice(0, 4)
    ? DateFormatter.dayMonthLong(date)
    : DateFormatter.dayMonthYearLong(date);
}

const sum = (rows: { count: number }[]) => totalPlays(rows as never);

const songArt = (s: TopSong): ArtItem => ({
  item: "track",
  id: s.track.id,
  name: s.track.name,
  images: s.album.images,
});
const artistArt = (a: TopArtist): ArtItem => ({
  item: "artist",
  id: a.artist.id,
  name: a.artist.name,
  images: a.artist.images,
});
const albumArt = (a: TopAlbum): ArtItem => ({
  item: "album",
  id: a.album.id,
  name: a.album.name,
  images: a.album.images,
});

/** Plays or listening time of a top item, as the statistics settings say. */
function useAmount(byTime: boolean) {
  const { t } = useTranslation("story");
  return {
    of: (x: { count: number; duration_ms: number }) =>
      byTime ? x.duration_ms : x.count,
    text: (n: number) =>
      byTime
        ? storyDuration(n)
        : t("count.plays", { count: n, n: formatNumber(n) }),
    short: (n: number) => (byTime ? storyDuration(n) : formatNumber(n)),
    share: (x: {
      count: number;
      duration_ms: number;
      total_count: number;
      total_duration_ms: number;
    }) =>
      formatRatio(
        byTime
          ? x.duration_ms / Math.max(1, x.total_duration_ms)
          : x.count / Math.max(1, x.total_count),
        0,
      ),
  };
}

export function Opening({
  onStart,
  ...p
}: SlideProps & { onStart: () => void }) {
  const { t } = useTranslation("story");
  return (
    <Layout
      as="h1"
      brand
      title={t("opening.title", { period: p.periodName })}
      actions={
        <Button className="story-primary" onClick={onStart}>
          {t("start")}
        </Button>
      }
      visual={<Mosaic items={(p.data.topSongs ?? []).map(songArt)} />}
    >
      {p.from === p.period.last
        ? t("opening.textDay", { date: proseDate(p.from, p) })
        : t("opening.text", {
            from: proseDate(p.from, p),
            to: proseDate(p.period.last, p),
          })}
    </Layout>
  );
}

function Hours(p: SlideProps) {
  const { t } = useTranslation("story");
  const { period, data } = p;
  const ms = sum(data.time!);
  const buckets = fillBuckets(
    data.time!.flatMap((r) =>
      r._id ? [{ _id: r._id, values: { y: r.count } }] : [],
    ),
    period.start,
    period.end,
    { y: 0 },
  ) as (SeriesPoint & { y: number })[];
  const hot = buckets.reduce(
    (best, b, i) => (b.y > buckets[best]!.y ? i : best),
    0,
  );
  const inHours = ms >= 2 * HOUR_MS;
  const figure = Math.floor(ms / (inHours ? HOUR_MS : 60_000));
  const before = sum(data.previous ?? []);
  const change = before > 0 ? Math.round(getPercentMore(before, ms)) : null;
  const plays = sum(data.counts!);
  const shown = new Set(axisTicks(buckets));
  const ticks = new Map(
    buckets.flatMap((b, i) =>
      shown.has(b.x) ? [[i, axisLabel(b, buckets)] as const] : [],
    ),
  );
  const fullest = buckets[hot];
  return (
    <Layout
      figure={formatNumber(figure)}
      title={t(inHours ? "hours.hours" : "hours.minutes", { count: figure })}
      visual={
        fullest && (
          <StoryColumns
            values={buckets.map((b) => b.y)}
            hot={hot}
            ticks={ticks}
            hotText={storyDuration(fullest.y)}
            label={t("hours.label")}
          />
        )
      }
    >
      <b>{t("count.plays", { count: plays, n: formatNumber(plays) })}</b>
      {". "}
      {change !== null &&
        `${t(change > 0 ? "hours.more" : change < 0 ? "hours.less" : "hours.same", { percent: formatRatio(Math.abs(change) / 100, 0) })} `}
      {fullest &&
        buckets.length > 1 &&
        t(`hours.fullest.${period.bucket}`, {
          name: formatBucketLong(fullest.date, fullest.precision),
        })}
    </Layout>
  );
}

function BiggestDay(p: SlideProps) {
  const { t } = useTranslation("story");
  const plays = dailyPlays(p.data.songs!);
  const times = new Map(
    p.data.dayTime!.flatMap((r) =>
      r._id ? [[isoDay(buildFromDateId(r._id)), r.count] as const] : [],
    ),
  );
  const rank = p.byTime ? times : plays;
  const [top] = [...rank].sort((a, b) => b[1] - a[1])[0] ?? [p.period.last];
  const month = top.slice(0, 7);
  const length = new Date(
    Date.UTC(Number(month.slice(0, 4)), Number(month.slice(5)), 0),
  ).getUTCDate();
  const days = Array.from(
    { length },
    (_, i) => `${month}-${String(i + 1).padStart(2, "0")}`,
  );
  const hot = days.indexOf(top);
  const value = (d: string) => (p.byTime ? times : plays).get(d) ?? 0;
  const n = plays.get(top) ?? 0;
  return (
    <Layout
      title={t("day.title", { date: proseDate(top, p) })}
      visual={
        <StoryColumns
          values={days.map(value)}
          hot={hot}
          ticks={new Map([0, 7, 14, 21, 28].map((i) => [i, String(i + 1)]))}
          hotText={
            p.byTime
              ? storyDuration(value(top))
              : t("count.plays", { count: n, n: formatNumber(n) })
          }
          label={t("day.label")}
        />
      }
    >
      <Sentence
        k="day.text"
        values={{
          plays: t("count.plays", { count: n, n: formatNumber(n) }),
          time: storyDuration(times.get(top) ?? 0),
          weekday: DateFormatter.weekdayLong(dayToLocalDate(top)),
        }}
      />
    </Layout>
  );
}

/** Calendar day of a bucket built from its id (local fields). */
function isoDay(d: Date) {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

function Streak(p: SlideProps) {
  const { t } = useTranslation("story");
  const plays = dailyPlays(p.data.songs!);
  const run = longestRun(plays)!;
  const { from, period } = p;
  const elapsed = Math.round(
    (Date.parse(period.last) - Date.parse(from)) / 86_400_000 + 1,
  );
  const [first, last] = discWindow(from, period.last, run);
  const days = [];
  for (let d = Date.parse(first); d <= Date.parse(last); d += 86_400_000) {
    const day = new Date(d).toISOString().slice(0, 10);
    days.push({
      plays: plays.get(day) ?? 0,
      streak: day >= run.start && day <= run.end,
    });
  }
  return (
    <Layout
      figure={formatNumber(run.days)}
      title={t("streak.days", { count: run.days })}
      visual={
        <StreakDisc
          days={days}
          centre={formatNumber(days.filter((d) => d.plays > 0).length)}
          label={t("streak.label")}
        />
      }
    >
      <Sentence
        k="streak.text"
        values={{
          from: proseDate(run.start, p),
          to: proseDate(run.end, p),
          active: formatNumber(plays.size),
          days: formatNumber(elapsed),
        }}
      />
      {(first !== from || last !== period.last) &&
        ` ${t("streak.window", { from: proseDate(first, p), to: proseDate(last, p) })}`}
    </Layout>
  );
}

function BusiestHour(p: SlideProps) {
  const { t } = useTranslation("story");
  const hours = p.data.hours!;
  const total = Math.max(1, sum(hours));
  const shares = Array.from(
    { length: 24 },
    (_, h) => (hours.find((x) => x._id === h)?.count ?? 0) / total,
  );
  const peak = shares.indexOf(Math.max(...shares));
  const at = (h: number) => DateFormatter.hourOfDay(h % 24);
  return (
    <Layout
      title={t("hour.title", { time: at(peak) })}
      visual={<StoryDial shares={shares} label={t("hour.label")} />}
    >
      <Sentence
        k="hour.text"
        values={{
          share: formatRatio(shares[peak]!, 0),
          from: at(peak),
          to: at(peak + 1),
        }}
      />
    </Layout>
  );
}

function Artist(p: SlideProps) {
  const amount = useAmount(p.byTime);
  const top = p.data.artists![0]!;
  return (
    <Layout title={top.artist.name} visual={<Art art={artistArt(top)} />}>
      <Sentence
        k={p.byTime ? "artist.time" : "artist.plays"}
        values={{
          value: amount.text(amount.of(top)),
          share: amount.share(top),
        }}
      />
    </Layout>
  );
}

function Artists(p: SlideProps) {
  const { t } = useTranslation("story");
  const amount = useAmount(p.byTime);
  return (
    <Layout
      title={t("artists.title")}
      visual={
        <Ranking
          items={p.data.artists!.slice(0, 5).map((a) => ({
            id: a.artist.id,
            name: a.artist.name,
            amount: amount.of(a),
            value: amount.short(amount.of(a)),
            art: artistArt(a),
          }))}
        />
      }
    >
      {t(p.byTime ? "artists.time" : "artists.plays", {
        from: proseDate(p.from, p),
        to: proseDate(p.period.last, p),
      })}
    </Layout>
  );
}

function Song(p: SlideProps) {
  const { t } = useTranslation("story");
  const top = p.data.topSongs![0]!;
  return (
    <Layout title={top.track.name} visual={<Art art={songArt(top)} />}>
      {top.artist.name}.{" "}
      <Sentence
        k={p.byTime ? "song.time" : "song.plays"}
        values={{
          value: p.byTime
            ? storyDuration(top.duration_ms)
            : t("song.times", {
                count: top.count,
                n: formatNumber(top.count),
              }),
        }}
      />
    </Layout>
  );
}

function Songs({
  onCreatePlaylist,
  ...p
}: SlideProps & { onCreatePlaylist?: (ids: string[], name: string) => void }) {
  const { t } = useTranslation("story");
  const amount = useAmount(p.byTime);
  const songs = p.data.topSongs!.slice(0, 5);
  const range = {
    from: proseDate(p.from, p),
    to: proseDate(p.period.last, p),
  };
  return (
    <Layout
      title={t("songs.title")}
      actions={
        onCreatePlaylist && (
          <Button
            className="story-primary"
            onClick={() =>
              onCreatePlaylist(
                songs.map((s) => s.track.id),
                t("songs.playlist", { period: p.periodName }),
              )
            }
          >
            {t("songs.create")}
          </Button>
        )
      }
      visual={
        <Ranking
          items={songs.map((s) => ({
            id: s.track.id,
            name: s.track.name,
            sub: s.artist.name,
            amount: amount.of(s),
            value: amount.short(amount.of(s)),
            art: songArt(s),
          }))}
        />
      }
    >
      {onCreatePlaylist
        ? t("songs.save")
        : t(p.byTime ? "songs.time" : "songs.plays", range)}
    </Layout>
  );
}

function Album(p: SlideProps) {
  const amount = useAmount(p.byTime);
  const top = p.data.albums![0]!;
  return (
    <Layout title={top.album.name} visual={<Art art={albumArt(top)} />}>
      {top.artist.name}.{" "}
      <Sentence
        k={p.byTime ? "album.time" : "album.plays"}
        values={{ value: amount.text(amount.of(top)) }}
      />
    </Layout>
  );
}

function Session(p: SlideProps) {
  const { t } = useTranslation("story");
  const s = longestSession(p.data.sessions!)!;
  const start = Date.parse(s.distanceToLast.distance[0]!.info.played_at);
  const end = Date.parse(s.end);
  const minutes = Math.floor((end - start) / 60_000);
  const long = minutes >= 60;
  const clock = (ms: number) => DateFormatter.hour(new Date(ms));
  return (
    <Layout
      figure={
        long
          ? `${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, "0")}`
          : minutes
      }
      title={t(long ? "session.hours" : "session.minutes")}
      visual={
        <SessionLine
          start={start}
          end={end}
          format={clock}
          label={t("session.label", { from: clock(start), to: clock(end) })}
        />
      }
    >
      <Sentence
        k="session.text"
        values={{
          date: DateFormatter.dayMonthYearLong(new Date(start)),
          songs: t("count.songs", {
            count: s.playCount,
            n: formatNumber(s.playCount),
          }),
        }}
      />
    </Layout>
  );
}

function First(p: SlideProps) {
  const { t } = useTranslation("story");
  const item = p.data.first![0]!;
  const track = item.track;
  const at = new Date(item.played_at);
  return (
    <Layout
      title={t("first.title", { song: track.name })}
      visual={
        <Art
          art={{
            item: "track",
            id: track.id,
            name: track.name,
            images: track.full_album?.images,
          }}
        />
      }
    >
      {t("first.text", {
        artist: track.full_artists?.[0]?.name ?? "",
        date: DateFormatter.dayMonthYearLong(at),
        time: DateFormatter.hour(at),
      })}
    </Layout>
  );
}

function ReleaseYear(p: SlideProps) {
  const { t } = useTranslation("story");
  const year = Math.floor(p.data.years![0]!.totalYear!);
  const to = Number(p.period.last.slice(0, 4));
  const from = Math.min(1960, Math.floor(year / 20) * 20);
  return (
    <Layout
      title={t("year.title", { year })}
      visual={
        <YearRuler
          year={year}
          from={from}
          to={to}
          label={t("year.label", { year, from, to })}
        />
      }
    >
      {t("year.text")}
    </Layout>
  );
}

function Genres(p: SlideProps) {
  const { t } = useTranslation("story");
  const { genres, musicbrainz } = p.data.genres!;
  return (
    <Layout
      title={t("genres.title", { genre: genres[0]!.genre })}
      visual={
        <Ranking
          items={genres.slice(0, 5).map((g) => {
            const n = p.byTime ? g.duration_ms : g.count;
            return {
              id: g.genre,
              name: g.genre,
              amount: n,
              value: p.byTime ? storyDuration(n) : formatNumber(n),
            };
          })}
        />
      }
    >
      {t(p.byTime ? "genres.time" : "genres.text")}
      {musicbrainz && ` ${t("genres.musicbrainz")}`}
    </Layout>
  );
}

function Podcasts(p: SlideProps) {
  const { t } = useTranslation("story");
  const { ms, musicMs } = p.data.podcasts!;
  const hours = Math.floor(ms / HOUR_MS);
  const music = storyDuration(musicMs);
  const share = formatRatio(ms / Math.max(1, ms + musicMs), 0);
  return (
    <Layout
      figure={formatNumber(hours)}
      title={t("podcasts.hours", { count: hours })}
      visual={
        <div className="w-full">
          <div
            className="story-split"
            role="img"
            aria-label={t("podcasts.label", {
              music,
              spoken: storyDuration(ms),
            })}
          >
            <i style={{ flexGrow: Math.max(1, musicMs) }} />
            <i style={{ flexGrow: ms }} />
          </div>
          <p className="story-split-key" aria-hidden>
            <span>{t("podcasts.music")}</span>
            <span>{t("podcasts.spoken")}</span>
          </p>
          <Ranking
            items={(p.data.shows ?? []).slice(0, 3).map((s) => ({
              id: s.name,
              name: s.name,
              amount: s.ms,
              value: storyDuration(s.ms),
            }))}
          />
        </div>
      }
    >
      <Sentence k="podcasts.text" values={{ music, share }} />
    </Layout>
  );
}

function Summary({
  slides,
  onAgain,
  allStats,
  ...p
}: SlideProps & {
  slides: readonly { id: SlideId }[];
  onAgain: () => void;
  allStats: () => void;
}) {
  const { t } = useTranslation("story");
  const { data } = p;
  const has = (id: SlideId) => slides.some((s) => s.id === id);
  const plays = dailyPlays(data.songs ?? []);
  const run = longestRun(plays);
  const biggest = [...plays].sort((a, b) => b[1] - a[1])[0];
  const hour = [...(data.hours ?? [])].sort((a, b) => b.count - a.count)[0];
  const rows: [string, ReactNode][] = [];
  const row = (key: string, value: ReactNode) =>
    value && rows.push([t(`summary.${key}`), value]);
  // What could not be loaded is left out: it is not 0.
  row("time", data.time && storyDuration(sum(data.time)));
  row("plays", data.songs && formatNumber(sum(data.songs)));
  row("artist", data.artists?.[0]?.artist.name);
  row("song", data.topSongs?.[0]?.track.name);
  row("album", has("album") && data.albums?.[0]?.album.name);
  row(
    "streak",
    has("streak") &&
      run &&
      t("summary.streakDays", { count: run.days, n: formatNumber(run.days) }),
  );
  row("day", has("day") && biggest && proseDate(biggest[0], p));
  row("hour", hour && DateFormatter.hourOfDay(hour._id));
  return (
    <Layout
      brand
      title={t("summary.title", { period: p.periodName })}
      actions={
        <>
          <Button className="story-primary" onClick={onAgain}>
            {t("summary.again")}
          </Button>
          <Button variant="outline" asChild>
            <Link to="/all" onClick={allStats}>
              {t("summary.all")}
            </Link>
          </Button>
        </>
      }
      visual={
        <dl className="story-summary">
          {rows.map(([k, v]) => (
            <div key={k}>
              <dt>{k}</dt>
              <dd>{v}</dd>
            </div>
          ))}
        </dl>
      }
    >
      {t("summary.text", {
        from: proseDate(p.from, p),
        to: proseDate(p.period.last, p),
      })}
    </Layout>
  );
}

export function Slide({
  id,
  onStart,
  onCreatePlaylist,
  slides,
  onAgain,
  allStats,
  ...p
}: SlideProps & {
  id: SlideId;
  onStart: () => void;
  onCreatePlaylist?: (ids: string[], name: string) => void;
  slides: readonly { id: SlideId }[];
  onAgain: () => void;
  allStats: () => void;
}) {
  switch (id) {
    case "opening":
      return <Opening {...p} onStart={onStart} />;
    case "hours":
      return <Hours {...p} />;
    case "day":
      return <BiggestDay {...p} />;
    case "streak":
      return <Streak {...p} />;
    case "hour":
      return <BusiestHour {...p} />;
    case "artist":
      return <Artist {...p} />;
    case "artists":
      return <Artists {...p} />;
    case "song":
      return <Song {...p} />;
    case "songs":
      return <Songs {...p} onCreatePlaylist={onCreatePlaylist} />;
    case "album":
      return <Album {...p} />;
    case "session":
      return <Session {...p} />;
    case "first":
      return <First {...p} />;
    case "year":
      return <ReleaseYear {...p} />;
    case "genres":
      return <Genres {...p} />;
    case "podcasts":
      return <Podcasts {...p} />;
    case "summary":
      return (
        <Summary {...p} slides={slides} onAgain={onAgain} allStats={allStats} />
      );
  }
}
