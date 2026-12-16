package payroll

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// Close is the result of a payroll close for one site/period: the sealed
// recap_run id and hashes, with the lines and totals the seal covers.
type Close struct {
	RunID       string
	RuleSetHash string
	TotalsHash  string
	Lines       []PayrollLine
	Totals      Totals
	Overridden  bool // Lines are an admin correction, not computed (D-135)
}

// CloseRun computes the payroll for one (site, period) and seals it to the
// site's hash chain via recap_runs. Idempotent per (site, period, rule-set
// snapshot): if a closed run already exists for the same rule-set hash, it is
// returned without a new chain entry — the seal already covers that state.
// A month an admin corrected stays as corrected: its latest override is
// returned, whatever happened to attendance or rules since (D-135).
func CloseRun(ctx context.Context, db repository.DBTX, site *model.Site, month string) (Close, error) {
	if site == nil {
		return Close{}, errors.New("CloseRun: site is required")
	}
	if site.ClientOrgID == nil {
		return Close{}, errors.New("CloseRun: site has no client")
	}
	loc := site.Location()
	from, to, err := service.MonthRange(month, loc)
	if err != nil {
		return Close{}, err
	}
	period := from.In(loc)
	periodDate := time.Date(period.Year(), period.Month(), 1, 0, 0, 0, 0, time.UTC)

	run, after, err := repository.LatestPayrollOverride(ctx, db, site.ID, periodDate)
	if err == nil {
		return overriddenClose(run, after)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return Close{}, err
	}

	rules, err := repository.ListPayrollRulesForClient(ctx, db, *site.ClientOrgID)
	if err != nil {
		return Close{}, err
	}
	ruleSet := NewRuleSet(rules, *site.ClientOrgID, site.ID, from)
	ruleHash := ruleSet.Hash()

	shifts, err := repository.RecapShifts(ctx, db, site.ID, from, to)
	if err != nil {
		return Close{}, err
	}
	holidays, err := repository.ClientHolidays(ctx, db, *site.ClientOrgID)
	if err != nil {
		return Close{}, err
	}
	lines, totals := Compute(shifts, ruleSet, NewHolidayCalendar(holidays), loc)
	totalsHash := TotalsDigest(lines, totals)

	existing, err := repository.LatestRecapRun(ctx, db, site.ID, periodDate, ruleHash)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return Close{}, err
	}
	if existing != nil && existing.ClosedAt != nil && existing.TotalsHash != nil && *existing.TotalsHash == totalsHash {
		return Close{RunID: existing.ID, RuleSetHash: ruleHash, TotalsHash: totalsHash, Lines: lines, Totals: totals}, nil
	}

	runID := uuid.NewString()
	if err := repository.CloseRecapRun(ctx, db, runID, *site.ClientOrgID, site.ID, periodDate, ruleHash, totalsHash); err != nil {
		return Close{}, fmt.Errorf("CloseRun: %w", err)
	}
	return Close{RunID: runID, RuleSetHash: ruleHash, TotalsHash: totalsHash, Lines: lines, Totals: totals}, nil
}

// TotalsDigest is sha256 of the canonicalised lines + totals: lines are sorted
// by GuardID (they already are, from Compute) and fields are marshalled in a
// fixed order via explicit structs. Replay must produce the same bytes.
func TotalsDigest(lines []PayrollLine, totals Totals) string {
	payload := struct {
		Lines  []PayrollLine `json:"lines"`
		Totals Totals        `json:"totals"`
	}{Lines: lines, Totals: totals}
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
