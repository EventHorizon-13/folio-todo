// SPDX-License-Identifier: MPL-2.0
package updater

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func release(t *testing.T) Release {
	t.Helper()
	var r Release
	e := json.Unmarshal([]byte(fmt.Sprintf(`{"tag_name":"v0.12.1","assets":[{"name":"%s","size":4,"digest":"sha256:%064x","browser_download_url":"https://github.com/%s/releases/download/v0.12.1/%s"}]}`, Asset, 17, Repo, Asset)), &r)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestReleaseTrust(t *testing.T) {
	for _, tt := range []struct {
		n    string
		edit func(*Release)
	}{{"external", func(r *Release) { r.Assets[0].URL = "https://example.com/update.exe" }}, {"tampered name", func(r *Release) { r.Assets[0].Name = "../Folio.exe" }}, {"duplicate", func(r *Release) { r.Assets = append(r.Assets, r.Assets[0]) }}, {"draft", func(r *Release) { r.Draft = true }}, {"pre", func(r *Release) { r.Pre = true }}, {"size", func(r *Release) { r.Assets[0].Size = Limit + 1 }}, {"digest", func(r *Release) { r.Assets[0].Digest = "sha256:x" }}, {"inject tag", func(r *Release) { r.Tag = "v2.0.1/../../fake" }}} {
		t.Run(tt.n, func(t *testing.T) {
			r := release(t)
			tt.edit(&r)
			if _, e := Select(r, "0.1.1"); e == nil {
				t.Fatal("accepted")
			}
		})
	}
	r := release(t)
	if p, e := Select(r, "0.9.0"); e != nil || p.Version != "v0.12.1" {
		t.Fatal(p, e)
	}
	for _, v := range []string{"0.12.1", "1.0.0"} {
		if p, e := Select(r, v); e != nil || p.URL != "" {
			t.Fatal(p, e)
		}
	}
}
func TestDownloadVerification(t *testing.T) {
	const content = "test"
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	for _, tt := range []struct {
		n, s, h string
		ok      bool
	}{{"pass", content, hash, true}, {"tampered", "TesT", hash, false}, {"truncated", "te", hash, false}, {"oversized", "test1", hash, false}, {"bad SHA", content, "xyz", false}} {
		t.Run(tt.n, func(t *testing.T) {
			dir := t.TempDir()
			dst := filepath.Join(dir, "candidate")
			var count int64
			e := Save(strings.NewReader(tt.s), Package{Hash: tt.h, Size: 4}, dst, func(n, total int64) {
				if n < count || n > total {
					t.Fatal(n, total)
				}
				count = n
			})
			if (e == nil) != tt.ok {
				t.Fatal(e)
			}
			_, stat := os.Stat(dst)
			if tt.ok {
				if count != 4 {
					t.Fatal(count)
				}
				if e := Save(strings.NewReader("oops"), Package{Hash: hash, Size: 4}, dst, nil); e == nil {
					t.Fatal("overwrote existing")
				}
				b, _ := os.ReadFile(dst)
				if string(b) != content {
					t.Fatal("existing modified")
				}
			} else if !os.IsNotExist(stat) {
				t.Fatal("invalid payload not removed")
			}
		})
	}
}
func TestRedirects(t *testing.T) {
	for _, s := range []string{"https://github.com.evil.invalid/", "http://github.com/a", "https://github.com:9000/a", "https://a@github.com/", "https://localhost/a"} {
		u, _ := url.Parse(s)
		if Allowed(u) {
			t.Fatal(s)
		}
	}
	u, _ := url.Parse("https://release-assets.githubusercontent.com/signed")
	if !Allowed(u) {
		t.Fatal("release host blocked")
	}
}
