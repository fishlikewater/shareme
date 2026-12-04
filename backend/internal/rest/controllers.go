package rest

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"shareme/backend/internal/app"
	"shareme/backend/internal/session"

	"github.com/gin-gonic/gin"
)

var (
	errUnauthorized   = errors.New("unauthorized")
	errInvalidRequest = errors.New("invalid request")
)

// writeError maps an operation error to a fixed response body and records the
// underlying detail for the error log middleware.
func writeError(c *gin.Context, err error) {
	_ = c.Error(err)
	status, code := mapErrorStatus(err)
	c.AbortWithStatusJSON(status, gin.H{"error": code})
}

func mapErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, errUnauthorized):
		return http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, errInvalidRequest):
		return http.StatusBadRequest, "invalid_request"
	case errors.Is(err, session.ErrPairingNotFound),
		errors.Is(err, session.ErrPairingExpired),
		errors.Is(err, session.ErrPairingRejected),
		errors.Is(err, session.ErrPairingSuperseded):
		return http.StatusNotFound, "not_found"
	case isPeerUnavailable(err):
		return http.StatusBadGateway, "peer_unavailable"
	default:
		return http.StatusInternalServerError, "internal_error"
	}
}

func isPeerUnavailable(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr)
}

// +at:http:Controller:name=health
// +at:http:Request:path=/v1/
type healthController struct{}

// +at:http:Get=/health
func (*healthController) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// +at:http:Controller:name=bootstrap
// +at:http:Request:path=/v1/
type bootstrapController struct {
	// +at:ioc:Inject
	runtimeService *app.RuntimeService
}

// +at:http:Get=/bootstrap
func (b *bootstrapController) bootstrap(c *gin.Context) {
	snapshot, err := b.runtimeService.Bootstrap()
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// +at:http:Controller:name=identity
// +at:http:Request:path=/v1/
type identityController struct {
	// +at:ioc:Inject
	runtimeService *app.RuntimeService
}

// +at:http:Get=/identity
func (i *identityController) identity(c *gin.Context) {
	identity, err := i.runtimeService.LocalIdentity(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, identity)
}

// +at:http:Controller:name=pairings
// +at:http:Request:path=/v1/
type pairingController struct {
	// +at:ioc:Inject
	runtimeService *app.RuntimeService
}

type startPairingRequest struct {
	PeerDeviceID string `json:"peerDeviceId"`
}

// +at:http:Post=/pairings
func (p *pairingController) start(c *gin.Context) {
	var request startPairingRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.PeerDeviceID) == "" {
		writeError(c, errInvalidRequest)
		return
	}
	snapshot, err := p.runtimeService.StartPairing(c.Request.Context(), request.PeerDeviceID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// +at:http:Post=/pairings/:pairingID/confirm
func (p *pairingController) confirm(c *gin.Context) {
	snapshot, err := p.runtimeService.ConfirmPairing(c.Request.Context(), c.Param("pairingID"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// +at:http:Controller:name=peers
// +at:http:Request:path=/v1/
type peerController struct {
	// +at:ioc:Inject
	runtimeService *app.RuntimeService
}

type addPeerRequest struct {
	Address string `json:"address"`
}

// +at:http:Post=/peers
func (p *peerController) add(c *gin.Context) {
	var request addPeerRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Address) == "" {
		writeError(c, errInvalidRequest)
		return
	}
	snapshot, err := p.runtimeService.AddPeerByAddress(c.Request.Context(), request.Address)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// +at:http:Controller:name=messages
// +at:http:Request:path=/v1/
type messageController struct {
	// +at:ioc:Inject
	runtimeService *app.RuntimeService
}

type sendTextRequest struct {
	Body string `json:"body"`
}

// +at:http:Post=/peers/:peerDeviceID/messages
func (m *messageController) sendText(c *gin.Context) {
	var request sendTextRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Body) == "" {
		writeError(c, errInvalidRequest)
		return
	}
	conversation, err := m.runtimeService.EnsureConversationForPeer(c.Request.Context(), c.Param("peerDeviceID"))
	if err != nil {
		writeError(c, err)
		return
	}
	snapshot, err := m.runtimeService.SendTextMessage(c.Request.Context(), conversation.ConversationID, request.Body)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// +at:http:Get=/conversations/:conversationID/messages
func (m *messageController) history(c *gin.Context) {
	page, err := m.runtimeService.ListMessageHistory(c.Request.Context(), c.Param("conversationID"), c.Query("before"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

// +at:http:Delete=/messages/:messageID
func (m *messageController) remove(c *gin.Context) {
	if err := m.runtimeService.RemoveMessage(c.Request.Context(), c.Param("messageID")); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
