package handler

import (
	"errors"
	"log"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/ingest/crawladmin"
)

// adminCrawlHandlers is the moderator's crawl console: fleet health, error history, and
// the switches in crawladmin. Every route is mounted behind the cookie session AND the
// moderator role (see register) — a leaked API key must not be able to disable a source.
type adminCrawlHandlers struct {
	svc *crawladmin.Service
}

func newAdminCrawlHandlers(svc *crawladmin.Service) *adminCrawlHandlers {
	return &adminCrawlHandlers{svc: svc}
}

func (h *adminCrawlHandlers) register(api fiber.Router, mw middleware) {
	g := api.Group("/admin/crawl", mw.cookie, mw.staff)
	g.Get("/overview", h.Overview)
	g.Get("/providers", h.Providers)
	g.Get("/errors", h.Errors)
	g.Get("/boards", h.Boards)
	g.Post("/providers/:provider/trigger", h.Trigger)
	g.Patch("/providers/:provider", h.SetEnabled)
	g.Post("/boards/:id/retire", h.RetireBoard)
}

// crawlAdminError maps the service's sentinels to HTTP statuses. Anything else is a
// genuine fault and keeps the default 500 rendering.
func crawlAdminError(err error) error {
	switch {
	case errors.Is(err, crawladmin.ErrInvalid):
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	case errors.Is(err, crawladmin.ErrNotFound):
		return fiber.NewError(fiber.StatusNotFound, "board not found")
	case errors.Is(err, crawladmin.ErrNotScheduled):
		return fiber.NewError(fiber.StatusConflict, "provider is not scheduled (disabled, unmanaged, or no live board)")
	case errors.Is(err, crawladmin.ErrRunning):
		return fiber.NewError(fiber.StatusConflict, "provider is already running")
	default:
		return err
	}
}

func (h *adminCrawlHandlers) Overview(c *fiber.Ctx) error {
	o, err := h.svc.Overview(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": o})
}

func (h *adminCrawlHandlers) Providers(c *fiber.Ctx) error {
	p, err := h.svc.Providers(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": p, "meta": fiber.Map{"total": len(p)}})
}

// crawlPage reads limit/offset through the shared bounded helper, with the service's own
// default and ceiling. The offset is clamped into int32 range there; reading it here would
// turn ?offset=3000000000 into a 500.
func crawlPage(c *fiber.Ctx) (limit, offset int) {
	return pageParamsBounded(c, crawladmin.DefaultLimit, crawladmin.MaxLimit)
}

func (h *adminCrawlHandlers) Errors(c *fiber.Ctx) error {
	limit, offset := crawlPage(c)
	rows, err := h.svc.RecentErrors(c.Context(), limit, offset)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": errorsView(rows)})
}

func (h *adminCrawlHandlers) Boards(c *fiber.Ctx) error {
	limit, offset := crawlPage(c)
	rows, err := h.svc.Boards(c.Context(), c.Query("provider"), c.Query("status"), limit, offset)
	if err != nil {
		return crawlAdminError(err)
	}
	return c.JSON(fiber.Map{"data": boardsView(rows)})
}

func (h *adminCrawlHandlers) Trigger(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	provider := c.Params("provider")
	queued, err := h.svc.TriggerCrawl(c.Context(), provider)
	if err != nil {
		return crawlAdminError(err)
	}
	log.Printf("admin_crawl: user=%d triggered provider=%s shards_queued=%d", actor, provider, queued)
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"data": fiber.Map{"provider": provider, "shards_queued": queued}})
}

type setEnabledRequest struct {
	Enabled *bool  `json:"enabled"`
	Reason  string `json:"reason"`
}

func (h *adminCrawlHandlers) SetEnabled(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	var in setEnabledRequest
	if err := c.BodyParser(&in); err != nil || in.Enabled == nil {
		return fiber.NewError(fiber.StatusBadRequest, "body must be {\"enabled\": bool, \"reason\": string}")
	}
	provider := c.Params("provider")
	if err := h.svc.SetEnabled(c.Context(), provider, *in.Enabled, in.Reason); err != nil {
		return crawlAdminError(err)
	}
	log.Printf("admin_crawl: user=%d set provider=%s enabled=%t", actor, provider, *in.Enabled)
	return c.JSON(fiber.Map{"data": fiber.Map{"provider": provider, "enabled": *in.Enabled}})
}

func (h *adminCrawlHandlers) RetireBoard(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(strings.TrimSpace(c.Params("id")), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid board id")
	}
	if err := h.svc.RetireBoard(c.Context(), id); err != nil {
		return crawlAdminError(err)
	}
	log.Printf("admin_crawl: user=%d retired board=%d", actor, id)
	return c.JSON(fiber.Map{"data": fiber.Map{"id": id, "status": "retired"}})
}

// The views give the wire its snake_case names without putting JSON tags on the domain
// types, which are shared with non-HTTP callers.
type errorView struct {
	Provider            string  `json:"provider"`
	Board               string  `json:"board"`
	ConsecutiveFailures int     `json:"consecutive_failures"`
	CooldownUntil       *string `json:"cooldown_until,omitempty"`
	LastError           string  `json:"last_error"`
	LastErrorAt         *string `json:"last_error_at,omitempty"`
}

func errorsView(rows []crawladmin.BoardError) []errorView {
	out := make([]errorView, 0, len(rows))
	for _, r := range rows {
		v := errorView{Provider: r.Provider, Board: r.Board, ConsecutiveFailures: r.ConsecutiveFailures, LastError: r.LastError}
		if r.CooldownUntil != nil {
			s := r.CooldownUntil.UTC().Format("2006-01-02T15:04:05Z")
			v.CooldownUntil = &s
		}
		if r.LastErrorAt != nil {
			s := r.LastErrorAt.UTC().Format("2006-01-02T15:04:05Z")
			v.LastErrorAt = &s
		}
		out = append(out, v)
	}
	return out
}

type boardView struct {
	ID        int64  `json:"id"`
	Provider  string `json:"provider"`
	Board     string `json:"board"`
	Region    string `json:"region"`
	Company   string `json:"company"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

func boardsView(rows []crawladmin.Board) []boardView {
	out := make([]boardView, 0, len(rows))
	for _, r := range rows {
		out = append(out, boardView{ID: r.ID, Provider: r.Provider, Board: r.Board, Region: r.Region,
			Company: r.Company, Status: r.Status, CreatedAt: r.CreatedAt.UTC().Format("2006-01-02T15:04:05Z")})
	}
	return out
}
