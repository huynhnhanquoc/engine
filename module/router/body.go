package router

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

const defaultBodyLimit = 1 << 20

type body struct {
	read   bool
	data   []byte
	failed error

	parsed bool
	json   value.Value
	form   url.Values
}

type TooLarge struct {
	Limit  int64
	Reader string
}

func (e *TooLarge) Error() string {
	return fmt.Sprintf("the request body is larger than the %d-byte limit of request.%s(…)", e.Limit, e.Reader)
}

func (q *Request) Json(options value.Value) value.Value {
	run := runOf(q.machine)
	data, failure := q.read(run, "json", options)
	if failure.IsInvalid() {
		return failure
	}
	if !q.body.parsed {
		parsed := global.Parse(q.machine, value.String(string(data)))
		switch {
		case parsed.IsInvalid() && parsed.Code() == value.InvalidInputCode:
			parsed = value.Null()
		case parsed.IsInvalid():
			return parsed
		}
		q.body.parsed, q.body.json = true, parsed
	}
	return q.body.json
}

func (q *Request) Text(options value.Value) value.Value {
	run := runOf(q.machine)
	data, failure := q.read(run, "text", options)
	if failure.IsInvalid() {
		return failure
	}
	if failure := charge(run, uint64(len(data))); failure.IsInvalid() {
		return failure
	}
	return value.String(string(data))
}

func (q *Request) Bytes(options value.Value) value.Value {
	run := runOf(q.machine)
	data, failure := q.read(run, "bytes", options)
	if failure.IsInvalid() {
		return failure
	}
	if failure := charge(run, uint64(len(data))); failure.IsInvalid() {
		return failure
	}
	return value.Bytes(data)
}

func (q *Request) Form(arguments ...value.Value) value.Value {
	return q.form("request.form", arguments)
}

// form là request.form(name) và context.form(name) (word là tên chữ cho lời báo).
func (q *Request) form(word string, arguments []value.Value) value.Value {
	name, failure := oneText(word, arguments)
	if failure.IsInvalid() {
		return failure
	}
	data, failure := q.read(runOf(q.machine), "form", value.Value{})
	if failure.IsInvalid() {
		return failure
	}
	if q.body.form == nil {
		q.body.form = parseForm(q.http.Header.Get("Content-Type"), data)
	}
	return value.String(q.body.form.Get(name))
}

func (q *Request) read(run *runtime.Machine, reader string, options value.Value) ([]byte, value.Value) {
	limit, failure := bodyLimit(reader, options)
	if failure.IsInvalid() {
		return nil, failure
	}
	b := &q.body
	if !b.read {
		b.read = true
		b.data, b.failed = readBody(q.http, reader, limit)
		if b.failed == nil {
			if failure := charge(run, uint64(len(b.data))); failure.IsInvalid() {
				return nil, failure
			}
		}
	}
	switch {
	case b.failed != nil:
		return nil, value.Error(b.failed)
	case int64(len(b.data)) > limit:
		return nil, value.Error(&TooLarge{Limit: limit, Reader: reader})
	}
	return b.data, value.Value{}
}

func bodyLimit(reader string, options value.Value) (int64, value.Value) {
	switch {
	case options.IsUndefined():
		return defaultBodyLimit, value.Value{}
	case !options.IsObject():
		return 0, value.Fail(value.TypeCode, `request.%s(options) takes { limit: "4mb" }, got %s`, reader, options.Typeof())
	}
	limit := int64(defaultBodyLimit)
	for _, key := range options.ReadKeys() {
		if key != "limit" {
			return 0, value.Fail(value.TypeCode, `request.%s(options) has no key %q: { limit: "4mb" }`, reader, key)
		}
		item, _ := options.Get(key)
		n, err := item.ByteSize()
		if err != nil {
			return 0, value.Fail(value.TypeCode, "request.%s({ limit }): %v", reader, err)
		}
		limit = n
	}
	return limit, value.Value{}
}

func readBody(r *http.Request, reader string, limit int64) ([]byte, error) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, nil
	}
	if r.ContentLength > limit {
		return nil, &TooLarge{Limit: limit, Reader: reader}
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("the request body could not be read: %w", err)
	case int64(len(data)) > limit:
		return nil, &TooLarge{Limit: limit, Reader: reader}
	}
	return data, nil
}

func parseForm(contentType string, data []byte) url.Values {
	none := url.Values{}
	mediaType, parameters, err := mime.ParseMediaType(contentType)
	if err != nil {
		return none
	}
	switch mediaType {
	case "application/x-www-form-urlencoded":
		fields, err := url.ParseQuery(string(data))
		if err != nil {
			return none
		}
		return fields
	case "multipart/form-data":
		boundary := parameters["boundary"]
		if boundary == "" {
			return none
		}
		fields := url.Values{}
		parts := multipart.NewReader(bytes.NewReader(data), boundary)
		for {
			part, err := parts.NextPart()
			switch {
			case err == io.EOF:
				return fields
			case err != nil:
				return none
			}
			if part.FileName() != "" || part.FormName() == "" {
				continue
			}
			text, err := io.ReadAll(part)
			if err != nil {
				return none
			}
			fields.Add(part.FormName(), string(text))
		}
	}
	return none
}
