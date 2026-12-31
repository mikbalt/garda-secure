package pairing

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParseCodeNormalises(t *testing.T) {
	want, err := ParseCode("ABCDE-FGH01")
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"abcde-fgh01", "ABCDEFGH01", " abcde fghOl ", "ABCDE-FGHoI", "abcde--fgh-01"} {
		got, err := ParseCode(in)
		if err != nil || got != want {
			t.Errorf("ParseCode(%q) = %v, %v", in, got.Display(), err)
		}
	}
	if want.Display() != "ABCDE-FGH01" {
		t.Fatalf("Display = %q", want.Display())
	}
	for _, bad := range []string{"", "ABCDE-FGH0", "ABCDE-FGH012", "ABCDE-FGHU1", "ABCDE-FGH0!", "ÄBCDE-FGH01"} {
		if _, err := ParseCode(bad); err == nil {
			t.Errorf("ParseCode(%q) accepted", bad)
		}
	}
}

func TestNewCodeIsRandomAndParses(t *testing.T) {
	seen := map[Code]bool{}
	for range 200 {
		c := NewCode()
		back, err := ParseCode(c.Display())
		if err != nil || back != c {
			t.Fatalf("NewCode %q does not round-trip: %v", c.Display(), err)
		}
		if seen[c] {
			t.Fatal("NewCode repeated a code")
		}
		seen[c] = true
	}
}

func TestSecretsAreRedacted(t *testing.T) {
	c := NewCode()
	id, err := ParseInstallID("0123456789abcdef0123456789ABCDEF")
	if err != nil {
		t.Fatal(err)
	}
	j, _ := json.Marshal(map[string]any{"c": c, "i": id})
	for _, s := range []string{c.String(), fmt.Sprintf("%v %+v %#v %s", c, c, c, c), id.String(), fmt.Sprintf("%v %#v", id, id), string(j)} {
		if strings.Contains(s, c.Display()) || strings.Contains(s, c.raw) || strings.Contains(strings.ToLower(s), "0123456789abcdef") {
			t.Errorf("secret leaked: %s", s)
		}
	}
	if c.URL("https://sp.test") != "https://sp.test/pair/"+c.Display() {
		t.Fatalf("URL = %s", c.URL("https://sp.test"))
	}
}

func TestParseInstallIDAndLabel(t *testing.T) {
	for _, bad := range []string{"", "abc", "0123456789abcdef0123456789abcdeg", "0123456789abcdef0123456789abcdef00"} {
		if _, err := ParseInstallID(bad); err == nil {
			t.Errorf("ParseInstallID(%q) accepted", bad)
		}
	}
	for _, ok := range []string{"Samsung SM-T220", "Lenovo Tab M10 (TB-X505F)", strings.Repeat("é", 60)} {
		if _, err := ParseLabel(ok); err != nil {
			t.Errorf("ParseLabel(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"", "  ", strings.Repeat("x", 61), "a\nb", "a\u202eb", "\x00"} {
		if _, err := ParseLabel(bad); err == nil {
			t.Errorf("ParseLabel(%q) accepted", bad)
		}
	}
}

// The derived states of Token.StateAt (D-194: time-based states are not stored).
func TestTokenStateAt(t *testing.T) {
	t0 := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	open := Token{ExpiresAt: t0.Add(TTL)}
	scanned := Token{ExpiresAt: t0.Add(TTL), ScannedAt: &t0, Label: "Tab"}
	approvedAt := t0.Add(time.Minute)
	approved := scanned
	approved.ApprovedAt = &approvedAt
	denied := scanned
	denied.DeniedAt = &approvedAt
	cancelled := open
	cancelled.CancelledAt = &t0
	for _, c := range []struct {
		tok  Token
		at   time.Time
		want string
	}{
		{open, t0, "open"},
		{open, t0.Add(TTL - time.Nanosecond), "open"},
		{open, t0.Add(TTL), "expired"},
		{cancelled, t0, "cancelled"},
		{scanned, t0.Add(ApprovalWindow - time.Nanosecond), "scanned"},
		{scanned, t0.Add(ApprovalWindow), "approval_expired"},
		{scanned, t0.Add(TTL + time.Hour), "approval_expired"},
		{approved, t0.Add(time.Hour), "approved"},
		{denied, t0.Add(time.Hour), "denied"},
	} {
		if got := StateName(c.tok.StateAt(c.at)); got != c.want {
			t.Errorf("%+v at %v = %s, want %s", c.tok, c.at.Sub(t0), got, c.want)
		}
	}
}
