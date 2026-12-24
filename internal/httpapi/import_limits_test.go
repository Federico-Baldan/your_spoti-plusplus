package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/importer"
)

func importEnv(t *testing.T) *meEnv {
	t.Helper()
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	e.api.Cfg.ImportDir = t.TempDir()
	e.api.Importer = importer.New(e.api.Cfg, e.api.Pool, e.api.Spotify, slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.api.registerImport()
	return e
}

func dirs(t *testing.T, e *meEnv) int {
	t.Helper()
	list, err := os.ReadDir(e.api.Cfg.ImportDir)
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func upload(t *testing.T, e *meEnv, body io.Reader, contentType string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/import/full-privacy", body)
	req.Header.Set("Content-Type", contentType)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func form(files ...string) (*bytes.Buffer, string) {
	b := &bytes.Buffer{}
	w := multipart.NewWriter(b)
	for i, content := range files {
		p, _ := w.CreateFormFile("imports", "Streaming_History_Audio_"+string(rune('a'+i))+".json")
		io.WriteString(p, content)
	}
	w.Close()
	return b, w.FormDataContentType()
}

// While one upload of an account runs, a second one is refused before it
// reaches the disk.
func TestSecondUploadIsRefusedBeforeItIsStored(t *testing.T) {
	e := importEnv(t)
	body, contentType := form(`[{"ts":"2020-01-01T00:00:00Z","ms_played":1}]`)
	first := body.Bytes()
	pr, pw := io.Pipe()
	done := make(chan int)
	go func() {
		code, _ := upload(t, e, pr, contentType)
		done <- code
	}()
	if _, err := pw.Write(first[:len(first)/2]); err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); dirs(t, e) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("first upload did not start")
		}
	}
	second, ct := form(`[{"ts":"2020-01-01T00:00:00Z","ms_played":1}]`)
	code, out := upload(t, e, second, ct)
	if code != 400 || !bytes.Contains([]byte(out), []byte("ALREADY_IMPORTING")) || dirs(t, e) != 1 {
		t.Errorf("second upload: %d %s, %d directories", code, out, dirs(t, e))
	}
	pw.Write(first[len(first)/2:])
	pw.Close()
	if code := <-done; code != 200 {
		t.Fatalf("first upload: %d", code)
	}
}

func TestUploadSizeIsLimitedInTotal(t *testing.T) {
	e := importEnv(t)
	defer func(old int64) { maxImportTotal = old }(maxImportTotal)
	maxImportTotal = 100
	body, ct := form(`[{"ts":"2020-01-01T00:00:00Z","ms_played":1}]`, `[{"ts":"2020-01-01T00:00:00Z","ms_played":1}]`,
		`[{"ts":"2020-01-01T00:00:00Z","ms_played":1}]`)
	if code, out := upload(t, e, body, ct); code != 400 || dirs(t, e) != 0 {
		t.Fatalf("%d %s, %d directories", code, out, dirs(t, e))
	}
	// and the account can try again
	body, ct = form(`[{"ts":"2020-01-01T00:00:00Z","ms_played":1}]`)
	if code, out := upload(t, e, body, ct); code != 200 {
		t.Fatalf("after the refusal: %d %s", code, out)
	}
}

func TestDeletingAnAccountRemovesItsImportFiles(t *testing.T) {
	e := importEnv(t)
	ctx := context.Background()
	if _, err := e.api.Pool.Exec(ctx, `UPDATE users SET admin = true WHERE id = $1`, e.user.ID); err != nil {
		t.Fatal(err)
	}
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	id := db.NewID()
	f := filepath.Join(e.api.Importer.Dir(id), "000.json")
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(`[{"ip_addr":"192.0.2.1"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Pool.Exec(ctx, `INSERT INTO import_states (id, user_id, type, status, total, current, files)
		VALUES ($1, $2, 'full-privacy', 'failure', 1, 0, jsonb_build_array($3::text))`, id, other.ID, f); err != nil {
		t.Fatal(err)
	}
	if code, out := send(t, http.MethodDelete, e.srv.URL+"/api/account/"+other.ID, "", nil); code != 204 {
		t.Fatalf("delete: %d %v", code, out)
	}
	if dirs(t, e) != 0 {
		t.Fatal("import files of the deleted account are still there")
	}
}
