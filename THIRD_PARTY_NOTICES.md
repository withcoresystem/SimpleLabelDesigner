# Third-party notices

SLD is built with open-source software. This file is a summary; the full
license text for each component is distributed with that component or at its
upstream repository.

## Runtime Go modules

The application uses Go modules under MIT, BSD-2/BSD-3, Apache-2.0 and
FreeType License terms. Key components include:

- Wails v2 — MIT
- fogleman/gg — MIT
- golang/freetype — FreeType License (selected option; GPLv2+ alternative is not used)
- boombuler/barcode — MIT
- DataMagik-ZPL-To-Image/barcode — MIT (SATO 1D/2D barcode encoders)
- shogo82148/qrcode — MIT (Micro QR and rMQR encoders)
- xuri/excelize — BSD-3-Clause
- microsoft/go-mssqldb — BSD-3-Clause
- modernc.org/sqlite — BSD-3-Clause, with SQLite public-domain and third-party notices
- zalando/go-keyring and danieljoos/wincred — BSD-2/MIT
- tdewolff/canvas and its PDF/font dependencies — MIT/BSD-style; see module licenses
- golang.org/x/* — BSD-3-Clause

The exact module versions are in `go.mod` / `go.sum`.

## Frontend

The frontend uses packages under MIT, BSD-3-Clause, ISC, Apache-2.0 and
OFL-1.1, including Svelte, Vite, Konva, Quill, Marked, Lucide and the Inter
font. Exact versions are in `frontend/package-lock.json`.

## Fonts

- Noto Sans / Noto Sans KR — SIL Open Font License 1.1.
  License: `LICENSES/Noto-OFL.txt` and `pkg/render/assets/fonts/OFL.txt`.
- Inter — SIL Open Font License 1.1.
  License: `LICENSES/Inter-OFL.txt`.
- OpenMono / OpenMono Nerd 1.002 — SIL Open Font License 1.1 (OpenMono base and
  Nerd Fonts 3.5.1 icon additions). The PWA bundles selected TTF/WOFF2 styles;
  OFL text, `NERD-FONTS.md` and per-icon-set licenses are under
  `pwa/web/licenses/openmono-nerd/`.
- Microsoft Access static data import in the PWA uses `mdb-reader` 4.0.0 (MIT)
  with its browser dependencies (`buffer`, `process`, `browserify-aes`,
  `create-hash`, `fast-xml-parser`, `pako`); see their package licenses.

## AppImage / Linux

The AppImage bundles GTK3 and WebKitGTK components under LGPL terms. Their
licenses and source/relink information are available from the respective
upstream projects and from the AppImage release source bundle.

## Windows / WebView2

Windows builds use the Microsoft Edge WebView2 Runtime. WebView2 is a
Microsoft component governed by Microsoft’s terms; it is installed through
the Microsoft bootstrapper and is not relicensed by SLD.

## NSIS

Windows installers are produced with NSIS (zlib/libpng license). NSIS is a
build tool and is not part of the SLD runtime.

## Reporting

If you believe a notice is missing or incorrect, contact
support@coresystem.vn.

## Adapted code

The GS1 DataBar run-length tables and construction in `pkg/render/databar.go`
are adapted from FastReport's `BarcodeGS1` implementation, via
`github.com/andrewloable/go-fastreport/barcode` (MIT).

```text
MIT License

Copyright (c) 2026 Andrew Loable

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
