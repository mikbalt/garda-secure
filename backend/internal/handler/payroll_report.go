package handler

import (
	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/payroll"
	"github.com/securepatrol/backend/internal/service"
)

// GET /reports/payroll/monthly?site_id=&period=YYYY-MM (TAQ-33 PR 2, D-134).
// Deviation from task text: path takes site_id rather than client_id because
// chain_append is per-site, scorecard.Collect is per-site, and this mirrors
// /reports/attendance/monthly. The architect brief governs (see §3).
func (h *Handler) reportPayrollMonthly(c *fiber.Ctx) error {
	site, err := h.siteFor(c, c.Query("site_id"))
	if err != nil {
		return h.fail(c, err)
	}
	if site.ClientOrgID == nil {
		return h.fail(c, service.BadRequest("site_without_client", "site has no client, payroll is not defined"))
	}
	period := c.Query("period")
	loc := site.Location()
	if _, _, err := service.MonthRange(period, loc); err != nil {
		return h.fail(c, err)
	}
	close, err := payroll.CloseRun(c.Context(), h.DB, site, period)
	if err != nil {
		return h.fail(c, err)
	}
	return c.JSON(fiber.Map{
		"site_id":       site.ID,
		"period":        period,
		"lines":         close.Lines,
		"totals":        close.Totals,
		"recap_run_id":  close.RunID,
		"rule_set_hash": close.RuleSetHash,
		"overridden":    close.Overridden,
	})
}
