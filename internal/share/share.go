package share

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrNotFound = errors.New("share not found")
	ErrConflict = errors.New("revision conflict")
	ErrCapacity = errors.New("insufficient storage")
	spaceRE     = regexp.MustCompile("^[a-z0-9-]{1,32}$")
	idRE        = regexp.MustCompile("^[A-Za-z0-9_-]{22}$")
)

type Meta struct {
	Schema          int        `json:"schema"`
	Space           string     `json:"space"`
	ID              string     `json:"id"`
	Revision        string     `json:"revision"`
	Entry           string     `json:"entry"`
	Template        string     `json:"template"`
	ScriptHashes    []string   `json:"script_hashes,omitempty"`
	TemplateVersion string     `json:"template_version"`
	Style           string     `json:"style,omitempty"`
	StyleVersion    string     `json:"style_version,omitempty"`
	KeyHash         string     `json:"key_sha256,omitempty"`
	Generation      uint64     `json:"key_generation"`
	Created         time.Time  `json:"created_at"`
	Updated         time.Time  `json:"updated_at"`
	Expires         *time.Time `json:"expires_at"`
	Count           int        `json:"file_count"`
	Bytes           int64      `json:"bytes"`
}

func (m Meta) Public() Meta              { m.KeyHash = ""; m.ScriptHashes = nil; return m }
func (m Meta) Active(now time.Time) bool { return m.Expires == nil || now.Before(*m.Expires) }
func SpaceOK(s string) bool {
	return spaceRE.MatchString(s) && s != "api" && s != "healthz" && s != "readyz"
}
func IDOK(s string) bool { return idRE.MatchString(s) }
func Random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("random source failed")
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func Hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func Match(s, h string) bool {
	return subtle.ConstantTimeCompare([]byte(Hash(s)), []byte(strings.TrimPrefix(h, "sha256:"))) == 1
}
func HashOK(s string) bool {
	b, e := hex.DecodeString(strings.TrimPrefix(s, "sha256:"))
	return e == nil && len(b) == 32
}
func PathOK(s string) bool {
	if s == "" || len(s) > 1024 || !utf8.ValidString(s) || path.Clean(s) != s || strings.ContainsAny(s, "\\:") {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	p := strings.Split(s, "/")
	if len(p) > 12 {
		return false
	}
	for _, v := range p {
		if v == "" || v == "." || v == ".." || v == "_xshr" || strings.HasPrefix(v, ".") {
			return false
		}
	}
	return true
}
func Duration(s string) (time.Duration, error) {
	if strings.HasSuffix(s, "d") {
		n, e := strconv.ParseInt(strings.TrimSuffix(s, "d"), 10, 32)
		if e != nil || n <= 0 || n > 106751 {
			return 0, fmt.Errorf("invalid TTL")
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	d, e := time.ParseDuration(s)
	if e != nil || d <= 0 {
		return 0, fmt.Errorf("invalid TTL")
	}
	return d, nil
}
func Expiry(now time.Time, ttl, def, max string, permanent bool) (*time.Time, error) {
	if ttl == "" {
		ttl = def
	}
	if ttl == "permanent" {
		if permanent {
			return nil, nil
		}
		return nil, fmt.Errorf("permanent disabled")
	}
	d, e := Duration(ttl)
	mx, e2 := Duration(max)
	if e != nil || e2 != nil || d < time.Minute || d > mx {
		return nil, fmt.Errorf("TTL outside permitted range")
	}
	t := now.UTC().Add(d)
	return &t, nil
}

type File struct {
	Part string `json:"part"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// PresentationFile is an additional multipart resource, separate from the public file tree.
type PresentationFile struct {
	Part string `json:"part"`
	Size int64  `json:"size"`
}

const MaxPresentationBytes int64 = 5_000_000

type Manifest struct {
	Entry        string            `json:"entry"`
	TTL          string            `json:"ttl,omitempty"`
	Template     string            `json:"template,omitempty"`
	Style        string            `json:"style,omitempty"`
	TemplateFile *PresentationFile `json:"template_file,omitempty"`
	StyleFile    *PresentationFile `json:"style_file,omitempty"`
	Files        []File            `json:"files"`
}

func (m Manifest) Validate(max int64, count int) (int64, error) {
	if !PathOK(m.Entry) || len(m.Files) == 0 || len(m.Files) > count {
		return 0, fmt.Errorf("invalid manifest")
	}
	paths := map[string]bool{}
	parts := map[string]bool{}
	var total int64
	for _, f := range m.Files {
		if !PathOK(f.Path) || f.Part == "" || f.Part == "manifest" || paths[f.Path] || parts[f.Part] || f.Size < 0 || f.Size > max-total {
			return 0, fmt.Errorf("invalid file or size limit")
		}
		paths[f.Path] = true
		parts[f.Part] = true
		total += f.Size
	}
	for p := range paths {
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			if paths[d] {
				return 0, fmt.Errorf("file-directory conflict")
			}
		}
	}
	for _, resource := range []*PresentationFile{m.TemplateFile, m.StyleFile} {
		if resource == nil {
			continue
		}
		if resource.Part == "" || resource.Part == "manifest" || parts[resource.Part] || resource.Size <= 0 || resource.Size > MaxPresentationBytes || resource.Size > max-total {
			return 0, fmt.Errorf("invalid presentation resource")
		}
		parts[resource.Part] = true
		total += resource.Size
	}
	if len(parts) > count {
		return 0, fmt.Errorf("too many files")
	}
	if m.TemplateFile != nil && m.Template != "" && m.Template != "custom" || m.StyleFile != nil && m.Style != "" && m.Style != "custom" {
		return 0, fmt.Errorf("conflicting presentation options")
	}
	if !paths[m.Entry] {
		return 0, fmt.Errorf("missing entry")
	}
	return total, nil
}
