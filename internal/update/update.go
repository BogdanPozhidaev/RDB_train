package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	repository  = "BogdanPozhidaev/RDB_train"
	ReleasePage = "https://github.com/" + repository + "/releases/latest"
	latestAPI   = "https://api.github.com/repos/" + repository + "/releases/latest"
	assetName   = "SQL-Trainer-Windows-x64.zip"
	maxArchive  = 300 << 20
)

type Status struct {
	Current    string `json:"current"`
	Phase      string `json:"phase"`
	Version    string `json:"version,omitempty"`
	Downloaded int64  `json:"downloaded,omitempty"`
	Total      int64  `json:"total,omitempty"`
	Message    string `json:"message,omitempty"`
	ReleaseURL string `json:"releaseUrl"`
}

type Manager struct {
	root    string
	version string
	client  *http.Client
	offline bool
	mu      sync.Mutex
	status  Status
	active  bool
	done    chan struct{}
}

type release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

type asset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
	URL    string `json:"browser_download_url"`
}

func New(root, current string, offline bool) *Manager {
	m := &Manager{root: root, version: current, offline: offline, client: &http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 || !trustedURL(req.URL) {
				return errors.New("untrusted update redirect")
			}
			return nil
		},
	}}
	m.status = m.base("idle")
	return m
}

func (m *Manager) base(phase string) Status {
	return Status{Current: m.version, Phase: phase, ReleaseURL: ReleasePage}
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) set(state Status) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status = state
}

// Refresh schedules a single download. Cancelling the app also cancels this work.
func (m *Manager) Refresh(ctx context.Context) {
	m.mu.Lock()
	if ctx.Err() != nil || m.active || m.status.Phase == "restarting" {
		m.mu.Unlock()
		return
	}
	m.active = true
	m.done = make(chan struct{})
	m.status = m.base("checking")
	m.mu.Unlock()

	go func() {
		next := m.refresh(ctx)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.active = false
		close(m.done)
		if m.status.Phase != "restarting" {
			m.status = next
		}
	}()
}

// Wait lets a cancelled download close its files before the process exits.
func (m *Manager) Wait(ctx context.Context) {
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
		}
	}
}

func (m *Manager) Run(ctx context.Context) {
	m.Refresh(ctx)
	ticker := time.NewTicker(4 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.Refresh(ctx)
		}
	}
}

func (m *Manager) refresh(ctx context.Context) Status {
	if m.root == "" {
		return m.failed("Не удалось открыть папку обновлений.")
	}
	if cached := m.latest(true); cached.version != "" {
		if m.offline || !cached.failed {
			return m.packageStatus(cached)
		}
	}
	if m.offline {
		return m.base("offline")
	}

	check, cancel := context.WithTimeout(ctx, 10*time.Second)
	r, err := m.fetchRelease(check)
	cancel()
	if err != nil {
		if cached := m.latest(true); cached.version != "" {
			return m.packageStatus(cached)
		}
		return m.failed("Не удалось проверить релизы GitHub. Можно повторить позже.")
	}
	version := strings.TrimPrefix(r.Tag, "v")
	if r.Draft || r.Prerelease || !Newer(version, m.version) {
		return m.base("current")
	}
	if existing := m.load(version); existing.version != "" {
		return m.packageStatus(existing)
	}
	a, err := r.windowsAsset()
	if err != nil {
		s := m.failed("В новом релизе отсутствует проверяемая сборка для Windows x64.")
		s.Version = version
		return s
	}
	s := m.base("downloading")
	s.Version, s.Total = version, a.Size
	m.set(s)
	if err = m.prepare(ctx, version, a); err != nil {
		s = m.failed("Обновление не удалось скачать или проверить. Текущая версия доступна.")
		s.Version = version
		return s
	}
	if installed := m.load(version); installed.version != "" {
		return m.packageStatus(installed)
	}
	return m.failed("Подготовленная сборка недоступна. Можно повторить загрузку.")
}

func (m *Manager) failed(message string) Status {
	s := m.base("error")
	s.Message = message
	return s
}

func (m *Manager) packageStatus(p installed) Status {
	s := m.base("ready")
	s.Version = p.version
	if p.failed {
		s.Phase = "retry"
		s.Message = "Предыдущий запуск новой версии не завершился. Можно повторить или продолжить в текущей."
	}
	return s
}

func (m *Manager) fetchRelease(ctx context.Context) (release, error) {
	var r release
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestAPI, nil)
	if err != nil {
		return r, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "SQL-Trainer-Updater")
	res, err := m.client.Do(req)
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return r, fmt.Errorf("GitHub: HTTP %d", res.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&r)
	return r, err
}

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

func (r release) windowsAsset() (asset, error) {
	expected := "https://github.com/" + repository + "/releases/download/" + r.Tag + "/" + assetName
	for _, a := range r.Assets {
		if a.Name == assetName && a.State == "uploaded" && a.Size > 0 && a.Size <= maxArchive &&
			digestPattern.MatchString(a.Digest) && a.URL == expected {
			return a, nil
		}
	}
	return asset{}, errors.New("asset or sha256 digest missing")
}

func trustedURL(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Hostname() {
	case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
		return true
	default:
		return false
	}
}

func Newer(candidate, current string) bool {
	if !versionPattern.MatchString(candidate) || !versionPattern.MatchString(current) {
		return false
	}
	lhs, rhs := strings.Split(candidate, "."), strings.Split(current, ".")
	for i, a := range lhs {
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(rhs[i])
		if x != y {
			return x > y
		}
	}
	return false
}
