package handler

import (
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// GET /dashboard/sites: what needs attention at every site in the caller's
// scope (D-142). It takes no site parameter.
func (h *Handler) dashboardSites(c *fiber.Ctx) error {
	sites, err := h.visibleSites(c, false)
	if err != nil {
		return h.fail(c, err)
	}
	ids, from, to := make([]string, len(sites)), make([]time.Time, len(sites)), make([]time.Time, len(sites))
	for i, s := range sites {
		ids[i] = s.ID
		if from[i], to[i], err = service.DayRange("", s.Location()); err != nil {
			return h.fail(c, err)
		}
	}
	rows, err := repository.SitesOverview(c.Context(), h.DB, ids, from, to)
	if err != nil {
		return h.fail(c, err)
	}
	return c.JSON(rows)
}
