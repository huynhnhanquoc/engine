package router

import (
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Request là cái đi vào của một request: các khoá và chữ đọc trên *http.Request.
type Request struct {
	machine  *runtime.Machine
	http     *http.Request
	method   string      // chữ thường, HEAD là "get" để khớp route
	hostname string      // tên miền chữ thường, bỏ cổng
	query    url.Values  // phân tích lười lần đầu gọi request.query
	headers  value.Value // object các header đã khoá, dựng lười
	cookies  value.Value // object các cookie đã khoá, dựng lười
	body     body        // thân đã đọc (body.go)
	set      []entry     // các khoá context.next({ … }) gắn vào request
	inline   [2]entry
}

type entry struct {
	key  string
	item value.Value
}

func (q *Request) Key(name string) value.Value {
	if item, found := q.entry(name); found {
		return item
	}
	names := strings.Split(value.WordsOf(q).Names(), ", ")
	for _, e := range q.set {
		names = append(names, e.key)
	}
	return value.Fail(value.TypeCode, "request has no key %q: %s; a guard adds a key with context.next({ %s })",
		name, strings.Join(names, ", "), name)
}

func (q *Request) entry(name string) (value.Value, bool) {
	for _, e := range q.set {
		if e.key == name {
			return e.item, true
		}
	}
	return value.Value{}, false
}

func (q *Request) has(name string) bool {
	words := value.WordsOf(q)
	_, isKey := words.Key(name)
	_, isWord := words.Word(name)
	_, isSet := q.entry(name)
	return isKey || isWord || isSet
}

func (q *Request) Http() *http.Request { return q.http }

// --- 1. Các khoá đọc ---

func (q *Request) Method() value.Value   { return value.String(q.http.Method) }
func (q *Request) Path() value.Value     { return value.String(q.http.URL.Path) }
func (q *Request) Host() value.Value     { return value.String(q.http.Host) }
func (q *Request) Hostname() value.Value { return value.String(q.hostname) }
func (q *Request) Scheme() value.Value   { return value.String(q.scheme()) }
func (q *Request) Secure() value.Value   { return value.Boolean(q.http.TLS != nil) }
func (q *Request) Url() value.Value {
	return value.String(q.scheme() + "://" + q.http.Host + q.http.URL.RequestURI())
}

func (q *Request) Search() value.Value {
	if q.http.URL.RawQuery == "" {
		return value.String("")
	}
	return value.String("?" + q.http.URL.RawQuery)
}

func (q *Request) Ip() value.Value {
	ip := withoutPort(q.http.RemoteAddr)
	if addr, err := netip.ParseAddr(ip); err == nil && addr.Is4In6() {
		return value.String(addr.Unmap().String())
	}
	return value.String(ip)
}

func (q *Request) UserAgent() value.Value { v, _ := q.header("User-Agent"); return value.String(v) }
func (q *Request) Referer() value.Value   { v, _ := q.header("Referer"); return value.String(v) }

func (q *Request) Headers() value.Value {
	if q.headers.IsUndefined() {
		h := value.Object()
		h.Set("host", value.String(q.http.Host))
		for name, values := range q.http.Header {
			if len(values) > 0 {
				h.Set(strings.ToLower(name), value.String(values[0]))
			}
		}
		q.headers = h.Freeze()
	}
	return q.headers
}

func (q *Request) Cookies() value.Value {
	if q.cookies.IsUndefined() {
		c := value.Object()
		for _, ck := range q.http.Cookies() {
			if _, exists := c.Get(ck.Name); !exists {
				c.Set(ck.Name, value.String(ck.Value))
			}
		}
		q.cookies = c.Freeze()
	}
	return q.cookies
}

// --- 2. Các chữ đọc (Query, Header; thân ở body.go) ---

func (q *Request) Query(arguments ...value.Value) value.Value {
	return q.queryOf("request.query", arguments)
}
func (q *Request) Header(arguments ...value.Value) value.Value {
	name, failure := oneText("request.header", arguments)
	if failure.IsInvalid() {
		return failure
	}
	return q.header1(name)
}

// queryOf là request.query(name) và context.query(name) (word là tên chữ cho lời báo).
func (q *Request) queryOf(word string, arguments []value.Value) value.Value {
	name, failure := oneText(word, arguments)
	if failure.IsInvalid() {
		return failure
	}
	if q.query == nil {
		q.query = q.http.URL.Query()
	}
	return value.String(q.query.Get(name))
}

// header1 là giá trị đầu của header name, null khi không có.
func (q *Request) header1(name string) value.Value {
	if strings.EqualFold(name, "host") {
		return value.String(q.http.Host)
	}
	if found, ok := q.header(name); ok {
		return value.String(found)
	}
	return value.Null()
}

func (q *Request) cookie(name value.Value) value.Value {
	if !name.IsString() {
		return value.Fail(value.TypeCode, "context.cookie(name) takes the name as a string, got %s", name.Typeof())
	}
	if item, found := q.Cookies().Get(name.String()); found {
		return item
	}
	return value.Null()
}

// --- 3. Chữ chỉ dẫn & giữ chỗ chưa phục vụ ---

func (q *Request) Cookie(value.Value) value.Value {
	return value.Fail(value.TypeCode, "request.cookie(name) is written context.cookie(name): one argument reads the cookie the browser sent, two or three set one")
}
func (q *Request) Params(value.Value) value.Value {
	return value.Fail(value.TypeCode, "request.params(name) is not served yet: a folder has no parameter segment yet")
}
func (q *Request) Body(value.Value) value.Value {
	return value.Fail(value.TypeCode, "request.body() is not served yet: read the body with request.json(), text(), bytes() or form(name)")
}
func (q *Request) File(value.Value) value.Value {
	return value.Fail(value.TypeCode, "request.file(name) is not served yet: uploads are not written yet")
}
func (q *Request) Files(value.Value) value.Value {
	return value.Fail(value.TypeCode, "request.files(name) is not served yet: uploads are not written yet")
}

func (q *Request) scheme() string {
	if q.http.TLS != nil {
		return "https"
	}
	return "http"
}

// header chuẩn hoá tên ASCII ngắn trên mảng stack 64 byte để tra http.Header không cấp phát.
func (q *Request) header(name string) (string, bool) {
	var canonical [64]byte
	if len(name) == 0 || len(name) > len(canonical) {
		return firstOf(q.http.Header.Values(name))
	}
	upper := true
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case 'a' <= c && c <= 'z':
			if upper {
				c -= 'a' - 'A'
			}
		case 'A' <= c && c <= 'Z':
			if !upper {
				c += 'a' - 'A'
			}
		case '0' <= c && c <= '9', c == '-':
		default:
			return firstOf(q.http.Header.Values(name))
		}
		canonical[i] = c
		upper = c == '-'
	}
	return firstOf(q.http.Header[string(canonical[:len(name)])])
}

func firstOf(values []string) (string, bool) {
	if len(values) == 0 {
		return "", false
	}
	return values[0], true
}

func withoutPort(s string) string {
	if strings.HasPrefix(s, "[") {
		if end := strings.IndexByte(s, ']'); end > 0 {
			return s[1:end]
		}
		return s
	}
	if i := strings.IndexByte(s, ':'); i >= 0 && strings.IndexByte(s[i+1:], ':') < 0 {
		return s[:i]
	}
	return s
}

func lowerMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead:
		return "get"
	case http.MethodPost:
		return "post"
	case http.MethodPut:
		return "put"
	case http.MethodPatch:
		return "patch"
	case http.MethodDelete:
		return "delete"
	case http.MethodOptions:
		return "options"
	}
	return strings.ToLower(method)
}
