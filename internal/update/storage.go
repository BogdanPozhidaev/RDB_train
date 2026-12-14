package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxUnpacked = 750 << 20
	maxEntries  = 10000
	executable  = "SQL Trainer.exe"
	versionFile = "version.txt"
	triedFile   = ".attempted"
	readyFile   = ".ready"
)

type installed struct {
	version string
	exe     string
	failed  bool
}

func Storage() string {
	local, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(local) {
		return ""
	}
	return filepath.Join(local, "SQLTrainer", "releases")
}

// Preferred returns a newer staged version or a version that has already started.
// Failed starts remain eligible for a manual retry only.
func (m *Manager) Preferred() (string, string) {
	p := m.latest(false)
	return p.version, p.exe
}

func (m *Manager) latest(includeFailed bool) installed {
	if m.root == "" {
		return installed{}
	}
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return installed{}
	}
	best := installed{}
	latest := m.version
	for _, entry := range entries {
		if !entry.IsDir() || !Newer(entry.Name(), latest) {
			continue
		}
		path := m.load(entry.Name())
		if path.version == "" || (path.failed && !includeFailed) {
			continue
		}
		best, latest = path, path.version
	}
	return best
}

func (m *Manager) load(version string) installed {
	if m.root == "" || !versionPattern.MatchString(version) {
		return installed{}
	}
	dir := filepath.Join(m.root, version)
	if err := checkBundle(dir, version); err != nil {
		return installed{}
	}
	_, triedErr := os.Stat(filepath.Join(dir, triedFile))
	_, readyErr := os.Stat(filepath.Join(dir, readyFile))
	return installed{version: version, exe: filepath.Join(dir, executable), failed: triedErr == nil && readyErr != nil}
}

// TryStart serializes launch attempts and suppresses automatic retries of failed installations.
func (m *Manager) TryStart(version string, retry bool, start func(string) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.status.Phase == "restarting" {
		return errors.New("Перезапуск уже начат.")
	}
	p := m.load(version)
	if p.exe == "" || !Newer(version, m.version) || (p.failed && !retry) {
		return errors.New("Готовое обновление не найдено.")
	}
	dir := filepath.Dir(p.exe)
	if _, err := os.Stat(filepath.Join(dir, readyFile)); errors.Is(err, os.ErrNotExist) {
		flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if retry {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		marker, err := os.OpenFile(filepath.Join(dir, triedFile), flags, 0600)
		if err != nil {
			return fmt.Errorf("Не удалось отметить запуск обновления: %w", err)
		}
		if err := marker.Close(); err != nil {
			return err
		}
	}
	if err := start(p.exe); err != nil {
		m.status = m.packageStatus(m.load(version))
		return err
	}
	m.status = m.base("restarting")
	m.status.Version = version
	return nil
}

// Confirm is called only after the new program has initialized the local database and HTTP server.
func (m *Manager) Confirm(exe string) error {
	p := m.load(m.version)
	if p.exe == "" || !strings.EqualFold(filepath.Clean(exe), p.exe) {
		return nil
	}
	return os.WriteFile(filepath.Join(filepath.Dir(p.exe), readyFile), nil, 0600)
}

func (m *Manager) prepare(ctx context.Context, version string, a asset) error {
	if err := os.MkdirAll(m.root, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(m.root, ".download-")
	if err != nil {
		return err
	}
	// MkdirTemp creates a new direct child owned by this attempt.
	defer os.RemoveAll(stage)
	file := filepath.Join(stage, "update.zip")
	if err = m.download(ctx, a, file); err != nil {
		return err
	}
	unpacked := filepath.Join(stage, "bundle")
	if err = unpack(ctx, file, unpacked); err != nil {
		return err
	}
	if err = checkBundle(unpacked, version); err != nil {
		return err
	}
	dest := filepath.Join(m.root, version)
	if err = os.Rename(unpacked, dest); err != nil && m.load(version).exe == "" {
		return err
	}
	return nil
}

func (m *Manager) download(ctx context.Context, a asset, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "SQL-Trainer-Updater")
	res, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("asset request: HTTP %d", res.StatusCode)
	}
	dest, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	writer := &downloadProgress{dest: io.MultiWriter(dest, hash), manager: m}
	n, err := io.Copy(writer, io.LimitReader(res.Body, a.Size+1))
	closeErr := dest.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n != a.Size || "sha256:"+hex.EncodeToString(hash.Sum(nil)) != a.Digest {
		return errors.New("archive size or sha256 mismatch")
	}
	return nil
}

type downloadProgress struct {
	dest    io.Writer
	manager *Manager
	bytes   int64
}

func (w *downloadProgress) Write(p []byte) (int, error) {
	n, err := w.dest.Write(p)
	w.bytes += int64(n)
	w.manager.mu.Lock()
	w.manager.status.Downloaded = w.bytes
	w.manager.mu.Unlock()
	return n, err
}

func checkBundle(root, version string) error {
	for _, name := range []string{executable, "postgres/bin/postgres.exe", "postgres/bin/initdb.exe", "postgres/bin/pg_ctl.exe", "postgres/share/postgres.bki", versionFile} {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("bundle is missing %s", name)
		}
		if name == versionFile && info.Size() > 64 {
			return errors.New("invalid bundle version marker")
		}
	}
	stamp, err := os.ReadFile(filepath.Join(root, versionFile))
	if err != nil || strings.TrimSpace(string(stamp)) != version {
		return errors.New("bundle version does not match release")
	}
	return nil
}

func unpack(ctx context.Context, filename, root string) error {
	archive, err := zip.OpenReader(filename)
	if err != nil && (!errors.Is(err, zip.ErrInsecurePath) || archive == nil) {
		return err
	}
	defer archive.Close()
	if len(archive.File) > maxEntries {
		return errors.New("archive has too many entries")
	}
	var total uint64
	for _, entry := range archive.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.UncompressedSize64 > maxUnpacked-total {
			return errors.New("archive expands past size limit")
		}
		total += entry.UncompressedSize64
		// Some Windows ZIP tools write backslashes instead of ZIP's usual slash.
		// Normalize first so traversal checks see both separators.
		normalized := strings.ReplaceAll(entry.Name, "\\", "/")
		name := strings.TrimSuffix(normalized, "/")
		mode := entry.Mode()
		isDir := mode.IsDir() || (mode.IsRegular() && strings.HasSuffix(normalized, "/"))
		if name == "SQL-Trainer" && isDir {
			continue
		}
		relative, ok := strings.CutPrefix(name, "SQL-Trainer/")
		if !ok || !fs.ValidPath(relative) || relative == "." || strings.ContainsRune(relative, ':') {
			return fmt.Errorf("invalid archive path: %q", entry.Name)
		}
		for _, part := range strings.Split(relative, "/") {
			if strings.TrimRight(part, " .") != part {
				return fmt.Errorf("invalid Windows path: %q", entry.Name)
			}
		}
		local, err := filepath.Localize(relative)
		if err != nil {
			return err
		}
		target := filepath.Join(root, local)
		switch {
		case isDir:
			if err = os.MkdirAll(target, 0700); err != nil {
				return err
			}
		case mode.IsRegular():
			if err = extractFile(entry, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported archive entry type: %q", entry.Name)
		}
	}
	return nil
}

func extractFile(entry *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, int64(entry.UncompressedSize64)+1))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if n != int64(entry.UncompressedSize64) {
		return errors.New("unexpected extracted size")
	}
	return closeErr
}
