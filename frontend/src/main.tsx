import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { hasWails3Bindings } from "./lib/wails3-api";
import { applyTheme, loadTheme } from "./lib/theme";
import "./styles.css";

// Wails v3 只在 /wails/runtime.js 模块被导入时安装 Call/Events 绑定；
// 框架预注入的 window.wails 可能是空对象，必须按绑定能力判断而非对象类型。
async function loadDesktopRuntime(): Promise<void> {
  if (hasWails3Bindings()) {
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
