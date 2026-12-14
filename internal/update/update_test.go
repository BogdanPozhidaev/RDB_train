package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func testBundle(t *testing.T, version, extra string, mode os.FileMode) []byte {
	return bundleWithSeparator(t, version, extra, mode, "/")
}

func bundleWithSeparator(t *testing.T, version, extra string, mode os.FileMode, separator string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range []string{executable, "postgres/bin/postgres.exe", "postgres/bin/initdb.exe", "postgres/bin/pg_ctl.exe", "postgres/share/postgres.bki", versionFile} {
		file, err := writer.Create(strings.ReplaceAll("SQL-Trainer/"+name, "/", separator))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(file, version); err != nil {
			t.Fatal(err)
		}
	}
	if extra != "" {
		h := &zip.FileHeader{Name: extra}
		h.SetMode(mode)
		file, err := writer.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(file, "unexpected file"); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func fakeRelease(t *testing.T, m *Manager, version string, archive []byte, corrupt bool) {
	t.Helper()
	digest := sha256.Sum256(archive)
	a := asset{Name: assetName, State: "uploaded", Size: int64(len(archive)), Digest: fmt.Sprintf("sha256:%x", digest), URL: "https://github.com/" + repository + "/releases/download/v" + version + "/" + assetName}
	if corrupt {
		a.Digest = "sha256:" + strings.Repeat("0", 64)
	}
	payload, err := json.Marshal(release{Tag: "v" + version, Assets: []asset{a}})
	if err != nil {
		t.Fatal(err)
	}
	m.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var content []byte
		switch req.URL.String() {
		case latestAPI:
			content = payload
		case a.URL:
			content = archive
		default:
			return nil, errors.New("unexpected request")
		}
		if req.Header.Get("Authorization") != "" {
			return nil, errors.New("update requests must be anonymous")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(content)), Header: make(http.Header), Request: req}, nil
	})
}

func finish(t *testing.T, m *Manager) Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	m.Refresh(ctx)
	m.Wait(ctx)
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
	return m.Status()
}

func TestUpdateDownloadAndRecoverFromFailedStart(t *testing.T) {
	root := t.TempDir()
	const version = "1.10.0"
	old := New(root, "1.2.0", false)
	fakeRelease(t, old, version, testBundle(t, version, "", 0), false)

	if got := finish(t, old); got.Phase != "ready" || got.Version != version {
		t.Fatalf("download: %+v", got)
	}
	if next, _ := old.Preferred(); next != version {
		t.Fatalf("preferred version: %s", next)
	}
	if err := old.TryStart(version, false, func(string) error { return errors.New("process did not start") }); err == nil {
		t.Fatal("failed process start was treated as successful")
	}

	recovered := New(root, "1.2.0", true)
	if next, _ := recovered.Preferred(); next != "" {
		t.Fatalf("failed installation selected again: %s", next)
	}
	if got := finish(t, recovered); got.Phase != "retry" {
		t.Fatalf("retry status: %+v", got)
	}
	var launched string
	if err := recovered.TryStart(version, true, func(exe string) error { launched = exe; return nil }); err != nil {
		t.Fatal(err)
	}
	if recovered.Status().Phase != "restarting" {
		t.Fatal("missing restarting state")
	}
	if err := recovered.TryStart(version, true, func(string) error { return nil }); err == nil {
		t.Fatal("duplicate restart accepted")
	}

	newApp := New(root, version, true)
	if err := newApp.Confirm(launched); err != nil {
		t.Fatal(err)
	}
	if next, exe := New(root, "1.2.0", true).Preferred(); next != version || exe != launched {
		t.Fatalf("confirmed installation not reused: %q, %q", next, exe)
	}
}

func TestWindowsZipSeparators(t *testing.T) {
	m := New(t.TempDir(), "1.2.0", false)
	fakeRelease(t, m, "1.2.1", bundleWithSeparator(t, "1.2.1", "", 0, "\\"), false)
	if got := finish(t, m); got.Phase != "ready" {
		t.Fatalf("Windows ZIP was rejected: %+v", got)
	}
}

func TestUpdateRejectsInvalidOrInterruptedAssets(t *testing.T) {
	for _, tc := range []struct {
		name, version, entry string
		mode                 os.FileMode
		corrupt, interrupt   bool
	}{
		{name: "sha256", version: "1.3.0", corrupt: true},
		{name: "interrupted body", version: "1.3.0", interrupt: true},
		{name: "wrong bundle version", version: "1.2.0"},
		{name: "zip slip", version: "1.3.0", entry: "SQL-Trainer/../../outside.txt"},
		{name: "windows zip slip", version: "1.3.0", entry: "SQL-Trainer\\..\\..\\outside.txt"},
		{name: "drive or stream", version: "1.3.0", entry: "SQL-Trainer/app.exe:hidden"},
		{name: "windows alias", version: "1.3.0", entry: "SQL-Trainer/version.txt "},
		{name: "symlink", version: "1.3.0", entry: "SQL-Trainer/outside", mode: os.ModeSymlink | 0777},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			m := New(root, "1.2.0", false)
			fakeRelease(t, m, "1.3.0", testBundle(t, tc.version, tc.entry, tc.mode), tc.corrupt)
			if tc.interrupt {
				valid := m.client.Transport
				m.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
					if req.URL.String() != latestAPI {
						return nil, io.ErrUnexpectedEOF
					}
					return valid.RoundTrip(req)
				})
			}
			if got := finish(t, m); got.Phase != "error" {
				t.Fatalf("corrupt update accepted: %+v", got)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 0 {
				t.Fatalf("partial files persisted: %v, %v", entries, err)
			}
			if version, _ := m.Preferred(); version != "" {
				t.Fatalf("partial version selected: %q", version)
			}
		})
	}
}

func TestOnlyNewerStableVersionsFromTrustedSource(t *testing.T) {
	for _, v := range []string{"1.0.0", "1.2.0", "1.3.0-beta.1", "1.03.0", "../1.3.0"} {
		t.Run(v, func(t *testing.T) {
			m := New(t.TempDir(), "1.2.0", false)
			fakeRelease(t, m, v, nil, false)
			if got := finish(t, m); got.Phase != "current" {
				t.Fatalf("unexpected status: %+v", got)
			}
		})
	}
	for _, raw := range []string{"http://github.com/file", "https://github.com.evil.example/file", "https://user@github.com/file", "https://github.com:1234/file"} {
		u, err := url.Parse(raw)
		if err != nil || trustedURL(u) {
			t.Fatalf("unsafe redirect accepted: %s", raw)
		}
	}
	u, _ := url.Parse("https://release-assets.githubusercontent.com/asset")
	if !trustedURL(u) {
		t.Fatal("GitHub CDN rejected")
	}
	foreign := asset{Name: assetName, State: "uploaded", Size: 99, Digest: "sha256:" + strings.Repeat("a", 64), URL: "https://github.com/someone/other/releases/download/v1.3.0/" + assetName}
	if _, err := (release{Tag: "v1.3.0", Assets: []asset{foreign}}).windowsAsset(); err == nil {
		t.Fatal("asset from another repository accepted")
	}
}
