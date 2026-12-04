package session

import "testing"

func TestPairingCodeIsStableForSameHandshakeInput(t *testing.T) {
	codeA := BuildPairingCode("nonce-a", "nonce-b", "fingerprint-a", "fingerprint-b")
	codeB := BuildPairingCode("nonce-a", "nonce-b", "fingerprint-a", "fingerprint-b")

	if codeA != codeB || len(codeA) != 6 {
		t.Fatalf("unexpected pairing code: %s %s", codeA, codeB)
	}
}

func TestPairingCodeBindsFingerprints(t *testing.T) {
	base := BuildPairingCode("nonce-a", "nonce-b", "fingerprint-a", "fingerprint-b")
	changedInitiator := BuildPairingCode("nonce-a", "nonce-b", "fingerprint-x", "fingerprint-b")
	changedResponder := BuildPairingCode("nonce-a", "nonce-b", "fingerprint-a", "fingerprint-x")

	if base == changedInitiator || base == changedResponder {
		t.Fatalf("expected fingerprint change to alter code: %s %s %s", base, changedInitiator, changedResponder)
	}
}

func TestPairingCodeMatchesAcrossRoles(t *testing.T) {
	initiator := NewService().StartPairing(PairingDraft{
		PairingID:         "pair-1",
		PeerDeviceID:      "peer-1",
		InitiatorNonce:    "nonce-local",
		ResponderNonce:    "nonce-peer",
		LocalFingerprint:  "fingerprint-local",
		RemoteFingerprint: "fingerprint-peer",
		Initiator:         true,
	})
	responder := NewService().StartPairing(PairingDraft{
		PairingID:         "pair-1",
		PeerDeviceID:      "local-1",
		InitiatorNonce:    "nonce-local",
		ResponderNonce:    "nonce-peer",
		LocalFingerprint:  "fingerprint-peer",
		RemoteFingerprint: "fingerprint-local",
		Initiator:         false,
	})

	if initiator.ShortCode != responder.ShortCode {
		t.Fatalf("expected both sides to derive same code: %s %s", initiator.ShortCode, responder.ShortCode)
	}
}
