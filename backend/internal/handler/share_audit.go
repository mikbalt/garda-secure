package handler

import (
	"slices"

	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// sharedReports are the web report pages with a file to share.
var sharedReports = []string{"daily", "monthly", "patrol", "compliance", "incidents", "kpi", "proofpack", "payroll"}

// auditShare records that the caller is handing a report file to WhatsApp
// (D-138). The browser does the sharing; this only writes the audit row.
// POST /reports/share-audit {site_id, report, from, to}
func (h *Handler) auditShare(c *fiber.Ctx) error {
	var b struct {
		SiteID string `json:"site_id"`
		Report string `json:"report"`
		From   string `json:"from"`
		To     string `json:"to"`
	}
	if err := parse(c, &b); err != nil {
		return h.fail(c, err)
	}
	site, err := h.siteFor(c, b.SiteID)
	if err != nil {
		return h.fail(c, err)
	}
	if !slices.Contains(sharedReports, b.Report) {
		return h.fail(c, service.BadRequest("invalid_report", "unknown report"))
	}
	// DateRange reads an empty date as today, which would record a wrong period.
	if b.From == "" || b.To == "" {
		return h.fail(c, service.BadRequest("invalid_date", "from and to are required (YYYY-MM-DD)"))
	}
	from, to, err := service.DateRange(b.From, b.To, site.Location(), 366)
	if err != nil {
		return h.fail(c, err)
	}
	if err := h.auditExport(c, site, repository.ExportShareWhatsApp, from, to, 0, repository.ExportOK, "", "report "+b.Report); err != nil {
		return h.fail(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
