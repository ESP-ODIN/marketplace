package middleware

import (
	"net/http"
	"net/http/httptest"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
)

func RequireAuth(authenticator *authkit.Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		authenticated := false

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authenticated = true
			c.Request = r
			c.Next()
		})

		authenticator.RequireAuth(next).ServeHTTP(c.Writer, c.Request)

		if !authenticated {
			c.Abort()
		}
	}
}

// OptionalAuth extrait l'identité JWT si un Bearer token valide est présent,
// sans rejeter la requête si l'en-tête est absent ou invalide.
func OptionalAuth(authenticator *authkit.Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		if authenticator == nil || c.GetHeader("Authorization") == "" {
			c.Next()
			return
		}

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c.Request = r
		})

		rec := httptest.NewRecorder()
		authenticator.RequireAuth(next).ServeHTTP(rec, c.Request)
		c.Next()
	}
}
