package handler

import (
	"errors"
	"log"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"

	"github.com/strelov1/freehire/internal/application/viewlog"
	"github.com/strelov1/freehire/internal/engage/ads"
	"github.com/strelov1/freehire/internal/engage/traffic"
)

// adsTrafficHandlers serves the public beacons and ads, and the admin console over them.
//
// The public routes are unauthenticated by design (an anonymous reader is the audience),
// so what bounds them is a per-address rate limit and the storage shape: one row per
// visitor per day, so even a flood cannot grow a table past visitors x days. Every beacon
// answers the same whether or not it counted, so a crawler learns nothing from it.
type adsTrafficHandlers struct {
	ads     *ads.Service
	traffic *traffic.Service
	hasher  *traffic.Hasher
}

func newAdsTrafficHandlers(a *ads.Service, t *traffic.Service, h *traffic.Hasher) *adsTrafficHandlers {
	return &adsTrafficHandlers{ads: a, traffic: t, hasher: h}
}

// publicBeaconLimit is requests per address per minute on the unauthenticated routes. A
// reader opening jobs fires a handful; this leaves room for a shared office address.
const publicBeaconLimit = 120

func (h *adsTrafficHandlers) register(api fiber.Router, mw middleware) {
	limit := limiter.New(limiter.Config{
		Max:          publicBeaconLimit,
		Expiration:   time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string { return c.IP() },
		LimitReached: func(c *fiber.Ctx) error {
			return fiber.NewError(fiber.StatusTooManyRequests, "too many requests")
		},
	})
	api.Post("/track", limit, h.Track)
	api.Get("/ads/serve", limit, h.Serve)
	api.Get("/ads/:id/click", limit, h.Click)

	// Scoped to these two prefixes, not /admin: a Fiber group's middleware applies to
	// everything under its prefix, and /admin/crawl has its own, stricter gate.
	adm := api.Group("/admin/ads", mw.cookie, mw.staff)
	adm.Get("/", h.ListAds)
	adm.Post("/", h.CreateAd)
	adm.Put("/:id", h.UpdateAd)
	adm.Post("/:id/status", h.SetAdStatus)
	api.Group("/admin/traffic", mw.cookie, mw.staff).Get("/", h.TrafficSummary)
}

func adsError(err error) error {
	switch {
	case errors.Is(err, ads.ErrInvalid), errors.Is(err, traffic.ErrInvalid):
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	case errors.Is(err, ads.ErrNotFound):
		return fiber.NewError(fiber.StatusNotFound, "ad not found")
	default:
		return err
	}
}

// visitor is the caller's daily identifier, or nil when they should not be counted: no
// salt configured, no user agent, or a crawler.
func (h *adsTrafficHandlers) visitor(c *fiber.Ctx) []byte {
	ua := c.Get(fiber.HeaderUserAgent)
	if h.hasher == nil || ua == "" || viewlog.IsBot(ua) {
		return nil
	}
	return h.hasher.Visitor(time.Now(), c.IP(), ua)
}

type beaconRequest struct {
	Kind string `json:"kind"`
	Slug string `json:"slug"`
}

// Track records a visit or an Apply click. Always 204 for a well-formed beacon.
func (h *adsTrafficHandlers) Track(c *fiber.Ctx) error {
	var in beaconRequest
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	err := h.traffic.Track(c.Context(), traffic.Kind(in.Kind), in.Slug, c.IP(), c.Get(fiber.HeaderUserAgent))
	switch {
	case err == nil:
	case errors.Is(err, traffic.ErrInvalid):
		return adsError(err)
	default:
		// Counting is best effort; a storage fault must not surface to the reader.
		log.Printf("track: %v", err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// Serve returns the ad for a placement on a job page, or {"data": null}. Never cached: the
// answer depends on the schedule and on a weighted draw.
func (h *adsTrafficHandlers) Serve(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	ad, err := h.ads.Serve(c.Context(), ads.ServeRequest{
		Placement: ads.Placement(c.Query("placement")),
		JobSlug:   c.Query("slug"),
		Visitor:   h.visitor(c),
	})
	if err != nil {
		if errors.Is(err, ads.ErrInvalid) {
			return adsError(err)
		}
		// An ad slot that cannot load simply stays empty.
		log.Printf("serve ad: %v", err)
		return c.JSON(fiber.Map{"data": nil})
	}
	return c.JSON(fiber.Map{"data": ad})
}

// Click counts the click and redirects to the stored destination. The id is the only thing
// the caller supplies; the destination is read from the table.
func (h *adsTrafficHandlers) Click(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ad not found")
	}
	target, err := h.ads.Click(c.Context(), id, h.visitor(c))
	if err != nil {
		if errors.Is(err, ads.ErrNotFound) || errors.Is(err, ads.ErrInvalid) {
			return fiber.NewError(fiber.StatusNotFound, "ad not found")
		}
		return err
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set("Referrer-Policy", "no-referrer")
	return c.Redirect(target, fiber.StatusFound)
}

func (h *adsTrafficHandlers) ListAds(c *fiber.Ctx) error {
	days, _ := strconv.Atoi(c.Query("days"))
	rows, err := h.ads.List(c.Context(), days)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": rows, "meta": fiber.Map{
		"placements":       ads.Placements,
		"tracking_enabled": h.traffic.Enabled(),
	}})
}

func (h *adsTrafficHandlers) CreateAd(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	var in ads.Input
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	ad, err := h.ads.Create(c.Context(), in, actor)
	if err != nil {
		return adsError(err)
	}
	log.Printf("admin_ads: user=%d created ad=%d", actor, ad.ID)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": ad})
}

func adID(c *fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "invalid ad id")
	}
	return id, nil
}

func (h *adsTrafficHandlers) UpdateAd(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	id, err := adID(c)
	if err != nil {
		return err
	}
	var in ads.Input
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	ad, err := h.ads.Update(c.Context(), id, in)
	if err != nil {
		return adsError(err)
	}
	log.Printf("admin_ads: user=%d updated ad=%d", actor, id)
	return c.JSON(fiber.Map{"data": ad})
}

type adStatusRequest struct {
	Status string `json:"status"`
}

func (h *adsTrafficHandlers) SetAdStatus(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	id, err := adID(c)
	if err != nil {
		return err
	}
	var in adStatusRequest
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.ads.SetStatus(c.Context(), id, ads.Status(in.Status)); err != nil {
		return adsError(err)
	}
	log.Printf("admin_ads: user=%d set ad=%d status=%s", actor, id, in.Status)
	return c.JSON(fiber.Map{"data": fiber.Map{"id": id, "status": in.Status}})
}

func (h *adsTrafficHandlers) TrafficSummary(c *fiber.Ctx) error {
	days, _ := strconv.Atoi(c.Query("days"))
	s, err := h.traffic.Summary(c.Context(), days)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": s})
}
