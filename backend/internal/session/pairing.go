package session

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"time"
)

type PairingStatus string

const (
	PairingStatusPending   PairingStatus = "pending"
	PairingStatusConfirmed PairingStatus = "confirmed"
	PairingStatusRejected  PairingStatus = "rejected"
	PairingStatusExpired   PairingStatus = "expired"
)

const PairingTTL = 2 * time.Minute
const PairingPruneRetention = 2 * time.Minute

type PairingSession struct {
	PairingID         string        `json:"pairingId"`
	PeerDeviceID      string        `json:"peerDeviceId"`
	PeerDeviceName    string        `json:"peerDeviceName"`
	ShortCode         string        `json:"shortCode"`
	Status            PairingStatus `json:"status"`
	InitiatorNonce    string        `json:"initiatorNonce"`
	ResponderNonce    string        `json:"responderNonce"`
	RemoteFingerprint string        `json:"remoteFingerprint"`
	LocalFingerprint  string        `json:"localFingerprint"`
	Initiator         bool          `json:"initiator"`
	LocalAccepted     bool          `json:"localAccepted"`
	LocalConfirmed    bool          `json:"localConfirmed"`
	RemoteConfirmed   bool          `json:"remoteConfirmed"`
	CreatedAt         time.Time     `json:"createdAt"`
	ExpiresAt         time.Time     `json:"expiresAt"`
}

var ErrPairingNotFound = errors.New("pairing not found")
var ErrPairingExpired = errors.New("pairing expired")
var ErrPairingRejected = errors.New("pairing rejected")
var ErrPairingSuperseded = errors.New("对方同时发起配对，已切换为对方发起")

func BuildPairingCode(initiatorNonce string, responderNonce string, initiatorFingerprint string, responderFingerprint string) string {
	sum := sha256.Sum256([]byte("v2:" + initiatorNonce + ":" + responderNonce + ":" + initiatorFingerprint + ":" + responderFingerprint))
	value := int(sum[0])<<8 | int(sum[1])
	return fmt.Sprintf("%06d", value%1000000)
}
