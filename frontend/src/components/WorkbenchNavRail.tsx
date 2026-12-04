import type { ServiceStatusTone } from "./SettingsPanel";

export type WorkbenchView = "devices" | "sessions" | "add" | "settings";

const navItems: Array<{ view: WorkbenchView; label: string }> = [
  { view: "devices", label: "设备" },
  { view: "sessions", label: "会话" },
  { view: "add", label: "添加" },
  { view: "settings", label: "设置" },
];

type WorkbenchNavRailProps = {
  localDeviceName: string;
  activeView: WorkbenchView;
  unreadTotal: number;
  serviceStatusText: string;
  serviceStatusTone: ServiceStatusTone;
  sidebarCollapsed: boolean;
  onSelectView: (view: WorkbenchView) => void;
  onToggleSidebar: () => void;
};

export function WorkbenchNavRail({
  localDeviceName,
  activeView,
  unreadTotal,
  serviceStatusText,
  serviceStatusTone,
  sidebarCollapsed,
  onSelectView,
  onToggleSidebar,
}: WorkbenchNavRailProps) {
  return (
    <nav className="ms-nav-rail" aria-label="工作台导航">
      <span className="ms-nav-rail__avatar" aria-hidden="true">
        {buildShortName(localDeviceName)}
      </span>
      <span className="ms-nav-rail__device-name" title={localDeviceName}>
        {localDeviceName}
      </span>

      {navItems.map((item) => (
        <button
          aria-label={item.label}
          aria-pressed={activeView === item.view}
          className={`ms-nav-rail__button${activeView === item.view ? " is-active" : ""}`}
          key={item.view}
          onClick={() => onSelectView(item.view)}
          type="button"
        >
          {item.label}
          {item.view === "sessions" && unreadTotal > 0 ? (
            <span className="ms-unread-badge" aria-label={`${unreadTotal} 条未读`}>
              {unreadTotal > 99 ? "99+" : unreadTotal}
            </span>
          ) : null}
        </button>
      ))}

      <button
        aria-expanded={!sidebarCollapsed}
        aria-label={sidebarCollapsed ? "展开侧栏" : "收起侧栏"}
        className="ms-nav-rail__collapse"
        onClick={onToggleSidebar}
        title={sidebarCollapsed ? "展开侧栏" : "收起侧栏"}
        type="button"
      >
        {sidebarCollapsed ? "»" : "«"}
      </button>

      <span
        aria-label={serviceStatusText}
        className={`ms-nav-rail__status ms-status-dot ${resolveStatusDotClass(serviceStatusTone)}`}
        role="img"
        title={serviceStatusText}
      />
    </nav>
  );
}

function resolveStatusDotClass(tone: ServiceStatusTone): string {
  if (tone === "ok") {
    return "ms-status-dot--ok";
  }
  if (tone === "warn") {
    return "ms-status-dot--warn";
  }
  if (tone === "error") {
    return "ms-status-dot--error";
  }
  return "ms-status-dot--muted";
}

function buildShortName(deviceName: string): string {
  const compact = deviceName.trim();
  if (compact.length <= 2) {
    return compact || "?";
  }
  return compact.slice(0, 2);
}
