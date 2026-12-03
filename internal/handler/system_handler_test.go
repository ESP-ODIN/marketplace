package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/dto"
	"marketplace/internal/handler"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func TestSystemHandler_DoctorStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)

	call := func(p handler.Pinger) (*httptest.ResponseRecorder, dto.DoctorStatusResponse) {
		r := gin.New()
		r.GET("/api/v1/system/doctor-status", handler.NewSystemHandler(p).DoctorStatus)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/doctor-status", nil))

		var res dto.DoctorStatusResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		return w, res
	}

	t.Run("200 - base joignable", func(t *testing.T) {
		w, res := call(fakePinger{})

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		assert.Equal(t, "ok", res.Status)
		assert.Equal(t, handler.APIVersion, res.APIVersion)
		assert.Equal(t, "up", res.Database.Status)
		assert.False(t, res.ServerTime.IsZero())
	})

	t.Run("503 - base injoignable", func(t *testing.T) {
		w, res := call(fakePinger{err: errors.New("timeout")})

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Equal(t, "degraded", res.Status)
		assert.Equal(t, "down", res.Database.Status)
		assert.Equal(t, handler.APIVersion, res.APIVersion)
	})
}
