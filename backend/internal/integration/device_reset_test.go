//go:build integration

package integration

import (
	"context"
	"testing"
)

// TAQ-127: resetting (un-pairing) a tablet is an admin action of the device's
// realm; platform-admin alone grants nothing here.
func TestDeviceResetRoles(t *testing.T) {
	e := newEnv(t)
	admin := e.web(realm1, "reset-admin", "admin")
	f := e.newFieldSite(realm1, admin, "Reset Site")
	var device string
	if err := e.pool.QueryRow(context.Background(), `SELECT id::text FROM devices WHERE site_id = $1`, f.site).Scan(&device); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/devices/" + device + "/reset"

	for _, c := range []struct {
		name, token string
		want        int
	}{
		{"platform-admin only", e.web(realm1, "reset-ops", "platform-admin"), 403},
		{"supervisor", e.web(realm1, "reset-sup", "supervisor"), 403},
		{"hr", e.web(realm1, "reset-hr", "hr"), 403},
		{"client-readonly", e.web(realm1, "reset-client", "client-readonly"), 403},
		{"device token", f.tablet, 403},
		{"admin of another realm", e.web(realm2, "reset-admin2", "admin"), 404},
	} {
		e.expect(e.do("POST", path, c.token, "", nil), c.want, c.name)
	}
	if n := e.count(`SELECT COUNT(*) FROM devices WHERE id = $1 AND status = 'active'`, device); n != 1 {
		t.Fatal("a refused caller reset the tablet")
	}

	e.expect(e.do("POST", path, admin, "", nil), 200, "admin, same realm")
	e.expect(e.do("POST", path, e.web(realm1, "reset-both", "admin", "platform-admin"), "", nil), 200, "admin + platform-admin")
	if n := e.count(`SELECT COUNT(*) FROM devices WHERE id = $1 AND status = 'pending'`, device); n != 1 {
		t.Fatal("the tablet was not reset")
	}
}
