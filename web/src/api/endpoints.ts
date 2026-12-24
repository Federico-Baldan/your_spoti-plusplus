// All REST calls of the web UI (paths without the /api prefix, which the client
// adds).
import { http } from "./client";
import type {
  Account,
  ApiKey,
  Album,
  AlbumDateRatioItem,
  AlbumStats,
  Artist,
  ArtistStats,
  BackupDetail,
  BackupsResponse,
  BackupVersionDetail,
  CalendarResponse,
  CleanupAction,
  CleanupApplyResult,
  CleanupArchive,
  CleanupEntry,
  CleanupTracksResponse,
  CollaborativeAlbum,
  CollaborativeArtist,
  CollaborativeMode,
  CollaborativeSong,
  CreatedApiKey,
  DifferentArtistsPerItem,
  FeatRatioItem,
  GenreArtist,
  GenreTimelineRow,
  NotificationDelivery,
  NotificationSettings,
  GlobalPreferences,
  HistoryItem,
  HourOfDayItem,
  HourRepartitionItem,
  ImporterState,
  McpConnection,
  MeResponse,
  NeverListened,
  NewReleasesResponse,
  ReleaseKind,
  OnThisDayResponse,
  Playlist,
  PlaylistContext,
  PlaylistRef,
  RankResponse,
  RediscoverSong,
  SearchResponse,
  Session,
  SkipsResponse,
  SongsPerItem,
  SourceSplit,
  SpotifyTopKind,
  SpotifyTopRange,
  SpotifyTopResponse,
  SourcesResponse,
  SourceDetailResponse,
  SpokenEpisode,
  SpokenKind,
  SpokenShow,
  SpokenSummary,
  SpotifyMe,
  SuperlikeItem,
  TimePerItem,
  Timesplit,
  TopAlbum,
  TopArtist,
  TopGenresResponse,
  TopSong,
  Track,
  TrackContextItem,
  TrackLocal,
  TrackSourcesResponse,
  TrackStats,
  UserSettings,
  VersionResponse,
  ReportDetail,
  ReportEntry,
} from "./types";

/** Page size of all infinite lists. */
export const PAGE_SIZE = 20;

type Per = (start: Date, end: Date, timeSplit: Timesplit) => unknown;

const per =
  <T>(path: string) =>
  (start: Date, end: Date, timeSplit: Timesplit) =>
    http.get<T[]>(path, { start, end, timeSplit });

export const api = {
  // ---------- general / user ----------
  version: () => http.get<VersionResponse>("/version"),
  logout: () => http.post<void>("/logout"),
  me: () => http.get<MeResponse>("/me"),
  spotifyMe: () => http.get<SpotifyMe>("/oauth/spotify/me"),
  globalPreferences: () => http.get<GlobalPreferences>("/global/preferences"),
  setGlobalPreferences: (prefs: Partial<GlobalPreferences>) =>
    http.post<GlobalPreferences>("/global/preferences", prefs),
  rename: (newName: string) => http.put<void>("/rename", { newName }),
  accounts: () => http.get<Account[]>("/accounts"),
  setAdmin: (id: string, status: boolean) =>
    http.put<void>(`/admin/${encodeURIComponent(id)}`, { status }),
  deleteUser: (id: string) =>
    http.delete<void>(`/account/${encodeURIComponent(id)}`),
  setSetting: <K extends keyof UserSettings>(
    name: K,
    value: UserSettings[K] | null,
  ) => http.post<void>("/settings", { [name]: value }),
  generatePublicToken: () => http.post<string>("/generate-public-token"),
  deletePublicToken: () => http.post<void>("/delete-public-token"),

  // ---------- player / playlists ----------
  play: (id: string, type: "track" | "artist" | "album" = "track") =>
    http.post<void>("/spotify/play", type === "track" ? { id } : { id, type }),
  playlists: () => http.get<Playlist[]>("/spotify/playlists"),
  addToPlaylist: (
    playlistId: string | undefined,
    name: string | undefined,
    context: PlaylistContext,
  ) =>
    http.post<void>("/spotify/playlist/create", {
      playlistId,
      name,
      ...context,
    }),

  // ---------- stats ----------
  history: (
    start: Date | undefined,
    end: Date | undefined,
    number: number,
    offset: number,
  ) =>
    http.get<HistoryItem[]>("/spotify/gethistory", {
      number,
      offset,
      start,
      end,
    }),
  songsPer: per<SongsPerItem>("/spotify/songs_per") satisfies Per,
  timePer: per<TimePerItem>("/spotify/time_per") satisfies Per,
  featRatio: per<FeatRatioItem>("/spotify/feat_ratio") satisfies Per,
  albumDateRatio: per<AlbumDateRatioItem>(
    "/spotify/album_date_ratio",
  ) satisfies Per,
  differentArtistsPer: per<DifferentArtistsPerItem>(
    "/spotify/different_artists_per",
  ) satisfies Per,
  newReleases: (
    type: ReleaseKind,
    nb: number,
    offset: number,
    since?: string,
  ) =>
    http.get<NewReleasesResponse>("/new-releases", {
      type: type || undefined,
      nb,
      offset,
      since,
    }),
  markReleasesSeen: () => http.post<void>("/new-releases/seen"),
  refreshReleases: () =>
    http.post<{ refreshAt: string }>("/new-releases/refresh"),

  onThisDay: (date?: string) =>
    http.get<OnThisDayResponse>("/on-this-day", { date }),

  // ---------- notifications ----------
  notifications: () => http.get<NotificationSettings>("/notifications"),
  saveNotificationEvents: (events: Record<string, boolean>) =>
    http.put<void>("/notifications", { events }),
  saveNotificationInstance: (
    change: Partial<NotificationDelivery & { events: Record<string, boolean> }>,
  ) => http.put<void>("/notifications/instance", change),
  testNotification: (category: string) =>
    http.post<{ sent: boolean; code: string }>("/notifications/test", {
      category,
    }),

  // ---------- genres ----------
  topGenres: (start: Date, end: Date, nb: number, offset: number) =>
    http.get<TopGenresResponse>("/genres/top", { start, end, nb, offset }),
  genreTimeline: per<GenreTimelineRow>("/genres/timeline") satisfies Per,
  genreArtists: (genre: string, start: Date, end: Date) =>
    http.get<GenreArtist[]>("/genres/artists", { genre, start, end }),

  // ---------- podcasts and audiobooks ----------
  podcastSummary: (start: Date, end: Date, kind: SpokenKind) =>
    http.get<SpokenSummary>("/podcasts/summary", {
      start,
      end,
      kind: kind || undefined,
    }),
  podcastTimePer: (
    start: Date,
    end: Date,
    timeSplit: Timesplit,
    kind: SpokenKind,
  ) =>
    http.get<TimePerItem[]>("/podcasts/time_per", {
      start,
      end,
      timeSplit,
      kind: kind || undefined,
    }),
  podcastShows: (
    start: Date,
    end: Date,
    kind: SpokenKind,
    nb: number,
    offset: number,
  ) =>
    http.get<SpokenShow[]>("/podcasts/shows", {
      start,
      end,
      kind: kind || undefined,
      nb,
      offset,
    }),
  podcastEpisodes: (
    start: Date,
    end: Date,
    kind: SpokenKind,
    nb: number,
    offset: number,
    show?: string,
  ) =>
    http.get<SpokenEpisode[]>("/podcasts/episodes", {
      start,
      end,
      kind: kind || undefined,
      nb,
      offset,
      show,
    }),
  timePerHourOfDay: (start: Date, end: Date) =>
    http.get<HourOfDayItem[]>("/spotify/time_per_hour_of_day", { start, end }),
  topSongs: (start: Date, end: Date, nb: number, offset: number) =>
    http.get<TopSong[]>("/spotify/top/songs", { start, end, nb, offset }),
  topArtists: (start: Date, end: Date, nb: number, offset: number) =>
    http.get<TopArtist[]>("/spotify/top/artists", { start, end, nb, offset }),
  topAlbums: (start: Date, end: Date, nb: number, offset: number) =>
    http.get<TopAlbum[]>("/spotify/top/albums", { start, end, nb, offset }),
  bestSongsOfHour: (start: Date, end: Date) =>
    http.get<HourRepartitionItem<Track>[]>(
      "/spotify/top/hour-repartition/songs",
      { start, end },
    ),
  bestAlbumsOfHour: (start: Date, end: Date) =>
    http.get<HourRepartitionItem<Album>[]>(
      "/spotify/top/hour-repartition/albums",
      { start, end },
    ),
  bestArtistsOfHour: (start: Date, end: Date) =>
    http.get<HourRepartitionItem<Artist>[]>(
      "/spotify/top/hour-repartition/artists",
      { start, end },
    ),
  sessions: (start: Date, end: Date) =>
    http.get<Session[]>("/spotify/top/sessions", { start, end }),

  // ---------- affinity ----------
  collaborativeSongs: (
    otherIds: string[],
    start: Date,
    end: Date,
    mode: CollaborativeMode,
  ) =>
    http.get<CollaborativeSong[]>("/spotify/collaborative/top/songs", {
      otherIds,
      start,
      end,
      mode,
    }),
  collaborativeAlbums: (
    otherIds: string[],
    start: Date,
    end: Date,
    mode: CollaborativeMode,
  ) =>
    http.get<CollaborativeAlbum[]>("/spotify/collaborative/top/albums", {
      otherIds,
      start,
      end,
      mode,
    }),
  collaborativeArtists: (
    otherIds: string[],
    start: Date,
    end: Date,
    mode: CollaborativeMode,
  ) =>
    http.get<CollaborativeArtist[]>("/spotify/collaborative/top/artists", {
      otherIds,
      start,
      end,
      mode,
    }),

  // ---------- artist / album / track ----------
  artists: (ids: string[]) =>
    http.get<Artist[]>(`/artist/${ids.map(encodeURIComponent).join(",")}`),
  albums: (ids: string[]) =>
    http.get<Album[]>(`/album/${ids.map(encodeURIComponent).join(",")}`),
  tracks: (ids: string[]) =>
    http.get<Track[]>(`/track/${ids.map(encodeURIComponent).join(",")}`),
  artistStats: (id: string) =>
    http.get<ArtistStats | NeverListened>(
      `/artist/${encodeURIComponent(id)}/stats`,
    ),
  albumStats: (id: string) =>
    http.get<AlbumStats | NeverListened>(
      `/album/${encodeURIComponent(id)}/stats`,
    ),
  trackStats: (id: string) =>
    http.get<TrackStats | NeverListened>(
      `/track/${encodeURIComponent(id)}/stats`,
    ),
  artistRank: (id: string) =>
    http.get<RankResponse>(`/artist/${encodeURIComponent(id)}/rank`),
  albumRank: (id: string) =>
    http.get<RankResponse>(`/album/${encodeURIComponent(id)}/rank`),
  trackRank: (id: string) =>
    http.get<RankResponse>(`/track/${encodeURIComponent(id)}/rank`),
  search: (query: string) =>
    http.get<SearchResponse>(`/search/${encodeURIComponent(query)}`),
  blacklistArtist: (id: string) =>
    http.post<void>(`/artist/blacklist/${encodeURIComponent(id)}`),
  unblacklistArtist: (id: string) =>
    http.post<void>(`/artist/unblacklist/${encodeURIComponent(id)}`),

  // ---------- imports ----------
  imports: () => http.get<ImporterState[]>("/imports"),
  importPrivacy: (files: File[]) => {
    const form = new FormData();
    files.forEach((f) => form.append("imports", f));
    return http.post<{ code: string }>("/import/privacy", form);
  },
  importFullPrivacy: (files: File[]) => {
    const form = new FormData();
    files.forEach((f) => form.append("imports", f));
    return http.post<{ code: string }>("/import/full-privacy", form);
  },
  retryImport: (existingStateId: string) =>
    http.post<void>("/import/retry", { existingStateId }),
  cleanImport: (id: string) =>
    http.delete<void>(`/import/clean/${encodeURIComponent(id)}`),

  skips: (start: Date, end: Date, nb: number, offset: number) =>
    http.get<SkipsResponse>("/skips", { start, end, nb, offset }),
  mcpConnections: () => http.get<McpConnection[]>("/mcp/connections"),
  revokeMcpConnection: (id: string) =>
    http.delete<void>(`/mcp/connections/${encodeURIComponent(id)}`),
  apiKeys: () => http.get<ApiKey[]>("/api-keys"),
  createApiKey: (name: string) =>
    http.post<CreatedApiKey>("/api-keys", { name }),
  revokeApiKey: (id: number) => http.delete<void>(`/api-keys/${id}`),

  // ---------- playlist backup ----------
  backups: () => http.get<BackupsResponse>("/backups"),
  runBackup: () => http.post<{ code: string }>("/backups/run"),
  backup: (playlistId: string) =>
    http.get<BackupDetail>(`/backups/${encodeURIComponent(playlistId)}`),
  backupVersion: (playlistId: string, versionId: number) =>
    http.get<BackupVersionDetail>(
      `/backups/${encodeURIComponent(playlistId)}/versions/${versionId}`,
    ),
  restoreNew: (playlistId: string, versionId: number) =>
    http.post<{ playlist: PlaylistRef }>(
      `/backups/${encodeURIComponent(playlistId)}/versions/${versionId}/restore`,
      {
        mode: "new",
      },
    ),
  restoreReadd: (playlistId: string, versionId: number) =>
    http.post<{ added: number }>(
      `/backups/${encodeURIComponent(playlistId)}/versions/${versionId}/restore`,
      {
        mode: "readd",
      },
    ),
  /** Path for apiUrl() (file download, not fetched). */
  backupExportPath: (playlistId: string, versionId: number) =>
    `/backups/${encodeURIComponent(playlistId)}/versions/${versionId}/export`,

  // ---------- cleanup ----------
  cleanupSources: () => http.get<PlaylistRef[]>("/cleanup/sources"),
  cleanupTracks: (sourceId: string) =>
    http.get<CleanupTracksResponse>(
      `/cleanup/${encodeURIComponent(sourceId)}/tracks`,
    ),
  cleanupApply: (
    sourceId: string,
    entries: CleanupEntry[],
    archive: CleanupArchive,
  ) =>
    http.post<CleanupApplyResult>(
      `/cleanup/${encodeURIComponent(sourceId)}/apply`,
      { entries, archive },
    ),
  cleanupDedupe: (sourceId: string, trackIds: string[]) =>
    http.post<{ fixed: number }>(
      `/cleanup/${encodeURIComponent(sourceId)}/dedupe`,
      { trackIds },
    ),
  cleanupActions: () => http.get<CleanupAction[]>("/cleanup/actions"),
  cleanupUndo: (actionId: number) =>
    http.post<{ restored: number }>(`/cleanup/actions/${actionId}/undo`),

  // ---------- rediscover, calendar ----------
  rediscover: (days: number, minPlays: number, nb: number, offset: number) =>
    http.get<RediscoverSong[]>("/rediscover", { days, minPlays, nb, offset }),
  calendar: (year: number) => http.get<CalendarResponse>("/calendar", { year }),

  // ---------- listening sources ----------
  sources: (start: Date, end: Date, split: SourceSplit, nb: number) =>
    http.get<SourcesResponse>("/sources", { start, end, split, nb }),
  sourceDetail: (
    uri: string,
    start: Date,
    end: Date,
    split: SourceSplit,
    nb: number,
  ) =>
    http.get<SourceDetailResponse>("/sources/detail", {
      uri,
      start,
      end,
      split,
      nb,
    }),
  trackSources: (id: string) =>
    http.get<TrackSourcesResponse>(`/track/${encodeURIComponent(id)}/sources`),

  // ---------- Spotify top lists over time ----------
  spotifyTop: (
    kind: SpotifyTopKind,
    range: SpotifyTopRange,
    snapshot?: number,
  ) => http.get<SpotifyTopResponse>("/spotify-top", { kind, range, snapshot }),

  // ---------- listening reports ----------
  reportList: () => http.get<ReportEntry[]>("/reports"),
  report: (id: string) =>
    http.get<ReportDetail>(`/reports/${encodeURIComponent(id)}`),
  setReportShared: (id: string, enabled: boolean) =>
    http.post<ReportEntry>(`/reports/${encodeURIComponent(id)}/share`, {
      enabled,
    }),
  deleteReport: (id: string) =>
    http.delete<void>(`/reports/${encodeURIComponent(id)}`),
  /** New report from a ZIP file, or replaces the files of id. */
  uploadReport: (file: File, id?: string) => {
    const form = new FormData();
    form.append("file", file);
    if (id) form.append("id", id);
    return http.post<ReportEntry>("/reports/upload", form);
  },

  // ---------- superlikes and song contexts (local) ----------
  superlikes: (start: Date, end: Date, limit: number) =>
    http.get<SuperlikeItem[] | null>("/superlikes", { start, end, limit }),
  trackLocal: (id: string) =>
    http.get<TrackLocal>(`/track/${encodeURIComponent(id)}/local`),
  superlike: (id: string) =>
    http.post<void>(`/track/${encodeURIComponent(id)}/superlike`),
  removeSuperlike: (id: string) =>
    http.delete<void>(`/track/${encodeURIComponent(id)}/superlike`),
  addContext: (id: string, name: string) =>
    http.post<TrackContextItem>(`/track/${encodeURIComponent(id)}/context`, {
      name,
    }),
  removeContext: (id: string, name: string) =>
    http.delete<void>(
      `/track/${encodeURIComponent(id)}/context?name=${encodeURIComponent(name)}`,
    ),
  contexts: () => http.get<TrackContextItem[] | null>("/contexts"),
  contextTracks: (name: string) =>
    http.get<SuperlikeItem[] | null>("/contexts/tracks", { name }),
};

export function isNeverListened(value: unknown): value is NeverListened {
  return (
    typeof value === "object" &&
    value !== null &&
    (value as { code?: unknown }).code === "NEVER_LISTENED"
  );
}
