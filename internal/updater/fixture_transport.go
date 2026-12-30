//go:build folio_update_fixture

// SPDX-License-Identifier: MPL-2.0
// Compiled ONLY into the CI test binary. This file is never linked in release builds.
//
package updater

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
)

type fixtureTransport struct{}

func (fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	data, e := os.ReadFile(os.Getenv("FOLIO_CI_ASSET"))
	if e != nil {
		return nil, e
	}
	if r.URL.Host == "api.github.com" {
		data = []byte(fmt.Sprintf(`{"tag_name":"v0.1.2","assets":[{"name":"%s","size":%d,"digest":"sha256:%x","browser_download_url":"https://github.com/%s/releases/download/v0.1.2/%s"}]}`, Asset, len(data), sha256.Sum256(data), Repo, Asset))
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header), Request: r}, nil
}
func init() { client.Transport = fixtureTransport{} }
