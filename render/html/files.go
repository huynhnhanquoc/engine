package html

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/huynhnhanquoc/engine/mapping"
)

// Files là những gì các trang của một site cần ngoài HTML: CSS và phông, theo đường dẫn của chúng. Mở một trang thì nó
// ghi vào đây; nơi phục vụ site trả chúng ở đúng đường dẫn ấy. Tên mang mã của nội dung: nội dung đổi thì tên đổi, nên
// trình duyệt giữ một file mãi mãi, và hai trang cùng nội dung chung một file.
type Files struct {
	list mapping.KeyValue[string, File]
}

// File là một file: kiểu MIME và nội dung.
type File struct {
	Type    string
	Content []byte
}

// Folder là thư mục của các file ấy trên site.
const Folder = "/_kitwork/"

// Find là file ở path, như trang viết nó.
func (f *Files) Find(path string) (File, bool) { return f.list.Find(path) }

// add giữ một file và trả đường dẫn của nó.
func (f *Files) add(name, extension, kind string, content []byte) string {
	sum := sha256.Sum256(content)
	path := Folder + name + "." + hex.EncodeToString(sum[:8]) + extension
	f.list.Set(path, File{kind, content})
	return path
}

func (f *Files) css(name, text string) string {
	return f.add(name, ".css", "text/css; charset=utf-8", []byte(text))
}
