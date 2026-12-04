import { useState, type FormEvent } from "react";

type RenameConversationDialogProps = {
  deviceName: string;
  initialValue: string;
  busy?: boolean;
  onConfirm: (name: string) => void;
  onCancel: () => void;
};

export function RenameConversationDialog({
  deviceName,
  initialValue,
  busy = false,
  onConfirm,
  onCancel,
}: RenameConversationDialogProps) {
  const [value, setValue] = useState(initialValue);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onConfirm(value.trim());
  }

  return (
    <div className="ms-dialog-backdrop">
      <form
        aria-label="重命名会话"
        aria-modal="true"
        className="ms-dialog"
        onSubmit={handleSubmit}
        role="dialog"
      >
        <h2 className="ms-dialog__title">重命名会话</h2>
        <p className="ms-dialog__body">所属设备：{deviceName}</p>
        <input
          aria-label="会话名称"
          className="ms-dialog__input"
          disabled={busy}
          maxLength={32}
          onChange={(event) => setValue(event.target.value)}
          placeholder="输入会话名称"
          type="text"
          value={value}
        />
        <p className="ms-dialog__hint">留空保存会恢复显示设备名称。</p>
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
