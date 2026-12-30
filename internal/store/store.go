package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sincerefly/xshr/internal/share"
	"hash/fnv"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

type Key struct{ Space, ID string }
type Store struct {
	root    string
	lock    *os.File
	mu      sync.RWMutex
	items   map[Key]share.Meta
	shards  [64]sync.Mutex
	Now     func() time.Time
	stageMu sync.Mutex
	active  map[string]bool
}

func Open(root string) (*Store, error) {
	if e := os.MkdirAll(root, 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, fmt.Errorf("data directory locked")
	}
	s := &Store{root: root, lock: f, items: map[Key]share.Meta{}, Now: time.Now, active: map[string]bool{}}
	for _, d := range []string{"spaces", ".staging", ".trash"} {
		if e = os.MkdirAll(filepath.Join(root, d), 0700); e != nil {
			s.Close()
			return nil, e
		}
	}
	spaces, e := os.ReadDir(filepath.Join(root, "spaces"))
	if e != nil {
		s.Close()
		return nil, e
	}
	for _, sp := range spaces {
		if !sp.IsDir() || !share.SpaceOK(sp.Name()) {
			continue
		}
		ds, e := os.ReadDir(filepath.Join(root, "spaces", sp.Name()))
		if e != nil {
			s.Close()
			return nil, e
		}
		for _, d := range ds {
			if !d.IsDir() || !share.IDOK(d.Name()) {
				continue
			}
			k := Key{sp.Name(), d.Name()}
			m, e := s.read(k)
			if e != nil {
				slog.Warn("invalid share metadata", "space", k.Space, "id", k.ID)
				continue
			}
			s.items[k] = m
		}
	}
	return s, nil
}
func (s *Store) Close() error     { return s.lock.Close() }
func (s *Store) dir(k Key) string { return filepath.Join(s.root, "spaces", k.Space, k.ID) }
func (s *Store) guard(k Key) func() {
	h := fnv.New32a()
	h.Write([]byte(k.Space + "/" + k.ID))
	m := &s.shards[h.Sum32()%64]
	m.Lock()
	return m.Unlock
}
func (s *Store) read(k Key) (share.Meta, error) {
	var m share.Meta
	b, e := os.ReadFile(filepath.Join(s.dir(k), "meta.json"))
	if e != nil {
		return m, e
	}
	if e = json.Unmarshal(b, &m); e != nil {
		return m, e
	}
	if m.Schema != 1 || m.Space != k.Space || m.ID != k.ID || !share.IDOK(m.Revision) || !share.PathOK(m.Entry) || !share.HashOK(m.KeyHash) || m.Generation == 0 {
		return m, fmt.Errorf("invalid metadata")
	}
	f, e := os.OpenRoot(filepath.Join(s.dir(k), "versions", m.Revision, "files"))
	if e != nil {
		return m, e
	}
	defer f.Close()
	i, e := f.Stat(m.Entry)
	if e != nil || !i.Mode().IsRegular() {
		return m, fmt.Errorf("invalid entry")
	}
	return m, nil
}
func (s *Store) get(k Key) (share.Meta, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.items[k]
	return m, ok
}
func (s *Store) put(k Key, m share.Meta) { s.mu.Lock(); defer s.mu.Unlock(); s.items[k] = m }
func (s *Store) forget(k Key)            { s.mu.Lock(); defer s.mu.Unlock(); delete(s.items, k) }
func (s *Store) Info(k Key) (share.Meta, error) {
	m, ok := s.get(k)
	if !ok || !m.Active(s.Now()) {
		return m, share.ErrNotFound
	}
	return m, nil
}
func (s *Store) List(space string, expired bool) []share.Meta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []share.Meta{}
	for _, m := range s.items {
		if (space == "" || m.Space == space) && (expired || m.Active(s.Now())) {
			out = append(out, m)
		}
	}
	return out
}

// Ready checks that the data directory and its required subdirectories are accessible.
func (s *Store) Ready() error {
	for _, d := range []string{"spaces", ".staging", ".trash"} {
		f, e := os.Open(filepath.Join(s.root, d))
		if e != nil {
			return e
		}
		i, e := f.Stat()
		f.Close()
		if e != nil {
			return e
		}
		if !i.IsDir() {
			return fmt.Errorf("invalid storage directory")
		}
	}
	if e := syscall.Access(filepath.Join(s.root, ".staging"), 2); e != nil {
		return e
	}
	return s.Free(0)
}
func (s *Store) Free(min int64) error {
	var st syscall.Statfs_t
	if e := syscall.Statfs(s.root, &st); e != nil {
		return e
	}
	if uint64(min) > st.Bavail*uint64(st.Bsize) {
		return share.ErrCapacity
	}
	return nil
}
func (s *Store) Stage() (string, func(), error) {
	s.stageMu.Lock()
	defer s.stageMu.Unlock()
	p, e := os.MkdirTemp(filepath.Join(s.root, ".staging"), "upload-")
	if e != nil {
		return "", nil, e
	}
	s.active[p] = true
	return p, func() { s.stageMu.Lock(); defer s.stageMu.Unlock(); os.RemoveAll(p); delete(s.active, p) }, nil
}
func SyncDir(p string) error {
	f, e := os.Open(p)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func syncTree(p string) error {
	return filepath.Walk(p, func(p string, i os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if i.IsDir() {
			return SyncDir(p)
		}
		if !i.Mode().IsRegular() {
			return errors.New("invalid staged file")
		}
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		defer f.Close()
		return f.Sync()
	})
}
func writeMeta(dir string, m share.Meta) (bool, error) {
	b, e := json.Marshal(m)
	if e != nil {
		return false, e
	}
	f, e := os.CreateTemp(dir, ".meta-")
	if e != nil {
		return false, e
	}
	p := f.Name()
	defer os.Remove(p)
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return false, e
	}
	if e = os.Rename(p, filepath.Join(dir, "meta.json")); e != nil {
		return false, e
	}
	return true, SyncDir(dir)
}
func (s *Store) Commit(k Key, stage, expected string, m share.Meta, ttl func(time.Time, *share.Meta) (*time.Time, error)) (share.Meta, string, error) {
	unlock := s.guard(k)
	defer unlock()
	now := s.Now().UTC()
	old, ok := s.get(k)
	var key string
	var prior *share.Meta
	if expected != "" {
		if !ok || !old.Active(now) {
			return m, "", share.ErrNotFound
		}
		if old.Revision != expected {
			return m, "", share.ErrConflict
		}
		prior = &old
		m.Created = old.Created
		m.KeyHash = old.KeyHash
		m.Generation = old.Generation
	} else {
		if ok {
			return m, "", share.ErrConflict
		}
		key = share.Random(32)
		m.KeyHash = share.Hash(key)
		m.Generation = 1
		m.Created = now
	}
	exp, e := ttl(now, prior)
	if e != nil {
		return m, "", e
	}
	m.Expires = exp
	m.Updated = now
	m.Space = k.Space
	m.ID = k.ID
	m.Schema = 1
	m.Revision = share.Random(16)
	if e = syncTree(stage); e != nil {
		return m, "", e
	}
	dir := s.dir(k)
	if expected == "" {
		parent := filepath.Dir(dir)
		if e = os.MkdirAll(parent, 0700); e != nil {
			return m, "", e
		}
		if _, e = os.Lstat(dir); !os.IsNotExist(e) {
			return m, "", share.ErrConflict
		}
		work, e := os.MkdirTemp(filepath.Join(s.root, ".staging"), "commit-")
		if e != nil {
			return m, "", e
		}
		defer os.RemoveAll(work)
		versions := filepath.Join(work, "versions")
		if e = os.Mkdir(versions, 0700); e != nil {
			return m, "", e
		}
		if e = os.Rename(stage, filepath.Join(versions, m.Revision)); e != nil {
			return m, "", e
		}
		if e = SyncDir(versions); e != nil {
			return m, "", e
		}
		if _, e = writeMeta(work, m); e != nil {
			return m, "", e
		}
		if e = os.Rename(work, dir); e != nil {
			return m, "", e
		}
		if e = SyncDir(parent); e != nil {
			return m, "", e
		}
		if e = SyncDir(filepath.Dir(parent)); e != nil {
			return m, "", e
		}
	} else {
		versions := filepath.Join(dir, "versions")
		if e = os.Rename(stage, filepath.Join(versions, m.Revision)); e != nil {
			return m, "", e
		}
		if e = SyncDir(versions); e != nil {
			return m, "", e
		}
		changed, e := writeMeta(dir, m)
		if e != nil {
			if changed {
				s.forget(k)
			}
			return m, "", e
		}
	}
	s.put(k, m)
	return m, key, nil
}
func (s *Store) Rotate(k Key) (share.Meta, string, error) {
	unlock := s.guard(k)
	defer unlock()
	m, e := s.Info(k)
	if e != nil {
		return m, "", e
	}
	key := share.Random(32)
	m.KeyHash = share.Hash(key)
	m.Generation++
	m.Updated = s.Now().UTC()
	changed, e := writeMeta(s.dir(k), m)
	if e != nil {
		if changed {
			s.forget(k)
		}
		return m, "", e
	}
	s.put(k, m)
	return m, key, nil
}
func (s *Store) WithFile(k Key, auth func(share.Meta) bool, p func(share.Meta) (string, bool)) (share.Meta, *os.File, error) {
	unlock := s.guard(k)
	defer unlock()
	m, e := s.Info(k)
	if e != nil || !auth(m) {
		return m, nil, share.ErrNotFound
	}
	name, rendered := p(m)
	base := "files"
	if rendered {
		base = "rendered"
	}
	if !share.PathOK(name) {
		return m, nil, share.ErrNotFound
	}
	root, e := os.OpenRoot(filepath.Join(s.dir(k), "versions", m.Revision, base))
	if e != nil {
		return m, nil, share.ErrNotFound
	}
	defer root.Close()
	f, e := root.Open(name)
	if e != nil {
		return m, nil, share.ErrNotFound
	}
	i, e := f.Stat()
	if e != nil || !i.Mode().IsRegular() {
		f.Close()
		return m, nil, share.ErrNotFound
	}
	return m, f, nil
}
func (s *Store) remove(k Key) error {
	d := s.dir(k)
	if e := os.Rename(d, filepath.Join(s.root, ".trash", share.Random(16))); e != nil {
		return e
	}
	s.forget(k)
	if e := SyncDir(filepath.Dir(d)); e != nil {
		return e
	}
	return SyncDir(filepath.Join(s.root, ".trash"))
}
func (s *Store) Delete(k Key) error {
	u := s.guard(k)
	defer u()
	if _, e := s.Info(k); e != nil {
		return e
	}
	return s.remove(k)
}

type GCResult struct {
	Expired  int `json:"expired"`
	Residual int `json:"residual"`
	Errors   int `json:"errors"`
}

func (s *Store) GC(dry bool) GCResult {
	var r GCResult
	now := s.Now()
	for _, m := range s.List("", true) {
		k := Key{m.Space, m.ID}
		u := s.guard(k)
		cur, ok := s.get(k)
		if ok && !cur.Active(now) {
			r.Expired++
			if !dry && s.remove(k) != nil {
				r.Errors++
			}
		} else if ok {
			base := filepath.Join(s.dir(k), "versions")
			ds, e := os.ReadDir(base)
			if e != nil {
				r.Errors++
			}
			for _, d := range ds {
				if d.Name() == cur.Revision || !share.IDOK(d.Name()) {
					continue
				}
				i, e := d.Info()
				if e == nil && now.Sub(i.ModTime()) > time.Hour {
					r.Residual++
					if !dry && os.RemoveAll(filepath.Join(base, d.Name())) != nil {
						r.Errors++
					}
				}
			}
		}
		u()
	}
	s.stageMu.Lock()
	defer s.stageMu.Unlock()
	for _, dir := range []string{".trash", ".staging"} {
		base := filepath.Join(s.root, dir)
		ds, e := os.ReadDir(base)
		if e != nil {
			r.Errors++
			continue
		}
		for _, d := range ds {
			p := filepath.Join(base, d.Name())
			if s.active[p] || dir == ".staging" && (!d.IsDir()) {
				continue
			}
			i, e := d.Info()
			if e == nil && (dir == ".trash" || now.Sub(i.ModTime()) > time.Hour) {
				r.Residual++
				if !dry && os.RemoveAll(p) != nil {
					r.Errors++
				}
			}
		}
	}
	return r
}
func WriteFile(p string, r io.Reader, size int64) error {
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	n, e := io.Copy(f, io.LimitReader(r, size+1))
	if e != nil {
		return e
	}
	if n != size {
		return fmt.Errorf("file length mismatch")
	}
	return f.Sync()
}

// CopyPresentation snapshots an immutable custom layout or stylesheet from the
// expected live revision. It never reads from the public file namespace.
func (s *Store) CopyPresentation(k Key, revision, name, stage string) (int64, error) {
	if name != "template.html" && name != "style.css" {
		return 0, fmt.Errorf("invalid presentation resource")
	}
	unlock := s.guard(k)
	defer unlock()
	m, e := s.Info(k)
	if e != nil {
		return 0, e
	}
	if m.Revision != revision {
		return 0, share.ErrConflict
	}
	root, e := os.OpenRoot(filepath.Join(s.dir(k), "versions", revision, "presentation"))
	if e != nil {
		return 0, e
	}
	defer root.Close()
	f, e := root.Open(name)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil {
		return 0, e
	}
	if !i.Mode().IsRegular() || i.Size() <= 0 || i.Size() > share.MaxPresentationBytes {
		return 0, fmt.Errorf("invalid stored resource")
	}
	return i.Size(), WriteFile(filepath.Join(stage, "presentation", name), f, i.Size())
}
