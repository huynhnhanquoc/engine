// Lõi của một trang ở trình duyệt. Server đã vẽ cả trang; file page.<hash>.js nêu những chỗ còn đổi, mỗi chỗ là một hàm
// đọc trạng thái của các component quanh nó. Lõi dựng các component, nghe sự kiện, và sau mỗi thay đổi thì chạy lại các hàm
// ấy một lượt, chỉ ghi vào trang chỗ nào khác đi. Không có biểu thức nào được phân tích ở đây.
(() => {
  const builders = {}; // mỗi component dựng trạng thái của nó thế nào
  const named = {}; // component mang tên $menu
  const inside = new WeakMap(); // phần tử của một component hay của một danh sách → các tầng tên quanh nó và của nó, ngoài trước
  const places = []; // các chỗ đổi được của trang; mỗi phần tử của một danh sách giữ chỗ của riêng nó
  let entries; // các mục của page.<hash>.js
  const changed = new WeakMap(); // trạng thái → cú bấm sau cùng trước khi nó đổi
  let click;
  let waiting = false;

  const update = () => {
    if (waiting) return;
    waiting = true;
    queueMicrotask(() => {
      waiting = false;
      draw(places);
    });
  };

  const draw = (places) => {
    for (const place of places) {
      try {
        const now = place.read.call(place.scope);
        if (now === place.last && !place.list) continue; // một phần tử của danh sách có thể đã đổi bên trong
        place.last = now;
        place.write(now);
      } catch (error) {
        console.error(error); // một chỗ hỏng không làm hỏng các chỗ khác
      }
    }
  };

  // bind là trạng thái của một component: gán một chữ của nó, từ đâu cũng vậy, thì trang vẽ lại.
  const bind = (written) => {
    const state = {};
    for (const [name, property] of Object.entries(Object.getOwnPropertyDescriptors(written))) {
      let value = property.value;
      const plain = "value" in property && typeof value !== "function";
      Object.defineProperty(state, name, !plain ? property : {
        enumerable: true,
        get: () => value,
        set: (next) => {
          value = next;
          changed.set(state, click);
          update();
        },
      });
    }
    return state;
  };

  const safe = (name, address) => {
    try {
      const { protocol, href } = new URL(address, location.href);
      return /^https?:$/.test(protocol) || (name === "href" ? /^(mailto|tel):$/.test(protocol) : /^data:image\//i.test(href));
    } catch {
      return false;
    }
  };

  const attribute = (element, name) => (value) => {
    if (typeof value === "boolean") element.toggleAttribute(name, value);
    else if ((name === "href" || name === "src") && !safe(name, value)) element.removeAttribute(name);
    else element.setAttribute(name, value);
  };

  // "ArrowUp" là arrow-up, như người viết .ui gõ.
  const keyOf = (event) => event.key === " " ? "space" : (event.key || "").replace(/([a-z])([A-Z])/g, "$1-$2").toLowerCase();

  const listen = (element, scope, state, [name, key, run, outside]) => {
    (outside ? document : element).addEventListener(name, (event) => {
      if (key && keyOf(event) !== key) return;
      // cú bấm vừa mở component, từ một nút ở ngoài nó, không phải là bấm ra ngoài
      if (outside && (event.composedPath().includes(element) || changed.get(state) === event)) return;
      try {
        run.call(scope);
      } finally {
        update();
      }
    });
  };

  // grow ghi một danh sách vào trang: khuôn là nội dung của <template>, mỗi khoá một bản, đứng ngay trước nó. Bản nào còn
  // trong danh sách thì ở lại, cùng focus và mọi thứ của nó.
  const grow = (template, [item, index], key, states, scope) => {
    const made = new Map();
    return (list) => {
      const rows = list.map((value, at) => {
        const names = { [item]: value, [index]: at };
        const id = String(key.call(Object.assign(Object.create(scope), { [states.length]: names })));
        if (!made.has(id)) {
          const node = template.content.firstElementChild.cloneNode(true);
          node.dataset.kitworkKey = id;
          const row = { node, names, places: [] };
          inside.set(node, [...states, names]);
          connect([node, ...node.querySelectorAll("[data-kitwork-live]")], row.places);
          made.set(id, row);
        }
        const row = made.get(id);
        Object.assign(row.names, names);
        return row;
      });
      for (const [id, row] of made) {
        if (rows.includes(row)) continue;
        row.node.remove();
        made.delete(id);
      }
      let next = template;
      for (const row of rows.reverse()) {
        if (row.node.nextSibling !== next) next.before(row.node);
        next = row.node;
        draw(row.places);
      }
    };
  };

  const page = (list) => {
    entries = list;
    document.addEventListener("click", (event) => { click = event; }, true);
    connect(document.querySelectorAll("[data-kitwork-live]"), places);
    draw(places);
  };

  // connect nối các phần tử sống, cha trước con, và ghi các chỗ đổi được của chúng vào places.
  const connect = (elements, places) => {
    for (const element of elements) {
      const { as, attributes = {}, classes = [], events = [], text, list, item, key } = entries[element.dataset.kitworkLive] ?? {};
      let around = element;
      while (around && !inside.has(around)) around = around.parentElement;
      const states = around ? [...inside.get(around)] : [];
      const component = element.dataset.kitworkComponent;
      if (component) {
        states.push(builders[component]({ element, bind, update }));
        inside.set(element, states);
        if (as) named[as] = states.at(-1);
      }
      const given = JSON.parse(element.dataset.kitworkGiven || "[]");
      const scope = Object.assign(Object.create(named), states, { given });
      const watch = (read, write) => places.push({ scope, read, write });
      for (const name in attributes) watch(attributes[name], attribute(element, name));
      for (const [words, read] of classes) {
        watch(read, (value) => words.forEach((word) => element.classList.toggle(word, word === value)));
      }
      if (list) places.push({ scope, read: list, write: grow(element, item, key, states, scope), list: true });
      if (text) watch(text, (value) => { element.textContent = value; });
      for (const event of events) listen(element, scope, states.at(-1), event);
    }
  };

  window.kitwork = { component: { define: (name, build) => { builders[name] = build; } }, page };
})();
