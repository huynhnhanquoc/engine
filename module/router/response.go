package router

import (
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/render/html"
)

const (
	textType  = "text/plain; charset=utf-8"
	htmlType  = "text/html; charset=utf-8"
	cssType   = "text/css; charset=utf-8"
	svgType   = "image/svg+xml; charset=utf-8"
	jsonType  = "application/json; charset=utf-8"
	octetType = "application/octet-stream"
)

// Slice header dựng sẵn một lần (len == cap == 1): gán vào http.Header tốn 0 cấp phát.
var (
	textHeader    = []string{textType}
	htmlHeader    = []string{htmlType}
	cssHeader     = []string{cssType}
	svgHeader     = []string{svgType}
	jsonHeader    = []string{jsonType}
	octetHeader   = []string{octetType}
	nosniffHeader = []string{"nosniff"}
	noStoreHeader = []string{"no-store"}

	resultShape  = value.NewShape([]string{"status", "error"})
	failureShape = value.NewShape([]string{"code", "message", "at"})
)

// Response là cái đi ra của một request: thuần kiểu Go (status, contentType, body, headers, cookies, fault).
// Mọi chữ chỉnh và trả lời chỉ ghi vào struct rồi trả *Response; Write kiểm một lần trước khi gửi ra mạng.
type Response struct {
	machine *runtime.Machine
	page    *html.Page  // content.ui của thư mục đang trả lời, cho .view; nil khi thư mục không có
	about   html.Head   // meta của các router đã đi qua, và đường dẫn đang xem
	self    value.Value // chính nó trong VM (Context dựng một lần), chữ trả lại để nối chuỗi

	word        string            // chữ trả lời đã gọi ("text", "json", "redirect", "error"…); "" là chưa trả lời
	status      int               // mã HTTP người viết đặt; 0 là lấy mặc định theo word lúc gửi
	contentType string            // kiểu .type(…) người viết đặt; "" là lấy mặc định theo word
	body        string            // thân chuỗi, đường dẫn redirect, hay lời báo lỗi
	errMessage  string            // lời báo riêng cho hook error (khi khác body gửi khách)
	raw         []byte            // thân nhị phân (.bytes), hay HTML đã vẽ (.view)
	headers     map[string]string // các header khác (.header, .headers, Allow)
	cookies     []*http.Cookie    // các Set-Cookie (.cookie)

	errCode string      // mã lỗi sau gửi ("REFUSED", "NOT_FOUND", "METHOD_NOT_ALLOWED")
	fault   error       // lỗi đầu tiên ghi nhận khi gọi chữ sai
	invalid value.Value // lỗi Invalid trả thẳng từ VM (giữ nguyên Code, Message, At, 0 cấp phát)
	summary value.Value // { status, error } dựng lười khi hook đọc context.response

	sent      bool // Write đã gửi
	engine    bool // câu trả lời của engine (OPTIONS, 404, 405, 500)
	secure    bool // request qua TLS (mặc định Secure cho cookie)
	guarding  bool // đang chạy guard (cho phép gọi .error)
	hostGuard bool // đang chạy guard của cửa website ở tầng host
}

// --- 1. Chữ của response trong .work (ba dạng nền: nhận Value, tự kiểm, trả chính nó) ---

func (r *Response) Status(arguments ...value.Value) value.Value {
	code, failure := oneInteger("response.status", arguments)
	if failure.IsInvalid() {
		return failure
	}
	r.setStatus(code)
	return r.self
}

func (r *Response) Header(arguments ...value.Value) value.Value {
	name, val, failure := twoTexts("response.header", arguments)
	if failure.IsInvalid() {
		return failure
	}
	r.addHeader(name, val)
	return r.self
}

func (r *Response) Type(arguments ...value.Value) value.Value {
	return r.answer("response.type", arguments, (*Response).setType)
}
func (r *Response) Text(arguments ...value.Value) value.Value {
	return r.answer("response.text", arguments, (*Response).text)
}
func (r *Response) Html(arguments ...value.Value) value.Value {
	return r.answer("response.html", arguments, (*Response).html)
}
func (r *Response) Css(arguments ...value.Value) value.Value {
	return r.answer("response.css", arguments, (*Response).css)
}
func (r *Response) Svg(arguments ...value.Value) value.Value {
	return r.answer("response.svg", arguments, (*Response).svg)
}
func (r *Response) Redirect(arguments ...value.Value) value.Value {
	return r.answer("response.redirect", arguments, (*Response).redirect)
}
func (r *Response) Error(arguments ...value.Value) value.Value {
	return r.answer("response.error", arguments, (*Response).refuse)
}
func (r *Response) Headers(fields value.Value) value.Value { r.setHeaders(fields); return r.self }
func (r *Response) Bytes(data value.Value) value.Value     { r.bytes(data); return r.self }
func (r *Response) Json(data value.Value) value.Value      { r.json(data); return r.self }
func (r *Response) View(data value.Value) value.Value      { r.view(data); return r.self }

// answer là một chữ nhận một chuỗi rồi ghi bằng set.
func (r *Response) answer(word string, arguments []value.Value, set func(*Response, string) *Response) value.Value {
	s, failure := oneText(word, arguments)
	if failure.IsInvalid() {
		return failure
	}
	set(r, s)
	return r.self
}

// --- 2. Chỉnh câu trả lời ---

func (r *Response) setStatus(code int) *Response {
	if r.sent {
		return r.late("status")
	}
	r.status = code
	return r
}

func (r *Response) setType(mediaType string) *Response {
	if r.sent {
		return r.late("type")
	}
	r.contentType = mediaType
	return r
}

func (r *Response) addHeader(name, val string) *Response {
	if r.sent {
		return r.late("header")
	}
	r.setHeader(name, val)
	return r
}

func (r *Response) setHeaders(fields value.Value) *Response {
	if r.sent {
		return r.late("headers")
	}
	if !fields.IsObject() {
		return r.fail(value.Errorf(value.TypeCode, `response.headers(fields) takes an object like { "Cache-Control": "no-store" }, got %s`, fields.Typeof()))
	}
	for _, key := range fields.ReadKeys() {
		val, _ := fields.Get(key)
		if !val.IsString() {
			return r.fail(value.Errorf(value.TypeCode, "response.header(%q, value) takes a string, got %s", key, val.Typeof()))
		}
		r.setHeader(key, val.String())
	}
	return r
}

// --- 3. Trả lời (mọi chữ đổ về reply) ---

func (r *Response) text(s string) *Response     { return r.reply("text", s) }
func (r *Response) html(s string) *Response     { return r.reply("html", s) }
func (r *Response) css(s string) *Response      { return r.reply("css", s) }
func (r *Response) svg(s string) *Response      { return r.reply("svg", s) }
func (r *Response) redirect(u string) *Response { return r.reply("redirect", u) }

func (r *Response) bytes(data value.Value) *Response {
	if r.sent {
		return r.late("bytes")
	}
	if !data.IsBytes() {
		r.fail(value.Errorf(value.TypeCode, "context.bytes(data) takes bytes, got %s", data.Typeof()))
	} else {
		r.raw = data.Bytes()
	}
	return r.reply("bytes", "")
}

func (r *Response) json(data value.Value) *Response {
	if r.sent {
		return r.late("json")
	}
	encoded := global.Stringify(r.machine, data)
	if encoded.IsInvalid() {
		r.fail(encoded.Error())
	} else if !encoded.IsString() {
		r.fail(value.Errorf(value.TypeCode, "context.json(data): %s has no JSON: write an object, an array, a string, a number, a boolean or null", data.Typeof()))
	}
	return r.reply("json", encoded.String())
}

// view vẽ content.ui của thư mục với data, một object. Vẽ xong hết trên máy của request rồi mới ghi vào câu trả lời: trang
// lỗi giữa chừng là 500, không bao giờ là nửa trang.
func (r *Response) view(data value.Value) *Response {
	if r.reply("view", ""); r.fault != nil {
		return r
	}
	if r.page == nil {
		return r.fail(value.Errorf(value.TypeCode, "context.view(data) draws the content.ui of the folder, and this folder has none"))
	}
	drawn, failure := r.page.Draw(r.machine, data, r.about)
	if failure.IsInvalid() {
		return r.fail(failure.Error())
	}
	r.raw = drawn
	return r
}

func (r *Response) refuse(reason string) *Response {
	if r.sent {
		return r.late("error")
	}
	if !r.guarding {
		r.fail(value.Errorf(value.TypeCode, "context.error(…) is a guard's word: in a handler, answer with context.status(4xx).json(…) or .text(…)"))
	} else if reason == "" {
		r.fail(value.Errorf(value.TypeCode, "context.error(reason) takes a non-empty string"))
	}
	r.errCode = "REFUSED"
	return r.reply("error", reason)
}

// --- 4. Hạt nhân ghi nhận & Kiểm tra trước khi gửi ---

func (r *Response) reply(word, body string) *Response {
	if r.sent {
		return r.late(word)
	}
	if r.hostGuard && word != "redirect" && word != "error" {
		return r.fail(value.Errorf(value.TypeCode, "context.%s answers in a site: a guard of the host says next(), error(reason) or redirect(url)", word))
	}
	if r.word != "" {
		return r.fail(value.Errorf(value.TypeCode, "context.%s(…) after context.%s(…): one answer per response", word, r.word))
	}
	r.word, r.body = word, body
	return r
}

func (r *Response) fail(err error) *Response {
	if r.fault == nil && err != nil {
		r.fault = err
	}
	return r
}

func (r *Response) late(word string) *Response {
	return r.fail(value.Errorf(value.TypeCode, "context.%s(…): the response is already sent; after it, read context.response.status and context.response.error", word))
}

func (r *Response) putHeader(canonical, val string) {
	if r.headers == nil {
		r.headers = make(map[string]string, 2)
	}
	r.headers[canonical] = val
}

func (r *Response) setHeader(name, val string) {
	if !isHeaderToken(name) {
		r.fail(value.Errorf(value.TypeCode, "response.header(%q, …): %q is not a header name", name, name))
		return
	}
	if strings.ContainsFunc(val, func(c rune) bool { return c < 0x20 && c != '\t' || c == 0x7f }) {
		r.fail(value.Errorf(value.TypeCode, "response.header(%q, value): the value has a control character (a new line?)", name))
		return
	}
	canonical := http.CanonicalHeaderKey(name)
	switch canonical {
	case "Content-Type":
		r.fail(value.Errorf(value.TypeCode, "response.header(%q, …): set Content-Type with context.type(…)", canonical))
	case "Set-Cookie":
		r.fail(value.Errorf(value.TypeCode, "response.header(%q, …): set cookies with context.cookie(…)", canonical))
	case "Location":
		r.fail(value.Errorf(value.TypeCode, "response.header(%q, …): redirect with context.redirect(…)", canonical))
	case "Allow", "Content-Length", "Transfer-Encoding":
		r.fail(value.Errorf(value.TypeCode, "response.header(%q, …): %s is written by the engine", canonical, canonical))
	default:
		r.putHeader(canonical, val)
	}
}

func (r *Response) check() error {
	if r.fault != nil {
		return r.fault
	}
	if r.status != 0 && (r.status < 200 || r.status > 599) {
		return value.Errorf(value.RangeCode, "context.status(%d): a status is from 200 to 599", r.status)
	}
	if ct := r.contentType; ct != "" {
		if r.word == "json" {
			if ct != jsonType && ct != "application/json" {
				return value.Errorf(value.TypeCode, "context.type(%q).json(…): json sets its own type (%s)", ct, jsonType)
			}
			r.contentType = ""
		} else if !isMediaType(ct) {
			return value.Errorf(value.TypeCode, "context.type(%q) is not a media type: write type/subtype, like \"text/csv\"", ct)
		}
	}
	switch r.word {
	case "redirect":
		switch {
		case hasControl(r.body):
			return value.Errorf(value.TypeCode, "context.redirect(url): the address has a control character (a new line?)")
		case !r.hostGuard && (!strings.HasPrefix(r.body, "/") || strings.HasPrefix(r.body, "//") || strings.HasPrefix(r.body, `/\`)):
			return value.Errorf(value.TypeCode, "context.redirect(%q): a site redirects within its host: write a path like /login", r.body)
		case r.hostGuard && !isHostRedirectURL(r.body):
			return value.Errorf(value.TypeCode, "context.redirect(%q): invalid redirect URL", r.body)
		case r.status != 0 && !isRedirect(r.status):
			if r.hostGuard {
				return value.Errorf(value.RangeCode, "context.status(%d).redirect(…): a redirect is a 3xx", r.status)
			}
			return value.Errorf(value.RangeCode, "context.status(%d).redirect(…): a redirect is 301, 302, 303, 307 or 308", r.status)
		}
	case "error":
		if r.hostGuard && r.status == http.StatusOK {
			return value.Errorf(value.RangeCode, "context.status(200): a guard answers with 3xx then redirect(url), or 4xx then error(reason)")
		}
		if r.status != 0 && (r.status < 400 || r.status > 499) {
			return value.Errorf(value.RangeCode, "context.status(%d).error(…): a refusal is a 4xx", r.status)
		}
	default:
		if r.status >= 300 && r.status <= 399 {
			return value.Errorf(value.RangeCode, "context.status(%d).%s(…): a 3xx is a redirect (301, 302, 303, 307 or 308)", r.status, r.word)
		}
		if r.status == http.StatusNoContent && (r.body != "" || len(r.raw) > 0) {
			return value.Errorf(value.TypeCode, `context.status(204).%s(…): a 204 has no body: write context.status(204).text("")`, r.word)
		}
	}
	return nil
}

// --- 5. Câu trả lời của Engine (404, 405, OPTIONS, 500) & Ghi HTTP ---

func (r *Response) answered() bool { return r.word != "" }
func (r *Response) failed() bool   { return r.errCode != "" || r.word == "fail" }

func (r *Response) notFound(message string) {
	r.word, r.engine, r.status, r.errCode, r.body, r.contentType = "text", true, http.StatusNotFound, "NOT_FOUND", message, ""
}

func (r *Response) notFoundDetail(body, detail string) {
	r.notFound(body)
	r.errMessage = detail
}

func (r *Response) notAllowed(method, path, allow string) {
	r.word, r.engine, r.status, r.errCode, r.body, r.contentType = "text", true, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "no "+method+" handler at "+path, ""
	r.putHeader("Allow", allow)
}

func (r *Response) options(allow string) {
	r.word, r.engine, r.status = "options", true, http.StatusNoContent
	r.putHeader("Allow", allow)
}

// file trả một file có tên theo nội dung: trình duyệt giữ nó mãi, không hỏi lại.
func (r *Response) file(file html.File) {
	r.word, r.engine, r.status, r.contentType, r.raw = "bytes", true, http.StatusOK, file.Type, file.Content
	r.putHeader("Cache-Control", "public, max-age=31536000, immutable")
}

func (r *Response) Fail(err error) {
	if r.sent {
		return
	}
	*r = Response{machine: r.machine, self: r.self, secure: r.secure, word: "fail", engine: true, status: http.StatusInternalServerError, fault: err}
}

func (r *Response) failValue(inv value.Value) {
	if r.sent {
		return
	}
	*r = Response{machine: r.machine, self: r.self, secure: r.secure, word: "fail", engine: true, status: http.StatusInternalServerError, invalid: inv}
}

func (r *Response) Write(w http.ResponseWriter, request *http.Request) {
	if r.sent {
		return
	}
	if !r.engine {
		if err := r.check(); err != nil {
			r.Fail(err)
		}
	}
	if r.status == 0 {
		switch r.word {
		case "redirect":
			r.status = http.StatusFound
		case "error":
			r.status = http.StatusForbidden
		default:
			r.status = http.StatusOK
		}
	}
	r.sent = true
	h := w.Header()
	r.writeCookies(h)
	for k, v := range r.headers {
		h[k] = []string{v}
	}
	if r.word == "redirect" {
		h.Set("Location", r.body)
		w.WriteHeader(r.status)
		r.body = ""
		return
	}
	if r.failed() {
		h["Cache-Control"] = noStoreHeader
	}
	h["X-Content-Type-Options"] = nosniffHeader
	empty := r.status < 200 || r.status == http.StatusNoContent || r.status == http.StatusNotModified
	if !empty {
		h["Content-Type"] = contentTypeHeader(r.word, r.contentType)
	}
	w.WriteHeader(r.status)
	if !empty && request.Method != http.MethodHead {
		switch r.word {
		case "bytes", "view":
			w.Write(r.raw)
		case "fail":
			io.WriteString(w, http.StatusText(http.StatusInternalServerError))
		default:
			io.WriteString(w, r.body)
		}
	}
	r.raw = nil
	if !r.failed() {
		r.body = ""
	}
}

func (r *Response) after() value.Value {
	if r.summary.IsObject() {
		return r.summary
	}
	errObj := value.Null()
	if r.failed() {
		code, msg, at := r.errCode, r.body, ""
		if r.errMessage != "" {
			msg = r.errMessage
		}
		if r.word == "fail" {
			v := r.invalid
			if !v.IsInvalid() {
				v = value.Error(r.fault)
			}
			code, msg, at = v.Code(), v.Message(), v.Location()
		}
		errObj = value.ObjectFrom(failureShape, []value.Value{orNull(code), value.String(msg), orNull(at)}).Freeze()
	}
	r.summary = value.ObjectFrom(resultShape, []value.Value{value.Number(float64(r.status)), errObj}).Freeze()
	return r.summary
}

func contentTypeHeader(word, custom string) []string {
	if custom != "" {
		return []string{custom}
	}
	switch word {
	case "html", "view":
		return htmlHeader
	case "css":
		return cssHeader
	case "svg":
		return svgHeader
	case "json":
		return jsonHeader
	case "bytes":
		return octetHeader
	default:
		return textHeader
	}
}

func orNull(s string) value.Value {
	if s == "" {
		return value.Null()
	}
	return value.String(s)
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(c rune) bool { return c < 0x20 || c == 0x7f })
}

func isMediaType(s string) bool {
	if s == "" || hasControl(s) {
		return false
	}
	media, _, err := mime.ParseMediaType(s)
	return err == nil && strings.Contains(media, "/")
}

func isRedirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func isHostRedirectURL(u string) bool {
	if strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") && !strings.HasPrefix(u, `/\`) {
		return true
	}
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}

func isHeaderToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0) {
			return false
		}
	}
	return true
}
