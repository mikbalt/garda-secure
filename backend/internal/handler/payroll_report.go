package handler

import (
	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/payroll"
	"github.com/securepatrol/backend/internal/service"
)

// GET /reports/payroll/monthly?site_id=&period=YYYY-MM (TAQ-33 PR 2, D-134).
// Deviation from task text: path takes site_id rather than client_id because
// chain_append is per-site, scorecard.Collect is per-site, and this mirrors
// /reports/attendance/monthly. The architect brief governs (see §3).
func (h *Handler) reportPayrollMonthly(c *fiber.Ctx) error {
	site, recap, err := h.closedPayroll(c)
	if err != nil {
		return h.fail(c, err)
	}
	return c.JSON(fiber.Map{
		"site_id":       site.ID,
		"period":        c.Query("period"),
		"lines":         recap.Lines,
		"totals":        recap.Totals,
		"recap_run_id":  recap.RunID,
		"rule_set_hash": recap.RuleSetHash,
		"overridden":    recap.Overridden,
	})
}

// closedPayroll is the recap the caller asked for with site_id and period: the
// admin's correction when the month has one, else computed and sealed.
func (h *Handler) closedPayroll(c *fiber.Ctx) (*model.Site, payroll.Close, error) {
	site, err := h.siteFor(c, c.Query("site_id"))
	if err != nil {
		return nil, payroll.Close{}, err
	}
	if site.ClientOrgID == nil {
		return nil, payroll.Close{}, service.BadRequest("site_without_client", "site has no client, payroll is not defined")
	}
	recap, err := payroll.CloseRun(c.Context(), h.DB, site, c.Query("period"))
	return site, recap, err
}
