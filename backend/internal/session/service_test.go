package session

import (
	"errors"
	"testing"
	"time"
)

func TestSendTextMessageCreatesMessageWithPendingStatus(t *testing.T) {
	svc := NewService()
	msg := svc.NewTextMessage("conv-1", "hello")

	if msg.Kind != "text" || msg.Status != "sending" {
		t.Fatalf("unexpected message: %#v", msg)
	}
}

func TestStartPairingStoresPendingSession(t *testing.T) {
	svc := NewService()
	pairing := svc.StartPairing(PairingDraft{
		PairingID:         "pair-1",
		PeerDeviceID:      "peer-1",
		PeerDeviceName:    "office-pc",
		InitiatorNonce:    "nonce-a",
		ResponderNonce:    "nonce-b",
		RemoteFingerprint: "fingerprint-a",
		Initiator:         true,
	})

	if pairing.PeerDeviceID != "peer-1" {
		t.Fatalf("unexpected pairing: %#v", pairing)
	}
	if pairing.Status != PairingStatusPending {
		t.Fatalf("unexpected pairing status: %#v", pairing)
	}
	if len(svc.ListPairings()) != 1 {
		t.Fatalf("expected one pairing, got %#v", svc.ListPairings())
	}
}

func TestPairingBecomesConfirmedAfterLocalAndRemoteConfirm(t *testing.T) {
	svc := NewService()
	pairing := svc.StartPairing(PairingDraft{
		PairingID:         "pair-1",
		PeerDeviceID:      "peer-1",
		PeerDeviceName:    "office-pc",
		InitiatorNonce:    "nonce-a",
		ResponderNonce:    "nonce-b",
		RemoteFingerprint: "fingerprint-a",
		Initiator:         true,
	})

	localConfirmed, err := svc.MarkLocalConfirmed(pairing.PairingID)
	if err != nil {
		t.Fatalf("unexpected local confirm error: %v", err)
	}
	if localConfirmed.Status != PairingStatusPending {
		t.Fatalf("expected pending after local confirm, got %#v", localConfirmed)
	}

	remoteConfirmed, err := svc.MarkRemoteConfirmed(pairing.PairingID)
	if err != nil {
		t.Fatalf("unexpected remote confirm error: %v", err)
	}
	if remoteConfirmed.Status != PairingStatusConfirmed {
		t.Fatalf("expected confirmed pairing, got %#v", remoteConfirmed)
	}
	if !remoteConfirmed.LocalConfirmed || !remoteConfirmed.RemoteConfirmed {
		t.Fatalf("expected both confirmations, got %#v", remoteConfirmed)
	}
}

func TestPairingExpiresAfterTTLAndPrunes(t *testing.T) {
	svc := NewService()
	pairing := svc.StartPairing(PairingDraft{
		PairingID:      "pair-1",
		PeerDeviceID:   "peer-1",
		PeerDeviceName: "office-pc",
		InitiatorNonce: "nonce-a",
		ResponderNonce: "nonce-b",
		Initiator:      true,
	})

	svc.mu.Lock()
	raw := svc.pairings[pairing.PairingID]
	raw.ExpiresAt = time.Now().Add(-time.Second)
	svc.pairings[pairing.PairingID] = raw
	svc.mu.Unlock()

	projected, ok := svc.GetPairing(pairing.PairingID)
	if !ok || projected.Status != PairingStatusExpired {
		t.Fatalf("expected expired pairing, got %#v ok=%v", projected, ok)
	}
	if _, err := svc.MarkLocalConfirmed(pairing.PairingID); !errors.Is(err, ErrPairingExpired) {
		t.Fatalf("expected expired error, got %v", err)
	}

	svc.PruneExpired(time.Now().Add(PairingPruneRetention + 2*time.Second))
	if _, ok := svc.GetPairing(pairing.PairingID); ok {
		t.Fatal("expected expired pairing to be pruned")
	}
}

func TestIncomingPairingRequiresAcceptAndCanBeRejected(t *testing.T) {
	svc := NewService()
	pairing := svc.StartPairing(PairingDraft{
		PairingID:      "pair-in",
		PeerDeviceID:   "peer-1",
		PeerDeviceName: "office-pc",
		InitiatorNonce: "nonce-a",
		ResponderNonce: "nonce-b",
		Initiator:      false,
	})
	if pairing.LocalAccepted {
		t.Fatal("expected incoming pairing to require acceptance")
	}

	accepted, err := svc.AcceptPairing(pairing.PairingID)
	if err != nil {
		t.Fatalf("unexpected accept error: %v", err)
	}
	if !accepted.LocalAccepted {
		t.Fatalf("expected local acceptance, got %#v", accepted)
	}

	rejected, err := svc.MarkRejected(pairing.PairingID)
	if err != nil {
		t.Fatalf("unexpected reject error: %v", err)
	}
	if rejected.Status != PairingStatusRejected {
		t.Fatalf("expected rejected status, got %#v", rejected)
	}
	if _, err := svc.AcceptPairing(pairing.PairingID); !errors.Is(err, ErrPairingRejected) {
		t.Fatalf("expected rejected error, got %v", err)
	}
}

func TestStartOutgoingPairingResolvesIncomingConflict(t *testing.T) {
	cases := []struct {
		name          string
		localDeviceID string
		expectError   bool
		expectInited  bool
	}{
		{name: "local wins", localDeviceID: "alocal-1", expectError: false, expectInited: true},
		{name: "local loses", localDeviceID: "zlocal-1", expectError: true, expectInited: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService()
			svc.StartPairing(PairingDraft{
				PairingID:      "pair-in",
				PeerDeviceID:   "peer-2",
				PeerDeviceName: "peer",
				Initiator:      false,
			})

			pairing, err := svc.StartOutgoingPairing(tc.localDeviceID, PairingDraft{
				PairingID:      "pair-out",
				PeerDeviceID:   "peer-2",
				PeerDeviceName: "peer",
				Initiator:      true,
			})
			if tc.expectError {
				if !errors.Is(err, ErrPairingSuperseded) {
					t.Fatalf("expected superseded, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected start outgoing error: %v", err)
			} else if pairing.Initiator != tc.expectInited {
				t.Fatalf("unexpected pairing: %#v", pairing)
			}

			pending := svc.ListPairings()
			if len(pending) != 1 {
				t.Fatalf("expected exactly one pending pairing, got %#v", pending)
			}
			if pending[0].Initiator != tc.expectInited {
				t.Fatalf("unexpected remaining pairing: %#v", pending[0])
			}
		})
	}
}

func TestStartIncomingPairingResolvesOutgoingConflict(t *testing.T) {
	cases := []struct {
		name          string
		localDeviceID string
		expectCreated bool
	}{
		{name: "local wins keeps outgoing", localDeviceID: "alocal-1", expectCreated: false},
		{name: "local loses accepts incoming", localDeviceID: "zlocal-1", expectCreated: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService()
			svc.StartPairing(PairingDraft{
				PairingID:      "pair-out",
				PeerDeviceID:   "peer-2",
				PeerDeviceName: "peer",
				Initiator:      true,
			})

			_, supersededBy, err := svc.StartIncomingPairing(tc.localDeviceID, PairingDraft{
				PairingID:      "pair-in",
				PeerDeviceID:   "peer-2",
				PeerDeviceName: "peer",
				Initiator:      false,
			})
			if err != nil {
				t.Fatalf("unexpected start incoming error: %v", err)
			}
			if tc.expectCreated {
				if supersededBy != "" {
					t.Fatalf("expected incoming creation, got superseded by %s", supersededBy)
				}
			} else if supersededBy == "" {
				t.Fatal("expected local outgoing to win")
			}

			pending := svc.ListPairings()
			if len(pending) != 1 {
				t.Fatalf("expected exactly one pending pairing, got %#v", pending)
			}
			if pending[0].Initiator == tc.expectCreated {
				t.Fatalf("unexpected remaining pairing: %#v", pending[0])
			}
		})
	}
}

func TestStartOutgoingPairingIgnoresExpiredOrRejectedIncoming(t *testing.T) {
	for _, terminal := range []string{"expired", "rejected"} {
		t.Run(terminal, func(t *testing.T) {
			svc := NewService()
			incoming := svc.StartPairing(PairingDraft{
				PairingID:      "pair-in",
				PeerDeviceID:   "peer-2",
				PeerDeviceName: "peer",
				Initiator:      false,
			})
			if terminal == "expired" {
				svc.mu.Lock()
				raw := svc.pairings[incoming.PairingID]
				raw.ExpiresAt = time.Now().Add(-time.Second)
				svc.pairings[incoming.PairingID] = raw
				svc.mu.Unlock()
			} else {
				if _, err := svc.MarkRejected(incoming.PairingID); err != nil {
					t.Fatalf("unexpected reject error: %v", err)
				}
			}

			pairing, err := svc.StartOutgoingPairing("zlocal-1", PairingDraft{
				PairingID:      "pair-out",
				PeerDeviceID:   "peer-2",
				PeerDeviceName: "peer",
				Initiator:      true,
			})
			if err != nil {
				t.Fatalf("expected stale incoming to be ignored, got %v", err)
			}
			if !pairing.Initiator || pairing.PairingID != "pair-out" {
				t.Fatalf("unexpected pairing: %#v", pairing)
			}
			pending := svc.ListPairings()
			if len(pending) != 2 {
				t.Fatalf("expected incoming plus outgoing history, got %#v", pending)
			}
			pendingCount := 0
			for _, item := range pending {
				if item.Status == PairingStatusPending {
					pendingCount++
				}
			}
			if pendingCount != 1 {
				t.Fatalf("expected one pending pairing, got %#v", pending)
			}
		})
	}
}

func TestStartIncomingPairingIgnoresExpiredOrRejectedOutgoing(t *testing.T) {
	for _, terminal := range []string{"expired", "rejected"} {
		t.Run(terminal, func(t *testing.T) {
			svc := NewService()
			outgoing := svc.StartPairing(PairingDraft{
				PairingID:      "pair-out",
				PeerDeviceID:   "peer-2",
				PeerDeviceName: "peer",
				Initiator:      true,
			})
			if terminal == "expired" {
				svc.mu.Lock()
				raw := svc.pairings[outgoing.PairingID]
				raw.ExpiresAt = time.Now().Add(-time.Second)
				svc.pairings[outgoing.PairingID] = raw
				svc.mu.Unlock()
			} else {
				if _, err := svc.MarkRejected(outgoing.PairingID); err != nil {
					t.Fatalf("unexpected reject error: %v", err)
				}
			}

			pairing, supersededBy, err := svc.StartIncomingPairing("alocal-1", PairingDraft{
				PairingID:      "pair-in",
				PeerDeviceID:   "peer-2",
				PeerDeviceName: "peer",
				Initiator:      false,
			})
			if err != nil {
				t.Fatalf("unexpected start incoming error: %v", err)
			}
			if supersededBy != "" {
				t.Fatalf("expected stale outgoing to be ignored, superseded by %s", supersededBy)
			}
			if pairing.Initiator || pairing.PairingID != "pair-in" {
				t.Fatalf("unexpected pairing: %#v", pairing)
			}
		})
	}
}
