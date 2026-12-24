package httpapi

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Two saves that overlap must both be kept: each writes only what it sends.
func TestOverlappingSettingsSavesKeepBoth(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	ctx := context.Background()
	post := func(body io.Reader) int {
		req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/settings", body)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return 0
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	// The first save has its user loaded and waits for the rest of its body.
	r, w := io.Pipe()
	first := make(chan int, 1)
	go func() { defer r.Close(); first <- post(r) }()
	io.WriteString(w, `{"nbElements":`)
	time.Sleep(500 * time.Millisecond)
	if code := post(strings.NewReader(`{"language":"de","timezone":"Europe/Rome"}`)); code != 204 {
		t.Fatal(code)
	}
	// A save of the blacklist must survive as well.
	cur, err := db.GetUser(ctx, e.api.Pool, e.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	cur.Settings.BlacklistedArtists = []string{"x"}
	if err := db.MergeSettings(ctx, e.api.Pool, e.user.ID, cur.Settings, "blacklistedArtists"); err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, `20}`)
	w.Close()
	if code := <-first; code != 204 {
		t.Fatal(code)
	}
	got, err := db.GetUser(ctx, e.api.Pool, e.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := got.Settings
	if s.NbElements != 20 || s.Language == nil || *s.Language != "de" || s.Timezone == nil || !slices.Equal(s.BlacklistedArtists, []string{"x"}) {
		t.Fatalf("%+v", s)
	}
	// null still removes a choice
	if code := post(strings.NewReader(`{"timezone":null,"dateFormat":null}`)); code != 204 {
		t.Fatal(code)
	}
	got, err = db.GetUser(ctx, e.api.Pool, e.user.ID)
	if err != nil || got.Settings.Timezone != nil || got.Settings.DateFormat != "default" || *got.Settings.Language != "de" {
		t.Fatalf("%v %+v", err, got.Settings)
	}
}

// A name PostgreSQL does not know is stored as the zone it stands for: browsers
// still offer old ones such as Asia/Calcutta. "Local" takes that part here, as
// Go knows it and PostgreSQL does not, whatever zone data they were built with.
func TestSettingsTakeOldZoneNames(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	links := filepath.Join(t.TempDir(), "tzdata.zi")
	if err := os.WriteFile(links, []byte("L Europe/Rome Local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := db.ZoneLinksFile
	t.Cleanup(func() { db.ZoneLinksFile = old })
	db.ZoneLinksFile = links

	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/settings", strings.NewReader(`{"timezone":"Local"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status %d", resp.StatusCode)
	}
	got, err := db.GetUser(context.Background(), e.api.Pool, e.user.ID)
	if err != nil || got.Settings.Timezone == nil || *got.Settings.Timezone != "Europe/Rome" {
		t.Fatalf("%v %v", err, got.Settings.Timezone)
	}
}

// A zone the app knows but PostgreSQL does not would break every statistic.
func TestSettingsRefuseZoneUnknownToDatabase(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	// Go knows "Local", PostgreSQL does not, whatever zone data it was built with.
	if _, err := time.LoadLocation("Local"); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/settings", strings.NewReader(`{"timezone":"Local"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", resp.StatusCode)
	}
	got, err := db.GetUser(context.Background(), e.api.Pool, e.user.ID)
	if err != nil || got.Settings.Timezone != nil {
		t.Fatalf("%v %+v", err, got.Settings.Timezone)
	}
}
