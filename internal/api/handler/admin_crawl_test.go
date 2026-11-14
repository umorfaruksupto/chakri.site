package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// Every console route must sit behind the cookie session and a staff role (moderator or admin). The
// service is nil on purpose: a route that slipped outside the gate would reach it and
// panic instead of answering 403.
func TestAdminCrawlRoutesAreModeratorOnly(t *testing.T) {
	app := fiber.New()
	deny := func(c *fiber.Ctx) error { return fiber.NewError(fiber.StatusForbidden, "forbidden") }
	pass := func(c *fiber.Ctx) error { return c.Next() }

	newAdminCrawlHandlers(nil).register(app.Group("/api/v1"), middleware{cookie: pass, staff: deny})

	routes := []struct{ method, path string }{
		{"GET", "/api/v1/admin/crawl/overview"},
		{"GET", "/api/v1/admin/crawl/providers"},
		{"GET", "/api/v1/admin/crawl/errors"},
		{"GET", "/api/v1/admin/crawl/boards"},
		{"POST", "/api/v1/admin/crawl/providers/lever/trigger"},
		{"PATCH", "/api/v1/admin/crawl/providers/lever"},
		{"POST", "/api/v1/admin/crawl/boards/1/retire"},
	}
	for _, r := range routes {
		resp, err := app.Test(httptest.NewRequest(r.method, r.path, nil))
		if err != nil {
			t.Fatalf("%s %s: %v", r.method, r.path, err)
		}
		if resp.StatusCode != fiber.StatusForbidden {
			t.Errorf("%s %s = %d, want 403 for a non-moderator", r.method, r.path, resp.StatusCode)
		}
	}
}

// A route with no session must be refused before the role is even consulted.
func TestAdminCrawlRoutesNeedASession(t *testing.T) {
	app := fiber.New()
	noSession := func(c *fiber.Ctx) error { return fiber.NewError(fiber.StatusUnauthorized, "unauthorized") }
	mustNotRun := func(c *fiber.Ctx) error { t.Error("role check ran without a session"); return c.Next() }

	newAdminCrawlHandlers(nil).register(app.Group("/api/v1"), middleware{cookie: noSession, staff: mustNotRun})

	resp, err := app.Test(httptest.NewRequest("POST", "/api/v1/admin/crawl/providers/lever/trigger", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}
