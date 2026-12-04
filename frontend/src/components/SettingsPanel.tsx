import { useEffect, useState, type FormEvent, type ReactNode } from "react";

import type { Theme } from "../lib/theme";
import type { SettingsSnapshot } from "../lib/types";

export type ServiceStatusTone = "ok" | "warn" | "error" | "neutral";

type SettingsPanelProps = {
  settings?: SettingsSnapshot;
  settingsLoading?: boolean;
  issues?: string[];
  theme: Theme;
  onThemeChange: (theme: Theme) => void;
  onSave: (settings: SettingsSnapshot) => Promise<void>;
  updatePanel?: ReactNode;
};

const themeOptions: { value: Theme; label: string }[] = [
  { value: "light", label: "浅色" },
  { value: "dark", label: "深色" },
];

export function SettingsPanel({
  settings,
  settingsLoading,
  issues,
  theme,
  onThemeChange,
  onSave,
  updatePanel,
}: SettingsPanelProps) {
  const [deviceName, setDeviceName] = useState(settings?.deviceName ?? "");
  const [downloadDir, setDownloadDir] = useState(settings?.downloadDir ?? "");
  const [maxAutoAcceptFileMB, setMaxAutoAcceptFileMB] = useState(
    String(settings?.maxAutoAcceptFileMB ?? 0),
  );
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string>();
  const [notice, setNotice] = useState<string>();

  useEffect(() => {
    if (!settings) {
      return;
    }
    setDeviceName(settings.deviceName);
    setDownloadDir(settings.downloadDir);
    setMaxAutoAcceptFileMB(String(settings.maxAutoAcceptFileMB));
  }, [settings]);

  const disabled = saving || settingsLoading || !settings;

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const nextName = deviceName.trim();
    const nextDir = downloadDir.trim();
    const nextLimit = Number(maxAutoAcceptFileMB);

    if (!nextName) {
      setError("请输入本机设备名称");
      setNotice(undefined);
      return;
    }
    if (!nextDir) {
      setError("请输入下载目录");
      setNotice(undefined);
      return;
    }
    if (!Number.isInteger(nextLimit) || nextLimit <= 0) {
      setError("自动接收上限必须是大于 0 的整数 MB");
      setNotice(undefined);
      return;
    }

    setSaving(true);
    setError(undefined);
    setNotice(undefined);
    try {
      await onSave({
        deviceName: nextName,
        downloadDir: nextDir,
        maxAutoAcceptFileMB: nextLimit,
      });
      setNotice("设置已保存");
    } catch (saveError) {
      setError(saveError instanceof Error ? saveError.message : "保存设置失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="ms-settings-panel" aria-label="设置">
      <header className="ms-settings-panel__header">
        <span className="ms-eyebrow">Workspace Settings</span>
        <h2 className="ms-settings-panel__title">设置</h2>
      </header>

      <section className="ms-settings-card" aria-label="常规设置">
        <span className="ms-settings-card__title">常规设置</span>
        <form className="ms-settings-form" noValidate onSubmit={handleSubmit}>
          <label className="ms-settings-field">
            <span className="ms-settings-field__label">本机设备名称</span>
            <input
              aria-label="设备名称"
              className="ms-settings-input"
              disabled={disabled}
              maxLength={32}
              onChange={(event) => setDeviceName(event.target.value)}
              placeholder="例如：小鱼的工作站"
              type="text"
              value={deviceName}
            />
          </label>

          <label className="ms-settings-field">
            <span className="ms-settings-field__label">下载目录</span>
            <input
              aria-label="下载目录"
              className="ms-settings-input"
              disabled={disabled}
              onChange={(event) => setDownloadDir(event.target.value)}
              placeholder="接收文件的保存目录"
              type="text"
              value={downloadDir}
            />
          </label>

          <label className="ms-settings-field">
            <span className="ms-settings-field__label">自动接收文件上限（MB）</span>
            <input
              aria-label="自动接收上限（MB）"
              className="ms-settings-input"
              disabled={disabled}
              min={1}
              onChange={(event) => setMaxAutoAcceptFileMB(event.target.value)}
              step={1}
              type="number"
              value={maxAutoAcceptFileMB}
            />
          </label>

          <div className="ms-button-row">
            <button className="ms-button ms-button--primary" disabled={disabled} type="submit">
              {saving ? "保存中…" : "保存设置"}
            </button>
            {!settings ? (
              <span className="ms-chip ms-chip--soft">
                {settingsLoading ? "正在读取本机设置…" : "尚未读取到本机设置"}
              </span>
            ) : null}
          </div>

          {notice ? (
            <p className="ms-manual-peer-hint" role="status">
              {notice}
            </p>
          ) : null}
          {error ? (
            <p className="ms-manual-peer-error" role="alert">
              {error}
            </p>
          ) : null}
        </form>
      </section>

      <section className="ms-settings-card" aria-label="外观设置">
        <span className="ms-settings-card__title">外观</span>
        <p className="ms-theme-hint">选择浅色或深色主题，切换后立即生效并记住偏好。</p>
        <div aria-label="主题" className="ms-theme-options" role="radiogroup">
          {themeOptions.map((option) => (
            <button
              aria-checked={theme === option.value}
              className={`ms-theme-option${theme === option.value ? " is-active" : ""}`}
              key={option.value}
              onClick={() => onThemeChange(option.value)}
              role="radio"
              type="button"
            >
              <span
                aria-hidden="true"
                className={`ms-theme-option__preview ms-theme-option__preview--${option.value}`}
              >
                <span />
                <span />
              </span>
              <span>{option.label}</span>
            </button>
          ))}
        </div>
      </section>

      {updatePanel}

      {issues?.length ? (
        <section className="ms-settings-card" aria-label="网络提示">
          <span className="ms-settings-card__title">网络提示</span>
          <ul className="ms-settings-issues">
            {issues.map((issue) => (
              <li key={issue}>{issue}</li>
            ))}
          </ul>
        </section>
      ) : null}
    </section>
  );
}

type SettingsSidebarProps = {
  localDeviceName: string;
  serviceStatusText: string;
  serviceStatusTone: ServiceStatusTone;
};

export function SettingsSidebar({
  localDeviceName,
  serviceStatusText,
  serviceStatusTone,
}: SettingsSidebarProps) {
  return (
    <aside className="ms-conversation-panel ms-settings-sidebar" aria-label="设置侧栏">
      <div className="ms-conversation-list__header">
        <span className="ms-conversation-list__title">本机</span>
      </div>
      <section className="ms-settings-card ms-settings-card--identity" aria-label="本机信息">
        <span className="ms-settings-card__avatar" aria-hidden="true">
          {buildAvatarLabel(localDeviceName)}
        </span>
        <div className="ms-settings-card__identity">
          <span className="ms-eyebrow">本机设备</span>
          <strong className="ms-settings-card__name">{localDeviceName}</strong>
          <span className={`ms-service-status ms-service-status--${serviceStatusTone}`}>
            {serviceStatusText}
          </span>
        </div>
      </section>
    </aside>
  );
}

function buildAvatarLabel(deviceName: string): string {
  const compact = deviceName.trim();
  if (compact.length <= 2) {
    return compact || "?";
  }
  return compact.slice(0, 2);
}
