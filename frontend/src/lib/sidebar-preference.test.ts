import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  loadSidebarCollapsed,
  saveSidebarCollapsed,
  SIDEBAR_STORAGE_KEY,
  useSidebarCollapsed,
} from "./sidebar-preference";

beforeEach(() => {
  localStorage.clear();
  vi.restoreAllMocks();
});

describe("sidebar-preference", () => {
  it("默认展开", () => {
    expect(loadSidebarCollapsed()).toBe(false);
  });

  it("读取已持久化的折叠状态", () => {
    localStorage.setItem(SIDEBAR_STORAGE_KEY, "collapsed");

    expect(loadSidebarCollapsed()).toBe(true);
  });

  it("保存时写入对应状态值", () => {
    saveSidebarCollapsed(true);
    expect(localStorage.getItem(SIDEBAR_STORAGE_KEY)).toBe("collapsed");

    saveSidebarCollapsed(false);
    expect(localStorage.getItem(SIDEBAR_STORAGE_KEY)).toBe("expanded");
  });

  it("存储不可用时回退展开且不抛错", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage disabled");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("storage disabled");
    });

    expect(loadSidebarCollapsed()).toBe(false);
    expect(() => saveSidebarCollapsed(true)).not.toThrow();
  });

  it("hook 切换状态并持久化", () => {
    const { result } = renderHook(() => useSidebarCollapsed());

    expect(result.current[0]).toBe(false);

    act(() => {
      result.current[1]();
    });

    expect(result.current[0]).toBe(true);
    expect(localStorage.getItem(SIDEBAR_STORAGE_KEY)).toBe("collapsed");

    act(() => {
      result.current[1]();
    });

    expect(result.current[0]).toBe(false);
    expect(localStorage.getItem(SIDEBAR_STORAGE_KEY)).toBe("expanded");
  });
});
