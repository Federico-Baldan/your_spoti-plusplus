import { useTranslation } from "react-i18next";
import { useApp } from "@/context/app-context";

export interface NavItem {
  to: string;
  label: string;
  /** Active also for sub paths. */
  prefix?: string;
}

export interface NavSection {
  key: "listening" | "charts" | "library" | "settings";
  label: string;
  items: NavItem[];
}

export function isActiveItem(item: NavItem, pathname: string): boolean {
  return item.prefix ? pathname.startsWith(item.prefix) : pathname === item.to;
}

/** Every page of the app by section, as this viewer may see it. */
export function useNavSections(): NavSection[] {
  const { t } = useTranslation("layout");
  const { t: ts } = useTranslation("settings");
  const { prefs, guest, user } = useApp();
  const owner = !guest;
  const page = (to: string, key: string, prefix?: string): NavItem => ({
    to,
    label: t(`sidebar.items.${key}`),
    prefix,
  });

  const sections: NavSection[] = [
    {
      key: "listening",
      label: t("nav.listening"),
      items: [
        page("/", "home"),
        page("/all", "allStats"),
        page("/calendar", "calendar"),
        page("/on-this-day", "onThisDay"),
        page("/sessions", "sessions"),
        page("/skips", "skips"),
        page("/podcasts", "podcasts"),
        page("/sources", "sources", "/sources"),
        // Listening reports are private (shared one by one with their own link).
        ...(owner ? [page("/reports", "reports", "/reports")] : []),
      ],
    },
    {
      key: "charts",
      label: t("nav.charts"),
      items: [
        page("/top/songs", "topSongs"),
        page("/top/artists", "topArtists"),
        page("/top/albums", "topAlbums"),
        page("/top/genres", "topGenres"),
        page("/spotify-top", "spotifyTop"),
        // Superlikes are personal and need a session.
        ...(owner ? [page("/superlikes", "superlikes")] : []),
        ...(owner && prefs?.allowAffinity
          ? [page("/collaborative/affinity", "affinity", "/collaborative")]
          : []),
      ],
    },
    {
      key: "library",
      label: t("nav.library"),
      items: [
        // Clean up and backups change Spotify: the owner only.
        ...(owner ? [page("/new-releases", "newReleases")] : []),
        page("/rediscover", "rediscover"),
        ...(owner
          ? [
              page("/cleanup", "cleanup", "/cleanup"),
              page("/backups", "backups", "/backups"),
            ]
          : []),
      ],
    },
    {
      key: "settings",
      label: t("nav.settings"),
      items: owner
        ? (
            [
              "account",
              "statistics",
              "notifications",
              "apiKeys",
              "admin",
              "mcp",
            ] as const
          )
            .filter((k) => user?.admin || (k !== "admin" && k !== "mcp"))
            .map((k) => ({
              to: `/settings/${k}`,
              label: ts(`page.tabs.${k}`),
            }))
        : [],
    },
  ];
  return sections.filter((s) => s.items.length > 0);
}
