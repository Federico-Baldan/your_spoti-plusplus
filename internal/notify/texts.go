package notify

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Languages of the messages; the first is the fallback.
var Languages = []string{"en", "de", "it"}

var texts = map[string]map[string]string{
	"it": italian,
	"en": {
		"reconnect.title":    "Spotify connection lost",
		"reconnect.body":     "{account} has to log in again with Spotify. Nothing is synced until then.",
		"reconnect.ok.title": "Spotify connected again",
		"reconnect.ok.body":  "{account} is connected to Spotify again.",

		"token_expiry.title": "Spotify login expires soon",
		"token_expiry.body":  "The Spotify login of {account} ends on {date}. Log in again before then.",

		"quota.title":    "Spotify accepts no requests",
		"quota.body":     "The request quota of the Spotify app is used up until {until}. Syncing pauses until then.",
		"quota.ok.title": "Spotify quota free again",
		"quota.ok.body":  "Spotify requests are accepted again.",

		"sync_stale.title":    "Listening is not being synced",
		"sync_stale.body":     "{account} has had no successful sync for 6 hours. See the server log.",
		"sync_stale.ok.title": "Sync works again",
		"sync_stale.ok.body":  "The sync works again for {account}.",

		"skips_failing.title":    "The skip tracker is failing",
		"skips_failing.body":     "The skip tracker has not been able to read the player of {account} for 30 minutes. See the server log.",
		"skips_failing.ok.title": "Skip tracker works again",
		"skips_failing.ok.body":  "The skip tracker of {account} is no longer failing.",

		"backup_failed.title":    "Playlist backup failed",
		"backup_failed.body":     "The last playlist backup of {account} failed. See the server log.",
		"backup_failed.ok.title": "Playlist backup works again",
		"backup_failed.ok.body":  "The playlist backup works again for {account}.",

		"cleanup_partial.title": "Cleanup did not finish",
		"cleanup_partial.body":  "A cleanup of {account} stopped part way. It can be undone on the Cleanup page.",

		"import_failed.title": "Import failed",
		"import_failed.body":  "An import of {account} failed. It can be retried in the settings.",

		"new_account.title":         "New account",
		"new_account.body":          "{account} logged in for the first time.",
		"mcp_connected.title":       "New app connected",
		"mcp_connected.body":        "The app {app} was connected to the account {account}.",
		"api_key.title":             "New API key",
		"api_key.body":              "{account} created the API key {name}.",
		"share_enabled.title":       "Public link turned on",
		"share_enabled.body":        "{account} turned on a public share link for the statistics.",
		"share_enabled.report.body": "{account} turned on a public share link for a listening report.",

		"import_finished.title": "Import finished",
		"import_finished.body":  "An import of {account} is complete.",
		"app_updated.title":     "your_spoti++ was updated",
		"app_updated.body":      "The server now runs version {version}. The release notes are in the app.",

		"new_releases.title_one":   "{n} new release",
		"new_releases.title_other": "{n} new releases",
		"heavy_artist.title":       "New favourite artist",
		"heavy_artist.body":        "You started listening to {artist} this month: {n} plays in 30 days.",

		"songs_removed.title_one":        "{n} song is gone from {playlist}",
		"songs_removed.title_other":      "{n} songs are gone from {playlist}",
		"collaborator_added.title_one":   "{n} song added to {playlist} by others",
		"collaborator_added.title_other": "{n} songs added to {playlist} by others",
		"duplicates.title_one":           "{n} duplicate in {playlist}",
		"duplicates.title_other":         "{n} duplicates in {playlist}",
		"often_skipped.title_one":        "{n} song you often skip",
		"often_skipped.title_other":      "{n} songs you often skip",
		"often_skipped.line":             "{track} (in {playlist})",
		"private_playlist":               "a private playlist",

		"weekly.title":      "Your week, {period}",
		"monthly.title":     "Your month, {period}",
		"yearly.title":      "Your year {period} in review",
		"recap.body":        "{plays} plays, {minutes} minutes",
		"recap.artist":      "Top artist: {artist}",
		"recap.track":       "Top track: {track}",
		"on_this_day.title": "On this day",
		"on_this_day.line":  "{year}: {plays} plays, mostly {track}",
		"top_changes.title": "Your Spotify top artists changed",
		"top_changes.new":   "New in the top 10: {names}",
		"top_changes.up":    "Climbing: {names}",
		"top_changes.down":  "Falling: {names}",

		"more":        "and {n} more",
		"group.title": "{n} notifications",
		"test.title":  "Test notification",
		"test.body":   "Notifications of your_spoti++ arrive.",
	},
	"de": {
		"reconnect.title":    "Spotify-Verbindung verloren",
		"reconnect.body":     "{account} muss sich neu bei Spotify anmelden. Bis dahin wird nichts synchronisiert.",
		"reconnect.ok.title": "Spotify wieder verbunden",
		"reconnect.ok.body":  "{account} ist wieder mit Spotify verbunden.",

		"token_expiry.title": "Spotify-Anmeldung läuft bald ab",
		"token_expiry.body":  "Die Spotify-Anmeldung von {account} endet am {date}. Bitte vorher neu anmelden.",

		"quota.title":    "Spotify nimmt keine Anfragen an",
		"quota.body":     "Das Anfragekontingent der Spotify-App ist bis {until} aufgebraucht. Bis dahin pausiert die Synchronisation.",
		"quota.ok.title": "Spotify-Kontingent wieder frei",
		"quota.ok.body":  "Spotify nimmt wieder Anfragen an.",

		"sync_stale.title":    "Wiedergaben werden nicht synchronisiert",
		"sync_stale.body":     "{account} wurde seit 6 Stunden nicht erfolgreich synchronisiert. Siehe Server-Log.",
		"sync_stale.ok.title": "Synchronisation läuft wieder",
		"sync_stale.ok.body":  "Die Synchronisation von {account} läuft wieder.",

		"skips_failing.title":    "Der Skip-Tracker schlägt fehl",
		"skips_failing.body":     "Der Skip-Tracker kann den Player von {account} seit 30 Minuten nicht lesen. Siehe Server-Log.",
		"skips_failing.ok.title": "Skip-Tracker läuft wieder",
		"skips_failing.ok.body":  "Der Skip-Tracker von {account} schlägt nicht mehr fehl.",

		"backup_failed.title":    "Playlist-Backup fehlgeschlagen",
		"backup_failed.body":     "Das letzte Playlist-Backup von {account} ist fehlgeschlagen. Siehe Server-Log.",
		"backup_failed.ok.title": "Playlist-Backup läuft wieder",
		"backup_failed.ok.body":  "Das Playlist-Backup von {account} läuft wieder.",

		"cleanup_partial.title": "Aufräumen unvollständig",
		"cleanup_partial.body":  "Eine Aufräumaktion von {account} ist mittendrin abgebrochen. Sie lässt sich auf der Aufräumen-Seite rückgängig machen.",

		"import_failed.title": "Import fehlgeschlagen",
		"import_failed.body":  "Ein Import von {account} ist fehlgeschlagen. Er lässt sich in den Einstellungen wiederholen.",

		"new_account.title":         "Neues Konto",
		"new_account.body":          "{account} hat sich zum ersten Mal angemeldet.",
		"mcp_connected.title":       "Neue App verbunden",
		"mcp_connected.body":        "Die App {app} wurde mit dem Konto {account} verbunden.",
		"api_key.title":             "Neuer API-Schlüssel",
		"api_key.body":              "{account} hat den API-Schlüssel {name} erstellt.",
		"share_enabled.title":       "Öffentlicher Link aktiviert",
		"share_enabled.body":        "{account} hat einen öffentlichen Link zu den Statistiken aktiviert.",
		"share_enabled.report.body": "{account} hat einen öffentlichen Link zu einem Hörbericht aktiviert.",

		"import_finished.title": "Import abgeschlossen",
		"import_finished.body":  "Ein Import von {account} ist fertig.",
		"app_updated.title":     "your_spoti++ wurde aktualisiert",
		"app_updated.body":      "Der Server läuft jetzt mit Version {version}. Die Versionshinweise stehen in der App.",

		"new_releases.title_one":   "{n} neue Veröffentlichung",
		"new_releases.title_other": "{n} neue Veröffentlichungen",
		"heavy_artist.title":       "Neuer Lieblingskünstler",
		"heavy_artist.body":        "Diesen Monat neu für dich: {artist}, {n} Wiedergaben in 30 Tagen.",

		"songs_removed.title_one":        "{n} Song fehlt in {playlist}",
		"songs_removed.title_other":      "{n} Songs fehlen in {playlist}",
		"collaborator_added.title_one":   "{n} Song von anderen zu {playlist} hinzugefügt",
		"collaborator_added.title_other": "{n} Songs von anderen zu {playlist} hinzugefügt",
		"duplicates.title_one":           "{n} Duplikat in {playlist}",
		"duplicates.title_other":         "{n} Duplikate in {playlist}",
		"often_skipped.title_one":        "{n} Song, den du oft überspringst",
		"often_skipped.title_other":      "{n} Songs, die du oft überspringst",
		"often_skipped.line":             "{track} (in {playlist})",
		"private_playlist":               "einer privaten Playlist",

		"weekly.title":      "Deine Woche, {period}",
		"monthly.title":     "Dein Monat, {period}",
		"yearly.title":      "Dein Jahr {period} im Rückblick",
		"recap.body":        "{plays} Wiedergaben, {minutes} Minuten",
		"recap.artist":      "Top-Künstler: {artist}",
		"recap.track":       "Top-Song: {track}",
		"on_this_day.title": "An diesem Tag",
		"on_this_day.line":  "{year}: {plays} Wiedergaben, vor allem {track}",
		"top_changes.title": "Deine Spotify-Topkünstler haben sich geändert",
		"top_changes.new":   "Neu in den Top 10: {names}",
		"top_changes.up":    "Aufsteiger: {names}",
		"top_changes.down":  "Absteiger: {names}",

		"more":        "und {n} weitere",
		"group.title": "{n} Benachrichtigungen",
		"test.title":  "Testbenachrichtigung",
		"test.body":   "Benachrichtigungen von your_spoti++ kommen an.",
	},
}

// args are the values of the {placeholders} of a text.
type args map[string]any

// text fills the text of the key in the language. A key with _one/_other is
// chosen by the number n.
func text(lang, key string, a args) string {
	m, ok := texts[lang]
	if !ok {
		m = texts[Languages[0]]
	}
	s, ok := m[key]
	if !ok {
		if n, isInt := a["n"].(int); isInt && n == 1 {
			s = m[key+"_one"]
		} else {
			s = m[key+"_other"]
		}
	}
	var pairs []string
	for k, v := range a {
		var val string
		switch x := v.(type) {
		case string:
			val = x
		case int:
			val = strconv.Itoa(x)
		case int64:
			val = strconv.FormatInt(x, 10)
		}
		pairs = append(pairs, "{"+k+"}", val)
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

var placeholder = regexp.MustCompile(`\{[a-z]+\}`)

func placeholders(s string) string {
	p := placeholder.FindAllString(s, -1)
	sort.Strings(p)
	return strings.Join(slices.Compact(p), "")
}

// MissingTexts lists keys a language lacks, keys whose placeholders differ
// from the English text and events without a title.
func MissingTexts() []string {
	var out []string
	base := texts[Languages[0]]
	for _, lang := range Languages {
		m := texts[lang]
		for key, s := range base {
			switch other, ok := m[key]; {
			case !ok:
				out = append(out, lang+": "+key)
			case placeholders(other) != placeholders(s):
				out = append(out, lang+": "+key+" (placeholders)")
			}
		}
		for key := range m {
			if _, ok := base[key]; !ok {
				out = append(out, lang+": "+key+" (not in English)")
			}
		}
	}
	for _, e := range Events {
		if base[e.Key+".title"] == "" && base[e.Key+".title_other"] == "" {
			out = append(out, e.Key+": no title")
		}
	}
	sort.Strings(out)
	return out
}
