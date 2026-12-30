// SPDX-License-Identifier: MPL-2.0
package engine

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"
)

type SyncResult struct{ Pulled, Pushed int }
type Remote struct{ Base, User, Password string }

func (d Remote) endpoint() (string, error) {
	u, e := url.Parse(strings.TrimSpace(d.Base))
	if e != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", errors.New("请输入不含凭据及查询参数的 WebDAV 文件夹地址")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (strings.EqualFold(u.Hostname(), "localhost") || ip != nil && ip.IsLoopback())) {
		return "", errors.New("远端 WebDAV 必须使用 HTTPS；仅回环测试可使用 HTTP")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/folio-events-v1/"
	u.RawPath = ""
	return u.String(), nil
}
func (d Remote) Validate() error { _, e := d.endpoint(); return e }
func (s *Store) Sync(ctx context.Context, d Remote) (r SyncResult, err error) {
	root, e := d.endpoint()
	if e != nil {
		return r, e
	}
	httpc := &http.Client{Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(method, addr string, data []byte, hdr map[string]string) (int, []byte, error) {
		req, e := http.NewRequestWithContext(ctx, method, addr, bytes.NewReader(data))
		if e != nil {
			return 0, nil, e
		}
		if d.User != "" || d.Password != "" {
			req.SetBasicAuth(d.User, d.Password)
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		res, e := httpc.Do(req)
		if e != nil {
			return 0, nil, e
		}
		defer res.Body.Close()
		b, e := io.ReadAll(io.LimitReader(res.Body, maxEvent+1))
		if len(b) > maxEvent {
			return 0, nil, errors.New("远端响应过大，已停止")
		}
		return res.StatusCode, b, e
	}
	status := func(op string, n int) error {
		return fmt.Errorf("%s：HTTP %d。检查目录、凭据及读写权限；本地数据不受影响", op, n)
	}
	prop := func() (int, []byte, error) {
		return request("PROPFIND", root, []byte(`<d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`), map[string]string{"Depth": "1", "Content-Type": "application/xml"})
	}
	code, b, e := prop()
	if e != nil {
		return r, e
	}
	if code == 404 {
		code, _, e = request("MKCOL", root, nil, nil)
		if e != nil {
			return r, e
		}
		if code != 201 && code != 405 {
			return r, status("建立独立同步目录", code)
		}
		code, b, e = prop()
		if e != nil {
			return r, e
		}
	}
	if code != 207 {
		return r, status("列出同步目录", code)
	}
	var resp struct {
		XMLName xml.Name `xml:"multistatus"`
		Entries []struct {
			Href string `xml:"href"`
		} `xml:"response"`
	}
	if e = xml.Unmarshal(b, &resp); e != nil {
		return r, e
	}
	remote := map[string]bool{}
	baseURL, _ := url.Parse(root)
	for _, x := range resp.Entries {
		u, e := url.Parse(x.Href)
		if e != nil {
			continue
		}
		u = baseURL.ResolveReference(u)
		if !strings.EqualFold(u.Host, baseURL.Host) || u.Scheme != baseURL.Scheme {
			continue
		}
		if path.Dir(u.Path)+"/" != baseURL.Path {
			continue
		}
		n := path.Base(u.Path)
		h := strings.TrimSuffix(n, ".json")
		if n == h || !hashRE.MatchString(h) {
			continue
		}
		remote[h] = true
	}
	local := map[string]bool{}
	for _, h := range s.Hashes() {
		local[h] = true
	}
	keys := make([]string, 0, len(remote))
	for h := range remote {
		keys = append(keys, h)
	}
	sort.Strings(keys)
	for _, h := range keys {
		if local[h] {
			continue
		}
		code, b, e = request("GET", root+h+".json", nil, nil)
		if e != nil {
			return r, e
		}
		if code != 200 {
			return r, status("读取更新", code)
		}
		if e = s.Accept(h, b); e != nil {
			return r, fmt.Errorf("远端记录校验失败：%w", e)
		}
		r.Pulled++
	}
	for _, h := range s.Hashes() {
		if remote[h] {
			continue
		}
		b, e = s.Blob(h)
		if e != nil {
			return r, e
		}
		code, _, e = request("PUT", root+h+".json", b, map[string]string{"If-None-Match": "*", "Content-Type": "application/json"})
		if e != nil {
			return r, e
		}
		if code != 200 && code != 201 && code != 204 && code != 412 {
			return r, status("写入更新", code)
		}
		code, b, e = request("GET", root+h+".json", nil, nil)
		if e != nil {
			return r, e
		}
		if code != 200 || Digest(b) != h {
			return r, errors.New("上传回读校验失败；本地记录已保留")
		}
		r.Pushed++
	}
	return r, nil
}
