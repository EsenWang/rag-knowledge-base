package sso

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/EsenWang/rag-knowledge-base/internal/logger"
	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/EsenWang/rag-knowledge-base/internal/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func encryptLogoutCredential(raw string) (string, error) {
	key := utils.GetAESKey()
	if key == nil || raw == "" {
		return "", errors.New("SSO logout requires a 32-byte SYSTEM_AES_KEY and an ID token")
	}
	return utils.EncryptAESGCM(raw, key)
}

// Logout returns false only for a native session, whose original handler remains responsible.
func (h *Handler) Logout(c *gin.Context) bool {
	ctx := c.Request.Context()
	raw := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	var token types.AuthToken
	if err := h.svc.db.WithContext(ctx).Where("token = ? AND is_revoked = ?", raw, false).First(&token).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "session_unavailable"})
		return true
	}
	if token.SSOSessionID == nil || *token.SSOSessionID == "" {
		return false
	}
	// Authentication uses an explicit Bearer header, never ambient cookies. Require
	// a non-simple header and a matching Origin as additional CSRF protection.
	if c.GetHeader("X-Domus-Logout") != "1" || !h.svc.validLogoutOrigin(c.Request) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "logout_csrf_failed"})
		return true
	}
	var session sessionRow
	var encryptedCredential string
	err := h.svc.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", *token.SSOSessionID, token.UserID).First(&session).Error; err != nil {
			return err
		}
		// Read the encrypted ID Token before revoking and clearing the session.
		// It is needed for the server-to-server portal logout call and is never
		// returned to the browser or written to logs.
		encryptedCredential = session.IDTokenEncrypted
		if err := tx.Model(&sessionRow{}).Where("id = ?", session.ID).Updates(map[string]interface{}{"revoked": true, "ticket_hash": nil, "id_token_encrypted": ""}).Error; err != nil {
			return err
		}
		return tx.Model(&types.AuthToken{}).Where("sso_session_id = ?", session.ID).Update("is_revoked", true).Error
	})
	if err != nil {
		logger.Warnf(ctx, "[SSO] logout failed stage=local_revoke")
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "local_logout_failed"})
		return true
	}
	// The transaction is committed before making any network request. Notifications
	// may arrive concurrently and must not wait for an upstream response holding locks.
	code := "credential_missing"
	if strings.HasPrefix(encryptedCredential, utils.EncPrefix) {
		if hint, err := utils.DecryptStoredSecret(encryptedCredential); err == nil && hint != "" {
			code = h.svc.portalLogout(ctx, hint)
		} else {
			code = "credential_unavailable"
		}
	}
	confirmed := code == "ok" || code == "already_inactive" || code == "partial"
	logger.Infof(ctx, "[SSO] logout stage=completed session_id=%s code=%s confirmed=%t", session.ID, code, confirmed)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"success": true, "unified_logout": true, "unified_logout_confirmed": confirmed, "code": code})
	return true
}

func (s *Service) validLogoutOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	// Non-browser clients have no Origin and must still supply Bearer + custom header.
	if origin == "" {
		return true
	}
	expected, err := url.Parse(s.frontendURL(r))
	if err != nil {
		return false
	}
	return origin == expected.Scheme+"://"+expected.Host
}

func (s *Service) portalLogout(ctx context.Context, hint string) string {
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(os.Getenv("DOMUS_PORTAL_BASE_URL")), "/"))
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || (base.Path != "" && base.Path != "/") {
		return "portal_config_invalid"
	}
	if s.cfg == nil || s.cfg.OIDCAuth == nil || s.clientID() == "" || s.cfg.OIDCAuth.ClientSecret == "" {
		return "client_config_invalid"
	}
	body, _ := json.Marshal(map[string]string{"id_token_hint": hint})
	client := *s.httpClient
	client.Timeout = 8 * time.Second
	client.Jar = nil
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String()+"/api/sso/logout", bytes.NewReader(body))
		if err != nil {
			return "request_failed"
		}
		req.SetBasicAuth(s.clientID(), s.cfg.OIDCAuth.ClientSecret)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return "logout_unavailable"
			}
			continue
		}
		var result struct {
			Code string `json:"code"`
		}
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result)
		resp.Body.Close()
		if resp.StatusCode == http.StatusServiceUnavailable {
			continue
		}
		if decodeErr != nil {
			return "invalid_response"
		}
		switch resp.StatusCode {
		case http.StatusOK:
			switch result.Code {
			case "ok", "already_inactive", "partial":
				return result.Code
			}
		case http.StatusBadRequest:
			switch result.Code {
			case "invalid_request", "invalid_token":
				return result.Code
			}
		case http.StatusUnauthorized:
			return "invalid_client"
		}
		return "unexpected_response"
	}
	return "logout_unavailable"
}
