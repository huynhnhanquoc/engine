// scrolled: trạng thái scrolled: của .ui. <html> mang data-kitwork-scrolled khi trang đã cuộn quá 8px. Một dải cao 8px ở đầu
// trang được trình duyệt trông hộ: không nghe scroll, không đọc layout. Phần trang nằm lệch sang ngang không tính.
(() => {
  const mark = document.createElement("div");
  mark.setAttribute("aria-hidden", "true");
  mark.style.cssText = "position:absolute;top:0;left:0;width:1px;height:8px;visibility:hidden";
  document.documentElement.append(mark);
  new IntersectionObserver((entries) => {
    document.documentElement.toggleAttribute("data-kitwork-scrolled", !entries.at(-1).isIntersecting);
  }, { root: document, rootMargin: "0px 100000px" }).observe(mark);
})();
