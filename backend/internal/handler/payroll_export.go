package handler

import (
	"bytes"

	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/export"
	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/payroll"
	payrollexport "github.com/securepatrol/backend/internal/payroll/export"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// listPayrollExportTemplates returns the bundled templates and those of the
// site's client.
// GET /payroll/export-templates?site_id=
func (h *Handler) listPayrollExportTemplates(c *fiber.Ctx) error {
	site, err := h.siteFor(c, c.Query("site_id"))
	if err != nil {
		return h.fail(c, err)
	}
	templates, err := repository.ListPayrollExportTemplates(c.Context(), h.DB, site.ClientOrgID)
	if err != nil {
		return h.fail(c, err)
	}
	return c.JSON(templates)
}

// exportPayroll sends the recap of /reports/payroll/monthly as the file of a
// payroll vendor (D-136).
// GET /reports/payroll/export?site_id=&period=YYYY-MM&template_id=
func (h *Handler) exportPayroll(c *fiber.Ctx) error {
	site, recap, err := h.closedPayroll(c)
	if err != nil {
		return h.fail(c, err)
	}
	ctx := c.Context()
	tmpl, err := repository.GetPayrollExportTemplate(ctx, h.DB, c.Query("template_id"), *site.ClientOrgID)
	if err != nil {
		return h.fail(c, err)
	}
	ids := make([]string, len(recap.Lines))
	for i, l := range recap.Lines {
		ids[i] = l.GuardID
	}
	guards, err := repository.PayrollGuards(ctx, h.DB, ids)
	if err != nil {
		return h.fail(c, err)
	}
	lines := make([]payrollexport.PayrollLine, len(recap.Lines))
	for i, l := range recap.Lines {
		g := guards[l.GuardID]
		lines[i] = payrollexport.PayrollLine{PayrollLine: l, GuardName: g.Name, EmployeeID: g.EmployeeID}
	}
	return h.sendPayrollExport(c, site, *tmpl, lines, recap.Totals)
}

// sendPayrollExport renders the file and lets it out only when it adds up to
// the recap and the export is recorded.
func (h *Handler) sendPayrollExport(c *fiber.Ctx, site *model.Site, tmpl payrollexport.Template, lines []payrollexport.PayrollLine, totals payroll.Totals) error {
	from, to, err := service.MonthRange(c.Query("period"), site.Location())
	if err != nil {
		return h.fail(c, err)
	}
	month := from.In(site.Location()).Format("2006-01")
	var buf bytes.Buffer
	if err := payrollexport.Render(lines, totals, tmpl, &buf); err != nil {
		return h.fail(c, err)
	}
	diff, err := payrollexport.CompareTotals(totals, bytes.NewReader(buf.Bytes()), tmpl)
	if err != nil {
		return h.fail(c, err)
	}
	if diff != nil {
		h.Log.Error().Str("site_id", site.ID).Str("period", month).Str("template_id", tmpl.ID).Str("column", diff.Column).
			Int64("expected", diff.Expected).Int64("got", diff.Got).Msg("payroll export does not add up to the recap")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "the file does not add up to the payroll recap, so it was not sent", "code": "export_totals_mismatch",
			"column": diff.Column, "expected": diff.Expected, "got": diff.Got,
		})
	}
	// The export is recorded before it leaves: no row, no download.
	if err := repository.InsertExportAudit(c.Context(), h.DB, repository.ExportAuditNew{
		Realm: realmOf(site), SiteID: site.ID, Actor: actor(c), ActorSub: middleware.GetPrincipal(c).Subject,
		Kind: repository.ExportPayroll, From: from, To: to, Bytes: int64(buf.Len()), Result: repository.ExportOK,
		Detail: "template " + tmpl.Name, TemplateID: &tmpl.ID,
	}); err != nil {
		return h.fail(c, err)
	}
	c.Set(fiber.HeaderContentType, export.ContentType(tmpl.Format))
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="payroll-`+month+"."+tmpl.Format+`"`)
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Send(buf.Bytes())
}
