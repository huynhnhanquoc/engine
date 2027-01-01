package router

import (
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Context là ngữ cảnh của một request HTTP: giữ máy ảo của lượt chạy cùng req (Request) và res (Response) trong một khối nhớ Pool.
type Context struct {
	machine *runtime.Machine
	req     Request
	res     Response

	self, reqVal, resVal value.Value
	hostGuard            bool

	passed       []*Router
	passedInline [4]*Router
}

var contexts = sync.Pool{New: func() any {
	c := new(Context)
	c.self, c.reqVal, c.resVal = value.Struct(c), value.Struct(&c.req), value.Struct(&c.res)
	return c
}}

func NewContext(m *runtime.Machine, r *http.Request) *Context {
	c := contexts.Get().(*Context)
	c.machine = m
	c.req = Request{machine: m, http: r}
	if r != nil {
		c.req.method = lowerMethod(r.Method)
		c.req.hostname = strings.ToLower(withoutPort(r.Host))
	}
	c.req.set = c.req.inline[:0]
	c.res = Response{machine: m, self: c.resVal, secure: r != nil && r.TLS != nil}
	c.hostGuard = false
	c.passed = c.passedInline[:0]
	return c
}

func Release(c *Context) {
	c.machine = nil
	c.req, c.res = Request{}, Response{}
	c.hostGuard = false
	clear(c.passedInline[:])
	c.passed = nil
	contexts.Put(c)
}

func runOf(m *runtime.Machine) *runtime.Machine { return m }

func (c *Context) Fail(err error)                               { c.res.Fail(err) }
func (c *Context) Write(w http.ResponseWriter, r *http.Request) { c.res.Write(w, r) }
func (c *Context) Send(w http.ResponseWriter, r *http.Request, out value.Value) {
	if out.IsInvalid() {
		c.res.failValue(out)
	}
	c.res.Write(w, r)
}
func (c *Context) Finish(success, errors, finally []value.Value) {
	After(c)
	Hooks(c, c.res.failed(), success, errors, finally)
}
func (c *Context) markSent()         { c.res.sent = true }
func (c *Context) this() value.Value { return c.self }

func Call(c *Context, fn value.Value) value.Value {
	return c.machine.Call(fn, c.self)
}
func NotFound(c *Context, message string) value.Value {
	c.res.notFound(message)
	return c.self
}
func NotFoundDetail(c *Context, body, detail string) value.Value {
	c.res.notFoundDetail(body, detail)
	return c.self
}
func SetHostGuard(c *Context, on bool) { c.hostGuard, c.res.hostGuard = on, on }

// --- 1. Thuộc tính & Chữ đọc từ Request ---

func (c *Context) Request() value.Value { return c.reqVal }
func (c *Context) Response() value.Value {
	if c.res.sent {
		return c.res.after()
	}
	if c.hostGuard {
		return value.Fail(value.TypeCode, "context.response is read after the response is sent")
	}
	return c.resVal
}

func (c *Context) Method() value.Value    { return c.req.Method() }
func (c *Context) Path() value.Value      { return c.req.Path() }
func (c *Context) Host() value.Value      { return c.req.Host() }
func (c *Context) Hostname() value.Value  { return c.req.Hostname() }
func (c *Context) Scheme() value.Value    { return c.req.Scheme() }
func (c *Context) Secure() value.Value    { return c.req.Secure() }
func (c *Context) Url() value.Value       { return c.req.Url() }
func (c *Context) Search() value.Value    { return c.req.Search() }
func (c *Context) Ip() value.Value        { return c.req.Ip() }
func (c *Context) UserAgent() value.Value { return c.req.UserAgent() }
func (c *Context) Referer() value.Value   { return c.req.Referer() }
func (c *Context) Headers() value.Value   { return c.req.Headers() }
func (c *Context) Cookies() value.Value   { return c.req.Cookies() }
func (c *Context) Query(arguments ...value.Value) value.Value {
	return c.req.queryOf("context.query", arguments)
}
func (c *Context) Form(arguments ...value.Value) value.Value {
	return c.req.form("context.form", arguments)
}
func (c *Context) Params(v value.Value) value.Value { return c.req.Params(v) }
func (c *Context) Body(v value.Value) value.Value   { return c.req.Body(v) }
func (c *Context) File(v value.Value) value.Value   { return c.req.File(v) }
func (c *Context) Files(v value.Value) value.Value  { return c.req.Files(v) }

// --- 2. Chữ chỉnh & Trả lời từ Response (luôn trả chính context) ---

func (c *Context) Status(arguments ...value.Value) value.Value {
	code, failure := oneInteger("context.status", arguments)
	if failure.IsInvalid() {
		return failure
	}
	c.res.setStatus(code)
	return c.self
}

func (c *Context) Type(arguments ...value.Value) value.Value {
	return c.answer("context.type", arguments, (*Response).setType)
}
func (c *Context) Text(arguments ...value.Value) value.Value {
	return c.answer("context.text", arguments, (*Response).text)
}
func (c *Context) Html(arguments ...value.Value) value.Value {
	return c.answer("context.html", arguments, (*Response).html)
}
func (c *Context) Css(arguments ...value.Value) value.Value {
	return c.answer("context.css", arguments, (*Response).css)
}
func (c *Context) Svg(arguments ...value.Value) value.Value {
	return c.answer("context.svg", arguments, (*Response).svg)
}
func (c *Context) Redirect(arguments ...value.Value) value.Value {
	return c.answer("context.redirect", arguments, (*Response).redirect)
}
func (c *Context) Error(arguments ...value.Value) value.Value {
	return c.answer("context.error", arguments, (*Response).refuse)
}
func (c *Context) Bytes(data value.Value) value.Value { c.res.bytes(data); return c.self }
func (c *Context) Json(data value.Value) value.Value  { c.res.json(data); return c.self }
func (c *Context) View(data value.Value) value.Value  { c.res.view(data); return c.self }

// answer là một chữ nhận một chuỗi rồi ghi vào Response bằng set.
func (c *Context) answer(word string, arguments []value.Value, set func(*Response, string) *Response) value.Value {
	s, failure := oneText(word, arguments)
	if failure.IsInvalid() {
		return failure
	}
	set(&c.res, s)
	return c.self
}

func (c *Context) Header(arguments ...value.Value) value.Value {
	switch len(arguments) {
	case 1:
		if !arguments[0].IsString() {
			return value.Fail(value.TypeCode, "context.header(name) takes the name as a string, got %s", arguments[0].Typeof())
		}
		return c.req.header1(arguments[0].String())
	case 2:
		if !arguments[0].IsString() || !arguments[1].IsString() {
			return value.Fail(value.TypeCode, "context.header(name, value) takes two strings, got (%s, %s)", arguments[0].Typeof(), arguments[1].Typeof())
		}
		c.res.addHeader(arguments[0].String(), arguments[1].String())
		return c.self
	}
	return value.Fail(value.TypeCode, "context.header takes (name) to read a request header, or (name, value) to set a response header, got %d arguments", len(arguments))
}

func (c *Context) Cookie(arguments ...value.Value) value.Value {
	switch len(arguments) {
	case 1:
		return c.req.cookie(arguments[0])
	case 2, 3:
		c.res.cookie(arguments)
		return c.self
	}
	return value.Fail(value.TypeCode, "context.cookie takes (name) to read a cookie, or (name, value, options?) to set one, got %d arguments", len(arguments))
}

// --- 3. Khoá động & context.next(keys?) ---

func (c *Context) Key(name string) value.Value {
	if item, found := c.req.entry(name); found {
		return item
	}
	names := strings.Split(value.WordsOfValue(c.self).Names(), ", ")
	for _, e := range c.req.set {
		names = append(names, e.key)
	}
	return value.Fail(value.TypeCode, "context has no key %q: %s; a guard adds a key with context.next({ %s })",
		name, strings.Join(names, ", "), name)
}

const maxNextDepth = 64

func (c *Context) Next(keys value.Value) value.Value {
	if c.res.sent {
		return value.Fail(value.TypeCode, "context.next() cannot be called after the response is sent")
	}
	if !c.res.guarding {
		return value.Fail(value.TypeCode, "context.next is a guard's word: a door answers with text(…), json(…) or redirect(url)")
	}
	if keys.IsUndefined() {
		return onward
	}
	if !keys.IsObject() {
		return value.Fail(value.TypeCode, "context.next(keys) takes an object of keys to add to the request, like next({ tenant }), got %s", keys.Typeof())
	}
	run := runOf(c.machine)
	words := value.WordsOfValue(c.self)
	for _, key := range keys.ReadKeys() {
		_, isKey := words.Key(key)
		_, isWord := words.Word(key)
		if isKey || isWord {
			return value.Fail(value.TypeCode, "context.next({ %s }): the context already has %s", key, key)
		}
		if c.req.has(key) {
			return value.Fail(value.TypeCode, "context.next({ %s }): the request already has the key %s", key, key)
		}
		item, _ := keys.Get(key)
		copied := plainCopy(run, item, key, 0)
		if copied.IsInvalid() {
			return copied
		}
		c.req.set = append(c.req.set, entry{key, copied})
	}
	return onward
}

func plainCopy(run *runtime.Machine, v value.Value, path string, depth int) value.Value {
	switch {
	case v.IsFunction():
		return value.Fail(value.TypeCode, "context.next({ %s }): %s is a function: next passes data, not functions", rootOf(path), path)
	case v.IsStruct():
		return value.Fail(value.TypeCode, "context.next({ %s }): %s is a struct of the engine, not data", rootOf(path), path)
	case v.IsBytes():
		return value.Bytes(v.Bytes())
	case !v.IsObject() && !v.IsArray(), v.IsShared():
		return v
	case depth >= maxNextDepth:
		return value.Fail(value.RangeCode, "context.next({ %s }): %s nests deeper than %d", rootOf(path), path, maxNextDepth)
	}
	var copied value.Value
	if v.IsArray() {
		if v.HasHoles() {
			return value.Fail(value.TypeCode, "context.next({ %s }): %s has holes: fill it first", rootOf(path), path)
		}
		items := make([]value.Value, v.Len())
		for i := range items {
			if items[i] = plainCopy(run, v.Index(i), path+"["+strconv.Itoa(i)+"]", depth+1); items[i].IsInvalid() {
				return items[i]
			}
		}
		copied = value.ArrayOf(items)
	} else {
		copied = value.Object().Assign(v, 0)
		for _, key := range copied.ReadKeys() {
			item, _ := copied.Get(key)
			inner := plainCopy(run, item, path+"."+key, depth+1)
			if inner.IsInvalid() {
				return inner
			}
			copied.Set(key, inner)
		}
	}
	if failure := charge(run, copied.Shallow()); failure.IsInvalid() {
		return failure
	}
	return copied.Freeze()
}

func rootOf(path string) string {
	if i := strings.IndexAny(path, ".["); i >= 0 {
		return path[:i]
	}
	return path
}

func charge(run *runtime.Machine, bytes uint64) value.Value {
	if run != nil && bytes > 0 {
		return run.Made(bytes)
	}
	return value.Value{}
}

type letOn struct{ _ byte }

func (*letOn) Key(name string) value.Value {
	return value.Fail(value.TypeCode, "context.next() has no key %q: return it", name)
}

var onward = value.Struct(&letOn{})

func Onward(v value.Value) bool {
	_, ok := value.As[letOn](v)
	return ok
}
