// toast: các thông báo ngắn ở một mép màn hình. Nó giữ danh sách, giờ của mỗi cái, và đọc chúng cho trình đọc màn hình;
// một thông báo trông thế nào là khuôn người viết .ui đặt bên trong.
(() => {
  const stays = { info: 5000, success: 4000, warning: 8000, danger: 0 }; // 0 là tới khi đóng
  const leaves = 150; // như reboot.css
  const still = matchMedia("(prefers-reduced-motion: reduce)");
  const says = document.documentElement.lang.startsWith("vi")
    ? { warning: "Cảnh báo: ", danger: "Lỗi: ", reach: (label) => ` Nhấn F8 để tới “${label}”.` }
    : { warning: "Warning: ", danger: "Error: ", reach: (label) => ` Press F8 to reach “${label}”.` };

  // milliseconds là một thời gian người viết gõ: "4s", "800ms", 0.
  const milliseconds = (text) => {
    const [, number, unit] = /^(\d+(?:\.\d+)?)(ms|s)$/.exec(text) ?? [];
    if (!unit && Number(text) !== 0) throw new TypeError(`a notice stays for a time with its unit, 4s or 800ms, or 0, not ${text}`);
    return Number(number ?? 0) * (unit === "s" ? 1000 : 1);
  };

  // time là thời gian một thông báo ở lại khi lời gọi không nói: đủ để đọc nó, và để tới nút của nó.
  const time = ({ tone, loading, action, title, message }) => {
    if (loading || !stays[tone]) return 0;
    return Math.max(stays[tone], action.label ? 8000 : 0, Math.min(15000, (title + message).length * 60));
  };

  kitwork.component.define("toast", ({ element, bind }) => {
    const limit = Number(element.dataset.kitworkLimit ?? 3);
    const top = element.matches(".floating-top");
    const holds = new Set(); // vì sao giờ đang dừng
    let all = []; // { notice, left, timer, since }, cái cũ trước
    let leaving = []; // vừa đóng, đang mờ đi
    let number = 0;
    let before; // chỗ có focus trước khi vào chồng

    const find = (id) => all.find((item) => item.notice.id === id);
    const row = (item) => element.querySelector(`:scope > [data-kitwork-key="${item.notice.id}"]`);
    const itemAt = (target) => {
      const key = target.closest("[data-kitwork-key]")?.dataset.kitworkKey;
      return all.find((item) => String(item.notice.id) === key);
    };

    const publish = () => {
      const shown = all.slice(-limit);
      const drawn = [...shown, ...leaving].sort((a, b) => a.order - b.order);
      state.notices = (top ? drawn.reverse() : drawn).map((item) => item.notice);
      state.waiting = all.length - shown.length;
      state.paused = holds.size > 0;
      for (const item of all) {
        const runs = shown.includes(item) && !holds.size && item.left > 0;
        if (runs && !item.timer) {
          item.since = Date.now();
          item.timer = setTimeout(close, item.left, item);
        } else if (!runs && item.timer) {
          clearTimeout(item.timer);
          item.timer = 0;
          item.left = Math.max(2000, item.left - (Date.now() - item.since));
        }
      }
    };

    const speak = ({ tone, title, message, action }) => {
      const region = element.querySelector(`:scope > .reader[role="${tone === "danger" ? "alert" : "status"}"]`);
      const line = document.createElement("span");
      line.textContent = (says[tone] ?? "") + (title && title + ". ") + message + (action.label ? says.reach(action.label) : "");
      setTimeout(() => region.append(line), 100); // một vùng nói điều được thêm vào nó
      setTimeout(() => line.remove(), 1100);
    };

    // put là item nay nói notice.
    const put = (item, notice, duration) => {
      if (!(notice.tone in stays)) throw new TypeError(`the tone of a notice is info, success, warning or danger, not ${notice.tone}`);
      const left = duration === undefined ? time(notice) : milliseconds(duration);
      clearTimeout(item.timer);
      Object.assign(item, { notice, left, timer: 0 });
      row(item)?.removeAttribute("data-leaving");
      if (!all.includes(item)) all.push(item);
      publish();
      speak(notice);
      return notice.id;
    };

    const show = (message, { id, duration, tone = "info", title = "", action, loading = false } = {}) => {
      if (id !== undefined && !/^[A-Za-z][\w-]*$/.test(id)) throw new TypeError(`the id of a notice is a name that begins with a letter, not ${id}`);
      const notice = { id, message: String(message), tone, title, loading, action: action ?? {}, count: 1 };
      let item = find(id);
      if (id === undefined) { // cùng một câu gọi lại, khi cái trước còn đó, là thêm một lần của nó
        item = all.find(({ notice: other }) => !loading && ["message", "tone", "title", "loading"].every((name) => other[name] === notice[name]));
        notice.id = item?.notice.id ?? ++number;
        notice.count = (item?.notice.count ?? 0) + 1;
        all = all.filter((other) => other !== item);
        item = { ...item, order: ++number };
      }
      leaving = leaving.filter((other) => other.notice.id !== notice.id);
      return put(item ?? { order: ++number }, notice, duration);
    };

    const back = () => {
      if (before?.isConnected) before.focus({ preventScroll: true });
      else document.activeElement.blur();
    };

    const close = (item) => {
      const node = row(item);
      clearTimeout(item.timer);
      all = all.filter((other) => other !== item);
      if (node?.contains(document.activeElement)) { // focus đang ở trong nó: sang một cái còn lại, hay về chỗ cũ
        const other = [...element.querySelectorAll(":scope > [data-kitwork-key]:not([data-leaving])")].filter((other) => other !== node);
        const button = other.at(-1)?.querySelector("button:not([hidden]), a[href]:not([hidden])");
        if (button) button.focus({ preventScroll: true });
        else back();
      }
      if (node && !still.matches && !element.matches(".transition-none")) {
        node.setAttribute("data-leaving", "");
        leaving.push(item);
        setTimeout(() => {
          leaving = leaving.filter((other) => other !== item);
          publish();
        }, leaves);
      }
      publish();
    };

    const hold = (why, on) => {
      if (holds.has(why) === on) return;
      holds[on ? "add" : "delete"](why);
      publish();
    };
    document.addEventListener("pointerover", (event) => hold("pointer", element.contains(event.target)));
    document.documentElement.addEventListener("pointerleave", () => hold("pointer", false));
    document.addEventListener("visibilitychange", () => hold("hidden", document.hidden));
    element.addEventListener("focusin", (event) => {
      if (!element.contains(event.relatedTarget)) before = event.relatedTarget ?? before;
      if (event.target.matches(":focus-visible")) hold("focus", true);
    });
    element.addEventListener("focusout", (event) => {
      if (!element.contains(event.relatedTarget)) hold("focus", false);
    });
    document.addEventListener("keydown", (event) => { // F8 tới chồng thông báo, rồi về chỗ cũ
      if (event.key !== "F8" || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || !all.length) return;
      event.preventDefault();
      if (element.contains(document.activeElement)) back();
      else element.focus({ preventScroll: true });
    });
    element.addEventListener("keydown", (event) => {
      if (event.key !== "Escape") return;
      const item = itemAt(event.target);
      if (item) close(item);
      else back();
    });
    element.addEventListener("click", (event) => { // một link đã đưa đi thì thông báo xong việc
      const item = event.target.closest("a[href]") && itemAt(event.target);
      if (item) close(item);
    });

    const toned = (tone) => (message, options) => show(message, { ...options, tone });
    const state = bind({
      notices: [], waiting: 0, paused: false,
      show, info: toned("info"), success: toned("success"), warning: toned("warning"), danger: toned("danger"),
      loading: (message, options) => show(message, { ...options, loading: true }),
      update(id, message, { duration, ...options } = {}) {
        const item = find(id);
        if (item) put(item, { ...item.notice, loading: false, ...options, message: String(message ?? item.notice.message) }, duration);
        return Boolean(item);
      },
      dismiss(id) {
        const item = find(id);
        if (item) close(item);
        return Boolean(item);
      },
      clear() { all.forEach(close); },
      act(id) {
        const item = find(id);
        if (!item) return;
        close(item);
        item.notice.action.click?.();
      },
    });
    if (document.hidden) holds.add("hidden");
    return state;
  });
})();
