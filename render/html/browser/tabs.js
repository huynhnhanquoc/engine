// tabs: một lúc chọn một tab, bấm hay bằng phím mũi tên. persist giữ lựa chọn trong trình duyệt, và mọi dải tab giữ nó dưới
// cùng một tên đi theo nhau. Server đã vẽ tab đầu tiên; một dòng script của trang đã đặt lại tab người xem chọn lần trước.
(() => {
  const groups = {}; // tên giữ lựa chọn → follow của mỗi dải
  kitwork.component.define("tabs", ({ element, bind }) => {
    const tabs = [...element.querySelectorAll("[data-kitwork-tab]")];
    const keep = element.dataset.kitworkTabs;
    const nameOf = (tab) => tab?.dataset.kitworkTab;
    const follow = (name) => {
      if (!tabs.some((tab) => nameOf(tab) === name)) return false;
      state.selected = name;
      for (const tab of tabs) {
        tab.setAttribute("aria-selected", nameOf(tab) === name);
        tab.tabIndex = nameOf(tab) === name ? 0 : -1;
      }
      return true;
    };
    const state = bind({
      selected: nameOf(tabs.find((tab) => tab.getAttribute("aria-selected") === "true")),
      select(name) {
        if (!follow(name)) throw new TypeError(`there is no tab ${name}`);
        if (!keep) return;
        for (const other of groups[keep]) other(name);
        try {
          localStorage.setItem("tabs:" + keep, name);
        } catch { /* trình duyệt không cho lưu: lựa chọn chỉ của trang này */ }
      },
    });
    if (keep) {
      (groups[keep] ??= []).push(follow);
      addEventListener("storage", (event) => { // người xem chọn ở một cửa sổ khác
        if (event.key === "tabs:" + keep) follow(event.newValue);
      });
    }
    element.addEventListener("keydown", (event) => {
      if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      const upright = getComputedStyle(element).flexDirection === "column";
      const at = tabs.indexOf(event.target.closest("[data-kitwork-tab]"));
      const to = {
        [upright ? "ArrowDown" : "ArrowRight"]: at + 1,
        [upright ? "ArrowUp" : "ArrowLeft"]: at - 1,
        Home: 0,
        End: -1,
      }[event.key];
      if (at < 0 || to === undefined) return;
      event.preventDefault();
      const tab = tabs.at(to % tabs.length);
      state.select(nameOf(tab));
      tab.focus();
    });
    return state;
  });
})();
