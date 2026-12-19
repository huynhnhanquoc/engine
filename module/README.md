# `module/` — Các nhánh cấu thành chương trình Kitwork

Mỗi package trong `module/` là một `*Struct` thuần Go hoàn toàn độc lập, được biên dịch thành bảng gọi thẳng một lần qua `core/value` (`0` `reflect.Call`, `0` cấp phát bộ nhớ trên đường nóng).

## Cấu trúc thư mục

```text
module/
├── application/   # Chương trình gốc: memory, timezone, gắn các nhánh con, .run() / .check()
├── website/       # Nhánh HTTP/HTTPS đa tenant: listen, guard tầng host, routes chọn thư mục site, hooks
├── router/        # Định tuyến theo cây thư mục của từng site: Router, Folder, Context, Request, Response
├── database/      # Nhánh cấu hình cổng dữ liệu KitDB (.open, .listen, .password, .memory, .timeout)
├── schedule/      # Nhánh lịch chạy nền (.run, .memory, .energy, hooks)
└── command/       # Nhánh dòng lệnh (.name, .execute, hooks)
```

## Cách viết `application.work`

Mỗi nhánh được import từ đúng thư viện cùng tên, khởi tạo độc lập và gắn vào `application(...)`:

```js
import { application } from "application";
import { website } from "website";
import { database } from "database";
import { schedule } from "schedule";
import { command } from "command";

const web = website({ certificates: ".certificates", concurrency: 16 })
  .guard((context) => context.next())
  .routes((context) => `apps/${context.request.hostname}`)
  .listen(443, 80);

const db = database({ port: 5445, password: "secret" }).open(".database");

return application({ memory: "2gb", timezone: "Asia/Ho_Chi_Minh" })
  .website(web)
  .database(db)
  .schedule(schedule().run(".schedules"))
  .command(command("kitcli").execute({ ping: (context) => 1 }))
  .run();
```

## Cách viết `router.work` trong từng thư mục của Site

```js
import { router } from "router";

return router()
  .guard((context) => context.next())
  .view((context) => context.html("<h1>Trang chủ</h1>"))
  .post((context) => context.status(201).json({ ok: true }));
```

> **04/12: hai mục dưới đây đã bị thay** bởi `../RULES.md` (luật 3: vòng đời ở `Engine`; luật 4: module Value vào,
> Value ra, lỗi tại dòng). Giữ lại để đối chiếu tới khi owner bảo xoá; chỗ khác nhau thì `RULES.md` thắng.

## Luồng chạy từ trên xuống (`Engine` → `Module` → `value.Value`)

1. **`engine.Run(file)` / `Engine.Start(ctx)`** ở gốc repo là **nơi duy nhất** nạp `.work`, gọi `Application.Validate()`, mở các cổng TCP đã khai báo (`website`, `database`, …) rồi chuyển từng kết nối/request đến đúng nhánh phụ trách cổng đó. Toàn bộ `core/` thuần túy là ngôn ngữ + VM (không phụ thuộc `module/*`), và `module/application` thuần túy là bản khai báo cấu hình.
2. **`Website.ServeHTTP(rw, r)`** không tự mở cổng hay tạo server riêng — nó chỉ đón request từ `Engine`, chạy chuỗi sự kiện `w.handle(c) → value.Value` (guard tầng host → chọn thư mục site → `Folder.Handle(c, path)`).
3. **Kết quả sự kiện thống nhất là `value.Value`** (`Result` trả lời hoặc `Invalid` mang lỗi từ VM): `c.Send(rw, r, out)` gửi thẳng ra mạng rồi `c.Finish(...)` chạy các hook `success` / `error` / `finally`, không tốn cấp phát hay đổi qua lại `error` ↔ `Value`.

## Cách viết một module Go (30/11)

Một module là Go thường: struct, phương thức, `error`. `.work` chỉ thị, Go thực thi: mỗi chữ của `.work` là một
phương thức Go, chữ đầu viết thường (`Amount` → `amount`). Người viết module không cần biết gì về VM.

### 1. Struct

- Struct thường, trường viết thường. Không nhúng `value.Shared`, không có hàm `fail()`.
- Struct mà một chữ trả ra có một dòng `var _ = value.Struct(&T{})` trong package: dòng ấy cho Go dựng bảng gọi thẳng
  cho `T` (khoảng 30 ns một lời gọi, 0 cấp phát). Thiếu nó, chữ vẫn chạy nhưng qua reflect (khoảng 370 ns, cấp phát mỗi
  lần gọi).
- Không dùng `go generate`.

### 2. Tham số

- **Một kiểu:** viết kiểu Go: `string`, `int`, `int64`, `bool`, `*U`. Engine kiểm số đối số và loại, sai thì báo ngay
  tại dòng `.work` (và lúc biên dịch khi giá trị viết cứng).
- **Nhiều kiểu** (`"64mb"` hay `2048`, một hàm `(context) => …`): `value.Value`, một `switch` qua các kiểu được nhận,
  kiểu khác là một lỗi về nghĩa (mục 4).
- Bảng gọi thẳng của engine hiện có tham số `int`, `string`, `bool`, `[]byte`, `value.Value`; kiểu khác (`int64`,
  `float64`, `time.Duration`…) vẫn chạy, qua reflect, tới khi engine thêm case cho nó.

### 3. Chữ giữa và chữ cuối

- **Chữ giữa** ghi giá trị rồi trả `*T` để viết nối. Giá trị sai về nghĩa thì thêm một lỗi vào `errs` và chạy tiếp.
- **Chữ cuối** (`Payload`, `Run`, …) mở đầu bằng `errors.Join(x.errs...)`: có lỗi thì trả hết một lượt, chương trình
  dừng ở dòng gọi nó; không thì làm việc của nó. Trả `(kết quả, error)`.

```go
var _ = value.Struct(&Napas{})

type Napas struct {
	bin, account, info string
	amount             int64
	errs               []error
}

func (n *Napas) Amount(vnd int64) *Napas {
	c := n.next() // napas là mẫu: trả bản chép (mục 5)
	c.amount = vnd
	if vnd < 0 {
		c.errs = append(c.errs, value.Errorf(value.RangeCode, "napas.amount: %d is negative", vnd))
	}
	return c
}

func (n *Napas) Payload() (string, error) {
	if err := errors.Join(n.errs...); err != nil {
		return "", err
	}
	return build(n), nil
}
```

### 4. Lỗi

- `error` của Go: `errors.New`, `fmt.Errorf`; `value.Errorf(value.RangeCode, …)` khi `.work` cần đọc `error.code`.
  `value.Fail`, `value.Invalid`, `value.Error` là của engine, không dùng trong module.
- Câu báo tiếng Anh, nêu chữ và giá trị sai: `napas.amount: -5 is negative`. Lỗi được báo ở chữ cuối, nên câu báo phải
  tự nói chỗ sai.
- Sai loại tham số không vào `errs`: engine báo ngay tại dòng, trước khi phương thức chạy.
- Chữ cuối quên `errors.Join` là lỗi bị nuốt: mỗi module có một test cho đường lỗi của chữ cuối.

### 5. Sửa tại chỗ hay trả bản mới

- **Struct chỉ có một** (application, website): sửa tại chỗ, trả chính nó, 0 cấp phát.
- **Struct làm mẫu** (napas: dựng ở đầu file, điền số tiền trong từng request): mỗi chữ trả một bản chép, mẫu giữ
  nguyên; bản chép cắt sát `errs` (`errs[:len(errs):len(errs)]`) để hai nhánh cùng mẫu không ghi đè lỗi của nhau. Một
  cấp phát mỗi chữ.

### 6. Gọi từ Go

- Package có hàm mở chuỗi (`napas.Bank(…)`), `Library` chỉ gọi lại hàm ấy: code Go dùng module như mọi thư viện Go,
  test module là test Go thường.

### Chưa chốt, phía engine

- Nhận chữ trả `(string, error)`, `(int, error)`…: hiện chỉ `*T`, `(*T, error)`, `value.Value` là chữ, và
  `test/value/assign_test.go` giữ luật ấy; tới khi đổi, chữ cuối trả `(value.Value, error)`.
- Thêm `func(*T, int64) *T` vào bảng gọi thẳng (số tiền, số đếm lớn).
- Lỗi không mã thành `FAIL` khi engine đổi nó sang `Value`.
- Một `recover` mỗi lượt chạy: panic của module thành lỗi ở dòng `.work`, không làm sập host.
- Câu báo dùng tên import (`napas.bank`), không phải tên struct cửa vào (`library.bank`).
- Engine báo lúc boot khi một struct thiếu dòng `var _ = value.Struct(&T{})`.
- Thay chỗ `value.Shared` cho việc chặn sửa một struct dựng lúc boot trong lúc phục vụ: đề xuất là bước kiểm lúc biên
  dịch, không tốn gì lúc chạy.
