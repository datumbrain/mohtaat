package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v1.0.7.261102", "v1.0.6.261101", true},
		{"v1.1.0.261102", "v1.0.9.261101", true},
		{"v2.0.0.261102", "v1.9.9.261101", true},
		{"v1.0.10.261102", "v1.0.9.261101", true},
		{"v1.0.6.261101", "v1.0.6.261101", false},
		{"v1.0.5.261101", "v1.0.6.261031", false},
		// A re-cut of the same version a day later.
		{"v1.0.6.261102", "v1.0.6.261101", true},
		{"v1.0.7.261102", "dev", false},
		{"1.0.7.261102", "v1.0.6.261101", false},
		{"v1.0.7", "v1.0.6.261101", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// feedServer serves a manifest for dmg at /latest.json and dmg itself.
func feedServer(t *testing.T, ver string, dmg []byte, sum string) (*httptest.Server, updater) {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest.json":
			fmt.Fprintf(w, `{"version":%q,"released":"2026-11-02T00:00:00Z","downloads":{"arm64":{"url":"%s/mohtaat/%s/mohtaat-%s-arm64.dmg","sha256":%q,"size":%d}}}`,
				ver, srv.URL, ver, ver, sum, len(dmg))
		case "/mohtaat/" + ver + "/mohtaat-" + ver + "-arm64.dmg":
			w.Write(dmg)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	host, _ := url.Parse(srv.URL)
	return srv, updater{feed: srv.URL + "/latest.json", host: host.Host, arch: "arm64", client: srv.Client()}
}

func digestOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestCheck(t *testing.T) {
	_, u := feedServer(t, "v1.0.7.261102", []byte("dmg"), digestOf([]byte("dmg")))
	ctx := context.Background()

	info, _, err := u.check(ctx, "v1.0.6.261101")
	if err != nil || !info.Available || info.Latest != "v1.0.7.261102" || info.Size != 3 {
		t.Fatalf("older: %+v, %v", info, err)
	}
	if info, _, _ := u.check(ctx, "v1.0.7.261102"); info.Available {
		t.Fatal("the same version counts as an update")
	}
	if info, _, _ := u.check(ctx, "dev"); info.Available || !info.Dev {
		t.Fatalf("dev: %+v", info)
	}
}

func TestDownloadVerifies(t *testing.T) {
	dmg := []byte(strings.Repeat("disk image ", 20000))
	_, u := feedServer(t, "v1.0.7.261102", dmg, digestOf(dmg))
	_, pkg, err := u.check(context.Background(), "v1.0.6.261101")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var last int64
	got, err := u.download(context.Background(), pkg, dir, func(done, _ int64) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "mohtaat-v1.0.7.261102-arm64.dmg" || last != int64(len(dmg)) {
		t.Fatalf("got %s, progress %d", got, last)
	}
	if b, _ := os.ReadFile(got); string(b) != string(dmg) {
		t.Fatal("saved file differs")
	}
	// Nothing left behind but the DMG.
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("dir has %d entries", len(entries))
	}
}

func TestDownloadRejectsBadChecksum(t *testing.T) {
	_, u := feedServer(t, "v1.0.7.261102", []byte("tampered"), digestOf([]byte("original")))
	_, pkg, _ := u.check(context.Background(), "v1.0.6.261101")
	dir := t.TempDir()
	if _, err := u.download(context.Background(), pkg, dir, func(int64, int64) {}); err == nil {
		t.Fatal("a download with the wrong checksum was kept")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("left %d files behind", len(entries))
	}
}

func TestDownloadOnlyFromUpdateHost(t *testing.T) {
	u := updater{host: "download.datumbrain.com"}
	for _, link := range []string{
		"http://download.datumbrain.com/mohtaat/x.dmg",
		"https://evil.example/mohtaat/x.dmg",
		"https://download.datumbrain.com/mohtaat/x.pkg",
	} {
		pkg := manifestPackage{URL: link, SHA256: strings.Repeat("a", 64), Size: 1}
		if _, err := u.download(context.Background(), pkg, t.TempDir(), func(int64, int64) {}); err == nil {
			t.Errorf("downloaded %s", link)
		}
	}
}
