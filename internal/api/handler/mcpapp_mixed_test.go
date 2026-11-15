package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/api/mcpapp"
)

func TestMixedMCPAnonymousIdentityBoundary(t *testing.T) {
	app := fiber.New()
	app.Post("/", mcpAuthenticate(&assistantHandlers{}, testMCPOrigin, mcpapp.MixedResourceMetadataPath, true), func(c *fiber.Ctx) error {
		if c.Get(mcpapp.AccountUserIDHeader) != "" {
			t.Error("external identity reached handler")
		}
		return c.SendStatus(204)
	})
	for _, authorization := range []string{"", "Basic forged"} {
		req := httptest.NewRequestWithContext(context.Background(), "POST", "/", nil)
		req.Header.Set(mcpapp.AccountUserIDHeader, "11532")
		req.Header.Set("Cookie", "session=forged")
		req.Header.Set("Authorization", authorization)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		want := 204
		if authorization != "" {
			want = 401
		}
		if resp.StatusCode != want {
			t.Fatalf("auth %q status %d want %d", authorization, resp.StatusCode, want)
		}
	}
}

func TestMixedMCPRequiresSignInAndChallenges(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	mountMCP(app.Group("/api/v1"), middleware{}, &assistantHandlers{}, &mcpappHandlers{origin: testMCPOrigin})
	for _, method := range []string{"initialize", "tools/list", "tools/call"} {
		req := httptest.NewRequestWithContext(context.Background(), "POST", "/api/v1/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":{}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		// A forged identity header and cookie must buy nothing.
		req.Header.Set(mcpapp.AccountUserIDHeader, "11532")
		req.Header.Set("Cookie", "session=forged")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("%s: status %d, want 401 without a bearer token", method, resp.StatusCode)
		}
		challenge := resp.Header.Get("WWW-Authenticate")
		if !strings.Contains(challenge, "resource_metadata=") || !strings.Contains(challenge, mcpapp.MixedResourceMetadataPath) {
			t.Fatalf("%s: challenge = %q, want the protected-resource metadata", method, challenge)
		}
	}
}
