package desktop

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"shareme/backend/internal/app"
	"shareme/backend/internal/localfile"
)

type fakeRuntimeCommands struct {
	bootstrapFunc           func() (app.BootstrapSnapshot, error)
	startPairingFunc        func(context.Context, string) (app.PairingSnapshot, error)
	confirmPairingFunc      func(context.Context, string) (app.PairingSnapshot, error)
	acceptPairingFunc       func(context.Context, string) (app.PairingSnapshot, error)
	rejectPairingFunc       func(context.Context, string) (app.PairingSnapshot, error)
	addPeerByAddressFunc    func(context.Context, string) (app.PeerSnapshot, error)
	createConversationFunc  func(context.Context, string, string) (app.ConversationSnapshot, error)
	setConversationNameFunc func(context.Context, string, string) (app.ConversationSnapshot, error)
	sendTextFunc            func(context.Context, string, string) (app.MessageSnapshot, error)
	sendFileFunc            func(context.Context, string, string, int64, io.Reader, string) (app.TransferSnapshot, error)
	registerLocalFileFunc   func(context.Context, string) (app.LocalFileSnapshot, error)
	pickLocalFileFunc       func(context.Context) (app.LocalFileSnapshot, error)
	sendAcceleratedFunc     func(context.Context, string, string) (app.TransferSnapshot, error)
	listMessageHistoryFunc  func(context.Context, string, string) (app.MessageHistoryPageSnapshot, error)
	historyEndingAtFunc     func(context.Context, string, string) (app.MessageHistoryPageSnapshot, error)
	searchMessagesFunc      func(context.Context, string, string) (app.MessageSearchPageSnapshot, error)
	deletePeerFunc          func(context.Context, string) error
	deleteConversationFunc  func(context.Context, string) error
	setPeerRemarkFunc       func(context.Context, string, string) (app.PeerSnapshot, error)
	setPeerPinnedFunc       func(context.Context, string, bool) (app.PeerSnapshot, error)
	markConversationFunc    func(context.Context, string) (app.ConversationSnapshot, error)
	removeMessageFunc       func(context.Context, string) error
	removeMessagesFunc      func(context.Context, string, []string) (app.ConversationSnapshot, error)
	getSettingsFunc         func() (app.SettingsSnapshot, error)
	updateSettingsFunc      func(app.SettingsSnapshot) (app.SettingsSnapshot, error)
}

func (f *fakeRuntimeCommands) Bootstrap() (app.BootstrapSnapshot, error) {
	return f.bootstrapFunc()
}

func (f *fakeRuntimeCommands) StartPairing(ctx context.Context, peerDeviceID string) (app.PairingSnapshot, error) {
	return f.startPairingFunc(ctx, peerDeviceID)
}

func (f *fakeRuntimeCommands) ConfirmPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error) {
	return f.confirmPairingFunc(ctx, pairingID)
}

func (f *fakeRuntimeCommands) AcceptPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error) {
	return f.acceptPairingFunc(ctx, pairingID)
}

func (f *fakeRuntimeCommands) RejectPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error) {
	return f.rejectPairingFunc(ctx, pairingID)
}

func (f *fakeRuntimeCommands) AddPeerByAddress(ctx context.Context, address string) (app.PeerSnapshot, error) {
	return f.addPeerByAddressFunc(ctx, address)
}

func (f *fakeRuntimeCommands) CreateConversation(ctx context.Context, peerDeviceID string, name string) (app.ConversationSnapshot, error) {
	if f.createConversationFunc == nil {
		return app.ConversationSnapshot{}, nil
	}
	return f.createConversationFunc(ctx, peerDeviceID, name)
}

func (f *fakeRuntimeCommands) SetConversationName(ctx context.Context, conversationID string, name string) (app.ConversationSnapshot, error) {
	if f.setConversationNameFunc == nil {
		return app.ConversationSnapshot{}, nil
	}
	return f.setConversationNameFunc(ctx, conversationID, name)
}

func (f *fakeRuntimeCommands) SendTextMessage(ctx context.Context, conversationID string, body string) (app.MessageSnapshot, error) {
	return f.sendTextFunc(ctx, conversationID, body)
}

func (f *fakeRuntimeCommands) SendFile(ctx context.Context, conversationID string, fileName string, fileSize int64, content io.Reader, localPath string) (app.TransferSnapshot, error) {
	return f.sendFileFunc(ctx, conversationID, fileName, fileSize, content, localPath)
}

func (f *fakeRuntimeCommands) RegisterLocalFile(ctx context.Context, path string) (app.LocalFileSnapshot, error) {
	return f.registerLocalFileFunc(ctx, path)
}

func (f *fakeRuntimeCommands) PickLocalFile(ctx context.Context) (app.LocalFileSnapshot, error) {
	if f.pickLocalFileFunc == nil {
		return app.LocalFileSnapshot{}, nil
	}
	return f.pickLocalFileFunc(ctx)
}

func (f *fakeRuntimeCommands) SendAcceleratedFile(ctx context.Context, conversationID string, localFileID string) (app.TransferSnapshot, error) {
	return f.sendAcceleratedFunc(ctx, conversationID, localFileID)
}

func (f *fakeRuntimeCommands) ListMessageHistory(ctx context.Context, conversationID string, beforeCursor string) (app.MessageHistoryPageSnapshot, error) {
	return f.listMessageHistoryFunc(ctx, conversationID, beforeCursor)
}

func (f *fakeRuntimeCommands) ListMessageHistoryEndingAt(ctx context.Context, conversationID string, endingAtCursor string) (app.MessageHistoryPageSnapshot, error) {
	return f.historyEndingAtFunc(ctx, conversationID, endingAtCursor)
}

func (f *fakeRuntimeCommands) SearchMessages(ctx context.Context, conversationID string, query string) (app.MessageSearchPageSnapshot, error) {
	return f.searchMessagesFunc(ctx, conversationID, query)
}

func (f *fakeRuntimeCommands) DeletePeer(ctx context.Context, deviceID string) error {
	if f.deletePeerFunc == nil {
		return nil
	}
	return f.deletePeerFunc(ctx, deviceID)
}

func (f *fakeRuntimeCommands) DeleteConversation(ctx context.Context, conversationID string) error {
	if f.deleteConversationFunc == nil {
		return nil
	}
	return f.deleteConversationFunc(ctx, conversationID)
}

func (f *fakeRuntimeCommands) SetPeerRemark(ctx context.Context, deviceID string, remarkName string) (app.PeerSnapshot, error) {
	return f.setPeerRemarkFunc(ctx, deviceID, remarkName)
}

func (f *fakeRuntimeCommands) SetPeerPinned(ctx context.Context, deviceID string, pinned bool) (app.PeerSnapshot, error) {
	return f.setPeerPinnedFunc(ctx, deviceID, pinned)
}

func (f *fakeRuntimeCommands) MarkConversationRead(ctx context.Context, conversationID string) (app.ConversationSnapshot, error) {
	return f.markConversationFunc(ctx, conversationID)
}

func (f *fakeRuntimeCommands) RemoveMessage(ctx context.Context, messageID string) error {
	if f.removeMessageFunc == nil {
		return nil
	}
	return f.removeMessageFunc(ctx, messageID)
}

func (f *fakeRuntimeCommands) RemoveMessages(ctx context.Context, conversationID string, messageIDs []string) (app.ConversationSnapshot, error) {
	if f.removeMessagesFunc == nil {
		return app.ConversationSnapshot{}, nil
	}
	return f.removeMessagesFunc(ctx, conversationID, messageIDs)
}

func (f *fakeRuntimeCommands) GetSettings() (app.SettingsSnapshot, error) {
	if f.getSettingsFunc == nil {
		return app.SettingsSnapshot{}, nil
	}
	return f.getSettingsFunc()
}

func (f *fakeRuntimeCommands) UpdateSettings(settings app.SettingsSnapshot) (app.SettingsSnapshot, error) {
	if f.updateSettingsFunc == nil {
		return app.SettingsSnapshot{}, nil
	}
	return f.updateSettingsFunc(settings)
}

type fakeDialogs struct {
	openFileResult string
	openFileErr    error
}

func (f fakeDialogs) OpenFile(context.Context) (string, error) {
	if f.openFileErr != nil {
		return "", f.openFileErr
	}
	return f.openFileResult, nil
}

func TestBridgePassThroughCommandsReturnSnapshots(t *testing.T) {
	ctx := context.Background()
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{
			bootstrapFunc: func() (app.BootstrapSnapshot, error) {
				return app.BootstrapSnapshot{LocalDeviceName: "office-pc"}, nil
			},
			startPairingFunc: func(_ context.Context, peerDeviceID string) (app.PairingSnapshot, error) {
				if peerDeviceID != "peer-1" {
					t.Fatalf("unexpected peer id: %s", peerDeviceID)
				}
				return app.PairingSnapshot{PairingID: "pair-1"}, nil
			},
			confirmPairingFunc: func(_ context.Context, pairingID string) (app.PairingSnapshot, error) {
				if pairingID != "pair-1" {
					t.Fatalf("unexpected pairing id: %s", pairingID)
				}
				return app.PairingSnapshot{PairingID: pairingID, Status: "confirmed"}, nil
			},
			sendTextFunc: func(_ context.Context, conversationID string, body string) (app.MessageSnapshot, error) {
				if conversationID != "conv-1" || body != "hello" {
					t.Fatalf("unexpected send text args: %s %s", conversationID, body)
				}
				return app.MessageSnapshot{MessageID: "msg-1", Body: body}, nil
			},
			registerLocalFileFunc: func(_ context.Context, path string) (app.LocalFileSnapshot, error) {
				if path != "/tmp/demo.bin" {
					t.Fatalf("unexpected local file path: %s", path)
				}
				return app.LocalFileSnapshot{LocalFileID: "lf-1", DisplayName: "demo.bin"}, nil
			},
			sendAcceleratedFunc: func(_ context.Context, conversationID string, localFileID string) (app.TransferSnapshot, error) {
				if conversationID != "conv-1" || localFileID != "lf-1" {
					t.Fatalf("unexpected accelerated args: %s %s", conversationID, localFileID)
				}
				return app.TransferSnapshot{TransferID: "tx-1"}, nil
			},
			listMessageHistoryFunc: func(_ context.Context, conversationID string, beforeCursor string) (app.MessageHistoryPageSnapshot, error) {
				if conversationID != "conv-1" || beforeCursor != "cursor-1" {
					t.Fatalf("unexpected history args: %s %s", conversationID, beforeCursor)
				}
				return app.MessageHistoryPageSnapshot{ConversationID: conversationID}, nil
			},
		}
	}, fakeDialogs{openFileResult: "/tmp/demo.bin"})

	if snapshot, err := bridge.Bootstrap(ctx); err != nil || snapshot.LocalDeviceName != "office-pc" {
		t.Fatalf("Bootstrap() = %#v, %v", snapshot, err)
	}
	if pairing, err := bridge.StartPairing(ctx, "peer-1"); err != nil || pairing.PairingID != "pair-1" {
		t.Fatalf("StartPairing() = %#v, %v", pairing, err)
	}
	if pairing, err := bridge.ConfirmPairing(ctx, "pair-1"); err != nil || pairing.Status != "confirmed" {
		t.Fatalf("ConfirmPairing() = %#v, %v", pairing, err)
	}
	if message, err := bridge.SendText(ctx, "conv-1", "hello"); err != nil || message.MessageID != "msg-1" {
		t.Fatalf("SendText() = %#v, %v", message, err)
	}
	if snapshot, err := bridge.PickLocalFile(ctx); err != nil || snapshot.LocalFileID != "lf-1" {
		t.Fatalf("PickLocalFile() = %#v, %v", snapshot, err)
	}
	if transfer, err := bridge.SendAcceleratedFile(ctx, "conv-1", "lf-1"); err != nil || transfer.TransferID != "tx-1" {
		t.Fatalf("SendAcceleratedFile() = %#v, %v", transfer, err)
	}
	if page, err := bridge.ListMessageHistory(ctx, "conv-1", "cursor-1"); err != nil || page.ConversationID != "conv-1" {
		t.Fatalf("ListMessageHistory() = %#v, %v", page, err)
	}
}

func TestBridgeSendFileUsesNativeDialogAndStreamsLocalFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{
			sendFileFunc: func(_ context.Context, conversationID string, fileName string, fileSize int64, content io.Reader, localPath string) (app.TransferSnapshot, error) {
				if conversationID != "conv-1" {
					t.Fatalf("unexpected conversation id: %s", conversationID)
				}
				if fileName != "demo.txt" || fileSize != 5 {
					t.Fatalf("unexpected file metadata: %s %d", fileName, fileSize)
				}
				if localPath != path {
					t.Fatalf("localPath = %q, want %q", localPath, path)
				}
				if _, ok := content.(*os.File); !ok {
					t.Fatalf("expected direct os.File reader, got %T", content)
				}
				body, err := io.ReadAll(content)
				if err != nil {
					t.Fatalf("ReadAll() error = %v", err)
				}
				if string(body) != "hello" {
					t.Fatalf("unexpected body: %q", string(body))
				}
				return app.TransferSnapshot{TransferID: "tx-file-1", FileName: fileName}, nil
			},
		}
	}, fakeDialogs{openFileResult: path})

	transfer, err := bridge.SendFile(context.Background(), "conv-1")
	if err != nil {
		t.Fatalf("SendFile() error = %v", err)
	}
	if transfer.TransferID != "tx-file-1" {
		t.Fatalf("unexpected transfer: %#v", transfer)
	}
}

func TestBridgeSendFilePathStreamsDroppedLocalFileWithoutDialog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "drop.txt")
	if err := os.WriteFile(path, []byte("drop"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{
			sendFileFunc: func(_ context.Context, conversationID string, fileName string, fileSize int64, content io.Reader, localPath string) (app.TransferSnapshot, error) {
				if conversationID != "conv-1" {
					t.Fatalf("unexpected conversation id: %s", conversationID)
				}
				if fileName != "drop.txt" || fileSize != 4 {
					t.Fatalf("unexpected file metadata: %s %d", fileName, fileSize)
				}
				if localPath != path {
					t.Fatalf("localPath = %q, want %q", localPath, path)
				}
				body, err := io.ReadAll(content)
				if err != nil {
					t.Fatalf("ReadAll() error = %v", err)
				}
				if string(body) != "drop" {
					t.Fatalf("unexpected body: %q", string(body))
				}
				return app.TransferSnapshot{TransferID: "tx-drop-1", FileName: fileName}, nil
			},
		}
	}, fakeDialogs{openFileErr: errors.New("dialog should not open")})

	transfer, err := bridge.SendFilePath(context.Background(), "conv-1", path)
	if err != nil {
		t.Fatalf("SendFilePath() error = %v", err)
	}
	if transfer.TransferID != "tx-drop-1" {
		t.Fatalf("unexpected transfer: %#v", transfer)
	}
}

func TestBridgeManagementCommandsReturnSnapshots(t *testing.T) {
	ctx := context.Background()
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{
			historyEndingAtFunc: func(_ context.Context, conversationID string, endingAtCursor string) (app.MessageHistoryPageSnapshot, error) {
				if conversationID != "conv-1" || endingAtCursor != "cursor-2" {
					t.Fatalf("unexpected ending-at args: %s %s", conversationID, endingAtCursor)
				}
				return app.MessageHistoryPageSnapshot{ConversationID: conversationID, Messages: []app.MessageSnapshot{{MessageID: "msg-hit"}}}, nil
			},
			searchMessagesFunc: func(_ context.Context, conversationID string, query string) (app.MessageSearchPageSnapshot, error) {
				if conversationID != "conv-1" || query != "hello" {
					t.Fatalf("unexpected search args: %s %s", conversationID, query)
				}
				return app.MessageSearchPageSnapshot{Hits: []app.MessageSearchHitSnapshot{{Cursor: "cursor-search"}}}, nil
			},
			deletePeerFunc: func(_ context.Context, deviceID string) error {
				if deviceID != "peer-1" {
					t.Fatalf("unexpected delete peer id: %s", deviceID)
				}
				return nil
			},
			deleteConversationFunc: func(_ context.Context, conversationID string) error {
				if conversationID != "conv-1" {
					t.Fatalf("unexpected delete conversation id: %s", conversationID)
				}
				return nil
			},
			setPeerRemarkFunc: func(_ context.Context, deviceID string, remarkName string) (app.PeerSnapshot, error) {
				if deviceID != "peer-1" || remarkName != "老板" {
					t.Fatalf("unexpected remark args: %s %s", deviceID, remarkName)
				}
				return app.PeerSnapshot{DeviceID: deviceID, RemarkName: remarkName}, nil
			},
			setPeerPinnedFunc: func(_ context.Context, deviceID string, pinned bool) (app.PeerSnapshot, error) {
				if deviceID != "peer-1" || !pinned {
					t.Fatalf("unexpected pinned args: %s %v", deviceID, pinned)
				}
				return app.PeerSnapshot{DeviceID: deviceID, Pinned: pinned}, nil
			},
			markConversationFunc: func(_ context.Context, conversationID string) (app.ConversationSnapshot, error) {
				if conversationID != "conv-1" {
					t.Fatalf("unexpected mark read id: %s", conversationID)
				}
				return app.ConversationSnapshot{ConversationID: conversationID}, nil
			},
		}
	}, fakeDialogs{})

	if page, err := bridge.ListMessageHistoryEndingAt(ctx, "conv-1", "cursor-2"); err != nil || len(page.Messages) != 1 || page.Messages[0].MessageID != "msg-hit" {
		t.Fatalf("ListMessageHistoryEndingAt() = %#v, %v", page, err)
	}
	if page, err := bridge.SearchMessages(ctx, "conv-1", "hello"); err != nil || len(page.Hits) != 1 || page.Hits[0].Cursor != "cursor-search" {
		t.Fatalf("SearchMessages() = %#v, %v", page, err)
	}
	if err := bridge.DeletePeer(ctx, "peer-1"); err != nil {
		t.Fatalf("DeletePeer() error = %v", err)
	}
	if err := bridge.DeleteConversation(ctx, "conv-1"); err != nil {
		t.Fatalf("DeleteConversation() error = %v", err)
	}
	if peer, err := bridge.SetPeerRemark(ctx, "peer-1", "老板"); err != nil || peer.RemarkName != "老板" {
		t.Fatalf("SetPeerRemark() = %#v, %v", peer, err)
	}
	if peer, err := bridge.SetPeerPinned(ctx, "peer-1", true); err != nil || !peer.Pinned {
		t.Fatalf("SetPeerPinned() = %#v, %v", peer, err)
	}
	if conversation, err := bridge.MarkConversationRead(ctx, "conv-1"); err != nil || conversation.ConversationID != "conv-1" {
		t.Fatalf("MarkConversationRead() = %#v, %v", conversation, err)
	}
}

func TestBridgePropagatesErrors(t *testing.T) {
	serviceErr := errors.New("send failed")
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{
			sendTextFunc: func(context.Context, string, string) (app.MessageSnapshot, error) {
				return app.MessageSnapshot{}, serviceErr
			},
		}
	}, fakeDialogs{})

	if _, err := bridge.SendText(context.Background(), "conv-1", "hello"); !errors.Is(err, serviceErr) {
		t.Fatalf("expected SendText() to propagate service error, got %v", err)
	}
}

func TestBridgeWithoutDialogsRejectsFilePicker(t *testing.T) {
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{}
	}, nil)

	_, err := bridge.SendFile(context.Background(), "conv-1")
	if err == nil || err.Error() != "file dialog is not available" {
		t.Fatalf("expected default dialog error, got %v", err)
	}

	_, err = bridge.PickLocalFile(context.Background())
	if err == nil || err.Error() != "file dialog is not available" {
		t.Fatalf("expected default dialog error from PickLocalFile(), got %v", err)
	}
}

func TestBridgeSendFilePropagatesDialogError(t *testing.T) {
	dialogErr := errors.New("dialog failed")
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{}
	}, fakeDialogs{openFileErr: dialogErr})

	if _, err := bridge.SendFile(context.Background(), "conv-1"); !errors.Is(err, dialogErr) {
		t.Fatalf("expected SendFile() to propagate dialog error, got %v", err)
	}
}

func TestBridgeSendFilePropagatesRuntimeError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	runtimeErr := errors.New("send failed")
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{
			sendFileFunc: func(context.Context, string, string, int64, io.Reader, string) (app.TransferSnapshot, error) {
				return app.TransferSnapshot{}, runtimeErr
			},
		}
	}, fakeDialogs{openFileResult: path})

	if _, err := bridge.SendFile(context.Background(), "conv-1"); !errors.Is(err, runtimeErr) {
		t.Fatalf("expected SendFile() to propagate runtime error, got %v", err)
	}
}

func TestBridgePickLocalFileTreatsEmptyPathAsCancelled(t *testing.T) {
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{}
	}, fakeDialogs{})

	if _, err := bridge.PickLocalFile(context.Background()); !errors.Is(err, localfile.ErrPickerCancelled) {
		t.Fatalf("expected PickLocalFile() to treat empty path as cancellation, got %v", err)
	}
}

func TestBridgePickLocalFilePropagatesRuntimeError(t *testing.T) {
	runtimeErr := errors.New("register failed")
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{
			registerLocalFileFunc: func(context.Context, string) (app.LocalFileSnapshot, error) {
				return app.LocalFileSnapshot{}, runtimeErr
			},
		}
	}, fakeDialogs{openFileResult: "/tmp/demo.bin"})

	if _, err := bridge.PickLocalFile(context.Background()); !errors.Is(err, runtimeErr) {
		t.Fatalf("expected PickLocalFile() to propagate runtime error, got %v", err)
	}
}

func TestBridgeForwardsConversationCommands(t *testing.T) {
	ctx := context.Background()
	bridge := NewBridge(func() RuntimeCommands {
		return &fakeRuntimeCommands{
			createConversationFunc: func(_ context.Context, peerDeviceID string, name string) (app.ConversationSnapshot, error) {
				if peerDeviceID != "peer-1" || name != "项目讨论" {
					t.Fatalf("unexpected create conversation args: %s %s", peerDeviceID, name)
				}
				return app.ConversationSnapshot{ConversationID: "conv-new", PeerDeviceID: peerDeviceID, Name: name}, nil
			},
			setConversationNameFunc: func(_ context.Context, conversationID string, name string) (app.ConversationSnapshot, error) {
				if conversationID != "conv-1" || name != "改名" {
					t.Fatalf("unexpected set name args: %s %s", conversationID, name)
				}
				return app.ConversationSnapshot{ConversationID: conversationID, Name: name}, nil
			},
			sendTextFunc: func(_ context.Context, conversationID string, body string) (app.MessageSnapshot, error) {
				if conversationID != "conv-1" || body != "hello" {
					t.Fatalf("unexpected send text args: %s %s", conversationID, body)
				}
				return app.MessageSnapshot{MessageID: "msg-1", Body: body}, nil
			},
			removeMessagesFunc: func(_ context.Context, conversationID string, messageIDs []string) (app.ConversationSnapshot, error) {
				if conversationID != "conv-1" || len(messageIDs) != 2 || messageIDs[0] != "msg-1" || messageIDs[1] != "msg-2" {
					t.Fatalf("unexpected remove messages args: %s %#v", conversationID, messageIDs)
				}
				return app.ConversationSnapshot{ConversationID: conversationID, UnreadCount: 0}, nil
			},
			getSettingsFunc: func() (app.SettingsSnapshot, error) {
				return app.SettingsSnapshot{DeviceName: "office-pc", DownloadDir: "/data/downloads", MaxAutoAcceptFileMB: 32}, nil
			},
			updateSettingsFunc: func(settings app.SettingsSnapshot) (app.SettingsSnapshot, error) {
				if settings.DeviceName != "客厅电脑" || settings.DownloadDir != "/data/downloads-2" || settings.MaxAutoAcceptFileMB != 128 {
					t.Fatalf("unexpected settings payload: %#v", settings)
				}
				return settings, nil
			},
		}
	}, fakeDialogs{})

	if conversation, err := bridge.CreateConversation(ctx, "peer-1", "项目讨论"); err != nil || conversation.ConversationID != "conv-new" {
		t.Fatalf("CreateConversation() = %#v, %v", conversation, err)
	}
	if conversation, err := bridge.SetConversationName(ctx, "conv-1", "改名"); err != nil || conversation.Name != "改名" {
		t.Fatalf("SetConversationName() = %#v, %v", conversation, err)
	}
	if message, err := bridge.SendText(ctx, "conv-1", "hello"); err != nil || message.MessageID != "msg-1" {
		t.Fatalf("SendText() = %#v, %v", message, err)
	}
	if conversation, err := bridge.RemoveMessages(ctx, "conv-1", []string{"msg-1", "msg-2"}); err != nil || conversation.UnreadCount != 0 {
		t.Fatalf("RemoveMessages() = %#v, %v", conversation, err)
	}
	if settings, err := bridge.GetSettings(); err != nil || settings.DeviceName != "office-pc" {
		t.Fatalf("GetSettings() = %#v, %v", settings, err)
	}
	if settings, err := bridge.UpdateSettings(app.SettingsSnapshot{DeviceName: "客厅电脑", DownloadDir: "/data/downloads-2", MaxAutoAcceptFileMB: 128}); err != nil || settings.DeviceName != "客厅电脑" {
		t.Fatalf("UpdateSettings() = %#v, %v", settings, err)
	}
}
