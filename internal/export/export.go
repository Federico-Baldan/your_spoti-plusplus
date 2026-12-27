// Package export writes everything a user has stored (listening data, not
// credentials) as a ZIP with one CSV or JSON file per dataset.
//
// Every column is listed by name: a new column or table is only exported when
// it is added here.
package export

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FormatVersion is the version of the files, written to manifest.json.
const FormatVersion = 1

// Formats are the file formats of the datasets.
var Formats = []string{"csv", "json"}

// Options select what to export.
type Options struct {
	UserID   string
	Format   string   // csv or json
	Datasets []string // names of Names()
	// Start and End limit the rows by their time: [Start, End). nil = open.
	Start, End *time.Time
	// IPAddresses keeps the addresses (and browser identifiers) of the
	// imported Spotify history.
	IPAddresses bool
	// Timezone of the user, written to the manifest; times are UTC.
	Timezone string
}

type column struct{ name, expr string }

type dataset struct {
	name    string
	columns []column
	// from is everything after the select list. $1 = user id, $2 = start,
	// $3 = end.
	from string
}

// cols turns name/expression pairs into columns; an empty expression means
// the expression is prefix+name.
func cols(prefix string, pairs ...string) []column {
	out := make([]column, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		c := column{name: pairs[i], expr: pairs[i+1]}
		if c.expr == "" {
			c.expr = prefix + c.name
		}
		out = append(out, c)
	}
	return out
}

func between(col string) string {
	return fmt.Sprintf(`($2::timestamptz IS NULL OR %[1]s >= $2) AND ($3::timestamptz IS NULL OR %[1]s < $3)`, col)
}

func artistNames(ids string) string {
	return fmt.Sprintf(`(SELECT string_agg(a.name, ', ' ORDER BY x.ord) FROM unnest(%s) WITH ORDINALITY AS x(id, ord)
		JOIN artists a ON a.id = x.id)`, ids)
}

func datasets(ip bool) []dataset {
	history := cols("h.", "ts", "", "ms_played", "", "format", "", "item_type", "", "track_id", "", "uri", "",
		"track_name", "", "artist_name", "", "album_name", "", "episode_name", "", "show_name", "",
		"platform", "", "conn_country", "", "reason_start", "", "reason_end", "", "shuffle", "", "skipped", "",
		"offline", "", "offline_timestamp", "", "incognito_mode", "")
	if ip {
		history = append(history, column{"ip_addr", "h.ip_addr"}, column{"raw", "h.raw"})
	} else {
		history = append(history, column{"raw", `(SELECT coalesce(jsonb_object_agg(k, v), '{}'::jsonb)
			FROM jsonb_each(h.raw) AS r(k, v) WHERE k !~* '^(ip_|user_agent)')`})
	}
	return []dataset{
		{
			name: "plays",
			// played_at is the end of the play; the duration is the length of
			// the track, not the time listened.
			columns: append(cols("p.", "played_at", "", "track_id", "", "track_name", "t.name",
				"artist_names", artistNames("p.artist_ids"), "artist_ids", "array_to_string(p.artist_ids, ' ')",
				"album_id", "", "album_name", "al.name"),
				cols("p.", "track_duration_ms", "p.duration_ms", "blacklisted", "", "source", "", "context_type", "", "context_uri", "")...),
			from: `FROM plays p LEFT JOIN tracks t ON t.id = p.track_id LEFT JOIN albums al ON al.id = p.album_id
				WHERE p.user_id = $1 AND ` + between("p.played_at") + ` ORDER BY p.played_at, p.id`,
		},
		{
			name:    "streaming_history",
			columns: history,
			from:    `FROM streaming_history h WHERE h.user_id = $1 AND ` + between("h.ts") + ` ORDER BY h.ts, h.id`,
		},
		{
			name: "playback_events",
			columns: append(cols("e.", "started_at", "", "ended_at", "", "item_type", "", "track_id", "",
				"name", "coalesce(t.name, e.state_start->'item'->>'name')",
				"artist_names", artistNames("t.artist_ids"),
				"show_name", "e.state_start->'item'->'show'->>'name'"),
				cols("e.", "progress_ms", "", "duration_ms", "", "skipped", "", "end_reason", "", "start_reason", "",
					"paused_ms", "", "polls", "", "context_type", "", "context_uri", "", "shuffle", "", "repeat_state", "",
					"device_name", "", "device_type", "", "volume_percent", "", "private_session", "")...),
			from: `FROM playback_events e LEFT JOIN tracks t ON t.id = e.track_id
				WHERE e.user_id = $1 AND ` + between("e.started_at") + ` ORDER BY e.started_at, e.id`,
		},
		{
			name: "superlikes",
			columns: cols("s.", "created_at", "", "track_id", "", "track_name", "t.name",
				"artist_names", artistNames("t.artist_ids"), "source", ""),
			from: `FROM superlikes s LEFT JOIN tracks t ON t.id = s.track_id
				WHERE s.user_id = $1 AND ` + between("s.created_at") + ` ORDER BY s.created_at, s.track_id`,
		},
		{
			// Contexts without songs have one row without a track.
			name: "song_contexts",
			columns: cols("c.", "context", "c.name", "context_created_at", "c.created_at", "track_id", "tc.track_id",
				"track_name", "t.name", "artist_names", artistNames("t.artist_ids"), "added_at", "tc.created_at"),
			from: `FROM contexts c LEFT JOIN track_contexts tc ON tc.context_id = c.id AND tc.user_id = c.user_id
				LEFT JOIN tracks t ON t.id = tc.track_id
				WHERE c.user_id = $1 AND ` + between("coalesce(tc.created_at, c.created_at)") + `
				ORDER BY c.id, tc.created_at, tc.track_id`,
		},
		{
			name: "spotify_top",
			columns: cols("s.", "taken_at", "", "last_checked_at", "", "kind", "", "time_range", "",
				"rank", "i.rank", "item_id", "i.item->>'id'", "name", "i.item->>'name'", "uri", "i.item->>'uri'",
				"artist_names", `(SELECT string_agg(a->>'name', ', ' ORDER BY n) FROM jsonb_array_elements(
					CASE WHEN jsonb_typeof(i.item->'artists') = 'array' THEN i.item->'artists' ELSE '[]'::jsonb END)
					WITH ORDINALITY AS x(a, n))`),
			from: `FROM spotify_top_snapshots s CROSS JOIN LATERAL jsonb_array_elements(s.items) WITH ORDINALITY AS i(item, rank)
				WHERE s.user_id = $1 AND ` + between("s.taken_at") + ` ORDER BY s.taken_at, s.id, i.rank`,
		},
	}
}

// Names are the datasets that can be exported.
func Names() []string {
	var out []string
	for _, d := range datasets(false) {
		out = append(out, d.name)
	}
	return out
}

// CSVText keeps spreadsheet programs from running a name as a formula: names
// of tracks, artists and albums are anyone's text.
func CSVText(s string) string {
	if r, _ := utf8.DecodeRuneInString(s); s != "" && strings.ContainsRune("=+-@\t\r\n＝＋－＠", r) {
		return "'" + s
	}
	return s
}

type manifest struct {
	FormatVersion       int            `json:"formatVersion"`
	ExportedAt          time.Time      `json:"exportedAt"`
	Format              string         `json:"format"`
	Timezone            string         `json:"timezone"`
	Start               *time.Time     `json:"start"`
	End                 *time.Time     `json:"end"`
	IncludesIPAddresses bool           `json:"includesIpAddresses"`
	Rows                map[string]int `json:"rows"`
}

// Write streams the ZIP to w, row by row, from one snapshot of the database.
// On an error the ZIP is left unfinished, so it cannot pass as complete.
func Write(ctx context.Context, pool *pgxpool.Pool, w io.Writer, o Options) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // read only
	if _, err := tx.Exec(ctx, `SET LOCAL TimeZone = 'UTC'`); err != nil {
		return err
	}

	wanted := map[string]bool{}
	for _, n := range o.Datasets {
		wanted[n] = true
	}
	m := manifest{FormatVersion: FormatVersion, ExportedAt: time.Now().UTC(), Format: o.Format, Timezone: o.Timezone,
		Start: o.Start, End: o.End, IncludesIPAddresses: o.IPAddresses, Rows: map[string]int{}}
	zw := zip.NewWriter(w)
	create := func(name string) (io.Writer, error) {
		return zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: m.ExportedAt})
	}
	for _, d := range datasets(o.IPAddresses) {
		if !wanted[d.name] {
			continue
		}
		f, err := create(d.name + "." + o.Format)
		if err != nil {
			return err
		}
		n, err := writeDataset(ctx, tx, f, d, o)
		if err != nil {
			return fmt.Errorf("export %s: %w", d.name, err)
		}
		m.Rows[d.name] = n
	}
	f, err := create("manifest.json")
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return err
	}
	return zw.Close()
}

func writeDataset(ctx context.Context, tx pgx.Tx, w io.Writer, d dataset, o Options) (int, error) {
	sel := make([]string, len(d.columns))
	header := make([]string, len(d.columns))
	for i, c := range d.columns {
		sel[i] = c.expr + ` AS "` + c.name + `"`
		header[i] = c.name
	}
	rows, err := tx.Query(ctx, `SELECT row_to_json(x) FROM (SELECT `+strings.Join(sel, ", ")+` `+d.from+`) x`,
		o.UserID, o.Start, o.End)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var cw *csv.Writer
	if o.Format == "csv" {
		cw = csv.NewWriter(w)
		if err := cw.Write(header); err != nil {
			return 0, err
		}
	} else if _, err := io.WriteString(w, "["); err != nil {
		return 0, err
	}
	n := 0
	record := make([]string, len(header))
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return n, err
		}
		if cw == nil {
			sep := "\n"
			if n > 0 {
				sep = ",\n"
			}
			if _, err := io.WriteString(w, sep); err != nil {
				return n, err
			}
			if _, err := w.Write(raw); err != nil {
				return n, err
			}
		} else {
			var values map[string]json.RawMessage
			if err := json.Unmarshal(raw, &values); err != nil {
				return n, err
			}
			for i, name := range header {
				if record[i], err = cell(values[name]); err != nil {
					return n, err
				}
			}
			if err := cw.Write(record); err != nil {
				return n, err
			}
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return n, err
	}
	if cw != nil {
		cw.Flush()
		return n, cw.Error()
	}
	_, err = io.WriteString(w, "\n]\n")
	return n, err
}

// cell is the CSV text of a JSON value.
func cell(v json.RawMessage) (string, error) {
	switch {
	case len(v) == 0 || string(v) == "null":
		return "", nil
	case v[0] == '"':
		var s string
		err := json.Unmarshal(v, &s)
		return CSVText(s), err
	}
	return string(v), nil
}
