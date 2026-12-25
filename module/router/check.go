package router

import (
	"fmt"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

type role string

const (
	guardRole   role = "guard"
	handlerRole role = "handler"
)

// RunGuard chạy một guard trên VM và trả kết quả value.Value (onward nếu next(), câu trả lời nếu trả lời sớm, hoặc Invalid nếu lỗi).
func RunGuard(c *Context, guard value.Value, name string) value.Value {
	c.res.guarding = true
	out := c.machine.Call(guard, c.self)
	c.res.guarding = false
	switch {
	case out.IsInvalid():
		return out
	case c.res.fault != nil && !c.res.answered():
		return value.Error(c.res.fault)
	case Onward(out):
		if c.res.answered() {
			return value.Invalid("%s at %s answered the response and also returned context.next()", name, Where(guard))
		}
		return out
	case c.res.answered() && (out == c.self || out == c.resVal):
		return out
	default:
		return value.Invalid("%s returned %s: a guard returns context.next() or an answer", name, out.Typeof())
	}
}

// runHandler chạy handler đích của route trên VM và trả kết quả value.Value (câu trả lời hoặc Invalid nếu lỗi).
func runHandler(c *Context, handler value.Value) value.Value {
	c.res.guarding = false
	out := c.machine.Call(handler, c.self)
	switch {
	case out.IsInvalid():
		return out
	case Onward(out):
		return value.Invalid("the handler at %s returned context.next(): a handler returns an answer", Where(handler))
	case c.res.answered() && (out == c.self || out == c.resVal):
		return out
	default:
		return value.Invalid("the handler at %s returned %s: a door returns context.text(…), context.json(…) or context.redirect(url)", Where(handler), out.Typeof())
	}
}

// Where là vị trí file:dòng:cột của hàm fn trong mã nguồn.
func Where(fn value.Value) string {
	if closure, ok := fn.Function().(*runtime.Closure); ok {
		return closure.At()
	}
	return "native function"
}

// inspect đọc cây cú pháp của fn lúc nạp (không chạy fn) và bắt các lỗi chắc chắn sai theo vai trò guard hay handler.
func inspect(fn value.Value, kind role) error {
	closure, ok := fn.Function().(*runtime.Closure)
	if !ok {
		return nil
	}
	f := closure.Function()
	if f == nil || f.Syntax == nil {
		return nil
	}
	arrow := f.Syntax
	if len(arrow.Parameters) != 1 {
		return atPos(f.File, arrow.Pos, "a %s takes one parameter, (context) => …, got %d", kind, len(arrow.Parameters))
	}
	param := arrow.Parameters[0].Name
	switch body := arrow.Body.(type) {
	case syntax.Expression:
		return checkReturnExpr(f.File, kind, param, body)
	case *syntax.Block:
		returned, err := checkBlock(f.File, kind, param, body.Body)
		if err != nil {
			return err
		}
		if !returned {
			return atPos(f.File, arrow.Pos, "this %s can end without a return", kind)
		}
	}
	return nil
}

func checkBlock(file string, kind role, param string, stmts []syntax.Statement) (bool, error) {
	returned := false
	for _, s := range stmts {
		r, err := checkStmt(file, kind, param, s)
		if err != nil {
			return false, err
		}
		returned = returned || r
	}
	return returned, nil
}

func checkStmt(file string, kind role, param string, s syntax.Statement) (bool, error) {
	switch s := s.(type) {
	case *syntax.Return:
		if s.Value == nil {
			return true, atPos(file, s.Pos, "a %s cannot return with no value", kind)
		}
		return true, checkReturnExpr(file, kind, param, s.Value)
	case *syntax.Block:
		return checkBlock(file, kind, param, s.Body)
	case *syntax.If:
		thenRet, err := checkStmt(file, kind, param, s.Then)
		if err != nil {
			return false, err
		}
		if s.Else == nil {
			return false, nil
		}
		elseRet, err := checkStmt(file, kind, param, s.Else)
		if err != nil {
			return false, err
		}
		return thenRet && elseRet, nil
	case *syntax.For:
		_, err := checkStmt(file, kind, param, s.Body)
		return false, err // vòng lặp có thể chạy 0 lần -> không chắc chắn return
	case *syntax.ForOf:
		_, err := checkStmt(file, kind, param, s.Body)
		return false, err
	case *syntax.Switch:
		// chắc chắn return khi luôn vào một thân (có default), thân cuối return, và không break nào ra ngoài
		every, last, out := false, false, false
		for _, one := range s.Cases {
			returned, err := checkBlock(file, kind, param, one.Body)
			if err != nil {
				return false, err
			}
			every, last, out = every || one.Test == nil, returned, out || breaks(one.Body)
		}
		return every && last && !out, nil
	}
	return false, nil
}

// breaks là stmts có một break của switch quanh chúng; một break sau return không chạy tới.
func breaks(stmts []syntax.Statement) bool {
	for _, s := range stmts {
		switch s := s.(type) {
		case *syntax.Return:
			return false
		case *syntax.Break:
			return true
		case *syntax.Block:
			if breaks(s.Body) {
				return true
			}
		case *syntax.If:
			if breaks([]syntax.Statement{s.Then}) || s.Else != nil && breaks([]syntax.Statement{s.Else}) {
				return true
			}
		}
	}
	return false
}

func checkReturnExpr(file string, kind role, param string, expr syntax.Expression) error {
	switch e := expr.(type) {
	case *syntax.Conditional:
		if err := checkReturnExpr(file, kind, param, e.Then); err != nil {
			return err
		}
		return checkReturnExpr(file, kind, param, e.Otherwise)
	case *syntax.Object:
		return atPos(file, e.Pos, "a %s returns an object here: wrap it in context.json(…)", kind)
	case *syntax.Array:
		return atPos(file, e.Pos, "a %s returns an array here: wrap it in context.json(…)", kind)
	case *syntax.Template:
		return atPos(file, e.Pos, "a %s returns a string here: wrap it in context.text(…) or .html(…)", kind)
	case *syntax.Literal:
		return atPos(file, e.Pos, "a %s returns %s here", kind, literalName(e.Kind))
	case *syntax.Unary, *syntax.Binary, *syntax.Arrow:
		return atPos(file, e.At(), "a %s must return an answer (or context.next() in a guard)", kind)
	case *syntax.Call:
		if word, start, onContext := contextCallWord(param, e); onContext {
			if kind == handlerRole && word == "next" {
				return atPos(file, start, "a handler does not return context.next(): return an answer like context.json(…) or context.text(…)")
			}
			if kind == handlerRole && word == "error" {
				return atPos(file, start, "context.error(…) is a guard's word: in a handler, answer with context.status(4xx).json(…) or .text(…)")
			}
		}
	}
	return nil
}

// contextCallWord kiểm tra e có phải chuỗi lời gọi bắt đầu từ tham số param (ví dụ context.status(401).error("…") hay
// context.response.error("…")) không, và trả tên chữ cuối cùng cùng vị trí bắt đầu của biểu thức.
func contextCallWord(param string, call *syntax.Call) (string, syntax.Pos, bool) {
	member, ok := call.Callee.(*syntax.Member)
	if !ok {
		return "", syntax.Pos{}, false
	}
	if start, ok := rootedAtParam(param, member.Object); ok {
		return member.Name, start, true
	}
	return "", syntax.Pos{}, false
}

func rootedAtParam(param string, expr syntax.Expression) (syntax.Pos, bool) {
	switch e := expr.(type) {
	case *syntax.Identifier:
		return e.Pos, param != "" && e.Name == param
	case *syntax.Member:
		if e.Name == "response" || e.Name == "request" {
			return rootedAtParam(param, e.Object)
		}
	case *syntax.Call:
		if member, ok := e.Callee.(*syntax.Member); ok {
			return rootedAtParam(param, member.Object)
		}
	}
	return syntax.Pos{}, false
}

func literalName(k syntax.LiteralKind) string {
	switch k {
	case syntax.StringLiteral:
		return "a string"
	case syntax.NumberLiteral:
		return "a number"
	case syntax.BooleanLiteral:
		return "a boolean"
	case syntax.NullLiteral:
		return "null"
	default:
		return "undefined"
	}
}

func atPos(file string, pos syntax.Pos, format string, args ...any) error {
	return value.Invalid(format, args...).Within(fmt.Sprintf("%s:%d:%d", file, pos.Line, pos.Column)).Error()
}
