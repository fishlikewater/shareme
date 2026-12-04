import { fireEvent, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { useMenuDismiss } from "./useMenuDismiss";

function mountMenuRoot() {
  const root = document.createElement("div");
  root.setAttribute("data-menu-root", "");
  const child = document.createElement("span");
  root.append(child);
  document.body.append(root);
  return { root, child };
}

function mountOutside() {
  const outside = document.createElement("div");
  document.body.append(outside);
  return outside;
}

describe("useMenuDismiss", () => {
  it("菜单关闭时不响应外部点击", () => {
    const onDismiss = vi.fn();
    renderHook(() => useMenuDismiss(false, onDismiss));
    const outside = mountOutside();

    fireEvent.pointerDown(outside);

    expect(onDismiss).not.toHaveBeenCalled();
    outside.remove();
  });

  it("点击菜单根节点内部不关闭", () => {
    const onDismiss = vi.fn();
    renderHook(() => useMenuDismiss(true, onDismiss));
    const { root, child } = mountMenuRoot();

    fireEvent.pointerDown(root);
    fireEvent.pointerDown(child);

    expect(onDismiss).not.toHaveBeenCalled();
    root.remove();
  });

  it("点击菜单外区域触发一次关闭", () => {
    const onDismiss = vi.fn();
    renderHook(() => useMenuDismiss(true, onDismiss));
    const outside = mountOutside();

    fireEvent.pointerDown(outside);

    expect(onDismiss).toHaveBeenCalledTimes(1);
    outside.remove();
  });

  it("菜单关闭后移除外部监听", () => {
    const onDismiss = vi.fn();
    const { rerender } = renderHook(({ open }) => useMenuDismiss(open, onDismiss), {
      initialProps: { open: true },
    });
    const outside = mountOutside();

    rerender({ open: false });
    fireEvent.pointerDown(outside);

    expect(onDismiss).not.toHaveBeenCalled();
    outside.remove();
  });
});
