package handler

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/payroll"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// Payroll rule CRUD (TAQ-33 PR 1, D-133). Every call is scoped through one
// site the caller may see; the site's client owns the rule. Guard groups are
// stored verbatim (the table ships in a later PR) and only the guard_group
// scope accepts the ID.

type payrollRuleBody struct {
	SiteID       string          `json:"site_id"`
	Scope        string          `json:"scope"` // client | site | guard_group
	GuardGroupID *string         `json:"guard_group_id,omitempty"`
	RuleKind     string          `json:"rule_kind"`
	Params       json.RawMessage `json:"params"`
	ValidFrom    string          `json:"valid_from"` // YYYY-MM-DD, site-local
	ValidTo      *string         `json:"valid_to,omitempty"`
}

type payrollRuleUpdateBody struct {
	Params    json.RawMessage `json:"params"`
	ValidFrom string          `json:"valid_from"`
	ValidTo   *string         `json:"valid_to,omitempty"`
}

// listPayrollRules returns every rule of the site's client.
// GET /payroll/rules?site_id=
func (h *Handler) listPayrollRules(c *fiber.Ctx) error {
	site, err := h.siteFor(c, c.Query("site_id"))
	if err != nil {
		return h.fail(c, err)
	}
	if site.ClientOrgID == nil {
		return c.JSON([]model.PayrollRule{})
	}
	rules, err := repository.ListPayrollRulesForClient(c.Context(), h.DB, *site.ClientOrgID)
	if err != nil {
		return h.fail(c, err)
	}
	return c.JSON(rules)
}

// createPayrollRule inserts a rule under the client of a site the caller may see.
// POST /payroll/rules
func (h *Handler) createPayrollRule(c *fiber.Ctx) error {
	var b payrollRuleBody
	if err := parse(c, &b); err != nil {
		return h.fail(c, err)
	}
	site, err := h.siteFor(c, b.SiteID)
	if err != nil {
		return h.fail(c, err)
	}
	if site.ClientOrgID == nil {
		return h.fail(c, service.BadRequest("site_without_client", "the location has no client company, so payroll rules cannot be scoped to it"))
	}
	kind := payroll.RuleKind(b.RuleKind)
	if !payroll.ValidKind(b.RuleKind) {
		return h.fail(c, service.BadRequest("payroll_rule_kind", "unknown rule_kind").WithField("rule_kind"))
	}
	_, normParams, err := payroll.ParseParams(kind, b.Params)
	if err != nil {
		return h.fail(c, service.BadRequest("payroll_params", "%s", err.Error()).WithField("params"))
	}
	siteCol, groupCol, err := scopeColumns(b.Scope, site.ID, b.GuardGroupID)
	if err != nil {
		return h.fail(c, err)
	}
	validFrom, validTo, err := parseValidity(b.ValidFrom, b.ValidTo)
	if err != nil {
		return h.fail(c, err)
	}
	p := middleware.GetPrincipal(c)
	row := model.PayrollRule{
		ID:           uuid.NewString(),
		ClientID:     *site.ClientOrgID,
		SiteID:       siteCol,
		GuardGroupID: groupCol,
		RuleKind:     b.RuleKind,
		Params:       normParams,
		ValidFrom:    validFrom,
		ValidTo:      validTo,
		CreatedBy:    p.Realm + "/" + p.Actor(),
	}
	out, err := repository.InsertPayrollRule(c.Context(), h.DB, row)
	if err != nil {
		return h.fail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(out)
}

// updatePayrollRule changes params and validity; scope and kind stay.
// PUT /payroll/rules/:id
func (h *Handler) updatePayrollRule(c *fiber.Ctx) error {
	cur, err := h.loadRuleForCaller(c, c.Params("id"))
	if err != nil {
		return h.fail(c, err)
	}
	var b payrollRuleUpdateBody
	if err := parse(c, &b); err != nil {
		return h.fail(c, err)
	}
	_, normParams, err := payroll.ParseParams(payroll.RuleKind(cur.RuleKind), b.Params)
	if err != nil {
		return h.fail(c, service.BadRequest("payroll_params", "%s", err.Error()).WithField("params"))
	}
	validFrom, validTo, err := parseValidity(b.ValidFrom, b.ValidTo)
	if err != nil {
		return h.fail(c, err)
	}
	middleware.SetAuditBefore(c, cur)
	out, err := repository.UpdatePayrollRule(c.Context(), h.DB, cur.ID, normParams, validFrom, validTo)
	if err != nil {
		return h.fail(c, err)
	}
	return c.JSON(out)
}

// deletePayrollRule removes a rule.
// DELETE /payroll/rules/:id
func (h *Handler) deletePayrollRule(c *fiber.Ctx) error {
	cur, err := h.loadRuleForCaller(c, c.Params("id"))
	if err != nil {
		return h.fail(c, err)
	}
	middleware.SetAuditBefore(c, cur)
	if err := repository.DeletePayrollRule(c.Context(), h.DB, cur.ID); err != nil {
		return h.fail(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// loadRuleForCaller reads a rule and verifies the caller may see one site of
// its client (foreign clients look like a 404).
func (h *Handler) loadRuleForCaller(c *fiber.Ctx, id string) (*model.PayrollRule, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, repository.ErrNotFound
	}
	r, err := repository.GetPayrollRule(c.Context(), h.DB, id)
	if err != nil {
		return nil, err
	}
	// scopeOf gates by site; borrow the rule's stored site when set, otherwise
	// resolve any active site of the client the caller may see.
	if r.SiteID != nil {
		if _, err := h.siteFor(c, *r.SiteID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return nil, repository.ErrNotFound
			}
			return nil, err
		}
		return r, nil
	}
	clients, err := h.visibleClientIDs(c)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(clients, r.ClientID) {
		return nil, repository.ErrNotFound
	}
	return r, nil
}

// visibleClientIDs lists the clients of the sites the caller may see.
func (h *Handler) visibleClientIDs(c *fiber.Ctx) ([]string, error) {
	sites, err := h.visibleSites(c, true)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, s := range sites {
		if s.ClientOrgID != nil {
			ids = append(ids, *s.ClientOrgID)
		}
	}
	return ids, nil
}

func scopeColumns(scope, siteID string, groupID *string) (*string, *string, error) {
	switch scope {
	case "client", "":
		return nil, nil, nil
	case "site":
		s := siteID
		return &s, nil, nil
	case "guard_group":
		if groupID == nil || *groupID == "" {
			return nil, nil, service.BadRequest("payroll_group_required", "guard_group_id is required when scope is guard_group").WithField("guard_group_id")
		}
		if _, err := uuid.Parse(*groupID); err != nil {
			return nil, nil, service.BadRequest("payroll_group_required", "guard_group_id must be a UUID").WithField("guard_group_id")
		}
		return nil, groupID, nil
	}
	return nil, nil, service.BadRequest("payroll_scope", "scope must be client, site or guard_group").WithField("scope")
}

func parseValidity(from string, to *string) (time.Time, *time.Time, error) {
	if from == "" {
		return time.Time{}, nil, service.BadRequest("payroll_valid_from", "valid_from is required (YYYY-MM-DD)").WithField("valid_from")
	}
	f, err := time.Parse("2006-01-02", from)
	if err != nil {
		return time.Time{}, nil, service.BadRequest("payroll_valid_from", "valid_from must be YYYY-MM-DD").WithField("valid_from")
	}
	if to == nil || *to == "" {
		return f, nil, nil
	}
	tt, err := time.Parse("2006-01-02", *to)
	if err != nil {
		return time.Time{}, nil, service.BadRequest("payroll_valid_to", "valid_to must be YYYY-MM-DD").WithField("valid_to")
	}
	if tt.Before(f) {
		return time.Time{}, nil, service.BadRequest("payroll_valid_to", "valid_to must be on or after valid_from").WithField("valid_to")
	}
	return f, &tt, nil
}
