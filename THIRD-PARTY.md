# Source and license inventory
Application-specific code: Mozilla Public License 2.0. Full corresponding application, build scripts, modified library sources and instructions are provided in the matching Folio-source archive; no private user data or credentials are bundled.

* JamesClonk/go-todotxt — https://github.com/JamesClonk/go-todotxt/tree/97a991fa26771f4463ef8cb788cb705bbf9604d2 — MPL-2.0 (Fabio Berchtold & contributors). Original task.go, sort.go and todotxt.go embedded as internal/todotxt; used in real TXT import and completion/reopen of tasks. Original headers, README and LICENSE retained.
* Walk — https://github.com/lxn/walk/tree/c389da54e794 — BSD-3-Clause, The Walk Authors. Windows widget toolkit. Vendored with WebView implementation, wrapper and keyboard route removed (vendor/github.com/lxn/walk). All other upstream notices and LICENSE intact.
* Win — https://github.com/lxn/win/tree/a377121e959e — BSD-3-Clause. Windows API bindings; see vendor/github.com/lxn/win/LICENSE.
* Go x/sys — https://go.googlesource.com/sys/+/refs/tags/v0.30.0 — BSD-3-Clause. Windows calls/DPAPI; see vendor/golang.org/x/sys/LICENSE and PATENTS.
* govaluate — https://github.com/Knetic/govaluate/tree/v3.0.0 — MIT. Transitive declarative UI dependency. See vendor/gopkg.in/Knetic/govaluate.v3/LICENSE.
* Go compiler/runtime/standard library v1.24.4 — https://go.dev/dl/ . BSD-style license included at GO-LICENSE; see docs/go-notices/ for additional incorporated standard-library notices.
* akavel/rsrc v0.10.2 (build tool only) — https://github.com/akavel/rsrc . Used to compile tools/folio.manifest into the included native resource object; executable not distributed. Regenerate with rsrc -arch amd64 -manifest tools/folio.manifest -ico tools/folio.ico -o cmd/folio/manifest_windows_amd64.syso.

* Folio application icon: original design, MPL-2.0; vector reference tools/folio-icon.svg and optional Pillow design-time generator tools/make-icon.py. No added runtime dependency.
