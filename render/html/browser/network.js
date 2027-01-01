// network: mạng còn hay mất. Mất lâu hơn delay thì mới báo; có lại thì báo thêm duration rồi tự đóng (0 là ở lại).
kitwork.component.define("network", ({ element, bind }) => {
  const { kitworkDelay = 1000, kitworkDuration = 4000 } = element.dataset;
  let lost, closing;
  const state = bind({ connected: true, opened: false, close() { state.opened = false; } });
  const say = (connected) => {
    clearTimeout(closing);
    state.connected = connected;
    state.opened = true;
    if (connected && Number(kitworkDuration)) closing = setTimeout(state.close, kitworkDuration);
  };
  const check = () => {
    clearTimeout(lost);
    if (navigator.onLine === state.connected) return;
    if (navigator.onLine) say(true);
    else lost = setTimeout(say, kitworkDelay, false);
  };
  check();
  for (const name of ["online", "offline", "pageshow"]) addEventListener(name, check);
  return state;
});
