package host

import (
	"fmt"
	"strings"
	"unicode"
)

// CheckIdentity kiểm khoá identity của một tenant: đúng một tên thư mục con an toàn dưới apps/, không đi ngược ..,
// không chứa dấu phân cách hay ký tự đặc biệt của hệ thống tệp Windows/POSIX.
func CheckIdentity(identity string) error {
	if identity == "" || identity == "." || identity == ".." {
		return fmt.Errorf("tenant identity %q is invalid", identity)
	}
	if strings.HasSuffix(identity, ".") || strings.HasSuffix(identity, " ") || strings.HasPrefix(identity, ".") {
		return fmt.Errorf("tenant identity %q is invalid", identity)
	}
	for _, r := range identity {
		if r == '/' || r == '\\' || r == ':' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("tenant identity %q is invalid", identity)
		}
	}
	return nil
}
