# SLD Web PWA + local agent (prototype)

Bản thử nghiệm cho hướng **PWA-first, agent-optional**:

- **PWA** chạy static, mở là dùng. Màn hình chính là **Konva editor** full-screen (kế thừa từ SLD-Network), không phải app con nhúng iframe. Chức năng nằm trong toolbar/dialog như desktop; agent-only features bị disable đến khi pair agent.
- **Agent** Go chạy local, bind `127.0.0.1`, nhận job từ PWA/editor, cung cấp dynamic data SQLite/SQL Server + data formats, và in qua file sink hoặc TCP raw ZPL.
- Người dùng không cài agent vẫn thiết kế/export/in PDF qua browser được; chỉ khi cần in native mới cài/chạy agent.

Đây là prototype để đánh giá kiến trúc, **không phải bản production**. Konva editor đã có text/rich text/table/barcode/shape; WASM core dùng full SLD render/export cho preview/export. UI hiện dùng tiếng Anh toàn bộ.

## Cấu trúc

```text
SLD-PWA/
├── web/                 PWA static site root (index.html, assets, fonts, icons, wasm)
│   ├── fonts/           static/CDN font files + manifest
│   └── vendor/          SheetJS browser bundle
├── web-svelte/          Konva editor source (Svelte 5 + Vite)
├── wasm/                Go WASM bridge -> pkg/render + pkg/export
├── agent/               Go loopback agent
├── test/                Chrome/Firefox smoke-test pages
├── scripts/             Serve / HTTPS / build / smoke-test scripts
└── README.md
```

## Chạy thử

Yêu cầu: Go 1.26+, Python 3, Chrome/Chromium.

### 1. Chạy agent

```bash
cd agent
go run .
```

Agent in ra:

```text
SLD Agent 0.1.0 listening on 127.0.0.1:17890
PAIR CODE: 123456
```

Mặc định:

- listen: `127.0.0.1:17890`
- token: `agent/agent-token`
- pairing code: `agent/pair-code.txt`
- job file: `agent/jobs/`

Có thể đổi:

```bash
go run . -listen 127.0.0.1:17890 -jobs ./jobs -pair-code 123456
```

> Agent chỉ bind loopback. Không mở port ra LAN.

### 2. Chạy PWA

Từ thư mục gốc project:

```bash
./scripts/serve-web.sh
# hoặc:
python3 scripts/http_server.py . 8080
```

Mở:

```text
http://127.0.0.1:8080/
```

### 3. Pair và in

1. Bấm **Refresh** ở panel **SLD Agent**.
2. Nhập pairing code agent in ra terminal (thay `<PAIR_CODE>` trong các URL test bên dưới).
3. Bấm **Pair agent**.
4. Chọn printer:
   - `Local job file` — ghi `.zpl` + `.json` vào `agent/jobs/`.
   - `Raw TCP printer` — gửi raw ZPL tới `127.0.0.1:9100`.
5. Bấm **Print via agent**.

Job file sink sẽ có dạng:

```text
agent/jobs/job-<timestamp>-<id>.json
agent/jobs/job-<timestamp>-<id>.zpl
```

### 4. In TCP thử

Có thể dùng virtual printer của SLD desktop hoặc một TCP listener đơn giản:

```bash
# terminal khác
nc -l 127.0.0.1 9100
```

Sau đó chọn `Raw TCP printer` và bấm print.

## Icons

PWA icons được sinh từ `appicon.png`:

```bash
./scripts/build-icons.sh
```

## WASM core

`wasm/` là Go module bridge xuất một API JSON nhỏ:

```js
sldWasm.registerFont(family, style, uint8Array)
sldWasm.renderPNG(templateJSON, dataJSON, index)
sldWasm.export(templateJSON, dataJSON, format, index)
sldWasm.applyFormats(formatsJSON, rowsJSON)
```

Build và copy vào PWA:

```bash
./scripts/build-wasm.sh
```

Output:

```text
web/wasm/sld.wasm        ~18 MB raw / ~5.1 MB gzip
web/wasm/wasm_exec.js
```

WASM build dùng tag `sld_web`, **không nhúng font**. Font được load riêng để PWA/browser cache và để desktop tiếp tục dùng font nhúng.

PWA lazy-load WASM khi bấm **Render core** hoặc **Export**. Editor canvas vẫn hoạt động nếu WASM không tải được.

`wasm/go.mod` đang dùng `replace` trỏ tới SLD source tại `../../SLD`. Khi publish cần thay bằng module version hoặc vendor core.

## Font sources

PWA load font từ `web/fonts/manifest.json`:

- **Static site / CDN**: mặc định `./fonts/`; có thể override:
  ```text
  /?fonts=https://cdn.example.com/sld-fonts/
  ```
  hoặc lưu `sld.fontBase` trong localStorage.
- **Cache**: font file được service worker cache sau lần dùng đầu; PWA đã cài vẫn dùng offline.
- **CJK on demand**: Noto Sans KR chỉ tải khi template/data có ký tự CJK.
- **System fonts**: nút **Use system fonts** dùng Local Font Access API (Chromium), tải blob font cài trên máy và đăng ký vào WASM. Firefox/Safari không hỗ trợ API này; fallback static/CDN.

Font hiện có:

```text
NotoSans-Regular/Bold/Italic/BoldItalic.ttf   ~2.4 MB
NotoSansKR-Regular/Bold.otf                   ~9 MB (lazy)
```

## PWA screen

PWA chạy trực tiếp tại root `/` — editor là màn hình chính duy nhất:

```text
http://127.0.0.1:8080/
```

Toolbar kiểu desktop, 2 dòng:

```text
Line 1: New · Open · Save · Save As · Export · Print
        Undo · Redo · Cut · Copy · Paste · Duplicate · Delete
        Data · SVG Icons · Character
        Panels L/R · Validate · Settings · Setup · Maximize · Agent · Help  (icon-only right)

Line 2 (no selection):
        Grid · Rulers · Snap · Zoom · Fit · Canvas hint · Select all

Line 2 (object selected):
        object label · align · flip · lock/hide · font · size · B/I/U · color · text align
```

- File actions và edit actions có icon SVG.
- Utility buttons bên phải được icon hóa; hai nút cạnh Validate bật/tắt panel Objects và Properties.
- DPI có preset 203/300/600 và tùy chọn Custom (72–1200).
- Line 2 thay đổi theo object đang chọn.
- Bỏ Carbon design system: `src/app.css` dùng token riêng, modal/status bar/panel phẳng, không phụ thuộc `--cds-*`.
- Color scheme (1.3.0): chọn trong **Settings** (About có nút mở nhanh Settings…) — **Teal** (`#0f766e`), **Ocean** (`#2563eb`), **Graphite** (`#334155`); lưu `localStorage` `sld.themeProfile`, áp dụng cho CSS, meta theme-color và Konva UI (grid/ruler/selection).
- SVG Icons (1.3.0): nút **SVG Icons** cạnh Data mở dialog tra cứu **Tabler Icons 3.60.0** (5.636 outline + 1.373 filled, tìm theo tên/tag/category, offline qua `/tabler-icons/catalog.json`); click để chèn image element SVG vào template. WASM render/export đã hỗ trợ rasterize SVG; agent cũ nhận PNG rasterized cho tương thích.
- Template mặc định `fixed-assets`: `Warranty date` tăng lên 9pt đồng bộ với `Next service date`.
- Multi-page templates (1.3.0, advanced, mặc định tắt): bật trong **Settings → Advanced → Multi-page templates**. Sheet tabs dưới canvas để chọn/rename (double-click)/add/duplicate/delete/move trái-phải; mỗi page có thể override size, DPI, orientation/layout (dấu • trên tab) trong **Page setup**, trong khi template vẫn có default size/DPI/layout dùng chung. Tất cả page dùng chung một nguồn record/data; serial/code rule vẫn ở cấp template. Preview có page selector, Validation gom issue/missing field của mọi page và nhảy sang page chứa lỗi.
- Multi-page schema: một schema duy nhất `schemaVersion: 3` với `pages[]` (single-page chỉ có 1 page); v2 cũ được migrate tự động khi load/import và mọi lần save/export ghi v3. Print/Export có chọn **Pages** (All/Current) và **Page order** (Record → Pages / Pages → Records); PDF nhiều page gộp thành một tài liệu (kể cả page khác kích thước), PNG/JPEG/SVG nhiều page/record đóng gói ZIP. Có cảnh báo khi page override/differ hoặc lệch printer profile; browser print bị chặn nếu các page đang chọn khác size/layout (dùng Export PDF hoặc agent print).
- Dialog behavior (1.3.0): tất cả dialog trong PWA (App dialogs, Konva editor Setup/Preview/Help/Validation/Export/Data, Rich text và Table dialog) đóng khi click ra ngoài vùng dialog (backdrop) hoặc nhấn **Esc**, kể cả khi focus đang ở trong ô nhập liệu; click bên trong dialog không làm đóng.
- Barcode visibility (1.3.0, Settings → **Barcode symbologies**, tương tự Desktop): mặc định chỉ bật 9 chuẩn **common** (Code 128/39, EAN-13/8, UPC-A/E, GS1-128, QR, Data Matrix); các chuẩn ít dùng (DataBar mở rộng, GS1 DataMatrix/QR, Postal, Matrix 2 of 5, Micro QR/rMQR, MaxiCode, MicroPDF417…) bật bằng checkbox hoặc **Enable all**, ẩn nhanh bằng **Common only**; lưu `localStorage` `sld.enabledBarcodes`, phải giữ ít nhất 1 chuẩn. Template đang dùng chuẩn bị ẩn vẫn hiển thị và giữ option hiện tại trong inspector. Help modal đã cập nhật đầy đủ Settings, barcode SATO, SVG Icons, multi-page, dialog và export/print.
- Barcode standards (1.3.0, tham chiếu **SATO CL4NX/CL6NX — Usable Barcodes**): bổ sung đủ nhóm 1D/2D SATO liệt kê: **Industrial 2 of 5, Matrix 2 of 5, MSI, POSTNET, UPC/EAN Add-on, Bookland/ISBN, USPS Intelligent Mail (IMb), GS1 DataBar Truncated/Stacked/Stacked Omnidirectional/Expanded/Expanded Stacked, Micro QR, MicroPDF417, MaxiCode, GS1 Data Matrix, GS1 QR, rMQR** (các mã cũ UPC-A/E, JAN/EAN-13/8, Code 39/93/128, GS1-128, Codabar, ITF/ITF-14, GS1 DataBar Omnidirectional/Limited, QR, Data Matrix ECC200, PDF417, Aztec vẫn giữ nguyên). Canvas preview dùng BWIPP (`bwip-js`), còn WASM/Preview/PDF/SVG/browser print/agent dùng Go renderer chung (`DataMagik-ZPL-To-Image/barcode` + `shogo82148/qrcode` cho Micro QR/rMQR + encoder nội bộ cho Matrix 2 of 5/EAN add-on/Bookland). Composite Symbols (CC-A/B/C) là nhóm riêng trong manual SATO, chưa bổ sung ở bước này.
- Hotfix 1.4.1 (CORS khi test preview/LAN): agent tự cho phép origin loopback, IP private/LAN (`10/8`, `172.16/12`, `192.168/16`, IPv6 private) và hostname `*.local` bên cạnh origin production đã bake; `start-agent.sh`/`start-agent.cmd` chuyển tiếp tham số (`"$@"` / `%*`) để truyền `-allowed-origins`; access log có HTTP status (`GET /v1/health 403 0s`). PWA phân biệt agent chưa chạy với agent chạy nhưng bị CORS chặn bằng probe `no-cors`, hiển thị **Agent origin blocked** và gợi ý chạy lại agent với `-allowed-origins <origin>`. Test preview `.160` / LAN IP hoạt động lại bình thường. Build agent mặc định `1.4.1`, tag `pwa-v1.4.1`.
- Agent status (1.4.0): status bar suy ra từ `agentOnline` + `agentPaired` (`Agent connected` / `Agent found` / `Agent offline` / `Agent not configured`) và poll health mỗi 5 giây khi tab hiển thị + khi focus/visibilitychange (timeout 2.5 giây), nên đóng cửa sổ agent sẽ báo **Agent offline** thay vì đứng ở **Agent connected**.
- Character dialog (1.4.0): nút **Character** cạnh SVG Icons mở dialog OpenMono Nerd 1.002 với 2 tab **Characters** (3.807 ký tự Unicode, lọc theo block, tìm theo tên/code) và **Nerd Icons** (10.995 icons từ Nerd Fonts 3.5.1, lọc theo bộ và tìm theo tên). Click glyph sẽ chèn text element dùng font `OpenMono Nerd` (WOFF2 lazy cho canvas, TTF lazy cho WASM; agent nhận font qua `/v1/fonts` trước khi in). OpenMono Nerd bao phủ Latin, tiếng Việt, Greek, Cyrillic, box drawing, Braille, arrows; CJK vẫn fallback Noto Sans KR. Native ZPL/TSPL fallback raster cho text dùng OpenMono Nerd/custom font để giữ đúng preview.
- Static data Access (1.4.0): import `.mdb` / `.accdb` (Jet 3/4, ACE 14–17, có mật khẩu) bằng `mdb-reader` + `buffer` + `process` polyfill, chạy hoàn toàn offline trong browser; chọn table hoặc All tables giống worksheet Excel; chuẩn hoá Date → `YYYY-MM-DD`, BigInt → chuỗi, binary/OLE → `[binary N bytes]`; password hỏi lại khi sai/thiếu. Bundle lazy chunk riêng, không tăng đáng kể bundle chính.
- Multi-table data join & data review (1.4.2): **Join tables…** cho source nhiều bảng (Access `.mdb`/`.accdb`, Excel nhiều worksheet, JSON object chứa nhiều array) — chọn base table + left join các bảng khác theo cột khớp; cột trùng tên được prefix `table.column`; kết quả join dùng được với Column format, Preview, Export/Print, reload và backup/session. JSON hỗ trợ array of records hoặc object with table arrays; CSV/TSV/XLSX/XLS/MDB/ACCDB giữ nguyên. Dynamic data (SQLite/SQL Server) hiển thị rõ giới hạn 1 câu SELECT/WITH read-only, tối đa 1000 row, báo `truncated`; lỗi query giữ nguyên records trước; load dynamic xoá static table/join state; binding panel cập nhật cột reactive theo dataset hiện tại.
- Agent print languages (1.4.0): thêm **SBPL (SATO)**, **DPL (Datamax/Honeywell)** và **IPL (Intermec/Honeywell)** dạng **raster full-page** (đúng preview 100%, có fallback raster), cùng TSPL raster; ZPL/TSPL vẫn có native/raster. SBPL dùng `ESC G` hex tiles có chia tile theo giới hạn model; DPL dùng ảnh BMP 8-bit B/W ASCII hex + image record; IPL dùng Program-mode UDC graphics (tile 799×799, lệnh `G`/`u` Advanced-mode 6-bit, field `U`, ETB) — không dùng direct graphics để tương thích viewer online. Output đã validate ra file qua agent file sink, viewer online (LabelZoom cho SBPL/ZPL/TSPL/DPL/IPL; Labelize cho DPL binary BMP) và chưa có máy in thật cho 3 ngôn ngữ mới — native mode cho SBPL/DPL/IPL sẽ bổ sung sau khi có hardware.
- Maximize (F11) phủ kín viewport; status bar luôn sát đáy.
- Size preset áp dụng theo Orientation hiện tại; đổi preset luôn khớp chiều ngang/dọc.
- Template setup đã bỏ metadata/Revision (không dùng khi render web); Code generator chỉ còn Pattern/Start/Step/Padding và được áp dụng khi export/print.
- Group trong Layers rename được bằng double-click tên nhóm hoặc icon edit.
- Chọn nhiều text object rồi đổi font/size/B/I/U/align sẽ áp dụng cho tất cả object text đang chọn.
- Template manager: nút Open mở danh sách template đã lưu với New blank, Import .sld, Open, Duplicate, Export và Delete.
- Font: Noto Sans + Liberation Sans (kèm alias Arial) + **OpenMono Nerd 1.002** (bundle lazy, gồm OpenMono base + 10.995 Nerd Fonts icons) có sẵn; upload TTF/OTF hoặc Load system fonts (Chromium, Local Font Access). Font được đăng ký cho canvas + WASM export; font lạ fallback Noto thay vì lỗi preview. Preview dùng font đã đăng ký nên không còn lỗi “font not registered”. Family đã bundle bị loại khỏi system font list để Load system fonts không ghi đè face UI/label.
- Bỏ Advanced Media Layout: web chỉ thiết kế/xuất một nhãn mỗi trang. Bố cục sheet, gap, margin và calibration thuộc agent/printer profile hoặc phần mềm in chuyên dụng.
- Preview: nút Preview trên toolbar render label bằng WASM với record hiện tại; prev/next/first/last hoặc ←/→ để đổi record, dữ liệu hiển thị dưới ảnh. Preview dùng Liberation Sans/alias và fallback Noto nếu font chưa đăng ký. Preview render ở DPI vừa đủ cho khung hiển thị (tính theo kích thước modal/viewport + devicePixelRatio, ~1.1× pixel hiển thị, cap bởi DPI template); tem 4×6 portrait trên FullHD fullscreen ~125 dpi (500×750 px). Export/PDF/browser print/agent print vẫn dùng DPI gốc của template.
- PDF/SVG giữ text, shape, barcode và table ở dạng vector; ảnh nhúng vẫn là raster theo độ phân giải gốc.
- Agent print dùng full `pkg/print`: native/raster ZPL + TSPL, raster SBPL/DPL/IPL, barcode/shape/table đầy đủ; profile có language ZPL/TSPL/SBPL/DPL/IPL + mode Native/Raster (3 ngôn ngữ mới hiện raster).
- Browser print render PNG cho batch nhỏ (≤10 record) và SVG vector cho batch lớn (>10 record) vào print container rồi gọi `window.print()` trực tiếp, không mở tab PDF. Mỗi record là một trang in thật; print CSS gỡ `overflow: hidden`/`height: 100%` của app shell để dialog không bị cắt còn 1 trang. Test 50 record cho ra đúng 50 trang PDF thật với cả A4 và Letter.
- Rich text và table editor dùng chung token `--control-h-sm` / `--control-font-sm`; toolbar hai dialog đồng bộ chiều cao, màu swatch và bố cục.
- Palette Objects bên trái dùng cùng cỡ chữ 11.5px với layer/inspector.
- Agent nằm ở nhóm utility; Connect/Disconnect + chọn printer/profile. Copies nằm trong Print; darkness/speed/offset/media nằm trong printer profile (không lặp lại ở Agent dialog).
- Agent là on-demand, không service/auto-start. Agent dialog link tới Windows package trên GitHub Releases, không nhúng binary trong PWA bundle; chạy `start-agent.cmd` khi cần in rồi đóng. Production release build bake sẵn PWA origin nên user chỉ cần chạy exe và nhập pairing code. Trên Windows PWA chỉ hiện Windows printer queue và TCP; Linux mới hiện USB/file sink.
- PWA kiểm tra agent nền mỗi 5 giây khi tab hiển thị (kể cả chưa pair, kèm focus/visibilitychange) để trạng thái Agent found/connected/offline luôn đúng; đóng tab sẽ dừng poll. Mở Print/Agent dialog cũng chủ động kiểm tra ngay.
- PWA production dùng Cloudflare Pages cho HTTPS; agent binary phát hành qua GitHub Releases. Không cần cert self-signed khi chạy trên Cloudflare Pages.
- About → **Storage & reset** cung cấp reset theo scope: page/print setup, current workspace, static data + data-source profiles, saved templates, custom fonts, agent pairing, offline pack. Có **Download backup** JSON trước khi reset; không có nút reset-all duy nhất.
- Auto-update PWA: service worker mới ở trạng thái waiting; app hiện banner **New version available** với nút Reload (không tự reload khi đang thiết kế).
- Toolbar contextual state: Undo/Redo bật tắt theo history; Cut/Copy/Duplicate/Delete chỉ bật khi có selection (object/group/multi); Paste chỉ bật sau khi Copy/Cut; các nút disabled mờ và không nhận click.
- Virtual ZPL Printer Windows đã test tại `127.0.0.1:9100`: profile 4×6 portrait / 203 dpi render đúng; nếu Virtual Printer đang cấu hình 4×6 rotation 0 thì dùng profile 4×6. Muốn in label 6×4 landscape phải đổi Virtual Printer sang 6×4 hoặc rotation 90/270.
- Printer settings (agent): danh sách profile + New printer; lưu display name, paper size, DPI preset/custom, language ZPL/TSPL native/raster, SBPL/DPL/IPL raster, connection TCP 9100 / Windows spooler / USB-parallel / file sink, darkness, speed, offset X/Y, media sensor, gap/mark; Save/Test/Reset/Set default/Delete.
- Browser print có Page setup riêng: A4/A5/Letter/4×6/Custom, Portrait/Landscape, DPI preset/custom và margin T/R/B/L. Label được căn giữa vùng in; không dùng darkness/speed/offset/gap của agent profile.
- Label profile dùng Agent print: full pkg/print áp dụng paper size, DPI, darkness, speed, offset, media sensor; hỗ trợ ZPL native, ZPL raster, TSPL native, TSPL raster, SBPL raster, DPL raster, IPL raster qua TCP/spooler/USB/file.
- Profile lưu tại agent (`printers.json` cạnh token), tồn tại qua restart; agent v1.4.2. Generic/browser profile bị loại khỏi agent khi migrate. Windows mặc định chỉ seed Network TCP; New printer mặc định Windows printer queue.
- Trạng thái lưu/import/agent/export/print tiến độ (ví dụ `Preparing browser print 12/50…`, `Printing 4/50 via agent…`) nằm ở status bar; button bị disable trong lúc xử lý. Status bar không còn nút Preview (Preview đã có ở toolbar); trạng thái agent nằm góc phải, sau `Snap on`.
- Custom font upload: TTF/OTF được lưu trong IndexedDB (`sld-pwa-fonts`), tự load lại sau reload, dùng cho canvas/WASM Preview/PDF/SVG/browser print; xoá font có confirm. Trước khi agent print, PWA sync các custom font đang dùng qua `POST /v1/fonts` (agent v1.2.1+, hiện tại 1.4.2); font bundled lazy (OpenMono Nerd) cũng được sync theo batch ≤8 font.
- Dynamic data profiles: connection fields + query + formats JSON được lưu local (`sld.dataProfiles`); password không lưu. Chọn profile để điền lại nhanh, Load via agent thành công sẽ tự lưu/cập nhật profile.
- Offline pack trong Help: tải WASM renderer + Latin fonts vào Cache Storage; sau đó Preview/Export/browser print hoạt động offline. CJK fonts vẫn load on-demand.
- Status bar có nút chuyển record `« ‹ Data · 3/50 › »`; đổi record cập nhật canvas/validation ngay, đồng bộ với Preview.
- Import CSV/TSV đọc raw string (giữ leading zero, ngày ISO không bị đổi thành serial), Excel đọc cell date và chuẩn hoá `YYYY-MM-DD`; editor dùng reactive `dataRecords` nên canvas/validate đổi ngay sau import hoặc đổi record.
- Excel nhiều worksheet: Data modal hiện picker `Worksheet` (từng sheet kèm số record, hoặc `All worksheets` để gộp tất cả); mặc định sheet đầu tiên có dữ liệu. Chọn sheet cập nhật records/canvas/validation ngay. Metadata workbook + rows theo sheet được lưu trong state IndexedDB, nên sau reload vẫn còn picker và nguồn `file · sheet`.
- Missing field warning: Data source & binding và Validation modal liệt kê `Field “X” not found in current record`, kèm object và gợi ý bind; barcode inspector cũng báo field thiếu thay vì lỗi khó hiểu.
- Multi-tab: BroadcastChannel cảnh báo khi có tab SLD khác đang mở (có thể ghi đè state); có thể Dismiss, cảnh báo tự hiện lại khi tab mới mở.
- Column format: nút **Column format** cạnh combo **Preview record** mở dialog riêng. Mỗi cột có Type (Text/Number/Date/Boolean), Case/Trim, Decimals/Thousands, Date input/layout, Prefix/Suffix; Advanced JSON vẫn giữ. Formats được áp dụng local bằng WASM cho cả static data và rows load từ agent, tự persist trong workspace; không còn nằm trong mục Optional SQLite/SQL Server.
- Data → `Preview record` hiển thị dữ liệu thật (giá trị các cột chính) thay vì `1. Record`; bên dưới là chips key/value của record đang chọn.
- Export mặc định `Current record`; chọn `All records (N)` khi cần xuất hàng loạt. Mỗi lần mở lại Export vẫn mặc định Current record.
- New document xoá dataset cũ và lưu trạng thái rỗng vào IndexedDB; reload vẫn 0 record, không in nhầm dữ liệu.
- Browser tab/status bar không còn chuỗi “SLD Web”.

- `Export`: current/all records, PDF/PNG/SVG/JPEG.
- `Print`: browser print hoặc agent print.
- `Data`: static import + dynamic data.
- `Agent`: trạng thái/pairing/printer.
- Dynamic data và agent print bị disable cho đến khi pair agent.
- 
## Konva editor

`web-svelte/` là editor đầy đủ dùng lại từ SLD-Network:

```bash
cd web-svelte
npm install
npm run check
npm run build
```

Build ra static root `web/` (index.html, assets, manifest, sw.js, fonts, icons, wasm).

Đã nối:

- Save/load template qua IndexedDB (dùng chung store `sld-pwa`), static rows và data profiles
- Open/export `.sld`
- Validate qua WASM (`pkg/validate`)
- Export PNG/JPEG/SVG/PDF qua WASM
- Pair + print qua agent; agent dùng full `pkg/print` (native/raster ZPL, TSPL)
- Dynamic SQLite/SQL Server qua agent + saved data profiles
- Font static `/fonts`, custom TTF/OTF upload (IndexedDB) và system fonts
- Offline pack WASM + Latin fonts trong Cache Storage

Chưa nối:

- Server-side connector catalog/management UI (hiện lưu profile local)
- Per-column data format editor (vẫn nhập formats JSON)
- Restore backup JSON (hiện mới có download backup)

## Data

### Static data (không cần agent)

- Import JSON, CSV, TSV, XLSX/XLS, MDB/ACCDB (Access; chọn table hoặc All tables, password-protected).
- Chọn record trong toolbar editor.
- Help → **Static data & binding** có hướng dẫn từng bước: import, chọn record, chọn text/rich text/barcode trước khi mở Data, Bind (thay toàn bộ giá trị) vs Token (chèn `{{field}}`), Clear binding và bind từng cell của table.
- Help → **Serial numbering & Code generator** giải thích use-case, token `{{serial}}`, `{{seq}}`, `{{date}}`, `{{check}}`, `{{code}}`, ví dụ pattern và khác biệt Serial (counter) vs Code (composite).
- Batch export tất cả record:
  - PDF nhiều trang
  - ZIP PNG / SVG / JPEG
- Browser print: dùng print dialog của browser với một nhãn mỗi trang; batch lớn dùng vector page để tránh treo dialog.
- PWA đơn giản cũng import được XLSX và batch export qua WASM.

### Dynamic data (cần agent)

- Mỗi lần load dùng một câu SELECT/WITH read-only (không comment, không nhiều statement), giới hạn 1000 row; nếu chạm giới hạn PWA báo `(limit 1000 rows)`. Query lỗi giữ lại records đã load trước đó. Hỗ trợ JOIN nhiều bảng trong SQL; kết quả áp dụng Column format và cập nhật binding panel như static data.

- Saved data source: lưu local connection/query/formats để chọn lại sau reload; password không lưu.
- Multi-sheet Excel: chọn worksheet hoặc All worksheets trong Data modal.

Agent endpoint:

```text
POST /v1/data/query
```

Hỗ trợ:

- `kind: "sqlite"` + `path`
- `kind: "sqlserver"` + `server/database/user/password/encrypt`
- `query`: chỉ SELECT/WITH, single statement
- `formats`: cùng schema `pkg/formatdata`
- `limit`: tối đa 1000 rows

Editor có mục **Dynamic data via agent** để nhập connection/query/formats JSON và load rows. Sau đó có thể export all hoặc print all qua agent.

Agent query guard:

- chỉ cho `SELECT` / `WITH`
- từ chối dấu `;` / multiple statements
- SQLite mở read-only (`mode=ro`)

> Dynamic queries chỉ hoạt động khi agent đã pair. Column format chạy local, không cần agent.

## Security hardening (single-user)

Agent v1.4.2 keeps the local-link hardening from v1.2.1 while keeping the single-user flow; private-LAN/local origins are also allowed for local previews and self-hosted PWA testing.

- Pair code generated automatically is single-use and expires after 15 minutes; `/v1/pair` is rate-limited (8 failed attempts/minute, 60s lockout). `-pair-code` is intended for development/tests.
- `POST /v1/token/rotate` (authenticated) rotates and persists the bearer token; PWA Agent dialog has **Rotate token**.
- CORS allowlist: loopback/localhost, private/LAN IP ranges (`10/8`, `172.16/12`, `192.168/16`, IPv6 private) and `*.local` origins are allowed automatically since 1.4.1; production release builds also bake the PWA origin(s) via `defaultAllowedOrigins` (`scripts/build-agent-release.sh https://labeldesign.coresystem.vn 1.4.2`), so end users do not pass flags. `-allowed-origins` (and `start-agent.sh "$@"` / `start-agent.cmd %*`) remains available for public dev/preview origins. Disallowed Origins receive 403 and are logged with status in the access log.
- Dynamic data: SQLite paths must resolve under `-sqlite-roots` (default: agent working directory + jobs directory); SQL Server hosts must be listed in `-sql-hosts`; queries get `-query-timeout` (default 15s), max 4000 chars, no comments/semicolon/multiple statements/DML/DDL keywords. `-sql-trust-cert` is false by default for SQL Server TLS validation.
- Print: `/v1/print` rejects TCP address override (use saved printer profiles); job files are `0600` and jobs dir `0700`.
- Font sync `/v1/fonts`: max 8 fonts, 32 MB decoded total per request.
- PWA: Web Locks makes a second tab view-only; `web/_headers` adds CSP/security headers for Cloudflare Pages.

Start agent examples:

Production release build (bakes the origin into the exe; include `start-agent.cmd` + SHA256SUMS in the GitHub release):

```bash
scripts/build-agent-release.sh https://labeldesign.coresystem.vn 1.4.2
```

End-user flow:
- Windows: download + extract `sld-agent-windows-amd64.zip`, run `start-agent.cmd`, read the pairing code from the console, paste it into the PWA.
- Linux: download + extract `sld-agent-linux-amd64.tar.gz`, run `./start-agent.sh`.
- No `-allowed-origins` argument needed.

Dev/extra origins or SQL demo:

```bash
./sld-agent.exe -allowed-origins https://other.example.com \
  -sql-hosts 192.168.80.162:1433 -sql-trust-cert -sqlite-roots ./data
```

## Cloudflare Pages

Production PWA publish static root `web/` lên Cloudflare Pages:

```bash
cd pwa
(cd web-svelte && npm ci && npm run build)   # web/index.html + web/assets
./scripts/build-wasm.sh                       # web/wasm/sld.wasm (gitignored)
./scripts/deploy-pages.sh sld main            # npx wrangler pages deploy web
```

- `scripts/deploy-pages.sh` yêu cầu `npx wrangler login` (hoặc `CLOUDFLARE_API_TOKEN` có quyền Account → Cloudflare Pages:Edit).
- Output directory là `web/`, không có build step trên Pages: deploy bản đã build sẵn (Windows/Linux Go toolchain không cần có trên CI).
- Cloudflare cung cấp HTTPS nên không cần self-signed cert cho PWA. PWA build với base `/` và deploy tại `/`; `web/_headers` áp dụng cho `/*`.
- Custom domain `labeldesign.coresystem.vn`: Pages project → Custom domains → thêm domain, sau đó trỏ CNAME `labeldesign` về `<project>.pages.dev` (proxied) trong zone `coresystem.vn`.
- Agent binary không nằm trong Pages bundle; Agent dialog trỏ tới release `pwa-v1.4.2` (Windows/Linux asset chọn theo OS).
- Release `pwa-v1.4.2` phát hành kèm `sld-agent-windows-amd64.zip`, `sld-agent-linux-amd64.tar.gz` và `SHA256SUMS`. PWA link trực tiếp tới asset đã pin theo tag.
- Mỗi lần deploy bump `CACHE` trong `web/sw.js`; PWA sẽ hiện banner cập nhật thay vì tự reload khi đang thiết kế.

## Test tự động

### Agent

```bash
cd agent
go test ./...
go vet ./...
```

### Chrome smoke test

Script sẽ build/start agent, start static server, chạy Chrome headless và kiểm tra:

- PWA phát hiện agent
- pair thành công
- lấy printer list
- in qua agent
- lưu/load template bằng IndexedDB
- import CSV
- service worker + manifest
- WASM core render + export

```bash
./scripts/smoke-test.sh
```

Chạy thủ công từng phần:

```bash
# HTTP
google-chrome --headless=new --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/sld-pwa-chrome \
  --virtual-time-budget=30000 \
  --dump-dom 'http://127.0.0.1:8080/test/pwa-ui.html?code=<PAIR_CODE>'

# WASM core (server đang chạy)
# mở http://127.0.0.1:8080/test/pwa-wasm.html

# Web fonts + CJK on demand
# mở http://127.0.0.1:8080/test/pwa-fonts.html

# PWA data review: Access multi-table join, JSON multi-table, TSV, formats, persist
google-chrome --headless=new --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/sld-pwa-chrome-data-review \
  --virtual-time-budget=200000 \
  --dump-dom 'http://127.0.0.1:8080/test/pwa-data-review.html'

# PWA dynamic data audit (mock agent: load, formats, profile, error handling, binding)
google-chrome --headless=new --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/sld-pwa-chrome-data-dynamic \
  --virtual-time-budget=200000 \
  --dump-dom 'http://127.0.0.1:8080/test/pwa-data-dynamic.html'

# PWA 1.4.0 Character + Access data + Agent status
google-chrome --headless=new --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/sld-pwa-chrome-140 \
  --virtual-time-budget=180000 \
  --dump-dom 'http://127.0.0.1:8080/test/pwa-140.html'

# Agent 1.4.0 print languages (agent running with -pair-code 123456 and file sink)
# mở http://127.0.0.1:8080/test/agent-languages.html?code=123456

# PWA 1.3.0 themes + SVG icons
google-chrome --headless=new --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/sld-pwa-chrome-130 \
  --virtual-time-budget=120000 \
  --dump-dom 'http://127.0.0.1:8080/test/pwa-130.html'

# PWA 1.3.0 multi-page templates
google-chrome --headless=new --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/sld-pwa-chrome-mp \
  --virtual-time-budget=180000 \
  --dump-dom 'http://127.0.0.1:8080/test/pwa-multipage.html'

# PWA 1.3.0 SATO 1D/2D barcodes
google-chrome --headless=new --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/sld-pwa-chrome-barcodes \
  --virtual-time-budget=180000 \
  --dump-dom 'http://127.0.0.1:8080/test/pwa-barcodes.html'

# PWA 1.3.0 dialog close (Esc + backdrop)
google-chrome --headless=new --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/sld-pwa-chrome-dialogs \
  --virtual-time-budget=180000 \
  --dump-dom 'http://127.0.0.1:8080/test/pwa-dialogs.html'

# Agent SATO barcode print test (agent running with -pair-code 123456 and file sink)
# mở http://127.0.0.1:8080/test/agent-barcodes.html?code=123456

# HTTPS static -> localhost agent
./scripts/https-dev.sh
# mở https://127.0.0.1:8443/test/pwa-ui.html?code=<PAIR_CODE>
```

## Kết quả đánh giá agent bind local

Môi trường test:

- **Fedora Linux 45** + **Google Chrome 158.0.8127.36** (local).
- **AlmaLinux 10.3** (`DEV-Alma-10-3`) + **Google Chrome 159.0.8154.58** (CDP) + **Firefox 153.7.0esr** (Marionette).
- Agent build tĩnh `linux/amd64` với `CGO_ENABLED=0`, không cần Go trên máy đích.

| Hạng mục | Kết quả |
|---|---|
| Agent chỉ listen `127.0.0.1:17890` | PASS |
| Truy cập qua IP LAN (`192.168.80.1:17890`) | FAIL đúng kỳ vọng (connection refused) |
| Không token gọi `/v1/printers` | `401` |
| Sai pairing code | `403` |
| Chrome HTTP PWA → agent health/pair/printers/print | PASS |
| Chrome HTTPS PWA → `http://127.0.0.1` agent | PASS |
| HTTPS origin `sld.test` (host-resolver) → localhost agent | PASS |
| CORS preflight + Private Network Access preflight | PASS |
| PWA UI pair → print file sink | PASS |
| IndexedDB save/load template | PASS |
| CSV import | PASS |
| Service worker ready/control | PASS |
| Manifest hợp lệ | PASS |
| AlmaLinux 10.3: toàn bộ PWA UI → agent (HTTP) | PASS |
| AlmaLinux 10.3: HTTPS public origin `sld.test` → agent | PASS |
| AlmaLinux 10.3: raw TCP ZPL tới `127.0.0.1:9100` | PASS |
| AlmaLinux 10.3: LAN IP `192.168.80.160:17890` bị từ chối | PASS |
| AlmaLinux 10.3: không token → `401` | PASS |
| AlmaLinux 10.3: Firefox PWA UI → agent (HTTP) | PASS |
| AlmaLinux 10.3: Firefox HTTPS loopback → agent | PASS |
| AlmaLinux 10.3: Firefox HTTPS public origin `sld.test` → agent | PASS |
| AlmaLinux 10.3: Firefox service worker + manifest | PASS |
| AlmaLinux 10.3: Chrome mở PWA thủ công, WASM/font UI | PASS |
| Chrome local: WASM core render 1199×799 + SVG export | PASS |
| AlmaLinux 10.3 Firefox: WASM core render + SVG export (HTTP) | PASS |
| AlmaLinux 10.3 Firefox: WASM core qua HTTPS public origin | PASS |
| AlmaLinux 10.3 Firefox: web fonts + CJK on-demand | PASS |
| Chrome local: web fonts từ static + CJK on demand | PASS |
| Chrome local: font manifest + lazy CJK request | PASS |
| Chrome local: Konva editor save/validate/export | PASS |
| Chrome local: Konva editor pair + print via agent | PASS |
| AlmaLinux 10.3 Firefox: Konva editor save/validate/export | PASS |
| AlmaLinux 10.3 Firefox: Konva editor pair + print | PASS |
| Chrome local: import XLSX → 2 records | PASS |
| Chrome local: batch export PDF 2 records | PASS |
| Chrome local: dynamic SQLite via agent + formats | PASS |
| Chrome local: print all 3 records via agent | PASS |
| AlmaLinux 10.3 Firefox: dynamic SQLite + formats + batch export | PASS |
| AlmaLinux 10.3 Firefox: print all via agent | PASS |
| AlmaLinux 10.3 Firefox: PWA XLSX import + batch export | PASS |
| Editor: New document clears old dataset | PASS |
| Editor: Agent Connect/Disconnect + printer parameters | PASS |
| Editor: SVG favicon + 2-row toolbar | PASS |
| Editor: panel toggles L/R | PASS |
| Editor: Custom DPI 450 | PASS |
| Editor: About v1.4.2 + Help desktop link | PASS |
| PWA 1.3.0: Settings theme Teal/Ocean/Graphite + multi-page off by default | PASS |
| PWA 1.3.0: SVG Icons search/insert (outline/filled) + WASM preview | PASS |
| PWA 1.3.0: multi-page tabs rename/add/duplicate/delete/reorder | PASS |
| PWA 1.3.0: page override 80×50mm 300dpi + print/export warnings | PASS |
| PWA 1.3.0: multi-page preview switch + validation aggregation/cross-page jump | PASS |
| PWA 1.3.0: mixed-size multi-page PDF + PNG ZIP page/record order + current-page scope | PASS |
| PWA 1.3.0: browser print block on mixed pages, current/all pages, reload v3 restore | PASS |
| PWA 1.3.0: v2 template migration → v3 save/export | PASS |
| PWA 1.3.0: all PWA/editor/rich/table dialogs close on Esc + backdrop, inside click safe | PASS |
| PWA 1.3.0: SATO 1D/2D barcodes list 35 symbologies, Konva canvas render 18 new types | PASS |
| PWA 1.3.0: SATO barcodes Go/WASM validation + preview + PDF export | PASS |
| PWA 1.3.0: POSTNET inspector validation/use sample + Bookland ISBN-10 | PASS |
| PWA 1.3.0: Settings barcode checkboxes default 9 common, Enable all 35, Common only + individual toggle + hidden current symbology kept | PASS |
| PWA 1.3.0: Help content updated (Settings, SATO barcodes, SVG Icons, multi-page) | PASS |
| PWA 1.4.0: Agent status connected → offline khi đóng agent (poll + focus) | PASS |
| PWA 1.4.0: Character dialog OpenMono Nerd 3807 chars + 10995 Nerd icons, insert + WASM preview | PASS |
| PWA 1.4.0: Access .mdb 1 record + .accdb 65 records, table source + date normalization | PASS |
| Agent 1.4.0 languages: ZPL/ZPL-raster/TSPL/TSPL-raster/SBPL/DPL/IPL file sink | PASS |
| Agent 1.4.0: SBPL/DPL/IPL output validated with online viewers (LabelZoom/Labelize) | PASS — SBPL/ZPL/TSPL, DPL (LabelZoom + Labelize), IPL (LabelZoom) |
| Agent 1.4.1: CORS cho preview/LAN private IP + `-allowed-origins` pass-through, log 403; PWA `Agent origin blocked` diagnostic | PASS |
| Data review: Access sample.mdb 3 bảng customers/orders/products + Join tables orders→customers/products (4 joined rows), Column format, binding panel, reload | PASS |
| Data review: JSON multi-array tables + join, JSON array/wrapped object, TSV, CSV, XLSX sheets, ACCDB/MDB | PASS |
| Data review: dynamic data mock load/format/profile/error keep rows/binding columns + real agent SQLite JOIN via `/v1/data/query` | PASS |

| Agent 1.4.0 release build: static Linux + Windows artifacts (`build/agent-release`), go test/vet | PASS |

| Agent + SATO barcodes: 18 new formats printed via agent file sink (native ZPL fallback + ZPL raster), Linux local | PASS — 494870 / 900700 bytes |
| Windows 11 VM `.150`: new agent health platform=windows, Edge headless pairs and prints SATO barcodes native+raster | PASS — identical byte sizes |
| Windows 11 VM `.150`: Edge headless PWA Windows agent UI — spool+tcp options, Microsoft Print to PDF queue save/test/delete | PASS |
| Editor: Print dialog grouped controls | PASS |
| Agent: full pkg/print native/raster label print | PASS |
| Agent: TCP/spooler/USB connections, no generic agent profile | PASS |
| Browser print page setup: Letter landscape, custom DPI, margins | PASS |
| Windows 11 26H2: agent health platform=windows | PASS |
| Windows 11 26H2: default only Network TCP profile | PASS |
| Windows 11 26H2: Windows spooler check (Microsoft Print to PDF) | PASS |
| Windows 11 26H2: full raster print to file sink | PASS |
| Windows 11 26H2 Edge: PWA shows only Windows queue + TCP | PASS |
| Windows 11 26H2 Edge: create/test/delete Windows queue profile | PASS |
| Windows on-demand zip download | PASS |
| Windows 11 Virtual ZPL Printer 127.0.0.1:9100 (4x6, 203 dpi) | PASS |
| Virtual ZPL Printer received 248 KB ZPL and cached rendered PNG | PASS |
| Windows 4x6 portrait profile renders full label | PASS |
| Windows 6x4 content on 4x6 Virtual Printer config | clipped — needs 6x4/rotation |
| Windows UA: no Linux USB/file options; Windows queue default | PASS |
| Agent on-demand wording, no service | PASS |
| Print dialog: narrow printer combo + Refresh beside, grouped Copies | PASS |
| Editor: Template setup bỏ metadata + Advanced Media Layout | PASS |
| Editor: Preview 3 records + navigation | PASS |
| Editor: Preview DPI theo khung hiển thị (945×630 cho 150×100mm trong iframe 1400×900, không đổi DPI print) | PASS |
| Editor: Preview với Liberation Sans không còn lỗi font | PASS |
| Agent: bỏ Copies/Darkness/Speed khỏi Agent & printer | PASS |
| Editor: group rename | PASS |
| Editor: PDF/SVG vector export (no raster objects) | PASS |
| Editor: code generator applied on export | PASS |
| Editor: multi-select text font applies to all | PASS |
| Editor: browser print all 3 records = 3 pages | PASS |
| Editor: template manager duplicate/open/export/delete | PASS |
| Editor: system font loader present (Chromium) | PASS |
| Editor: CSV 50 record giữ ISO date + leading zero, canvas reactive ngay | PASS |
| Editor: status bar record navigation 1/50 → 2/50 → 1/50 | PASS |
| Editor: CSV 50 records → browser print 50 vector pages | PASS |
| Editor: browser print CSS → PDF thật 50 trang (A4 + Letter, app page thật) | PASS |
| Editor: system fonts không ghi đè bundled Noto Sans (faces/weight giữ nguyên) | PASS |
| LAN `.160` HTTP/HTTPS: Windows host pair agent, queue test, SQL Server 5 rows | PASS |
| Editor: Data preview record hiện dữ liệu thật + chips key/value | PASS |
| Editor: Excel multi-sheet picker Orders/Assets/All + đổi sheet + CSV clears picker | PASS |
| Editor: Export mặc định Current record, All records chọn thủ công | PASS |
| Editor: Help static data + binding + Serial/Code generator guide | PASS |
| Editor: custom font upload → IndexedDB → canvas/Preview/WASM → reload vẫn còn → delete | PASS |
| Editor: dynamic data profile auto-save → reload → restore path/query, không lưu password | PASS |
| Editor: offline pack WASM+fonts → reload offline → Preview vẫn render | PASS |
| Editor: About → Storage & reset backup + page/data/template/workspace reset | PASS |
| Editor: contextual toolbar Undo/Redo/Cut/Copy/Paste/Duplicate/Delete | PASS |
| Editor: missing binding field warning in Data + Validation | PASS |
| Editor: multi-tab BroadcastChannel warning + clear on close | PASS |
| Editor: Excel worksheet picker/source persists after reload | PASS |
| Editor: Column format dialog cho static data (C-ALPHA / 12 pcs) + persist sau reload | PASS |
| Editor: Column format dialog cho dynamic rows (x-alpha / 12 units) | PASS |
| Editor: custom font sync `/v1/fonts` trước agent print (agent v1.2.1+) | PASS |
| Agent security: CORS disallowed 403, pair reuse blocked, token rotate, old token 401 | PASS |
| Agent security: SQLite root escape, DML query, SQL host allowlist, address override, font limit | PASS |
| PWA: CSP `_headers` editor + WASM + CSV/format works | PASS |
| PWA: Web Locks read-only second tab (multi-tab test) | PASS |
| Editor: update banner (New version available → Later) | PASS |
| SQL Server: Preview 5 records + navigation | PASS |
| SQL Server: browser print all 5 records = 5 pages | PASS |
| Agent: Printer settings save / test / default / delete | PASS |
| Agent: generic Letter 360 dpi saved and browser print uses 215.9×279.4 mm | PASS |
| Agent: printer profile persists to printers.json + ZPL/TSPL rendering | PASS |

Chi tiết đáng chú ý:

- Chrome chấp nhận `https://...` gọi `http://127.0.0.1:17890` trong bài test (loopback được coi là potentially trustworthy). Đã test thêm origin giả lập public `https://sld.test` (map về `127.0.0.1` bằng `--host-resolver-rules`); Chrome gửi preflight và agent trả `Access-Control-Allow-Private-Network: true`, sau đó pair/print thành công.
- Token/pairing hoạt động; token lưu ở `localStorage` của PWA.
- File sink tạo cả `.json` (request gốc) và `.zpl` (payload in), thuận tiện kiểm tra.
- Trên AlmaLinux `.160`, Chrome headless chế độ `--dump-dom` không hoàn tất thao tác IndexedDB (treo ở trạng thái pending), trong khi Chrome thật chạy qua CDP mở DB bình thường. Vì vậy test UI trên `.160` dùng CDP; `scripts/smoke-test.sh` dùng `--dump-dom` và phù hợp nhất với môi trường local/Fedora.
- Firefox được test qua Marionette bằng `scripts/marionette-test.py`. Với HTTPS self-signed, script bật `acceptInsecureCerts`; certificate public thật không cần cấu hình này.
- Chrome local đã test WASM core; Firefox `.160` đã test WASM core. Chrome `.160` mở PWA thủ công thành công; test automation bằng Chrome headless trên VM có lúc kẹt navigation, nên automation UI dùng Firefox/CDP.
- Chưa test Safari/iOS; chưa test printer vật lý.

## Giới hạn của prototype

- Editor đơn giản trong PWA chỉ hỗ trợ text; Konva editor đã hỗ trợ text/rich text/table/barcode/shape/image.
- Data panel trong Konva editor dùng dataset local/import; dynamic data nằm ở mục riêng trong toolbar.
- Static data đã có JSON/CSV/XLSX. Dynamic SQLite và SQL Server đã test; SQL Server 2022 chạy lại trên `.162` với database `SLD_Demo` (`sld_reader`).
- Data formats trong editor đang nhập bằng JSON textarea; UI per-column sẽ làm sau. SQL Server dùng `TrustServerCertificate=true` giống desktop để làm việc với cert self-signed của bản Linux demo.
- WASM ~18 MB raw / ~5.1 MB gzip; font Latin ~2.4 MB, CJK ~9 MB tải on-demand.
- Local Font Access API chỉ có trên Chromium; Firefox/Safari dùng static/CDN fonts.
- Chưa có font subsetting; có thể giảm thêm bằng subset Latin/Vietnamese/CJK.
- Custom font upload dùng cho canvas/Preview/PDF/SVG/browser print và được sync sang agent trước khi in; native ZPL vẫn dùng font của máy in.
- Offline pack hiện gồm WASM + font Latin; CJK fonts vẫn cần mạng cho lần đầu.
- Agent label print dùng full `pkg/print` của SLD (native/raster ZPL, TSPL); Generic profile in qua browser. Các import nâng cao/automation vẫn thuộc desktop.
- Giao diện editor đã bỏ CSS Carbon, dùng theme riêng theo token desktop (teal accent, panel/status bar phẳng); vẫn cần tinh chỉnh thêm để khớp desktop 100%.
- Auto-update prompt đã có; code signing/installer tự động vẫn chưa làm.
- Reset PWA theo scope đã có; backup JSON không gồm binary custom font/offline pack.
- Token/pairing code chưa rotate sau khi pair.
- Chưa có HTTPS cho agent; hiện dùng loopback HTTP.
- Multi-tab dùng BroadcastChannel cảnh báo + Web Locks: tab thứ hai ở chế độ view-only, không autosave/ghi đè IndexedDB; đóng tab chính rồi reload để tiếp tục.
- Chưa test storage eviction/offline sâu.

## Hướng tiếp theo

1. P2: print job cancel/history; agent installer/code signing; restore backup JSON.
2. P3: custom font sync sang agent; restore backup; deeper format UI validation.
3. Cloudflare Pages release pipeline + GitHub release asset/SHA256 cho agent.
4. Test thêm Safari/iOS và printer vật lý.
