package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/payroll"
	payrollexport "github.com/securepatrol/backend/internal/payroll/export"
)

// A file that does not add up never leaves and is not recorded as an export:
// the handler has no database here, so an attempt to write the row would panic.
func TestPayrollExportRefusesAFileThatDoesNotAddUp(t *testing.T) {
	h := &Handler{Log: zerolog.Nop()}
	app := fiber.New(AppConfig(&config.Config{}, zerolog.Nop()))
	tmpl := payrollexport.Template{Format: "csv", ColumnMapping: []model.PayrollExportColumn{{OurField: "gross_rupiah", TheirColumn: "Total Kotor (Rp)"}}}
	app.Get("/", func(c *fiber.Ctx) error {
		lines := []payrollexport.PayrollLine{{PayrollLine: payroll.PayrollLine{GrossRupiah: 25_000}}}
		return h.sendPayrollExport(c, &model.Site{Timezone: "Asia/Jakarta"}, tmpl, lines, payroll.Totals{GrossRupiah: 50_000})
	})
	res, err := app.Test(httptest.NewRequest("GET", "/?period=2026-02", nil))
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Code, Column  string
		Expected, Got int64
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 500 || body.Code != "export_totals_mismatch" || body.Column != "Total Kotor (Rp)" || body.Expected != 50_000 || body.Got != 25_000 {
		t.Fatalf("%d %+v", res.StatusCode, body)
	}
	if d := res.Header.Get("Content-Disposition"); d != "" {
		t.Fatalf("a refused export is offered as a download: %s", d)
	}
}
