package config

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// deploymentFacts are tunables the compose stack sets on purpose, because its
// wiring differs from a bare backend or other services read them too.
var deploymentFacts = map[string]string{
	"MINIO_PUBLIC_USE_SSL":    "nginx serves photos over TLS on :9443; preflight requires true",
	"MINIO_BUCKET_PHOTOS":     "minio-init, nginx and backup-offsite read the bucket names too",
	"MINIO_BUCKET_BACKUPS":    "minio-init and backup-offsite read the bucket names too",
	"BACKUP_TZ":               "backup-offsite runs its schedule in it too",
	"TRUSTED_PROXIES":         "the stack trusts only its Docker subnet (SP_DOCKER_SUBNET)",
	"PORT":                    "the api healthcheck calls this port",
	"WORKER_HTTP_ADDR":        "the worker healthcheck and Prometheus use this port",
	"WORKER_SHUTDOWN_TIMEOUT": "sized against the worker's stop_grace_period",
}

var (
	envLine     = regexp.MustCompile(`^(#\s*)?([A-Z][A-Z0-9_]*)=(.*)$`)
	composeLine = regexp.MustCompile(`^\s*-?\s*([A-Z][A-Z0-9_]*)\s*[:=]\s*(.*?)\s*$`)
	fallback    = regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*):?-([^}]*)\}`)
)

// TestNoFrozenDefaults keeps config.Defaults() the only copy of a backend
// default (TAQ-106): gen-env.sh copies every active .env.example line into a
// server's .env, where it would never follow a later default change, and a
// compose ":-default" fallback is the same copy one step later.
func TestNoFrozenDefaults(t *testing.T) {
	infra := filepath.Join("..", "..", "..", "infra")
	d := Defaults()

	forEachLine(t, filepath.Join(infra, ".env.example"), func(n int, line string) {
		m := envLine.FindStringSubmatch(line)
		if m == nil {
			return
		}
		commented, key, val := m[1] != "", m[2], m[3]
		def, tunable := d[key]
		if !tunable || deploymentFacts[key] != "" {
			return
		}
		if !commented {
			t.Errorf(".env.example:%d sets %s, a backend default: write it as \"# %s=%s\"", n, key, key, def)
		} else if val != def {
			t.Errorf(".env.example:%d documents %s=%s, but config.Defaults() says %q", n, key, val, def)
		}
	})

	files, err := filepath.Glob(filepath.Join(infra, "docker-compose*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no compose files in %s: %v", infra, err)
	}
	for _, f := range files {
		name := filepath.Base(f)
		forEachLine(t, f, func(n int, line string) {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				return
			}
			for _, m := range fallback.FindAllStringSubmatch(line, -1) {
				if _, tunable := d[m[1]]; tunable && m[2] != "" && deploymentFacts[m[1]] == "" {
					t.Errorf("%s:%d falls back to %s=%s: drop the fallback, the backend default applies", name, n, m[1], m[2])
				}
			}
			m := composeLine.FindStringSubmatch(line)
			if m == nil {
				return
			}
			if _, tunable := d[m[1]]; tunable && m[2] != "" && deploymentFacts[m[1]] == "" {
				t.Errorf("%s:%d sets %s: %s; write \"%s:\" (passes .env through, else the backend default)", name, n, m[1], m[2], m[1])
			}
		})
	}
}

func forEachLine(t *testing.T, path string, fn func(n int, line string)) {
	t.Helper()
	f, err := os.Open(path) // #nosec G304 -- fixed repository paths
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for n := 1; s.Scan(); n++ {
		fn(n, strings.TrimRight(s.Text(), "\r"))
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestLoadAppliesDefaults: with only the required variables set, Load returns
// the values in Defaults().
func TestLoadAppliesDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@db/x")
	t.Setenv("KEYCLOAK_URL", "http://kc/auth")
	t.Setenv("KEYCLOAK_REALMS", "r1")
	t.Setenv("SETTINGS_ENCRYPTION_KEY", "k")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for key, got := range map[string]any{
		"RATE_LIMIT_GUARD_SESSIONS_PER_MIN": c.RateLimitGuardSessions,
		"RATE_LIMIT_SOS_PER_MIN":            c.RateLimitSOS,
		"RETENTION_NOTIFICATION_DAYS":       c.Retention.NotificationDays,
		"BACKUP_HOUR":                       c.BackupHour,
		"NOTIFY_WORKERS":                    c.NotifyWorkers,
		"BACKUP_TIMEOUT":                    c.BackupTimeout,
		"SOS_ESCALATE_AFTER":                c.Push.SOSEscalateAfter,
		"PUSH_AUDIENCE_MAX_AGE":             c.Push.AudienceMaxAge,
		"KEYCLOAK_ADMIN_TIMEOUT":            c.KeycloakAdmin.Timeout,
		"BACKUP_TZ":                         c.BackupLocation,
		"MINIO_BUCKET_PHOTOS":               c.MinioBucketPhotos,
		"WHATSAPP_API_URL":                  c.WhatsAppAPIURL,
		"UPDATE_CHECK_URL":                  c.UpdateCheckURL,
		"LOG_LEVEL":                         c.LogLevel,
	} {
		if !isDefault(got, defaults[key]) {
			t.Errorf("%s = %v, Defaults() = %s", key, got, defaults[key])
		}
	}
	if strings.Join(c.TrustedProxies, ",") != defaults["TRUSTED_PROXIES"] || c.MinioPublicUseSSL {
		t.Errorf("TrustedProxies = %v, MinioPublicUseSSL = %v", c.TrustedProxies, c.MinioPublicUseSSL)
	}

	t.Setenv("BACKUP_TIMEOUT", "0s") // the backup job always read 0 as the default
	if c, err := Load(); err != nil || c.BackupTimeout != time.Hour {
		t.Fatalf("BACKUP_TIMEOUT=0s: %v, %v", c, err)
	}
}

// isDefault reports whether a loaded value is the parsed default def.
func isDefault(v any, def string) bool {
	switch v := v.(type) {
	case int:
		n, err := strconv.Atoi(def)
		return err == nil && v == n
	case time.Duration:
		d, err := time.ParseDuration(def)
		return err == nil && v == d
	case *time.Location:
		return v.String() == def
	case string:
		return v == def
	}
	return false
}
