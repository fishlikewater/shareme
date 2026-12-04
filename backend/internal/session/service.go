package session

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"shareme/backend/internal/domain"
)

type Service struct {
	mu       sync.RWMutex
	pairings map[string]PairingSession
	messages []domain.Message
}

func NewService() *Service {
	return &Service{
		pairings: make(map[string]PairingSession),
	}
}

type PairingDraft struct {
	PairingID         string
	PeerDeviceID      string
	PeerDeviceName    string
	InitiatorNonce    string
	ResponderNonce    string
	RemoteFingerprint string
	LocalFingerprint  string
	Initiator         bool
}

func (s *Service) StartPairing(draft PairingDraft) PairingSession {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.startPairingLocked(draft)
}

func (s *Service) StartOutgoingPairing(
	localDeviceID string,
	draft PairingDraft,
) (PairingSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	for pairingID, pairing := range s.pairings {
		if pairing.Initiator || pairing.PeerDeviceID != draft.PeerDeviceID {
			continue
		}
		if projectPairing(pairing, now).Status != PairingStatusPending {
			continue
		}
		if localDeviceID < draft.PeerDeviceID {
			delete(s.pairings, pairingID)
			continue
		}
		return PairingSession{}, ErrPairingSuperseded
	}

	return s.startPairingLocked(draft), nil
}

func (s *Service) StartIncomingPairing(
	localDeviceID string,
	draft PairingDraft,
) (PairingSession, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	for pairingID, pairing := range s.pairings {
		if !pairing.Initiator || pairing.PeerDeviceID != draft.PeerDeviceID {
			continue
		}
		if projectPairing(pairing, now).Status != PairingStatusPending {
			continue
		}
		if localDeviceID < draft.PeerDeviceID {
			return PairingSession{}, pairingID, nil
		}
		delete(s.pairings, pairingID)
	}

	return s.startPairingLocked(draft), "", nil
}

func (s *Service) startPairingLocked(draft PairingDraft) PairingSession {
	pairingID := draft.PairingID
	if pairingID == "" {
		pairingID = nextID("pair")
	}

	now := time.Now().UTC()
	initiatorFingerprint := draft.LocalFingerprint
	responderFingerprint := draft.RemoteFingerprint
	if !draft.Initiator {
		initiatorFingerprint = draft.RemoteFingerprint
		responderFingerprint = draft.LocalFingerprint
	}
	pairing := PairingSession{
		PairingID:         pairingID,
		PeerDeviceID:      draft.PeerDeviceID,
		PeerDeviceName:    draft.PeerDeviceName,
		ShortCode:         BuildPairingCode(draft.InitiatorNonce, draft.ResponderNonce, initiatorFingerprint, responderFingerprint),
		Status:            PairingStatusPending,
		InitiatorNonce:    draft.InitiatorNonce,
		ResponderNonce:    draft.ResponderNonce,
		RemoteFingerprint: draft.RemoteFingerprint,
		LocalFingerprint:  draft.LocalFingerprint,
		Initiator:         draft.Initiator,
		LocalAccepted:     draft.Initiator,
		CreatedAt:         now,
		ExpiresAt:         now.Add(PairingTTL),
	}
	s.pairings[pairing.PairingID] = pairing
	return pairing
}

func (s *Service) ListPairings() []PairingSession {
	s.mu.RLock()
	defer s.mu.RUnlock()

	now := time.Now().UTC()
	pairings := make([]PairingSession, 0, len(s.pairings))
	for _, pairing := range s.pairings {
		pairings = append(pairings, projectPairing(pairing, now))
	}
	return pairings
}

func (s *Service) AcceptPairing(pairingID string) (PairingSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	pairing, err := s.activePairingLocked(pairingID)
	if err != nil {
		return PairingSession{}, err
	}

	pairing.LocalAccepted = true
	s.pairings[pairingID] = pairing
	return pairing, nil
}

func (s *Service) MarkRejected(pairingID string) (PairingSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	pairing, ok := s.pairings[pairingID]
	if !ok {
		return PairingSession{}, ErrPairingNotFound
	}
	pairing.Status = PairingStatusRejected
	pairing.LocalAccepted = false
	s.pairings[pairingID] = pairing
	return pairing, nil
}

func (s *Service) MarkLocalConfirmed(pairingID string) (PairingSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	pairing, err := s.activePairingLocked(pairingID)
	if err != nil {
		return PairingSession{}, err
	}

	pairing.LocalConfirmed = true
	pairing.Status = pairingStatus(pairing)
	s.pairings[pairingID] = pairing
	return pairing, nil
}

func (s *Service) MarkRemoteConfirmed(pairingID string) (PairingSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	pairing, err := s.activePairingLocked(pairingID)
	if err != nil {
		return PairingSession{}, err
	}

	pairing.RemoteConfirmed = true
	pairing.Status = pairingStatus(pairing)
	s.pairings[pairingID] = pairing
	return pairing, nil
}

func (s *Service) CancelPairing(pairingID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.pairings, pairingID)
}

func (s *Service) PruneExpired(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cutoff := now.UTC().Add(-PairingPruneRetention)
	for pairingID, pairing := range s.pairings {
		if !pairing.ExpiresAt.IsZero() && pairing.ExpiresAt.Before(cutoff) {
			delete(s.pairings, pairingID)
		}
	}
}

func (s *Service) GetPairing(pairingID string) (PairingSession, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	pairing, ok := s.pairings[pairingID]
	if !ok {
		return PairingSession{}, false
	}
	return projectPairing(pairing, time.Now().UTC()), true
}

func (s *Service) activePairingLocked(pairingID string) (PairingSession, error) {
	pairing, ok := s.pairings[pairingID]
	if !ok {
		return PairingSession{}, ErrPairingNotFound
	}
	pairing = projectPairing(pairing, time.Now().UTC())
	if pairing.Status == PairingStatusExpired {
		return PairingSession{}, ErrPairingExpired
	}
	if pairing.Status == PairingStatusRejected {
		return PairingSession{}, ErrPairingRejected
	}
	return pairing, nil
}

func projectPairing(pairing PairingSession, now time.Time) PairingSession {
	if pairing.Status == PairingStatusConfirmed || pairing.Status == PairingStatusRejected {
		return pairing
	}
	if !pairing.ExpiresAt.IsZero() && !now.Before(pairing.ExpiresAt) {
		pairing.Status = PairingStatusExpired
	}
	return pairing
}

func (s *Service) NewTextMessage(conversationID string, body string) domain.Message {
	s.mu.Lock()
	defer s.mu.Unlock()

	message := domain.Message{
		MessageID:      nextID("msg"),
		ConversationID: conversationID,
		Kind:           "text",
		Body:           body,
		Status:         "sending",
		CreatedAt:      time.Now().UTC(),
	}
	s.messages = append(s.messages, message)
	return message
}

func nextID(prefix string) string {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		return prefix + "-fallback"
	}

	return prefix + "-" + hex.EncodeToString(bytes)
}

func pairingStatus(pairing PairingSession) PairingStatus {
	if pairing.LocalConfirmed && pairing.RemoteConfirmed {
		return PairingStatusConfirmed
	}
	return PairingStatusPending
}
