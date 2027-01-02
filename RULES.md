# Luật của engine

Engine ở gốc repo này (module `github.com/huynhnhanquoc/engine`, thành 1.0 khi xong). Đây là file luật duy nhất của nó:
README, CLAUDE.md và skill trỏ về đây; `module/README.md` chỉ giữ bản đồ thư mục và ví dụ. Code lệch luật là việc phải
sửa (mục 11). Đổi luật: owner chốt, sửa file này trước, rồi mới sửa code. Mỗi luật ghi ngày chốt; chỗ chưa chốt ghi
**CHỜ CHỐT** kèm đề xuất, chỗ chưa có trong code ghi **chưa làm**.

Luật cũ (`blueprint/README.md`, tới 26/11/2026) còn trong lịch sử git; phần nào còn đúng sẽ chép sang đây khi làm tới nó.

## 1. Một cây, đi từ trên xuống (owner 25–26/11, 01/12, 05/12)

```text
application.work → Application (bản thiết kế của host, chỉ đọc)
  ├─ website  → guard của host (gắn tenant) → routes → identity → site → Folder → router.work → guard (gắn account) → cửa
  ├─ schedule → thư mục lịch → job
  ├─ command  → lệnh
  └─ database → cổng PostgreSQL trên SQLite
```

- `Engine` giữ hai thứ: `app` (bản thiết kế, nạp một lần) và trạng thái chạy của từng identity (dựng lười, có TTL, thay
  được). Identity đứng cạnh `app` trong `Engine`, không nằm trong `Application`. Không chia identity (layout `app/`) là
  identity mặc định, cùng một đường code.
- Dữ liệu của một lượt đi chỉ là: event, nút đang đứng, lượt chạy, khoá next, và những gì guard gắn (luật 5). Không
  thêm đường đi riêng hay cơ chế ngầm. Thân trước, cành sau.
- Boot chỉ dựng application.work và nhánh schedule. Site dựng lười, mỗi thư mục một lần: `Folder` đọc thư mục một lần,
  chạy router.work một lần (`sync.Once`; nhiều request cùng lúc thì một cái nạp, các cái khác chờ), giữ cả lỗi; request
  sau chỉ đi cây đã dựng, đã đóng băng, dùng chung giữa goroutine (25/11). Identity không ai dùng một thời gian thì gỡ
  (trừ lịch); dựng lại là thay struct mới, vì `sync.Once` không đặt lại. File đổi thì dựng `Folder` mới rồi đổi sang nó
  một bước, dựng lỗi thì giữ bản cũ. **Chưa làm** (identity, TTL, đổi file). File tĩnh thiết kế sau, trong route và
  engine.

### Định hướng: mỗi máy là một node (owner 05/12)

Định hướng, chưa phải luật: chưa có cách viết `.work` hay cấu trúc Go nào được chốt cho nó (câu hỏi ở mục 10.8–10.12).
Luật nào chốt sau phải không chặn đường tới nó.

1. Kitwork không chỉ là website nhiều tenant. Mỗi máy chạy cùng một engine là một node: server, desktop, mobile,
   database tự chạy.
2. Các node nối thẳng với nhau (hướng tới QUIC), không cần hệ thống bên ngoài: hai desktop điều khiển nhau; master điều
   khiển máy con; máy con tự nối lên master (DNS động, hay việc khác); gửi file, dữ liệu giữa hai máy.
3. Master gửi được chương trình (bytecode) cho máy con nạp, hay một lệnh cho máy con thực thi.
4. Người viết chỉ viết `.work`: ngoài hàm như một bản thiết kế, trong hàm là một ngôn ngữ động. Cách hệ thống xử lý
   giữ nguyên, sự kiện tới từ đâu cũng vậy.
5. application.work hôm nay còn chật cho định hướng này: `Application` đóng cứng bốn nhánh (website, database, schedule,
   command).

## 2. Hai pha: nạp và chạy (03/12, 05/12)

- **Ngoài hàm là khai báo, trong hàm là làm.** Nạp là chạy mỗi file `.work` một lần để dựng giá trị. Chạy là mỗi event
  gọi một hàm đã dựng.
- **Đóng băng đúng một lần, ở cuối lượt nạp** (`vm.Run` gọi `FreezeShared` trên kết quả), khi mọi `const`/`let` của file
  đã có giá trị cuối. Không đóng băng giữa file: đóng băng một closure chỉ chụp giá trị các ô nó bắt lúc ấy, còn câu
  khai báo ở cấp file vẫn ghi vào ô sau đó; lần đóng băng cuối thấy closure đã đóng băng thì bỏ qua, nên giá trị mới
  không bao giờ đóng băng và mọi request cùng ghi vào nó (đã thử trên core 05/12: "đóng băng tại cửa" lọt cả `const`
  viết sau `.guard(…)` lẫn `let` gán lại; xem mục 4 cho đối chứng).
- Lúc nạp không hành động: không truy vấn database, không gọi http, không ghi file, không mở cổng. Lượt nạp có dấu
  `Loading` (`runtime.Options.Loading`, chỉ vm đặt); chữ hành động hỏi nó qua `javascript.Loading(run)` và từ chối với
  lỗi tại dòng. Đó là việc duy nhất của `Loading`: máy không kiểm thêm gì khi gọi chữ, đường nóng không đổi.
  Chữ của database đã hỏi (02/01/2027); chữ hành động sau này phải hỏi như thế.
- Lượt chạy theo event lấy máy từ pool (`runtime.Take`, `Release`), không `Loading`; máy không mang gì của lượt trước.
- File kích hoạt (application.work, router.work, file lịch, file lệnh) `return` giá trị của nó; file được import chỉ
  `export const`. Compiler giữ cả hai chiều (owner 01/12). Khi có import file `.work`: giá trị của file được import đóng
  băng ở cuối lượt nạp của chính nó.
- Import thư viện là hằng lúc biên dịch (`compiler.Options.Imports`).

## 3. Engine giữ vòng đời

- `Engine` (`run.go`) là nơi duy nhất nạp, kiểm, mở cổng và phục vụ: `Load(file) (*Engine, error)`, rồi `e.Run()`,
  `e.Check()` hay `e.Command(…)`; `e.ServeHTTP` tìm identity, dựng nó lười. **Chưa làm.**
- Module không có `Run`, `Check`, `Start`, `Validate`: vòng đời là phương thức của `Engine`, còn phương thức của module
  là chữ của `.work`.
- Mở cổng: tất cả hoặc không. `net.Listen` mọi địa chỉ trước; một cái lỗi thì đóng những cái đã mở và trả lỗi; mở đủ
  mới `Serve`.
- Luồng thẳng: không lỗi thì đi tiếp, lỗi đầu tiên trả ra, không gom lỗi (owner 26/11). Ngoại lệ có chủ ý: các hàm
  success/error/finally sau khi gửi, một hàm lỗi thì các hàm sau vẫn chạy.
- Tiến trình theo Go: không bắt tín hiệu, không dừng êm, Ctrl+C và SIGTERM thoát ngay (owner 25/11). Lượt lịch đang chạy
  khi tiến trình chết được xử lý ở lần boot sau.

### Biên mạng và cô lập lỗi (05/12)

Rút từ hai engine trước, đã đối chiếu với code của chúng. Ba điều đầu engine này đã có ở HEAD (`host/static.go` của lát
4, `1f58c29b`; `host/website.go`; `host/doors.go`), mất khỏi cây làm việc khi `host/` bị gỡ (25–26/11, chưa commit):
lấy lại bằng `git show HEAD:host/…`, không chép từ `archive/v0.2`. Cả bảy điều **chưa làm** trong cây này.

1. **File tĩnh.** Mở mọi file bằng `os.OpenInRoot(thư mục site, tên)`. Danh sách trước khi chạm đĩa: `assets/`,
   `.well-known/` và danh mục file gốc (robots.txt, favicon.ico, sitemap.xml, llms.txt, …); đường khác không `Stat`.
   Từ chối: `\`, `:` (luồng `::$DATA` của Windows), đoạn rỗng, `.`, `..`, chấm hay cách ở cuối (`router.work.`), tên
   ngắn của Windows (`ROUTER~1.WOR`), `.work`, `.ui`, `*.kitwork.*`, file chấm. Bảng MIME của engine (Windows có thể nói
   `.js` là `text/plain`, mà `nosniff` thì trình duyệt không chạy), `nosniff`, ETag yếu, `http.ServeContent`. Mặc định
   đi bằng `io.Copy` từ đĩa; giữ trong bộ nhớ chỉ khi site bật `warm` (256 KB một file, 32 MB một site).
2. **Timeout của `http.Server`:** `ReadHeaderTimeout` 10 s, `ReadTimeout` 30 s, `IdleTimeout` 2 phút. Không
   `WriteTimeout`: nó cắt SSE.
3. **`recover` ở ranh giới:** lỗi của application.work dừng boot; lỗi hay panic của một tenant, một router.work, một
   lượt chạy chỉ thành 500 (hay 503) của site ấy, site khác không biết.
4. **Hạn giờ một request (30 s), không cấp phát, không timer:** một `deadline { parent, at }` nằm trong context của
   router (đã ở trong kho), đầu request gán `at`; `Err()` tự đọc đồng hồ. `context.WithTimeout` tốn ba cấp phát và một
   timer mỗi request. Đi cùng một sửa ở `runtime`: `look()` hôm nay chỉ `select` trên `m.done`, mà hết giờ không đóng
   kênh của request, nên thiếu sửa này lượt chạy **không dừng đúng giờ**: `look()` gọi thêm `m.context.Err()` (đọc đồng
   hồ mỗi 64 lệnh; engine2 đo không chậm hơn, ở đây đo lại xen kẽ). Không cần `passed atomic.Bool` của engine2 tới khi
   có VM lồng chạy trên goroutine khác.
5. **Cổng mỗi site** (`app.limits("site", { requests })`): đường thường hai phép `atomic.Int64`; đầy thì chờ tối đa 1 s
   rồi 503; lời báo quá tải tối đa một dòng một giây. File tĩnh không luật nào áp vào (không chạy VM) đi trước cổng;
   file có guard của thư mục thì guard ấy tính vào suất của site.
6. **Database của tenant** sống ở `Tenant`, không ở `Website`: nhiều tên miền một identity dùng chung một file. Thu hồi
   tenant (TTL của identity) không đóng database dưới chân request đang chạy: mỗi request thuê tenant (đếm tham chiếu),
   đóng khi lượt thuê cuối trả. `Engine` dừng thì đóng hết (Windows khoá file còn mở, `migrate` sau đó hỏng).
7. **Nạp lười một site lỗi không được nhớ mãi.** `sync.Once` nhớ cả lần lỗi: site đang sửa dở mà có request vào đúng
   lúc ấy thì chết tới khi khởi động lại. Lần nạp lỗi trả 503 và không được nhớ, hay chỉ nhớ trong thời gian ngắn.

## 4. Module (owner 01/12, 05/12, 06/12)

Thay luật 30/11 (tham số kiểu Go, `errs` + `errors.Join` ở chữ cuối) và luật 26/11 (chữ chỉ ghi, kiểm lúc Run). Bỏ
`value.Shared`, `Check() error`, `go generate`.

**Hai loại struct.** Bản thiết kế (application, website, database của host, schedule, command, router): có `Shared()`,
khoá sau khi nạp. Handle hành động (handle database, context, request): **không** có `Shared()` (có thì `db.list` bị từ
chối ở mọi request), chữ hành động hỏi `Loading` (luật 2).

1. **Struct là `shared bool` cộng `Config Config` (owner 06/12):** dữ liệu của bản thiết kế nằm trong `Config`, một
   struct trường viết hoa của cùng package, không có gì khác. Trường một loại thì kiểu Go (`Listen []string`,
   `Concurrency int`), trường có thể là hàm thì `value.Value`. Không `sync.Map`, handle, cache hay trạng thái chạy: chúng
   là của `Engine`. Giá trị JS chỉ nằm ở trường `Value`, `[]Value`, hay trong một struct mà trường trỏ tới.

   ```go
   type Website struct {
   	shared bool
   	Config Config // trường có tên, không nhúng
   }

   type Config struct {
   	Listen      []string
   	Concurrency int
   	Routes      value.Value
   	Guards      []value.Value
   }
   ```

   Tên kiểu trùng tên package (`website.Website`, `application.Application`, như `context.Context` của Go): bảng chữ
   lấy tên kiểu cho lời báo ("website is read only now"), nên tên ấy phải là chữ người viết `.work` gõ.
2. **Chữ:** `func (x *T) Chữ(v value.Value) value.Value` (hay `...value.Value`). Kiểm hết rồi mới ghi (chữ lỗi để struct
   nguyên như trước, kể cả trong `safe`), rồi `return value.Struct(x)`. Sai thì `return value.Fail(mã, "<struct>.<chữ>:
   …, got %s", v.Typeof())`: lỗi hiện ở đúng dòng:cột như JS ném. `TypeCode` cho sai loại, `RangeCode` cho đúng loại mà
   ngoài khoảng. Câu báo tiếng Anh, chú thích tiếng Việt.
3. **Đối số variadic phải chép** (`append`): đó là khúc ngăn xếp của máy, chữ không giữ nó.
4. **Dạng `x({ … })`:** `assign` là một `switch`, mỗi khoá gọi đúng chữ cùng tên (một chỗ kiểm cho cả hai cách viết);
   khoá lạ là lỗi kể đủ các khoá.
5. **Cha nhận con:** chữ của cha gọi `Complete(x) error` của package con (kiểm chéo: website thiếu `listen`, database
   thiếu `open`, có cổng mà thiếu `password`, `binding`/`authority` mà thiếu `tls`), lỗi báo tại dòng của chữ cha; qua
   thì gọi `Seal(x)`: chỉ bật `shared` để khoá chữ của con, **không** đóng băng giá trị. "Chữ cuối" chỉ còn là cách viết
   cho dễ đọc, không có trạng thái đóng câu.
6. **Go đọc `x.Config`, chữ ghi `x.Config.X`** (owner 06/12): `e.config = app.Config` một lần sau Load, rồi
   `e.config.Website.Config.Listen`. Không hàm đọc nào: hàm của package chỉ còn cho việc kiểm (`Complete`, `Seal`,
   `website.CheckFolder`). `.work` không thấy trường nào, viết hoa hay thường: bảng chữ chỉ dựng từ phương thức (thử
   06/12: `x.Shared`, `x.Memory`, `x.Config` đều "has no word"). `Config` là trường có tên, **không nhúng**: nhúng thì
   trường không trùng chữ đọc tắt được (`a.Verb`) còn trường trùng thì không (`a.Memory` là chữ), và phương thức của
   `Config` lên bảng chữ của struct ngoài. `shared` nằm ngoài `Config`: chép `Config` không chép cờ khoá.
7. **Dấu đã nạp:** mỗi struct bản thiết kế có trường `shared bool` và:

   ```go
   // Share: FreezeShared gọi ở cuối lượt nạp. Không trả sớm khi shared đã bật: Seal bật nó trước, mà lần đi cuối
   // file vẫn phải tới các giá trị struct giữ.
   func (w *Website) Share() []value.Value { w.shared = true; return value.Held(w) }

   // Shared cho bảng chữ biết struct đã khoá.
   func (w *Website) Shared() bool { return w.shared }
   ```

   Bảng chữ (`core/value/struct.go`) từ chối mọi chữ trên struct có `Shared()` đúng, ở một chỗ, với lỗi tại dòng;
   `Shared` nằm trong danh sách phương thức giao thức (cạnh `Key`, `Share`, `String`) nên không thành khoá `x.shared`
   của `.work`.
8. **`value.Held(x)`** trả mọi giá trị struct giữ, đọc cả trường viết thường (reflect + `unsafe`, chỉ lúc nạp, một lần
   mỗi struct): trường `Value` và `[]Value`; trường trỏ tới một `Sharer` thì trả nó như một struct (`FreezeShared` gọi
   `Share` của nó); trường là struct (`Config`) hay trỏ tới một struct phụ không phải `Sharer` (`*Route` của router)
   thì đi vào gom giá trị bên trong, có `seen` riêng để vòng dừng. Không nhận diện struct bằng đường dẫn package. (Đối
   chứng 06/12: bỏ nhánh struct thì `Held` của application không tới website trong `Config`.)
9. **`FreezeShared`** có `seen` cho struct `Sharer`, vì `Share()` không còn trả sớm: hai struct trỏ vòng không thành vòng
   lặp vô tận. Struct không phải `Sharer` gặp qua closure (handle database, context) vẫn bỏ qua như hôm nay.
10. Struct chỉ có một (application, website): sửa tại chỗ. Struct làm mẫu (dựng ở đầu file, dùng trong từng request):
    mỗi chữ trả bản chép, mẫu giữ nguyên.
11. Thư viện là struct Go, gói bằng `value.Struct(&T{})`. Builtins của ngôn ngữ (Math, JSON, …) giữ bảng viết tay.
12. **Phương thức không đối số trả `Value` là khoá, không phải chữ** (`x.website`, không gọi được). Hàm mở của thư viện
    vì thế viết variadic: `func (*Library) Application(options ...value.Value) value.Value`; viết `()` thì
    `application()` trong `.work` là lỗi "is not a function" (gặp 05/12).

Người viết một module bản thiết kế viết: trường `shared` và `Config`, `Share()` và `Shared()` một dòng, và
`Complete`, `Seal` khi struct là con của struct khác. Engine giữ phần còn lại ở hai chỗ: bảng chữ và `FreezeShared`/`Held`.

Nguyên mẫu đã chạy trên core (05/12, scratchpad, chưa vào `test/`); khi làm, chép thành test, đối chứng phải đỏ:

| Kịch bản | Phải ra |
|---|---|
| A. `const allowed` viết sau `.guard(write)`, request ghi `allowed` | lỗi: object chỉ đọc |
| B. `let cache` gán lại sau `.guard`, request ghi | lỗi |
| C. `website(opts)` rồi `opts.extra = 1` | được: `opts` không bị khoá nhầm |
| D. `web.guard(…)` sau `app.website(web)` | lỗi tại dòng ấy: website chỉ đọc |
| E. đã `Seal`, `const` viết sau, request ghi | lỗi |
| E'. đối chứng: `Share()` trả sớm khi cờ đã bật | lọt (phải đỏ) |

Thêm khi làm: handler của `Route` đóng băng; vòng A ↔ B dừng; handle database giữ trong closure vẫn chạy `db.list` lúc
có request.

## 5. Tenant và account: guard gắn, `context` đọc (owner 05/12)

Guard tìm, rồi gắn bằng `context.next({ tenant })` hay `context.next({ account })`: một hàm thấy đủ ba kết cục (có,
không có, lỗi) và quyết ngay ở đó. Không có chữ `.tenant(…)` hay `.account(…)`.

```js
// application.work
const web = website()
  .guard((context) => {
    const found = safe(() => domains.first(({ domains }) => domains.host === context.request.hostname));
    if (found.error) return context.status(503).text("Try again later");    // lỗi
    if (!found.value) return context.status(404).text("Domain not set up"); // không có
    return context.next({ tenant: found.value });                           // có
  })
  .routes((context) => context.request.hostname)   // bên trong apps/<khoá tenant>/
  .listen(443, 80);
```

```js
// router.work ở gốc khu cần đăng nhập
const signedIn = (context) => {
  const account = sessions.first(({ sessions }) => sessions.token === context.request.cookies.session);
  return account ? context.next({ account }) : context.redirect("/dang-nhap");
};

return router()
  .guard(signedIn)
  .view((context) => context.html(`Xin chào ${context.account.name}`));
```

1. **Tập khoá đóng:** `tenant`, `account`; thêm khoá chỉ khi có việc thật. Viết sai (`next({ acount })`) là lỗi tại dòng,
   kèm tên gần nhất.
2. **Gắn một lần mỗi request.** Gắn lại là lỗi, lời báo nêu chỗ đã gắn (`account was set at router.work:4:10 and is read
   only for the rest of the request`). Request sau bắt đầu lại, chưa gì gắn.
3. **`tenant` chỉ guard của website (host) gắn được.** Guard của app (router.work) gắn `tenant` là lỗi, kể cả khi chưa ai
   gắn: app không bao giờ chọn mình thuộc về ai. `account` thì guard đầu tiên gắn nó, của host hay của app.
4. **`next({ account: null })` là lỗi:** "chưa có" thì không gắn; mặc định đã là `null`.
5. **Đọc trên `context`, chỉ đọc:** `context.tenant`, `context.account`; chưa gắn là `null`; gán là lỗi. Không đặt trong
   `request`: `request` là thứ client gửi, còn tenant, account là thứ ta đã kiểm và tin.
6. **Tenant** là string, hay object có `id` là string (sai loại: lỗi tại dòng `next`). Khoá ấy là identity: engine dựng
   identity theo nó và nhốt `routes` trong `apps/<khoá>/`, nên một tenant không trỏ được sang thư mục của tenant khác.
   Hết guard của host mà không ai gắn tenant: identity mặc định. Tenant `null` tới bước `routes`: 404.
7. **Lỗi không bọc `safe`** đi đường chung của request: các hàm `error`, không ai trả lời thì 500; lỗi mang mã (`DATABASE`,
   …) để hàm `error` chọn được 503.
8. Guard chỉ chạy ở thư mục đặt nó: đặt guard gắn account ở khu cần đăng nhập thì trang công khai không tốn câu SQL nào.

**Chưa làm** (context hôm nay chưa có `tenant`, `account`, `next` chưa nhận object).

### Hai tầng database (owner 05/12)

Database của application là của application; database của tenant là của tenant. Tenant muốn dùng database của
application thì được application cấp, hay nhận dữ liệu qua `context`.

1. **Tầng do Engine quyết theo cấu trúc lúc nạp, không do code nói.** Website có `.routes(…)` trỏ vào
   `apps/<identity>/`: code dưới đó là tầng tenant. Không có `.routes`: thư mục site là của chính application, cùng chủ,
   cùng mức tin với application.work. Không có chữ nào (`trusted: true`, …) cho code tự lên tầng trên.
2. **Ứng dụng không có tenant thì toàn quyền:** code của nó thấy mọi connection của application, như application.work.
3. **Tenant chỉ thấy của mình:** `connection()` của tenant mở `.database/` trong gốc của tenant. Engine dựng cho mỗi gốc
   một thư viện `database` (`database.Library(files, root, label)`): gốc do Engine đặt, tên database qua
   `^[a-z][a-z0-9_]{0,62}$`, nên code không đưa đường dẫn vào được. Khoá bằng cách dựng đường dẫn, không phải ở hệ điều
   hành, và thế là đủ.
4. **Đường 1, dữ liệu qua `context`** (đa số trường hợp): guard của host tự truy vấn database của application, rồi gắn
   dữ liệu đã lọc: `context.next({ tenant: { id: row.identity, plan: row.plan } })`. Tenant đọc `context.tenant.plan`.
5. **Đường 2, cấp handle bằng khai báo trong application.work:** lời cấp nêu database nào cho identity nào. Lúc nạp,
   Engine chỉ gắn database ấy vào thư viện `database` của tenant được cấp; tenant khác gọi `connection("system")` là lỗi
   ngay lúc nạp, lời báo nói database ấy chưa cấp cho identity này. `check` liệt kê được ai dùng được database nào.
   Cách viết lời cấp và quyền ghi: **CHỜ CHỐT** (mục 10.6, 10.7).
6. **Không truyền handle qua `context`:** quyền khi ấy là chuyện của từng request, lúc nạp không thấy, và một guard viết
   sai làm handle lọt sang mọi tenant. `context.next({ db })` đã là lỗi (`plainCopy`, `module/router/context.go`:
   "is a struct of the engine, not data"); giữ nguyên.
7. Thêm `.routes` vào một application vốn không có tenant thì code cũ nào còn đọc database của application thành lỗi lúc
   nạp: lộ ra, không lặng lẽ giữ quyền cũ.

Điều 1 và 3 đã làm (02/01/2027): `website` dựng thư viện `database` và `schema` cho gốc của mỗi tenant, router.work
import `connection()` và khai bảng; site không có `.routes` mở database của application. Các site của một tenant dùng
chung file đang mở (`Tenant.Databases`), `Host.Close` đóng hết. **Chưa làm:** `connection("tên")` (trả lỗi "a later
slice", `database/connection.go`), lời cấp, và các câu ghi update, delete.

Cột `.secret()` không có trong dòng `list`, `first`, `insert` trả; điều kiện vẫn đọc nó, và chỉ `db.select(({ users }) =>
({ id: users.id, hash: users.passwordHash }))` nêu đích danh mới đọc nó ra (02/01/2027).

`db.insert(({ products }) => ({ name, price }))` đã có (02/01/2027, `database/insert.go`): một dòng mỗi câu, các cột viết thẳng ra
(`...form` và `[khoá]` là lỗi, để dữ liệu người gửi không ghi được cột người viết không nêu), kiểm theo struct trước khi ghi,
trả dòng đã ghi.

## 6. VM và context (03/12)

- `vm.New()` là giá trị: mỗi lời đặt trả bản mới; `Library` chép bảng rồi thêm, `Libraries` thêm vào, không thay. Một
  VM gốc dùng chung được giữa các goroutine.
- `vm.Run(file)` và `vm.Eval(source)` trả một `value.Value`: lỗi là Value (`IsInvalid`, `Error()` giữ `errors.Is`), kết
  quả đã đóng băng. Lỗi của Eval mang tên `eval`; Eval không có thư mục nên không import file.
- `vm` chỉ là nạp: `run` lấy máy với `Loading: true` và trần của VM, đóng băng kết quả một lần.
- Mỗi loại file một VM, một bộ thư viện:
  - application.work: `application`, `website`, `database`, `schedule`, `command`;
  - router.work: `router`, gắn theo từng file (nó gom các router của file ấy), và thứ dùng chung của tenant.

  Thư viện của VM dùng chung không giữ trạng thái của một lượt chạy.
- Context chỉ có ở lượt chạy theo event (`runtime.Options.Context`: `r.Context()` của request, context của một lượt
  lịch). Máy xem context ở lệnh đầu và mỗi 64 lệnh; dừng là `EXECUTION_CANCELLED`.
- `vm` không có `Context`: lúc nạp không làm gì để huỷ. **Chưa làm.**
- Mỗi lượt chạy có trần năng lượng và trần byte; lệnh hay hàm có sẵn mới làm ra giá trị phải tính vào trần. Lượt nạp
  router.work có trần riêng, để một file hỏng không giữ request đầu quá lâu.

## 7. Tên: một tên một nghĩa

- Import của engine này không có tiền tố `kitwork/` (`"application"`, `"router"`, `"database"`, …; 23/11). Cách viết
  `kitwork/<tên>` của engine2 không áp ở đây.
- Viết đầy đủ, không viết tắt (`button`, không `btn`).
- `database` đang có hai nghĩa: cổng của host (`module/database`, trong application.work) và dữ liệu của app (package
  `database/` ở gốc). `schedule` sẽ gặp đúng chuyện ấy: nhánh của host (`module/schedule`) và chữ của file lịch trong
  app. **CHỜ CHỐT** (mục 10.1).

## 8. Viết JS thật

- `.work` là cú pháp JS: chỗ JS ném thì `.work` ném. Cái JS nhận, engine nhận dần; cái chưa nhận báo lỗi rõ, kèm cách
  viết thay.
- Điều kiện database đọc như JS: tham số là object của mọi bảng đã khai (gọi là `tables`; tên do người
  viết đặt, như tham số của mọi hàm), không phải tên bảng.

  ```js
  db.list(({ products }) => products.status === "active");
  db.list((tables) => tables.products.status === "active");
  ```

  Dạng cũ `(products) => products.status` là lỗi kèm gợi ý viết lại. Đã làm (02/01/2027, `database/translate.go`) cho mọi
  câu; `insert` chỉ nhận `({ products }) => ({ name, price })`, vì `(tables) => ({ name })` không nói ghi vào bảng nào.
  Hai bảng trong một câu là lỗi "a later slice".

## 9. Không chậm hơn, có bằng chứng

- Đổi đường nóng (vòng lệnh, đọc thuộc tính, gọi hàm, chuỗi host) phải đo: test binary của hai bản, chạy xen kẽ và đổi
  thứ tự, kèm một lần A/A để biết nhiễu (máy này ±5–6%). engine2 (`archive/v0.2`) là thước: engine này không được chậm
  hơn. Hôm nay file tĩnh ấm chưa đạt (10,1 µs so với 4,84 µs của engine2, đo 25/11).
- Mỗi luật có test; mỗi test có đối chứng: tắt code của luật thì test phải đỏ.
- Go: chỉ thư viện chuẩn, thêm dependency phải được duyệt; map dùng chung phải có khoá; file đi bằng `io.Copy`.

## 10. Chờ owner chốt

1. Tách hai nghĩa của `database` và `schedule`.
2. Động từ: bỏ `.check()` (dòng lệnh chọn động từ); `.run()` ở cuối application.work giữ hay bỏ.
3. Import của file host: gộp một dòng hay mỗi thư viện một dòng như hôm nay.
4. Nhớ kết quả tìm tenant theo hostname để không tốn một câu SQL mỗi request: để người viết tự nhớ bằng storage, engine
   chỉ thêm khi đo thấy cần.
5. Nạp lại site khi file đổi: đổi thế hệ bằng `atomic.Pointer` (dựng cây mới xong, không lỗi, mới thay), thế hệ cũ phục
   vụ nốt request đang chạy rồi thả; bản mới lỗi thì giữ bản cũ. Thế hệ cũ đã đóng băng nên giữ lại an toàn. Hôm nay luật
   là nạp một lần mỗi thư mục; có nạp lại không, và khi nào (theo dõi file, hay một lệnh), owner chốt.
6. Cách viết lời cấp database của application cho tenant (luật 5, hai tầng database, 5): trên website
   (`web.grant("system", ["kitwork"])`), trên application, hay một danh mục như engine2
   (`databases({ system: { … }, apps: ["kitwork"] })`). Phụ thuộc mục 1 (hai nghĩa của `database`).
7. Tenant được cấp chỉ đọc, hay đọc và ghi. engine2 (11/11): cấp theo app, ghi thì không app nào. Khoá theo dòng (theo
   tenant) là chuyện riêng, để sau.
8. Node (định hướng ở mục 1): một node nhận chương trình, lệnh, file từ ai: chỉ master mà application.work của chính nó
   khai báo, hay mọi node có chứng chỉ hợp lệ.
9. Lệnh từ xa chỉ là lệnh `.work` (trong VM, có hạn mức), hay cần cả shell của hệ điều hành, và nếu cần thì là một quyền
   riêng node tự khai báo.
10. QUIC: thư viện chuẩn của Go chỉ có phần bắt tay (`crypto/tls`, `QUICConn`), không có phần truyền. Duyệt `quic-go`,
    tự viết, hay TLS 1.3 qua TCP trước với giao thức nối không phụ thuộc đường truyền.
11. Gửi chương trình đã biên dịch: hôm nay import thư viện là hằng lúc biên dịch (mục 2), nên chương trình nhúng struct
    Go và không đóng gói được. Muốn gửi thì import lưu theo tên, máy nhận gắn thư viện của chính nó lúc nạp (cũng là chỗ
    nó quyết cho thấy thư viện nào); kèm envelope có phiên bản, bộ kiểm bytecode, chữ ký. Hay gửi mã nguồn có chữ ký,
    máy nhận tự biên dịch.
12. Gọi file gốc và giá trị gốc là `application` hay `node`.

Đã chốt 05/12: luật 4 (Value vào, Value ra; cha kiểm và khoá con; `shared` của từng struct, bảng chữ từ chối một chỗ,
`Share` trả `Held`; không đóng băng ở cửa) và luật 5 (tenant, account; hai tầng database, trừ cách viết lời cấp và quyền
ghi).

## 11. Code đang lệch luật (05/12)

Mục 1–5 sửa ở bước 12.2 (06/12, chưa commit): `module/` build lại, theo luật 4 với `Config`; `Application.Run()` và
`Website.Run()` cũ chuyển ra khỏi cây (bản sao ở scratchpad của phiên), vì đụng chữ `run()` và vòng đời là của
`Engine`.

1. ~~`module/` không build: 9 lời gọi `.Err()` trong `helper.go` của command, database, router, schedule, website; từ bước
   12.1 (`value.Shared` đã gỡ) thêm `Fail`, `Failf` và chính `value.Shared`, 43 lỗi.~~
2. ~~Module còn nhúng `value.Shared` (command, database, router, schedule, website), thứ core không còn; `Application` tự giữ `err` và
   `shared` mà không ai đặt, không có `Share()`, nên `FreezeShared` không đi xuống website và guard của nó không được
   đóng băng (luật 4).~~
3. ~~Chữ trả `*T`, kiểm ở hai lúc khác nhau: application kiểm ở chữ nhưng cất lỗi vào `a.err` (không ai đọc: lỗi bị nuốt);
   website, schedule, command ghi thô rồi kiểm trong `Check() error` (luật 4).~~
4. ~~Vòng đời trong module: `Application.Run() error`, `Website.Run() error` và bốn `Check() error` (luật 3, 4).~~
5. ~~`Website` giữ trạng thái chạy (`folder`, `timezone`, `staticMemory`, `staticEnergy`, `sites sync.Map`) trong bản thiết
   kế (luật 1, 4.1).~~
6. ~~`core/value` theo `value.Shared`; `Held` chỉ đọc trường viết hoa; `FreezeShared` không có `seen`~~: sửa ở bước 12.1
   (chưa commit).
7. `run.go`: `Run` bỏ kết quả của `vm.Run`; `Engine`, `Tenant`, `Website` chưa dùng; chú thích còn nói `app.check()`
   (luật 3, mục 10.2).
8. `core/vm` còn `Context` (luật 2, 6). ~~Chưa có `Loading`; `test/database` truy vấn ngay lúc nạp~~: sửa 02/01/2027.
9. Context của router chưa có `tenant`, `account`; `next` chưa nhận object (luật 5).
10. ~~Điều kiện database lấy tên tham số làm tên bảng (luật 8)~~: sửa 02/01/2027.
11. `test/module` dùng API cũ (`vm.Read`, `engine.Serve`).
12. Repo kitwork ở trên vẫn chạy engine2 (`main.go`, application.work kiểu engine2); CLAUDE.md, docs và skill mô tả
    engine2 (`kitwork/<tên>`, `app.run()`, `app.limits`): chưa app thật nào chạy trên engine này.
13. `run.go`: `Website.statics sync.Map` giữ file tĩnh trong bộ nhớ cho mọi site; luật là `io.Copy` từ đĩa, bộ nhớ chỉ khi
    `warm` (mục 3, biên mạng 1). `host/static.go`, timeout của server và `recover` đã gỡ khỏi cây làm việc (mục 3).
14. `database`: chưa có lời cấp; `connection("tên")` trả lỗi "a later slice" (luật 5, hai tầng database). Hai tầng có từ
    02/01/2027.

## 12. Thứ tự làm: một lát dọc chạy thật trước mọi thứ ngang

Mỗi bước có test, đối chứng đỏ, và chỉ commit khi owner đồng ý. Không đổi luật module tới khi lát dọc chạy.

1. **core:** `Loading` trong máy; bảng chữ từ chối theo `Shared()`; `Held` mới; `seen` trong `FreezeShared`; gỡ
   `value.Shared`. Đo xen kẽ, có A/A. *(Xong 05/12, chưa commit: 9 đối chứng đỏ; đo trong nhiễu A/A. `module/` mất
   `value.Shared` nên hỏng thêm, tới bước 2.)*
2. **module/** theo luật 4, build lại được; `Website` bỏ trạng thái chạy. *(Xong 06/12, chưa commit: năm module với
   `Config`, router theo chữ trả `Value`; `test/router`, `test/value`, `test/vm`, `test/javascript`, `test/database`
   xanh; `test/engine`, `test/runtime`, `test/module` chờ `engine.Load`, `engine.Serve` của bước 4.)*
3. `vm` bỏ `Context`, đặt `Loading`; chữ database từ chối lúc nạp; viết lại `test/database`. Thư viện `database` theo
   tầng (luật 5, hai tầng database): application không có tenant thấy mọi connection của application, tenant chỉ thấy
   của mình; lời cấp làm sau khi mục 10.6, 10.7 chốt.
4. `Engine.Load`, `Run`, `Check`, `Command`; mở cổng tất cả hoặc không. Lấy lại từ HEAD `host/static.go` và timeout
   của `http.Server` (mục 3, biên mạng 1, 2), cùng test của chúng.
5. **Lát dọc:** `ServeHTTP` → guard của host gắn tenant → `routes` → identity → site → `Folder` → router.work → guard
   gắn account → trả lời, kèm file tĩnh và một câu đọc database, trên một app thật (demo hay shop). Trên lát ấy: hạn giờ
   `deadline` cùng sửa `look()`, cổng mỗi site, `recover` ở ranh giới tenant, lần nạp lỗi không nhớ, database đóng khi
   lượt thuê cuối trả (mục 3, biên mạng 3–7). Đo so engine2 trên chính lát ấy; chỉ khi bằng hay nhanh hơn mới chuyển
   `main.go` sang engine này.
6. Viết lại docs và skill theo engine này, để chỉ còn một sự thật.
7. Giải cấu trúc tham số; điều kiện `({ products })`.
8. Lịch, lệnh; viết lại `test/module`.
