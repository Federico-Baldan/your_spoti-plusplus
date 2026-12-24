/** The events of internal/notify, by category, in the order shown. */
export const NOTIFICATION_EVENTS = {
  music: ["new_releases", "heavy_artist"],
  playlists: [
    "songs_removed",
    "collaborator_added",
    "duplicates",
    "often_skipped",
  ],
  recaps: ["weekly", "monthly", "yearly", "on_this_day", "top_changes"],
  problems: [
    "reconnect",
    "token_expiry",
    "quota",
    "sync_stale",
    "skips_failing",
    "backup_failed",
    "cleanup_partial",
    "import_failed",
  ],
  security: ["new_account", "mcp_connected", "api_key", "share_enabled"],
  system: ["import_finished", "app_updated"],
} as const;

export type NotificationCategory = keyof typeof NOTIFICATION_EVENTS;

/** Switched by each account for itself; the rest by admins. */
export const PERSONAL_CATEGORIES = ["music", "playlists", "recaps"] as const;
export const SERVER_CATEGORIES = ["problems", "security", "system"] as const;

/** Delivery codes the UI explains; others are shown as they are. */
export const DELIVERY_CODES = [
  "blocked",
  "unreachable",
  "timeout",
  "redirect",
  "auth",
  "not_found",
  "no_targets",
  "partial",
  "bad_request",
  "busy",
  "server_error",
  "error",
] as const;
