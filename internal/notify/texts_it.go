package notify

// Italian messages, the same keys as the English ones.
var italian = map[string]string{
	"reconnect.title":    "Collegamento con Spotify perso",
	"reconnect.body":     "{account} deve accedere di nuovo con Spotify. Fino ad allora non viene sincronizzato nulla.",
	"reconnect.ok.title": "Spotify di nuovo collegato",
	"reconnect.ok.body":  "{account} è di nuovo collegato a Spotify.",

	"token_expiry" + ".title": "L'accesso a Spotify scade presto",
	"token_expiry" + ".body":  "L'accesso a Spotify di {account} termina il {date}. Accedi di nuovo prima di allora.",

	"quota.title":    "Spotify non accetta richieste",
	"quota.body":     "La quota di richieste dell'app Spotify è esaurita fino a {until}. Fino ad allora la sincronizzazione è in pausa.",
	"quota.ok.title": "Quota di Spotify di nuovo disponibile",
	"quota.ok.body":  "Spotify accetta di nuovo le richieste.",

	"sync_stale.title":    "Gli ascolti non vengono sincronizzati",
	"sync_stale.body":     "{account} non ha una sincronizzazione riuscita da 6 ore. Controlla il log del server.",
	"sync_stale.ok.title": "La sincronizzazione funziona di nuovo",
	"sync_stale.ok.body":  "La sincronizzazione di {account} funziona di nuovo.",

	"skips_failing.title":    "Lo skip tracker non funziona",
	"skips_failing.body":     "Lo skip tracker non riesce a leggere il player di {account} da 30 minuti. Controlla il log del server.",
	"skips_failing.ok.title": "Lo skip tracker funziona di nuovo",
	"skips_failing.ok.body":  "Lo skip tracker di {account} funziona di nuovo.",

	"backup_failed.title":    "Backup delle playlist non riuscito",
	"backup_failed.body":     "L'ultimo backup delle playlist di {account} non è riuscito. Controlla il log del server.",
	"backup_failed.ok.title": "Il backup delle playlist funziona di nuovo",
	"backup_failed.ok.body":  "Il backup delle playlist di {account} funziona di nuovo.",

	"cleanup_partial.title": "Pulizia non completata",
	"cleanup_partial.body":  "Una pulizia di {account} si è interrotta a metà. Si può annullare nella pagina Pulizia.",

	"import_failed.title": "Importazione non riuscita",
	"import_failed.body":  "Un'importazione di {account} non è riuscita. Si può ritentare nelle impostazioni.",

	"new_account.title":         "Nuovo account",
	"new_account.body":          "{account} ha effettuato l'accesso per la prima volta.",
	"mcp_connected.title":       "Nuova app collegata",
	"mcp_connected.body":        "L'app {app} è stata collegata all'account {account}.",
	"api_key" + ".title":        "Nuova chiave API",
	"api_key" + ".body":         "{account} ha creato la chiave API {name}.",
	"share_enabled.title":       "Link pubblico attivato",
	"share_enabled.body":        "{account} ha attivato un link pubblico alle statistiche.",
	"share_enabled.report.body": "{account} ha attivato un link pubblico a un resoconto di ascolto.",

	"import_finished.title": "Importazione completata",
	"import_finished.body":  "Un'importazione di {account} è terminata.",
	"app_updated.title":     "your_spoti++ è stato aggiornato",
	"app_updated.body":      "Il server ora usa la versione {version}. Le note di rilascio sono nell'app.",

	"new_releases.title_one":   "{n} nuova uscita",
	"new_releases.title_other": "{n} nuove uscite",
	"heavy_artist.title":       "Nuovo artista preferito",
	"heavy_artist.body":        "Questo mese hai iniziato ad ascoltare {artist}: {n} riproduzioni in 30 giorni.",

	"songs_removed.title_one":        "{n} brano non è più in {playlist}",
	"songs_removed.title_other":      "{n} brani non sono più in {playlist}",
	"collaborator_added.title_one":   "{n} brano aggiunto a {playlist} da altri",
	"collaborator_added.title_other": "{n} brani aggiunti a {playlist} da altri",
	"duplicates.title_one":           "{n} duplicato in {playlist}",
	"duplicates.title_other":         "{n} duplicati in {playlist}",
	"often_skipped.title_one":        "{n} brano che salti spesso",
	"often_skipped.title_other":      "{n} brani che salti spesso",
	"often_skipped.line":             "{track} (in {playlist})",
	"private_playlist":               "una playlist privata",

	"weekly.title":      "La tua settimana, {period}",
	"monthly.title":     "Il tuo mese, {period}",
	"yearly.title":      "Il tuo {period} in sintesi",
	"recap.body":        "{plays} riproduzioni, {minutes} minuti",
	"recap.artist":      "Artista più ascoltato: {artist}",
	"recap.track":       "Brano più ascoltato: {track}",
	"on_this_day.title": "In questo giorno",
	"on_this_day.line":  "{year}: {plays} riproduzioni, soprattutto {track}",
	"top_changes.title": "I tuoi artisti top su Spotify sono cambiati",
	"top_changes.new":   "Nuovi nella top 10: {names}",
	"top_changes.up":    "In salita: {names}",
	"top_changes.down":  "In discesa: {names}",

	"more":        "e altri {n}",
	"group.title": "{n} notifiche",
	"test.title":  "Notifica di prova",
	"test.body":   "Le notifiche di your_spoti++ arrivano.",
}
