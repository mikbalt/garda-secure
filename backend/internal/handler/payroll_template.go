package handler

import (
	"slices"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/export"
	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/model"
	payrollexport "github.com/securepatrol/backend/internal/payroll/export"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// Payroll export templates of a client (D-137). The caller must see a site of
// the client; bundled templates are readable by every admin and never change.

type payrollTemplateBody struct {
	ClientID      string                      `json:"client_id"` // create only
	Name          string                      `json:"name"`
	Format        string                      `json:"format"` // create only
	ColumnMapping []model.PayrollExportColumn `json:"column_mapping"`
}

// parsePayrollTemplate reads a body and checks what both create and update set.
func parsePayrollTemplate(c *fiber.Ctx) (b payrollTemplateBody, err error) {
	if err := parse(c, &b); err != nil {
		return b, err
	}
	b.Name = strings.TrimSpace(b.Name)
	if b.Name == "" {
		return b, service.BadRequest("name_required", "name is required").WithField("name")
	}
	if err := payrollexport.CheckMapping(b.ColumnMapping); err != nil {
		return b, service.BadRequest("template_columns_invalid", "%s", err.Error()).WithField("column_mapping")
	}
	lengths := []service.Field{service.S("name", b.Name, service.MaxShortText)}
	for _, col := range b.ColumnMapping {
		lengths = append(lengths, service.S("column_mapping", col.TheirColumn, service.MaxShortText))
	}
	return b, service.CheckLengths(lengths...)
}

// getPayrollExportTemplate returns one template.
// GET /payroll/export-templates/:id
func (h *Handler) getPayrollExportTemplate(c *fiber.Ctx) error {
	t, err := h.payrollTemplateFor(c)
	if err != nil {
		return h.fail(c, err)
	}
	return c.JSON(t)
}

// createPayrollExportTemplate adds a template to a client.
// POST /payroll/export-templates
func (h *Handler) createPayrollExportTemplate(c *fiber.Ctx) error {
	b, err := parsePayrollTemplate(c)
	if err != nil {
		return h.fail(c, err)
	}
	if b.Format != export.FormatCSV && b.Format != export.FormatXLSX {
		return h.fail(c, service.BadRequest("invalid_format", "format must be csv or xlsx").WithField("format"))
	}
	clients, err := h.visibleClientIDs(c)
	if err != nil {
		return h.fail(c, err)
	}
	if !slices.Contains(clients, b.ClientID) {
		return h.fail(c, repository.ErrNotFound)
	}
	t, err := repository.InsertPayrollExportTemplate(c.Context(), h.DB, model.PayrollExportTemplate{
		ID: uuid.NewString(), ClientID: &b.ClientID, Name: b.Name, Format: b.Format, ColumnMapping: b.ColumnMapping,
	})
	if err != nil {
		return h.fail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(t)
}

// updatePayrollExportTemplate changes the name and the columns.
// PUT /payroll/export-templates/:id
func (h *Handler) updatePayrollExportTemplate(c *fiber.Ctx) error {
	cur, err := h.editablePayrollTemplate(c)
	if err != nil {
		return h.fail(c, err)
	}
	b, err := parsePayrollTemplate(c)
	if err != nil {
		return h.fail(c, err)
	}
	middleware.SetAuditBefore(c, cur)
	t, err := repository.UpdatePayrollExportTemplate(c.Context(), h.DB, cur.ID, b.Name, b.ColumnMapping)
	if err != nil {
		return h.fail(c, err)
	}
	return c.JSON(t)
}

// deletePayrollExportTemplate removes a template that was never exported with.
// DELETE /payroll/export-templates/:id
func (h *Handler) deletePayrollExportTemplate(c *fiber.Ctx) error {
	cur, err := h.editablePayrollTemplate(c)
	if err != nil {
		return h.fail(c, err)
	}
	middleware.SetAuditBefore(c, cur)
	err = repository.DeletePayrollExportTemplate(c.Context(), h.DB, cur.ID)
	if repository.IsForeignKeyViolation(err) {
		return h.fail(c, service.Conflict("template_in_use", "files were exported with this template, so the export audit still names it"))
	}
	if err != nil {
		return h.fail(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// payrollTemplateFor reads the template of the route; one of a client the
// caller does not see is a 404.
func (h *Handler) payrollTemplateFor(c *fiber.Ctx) (*model.PayrollExportTemplate, error) {
	clients, err := h.visibleClientIDs(c)
	if err != nil {
		return nil, err
	}
	return repository.GetPayrollExportTemplate(c.Context(), h.DB, c.Params("id"), clients...)
}

func (h *Handler) editablePayrollTemplate(c *fiber.Ctx) (*model.PayrollExportTemplate, error) {
	t, err := h.payrollTemplateFor(c)
	if err == nil && t.IsBundled {
		return nil, service.Forbidden("bundled_template_readonly", "a bundled template cannot be changed; clone it instead")
	}
	return t, err
}
