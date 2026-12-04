import { useState, type FormEvent } from "react";

type RenamePeerDialogProps = {
  deviceName: string;
  initialValue: string;
  busy?: boolean;
  onConfirm: (remarkName: string) => void;
  onCancel: () => void;
};

export function RenamePeerDialog({
  deviceName,
  initialValue,
  busy = false,
  onConfirm,
  onCancel,
}: RenamePeerDialogProps) {
  const [value, setValue] = useState(initialValue);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onConfirm(value.trim());
  }

  return (
    <div className="ms-dialog-backdrop">
      <form
        aria-label="重命名设备"
        aria-modal="true"
        className="ms-dialog"
        onSubmit={handleSubmit}
        role="dialog"
      >
        <h2 className="ms-dialog__title">重命名设备</h2>
        <p className="ms-dialog__body">设备：{deviceName}</p>
        <input
          aria-label="设备备注"
          className="ms-dialog__input"
          disabled={busy}
          maxLength={32}
          onChange={(event) => setValue(event.target.value)}
          placeholder="输入备注名"
          type="text"
          value={value}
        />
        <p className="ms-dialog__hint">留空保存会恢复显示设备原名。</p>
        <div className="ms-dialog__actions">
          <button
            className="ms-button ms-button--secondary"
            disabled={busy}
            onClick={onCancel}
            type="button"
          >
            取消
          </button>
          <button className="ms-button ms-button--primary" disabled={busy} type="submit">
            {busy ? "保存中…" : "保存"}
          </button>
        </div>
      </form>
    </div>
  );
}
