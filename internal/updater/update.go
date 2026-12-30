// SPDX-License-Identifier: MPL-2.0
// Only a named first-party PE asset is used. No archive paths are ever extracted.
package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const Repo = "EventHorizon-13/folio-todo"

var Current = "0.1.1" // override only when compiling release-test fixtures
const Limit = 64 << 20
const Asset = "Folio-Windows-x64.exe"

var ErrNoRelease = errors.New("尚无正式发布版")

type Release struct {
	Tag    string `json:"tag_name"`
	Draft  bool   `json:"draft"`
	Pre    bool   `json:"prerelease"`
	Assets []struct {
		Name   string
		Size   int64
		Digest string
		URL    string `json:"browser_download_url"`
	} `json:"assets"`
}
type Package struct {
	Version, URL, Hash string
	Size               int64
}

var ver = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

func Compare(a, b string) (int, error) {
	x, y := ver.FindStringSubmatch(a), ver.FindStringSubmatch(b)
	if x == nil || y == nil {
		return 0, errors.New("无效的正式版本号")
	}
	for i := 1; i <= 3; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m < n {
			return -1, nil
		}
		if m > n {
			return 1, nil
		}
	}
	return 0, nil
}
func Select(r Release, current string) (Package, error) {
	var p Package
	if r.Draft || r.Pre || !strings.HasPrefix(r.Tag, "v") {
		return p, errors.New("不接受预览或非正式版本")
	}
	cmp, e := Compare(r.Tag, current)
	if e != nil || cmp <= 0 {
		return p, e
	}
	want := "https://github.com/" + Repo + "/releases/download/" + r.Tag + "/" + Asset
	for _, a := range r.Assets {
		if a.Name != Asset {
			continue
		}
		h, ok := strings.CutPrefix(a.Digest, "sha256:")
		bin, er := hex.DecodeString(h)
		if !ok || er != nil || len(bin) != 32 || a.Size <= 0 || a.Size > Limit || a.URL != want || p.URL != "" {
			return Package{}, errors.New("更新文件来源、大小或 SHA-256 不符合要求")
		}
		p = Package{r.Tag, want, strings.ToLower(h), a.Size}
	}
	if p.URL == "" {
		return p, errors.New("正式版没有可校验的 Windows x64 更新文件")
	}
	return p, nil
}
func Allowed(u *url.URL) bool {
	if u == nil || u.User != nil || u.Scheme != "https" || u.Port() != "" {
		return false
	}
	switch u.Hostname() {
	case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
		return true
	}
	return false
}

var client = &http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 4 || !Allowed(r.URL) {
		return errors.New("非 GitHub 发布服务重定向")
	}
	return nil
}}

func get(ctx context.Context, s string) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, "GET", s, nil)
	if e != nil {
		return nil, e
	}
	if !Allowed(r.URL) {
		return nil, errors.New("更新地址不合法")
	}
	r.Header.Set("User-Agent", "Folio-Updater")
	return client.Do(r)
}
func Latest(ctx context.Context) (Package, error) {
	var z Package
	r, e := get(ctx, "https://api.github.com/repos/"+Repo+"/releases/latest")
	if e != nil {
		return z, e
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return z, ErrNoRelease
	}
	if r.StatusCode != 200 {
		return z, fmt.Errorf("GitHub HTTP %d", r.StatusCode)
	}
	var rel Release
	if e = json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&rel); e != nil {
		return z, e
	}
	return Select(rel, Current)
}
func Download(ctx context.Context, p Package, dst string, progress func(int64, int64)) error {
	r, e := get(ctx, p.URL)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("下载 HTTP %d", r.StatusCode)
	}
	return Save(r.Body, p, dst, progress)
}
func Save(r io.Reader, p Package, dst string, progress func(int64, int64)) (e error) {
	if p.Size <= 0 || p.Size > Limit {
		return errors.New("文件过大或为空")
	}
	f, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return e
	}
	defer func() {
		f.Close()
		if e != nil {
			os.Remove(dst)
		}
	}()
	h := sha256.New()
	out := io.MultiWriter(f, h)
	src := io.LimitReader(r, p.Size+1)
	buf := make([]byte, 64<<10)
	var count int64
	for {
		n, er := src.Read(buf)
		if n > 0 {
			count += int64(n)
			if count > p.Size {
				return errors.New("更新文件超过声明大小")
			}
			if _, e = out.Write(buf[:n]); e != nil {
				return e
			}
			if progress != nil {
				progress(count, p.Size)
			}
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return er
		}
	}
	d, er := hex.DecodeString(p.Hash)
	if er != nil || count != p.Size || !bytes.Equal(d, h.Sum(nil)) {
		return errors.New("文件长度或 SHA-256 校验不符，未安装")
	}
	if e = f.Sync(); e != nil {
		return e
	}
	return f.Close()
}
