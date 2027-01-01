package engine

// Run nạp bản khai báo application.work ở file rồi khởi chạy toàn bộ hệ thống từ trên xuống:
// app.check() chỉ kiểm tra cấu hình rồi dừng; app.run() mở các cổng đã khai báo và phục vụ sự kiện.
func Run(file string) error {
	engine, err := Load(file)
	if err != nil {
		return err
	}
	return engine.Run()
}
