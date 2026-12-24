package notify

// Categories of events. Music, playlists and recaps are about an account's own
// listening and are switched per account; the rest is the server's and is
// switched by admins.
const (
	Problems  = "problems"
	Security  = "security"
	System    = "system"
	Music     = "music"
	Playlists = "playlists"
	Recaps    = "recaps"
)

// Categories in the order shown.
var Categories = []string{Problems, Security, Music, Playlists, Recaps, System}

// Event is something that can be notified.
type Event struct {
	Key      string
	Category string
}

// Personal reports whether each account switches the event for itself.
func (e Event) Personal() bool {
	return e.Category == Music || e.Category == Playlists || e.Category == Recaps
}

// Events is every event there is.
var Events = []Event{
	{"reconnect", Problems}, {"token_expiry", Problems}, {"quota", Problems}, {"sync_stale", Problems},
	{"skips_failing", Problems}, {"backup_failed", Problems}, {"cleanup_partial", Problems}, {"import_failed", Problems},
	{"new_account", Security}, {"mcp_connected", Security}, {"api_key", Security}, {"share_enabled", Security},
	{"new_releases", Music}, {"heavy_artist", Music},
	{"songs_removed", Playlists}, {"collaborator_added", Playlists}, {"duplicates", Playlists}, {"often_skipped", Playlists},
	{"weekly", Recaps}, {"monthly", Recaps}, {"yearly", Recaps}, {"on_this_day", Recaps}, {"top_changes", Recaps},
	{"import_finished", System}, {"app_updated", System},
}

func eventOf(key string) (Event, bool) {
	for _, e := range Events {
		if e.Key == key {
			return e, true
		}
	}
	return Event{}, false
}

// defaultOn is the state of an event nobody switched. New releases are on for
// admins only: the destination belongs to the owner of the server.
func defaultOn(e Event, admin bool) bool {
	switch {
	case e.Category == Problems || e.Category == Security:
		return true
	case e.Key == "new_releases":
		return admin
	}
	return false
}
