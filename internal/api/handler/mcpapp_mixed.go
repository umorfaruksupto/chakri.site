package handler

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"

	"github.com/strelov1/freehire/internal/api/mcpapp"
	"github.com/strelov1/freehire/internal/application/agentview"
)

// mountMCP serves the catalogue and account tools at one URL, and sign-in is required:
// a request with no credential gets a 401 carrying the OAuth challenge, which is what
// makes ChatGPT and Claude open the Chakri.site sign-in on first use. The login is also how
// the hosted tools are kept to people, since the host cannot serve unbounded anonymous reads.
func mountMCP(
	api fiber.Router,
	mw middleware,
	assistants *assistantHandlers,
	catalogue *mcpappHandlers,
) {
	granted := adaptor.HTTPHandler(mcpapp.MixedHandler(mcpAccountTools(assistants, catalogue.origin), catalogue.origin, catalogue))
	keyed := adaptor.HTTPHandler(mcpapp.MixedHandler(mcpKeyTools(assistants, catalogue.origin), catalogue.origin, catalogue))
	api.All("/mcp",
		mcpAuthenticate(assistants, catalogue.origin, mcpapp.MixedResourceMetadataPath, false),
		agentViews(catalogue.agentViews, agentview.SurfaceMCP), func(c *fiber.Ctx) error {
			if viaKey, _ := c.Locals(localsMCPAccountViaKey).(bool); viaKey {
				return keyed(c)
			}
			return granted(c)
		})
}
