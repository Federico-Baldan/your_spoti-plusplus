import { api } from "@/api/endpoints";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { getLastPeriod, type Interval } from "@/lib/intervals";

/** Same query for the interval and the same-length period before it. */
function useCompare<T>(
  key: string,
  fetch: (start: Date, end: Date) => Promise<T>,
) {
  const now = useIntervalQuery([key, "all"], (i: Interval) =>
    fetch(i.start, i.end),
  );
  const prev = useIntervalQuery([key, "all", "previous"], (i: Interval) => {
    const p = getLastPeriod(i.start, i.end);
    return fetch(p.start, p.end);
  });
  return { now, prev };
}

/** Time, plays, different songs and artists of the period and the one before. */
export function usePeriodTotals() {
  const time = useCompare("time-per", (s, e) => api.timePer(s, e, "all"));
  const songs = useCompare("songs-per", (s, e) => api.songsPer(s, e, "all"));
  const artists = useCompare("different-artists-per", (s, e) =>
    api.differentArtistsPer(s, e, "all"),
  );
  const all = [time, songs, artists].flatMap((c) => [c.now, c.prev]);
  const interval = time.now.interval;
  return {
    interval,
    previous: getLastPeriod(interval.start, interval.end),
    ms: time.now.data?.[0]?.count ?? 0,
    msBefore: time.prev.data?.[0]?.count ?? 0,
    plays: songs.now.data?.[0]?.count ?? 0,
    // undefined: not known, so there is nothing to compare with.
    playsBefore: songs.prev.data && (songs.prev.data[0]?.count ?? 0),
    songs: songs.now.data?.[0]?.differents ?? 0,
    artists: artists.now.data?.[0]?.differents ?? 0,
    artistsBefore: artists.prev.data && (artists.prev.data[0]?.differents ?? 0),
    loading: all.some((q) => q.isLoading),
    stale: time.now.stale || songs.now.stale,
    /** Figures of the period that are unknown, not zero. */
    failed: {
      time: Boolean(time.now.error && !time.now.data),
      songs: Boolean(songs.now.error && !songs.now.data),
      artists: Boolean(artists.now.error && !artists.now.data),
    },
    error: all.find((q) => q.error)?.error ?? null,
    retry: () => all.forEach((q) => q.refetch()),
  };
}
