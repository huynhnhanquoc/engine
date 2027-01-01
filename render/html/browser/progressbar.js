// progressbar: vạch chạy trên mép trang từ lúc rời trang tới khi trang sau thay nó. Trình duyệt không nói trang sau tải tới
// đâu, nên vạch tự chậm dần (reboot.css). Trình duyệt không có Navigation API thì không có vạch.
(() => {
  const bar = document.querySelector(".progressbar");
  let timers = [];
  const end = () => {
    timers.forEach(clearTimeout);
    bar.hidden = true;
  };
  window.navigation?.addEventListener("navigate", (event) => {
    if (event.destination.sameDocument || event.downloadRequest !== null || !event.destination.url.startsWith("http")) return;
    end();
    timers = [
      setTimeout(() => { bar.hidden = false; }, Number(bar.dataset.kitworkDelay ?? 120)),
      setTimeout(end, 15000), // một địa chỉ hoá ra là một file tải về: trang này ở lại
    ];
    event.signal.addEventListener("abort", end);
  });
  addEventListener("pagehide", end); // quay lại trang này thì không có vạch cũ
})();
