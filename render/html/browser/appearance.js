// appearance: người xem chọn trang sáng hay tối. Lựa chọn là của cả site: nó nằm trên <html>, CSS đọc nó ở đó
// (site.<hash>.css), và ở lại trong trình duyệt; dòng script đầu trang đặt nó lại trước khi trang được vẽ.
(() => {
  const root = document.documentElement;
  const device = matchMedia("(prefers-color-scheme: dark)");
  const mode = () => root.dataset.kitworkAppearance || "system";
  const dark = () => mode() === "dark" || mode() === "system" && device.matches;
  const set = (chosen) => {
    if (!["light", "dark", "system"].includes(chosen)) throw new TypeError(`an appearance is light, dark or system, not ${chosen}`);
    root.dataset.kitworkAppearance = chosen;
    try {
      localStorage.setItem("appearance", chosen);
    } catch { /* trình duyệt không cho lưu: lựa chọn chỉ của trang này */ }
  };
  kitwork.component.define("appearance", (context) => {
    device.addEventListener("change", context.update);
    return context.bind({
      get mode() { return mode(); },
      get dark() { return dark(); },
      set,
      toggle() { set(dark() ? "light" : "dark"); },
      system() { set("system"); },
    });
  });
})();
