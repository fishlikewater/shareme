import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { applyTheme, loadTheme, THEME_STORAGE_KEY } from "./theme";

beforeEach(() => {
  localStorage.clear();
  delete document.documentElement.dataset.theme;
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("theme", () => {
  it("默认返回浅色主题", () => {
    expect(loadTheme()).toBe("light");
  });

  it("读取已持久化的深色主题", () => {
    localStorage.setItem(THEME_STORAGE_KEY, "dark");

    expect(loadTheme()).toBe("dark");
  });

  it("应用主题时写入 dataset 与 localStorage", () => {
    applyTheme("dark");

    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe("dark");

    applyTheme("light");

    expect(document.documentElement.dataset.theme).toBe("light");
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe("light");
  });

  it("存储不可用时回退浅色并仍应用 dataset", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage disabled");
    });
    expect(loadTheme()).toBe("light");

    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("storage disabled");
    });
    expect(() => applyTheme("dark")).not.toThrow();
    expect(document.documentElement.dataset.theme).toBe("dark");
  });
});
