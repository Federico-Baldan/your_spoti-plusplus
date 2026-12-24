package importer

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

const tiny = `{"ts":"2020-01-01T00:00:00Z","ms_played":1}`

// The files are read entry by entry: what the parser keeps does not grow with
// their size.
func TestScanDoesNotKeepTheFilesInMemory(t *testing.T) {
	n := 18 << 20 / (len(tiny) + 1)
	f := write(t, t.TempDir(), "a.json", "["+strings.Repeat(tiny+",", n-1)+tiny+"]")
	var before, at runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	count, err := scanFiles(TypeFullPrivacy, []string{f}, func(i int, _ item) error {
		if i == n-1 {
			runtime.GC()
			runtime.ReadMemStats(&at)
		}
		return nil
	})
	if err != nil || count != n {
		t.Fatalf("%d entries, %v", count, err)
	}
	if grown := int64(at.HeapAlloc) - int64(before.HeapAlloc); grown > 20<<20 {
		t.Fatalf("%d MB held while reading %d MB", grown>>20, n*(len(tiny)+1)>>20)
	}
}

func TestScanRejectsBrokenFiles(t *testing.T) {
	for name, content := range map[string]string{
		"data after the array": "[" + tiny + "] x",
		"second array":         "[" + tiny + "][" + tiny + "]",
		"cut off":              "[" + tiny + ",",
		"not closed":           "[" + tiny,
		"object":               tiny,
		"empty":                "",
	} {
		f := write(t, t.TempDir(), "a.json", content)
		if _, err := scanFiles(TypeFullPrivacy, []string{f}, func(int, item) error { return nil }); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// The files contain addresses: an account deleted while its import runs
// leaves none behind.
func TestImportOfADeletedAccountRemovesItsFiles(t *testing.T) {
	s, u, _ := setup(t)
	id := db.NewID()
	f := write(t, s.Dir(id), "000.json", "["+tiny+"]")
	if _, err := s.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	s.run(u.ID, id, TypeFullPrivacy, 0, []string{f})
	if exists(f) || exists(s.Dir(id)) {
		t.Fatal("the files are still there")
	}
}

func TestExpireRemovesOldImportFiles(t *testing.T) {
	s, u, _ := setup(t)
	ctx := context.Background()
	old := time.Now().Add(-failedKept - time.Hour)
	state := func(age time.Time) (string, string) {
		t.Helper()
		id := db.NewID()
		f := write(t, s.Dir(id), "000.json", "[]")
		if _, err := s.pool.Exec(ctx, `INSERT INTO import_states (id, user_id, type, status, total, current, files, updated_at)
			VALUES ($1, $2, 'privacy', 'failure', 1, 0, jsonb_build_array($3::text), $4)`, id, u.ID, f, age); err != nil {
			t.Fatal(err)
		}
		return id, f
	}
	_, oldFile := state(old)
	_, newFile := state(time.Now())
	// left over by an account deleted before; and directories that are not ours
	orphan := write(t, s.Dir(db.NewID()), "000.json", "[]")
	young := write(t, s.Dir(db.NewID()), "000.json", "[]")
	foreign := write(t, filepath.Join(s.cfg.ImportDir, "keep-me"), "000.json", "[]")
	mixed := write(t, s.Dir(db.NewID()), "000.json", "[]")
	other := write(t, filepath.Dir(mixed), "notes.txt", "mine")
	for _, d := range []string{filepath.Dir(oldFile), filepath.Dir(newFile), filepath.Dir(orphan), filepath.Dir(foreign), filepath.Dir(mixed)} {
		if err := os.Chtimes(d, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Expire(ctx); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{oldFile: false, newFile: true, orphan: false, young: true, foreign: true, mixed: true, other: true} {
		if exists(path) != want {
			t.Errorf("%s: exists %v", path, !want)
		}
	}
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM import_states WHERE files = '[]'`).Scan(&status); err != nil || status != "failure-removed" {
		t.Fatalf("state: %q %v", status, err)
	}
}

// An entry of an export is about 1 KB. Larger ones are not one, and memory use
// would grow with them: the history is stored 1000 entries at a time.
func TestScanRejectsOversizedEntries(t *testing.T) {
	long := strings.Repeat("x", 100<<10)
	for typ, entry := range map[string]string{
		TypeFullPrivacy: `{"ts":"2020-01-01T00:00:00Z","ms_played":1,"x":"%s"}`,
		TypePrivacy:     `{"endTime":"2020-01-01 00:00","msPlayed":1,"artistName":"a","trackName":"%s"}`,
	} {
		for content, ok := range map[string]bool{long[:10<<10]: true, long: false} {
			f := write(t, t.TempDir(), "a.json", "["+fmt.Sprintf(entry, content)+"]")
			if _, err := scanFiles(typ, []string{f}, skipEntry); (err == nil) != ok {
				t.Errorf("%s entry of %d KB: %v", typ, len(content)>>10, err)
			}
		}
	}
}

// Large entries are stored in more parts, so that one statement and what is
// kept for it stay small.
func TestHistoryIsStoredInPartsOfBoundedSize(t *testing.T) {
	s, u, _ := setup(t)
	ctx := context.Background()
	if _, err := s.pool.Exec(ctx, `CREATE TABLE parts (bytes bigint);
		CREATE FUNCTION note_part() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			INSERT INTO parts SELECT sum(length(raw::text)) FROM added; RETURN NULL; END $$;
		CREATE TRIGGER note_part AFTER INSERT ON streaming_history REFERENCING NEW TABLE AS added
			FOR EACH STATEMENT EXECUTE FUNCTION note_part()`); err != nil {
		t.Fatal(err)
	}
	entries := make([]string, 200) // 12 MB
	for i := range entries {
		entries[i] = fmt.Sprintf(`{"ts":"2020-01-01T%02d:%02d:00Z","ms_played":1,"x":"%s"}`, i/60, i%60, strings.Repeat("x", 60<<10))
	}
	f := write(t, t.TempDir(), "a.json", "["+strings.Join(entries, ",")+"]")
	if err := s.storeHistory(ctx, u.ID, db.NewID(), TypeFullPrivacy, []string{f}); err != nil {
		t.Fatal(err)
	}
	var rows, largest int64
	if err := s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM streaming_history), max(bytes) FROM parts`).Scan(&rows, &largest); err != nil {
		t.Fatal(err)
	}
	if rows != 200 || largest > 5<<20 {
		t.Fatalf("%d entries stored, up to %d KB in one statement", rows, largest>>10)
	}
}

// The tracks already searched are remembered. The names are data of the
// upload, so what is remembered must not grow with their length.
func TestPrivacyImportDoesNotKeepLongNames(t *testing.T) {
	s, u, _ := setup(t)
	const n = 300
	var searches, first, last uint64
	heap := func() uint64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch searches++; searches {
		case 10:
			first = heap()
		case 2 * n: // a name not found is searched twice
			last = heap()
		}
		io.WriteString(w, `{"tracks":{"items":[]}}`)
	}))
	defer srv.Close()
	s.spotify.SetBaseURLs(srv.URL+"/v1", srv.URL)
	entries := make([]string, n) // 18 MB
	for i := range entries {
		entries[i] = fmt.Sprintf(`{"endTime":"2020-01-01 %02d:%02d","msPlayed":40000,"artistName":"a","trackName":"%d %s"}`,
			i/60, i%60, i, strings.Repeat("x", 60<<10))
	}
	f := write(t, t.TempDir(), "a.json", "["+strings.Join(entries, ",")+"]")
	entries = nil
	if _, err := s.process(context.Background(), u.ID, db.NewID(), TypePrivacy, []string{f}, 0); err != nil {
		t.Fatal(err)
	}
	if searches != 2*n || int64(last)-int64(first) > 8<<20 {
		t.Fatalf("%d searches, %d MB more held at the end", searches, (int64(last)-int64(first))>>20)
	}
}

// Failed imports keep their files for a retry, up to a size per account: the
// oldest lose theirs when a new import starts.
func TestFailedImportsKeepABoundedAmountOfFiles(t *testing.T) {
	s, u, _ := setup(t)
	ctx := context.Background()
	defer func(old int64) { keptFailedBytes = old }(keptFailedBytes)
	// PostgreSQL refuses the zero character: the import fails after the upload
	broken := `[{"ts":"2020-01-01T00:00:00Z","ms_played":1,"x":"\u0000"}]`
	keptFailedBytes = int64(2 * len(broken))
	start := func(content string) (string, string, error) {
		t.Helper()
		id := db.NewID()
		f := write(t, s.Dir(id), "000.json", content)
		err := s.Start(ctx, u, TypeFullPrivacy, id, []string{f})
		if err == nil && wait(t, s, u.ID, id).Status != "failure" {
			t.Fatal("the import did not fail")
		}
		for !s.CanImport(u.ID) {
			time.Sleep(10 * time.Millisecond)
		}
		return id, f, err
	}
	var ids, files []string
	for range 4 {
		id, f, err := start(broken)
		if err != nil {
			t.Fatal(err)
		}
		ids, files = append(ids, id), append(files, f)
	}
	// after each failure only the two newest fit
	for i, want := range []bool{false, false, true, true} {
		if exists(files[i]) != want {
			t.Errorf("files of import %d: exist %v", i+1, !want)
		}
	}
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM import_states WHERE id = $1`, ids[0]).Scan(&status); err != nil || status != "failure-removed" {
		t.Errorf("state of the first: %q %v", status, err)
	}
	// an upload that is refused takes nothing from the earlier ones
	keptFailedBytes = 0
	if _, _, err := start("not an export"); err == nil {
		t.Fatal("accepted")
	}
	if !exists(files[3]) {
		t.Error("a refused upload removed the files of a failed import")
	}
}
