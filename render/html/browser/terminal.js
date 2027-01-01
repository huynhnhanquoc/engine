// terminal: chép các lệnh, và gõ chúng ra. Mọi chữ có trong trang từ đầu; chữ chưa gõ tới chỉ được tô trong suốt bằng CSS
// Highlight, nên trình đọc màn hình, tìm trong trang và một lần chép đều thấy đủ.
(() => {
  // paint tô khúc from → to dưới tên name, hay thôi tô khi không có from. Nhiều terminal cùng một tên.
  const paint = (range, name, priority, from, to) => {
    let highlight = CSS.highlights.get(name);
    if (!highlight) {
      highlight = new Highlight();
      highlight.priority = priority;
      CSS.highlights.set(name, highlight);
    }
    highlight.delete(range);
    if (!from) return;
    range.setStart(...from);
    range.setEnd(...to);
    highlight.add(range);
  };

  // type gõ các lệnh trong total mili giây, từ lúc thấy được nửa terminal. Trả hàm hiện hết ngay.
  const type = (element, commands, total) => {
    const stops = []; // mỗi chữ, và lúc nó hiện, tính bằng chữ
    let due = 0;
    for (const command of commands) {
      due += 8; // nghỉ trước mỗi lệnh
      const texts = document.createTreeWalker(command, NodeFilter.SHOW_TEXT);
      while (texts.nextNode()) {
        for (let at = 0; at < texts.currentNode.length; at++) {
          stops.push({ node: texts.currentNode, at, due: due += 0.5 + Math.random() });
        }
      }
    }
    const untyped = new Range();
    const caret = new Range();
    let index = 0;
    let spent = 0;
    let last;
    let request;
    const draw = () => {
      const next = stops[index];
      paint(untyped, "kitwork-untyped", 0, next && [next.node, next.at], [element, element.childNodes.length]);
      paint(caret, "kitwork-caret", 1, next && [next.node, next.at], next && [next.node, next.at + 1]);
    };
    const finish = () => {
      cancelAnimationFrame(request);
      seen.disconnect();
      index = stops.length;
      draw();
    };
    const frame = (now) => {
      spent += Math.min(now - (last ?? now), 100); // tab bị ẩn thì thời gian ấy không tính
      last = now;
      const before = index;
      while (index < stops.length && stops[index].due / due * total <= spent) index++;
      if (index === stops.length) return finish();
      if (index !== before) draw();
      request = requestAnimationFrame(frame);
    };
    const seen = new IntersectionObserver((entries) => {
      const { intersectionRatio, intersectionRect } = entries.at(-1);
      if (intersectionRatio < 0.5 && intersectionRect.height < innerHeight / 2) return;
      seen.disconnect();
      request = requestAnimationFrame(frame);
    }, { threshold: [0, 0.25, 0.5, 0.75, 1] });
    draw();
    seen.observe(element);
    for (const name of ["click", "keydown"]) element.addEventListener(name, finish); // người xem vừa đổi thứ đang gõ
    addEventListener("beforeprint", finish);
    return finish;
  };

  kitwork.component.define("terminal", ({ element, bind }) => {
    const says = document.documentElement.lang.startsWith("vi")
      ? ["Đã chép vào bộ nhớ tạm", "Không chép được"] : ["Copied to the clipboard", "Could not copy"];
    const status = element.querySelector(':scope > .reader[role="status"]');
    const commands = () => [...element.querySelectorAll("code")].filter((code) => code.getClientRects().length > 0);
    let finish = () => {};
    let timer;
    const state = bind({
      copied: false,
      async copy() {
        finish();
        try {
          await navigator.clipboard.writeText(commands().map((code) => code.textContent).join("\n"));
          state.copied = true;
        } catch {
          state.copied = false;
        }
        status.textContent = says[state.copied ? 0 : 1];
        clearTimeout(timer);
        timer = setTimeout(() => {
          state.copied = false;
          status.textContent = "";
        }, 2000);
      },
    });
    const total = Number(element.dataset.kitworkTyping);
    if (total && window.Highlight && !matchMedia("(prefers-reduced-motion: reduce), (forced-colors: active)").matches) {
      finish = type(element, commands(), total);
    }
    return state;
  });
})();
