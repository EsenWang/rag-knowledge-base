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
		"email":"alice@example.com"
	}`)
	if err := json.Unmarshal(payload, &c); err != nil {
		t.Fatalf("decode claims: %v", err)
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

func TestOIDCClaimsIgnoreProviderSpecificExtensions(t *testing.T) {
	var c claims
	payload := []byte(`{
		"sub":"subject-2",
		"sid":"session-2",
		"identities":{"some-provider":{"userId":"account-2"}},
		"custom_data":{"someField":"ignored"}
	}`)
	if err := json.Unmarshal(payload, &c); err != nil {
		t.Fatalf("decode snake case claims: %v", err)
	}
	if c.Subject != "subject-2" || c.SID != "session-2" {
		t.Fatalf("standard claims were not decoded: sub=%q sid=%q", c.Subject, c.SID)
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
