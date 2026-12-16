package handler

import (
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/payroll"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// POST /reports/payroll/override (TAQ-33 PR 3, D-135): an admin corrects the
// lines of a closed month. The before/after row, the new totals_hash and the
// chain entry commit together.
func (h *Handler) overridePayroll(c *fiber.Ctx) error {
	var b struct {
		RecapRunID string                `json:"recap_run_id"`
		Reason     string                `json:"reason"`
		AfterLines []payroll.PayrollLine `json:"after_lines"`
	}
	if err := parse(c, &b); err != nil {
		return h.fail(c, err)
	}
	b.Reason = strings.TrimSpace(b.Reason)
	if b.Reason == "" {
		return h.fail(c, service.BadRequest("reason_required", "a reason is required").WithField("reason"))
	}
	if err := service.CheckLengths(service.S("reason", b.Reason, service.MaxReason)); err != nil {
		return h.fail(c, err)
	}
	ctx := c.Context()
	run, err := repository.GetRecapRun(ctx, h.DB, b.RecapRunID) // a malformed id is a 404 (h.fail)
	if err != nil {
		return h.fail(c, err)
	}
	site, err := h.siteFor(c, run.SiteID)
	if err != nil {
		return h.fail(c, err)
	}
	if site.ClientOrgID == nil {
		return h.fail(c, service.BadRequest("site_without_client", "site has no client, payroll is not defined"))
	}
	period := run.PeriodMonth.Format("2006-01")
	_, end, err := service.MonthRange(period, site.Location())
	if err != nil {
		return h.fail(c, err)
	}
	if end.After(service.Now()) {
		return h.fail(c, service.Conflict("payroll_period_open", "the month has not ended yet, so it cannot be corrected"))
	}

	overrideID := uuid.NewString()
	var newHash string
	err = pgx.BeginFunc(ctx, h.DB, func(tx pgx.Tx) error {
		if err := repository.LockRecapRun(ctx, tx, run.ID); err != nil {
			return err
		}
		// Attendance or rules changed since the admin opened the report: the
		// month now closes into another run (rolled back here).
		before, err := payroll.CloseRun(ctx, tx, site, period)
		if err != nil {
			return err
		}
		if before.RunID != run.ID {
			return service.Conflict("override_totals_recompute_failed", "the payroll recap changed since it was opened; reload the report and try again")
		}
		after, err := payroll.NormalizeOverride(site.ID, before.Lines, b.AfterLines)
		if err != nil {
			return err
		}
		middleware.SetAuditBefore(c, fiber.Map{"recap_run_id": run.ID, "totals_hash": before.TotalsHash, "lines": before.Lines})
		beforeJSON, err := json.Marshal(before.Lines)
		if err != nil {
			return err
		}
		afterJSON, err := json.Marshal(after)
		if err != nil {
			return err
		}
		newHash = payroll.TotalsDigest(after, payroll.TotalsOfLines(after))
		return repository.ApplyPayrollOverride(ctx, tx, repository.PayrollOverride{
			ID: overrideID, RecapRunID: run.ID, Actor: actor(c), Reason: b.Reason,
			BeforeLines: beforeJSON, AfterLines: afterJSON,
		}, newHash)
	})
	if err != nil {
		return h.fail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"recap_run_id": run.ID, "new_totals_hash": newHash, "override_id": overrideID,
	})
}
