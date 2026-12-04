type ConfirmDialogProps = {
  title: string;
  description?: string;
  confirmLabel?: string;
  busy?: boolean;
  tone?: "default" | "danger";
  onConfirm: () => void;
  onCancel: () => void;
};

export function ConfirmDialog({
  title,
  description,
  confirmLabel = "确认",
  busy = false,
  tone = "default",
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  return (
    <div className="ms-dialog-backdrop">
      <section aria-label={title} aria-modal="true" className="ms-dialog" role="dialog">
        <h2 className="ms-dialog__title">{title}</h2>
        {description ? <p className="ms-dialog__body">{description}</p> : null}
        <div className="ms-dialog__actions">
          <button
            className="ms-button ms-button--secondary"
            disabled={busy}
            onClick={onCancel}
            type="button"
          >
            取消
          </button>
          <button
            className={`ms-button ${tone === "danger" ? "ms-button--danger" : "ms-button--primary"}`}
            disabled={busy}
            onClick={onConfirm}
            type="button"
          >
            {busy ? "处理中…" : confirmLabel}
          </button>
        </div>
      </section>
    </div>
  );
}
