import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { applyTheme, loadTheme } from "./lib/theme";
import "./styles.css";

// Wails v3 只在 /wails/runtime.js 模块被导入时设置 window.wails，
// 入口必须先加载它，否则 createDefaultLocalApi 在桌面壳内拿不到命令绑定。
async function loadDesktopRuntime(): Promise<void> {
  if (typeof (window as { wails?: unknown }).wails === "object") {
    return;
  }
  const runtimePath = "/wails/runtime.js";
  await import(/* @vite-ignore */ runtimePath).catch(() => undefined);
}

const container = document.getElementById("root") as HTMLElement;
applyTheme(loadTheme());

void loadDesktopRuntime().finally(() => {
  ReactDOM.createRoot(container).render(
    <React.StrictMode>
      <App />
    </React.StrictMode>,
  );
});
