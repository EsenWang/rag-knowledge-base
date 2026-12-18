package sso

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/EsenWang/rag-knowledge-base/internal/config"
	"github.com/EsenWang/rag-knowledge-base/internal/logger"
	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/EsenWang/rag-knowledge-base/internal/types/interfaces"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

const appKey = "ekb"
const defaultScope = "openid profile email identities custom_data"
const flowTTL = 5 * time.Minute
const ticketTTL = 60 * time.Second

type flowRow struct {
	State       string
	BrowserHash string
	Nonce       string
	Verifier    string
	ClientID    string
	Issuer      string
	Reauth      bool
	Consent     bool
	Interactive bool
	ExpiresAt   time.Time
}

func (flowRow) TableName() string { return "sso_flows" }

type bindingRow struct {
	Issuer      string
	Subject     string
	LocalUserID string
	QunlOrigin  string
	QunlUserID  string
}

func (bindingRow) TableName() string { return "sso_bindings" }

type sessionRow struct {
	ID               string
	Issuer           string
	ClientID         string
	SID              string `gorm:"column:sid"`
	Subject          string
	UserID           string
	IDTokenEncrypted string
	TicketHash       string
	TicketUntil      time.Time
	Revoked          bool
}

func (sessionRow) TableName() string { return "sso_sessions" }

type logoutRow struct {
	Issuer      string
	ClientID    string
	JTI         string
	SID         string
	ProcessedAt time.Time
}

func (logoutRow) TableName() string { return "sso_logouts" }

type discovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}
type jwks struct{ Keys []jwk }
type jwk struct {
	Kty string
	Kid string
	Alg string
	Use string
	Crv string
	X   string
	Y   string
}
type tokenResponse struct {
	IDToken string `json:"id_token"`
}

type identityClaim struct {
	UserID      string `json:"userId"`
	UserIDSnake string `json:"user_id"`
}

func (c identityClaim) effectiveUserID() string {
	if c.UserID != "" {
		return c.UserID
	}
	return c.UserIDSnake
}

type customDataClaims struct {
	QunlOrigin       string `json:"qunlOrigin"`
	QunlOriginSnake  string `json:"qunl_origin"`
	QunlUserID       string `json:"qunlUserId"`
	QunlUserIDSnake  string `json:"qunl_user_id"`
	PortalEmail      string `json:"portalEmail"`
	PortalEmailSnake string `json:"portal_email"`
}

func (c customDataClaims) effectiveQunlOrigin() string {
	if c.QunlOrigin != "" {
		return c.QunlOrigin
	}
	return c.QunlOriginSnake
}

func (c customDataClaims) effectiveQunlUserID() string {
	if c.QunlUserID != "" {
		return c.QunlUserID
	}
	return c.QunlUserIDSnake
}

type claims struct {
	rawIDToken string
	jwt.RegisteredClaims
	SID               string                   `json:"sid"`
	Nonce             string                   `json:"nonce"`
	Username          string                   `json:"username"`
	PreferredUsername string                   `json:"preferred_username"`
	Name              string                   `json:"name"`
	Identities        map[string]identityClaim `json:"identities"`
	CustomData        customDataClaims         `json:"custom_data"`
}

func (c claims) effectiveUsername() string {
	if strings.TrimSpace(c.Username) != "" {
		return c.Username
	}
	return c.PreferredUsername
}

type Result struct {
	User         *types.User
	Tenant       *types.Tenant
	Memberships  []types.Membership
	Token        string
	RefreshToken string
	NewUser      bool
}
type Service struct {
	db         *gorm.DB
	cfg        *config.Config
	users      interfaces.UserService
	tenants    interfaces.TenantService
	members    interfaces.TenantMemberService
	httpClient *http.Client
}

type ssoStageError struct {
	Stage        string
	ProviderCode string
	Err          error
}

func (e *ssoStageError) Error() string {
	if e.Err == nil {
		return e.Stage
	}
	return e.Stage + ": " + e.Err.Error()
}

func (e *ssoStageError) Unwrap() error { return e.Err }

func stageError(stage string, err error) error {
	return &ssoStageError{Stage: stage, Err: err}
}

var ssoCallbackRequests atomic.Uint64
var ssoExchangeRequests atomic.Uint64

func NewService(db *gorm.DB, cfg *config.Config, users interfaces.UserService, tenants interfaces.TenantService, members interfaces.TenantMemberService) *Service {
	return &Service{db: db, cfg: cfg, users: users, tenants: tenants, members: members, httpClient: &http.Client{Timeout: 20 * time.Second}}
}
func (s *Service) enabled() bool {
	return s.cfg != nil && s.cfg.OIDCAuth != nil && s.cfg.OIDCAuth.Enable
}
func (s *Service) issuer() string {
	if s.cfg == nil || s.cfg.OIDCAuth == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(s.cfg.OIDCAuth.IssuerURL), "/")
}
func (s *Service) clientID() string {
	if s.cfg == nil || s.cfg.OIDCAuth == nil {
		return ""
	}
	return strings.TrimSpace(s.cfg.OIDCAuth.ClientID)
}
func (s *Service) redirectURI(r *http.Request) string {
	if base := strings.TrimSpace(os.Getenv("DOMUS_FRONTEND_BASE_URL")); base != "" {
		return strings.TrimRight(base, "/") + "/api/v1/auth/sso/callback"
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/api/v1/auth/sso/callback"
}

func (s *Service) frontendURL(r *http.Request) string {
	if base := strings.TrimSpace(os.Getenv("DOMUS_FRONTEND_BASE_URL")); base != "" {
		return strings.TrimRight(base, "/")
	}
	return s.requestOrigin(r)
}

func (s *Service) requestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func hashString(v string) string {
	b := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func (s *Service) browserCookie(r *http.Request) string {
	if c, e := r.Cookie("domus_sso_browser"); e == nil {
		return c.Value
	}
	return ""
}

func (s *Service) discovery(ctx context.Context) (*discovery, error) {
	if !s.enabled() {
		return nil, errors.New("SSO is disabled")
	}
	issuer := s.issuer()
	if issuer == "" || s.clientID() == "" {
		return nil, errors.New("SSO issuer and client ID are required")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	if e != nil {
		return nil, e
	}
	resp, e := s.httpClient.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("SSO discovery failed: status=%d", resp.StatusCode)
	}
	var d discovery
	if e = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); e != nil {
		return nil, e
	}
	if d.Issuer != issuer || d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" || d.JWKSURI == "" {
		return nil, errors.New("SSO discovery issuer or endpoint mismatch")
	}
	return &d, nil
}
func (s *Service) Start(ctx context.Context, r *http.Request, reauth, consent bool) (string, string, error) {
	d, e := s.discovery(ctx)
	if e != nil {
		return "", "", e
	}
	state, e := randomString(32)
	if e != nil {
		return "", "", e
	}
	nonce, e := randomString(32)
	if e != nil {
		return "", "", e
	}
	verifier, e := randomString(48)
	if e != nil {
		return "", "", e
	}
	browser := s.browserCookie(r)
	if browser == "" {
		browser, e = randomString(24)
		if e != nil {
			return "", "", e
		}
	}
	row := flowRow{State: state, BrowserHash: hashString(browser), Nonce: nonce, Verifier: verifier, ClientID: s.clientID(), Issuer: s.issuer(), Reauth: reauth, Consent: consent, Interactive: !reauth, ExpiresAt: time.Now().Add(flowTTL)}
	if e = s.db.WithContext(ctx).Create(&row).Error; e != nil {
		return "", "", e
	}
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {s.clientID()}, "redirect_uri": {s.redirectURI(r)}, "response_type": {"code"}, "scope": {defaultScope}, "state": {state}, "nonce": {nonce}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	if !reauth && !consent {
		q.Set("prompt", "none")
	}
	return d.AuthorizationEndpoint + "?" + q.Encode(), browser, nil
}
func (s *Service) exchange(ctx context.Context, d *discovery, code, verifier, redirect string) (*claims, error) {
	requestNo := ssoExchangeRequests.Add(1)
	logger.Infof(ctx, "[SSO] token exchange start request_no=%d code_hash=%s redirect_uri=%q", requestNo, hashString(code), redirect)
	secret := strings.TrimSpace(s.cfg.OIDCAuth.ClientSecret)
	if secret == "" {
		return nil, stageError("token_exchange_config", errors.New("SSO client secret is not configured"))
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {verifier}}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
	if e != nil {
		return nil, stageError("token_request_build", e)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(s.clientID()+":"+secret)))
	resp, e := s.httpClient.Do(req)
	if e != nil {
		logger.Warnf(ctx, "[SSO] token exchange transport failed: type=%T error=%q", e, e)
		return nil, stageError("token_exchange_transport", e)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var providerErr struct {
			Code             string `json:"code"`
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if readErr == nil {
			_ = json.Unmarshal(body, &providerErr)
		}
		logger.Warnf(ctx, "[SSO] token exchange rejected: status=%d code=%q error=%q description=%q", resp.StatusCode, providerErr.Code, providerErr.Error, providerErr.ErrorDescription)
		return nil, &ssoStageError{Stage: "token_exchange_rejected", ProviderCode: providerErr.Code, Err: fmt.Errorf("status=%d error=%s", resp.StatusCode, providerErr.Error)}
	}
	var tr tokenResponse
	if e = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&tr); e != nil {
		return nil, stageError("token_response_decode", e)
	}
	if tr.IDToken == "" {
		return nil, stageError("token_response_missing_id_token", errors.New("SSO response missing ID token"))
	}
	logger.Infof(ctx, "[SSO] token exchange response received request_no=%d", requestNo)
	var unverified jwt.MapClaims
	parsed, e := jwt.ParseWithClaims(tr.IDToken, &unverified, func(t *jwt.Token) (interface{}, error) {
		if t.Method.Alg() != "ES384" {
			return nil, fmt.Errorf("unsupported ID token algorithm %s", t.Method.Alg())
		}
		kid, _ := t.Header["kid"].(string)
		return s.jwk(ctx, d.JWKSURI, kid)
	}, jwt.WithValidMethods([]string{"ES384"}), jwt.WithIssuer(s.issuer()), jwt.WithAudience(s.clientID()), jwt.WithExpirationRequired(), jwt.WithLeeway(30*time.Second))
	if e != nil || !parsed.Valid {
		return nil, stageError("id_token_verification", fmt.Errorf("SSO ID token verification failed: %w", e))
	}
	raw, e := json.Marshal(unverified)
	if e != nil {
		return nil, stageError("id_token_claims_encode", e)
	}
	var c claims
	if e = json.Unmarshal(raw, &c); e != nil {
		return nil, stageError("id_token_claims_decode", e)
	}
	if c.Subject == "" || c.SID == "" || c.Nonce == "" {
		return nil, stageError("id_token_claims_validation", errors.New("SSO ID token missing sub, sid or nonce"))
	}
	if c.IssuedAt == nil || time.Since(c.IssuedAt.Time) > 5*time.Minute || time.Until(c.IssuedAt.Time) > 30*time.Second {
		return nil, stageError("id_token_claims_validation", errors.New("SSO ID token iat is outside the acceptance window"))
	}
	if len(c.Audience) > 1 {
		if azp, _ := unverified["azp"].(string); azp != s.clientID() {
			return nil, stageError("id_token_claims_validation", errors.New("SSO ID token azp mismatch"))
		}
	}
	identity := c.Identities["qunl-api"].effectiveUserID()
	qunlUserID := c.CustomData.effectiveQunlUserID()
	if identity == "" || c.CustomData.effectiveQunlOrigin() != "qunl-api" {
		return nil, stageError("identity_claims_validation", errors.New("SSO ID token identity fields invalid"))
	}
	if qunlUserID != "" && qunlUserID != identity {
		return nil, stageError("identity_claims_validation", errors.New("SSO ID token account IDs do not match"))
	}
	logger.Infof(ctx, "[SSO] id token verified request_no=%d subject_hash=%s identity_hash=%s", requestNo, hashString(c.Subject), hashString(identity))
	c.rawIDToken = tr.IDToken
	return &c, nil
}
func (s *Service) jwk(ctx context.Context, endpoint, kid string) (*ecdsa.PublicKey, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil {
		return nil, e
	}
	resp, e := s.httpClient.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("SSO JWKS failed: status=%d", resp.StatusCode)
	}
	var ks jwks
	if e = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&ks); e != nil {
		return nil, e
	}
	for _, k := range ks.Keys {
		if k.Kty != "EC" || k.Crv != "P-384" || (kid != "" && k.Kid != kid) {
			continue
		}
		xb, e := base64.RawURLEncoding.DecodeString(k.X)
		if e != nil {
			return nil, e
		}
		yb, e := base64.RawURLEncoding.DecodeString(k.Y)
		if e != nil {
			return nil, e
		}
		return &ecdsa.PublicKey{Curve: elliptic.P384(), X: new(big.Int).SetBytes(xb), Y: new(big.Int).SetBytes(yb)}, nil
	}
	return nil, errors.New("SSO signing key not found")
}
