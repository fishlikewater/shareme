import { afterEach, describe, expect, it, vi } from "vitest";

const mockApi = {
  bootstrap: vi.fn(),
  startPairing: vi.fn(),
  confirmPairing: vi.fn(),
    acceptPairing: vi.fn(),
    rejectPairing: vi.fn(),
    addPeerByAddress: vi.fn(),
  sendText: vi.fn(),
  sendFile: vi.fn(),
  pickLocalFile: vi.fn(),
  sendAcceleratedFile: vi.fn(),
  listMessageHistory: vi.fn(),
  subscribeEvents: vi.fn(() => ({ close: vi.fn(), reconnect: vi.fn() })),
};

const createDesktopApiClient = vi.fn(() => mockApi);
const createWails3ApiClient = vi.fn(() => mockApi);
const createLocalhostApiClient = vi.fn(() => mockApi);
const hasDesktopApiBindings = vi.fn();
const hasWails3Bindings = vi.fn();

vi.mock("./desktop-api", () => ({
  createDesktopApiClient,
  hasDesktopApiBindings,
}));

vi.mock("./wails3-api", () => ({
  createWails3ApiClient,
  hasWails3Bindings,
}));

vi.mock("./localhost-api", () => ({
  createLocalhostApiClient,
}));

describe("createDefaultLocalApi", () => {
  const originalWindow = globalThis.window;

  afterEach(() => {
    vi.resetModules();
    vi.clearAllMocks();
    Object.defineProperty(globalThis, "window", {
      configurable: true,
      value: originalWindow,
    });
  });

  it("Wails v3 bindings 可用时优先返回 v3 client", async () => {
    hasWails3Bindings.mockReturnValue(true);
    hasDesktopApiBindings.mockReturnValue(true);

    const { createDefaultLocalApi } = await import("./api");
    const api = createDefaultLocalApi();

    expect(api).toBe(mockApi);
    expect(createWails3ApiClient).toHaveBeenCalledTimes(1);
    expect(createDesktopApiClient).not.toHaveBeenCalled();
    expect(createLocalhostApiClient).not.toHaveBeenCalled();
  });

  it("桌面 bindings 可用且没有 Wails v3 时返回 desktop client", async () => {
    hasWails3Bindings.mockReturnValue(false);
    hasDesktopApiBindings.mockReturnValue(true);

    const { createDefaultLocalApi } = await import("./api");
    const api = createDefaultLocalApi();

    expect(api).toBe(mockApi);
    expect(createDesktopApiClient).toHaveBeenCalledTimes(1);
    expect(createWails3ApiClient).not.toHaveBeenCalled();
    expect(createLocalhostApiClient).not.toHaveBeenCalled();
  });

  it.each(["localhost", "127.0.0.1", "[::1]"])(
    "桌面 bindings 不可用且页面位于 %s 时切换到 localhost client",
    async (hostname) => {
      hasWails3Bindings.mockReturnValue(false);
      hasDesktopApiBindings.mockReturnValue(false);
      Object.defineProperty(globalThis, "window", {
        configurable: true,
        value: {
          location: {
            hostname,
            origin: `http://${hostname}:52350`,
          },
        },
      });

      const { createDefaultLocalApi } = await import("./api");
      const api = createDefaultLocalApi();

      expect(api).toBe(mockApi);
      expect(createDesktopApiClient).not.toHaveBeenCalled();
      expect(createLocalhostApiClient).toHaveBeenCalledWith({
        origin: `http://${hostname}:52350`,
      });
    },
  );

  it("非 loopback 浏览器且没有桌面 bindings 时抛错", async () => {
    hasWails3Bindings.mockReturnValue(false);
    hasDesktopApiBindings.mockReturnValue(false);
    Object.defineProperty(globalThis, "window", {
      configurable: true,
      value: {
        location: {
          hostname: "example.com",
          origin: "https://example.com",
        },
      },
    });

    const { createDefaultLocalApi } = await import("./api");

    expect(() => createDefaultLocalApi()).toThrowError("local api bindings not available");
    expect(createDesktopApiClient).not.toHaveBeenCalled();
    expect(createLocalhostApiClient).not.toHaveBeenCalled();
  });
});
