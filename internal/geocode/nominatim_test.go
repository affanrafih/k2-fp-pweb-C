package geocode

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestClient(t *testing.T, h http.HandlerFunc) *Nominatim {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	n := NewNominatim(srv.URL, "TestAgent/1.0")
	n.MinInterval = 0
	return n
}

func TestLookupFound(t *testing.T) {
	var gotUA, gotQ string
	n := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotQ = r.Header.Get("User-Agent"), r.URL.Query().Get("q")
		w.Write([]byte(`[{"lat":"-7.25748391","lon":"112.73781234"}]`))
	})
	lat, lng, err := n.Lookup(context.Background(), "  Jl. Tunjungan 1, Surabaya ")
	if err != nil {
		t.Fatal(err)
	}
	if lat != -7.257484 || lng != 112.737812 {
		t.Errorf("koordinat salah: %v, %v", lat, lng)
	}
	if gotUA != "TestAgent/1.0" {
		t.Errorf("User-Agent tidak terkirim: %q", gotUA)
	}
	if gotQ != "Jl. Tunjungan 1, Surabaya" {
		t.Errorf("query tidak dirapikan: %q", gotQ)
	}
}

func TestLookupNotFound(t *testing.T) {
	n := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) })
	if _, _, err := n.Lookup(context.Background(), "alamat ngawur"); !errors.Is(err, ErrNotFound) {
		t.Errorf("harusnya ErrNotFound, dapat %v", err)
	}
	if _, _, err := n.Lookup(context.Background(), "   "); !errors.Is(err, ErrNotFound) {
		t.Errorf("alamat kosong harusnya ErrNotFound, dapat %v", err)
	}
}

func TestLookupBadResponses(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"status 500":      func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) },
		"bukan json":      func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`<html>`)) },
		"lat di luar":     func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[{"lat":"123","lon":"1"}]`)) },
		"lat bukan angka": func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[{"lat":"NaN","lon":"1"}]`)) },
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			n := newTestClient(t, h)
			_, _, err := n.Lookup(context.Background(), "x")
			if err == nil || errors.Is(err, ErrNotFound) {
				t.Errorf("harusnya error selain ErrNotFound, dapat %v", err)
			}
		})
	}
}

func TestLookupContextCancelled(t *testing.T) {
	n := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := n.Lookup(ctx, "x"); err == nil {
		t.Error("harusnya error karena context dibatalkan")
	}
}

func TestRequestsAreSpaced(t *testing.T) {
	n := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) })
	n.MinInterval = 150 * time.Millisecond
	start := time.Now()
	for i := 0; i < 3; i++ {
		n.Lookup(context.Background(), "x")
	}
	if d := time.Since(start); d < 300*time.Millisecond {
		t.Errorf("3 request harusnya butuh >= 300ms, hanya %v", d)
	}
}
