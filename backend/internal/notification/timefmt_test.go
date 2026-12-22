package notification

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/model"
)

// TAQ-147: the Indonesian SOS text said "pada 22 Dec 18:37:02".
func TestFormatTimeUsesSiteLanguage(t *testing.T) {
	at := time.Date(2026, 12, 22, 11, 37, 2, 0, time.UTC) // 18:37 in Asia/Jakarta
	cfg := func(lang string) []byte { b, _ := json.Marshal(map[string]string{"language": lang}); return b }
	id := &model.Site{Timezone: "Asia/Jakarta"}
	en := &model.Site{Timezone: "Asia/Jakarta", ConfigJSON: cfg("en")}
	for _, c := range []struct{ got, want string }{
		{FormatDateTime(at, id), "22 Desember 2026 pukul 18.37"},
		{FormatDate(at, id), "22 Desember 2026"},
		{FormatClock(at, id), "18.37"},
		{FormatDate(time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC), id), "05 Maret 2026"},
		{FormatDateTime(at, en), "22 December 2026 18:37"},
		{FormatClock(at, en), "18:37"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	_, body := Render(EventSOS, "id", map[string]string{"guard": "Budi", "time": FormatDateTime(at, id)})
	if want := "pada 22 Desember 2026 pukul 18.37."; !strings.Contains(body, want) {
		t.Errorf("SOS body %q lacks %q", body, want)
	}
}
