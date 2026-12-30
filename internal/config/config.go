package config

import (
	"fmt"
	"github.com/sincerefly/xshr/internal/share"
	"go.yaml.in/yaml/v3"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

type Token struct {
	ID   string `yaml:"id"`
	Hash string `yaml:"hash"`
}
type Space struct {
	Tokens         []Token `yaml:"tokens"`
	DefaultTTL     string  `yaml:"default_ttl"`
	MaxTTL         string  `yaml:"max_ttl"`
	AllowPermanent bool    `yaml:"allow_permanent"`
	AllowScripts   bool    `yaml:"allow_scripts"`
}
type Server struct {
	Listen           string           `yaml:"listen"`
	PublicURL        string           `yaml:"public_url"`
	DataDir          string           `yaml:"data_dir"`
	GCInterval       string           `yaml:"gc_interval"`
	MaxUpload        int64            `yaml:"max_upload_bytes"`
	MaxFiles         int              `yaml:"max_files"`
	MaxConcurrent    int              `yaml:"max_concurrent_uploads"`
	MinFree          int64            `yaml:"min_free_bytes"`
	CookieSecretFile string           `yaml:"cookie_secret_file"`
	AdminHash        string           `yaml:"admin_token_hash"`
	TrustedProxies   []string         `yaml:"trusted_proxies"`
	Spaces           map[string]Space `yaml:"spaces"`
	Secret           []byte           `yaml:"-"`
}

func Load(path string, out any) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	return d.Decode(out)
}
func URLValid(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return false
	}
	h := u.Hostname()
	ip := net.ParseIP(h)
	return u.Scheme == "https" || u.Scheme == "http" && (h == "localhost" || ip != nil && ip.IsLoopback())
}
func LoadServer(p string) (Server, error) {
	c := Server{Listen: "127.0.0.1:8080", DataDir: "./data", GCInterval: "30m", MaxUpload: 100000000, MaxFiles: 500, MaxConcurrent: 2, MinFree: 1 << 30}
	if e := Load(p, &c); e != nil {
		return c, e
	}
	if v := os.Getenv("XSHR_PUBLIC_URL"); v != "" {
		c.PublicURL = v
	}
	c.PublicURL = strings.TrimRight(c.PublicURL, "/")
	if !URLValid(c.PublicURL) || c.MaxUpload <= 0 || c.MaxFiles <= 0 || c.MaxConcurrent <= 0 || c.MinFree < 0 || len(c.Spaces) == 0 {
		return c, fmt.Errorf("invalid server configuration")
	}
	for _, proxy := range c.TrustedProxies {
		if _, e := netip.ParsePrefix(proxy); e != nil {
			return c, fmt.Errorf("invalid trusted proxy CIDR")
		}
	}
	if _, e := share.Duration(c.GCInterval); e != nil {
		return c, e
	}
	b, e := os.ReadFile(c.CookieSecretFile)
	if e != nil || len(b) < 32 {
		return c, fmt.Errorf("cookie secret requires 32 bytes")
	}
	c.Secret = b
	used := map[string]bool{}
	if c.AdminHash != "" {
		if !share.HashOK(c.AdminHash) {
			return c, fmt.Errorf("invalid admin hash")
		}
		used[strings.TrimPrefix(c.AdminHash, "sha256:")] = true
	}
	for n, s := range c.Spaces {
		if !share.SpaceOK(n) || len(s.Tokens) == 0 {
			return c, fmt.Errorf("invalid space")
		}
		if s.DefaultTTL == "" {
			s.DefaultTTL = "7d"
		}
		if s.MaxTTL == "" {
			s.MaxTTL = "30d"
		}
		if _, e := share.Expiry(time.Now(), "", s.DefaultTTL, s.MaxTTL, s.AllowPermanent); e != nil {
			return c, e
		}
		ids := map[string]bool{}
		for _, t := range s.Tokens {
			h := strings.TrimPrefix(t.Hash, "sha256:")
			if !share.HashOK(h) || used[h] || ids[t.ID] || t.ID == "" {
				return c, fmt.Errorf("invalid or duplicate token")
			}
			used[h] = true
			ids[t.ID] = true
		}
		c.Spaces[n] = s
	}
	return c, nil
}
