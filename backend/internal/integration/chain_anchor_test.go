//go:build integration

package integration

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/chainproof"
	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/notification"
	"github.com/securepatrol/backend/internal/service"
	"github.com/securepatrol/backend/internal/signer"
)

// The daily anchor (TAQ-22, D-128), end to end: job -> notifier.Stage ->
// notification_log -> the worker's SMTP channel -> a local SMTP catcher ->
// garda-verify. The WhatsApp channel is covered by a staging-only check
// (notification_log row), as the integration harness has no WA catcher.

// smtpCatcher is a minimal SMTP server on the loopback interface.
type smtpCatcher struct {
	ln   net.Listener
	mu   sync.Mutex
	down bool
	got  []caught
}

type caught struct{ to, raw string }

func newCatcher(t *testing.T) *smtpCatcher {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := &smtpCatcher{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go c.serve(conn)
		}
	}()
	return c
}

func (c *smtpCatcher) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	r := textproto.NewReader(bufio.NewReader(conn))
	say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
	c.mu.Lock()
	down := c.down
	c.mu.Unlock()
	if down {
		say("421 mail is down")
		return
	}
	say("220 catcher")
	var to string
	for {
		line, err := r.ReadLine()
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(line); {
		case strings.HasPrefix(cmd, "RCPT TO:"):
			to = strings.Trim(line[len("RCPT TO:"):], " <>")
			say("250 ok")
		case cmd == "DATA":
			say("354 go on")
			raw, err := r.ReadDotBytes()
			if err != nil {
				return
			}
			c.mu.Lock()
			c.got = append(c.got, caught{to, string(raw)})
			c.mu.Unlock()
			say("250 accepted")
		case cmd == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (c *smtpCatcher) setDown(down bool) {
	c.mu.Lock()
	c.down = down
	c.mu.Unlock()
}

func (c *smtpCatcher) mails(to string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, m := range c.got {
		if m.to == to {
			out = append(out, m.raw)
		}
	}
	return out
}

type anchorEnv struct {
	*env
	smtp   *smtpCatcher
	signer *signer.Signer
	pin    string
	logs   lockedBuffer // what the notification worker wrote to the application log
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func newAnchorEnv(t *testing.T, opts ...func(*config.Config)) *anchorEnv {
	t.Helper()
	smtp := newCatcher(t)
	host, port, _ := net.SplitHostPort(smtp.ln.Addr().String())
	e := newEnv(t, append([]func(*config.Config){func(c *config.Config) {
		c.SMTPHost, c.SMTPPort, c.SMTPFrom = host, port, "GARDA <garda@example.test>"
	}}, opts...)...)
	for _, q := range []string{
		`DELETE FROM system_settings WHERE value ? 'smtp'`,
		`DELETE FROM notification_log WHERE status = 'queued'`,
		`DELETE FROM notification_rules WHERE event_type = 'chain_anchor'`,
	} {
		if _, err := e.pool.Exec(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	s, key := newSigner(t)
	return &anchorEnv{env: e, smtp: smtp, signer: s, pin: pubID(key)}
}

// site makes a site with a signed chain and the given e-mail anchor recipients.
func (a *anchorEnv) site(name, realm, tz string, recipients ...string) chainSite {
	a.t.Helper()
	s, _ := seedChain(a.t, a.pool, name)
	a.exec(`UPDATE sites SET keycloak_realm = $2, timezone = $3, config_json = '{"language":"en"}' WHERE id = $1`, s.site, realm, tz)
	if _, err := a.signer.SignSite(context.Background(), s.site, signer.ReasonHourly); err != nil {
		a.t.Fatal(err)
	}
	for _, r := range recipients {
		a.rule(s.site, "email", r)
	}
	return s
}

func (a *anchorEnv) exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.pool.Exec(context.Background(), sql, args...); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
}

func (a *anchorEnv) rule(site, channel, recipient string) {
	a.exec(`INSERT INTO notification_rules (site_id, event_type, channel, recipient) VALUES ($1, 'chain_anchor', $2, $3)`, site, channel, recipient)
}

// run is the scheduled job at a given moment.
func (a *anchorEnv) run(at time.Time) {
	a.t.Helper()
	old := service.Now
	service.Now = func() time.Time { return at.UTC() }
	defer func() { service.Now = old }()
	if err := a.sched.SendAnchors(context.Background()); err != nil {
		a.t.Fatal(err)
	}
}

// deliver runs the notification worker until nothing is due.
func (a *anchorEnv) deliver() {
	a.t.Helper()
	w := notification.NewWorker(a.pool, nil, a.settings, a.notifier, 2, zerolog.New(&a.logs))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(30 * time.Second)
	for a.count(`SELECT count(*) FROM notification_log WHERE status = 'queued' AND next_attempt_at <= now()`) > 0 {
		if time.Now().After(deadline) {
			a.t.Fatal("deliveries still due after 30 s")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// tomorrowAt is a moment of the next local day, after every head of the test was signed.
func tomorrowAt(t *testing.T, tz string, hour, minute int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(tz)
	if err != nil {
		t.Fatal(err)
	}
	n := time.Now().In(loc).AddDate(0, 0, 1)
	return time.Date(n.Year(), n.Month(), n.Day(), hour, minute, 0, 0, loc)
}

func parsed(t *testing.T, raw string) (subject string, anchor chainproof.Head) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	as, err := chainproof.ParseAnchors([]byte(raw))
	if err != nil || len(as) != 1 {
		t.Fatalf("anchors in mail: %v %v\n%s", as, err, raw)
	}
	return m.Header.Get("Subject"), as[0]
}

func TestAnchorMailVerifiesAgainstALaterBundle(t *testing.T) {
	a := newAnchorEnv(t)
	site := a.site("Anchor Gate", realm1, "Asia/Jakarta")
	admin := a.web(realm1, "anchor-admin", "admin")
	rule := func(channel, recipient string) resp {
		return a.do("POST", "/api/v1/notifications/rules", admin, "", map[string]any{
			"site_id": site.site, "event_type": "chain_anchor", "channel": channel, "recipient": recipient})
	}
	// Both channels are accepted; the 400 anchor_email_only gate is gone.
	a.expect(rule("email", "client@example.test"), 201, "e-mail rule")
	a.expect(rule("whatsapp", "081234567890"), 201, "whatsapp rule")

	at := tomorrowAt(t, "Asia/Jakarta", 6, 30)
	a.run(at)
	// Both channels have a queued row before the worker runs.
	if n := a.count(`SELECT count(*) FROM notification_log WHERE site_id = $1 AND event_type = 'chain_anchor' AND channel = 'whatsapp' AND status = 'queued'`, site.site); n != 1 {
		t.Fatalf("whatsapp staged rows = %d, want 1", n)
	}
	// Short-circuit the WA row so deliver() only ships the email (no live WA endpoint).
	a.exec(`UPDATE notification_log SET status = 'failed', last_error = 'no live whatsapp in integration env'
		WHERE site_id = $1 AND channel = 'whatsapp'`, site.site)
	a.deliver()
	mails := a.smtp.mails("client@example.test")
	if len(mails) != 1 {
		t.Fatalf("mails = %d, want 1", len(mails))
	}
	subject, anchor := parsed(t, mails[0])
	if !strings.Contains(subject, "Anchor Gate") || !strings.Contains(subject, at.Format("2006-01-02")) {
		t.Fatalf("subject %q", subject)
	}
	var hash string
	if err := a.pool.QueryRow(context.Background(), `SELECT encode(last_hash, 'hex') FROM record_chain_heads WHERE site_id = $1`, site.site).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if anchor.SiteID != site.site || anchor.Seq != 3 || anchor.EntryHash != hash || anchor.KeyID != a.pin || anchor.SignedAt == "" {
		t.Fatalf("anchor = %+v", anchor)
	}

	// Later: more records, an export, and the real garda-verify binary.
	site.scan(t, a.pool)
	if _, err := a.signer.SignSite(context.Background(), site.site, signer.ReasonHourly); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	today := time.Now().In(mustZone(t, "Asia/Jakarta")).Format("2006-01-02")
	bundle := a.expect(a.do("GET", "/api/v1/sites/"+site.site+"/chain/export?from="+today+"&to="+today, admin, "", nil), 200, "export")
	files := map[string][]byte{"bundle.zip": bundle.raw, "anchor.eml": []byte(mails[0])}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "garda-verify")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/garda-verify").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	verify := func() (int, string) {
		cmd := exec.Command(bin, "--pin", a.pin, "--no-range-check", "--anchor", filepath.Join(dir, "anchor.eml"), filepath.Join(dir, "bundle.zip"))
		out, _ := cmd.CombinedOutput()
		return cmd.ProcessState.ExitCode(), string(out)
	}
	if code, out := verify(); code != 0 || !strings.Contains(out, "Anchor       seq 3") || !strings.Contains(out, ": MATCH") {
		t.Fatalf("garda-verify: %d\n%s", code, out)
	}
}

func mustZone(t *testing.T, tz string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(tz)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// The chain_anchor WA row carries the short body, the normalized phone and
// the delivery dedupe key the pipeline uses for every other event.
func TestAnchorWhatsAppRowShape(t *testing.T) {
	a := newAnchorEnv(t)
	site := a.site("WA Gate", realm1, "Asia/Jakarta")
	a.rule(site.site, "whatsapp", "+6281234567890")
	at := tomorrowAt(t, "Asia/Jakarta", 7, 0)
	a.run(at)
	date := at.Format("2006-01-02")
	var channel, recipient, body, dedupe string
	err := a.pool.QueryRow(context.Background(),
		`SELECT channel, recipient, body, dedupe_key FROM notification_log
		 WHERE site_id = $1 AND event_type = 'chain_anchor' AND channel = 'whatsapp'`, site.site,
	).Scan(&channel, &recipient, &body, &dedupe)
	if err != nil {
		t.Fatal(err)
	}
	if recipient != "+6281234567890" {
		t.Fatalf("recipient = %q", recipient)
	}
	for _, want := range []string{"WA Gate", date, "garda-verify"} {
		if !strings.Contains(body, want) {
			t.Fatalf("WA body is missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "-----BEGIN GARDA ANCHOR-----") {
		t.Fatalf("WA body still carries the e-mail AnchorBlock:\n%s", body)
	}
	if !strings.Contains(dedupe, "anchor:"+site.site+":"+date) {
		t.Fatalf("dedupe key = %q", dedupe)
	}
}

// From 06:00 site time, once per site, local day and recipient, also after a
// restart; a day without new records still gets its anchor.
func TestAnchorOncePerSiteDayAndRecipient(t *testing.T) {
	a := newAnchorEnv(t)
	west := a.site("West", realm1, "Asia/Jakarta", "w@example.test", "w2@example.test") // UTC+7
	east := a.site("East", realm1, "Asia/Jayapura", "e@example.test")                   // UTC+9
	empty := chainSeed(t, a.pool, "No records")
	a.exec(`UPDATE sites SET keycloak_realm = $2 WHERE id = $1`, empty.site, realm1)
	a.rule(empty.site, "email", "empty@example.test")
	queued := func(site string) int {
		return a.count(`SELECT count(*) FROM notification_log WHERE site_id = $1 AND event_type = 'chain_anchor'`, site)
	}

	// 05:30 in Jakarta is 07:30 in Jayapura.
	a.run(tomorrowAt(t, "Asia/Jakarta", 5, 30))
	if queued(west.site) != 0 || queued(east.site) != 1 {
		t.Fatalf("05:30 WIB: west %d east %d", queued(west.site), queued(east.site))
	}
	a.run(tomorrowAt(t, "Asia/Jakarta", 6, 0))
	a.run(tomorrowAt(t, "Asia/Jakarta", 6, 10))
	a.deliver()
	a.run(tomorrowAt(t, "Asia/Jakarta", 15, 0)) // a restarted worker runs the job again
	a.deliver()
	if queued(west.site) != 2 || queued(east.site) != 1 || queued(empty.site) != 0 {
		t.Fatalf("same day: west %d east %d empty %d", queued(west.site), queued(east.site), queued(empty.site))
	}
	for _, r := range []string{"w@example.test", "w2@example.test", "e@example.test"} {
		if n := len(a.smtp.mails(r)); n != 1 {
			t.Fatalf("%s got %d mails", r, n)
		}
	}
	// The next day, nothing new recorded: the same head again.
	a.run(tomorrowAt(t, "Asia/Jakarta", 9, 0).AddDate(0, 0, 1))
	a.deliver()
	m := a.smtp.mails("w@example.test")
	if len(m) != 2 {
		t.Fatalf("second day: %d mails", len(m))
	}
	_, first := parsed(t, m[0])
	_, second := parsed(t, m[1])
	if first != second {
		t.Fatalf("unchanged chain, different anchors: %+v %+v", first, second)
	}
}

// Deactivated sites are not iterated by the scheduler; removing the rule
// before the worker runs cancels the staged row.
func TestAnchorScope(t *testing.T) {
	a := newAnchorEnv(t)
	one := a.site("Client One", realm1, "Asia/Jakarta", "one@example.test")
	two := a.site("Client Two", realm2, "Asia/Jakarta", "two@example.test")
	off := a.site("Closed site", realm1, "Asia/Jakarta", "off@example.test")
	a.exec(`UPDATE sites SET active = false WHERE id = $1`, off.site)

	a.run(tomorrowAt(t, "Asia/Jakarta", 7, 0))
	a.deliver()

	for r, site := range map[string]chainSite{"one@example.test": one, "two@example.test": two} {
		m := a.smtp.mails(r)
		if len(m) != 1 {
			t.Fatalf("%s got %d mails", r, len(m))
		}
		if _, h := parsed(t, m[0]); h.SiteID != site.site {
			t.Fatalf("%s got the anchor of %s", r, h.SiteID)
		}
	}
	if n := len(a.smtp.mails("off@example.test")); n != 0 {
		t.Fatalf("off@example.test got %d mails, want none", n)
	}
}

// Mail down: the ordinary normal-lane retry schedule applies (TAQ-7 pipeline).
func TestAnchorRetriesWhileMailIsDown(t *testing.T) {
	a := newAnchorEnv(t)
	site := a.site("Offline mail", realm1, "Asia/Jakarta", "r@example.test")
	a.smtp.setDown(true)
	a.run(tomorrowAt(t, "Asia/Jakarta", 7, 0))
	a.deliver()
	if n := a.count(`SELECT count(*) FROM notification_log WHERE site_id = $1 AND status = 'queued' AND attempts >= 1`, site.site); n != 1 {
		t.Fatalf("not retrying while down")
	}
	a.smtp.setDown(false)
	a.exec(`UPDATE notification_log SET next_attempt_at = now() WHERE site_id = $1 AND status = 'queued'`, site.site)
	a.deliver()
	if len(a.smtp.mails("r@example.test")) != 1 {
		t.Fatal("not delivered after mail came back")
	}
}

// A signed head whose entry was removed or replaced is e-mailed with a warning.
func TestAnchorMailWarnsWhenTheChainLostTheHead(t *testing.T) {
	a := newAnchorEnv(t)
	short := a.site("Shortened", realm1, "Asia/Jakarta", "short@example.test")
	emptied := a.site("Emptied", realm1, "Asia/Jakarta", "empty@example.test")
	dropNewestEntry(t, a.pool, short.site)
	for _, q := range []string{
		`ALTER TABLE record_chain_heads DISABLE TRIGGER USER`, `ALTER TABLE record_chain DISABLE TRIGGER USER`,
	} {
		a.exec(q)
	}
	a.exec(`DELETE FROM record_chain_heads WHERE site_id = $1`, emptied.site)
	a.exec(`DELETE FROM record_chain WHERE site_id = $1`, emptied.site)
	a.exec(`ALTER TABLE record_chain_heads ENABLE TRIGGER USER`)
	a.exec(`ALTER TABLE record_chain ENABLE TRIGGER USER`)

	a.run(tomorrowAt(t, "Asia/Jakarta", 7, 0))
	a.deliver()
	for _, r := range []string{"short@example.test", "empty@example.test"} {
		m := a.smtp.mails(r)
		if len(m) != 1 || !strings.Contains(m[0], "WARNING") || strings.Contains(m[0], "is covered") {
			t.Fatalf("%s: %q", r, m)
		}
	}
}

var printedAnchorCommand = regexp.MustCompile(`(?m)^garda-verify (.*) --anchor email\.eml bundle\.zip\r?$`)

// What the client keeps is the e-mail: the date it names gets the right export,
// and its command runs.
func TestAnchorMailInstructionsAndExpectedRange(t *testing.T) {
	a := newAnchorEnv(t)
	admin := a.web(realm1, "anchor-instr", "admin")
	zone := mustZone(t, "Asia/Jakarta")
	today := time.Now().In(zone).Format("2006-01-02")
	dir := t.TempDir()
	bin := filepath.Join(dir, "garda-verify")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/garda-verify").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	check := func(site chainSite, mailRaw string, args ...string) (int, string) {
		t.Helper()
		bundle := a.expect(a.do("GET", "/api/v1/sites/"+site.site+"/chain/export?from="+today+"&to="+today, admin, "", nil), 200, "export")
		for name, data := range map[string][]byte{"bundle.zip": bundle.raw, "email.eml": []byte(mailRaw)} {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(bin, append(append([]string{"--pin", a.pin}, args...), "--anchor", "email.eml", "bundle.zip")...)
		cmd.Dir = dir
		out, _ := cmd.CombinedOutput()
		return cmd.ProcessState.ExitCode(), string(out)
	}
	send := func(recipient string, days int) string {
		t.Helper()
		a.run(tomorrowAt(t, "Asia/Jakarta", 7, 0).AddDate(0, 0, days))
		a.deliver()
		m := a.smtp.mails(recipient)
		if len(m) == 0 {
			t.Fatalf("no mail to %s", recipient)
		}
		return m[len(m)-1]
	}

	quiet := a.site("Quiet", realm1, "Asia/Jakarta", "quiet@example.test")
	raw := send("quiet@example.test", 3)
	if !strings.Contains(raw, "includes "+today) {
		t.Fatalf("the mail does not name the day of the anchored record (%s):\n%s", today, raw)
	}
	printed := printedAnchorCommand.FindStringSubmatch(raw)
	if printed == nil || !strings.Contains(printed[1], "--pin <") {
		t.Fatalf("no command in the mail:\n%s", raw)
	}
	flags := strings.Fields(printed[1][strings.Index(printed[1], ">")+1:])
	if code, out := check(quiet, raw, flags...); code != 0 || !strings.Contains(out, ": MATCH") {
		t.Fatalf("printed command %v: %d\n%s", flags, code, out)
	}
	if code, out := check(quiet, raw, "--expect-from", today, "--expect-to", today); code != chainproof.CodeRange || !strings.Contains(out, ": MATCH") {
		t.Fatalf("quiet site with an expected range: %d\n%s", code, out)
	}

	closed, _ := seedChain(t, a.pool, "Closed day")
	a.exec(`UPDATE sites SET keycloak_realm = $2, timezone = 'Asia/Jakarta', config_json = '{"language":"id"}' WHERE id = $1`, closed.site, realm1)
	signAt(t, a.signer, closed.site, tomorrowAt(t, "Asia/Jakarta", 0, 10))
	a.rule(closed.site, "email", "closed@example.test")
	raw = send("closed@example.test", 0)
	if !strings.Contains(raw, "mencakup tanggal "+today) {
		t.Fatalf("Indonesian mail does not name %s:\n%s", today, raw)
	}
	if code, out := check(closed, raw, "--expect-from", today, "--expect-to", today); code != 0 || !strings.Contains(out, "RESULT: VALID\n") || !strings.Contains(out, ": MATCH") {
		t.Fatalf("documented command: %d\n%s", code, out)
	}
}

func backdateChain(t *testing.T, a *anchorEnv, site string, at time.Time) {
	t.Helper()
	a.exec(`ALTER TABLE record_chain DISABLE TRIGGER USER`)
	a.exec(`ALTER TABLE record_chain_heads DISABLE TRIGGER USER`)
	a.exec(`UPDATE record_chain SET created_at = $2, entry_hash = chain_entry_hash(site_id, seq, kind, record_id,
		record_hash, prev_hash, hash_version, origin, $2) WHERE site_id = $1 AND seq = 1`, site, at)
	a.exec(`UPDATE record_chain_heads h SET last_hash = c.entry_hash FROM record_chain c
		WHERE h.site_id = $1 AND c.site_id = h.site_id AND c.seq = h.last_seq`, site)
	a.exec(`ALTER TABLE record_chain ENABLE TRIGGER USER`)
	a.exec(`ALTER TABLE record_chain_heads ENABLE TRIGGER USER`)
}

// An older rewrite needs an export that reaches back; the e-mail says so.
func TestAnchorOlderRewriteNeedsAnExportReachingBack(t *testing.T) {
	a := newAnchorEnv(t)
	admin := a.web(realm1, "anchor-old", "admin")
	zone := mustZone(t, "Asia/Jakarta")
	now := time.Now().In(zone)
	today, old := now.Format("2006-01-02"), now.AddDate(0, 0, -10).Format("2006-01-02")
	dir := t.TempDir()
	bin := filepath.Join(dir, "garda-verify")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/garda-verify").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	s := chainSeed(t, a.pool, "Old records")
	a.exec(`UPDATE sites SET keycloak_realm = $2, timezone = 'Asia/Jakarta', config_json = '{"language":"en"}' WHERE id = $1`, s.site, realm1)
	incident := s.incident(t, a.pool)
	backdateChain(t, a, s.site, now.AddDate(0, 0, -10))
	signAt(t, a.signer, s.site, now.AddDate(0, 0, -10))
	s.scan(t, a.pool)
	signAt(t, a.signer, s.site, time.Now())
	a.rule(s.site, "email", "old@example.test")
	a.run(tomorrowAt(t, "Asia/Jakarta", 7, 0))
	a.deliver()
	mails := a.smtp.mails("old@example.test")
	if len(mails) != 1 {
		t.Fatalf("mails: %d", len(mails))
	}
	raw := mails[0]
	_, head := parsed(t, raw)
	body := strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(raw, "=\r\n", ""), "=\n", "")), " ")
	for _, want := range []string{"RESULT: VALID (range not checked)", "Anchor line says MATCH", "does not check older records",
		fmt.Sprintf("up to entry %d is the one that existed", head.Seq)} {
		if !strings.Contains(body, want) {
			t.Errorf("the mail does not say %q:\n%s", want, body)
		}
	}
	for _, bad := range []string{"this email shows it", "WARNING"} {
		if strings.Contains(body, bad) {
			t.Errorf("the mail says %q:\n%s", bad, body)
		}
	}

	check := func(from, to string, withAnchor bool) (int, string) {
		t.Helper()
		bundle := a.expect(a.do("GET", "/api/v1/sites/"+s.site+"/chain/export?from="+from+"&to="+to, admin, "", nil), 200, "export")
		for name, data := range map[string][]byte{"bundle.zip": bundle.raw, "email.eml": []byte(mails[0])} {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		args := []string{"--pin", a.pin, "--no-range-check"}
		if withAnchor {
			args = append(args, "--anchor", "email.eml")
		}
		cmd := exec.Command(bin, append(args, "bundle.zip")...)
		cmd.Dir = dir
		out, _ := cmd.CombinedOutput()
		return cmd.ProcessState.ExitCode(), string(out)
	}
	passes := func(code int, out string) bool {
		return code == 0 && strings.Contains(out, "RESULT: VALID (range not checked)") && strings.Contains(out, ": MATCH")
	}
	if code, out := check(old, today, true); !passes(code, out) {
		t.Fatalf("untouched, from the old day: %d\n%s", code, out)
	}

	withoutGuard(t, a.pool, "incidents", func() {
		a.exec(`UPDATE incidents SET description = 'rewritten later' WHERE id = $1`, incident)
	})
	if code, out := check(today, today, true); !passes(code, out) {
		t.Fatalf("anchored day only must not see the older rewrite: %d\n%s", code, out)
	}
	if code, out := check(old, today, true); code != 1 || !strings.Contains(out, "RESULT: BROKEN") || !strings.Contains(out, ": NOT CHECKED") {
		t.Fatalf("from the old day: %d\n%s", code, out)
	}
	if code, out := check(old, old, false); code != 1 || !strings.Contains(out, "RESULT: BROKEN") {
		t.Fatalf("the old part alone: %d\n%s", code, out)
	}
}

// GET /audit/anchor/:site/:date returns the newest signed head of the site
// sealed on that local date, and a platform-admin of a non-signer realm
// cannot read it.
func TestAnchorAuditEndpoint(t *testing.T) {
	a := newAnchorEnv(t, func(c *config.Config) { c.PlatformAdminRealms = []string{realmV} })
	site := a.site("Audit Gate", realm1, "Asia/Jakarta", "ignored@example.test")
	var sealedAt time.Time
	var hash, keyID string
	err := a.pool.QueryRow(context.Background(), `
		SELECT signed_at, encode(entry_hash, 'hex'), key_id FROM signed_heads
		WHERE site_id = $1 ORDER BY seq DESC LIMIT 1`, site.site,
	).Scan(&sealedAt, &hash, &keyID)
	if err != nil {
		t.Fatal(err)
	}
	date := sealedAt.In(mustZone(t, "Asia/Jakarta")).Format("2006-01-02")

	platform := a.web(realmV, "anchor-platform", "platform-admin")
	r := a.expect(a.do("GET", "/api/v1/audit/anchor/"+site.site+"/"+date, platform, "", nil), 200, "anchor audit")
	o := r.obj()
	if o["site"] != site.site || o["date"] != date || o["chain_head_hash"] != hash {
		t.Fatalf("response: %s", r.raw)
	}
	anchor, _ := o["anchor"].(map[string]any)
	if anchor == nil || anchor["entry_hash"] != hash || anchor["key_id"] != keyID {
		t.Fatalf("anchor block: %s", r.raw)
	}

	never := sealedAt.In(mustZone(t, "Asia/Jakarta")).AddDate(0, 0, -3).Format("2006-01-02")
	if r := a.do("GET", "/api/v1/audit/anchor/"+site.site+"/"+never, platform, "", nil); r.status != 404 {
		t.Fatalf("absent day: %d %s", r.status, r.raw)
	}

	other := a.web(realm1, "anchor-foreign", "platform-admin")
	if r := a.do("GET", "/api/v1/audit/anchor/"+site.site+"/"+date, other, "", nil); r.status != 403 {
		t.Fatalf("foreign realm: %d %s", r.status, r.raw)
	}
}

// A site whose latest signed head is from an earlier local date still gets the
// daily message, with a loud "No new seal today" line that names the last
// known anchor. A silent skip would let an attacker who suppresses sealing
// also suppress the alarm.
func TestAnchorNoSealDaySendsPreviousAnchor(t *testing.T) {
	a := newAnchorEnv(t)
	s, _ := seedChain(t, a.pool, "Dormant")
	a.exec(`UPDATE sites SET keycloak_realm = $2, timezone = 'Asia/Jakarta', config_json = '{"language":"en"}' WHERE id = $1`, s.site, realm1)
	// Sign two days before today's anchor tick, in Jakarta — today will be a no-seal day.
	sealedAt := tomorrowAt(t, "Asia/Jakarta", 2, 0).AddDate(0, 0, -2)
	signAt(t, a.signer, s.site, sealedAt)
	a.rule(s.site, "email", "dormant@example.test")

	a.run(tomorrowAt(t, "Asia/Jakarta", 7, 0))
	if n := a.count(`SELECT count(*) FROM notification_log WHERE site_id = $1 AND event_type = 'chain_anchor'`, s.site); n != 1 {
		t.Fatalf("notification_log rows = %d, want 1 (no-seal day still records a row)", n)
	}
	a.deliver()
	mails := a.smtp.mails("dormant@example.test")
	if len(mails) != 1 {
		t.Fatalf("mails = %d, want 1", len(mails))
	}
	var hash string
	if err := a.pool.QueryRow(context.Background(),
		`SELECT encode(entry_hash, 'hex') FROM signed_heads WHERE site_id = $1 ORDER BY seq DESC LIMIT 1`, s.site).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	want := "No new seal today. Last anchor: " + hash + " at " + sealedAt.In(mustZone(t, "Asia/Jakarta")).Format(time.RFC3339)
	body := strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(mails[0], "=\r\n", ""), "=\n", "")), " ")
	if !strings.Contains(body, want) {
		t.Fatalf("mail body does not say %q:\n%s", want, body)
	}
}
