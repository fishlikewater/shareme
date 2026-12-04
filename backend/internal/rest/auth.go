package rest

import (
	"crypto/sha256"
	"crypto/subtle"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	bearerPrefix = "Bearer "
	healthPath   = "/v1/health"
)

// authMiddleware enforces bearer authentication on every route except the
// unauthenticated health probe. Tokens are compared as digests so the
// comparison stays length-independent.
func (s *Server) authMiddleware() gin.HandlerFunc {
	expected := sha256.Sum256([]byte(s.token))
	return func(c *gin.Context) {
		if c.Request.URL.Path == healthPath {
			c.Next()
			return
		}

		token, ok := bearerToken(c.GetHeader("Authorization"))
		if ok {
			digest := sha256.Sum256([]byte(token))
			ok = subtle.ConstantTimeCompare(digest[:], expected[:]) == 1
		}
		if !ok {
			writeError(c, errUnauthorized)
			return
		}
		c.Next()
	}
}

func bearerToken(header string) (string, bool) {
	if !strings.HasPrefix(header, bearerPrefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, bearerPrefix))
	if token == "" {
		return "", false
	}
	return token, true
}
