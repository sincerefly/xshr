package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadServerValidation(t *testing.T) {
	t.Setenv("XSHR_PUBLIC_URL", "")
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	if err := os.WriteFile(secret, make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	valid := "public_url: http://127.0.0.1:8080\ncookie_secret_file: " + secret + "\nspaces:\n  example:\n    tokens:\n      - id: local\n        hash: sha256:" + strings.Repeat("a", 64) + "\n"
	for _, tc := range []struct {
		name, yaml string
		ok         bool
	}{
		{"valid", valid, true},
		{"external-http", strings.Replace(valid, "http://127.0.0.1:8080", "http://example.com", 1), false},
		{"unknown", valid + "unknown: true\n", false},
		{"negative-limit", valid + "max_upload_bytes: -1\n", false},
		{"proxy", valid + "trusted_proxies: [not-a-cidr]\n", false},
		{"missing-secret", strings.Replace(valid, secret, secret+"-missing", 1), false},
		{"duplicate-token", valid + "      - id: second\n        hash: sha256:" + strings.Repeat("a", 64) + "\n", false},
		{"duplicate-admin", valid + "admin_token_hash: sha256:" + strings.Repeat("a", 64) + "\n", false},
		{"invalid-ttl", valid + "    default_ttl: 31d\n    max_ttl: 30d\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(p, []byte(tc.yaml), 0600); err != nil {
				t.Fatal(err)
			}
			c, err := LoadServer(p)
			if (err == nil) != tc.ok {
				t.Fatalf("got error %v, success wanted %v", err, tc.ok)
			}
			if tc.ok && (c.Listen != "127.0.0.1:8080" || c.Spaces["example"].DefaultTTL != "7d" || len(c.Secret) != 32) {
				t.Fatal("defaults not applied")
			}
		})
	}
}
