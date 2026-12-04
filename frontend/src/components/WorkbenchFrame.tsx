import type { ReactNode } from "react";

type WorkbenchFrameProps = {
  commandError?: string;
  rail: ReactNode;
  sidebar: ReactNode;
  sidebarCollapsed: boolean;
  main: ReactNode;
};

export function WorkbenchFrame({
  commandError,
  rail,
  sidebar,
  sidebarCollapsed,
  main,
}: WorkbenchFrameProps) {
  return (
    <div className="ms-app">
      <div className={`ms-im-shell${sidebarCollapsed ? " ms-im-shell--collapsed" : ""}`}>
        {rail}
        <div
          className={`ms-sidebar-slot${sidebarCollapsed ? " is-collapsed" : ""}`}
          aria-hidden={sidebarCollapsed || undefined}
        >
          {sidebar}
        </div>
        {main}
      </div>
      {commandError ? (
        <div className="ms-toast" role="alert">
          {commandError}
        </div>
      ) : null}
    </div>
  );
}
