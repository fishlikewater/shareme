import type { AppInfoSnapshot, UpdateStatusSnapshot } from "../lib/types";

type UpdatePanelProps = {
  appInfo?: AppInfoSnapshot;
  status?: UpdateStatusSnapshot;
  supported: boolean;
  onCheck: () => void;
  onDownload: () => void;
  onApply: () => void;
  onCancel: () => void;
  onOpenRelease: () => void;
};

export function UpdatePanel({
  appInfo,
  status,
  supported,
  onCheck,
  onDownload,
  onApply,
  onCancel,
  onOpenRelease,
}: UpdatePanelProps) {
  const phase = status?.phase ?? "";
  const currentVersion = appInfo?.version || status?.currentVersion || "";
  const releaseUrl = status?.releaseUrl?.trim() ?? "";
  const releaseNotes = status?.releaseNotes?.trim() ?? "";
  const progress = Math.min(100, Math.max(0, status?.progress ?? 0));
  const showReleaseNotes = (phase === "available" || phase === "ready") && Boolean(releaseNotes);
  const showReleaseLink =
    (phase === "available" || phase === "ready" || phase === "error") && Boolean(releaseUrl);

  if (!supported || phase === "unsupported") {
    return (
      <section className="ms-settings-card" aria-label="软件更新">
        <span className="ms-settings-card__title">软件更新</span>
        <p className="ms-theme-hint">当前版本：{currentVersion || "未知"}</p>
        <p className="ms-theme-hint">在线更新仅在桌面版可用，请在桌面应用中检查更新。</p>
      </section>
    );
  }

  return (
    <section className="ms-settings-card" aria-label="软件更新">
      <span className="ms-settings-card__title">软件更新</span>
      <p className="ms-theme-hint">当前版本：{currentVersion || "正在读取版本…"}</p>

      {!status ? (
        <p className="ms-theme-hint">正在读取更新状态…</p>
      ) : phase === "checking" ? (
        <p className="ms-theme-hint" role="status">
          正在检查更新…
        </p>
      ) : phase === "up-to-date" ? (
        <p className="ms-theme-hint">已是最新版本。</p>
      ) : phase === "available" ? (
        <p className="ms-theme-hint">发现新版本 {status.latestVersion}。</p>
      ) : phase === "downloading" ? (
        <p className="ms-theme-hint" role="status">
          正在下载 {status.latestVersion}：{Math.round(progress)}%
        </p>
      ) : phase === "ready" ? (
        <p className="ms-theme-hint">
          新版本 {status.latestVersion} 已下载并校验完成，重启后完成安装。
        </p>
      ) : phase === "error" ? (
        <p className="ms-manual-peer-error" role="alert">
          {status.error || "更新操作失败，请稍后重试。"}
        </p>
      ) : (
        <p className="ms-theme-hint">自动检查会在应用启动后运行，也可以立即检查。</p>
      )}

      {phase === "downloading" ? (
        <div className="ms-file-card__progress">
          <div
            aria-label="下载进度"
            aria-valuemax={100}
            aria-valuemin={0}
            aria-valuenow={Math.round(progress)}
            className="ms-file-card__progress-track"
            role="progressbar"
          >
            <span
              className="ms-file-card__progress-bar"
              style={{ width: `${progress}%` }}
            />
          </div>
          <span className="ms-file-card__percent">{Math.round(progress)}%</span>
        </div>
      ) : null}

      {showReleaseNotes ? (
        <pre
          className="ms-theme-hint"
          style={{ margin: 0, maxHeight: 160, overflow: "auto", whiteSpace: "pre-wrap" }}
        >
          {releaseNotes}
        </pre>
      ) : null}

      <div className="ms-button-row">
        {phase === "downloading" ? (
          <button className="ms-button ms-button--secondary" onClick={onCancel} type="button">
            取消下载
          </button>
        ) : phase === "available" ? (
          <button className="ms-button ms-button--primary" onClick={onDownload} type="button">
            下载更新
          </button>
        ) : phase === "ready" ? (
          <button className="ms-button ms-button--primary" onClick={onApply} type="button">
            立即重启安装
          </button>
        ) : null}

        {showReleaseLink ? (
          <button className="ms-button ms-button--secondary" onClick={onOpenRelease} type="button">
            打开发布页面
          </button>
        ) : null}

        {phase !== "downloading" ? (
          <button
            className="ms-button ms-button--secondary"
            disabled={phase === "checking"}
            onClick={onCheck}
            type="button"
          >
            {phase === "checking" ? "检查中…" : "检查更新"}
          </button>
        ) : null}
      </div>
    </section>
  );
}
