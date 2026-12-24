import { useState } from "react";
import { useQueries, type UseQueryResult } from "@tanstack/react-query";
import type { SongsPerItem } from "@/api/types";
import { api } from "@/api/endpoints";
import { useApp } from "@/context/app-context";
import { intervalKey, getLastPeriod, type Interval } from "@/lib/intervals";
import { totalPlays, type StoryData, type StoryPeriod } from "@/lib/story";
import { createLimiter, retryOnBusy } from "@/lib/story-load";

type Name = keyof StoryData;
interface Request {
  name: Name;
  key: unknown[];
  fn: () => Promise<unknown>;
  enabled?: boolean;
}

/** Two requests at a time for all story views together. */
const limit = createLimiter(2);

/**
 * The statistics of a story, asked for in the order of the slides. Each answer
 * is undefined while it loads and null when it cannot be had.
 */
export function useStoryData(interval: Interval, period: StoryPeriod) {
  const { user } = useApp();
  const metric = user?.settings.metricUsed;
  const { start, end } = interval;
  const { bucket } = period;
  const byDay = bucket === "day";

  // The first song needs the number of plays, known from the first answer.
  const [plays, setPlays] = useState<number | null>(null);

  const before = getLastPeriod(start, end);
  const requests: Request[] = [
    {
      name: "songs",
      key: ["songs-per", "day"],
      fn: () => api.songsPer(start, end, "day"),
    },
    {
      name: "topSongs",
      key: ["top-songs", 9],
      fn: () => api.topSongs(start, end, 9, 0),
    },
    {
      name: "time",
      key: ["time-per", bucket],
      fn: () => api.timePer(start, end, bucket),
    },
    ...(byDay
      ? []
      : [
          {
            name: "counts" as const,
            key: ["songs-per", bucket],
            fn: () => api.songsPer(start, end, bucket),
          },
        ]),
    {
      name: "previous",
      key: ["time-per-before"],
      fn: () => api.timePer(before.start, before.end, "all"),
    },
    ...(byDay
      ? []
      : [
          {
            name: "dayTime" as const,
            key: ["time-per", "day"],
            fn: () => api.timePer(start, end, "day"),
          },
        ]),
    {
      name: "hours",
      key: ["hours"],
      fn: () => api.timePerHourOfDay(start, end),
    },
    {
      name: "artists",
      key: ["artists"],
      fn: () => api.topArtists(start, end, 5, 0),
    },
    {
      name: "albums",
      key: ["albums"],
      fn: () => api.topAlbums(start, end, 1, 0),
    },
    {
      name: "sessions",
      key: ["sessions"],
      fn: () => api.sessions(start, end),
    },
    {
      name: "first",
      key: ["first", plays],
      // newest first, so the first play is the last one
      fn: () => api.history(start, end, 1, (plays ?? 1) - 1),
      enabled: plays !== null && plays > 0,
    },
    {
      name: "years",
      key: ["years"],
      fn: () => api.albumDateRatio(start, end, "all"),
    },
    {
      name: "genres",
      key: ["genres"],
      fn: () => api.topGenres(start, end, 5, 0),
    },
    {
      name: "podcasts",
      key: ["podcasts"],
      fn: () => api.podcastSummary(start, end, ""),
    },
    {
      name: "shows",
      key: ["shows"],
      fn: () => api.podcastShows(start, end, "", 3, 0),
    },
  ];

  const results = useQueries({
    queries: requests.map((r) => ({
      queryKey: ["story", ...r.key, intervalKey(interval), metric],
      queryFn: ({ signal }: { signal: AbortSignal }) =>
        limit(() => retryOnBusy(r.fn), signal),
      enabled: r.enabled ?? true,
      // retryOnBusy is the only second try.
      retry: false,
      staleTime: 5 * 60_000,
    })),
  }) as UseQueryResult<unknown>[];

  const data: Record<string, unknown> = {};
  requests.forEach((r, i) => {
    const q = results[i]!;
    data[r.name] = q.data !== undefined ? q.data : q.isError ? null : undefined;
  });
  const story = data as StoryData;
  // Over short periods the buckets are days: the same answers.
  if (byDay) {
    story.counts = story.songs;
    story.dayTime = story.time;
  }

  const known = story.songs ? totalPlays(story.songs as SongsPerItem[]) : null;
  if (known !== plays) setPlays(known);

  return {
    data: story,
    /** Plays of the period, null until known. */
    plays: known,
    failed: story.songs === null,
    retry: () => {
      for (const q of results) if (q.isError) void q.refetch();
    },
  };
}
