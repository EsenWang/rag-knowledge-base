package sso

import (
	"encoding/json"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestOIDCResponseUsesStandardJSONFieldNames(t *testing.T) {
	var token tokenResponse
	if err := json.Unmarshal([]byte(`{"id_token":"signed-id-token"}`), &token); err != nil {
		t.Fatalf("decode token response: %v", err)
	}
	if token.IDToken != "signed-id-token" {
		t.Fatalf("IDToken = %q, want signed-id-token", token.IDToken)
	}

	var c claims
	payload := []byte(`{
		"sub":"subject-1",
		"sid":"session-1",
		"nonce":"nonce-1",
		"username":"alice-3861",
		"identities":{"qunl-api":{"userId":"account-1"}},
		"custom_data":{"qunlOrigin":"qunl-api","qunlUserId":"account-1"}
	}`)
	if err := json.Unmarshal(payload, &c); err != nil {
		t.Fatalf("decode claims: %v", err)
	}
	if got := c.Identities["qunl-api"].effectiveUserID(); got != "account-1" {
		t.Fatalf("identity user ID = %q, want account-1", got)
	}
	if got := c.CustomData.effectiveQunlOrigin(); got != "qunl-api" {
		t.Fatalf("custom data origin = %q, want qunl-api", got)
	}
	if got := c.CustomData.effectiveQunlUserID(); got != "account-1" {
		t.Fatalf("custom data user ID = %q, want account-1", got)
	}
	if c.Username != "alice-3861" {
		t.Fatalf("username = %q, want alice-3861", c.Username)
	}
}

func TestLocalUsernameUsesVerifiedUsernameWithFallback(t *testing.T) {
	if got := localUsername("Alice Wang", "3861"); got != "alice-wang" {
		t.Fatalf("local username = %q, want alice-wang", got)
	}
	if got := localUsername("", "3861"); got != "sso-3861" {
		t.Fatalf("fallback local username = %q, want sso-3861", got)
	}
}

func TestOIDCClaimsAcceptSnakeCaseCustomData(t *testing.T) {
	var c claims
	payload := []byte(`{
		"identities":{"qunl-api":{"user_id":"account-2"}},
		"custom_data":{"qunl_origin":"qunl-api","qunl_user_id":"account-2"}
	}`)
	if err := json.Unmarshal(payload, &c); err != nil {
		t.Fatalf("decode snake case claims: %v", err)
	}
	if got := c.Identities["qunl-api"].effectiveUserID(); got != "account-2" {
		t.Fatalf("identity user ID = %q, want account-2", got)
	}
	if got := c.CustomData.effectiveQunlOrigin(); got != "qunl-api" {
		t.Fatalf("custom data origin = %q, want qunl-api", got)
	}
	if got := c.CustomData.effectiveQunlUserID(); got != "account-2" {
		t.Fatalf("custom data user ID = %q, want account-2", got)
	}
}

func TestSessionRowUsesSidDatabaseColumn(t *testing.T) {
	naming := schema.NamingStrategy{}
	parsed, err := schema.Parse(&sessionRow{}, &sync.Map{}, naming)
	if err != nil {
		t.Fatalf("parse session row schema: %v", err)
	}
	field := parsed.LookUpField("SID")
	if field == nil {
		t.Fatal("SID field was not found")
	}
	if field.DBName != "sid" {
		t.Fatalf("SID database column = %q, want sid", field.DBName)
	}
}
