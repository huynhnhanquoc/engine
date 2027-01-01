// dropdown: một thứ mở ra và đóng lại. Nút và bảng do người viết .ui đặt bên trong nó.
kitwork.component.define("dropdown", (context) => context.bind({
  opened: false,
  open() { this.opened = true; },
  close() { this.opened = false; },
  toggle() { this.opened = !this.opened; },
}));
