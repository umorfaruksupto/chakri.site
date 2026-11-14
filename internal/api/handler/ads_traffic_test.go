package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/engage/ads"
	"github.com/strelov1/freehire/internal/engage/traffic"
)

type fakeAdStore struct {
	live  map[int64]string
	cands []ads.Candidate
}

func (f *fakeAdStore) List(context.Context, time.Time) ([]ads.AdWithStats, error) { return nil, nil }
func (f *fakeAdStore) Create(context.Context, ads.Input, int64) (ads.Ad, error)   { return ads.Ad{}, nil }
func (f *fakeAdStore) Update(context.Context, int64, ads.Input) (ads.Ad, error)   { return ads.Ad{}, nil }
func (f *fakeAdStore) SetStatus(context.Context, int64, ads.Status) (bool, error) { return true, nil }
func (f *fakeAdStore) Candidates(context.Context, ads.Placement, string, []string, time.Time) ([]ads.Candidate, error) {
	return f.cands, nil
}
func (f *fakeAdStore) JobTargeting(context.Context, string) (string, []string, bool, error) {
	return "", nil, false, nil
}
func (f *fakeAdStore) LiveTarget(_ context.Context, id int64, _ time.Time) (string, bool, error) {
	u, ok := f.live[id]
	return u, ok, nil
}
func (f *fakeAdStore) RecordEvent(context.Context, int64, ads.EventKind, time.Time, []byte) error {
	return nil
}

type fakeTrafficStore struct{ recorded int }

func (f *fakeTrafficStore) Record(context.Context, time.Time, traffic.Kind, int64, []byte) error {
	f.recorded++
	return nil
}
func (f *fakeTrafficStore) JobID(context.Context, string) (int64, bool, error) { return 1, true, nil }
func (f *fakeTrafficStore) Daily(context.Context, time.Time, time.Time) (map[string]traffic.DayStat, error) {
	return nil, nil
}
func (f *fakeTrafficStore) TopApplied(context.Context, time.Time, time.Time, int) ([]traffic.TopJob, error) {
	return nil, nil
}

func adsApp(t *testing.T, as *fakeAdStore, ts *fakeTrafficStore, mw middleware) *fiber.App {
	t.Helper()
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	h := newAdsTrafficHandlers(ads.New(as), traffic.New(ts, nil), nil)
	h.register(app.Group("/api/v1"), mw)
	return app
}

func pass(c *fiber.Ctx) error { return c.Next() }

func TestAdminAdsAndTrafficRoutesAreStaffOnly(t *testing.T) {
	deny := func(c *fiber.Ctx) error { return fiber.NewError(fiber.StatusForbidden, "forbidden") }
	app := adsApp(t, &fakeAdStore{}, &fakeTrafficStore{}, middleware{cookie: pass, staff: deny})
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/v1/admin/ads"},
		{"POST", "/api/v1/admin/ads"},
		{"PUT", "/api/v1/admin/ads/1"},
		{"POST", "/api/v1/admin/ads/1/status"},
		{"GET", "/api/v1/admin/traffic"},
	} {
		resp, err := app.Test(httptest.NewRequest(r.method, r.path, nil))
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != fiber.StatusForbidden {
			t.Errorf("%s %s = %d, want 403 without the staff role", r.method, r.path, resp.StatusCode)
		}
	}
}

func TestClickRedirectsToTheStoredDestinationOnly(t *testing.T) {
	app := adsApp(t, &fakeAdStore{live: map[int64]string{3: "https://acme.example/landing"}}, &fakeTrafficStore{}, middleware{})

	resp, err := app.Test(httptest.NewRequest("GET", "/api/v1/ads/3/click?to=https://evil.example", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusFound {
		t.Fatalf("status = %d, want 302", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "https://acme.example/landing" {
		t.Errorf("Location = %q: a query param must never choose the destination", loc)
	}
	if resp.Header.Get("Referrer-Policy") != "no-referrer" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("headers = %v", resp.Header)
	}

	for _, path := range []string{"/api/v1/ads/99/click", "/api/v1/ads/abc/click"} {
		resp, _ := app.Test(httptest.NewRequest("GET", path, nil))
		if resp.StatusCode != fiber.StatusNotFound {
			t.Errorf("%s = %d, want 404 for a dead or malformed ad", path, resp.StatusCode)
		}
	}
}

func TestServeReturnsAnAdOrNullAndIsNeverCached(t *testing.T) {
	with := adsApp(t, &fakeAdStore{cands: []ads.Candidate{{ID: 4, Sponsor: "Acme", Headline: "Hi", Weight: 1}}}, &fakeTrafficStore{}, middleware{})
	resp, err := with.Test(httptest.NewRequest("GET", "/api/v1/ads/serve?placement=job_detail_top&slug=x", nil))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	var got struct {
		Data struct {
			ID        int64  `json:"id"`
			ClickPath string `json:"click_path"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &got); err != nil || got.Data.ID != 4 || got.Data.ClickPath != "/api/v1/ads/4/click" {
		t.Errorf("body = %s (%v)", body, err)
	}
	if strings.Contains(string(body), "target_url") {
		t.Errorf("the destination must never be sent to the page: %s", body)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", resp.Header.Get("Cache-Control"))
	}

	none := adsApp(t, &fakeAdStore{}, &fakeTrafficStore{}, middleware{})
	resp, _ = none.Test(httptest.NewRequest("GET", "/api/v1/ads/serve?placement=job_detail_top", nil))
	body, _ = io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"data":null`) {
		t.Errorf("no ad must be data:null, got %s", body)
	}

	resp, _ = none.Test(httptest.NewRequest("GET", "/api/v1/ads/serve?placement=nope", nil))
	if resp.StatusCode != fiber.StatusBadRequest {
		t.Errorf("unknown placement = %d, want 400", resp.StatusCode)
	}
}

func TestTrackBeacon(t *testing.T) {
	ts := &fakeTrafficStore{}
	app := adsApp(t, &fakeAdStore{}, ts, middleware{})
	post := func(body string) int {
		req := httptest.NewRequest("POST", "/api/v1/track", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode
	}
	// Tracking is off in this app (no hasher): a good beacon still answers 204 and records
	// nothing, so the response never says whether the reader was counted.
	if got := post(`{"kind":"visit"}`); got != fiber.StatusNoContent {
		t.Errorf("visit = %d, want 204", got)
	}
	if ts.recorded != 0 {
		t.Errorf("recorded %d events with tracking off", ts.recorded)
	}
	if got := post(`{"kind":"purchase"}`); got != fiber.StatusBadRequest {
		t.Errorf("unknown kind = %d, want 400", got)
	}
	if got := post(`{"kind":"apply_click"}`); got != fiber.StatusBadRequest {
		t.Errorf("apply_click without slug = %d, want 400", got)
	}
	if got := post(`not json`); got != fiber.StatusBadRequest {
		t.Errorf("bad body = %d, want 400", got)
	}
}

func TestPublicBeaconsAreRateLimited(t *testing.T) {
	app := adsApp(t, &fakeAdStore{}, &fakeTrafficStore{}, middleware{})
	var last int
	for i := 0; i <= publicBeaconLimit; i++ {
		req := httptest.NewRequest("POST", "/api/v1/track", strings.NewReader(`{"kind":"visit"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		last = resp.StatusCode
	}
	if last != fiber.StatusTooManyRequests {
		t.Errorf("request %d = %d, want 429", publicBeaconLimit+1, last)
	}
}
