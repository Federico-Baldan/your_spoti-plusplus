import { beforeAll, describe, expect, it } from "vitest";
import { setDateLocale, setDateZone } from "./date";
import {
  dailyPlays,
  discWindow,
  longestRun,
  periodName,
  resolveSlide,
  slideIndex,
  storyBucket,
  storyPeriod,
  storySlides,
  totalPlays,
  type StoryData,
  longestSession,
  sessionMs,
  storyDuration,
} from "./story";
import { addDay } from "./calendar";

beforeAll(() => {
  setDateZone("UTC");
  setDateLocale("en-GB");
});

const at = (d: string) => new Date(`${d}T12:00:00Z`);
const id = (d: string) => {
  const [year, month, day] = d.split("-").map(Number);
  return { year: year!, month: month!, day: day! };
};
/** One SongsPerItem per day, from a first day on. */
const run = (from: string, counts: number[]) =>
  counts.flatMap((count, i) =>
    count ? [{ _id: id(addDay(from, i)), count, differents: count }] : [],
  );

const song = (n: number) => Array.from({ length: n }, () => ({}) as never);

/** Everything answered, everything with data. */
const full = (from: string, counts: number[]): StoryData => ({
  songs: run(from, counts),
  topSongs: song(9),
  time: [{ _id: null, count: 3_600_000 }],
  counts: run(from, counts),
  previous: [{ _id: null, count: 1000 }],
  dayTime: [{ _id: null, count: 1000 }],
  hours: [{ _id: 1, count: 3 }] as never,
  artists: song(5),
  albums: song(1),
  sessions: [
    {
      end: "2026-03-01T01:00:00Z",
      distanceToLast: {
        distance: [{ info: { played_at: "2026-03-01T00:00:00Z" } }],
      },
    },
  ] as never,
  first: song(1),
  years: [{ _id: null, count: 5, totalYear: 2019.4 }],
  genres: { genres: song(5) } as never,
  podcasts: { ms: 5 * 3_600_000, musicMs: 1 } as never,
  shows: song(3),
});

const ids = (data: StoryData, start: string, end: string) =>
  storySlides(data, storyPeriod(at(start), at(end))).map((s) => s.id);

describe("buckets", () => {
  it("uses days, then months, then years", () => {
    const b = (a: string, z: string) => storyBucket(at(a), at(z));
    expect(b("2026-01-01", "2026-02-14")).toBe("day");
    expect(b("2026-01-01", "2026-02-15")).toBe("month");
    expect(b("2025-01-01", "2026-12-24")).toBe("month");
    expect(b("2024-12-31", "2026-12-24")).toBe("year");
  });
});

describe("daily series", () => {
  it("counts plays and finds the longest run", () => {
    const days = dailyPlays(run("2026-03-01", [1, 1, 0, 2, 2, 2, 0, 1]));
    expect(totalPlays(run("2026-03-01", [1, 2, 0, 3]))).toBe(6);
    expect(longestRun(days)).toEqual({
      start: "2026-03-04",
      end: "2026-03-06",
      days: 3,
    });
    expect(longestRun(new Map())).toBeNull();
  });

  it("shows at most 365 days, with the longest run in view", () => {
    const short = { start: "2026-03-04", end: "2026-03-06", days: 3 };
    expect(discWindow("2026-01-01", "2026-12-24", short)).toEqual([
      "2026-01-01",
      "2026-12-24",
    ]);
    expect(discWindow("2020-01-01", "2026-12-24", short)).toEqual([
      "2025-12-25",
      "2026-12-24",
    ]);
    const old = { start: "2023-05-01", end: "2023-05-20", days: 20 };
    expect(discWindow("2020-01-01", "2026-12-24", old)).toEqual([
      "2022-05-21",
      "2023-05-20",
    ]);
  });
});

describe("slides", () => {
  const many = Array.from({ length: 60 }, () => 6);

  it("tells the whole story of a long period, in order", () => {
    expect(ids(full("2026-01-01", many), "2026-01-01", "2026-12-24")).toEqual([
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
    ]);
  });

  it("leaves out what a single day cannot show", () => {
    const got = ids(full("2026-12-24", [20]), "2026-12-24", "2026-12-24");
    expect(got).not.toContain("hours");
    expect(got).not.toContain("day");
    expect(got).not.toContain("streak");
    expect(got).toContain("artist");
  });

  it("has no streak in a week, but its biggest day", () => {
    const got = ids(
      full("2026-12-18", [6, 6, 6, 6, 6]),
      "2026-12-18",
      "2026-12-24",
    );
    expect(got).toContain("hours");
    expect(got).toContain("day");
    expect(got).not.toContain("streak");
  });

  it("drops a slide without data", () => {
    const data = full("2026-01-01", many);
    data.genres = { genres: [] } as never;
    data.podcasts = null; // forbidden for this view
    data.shows = null;
    data.sessions = [];
    data.years = [{ _id: null, count: 1, totalYear: null }];
    data.albums = [];
    data.artists = song(2);
    data.topSongs = song(2);
    data.first = [];
    const got = ids(data, "2026-01-01", "2026-12-24");
    for (const gone of [
      "genres",
      "podcasts",
      "session",
      "year",
      "album",
      "artists",
      "songs",
      "first",
    ])
      expect(got).not.toContain(gone);
    expect(got).toContain("artist");
    expect(got).toContain("song");
  });

  it("wants an hour of spoken word and a session of half an hour", () => {
    const data = full("2026-01-01", many);
    data.podcasts = { ms: 3_599_999 } as never;
    data.sessions![0]!.end = "2026-03-01T00:29:00Z";
    const got = ids(data, "2026-01-01", "2026-12-24");
    expect(got).not.toContain("podcasts");
    expect(got).not.toContain("session");
  });

  it("takes the session that lasted longest, not the first one listed", () => {
    // The server ranks by first to last play, without the last song.
    const session = (end: string) => ({
      end,
      distanceToLast: {
        distance: [{ info: { played_at: "2026-03-01T00:00:00Z" } }],
      },
    });
    const list = [
      session("2026-03-01T01:51:00Z"),
      session("2026-03-01T01:52:00Z"),
      session("2026-03-01T01:40:00Z"),
    ] as never;
    expect(longestSession(list)?.end).toBe("2026-03-01T01:52:00Z");
    expect(sessionMs(list)).toBe(112 * 60_000);
    expect(longestSession([])).toBeUndefined();
    expect(sessionMs([])).toBe(0);
  });

  it("marks a slide whose data is still coming, and decides it later", () => {
    const slides = storySlides(
      { songs: run("2026-01-01", many), topSongs: song(9) },
      storyPeriod(at("2026-01-01"), at("2026-12-24")),
    );
    expect(slides[0]).toEqual({ id: "opening", ready: true });
    expect(slides.find((s) => s.id === "artist")?.ready).toBe(false);
    expect(slides.at(-1)).toEqual({ id: "summary", ready: false });
  });

  it("opens ?slide=n only once everything before it is decided", () => {
    const slides = [
      { id: "opening", ready: true },
      { id: "hours", ready: false },
      { id: "artist", ready: true },
    ] as const;
    expect(resolveSlide([...slides], 1)).toBe("opening");
    expect(resolveSlide([...slides], 3)).toBeNull();
    expect(resolveSlide([{ id: "opening", ready: true }], 9)).toBe("opening");
  });
});

describe("slideIndex", () => {
  const list = [
    { id: "opening", ready: true },
    { id: "day", ready: true },
    { id: "hour", ready: true },
  ] as const;

  it("follows the slide, or the next one when it was left out", () => {
    expect(slideIndex([...list], "day")).toBe(1);
    expect(slideIndex([...list], "streak")).toBe(2);
    expect(slideIndex([...list], "summary")).toBe(2);
  });
});

describe("period names", () => {
  const interval = (a: string, z: string) => ({
    start: at(a),
    end: at(z),
    timesplit: "day" as const,
  });

  it("counts listening time in hours, never in days", () => {
    const h = 3_600_000;
    expect(storyDuration(77 * h + 5 * 60_000)).toBe("77 Std.");
    expect(storyDuration(9 * h + 58 * 60_000)).toBe("9 Std. 58 Min.");
    // From ten hours the minutes would squeeze the names out of a phone list.
    expect(storyDuration(23 * h + 14 * 60_000)).toBe("23 Std.");
  });

  it("names a range of one day once", () => {
    const day = interval("2026-12-23", "2026-12-23");
    const name = periodName(
      { type: "custom", start: day.start, end: day.end },
      day,
    );
    expect(name.match(/23/g)).toHaveLength(1);
  });

  it("says the year only for a calendar year", () => {
    expect(
      periodName(
        { type: "preset", name: "year" },
        interval("2026-01-01", "2026-12-24"),
      ),
    ).toBe("2026");
    expect(
      periodName(
        { type: "preset", name: "month" },
        interval("2026-12-01", "2026-12-24"),
      ),
    ).toBe("December 2026");
    expect(
      periodName(
        { type: "custom", start: at("2025-03-01"), end: at("2026-03-01") },
        interval("2025-03-01", "2026-03-01"),
      ),
    ).not.toBe("2025");
  });
});
