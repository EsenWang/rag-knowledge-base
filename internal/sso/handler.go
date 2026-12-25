package sso

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/EsenWang/rag-knowledge-base/internal/logger"
	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Login(c *gin.Context) {
	// The portal may return here after one explicit re-authentication. The
	// flags are short-lived flow controls, not credentials supplied by the
	// browser, and are recorded in the new state row.
	reauth := c.Query("reauth") == "1"
	consent := c.Query("consent") == "1"
	u, b, e := h.svc.Start(c.Request.Context(), c.Request, reauth, consent)
	if e != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "sso_unavailable"})
		return
	}
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("domus_sso_browser", b, 300, "/", "", secure, true)
	c.Redirect(http.StatusFound, u)
}
func (h *Handler) Callback(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	callbackNo := ssoCallbackRequests.Add(1)
	state := strings.TrimSpace(c.Query("state"))
	code := strings.TrimSpace(c.Query("code"))
	providerErr := strings.TrimSpace(c.Query("error"))
	callbackIssuer := strings.TrimRight(strings.TrimSpace(c.Query("iss")), "/")
	logger.Infof(c.Request.Context(), "[SSO] callback received callback_no=%d state_hash=%s code_present=%t provider_error=%q", callbackNo, hashString(state), code != "", providerErr)
	if state == "" || ((code == "") == (providerErr == "")) {
		logger.Warnf(c.Request.Context(), "[SSO] callback rejected stage=callback_shape callback_no=%d", callbackNo)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_callback"})
		return
	}
	if callbackIssuer != "" && callbackIssuer != h.svc.issuer() {
		logger.Warnf(c.Request.Context(), "[SSO] callback rejected stage=issuer_mismatch callback_no=%d state_hash=%s", callbackNo, hashString(state))
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_issuer"})
		return
	}
	var f flowRow
	if e := h.svc.db.WithContext(c.Request.Context()).Where("state = ? AND expires_at > ?", state, time.Now()).First(&f).Error; e != nil {
		logger.Warnf(c.Request.Context(), "[SSO] callback rejected stage=flow_lookup callback_no=%d state_hash=%s error=%q", callbackNo, hashString(state), e)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_state"})
		return
	}
	cookie, _ := c.Request.Cookie("domus_sso_browser")
	if cookie == nil || subtle.ConstantTimeCompare([]byte(f.BrowserHash), []byte(hashString(cookie.Value))) != 1 {
		logger.Warnf(c.Request.Context(), "[SSO] callback rejected stage=browser_binding callback_no=%d state_hash=%s", callbackNo, hashString(state))
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_state"})
		return
	}
	claimed := h.svc.db.WithContext(c.Request.Context()).Model(&flowRow{}).
		Where("state = ? AND expires_at > ?", state, time.Now()).
		Update("expires_at", time.Now())
	if claimed.Error != nil || claimed.RowsAffected != 1 {
		logger.Warnf(c.Request.Context(), "[SSO] callback rejected stage=flow_claim callback_no=%d state_hash=%s rows=%d error=%v", callbackNo, hashString(state), claimed.RowsAffected, claimed.Error)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_state"})
		return
	}
	if providerErr != "" {
		logger.Warnf(c.Request.Context(), "[SSO] provider callback error callback_no=%d state_hash=%s provider_error=%q", callbackNo, hashString(state), providerErr)
		h.consumeFlow(c, state)
		if providerErr == "login_required" && !f.Reauth {
			h.portalRetry(c, true)
			return
		}
		if providerErr == "consent_required" && !f.Consent {
			u, _, e := h.svc.Start(c.Request.Context(), c.Request, true, true)
			if e == nil {
				c.Redirect(http.StatusFound, u)
				return
			}
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": providerErr})
		return
	}
	d, e := h.svc.discovery(c.Request.Context())
	if e != nil {
		logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=discovery callback_no=%d state_hash=%s error=%q", callbackNo, hashString(state), e)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "sso_discovery_failed", "stage": "discovery"})
		return
	}
	cl, e := h.svc.exchange(c.Request.Context(), d, code, f.Verifier, h.svc.redirectURI(c.Request))
	if e != nil {
		h.consumeFlow(c, state)
		var stageErr *ssoStageError
		if errors.As(e, &stageErr) {
			logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=%s callback_no=%d state_hash=%s error=%q", stageErr.Stage, callbackNo, hashString(state), stageErr.Err)
			response := gin.H{"error": "sso_" + stageErr.Stage, "stage": stageErr.Stage}
			if stageErr.ProviderCode != "" {
				response["provider_error"] = stageErr.ProviderCode
			}
			c.JSON(http.StatusBadRequest, response)
			return
		}
		logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=token_exchange callback_no=%d state_hash=%s error=%q", callbackNo, hashString(state), e)
		c.JSON(http.StatusBadRequest, gin.H{"error": "sso_token_exchange_failed", "stage": "token_exchange"})
		return
	}
	if cl.Nonce != f.Nonce {
		h.consumeFlow(c, state)
		logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=nonce_validation callback_no=%d state_hash=%s", callbackNo, hashString(state))
		c.JSON(http.StatusBadRequest, gin.H{"error": "sso_nonce_invalid", "stage": "nonce_validation"})
		return
	}
	logger.Infof(c.Request.Context(), "[SSO] callback stage=identity_claims_accepted callback_no=%d state_hash=%s", callbackNo, hashString(state))
	encrypted, e := encryptLogoutCredential(cl.rawIDToken)
	if e != nil {
		logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=logout_credential_encrypt")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "sso_logout_credential_failed"})
		return
	}
	result, e := h.provision(c, cl)
	h.consumeFlow(c, state)
	if e != nil {
		logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=provision callback_no=%d state_hash=%s error=%q", callbackNo, hashString(state), e)
		c.JSON(http.StatusForbidden, gin.H{"error": "sso_provision_failed", "stage": "provision"})
		return
	}
	logger.Infof(c.Request.Context(), "[SSO] callback stage=provision_succeeded callback_no=%d state_hash=%s new_user=%t", callbackNo, hashString(state), result.NewUser)
	ticket, e := randomString(32)
	if e != nil {
		logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=ticket_generation callback_no=%d state_hash=%s error=%q", callbackNo, hashString(state), e)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "sso_ticket_failed"})
		return
	}
	sessionID := uuid.New().String()
	until := time.Now().Add(ticketTTL)
	sr := sessionRow{IDTokenEncrypted: encrypted, ID: sessionID, Issuer: h.svc.issuer(), ClientID: h.svc.clientID(), SID: cl.SID, Subject: cl.Subject, UserID: result.User.ID, TicketHash: hashString(ticket), TicketUntil: until}
	if e = h.svc.db.WithContext(c.Request.Context()).Create(&sr).Error; e != nil {
		logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=session_create callback_no=%d state_hash=%s error=%q", callbackNo, hashString(state), e)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "sso_session_failed"})
		return
	}
	if e = h.attachTokens(c, result.Token, result.RefreshToken, sessionID); e != nil {
		logger.Warnf(c.Request.Context(), "[SSO] callback failed stage=session_token_attach callback_no=%d state_hash=%s error=%q", callbackNo, hashString(state), e)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "sso_session_failed"})
		return
	}
	logger.Infof(c.Request.Context(), "[SSO] callback succeeded callback_no=%d state_hash=%s session_id=%s", callbackNo, hashString(state), sessionID)
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, h.svc.frontendURL(c.Request)+"/login?sso_ticket="+url.QueryEscape(ticket))
}
func (h *Handler) Exchange(c *gin.Context) {
	ticket := strings.TrimSpace(c.Query("ticket"))
	if ticket == "" {
		var body struct{ Ticket string }
		_ = c.ShouldBindJSON(&body)
		ticket = strings.TrimSpace(body.Ticket)
	}
	if ticket == "" {
		logger.Warnf(c.Request.Context(), "[SSO] ticket exchange rejected stage=ticket_missing")
		c.JSON(http.StatusBadRequest, gin.H{"error": "ticket_required"})
		return
	}
	var sr sessionRow
	if e := h.svc.db.WithContext(c.Request.Context()).Where("ticket_hash = ? AND ticket_until > ? AND revoked = ?", hashString(ticket), time.Now(), false).First(&sr).Error; e != nil {
		logger.Warnf(c.Request.Context(), "[SSO] ticket exchange rejected stage=ticket_lookup error=%q", e)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_ticket"})
		return
	}
	if claimed := h.svc.db.WithContext(c.Request.Context()).Model(&sessionRow{}).Where("id = ? AND ticket_hash = ? AND ticket_until > ? AND revoked = ?", sr.ID, hashString(ticket), time.Now(), false).Updates(map[string]interface{}{"ticket_hash": nil, "ticket_until": time.Now()}); claimed.Error != nil || claimed.RowsAffected != 1 {
		logger.Warnf(c.Request.Context(), "[SSO] ticket exchange failed stage=ticket_claim error=%v", claimed.Error)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "sso_ticket_failed"})
		return
	}
	var u types.User
	if e := h.svc.db.WithContext(c.Request.Context()).Where("id = ?", sr.UserID).First(&u).Error; e != nil || !u.IsActive {
		logger.Warnf(c.Request.Context(), "[SSO] ticket exchange failed stage=account_lookup user_id=%s error=%q active=%t", sr.UserID, e, u.IsActive)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "account_unavailable"})
		return
	}
	var tr []types.AuthToken
	if e := h.svc.db.WithContext(c.Request.Context()).Where("sso_session_id = ? AND is_revoked = ?", sr.ID, false).Find(&tr).Error; e != nil || len(tr) < 2 {
		logger.Warnf(c.Request.Context(), "[SSO] ticket exchange failed stage=token_lookup session_id=%s error=%q token_count=%d", sr.ID, e, len(tr))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "session_unavailable"})
		return
	}
	logger.Infof(c.Request.Context(), "[SSO] ticket exchange succeeded session_id=%s user_id=%s", sr.ID, u.ID)
	var access, refresh string
	for _, t := range tr {
		if t.TokenType == "access_token" {
			access = t.Token
		}
		if t.TokenType == "refresh_token" {
			refresh = t.Token
		}
	}
	tenant, _ := h.svc.tenants.GetTenantByID(c.Request.Context(), u.TenantID)
	members := h.svc.users.BuildLoginMemberships(c.Request.Context(), &u, tenant)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, types.LoginResponse{Success: true, Message: "登录成功", User: &u, ActiveTenant: tenant, Memberships: members, Token: access, RefreshToken: refresh})
}
func (h *Handler) BackchannelLogout(c *gin.Context) {
	if err := c.Request.ParseForm(); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	if len(c.Request.PostForm) != 1 || len(c.Request.PostForm["logout_token"]) != 1 {
		c.Status(http.StatusBadRequest)
		return
	}
	raw := c.PostForm("logout_token")
	if strings.TrimSpace(raw) == "" || c.Request.FormValue("logout_token") == "" {
		c.Status(http.StatusBadRequest)
		return
	}
	var unverified jwt.MapClaims
	d, e := h.svc.discovery(c.Request.Context())
	if e != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	parsed, e := jwt.ParseWithClaims(raw, &unverified, func(t *jwt.Token) (interface{}, error) {
		if t.Method.Alg() != "ES384" {
			return nil, errors.New("unsupported algorithm")
		}
		kid, _ := t.Header["kid"].(string)
		return h.svc.jwk(c.Request.Context(), d.JWKSURI, kid)
	}, jwt.WithValidMethods([]string{"ES384"}), jwt.WithIssuer(h.svc.issuer()), jwt.WithAudience(h.svc.clientID()), jwt.WithLeeway(30*time.Second))
	if e != nil || parsed == nil || !parsed.Valid {
		c.Status(http.StatusBadRequest)
		return
	}
	jti, _ := unverified["jti"].(string)
	sid, _ := unverified["sid"].(string)
	iat, iatOK := unverified["iat"].(float64)
	if strings.TrimSpace(jti) == "" || strings.TrimSpace(sid) == "" || !iatOK || time.Since(time.Unix(int64(iat), 0)) > 5*time.Minute || time.Until(time.Unix(int64(iat), 0)) > 30*time.Second || unverified["nonce"] != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	events, ok := unverified["events"].(map[string]interface{})
	eventValue, eventOK := events["http://schemas.openid.net/event/backchannel-logout"]
	if !ok || !eventOK {
		c.Status(http.StatusBadRequest)
		return
	}
	if eventMap, mapOK := eventValue.(map[string]interface{}); !mapOK || len(eventMap) != 0 {
		c.Status(http.StatusBadRequest)
		return
	}
	tx := h.svc.db.WithContext(c.Request.Context()).Begin()
	var sessions []sessionRow
	if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("issuer = ? AND client_id = ? AND sid = ?", h.svc.issuer(), h.svc.clientID(), sid).Find(&sessions).Error; e != nil {
		tx.Rollback()
		c.Status(http.StatusInternalServerError)
		return
	}
	if sub, ok := unverified["sub"].(string); ok && strings.TrimSpace(sub) != "" {
		for _, session := range sessions {
			if session.Subject != sub {
				tx.Rollback()
				c.Status(http.StatusBadRequest)
				return
			}
		}
	}
	if e = tx.Create(&logoutRow{Issuer: h.svc.issuer(), ClientID: h.svc.clientID(), JTI: jti, SID: sid, ProcessedAt: time.Now()}).Error; e != nil {
		tx.Rollback()
		if strings.Contains(strings.ToLower(e.Error()), "unique") {
			c.Header("Cache-Control", "no-store")
			c.Status(http.StatusOK)
			return
		}
		c.Status(http.StatusInternalServerError)
		return
	}
	for _, row := range sessions {
		if e = tx.Model(&sessionRow{}).Where("id = ?", row.ID).Updates(map[string]interface{}{"revoked": true, "ticket_hash": nil, "id_token_encrypted": ""}).Error; e != nil {
			tx.Rollback()
			c.Status(http.StatusInternalServerError)
			return
		}
		if e = tx.Model(&types.AuthToken{}).Where("sso_session_id = ?", row.ID).Update("is_revoked", true).Error; e != nil {
			tx.Rollback()
			c.Status(http.StatusInternalServerError)
			return
		}
	}
	if e = tx.Commit().Error; e != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
}
func (h *Handler) portalRetry(c *gin.Context, reauth bool) {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("DOMUS_PORTAL_BASE_URL")), "/")
	if base == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "portal_not_configured"})
		return
	}
	u := base + "/login?return_to=" + url.QueryEscape(appKey)
	if reauth {
		u += "&reauth=1"
	}
	c.Redirect(http.StatusFound, u)
}
func (h *Handler) consumeFlow(c *gin.Context, state string) {
	h.svc.db.WithContext(c.Request.Context()).Delete(&flowRow{}, "state = ?", state)
}
func (h *Handler) provision(c *gin.Context, cl *claims) (*Result, error) {
	ctx := c.Request.Context()
	var b bindingRow
	e := h.svc.db.WithContext(ctx).Where("issuer = ? AND subject = ?", h.svc.issuer(), cl.Subject).First(&b).Error
	if e == nil {
		u, e := h.svc.users.GetUserByID(ctx, b.LocalUserID)
		if e != nil || u == nil || !u.IsActive {
			return nil, errors.New("bound account unavailable")
		}
		if strings.HasPrefix(u.Username, "sso-") && strings.TrimSpace(cl.effectiveUsername()) != "" {
			desired := localUsername(cl.effectiveUsername(), cl.Subject)
			if desired != u.Username {
				if existing, lookupErr := h.svc.users.GetUserByUsername(ctx, desired); lookupErr == nil && existing != nil && existing.ID != u.ID {
					return nil, errors.New("identity collision")
				}
				u.Username = desired
				if e = h.svc.users.UpdateUser(ctx, u); e != nil {
					return nil, e
				}
			}
		}
		a, r, e := h.svc.users.GenerateTokens(ctx, u)
		if e != nil {
			return nil, e
		}
		return &Result{User: u, Token: a, RefreshToken: r}, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	email := "sso-" + sanitize(cl.Subject) + "@sso.invalid"
	if u, _ := h.svc.users.GetUserByEmail(ctx, email); u != nil {
		return nil, errors.New("identity collision")
	}
	username := localUsername(cl.effectiveUsername(), cl.Subject)
	if u, _ := h.svc.users.GetUserByUsername(ctx, username); u != nil {
		if username != "sso-"+sanitize(cl.Subject) {
			username = username + "-" + sanitize(cl.Subject)
		}
	}
	if u, _ := h.svc.users.GetUserByUsername(ctx, username); u != nil {
		return nil, errors.New("identity collision")
	}
	u, e := h.svc.users.Register(ctx, &types.RegisterRequest{Username: username, Email: email, Password: randomPassword(), TenantProvisioning: types.TenantProvisioningCreatePersonal})
	if e != nil {
		return nil, e
	}
	if u.TenantID == 0 {
		return nil, errors.New("tenant provisioning failed")
	}
	if e = h.svc.db.WithContext(ctx).Model(&types.TenantMember{}).
		Where("user_id = ? AND tenant_id = ?", u.ID, u.TenantID).
		Update("role", types.TenantRoleContributor).Error; e != nil {
		return nil, e
	}
	oidc := true
	u.Preferences.OidcOnlyLogin = &oidc
	if e = h.svc.users.UpdateUser(ctx, u); e != nil {
		return nil, e
	}
	if e = h.svc.db.WithContext(ctx).Create(&bindingRow{Issuer: h.svc.issuer(), Subject: cl.Subject, LocalUserID: u.ID}).Error; e != nil {
		return nil, e
	}
	a, r, e := h.svc.users.GenerateTokens(ctx, u)
	if e != nil {
		return nil, e
	}
	return &Result{User: u, Token: a, RefreshToken: r, NewUser: true}, nil
}
func sanitize(v string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(v) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	x := strings.Trim(b.String(), "-")
	if len(x) > 40 {
		x = x[:40]
	}
	if x == "" {
		x = "user"
	}
	return x
}

func localUsername(username, userID string) string {
	if strings.TrimSpace(username) != "" {
		return sanitize(username)
	}
	return "sso-" + sanitize(userID)
}
func randomPassword() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	p := base64.RawURLEncoding.EncodeToString(b)
	if len(p) < 12 {
		p += "A1"
	}
	return p
}
func (h *Handler) attachTokens(c *gin.Context, a, r, session string) error {
	return h.svc.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var row sessionRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", session).First(&row).Error; err != nil {
			return err
		}
		if row.Revoked {
			return errors.New("SSO session revoked during login")
		}
		return tx.Model(&types.AuthToken{}).Where("token IN ?", []string{a, r}).Update("sso_session_id", session).Error
	})
}
