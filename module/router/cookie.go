package router

import (
	"math"
	"net/http"
	"time"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Đặt cookie: context.cookie(name, value, options?) (docs/KITWORK_ROUTER.md mục 6, "Cookie"; đọc là context.cookie(name),
// Request.cookie). Cookie đi theo câu trả lời: guard đặt được rồi next(), handler trả lời sau; viết nối được,
// context.cookie("session", null).redirect("/login").

// setCookies là các cookie một câu trả lời đặt, theo thứ tự đặt: Write ghi mỗi cái một header Set-Cookie (writeCookies).
type setCookies []*http.Cookie

// maxCookieBytes là cỡ lớn nhất của một Set-Cookie mà trình duyệt giữ (RFC 6265 mục 6.1: ít nhất 4096 byte).
const maxCookieBytes = 4096

// Cookie là response.cookie(name, value, options?): đặt cookie name lên câu trả lời; value null là xoá.
func (r *Response) Cookie(arguments ...value.Value) value.Value { r.cookie(arguments); return r.self }

func (r *Response) cookie(arguments []value.Value) *Response {
	if r.sent {
		return r.late("cookie")
	}
	if err := r.setCookie(arguments); err != nil {
		r.fail(err)
	}
	return r
}

func (r *Response) setCookie(arguments []value.Value) error {
	if len(arguments) < 2 || len(arguments) > 3 {
		return value.Errorf(value.TypeCode, "response.cookie takes (name, value, options?), got %d arguments", len(arguments))
	}
	name, item := arguments[0], arguments[1]
	var options value.Value
	if len(arguments) == 3 {
		options = arguments[2]
	}
	switch {
	case !name.IsString() || name.String() == "":
		return value.Errorf(value.TypeCode, "context.cookie(name, value) takes the name as a string, got %s", describeName(name))
	case !item.IsString() && !item.IsNull():
		return value.Errorf(value.TypeCode, "context.cookie(%q, value) takes the value as a string, or null to delete it, got %s", name.String(), item.Typeof())
	}
	c := &http.Cookie{Name: name.String(), Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.secure}
	if err := cookieOptions(c, item.IsNull(), options); err != nil {
		return err
	}
	if item.IsNull() {
		c.MaxAge, c.Expires = -1, time.Unix(0, 0).UTC()
	} else {
		c.Value = item.String()
		for i := 0; i < len(c.Value); i++ {
			if b := c.Value[i]; b < 0x20 || b >= 0x7f || b == '"' || b == ';' || b == '\\' {
				return value.Errorf(value.TypeCode, "context.cookie(%q, value): the value has %q, which a cookie cannot carry: encode it, encodeURIComponent(value)", c.Name, c.Value[i:i+1])
			}
		}
	}
	if c.SameSite == http.SameSiteNoneMode && !c.Secure {
		return value.Errorf(value.TypeCode, `context.cookie(%q, …): sameSite "none" needs secure: a browser drops it otherwise`, c.Name)
	}
	if err := c.Valid(); err != nil {
		return value.Errorf(value.TypeCode, "context.cookie(%q, …): %v", c.Name, err)
	}
	if size := len(c.String()); size > maxCookieBytes {
		return value.Errorf(value.RangeCode, "context.cookie(%q, …) is %d bytes, over the %d bytes a browser keeps", c.Name, size, maxCookieBytes)
	}
	for i, old := range r.cookies {
		if old.Name == c.Name && old.Path == c.Path && old.Domain == c.Domain {
			r.cookies[i] = c
			return nil
		}
	}
	r.cookies = append(r.cookies, c)
	return nil
}

func cookieOptions(c *http.Cookie, deleting bool, options value.Value) error {
	switch {
	case options.IsUndefined():
		return nil
	case !options.IsObject():
		return value.Errorf(value.TypeCode, "context.cookie(%q, value, options) takes an object, { maxAge: \"30d\" }, got %s", c.Name, options.Typeof())
	}
	for _, key := range options.ReadKeys() {
		item, _ := options.Get(key)
		var err error
		switch key {
		case "path":
			err = cookieText(c.Name, key, item, &c.Path)
		case "domain":
			err = cookieText(c.Name, key, item, &c.Domain)
		case "secure":
			err = cookieFlag(c.Name, key, item, &c.Secure)
		case "httpOnly":
			err = cookieFlag(c.Name, key, item, &c.HttpOnly)
		case "sameSite":
			err = cookieSameSite(c, item)
		case "maxAge", "expires":
			if deleting {
				return value.Errorf(value.TypeCode, "context.cookie(%q, null) deletes the cookie: it takes no %s", c.Name, key)
			}
			if key == "maxAge" {
				err = cookieMaxAge(c, item)
			} else if !item.IsTime() {
				err = value.Errorf(value.TypeCode, "context.cookie(%q, …, { expires }) takes a Date, got %s", c.Name, item.Typeof())
			} else {
				c.Expires = item.Time()
			}
		default:
			return value.Errorf(value.TypeCode, "context.cookie(%q, …) has no option %q: path, domain, maxAge, expires, secure, httpOnly, sameSite", c.Name, key)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func cookieText(name, key string, item value.Value, field *string) error {
	if !item.IsString() || item.String() == "" {
		return value.Errorf(value.TypeCode, "context.cookie(%q, …, { %s }) takes a non-empty string, got %s", name, key, describeName(item))
	}
	*field = item.String()
	return nil
}

func cookieFlag(name, key string, item value.Value, field *bool) error {
	if !item.IsBoolean() {
		return value.Errorf(value.TypeCode, "context.cookie(%q, …, { %s }) takes true or false, got %s", name, key, item.Typeof())
	}
	*field = item.Boolean()
	return nil
}

func cookieSameSite(c *http.Cookie, item value.Value) error {
	switch {
	case !item.IsString():
	case item.String() == "lax":
		c.SameSite = http.SameSiteLaxMode
		return nil
	case item.String() == "strict":
		c.SameSite = http.SameSiteStrictMode
		return nil
	case item.String() == "none":
		c.SameSite = http.SameSiteNoneMode
		return nil
	}
	return value.Errorf(value.TypeCode, `context.cookie(%q, …, { sameSite }) is "lax", "strict" or "none", got %s`, c.Name, describeName(item))
}

func cookieMaxAge(c *http.Cookie, item value.Value) error {
	if item.IsNumber() {
		seconds := item.Number()
		if seconds < 0 || seconds != math.Trunc(seconds) || seconds > math.MaxInt32 {
			return value.Errorf(value.RangeCode, "context.cookie(%q, …, { maxAge }) takes whole seconds from 0, got %v", c.Name, seconds)
		}
		c.MaxAge = int(seconds)
		if c.MaxAge == 0 {
			c.MaxAge = -1
		}
		return nil
	}
	span, err := item.TimeSpan()
	if err != nil {
		return value.Errorf(value.TypeCode, "context.cookie(%q, …, { maxAge }) takes seconds or a time like \"30d\": %v", c.Name, err)
	}
	if span < time.Second || span/time.Second > math.MaxInt32 {
		return value.Errorf(value.RangeCode, "context.cookie(%q, …, { maxAge }) is from one second to about 68 years, got %v", c.Name, span)
	}
	c.MaxAge = int(span / time.Second)
	return nil
}

func describeName(v value.Value) string {
	if v.IsString() && v.String() == "" {
		return "an empty string"
	}
	return v.Typeof()
}

func (r *Response) writeCookies(h http.Header) {
	for _, c := range r.cookies {
		h.Add("Set-Cookie", c.String())
	}
}
