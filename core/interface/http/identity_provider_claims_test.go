package http

import (
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/data"

	"github.com/asaidimu/hestia/core/abstract"
	authmodel "github.com/asaidimu/hestia/core/system/auth/model"
)

func TestClaimsToIdentityCarriesAPIKeyScope(t *testing.T) {
	ident := claimsToIdentity(&abstract.Claims{
		UserID:    "owner",
		TokenType: "api_key",
		APIKeyID:  "key-1",
		APIKeyRPM: 30,
		APIKeyRPH: 100,
	})
	props, _ := ident.Properties.(map[string]any)
	if props["api_key_id"] != "key-1" {
		t.Fatalf("api_key_id = %v, want key-1", props["api_key_id"])
	}
	if props["api_key_rpm"] != int64(30) || props["api_key_rph"] != int64(100) {
		t.Fatalf("quotas not carried: rpm=%v rph=%v", props["api_key_rpm"], props["api_key_rph"])
	}
}

// TestExtractClaimsReadsAPIKeyFields covers the exact wire shape the auth
// service emits for a validated key: the fields must survive document
// construction and be read back into claims.
func TestExtractClaimsReadsAPIKeyFields(t *testing.T) {
	doc, err := data.NewDocumentFromStruct(&authmodel.APIKeyClaimsView{
		UserID:      "owner",
		Email:       "owner@example.com",
		Permissions: []string{"user"},
		TokenType:   "api_key",
		APIKeyID:    "key-1",
		APIKeyRPM:   30,
		APIKeyRPH:   100,
	})
	if err != nil {
		t.Fatalf("NewDocumentFromStruct: %v", err)
	}
	defer doc.Release()

	claims := extractClaims(doc)
	if claims.APIKeyID != "key-1" {
		t.Fatalf("APIKeyID = %q, want key-1", claims.APIKeyID)
	}
	if claims.APIKeyRPM != 30 || claims.APIKeyRPH != 100 {
		t.Fatalf("quotas = rpm:%d rph:%d, want 30/100", claims.APIKeyRPM, claims.APIKeyRPH)
	}
	if claims.UserID != "owner" || claims.TokenType != "api_key" {
		t.Fatalf("base claims lost: %#v", claims)
	}
}
