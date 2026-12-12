// Package geocode mengubah alamat menjadi koordinat lewat API eksternal.
package geocode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrNotFound berarti layanan menjawab normal tapi alamat tidak ditemukan.
var ErrNotFound = errors.New("alamat tidak ditemukan")

// Geocoder adalah antarmuka umum; implementasinya bisa diganti (Nominatim,
// Google, dll.) tanpa mengubah handler.
type Geocoder interface {
	Lookup(ctx context.Context, address string) (lat, lng float64, err error)
}

// Nominatim memakai layanan OpenStreetMap. Kebijakan pemakaiannya: maksimal
// 1 request per detik dan wajib mengirim User-Agent yang mengenali aplikasi.
type Nominatim struct {
	BaseURL     string
	UserAgent   string
	MinInterval time.Duration
	HTTP        *http.Client

	mu   sync.Mutex
	next time.Time
}

func NewNominatim(baseURL, userAgent string) *Nominatim {
	return &Nominatim{
		BaseURL:     strings.TrimRight(baseURL, "/"),
		UserAgent:   userAgent,
		MinInterval: 1100 * time.Millisecond,
		HTTP:        &http.Client{Timeout: 8 * time.Second},
	}
}

// wait menjaga jarak antar request ke Nominatim (semua request diantre).
func (n *Nominatim) wait(ctx context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if d := time.Until(n.next); d > 0 {
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	n.next = time.Now().Add(n.MinInterval)
	return nil
}

func (n *Nominatim) Lookup(ctx context.Context, address string) (float64, float64, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return 0, 0, ErrNotFound
	}
	if err := n.wait(ctx); err != nil {
		return 0, 0, err
	}

	q := url.Values{}
	q.Set("q", address)
	q.Set("format", "jsonv2")
	q.Set("limit", "1")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.BaseURL+"/search?"+q.Encode(), nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("User-Agent", n.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := n.HTTP.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, fmt.Errorf("nominatim membalas status %d", resp.StatusCode)
	}

	var results []struct {
		Lat string `json:"lat"`
		Lon string `json:"lon"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&results); err != nil {
		return 0, 0, fmt.Errorf("balasan nominatim tidak valid: %w", err)
	}
	if len(results) == 0 {
		return 0, 0, ErrNotFound
	}

	lat, err1 := strconv.ParseFloat(results[0].Lat, 64)
	lng, err2 := strconv.ParseFloat(results[0].Lon, 64)
	if err1 != nil || err2 != nil || !validCoord(lat, lng) {
		return 0, 0, errors.New("koordinat dari nominatim tidak valid")
	}
	return round6(lat), round6(lng), nil
}

func validCoord(lat, lng float64) bool {
	for _, v := range []float64{lat, lng} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

// round6 menyesuaikan dengan kolom DECIMAL(9,6).
func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
