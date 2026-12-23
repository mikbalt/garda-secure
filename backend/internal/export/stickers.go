package export

import (
	"image/color"
	"time"

	"github.com/boombuler/barcode/qr"
)

// Sticker is one checkpoint QR sticker; Expiry is the printed validity line
// ("" = a legacy code without a window).
type Sticker struct{ Name, Payload, Expiry string }

// StickerGroup is one patrol route's stickers.
type StickerGroup struct {
	Route    string
	Stickers []Sticker
}

// Sticker grid (mm): 3 columns of 62 x 65 on A4, up to 4 rows a page. The QR
// is 34 mm wide (about 0.8 mm per module for a SP2 payload, version 6), with
// at least 4 modules of white around it.
const (
	stickerW, stickerH = 62.0, 65.0
	stickerCols        = 3
	stickerQR          = 34.0
	stickerBottom      = 283.0 // above the page footer
)

// QRStickers renders the A4 sticker sheet of a site, one block per route
// (TAQ-160, D-193). Copy is Indonesian: the stickers are read on site.
func QRStickers(site string, groups []StickerGroup, generated time.Time) ([]byte, error) {
	d := NewDoc("Stiker QR - "+site, false, generated)
	p := d.pdf
	p.SetAutoPageBreak(false, 0) // a sticker never splits; rows break pages below
	d.Heading("Stiker QR titik patroli - "+site, 13)
	d.Paragraph("Gunting di garis putus-putus dan tempel di tiap titik. Cetak ulang dan ganti stiker sebelum tanggal berlaku habis; " +
		"setelah tanggal itu scan tetap tersimpan tapi ditandai QR kedaluwarsa.")
	left, _, _, _ := p.GetMargins()
	for _, g := range groups {
		if p.GetY()+8+stickerH > stickerBottom {
			p.AddPage()
		}
		p.SetFont(family, "B", 11)
		p.CellFormat(0, 7, clean("Rute: "+g.Route), "", 1, "L", false, 0, "")
		y := p.GetY()
		for i, s := range g.Stickers {
			col := i % stickerCols
			if col == 0 && i > 0 {
				y += stickerH
			}
			if col == 0 && y+stickerH > stickerBottom {
				p.AddPage()
				y = p.GetY()
			}
			if err := d.sticker(left+float64(col)*stickerW, y, site, g.Route, s); err != nil {
				return nil, err
			}
		}
		p.SetY(y + stickerH + 2)
	}
	return d.Bytes()
}

func (d *Doc) sticker(x, y float64, site, route string, s Sticker) error {
	p := d.pdf
	p.SetDrawColor(148, 163, 184)
	p.SetLineWidth(0.2)
	p.SetDashPattern([]float64{1.5, 1.5}, 0)
	p.Rect(x, y, stickerW, stickerH, "D")
	p.SetDashPattern(nil, 0)

	// TODO(TAQ-50): real GARDA logo; until then the brand-blue wordmark box.
	p.SetFillColor(31, 56, 212)
	p.RoundedRect(x+3, y+2.5, 15, 4.5, 1, "1234", "F")
	p.SetTextColor(255, 255, 255)
	p.SetFont(family, "B", 7)
	p.SetXY(x+3, y+2.5)
	p.CellFormat(15, 4.5, "GARDA", "", 0, "C", false, 0, "")
	p.SetTextColor(0, 0, 0)

	p.SetFont(family, "B", 9)
	lines := p.SplitText(clean(s.Name), stickerW-6)
	if len(lines) > 2 {
		lines = []string{lines[0], lines[1] + "..."}
	}
	for i, l := range lines {
		p.SetXY(x+3, y+8+float64(i)*3.6)
		p.CellFormat(stickerW-6, 3.6, l, "", 0, "C", false, 0, "")
	}

	code, err := qr.Encode(s.Payload, qr.M, qr.Auto)
	if err != nil {
		return err
	}
	n := code.Bounds().Dx()
	m := stickerQR / float64(n)
	qx, qy := x+(stickerW-stickerQR)/2, y+18.5
	p.SetFillColor(0, 0, 0)
	dark := func(c, r int) bool { return code.At(c, r) == color.Black }
	for r := 0; r < n; r++ {
		for c := 0; c < n; {
			if !dark(c, r) {
				c++
				continue
			}
			run := c
			for run < n && dark(run, r) {
				run++
			}
			p.Rect(qx+float64(c)*m, qy+float64(r)*m, float64(run-c)*m, m, "F")
			c = run
		}
	}

	p.SetXY(x+2, y+56.5)
	p.SetFont(family, "B", 8)
	if s.Expiry == "" {
		p.SetTextColor(185, 28, 28)
		p.CellFormat(stickerW-4, 3.8, "Kode lama: buat ulang kode QR rute", "", 0, "C", false, 0, "")
	} else {
		p.CellFormat(stickerW-4, 3.8, clean(s.Expiry), "", 0, "C", false, 0, "")
	}
	p.SetXY(x+2, y+60.5)
	p.SetFont(family, "", 6.5)
	p.SetTextColor(100, 116, 139)
	foot := p.SplitText(clean(site+" - "+route), stickerW-4)
	p.CellFormat(stickerW-4, 3, foot[0], "", 0, "C", false, 0, "")
	p.SetTextColor(0, 0, 0)
	return nil
}
