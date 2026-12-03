package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/apimgr/shortner/src/config"
)

func TestSecurityPolicyAPIHandlerUsesDefaultAndConfiguredPolicy(t *testing.T) {
	fd := testSecurityFrontendDeps(t)
	for _, tc := range []struct {
		name   string
		policy string
		want   string
	}{
		{name: "default", want: defaultDisclosurePolicy},
		{name: "configured", policy: "Operator policy", want: "Operator policy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fd.cfg.Web.Security.Policy = tc.policy
			rec := httptest.NewRecorder()
			fd.securityPolicyAPIHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/server/security/policy", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var response struct {
				OK   bool `json:"ok"`
				Data struct {
					Policy string `json:"policy"`
				} `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if !response.OK || response.Data.Policy != tc.want {
				t.Fatalf("response = %#v, want policy %q", response, tc.want)
			}
		})
	}
}

func TestDPOAPIHandlerAlwaysReturnsFallbackShape(t *testing.T) {
	fd := testSecurityFrontendDeps(t)
	fd.cfg.Server.Contact.DPO.Name = "Privacy Officer"
	fd.cfg.Server.Contact.General.Email = "privacy@example.test"
	req := httptest.NewRequest(http.MethodGet, "/api/v1/server/dpo", nil)
	req.Host = "example.test"
	rec := httptest.NewRecorder()
	fd.dpoAPIHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response struct {
		OK   bool `json:"ok"`
		Data struct {
			Name       string  `json:"name"`
			Email      string  `json:"email"`
			PrivacyURL *string `json:"privacy_url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.OK || response.Data.Name != "Privacy Officer" || response.Data.Email != "privacy@example.test" || response.Data.PrivacyURL == nil || *response.Data.PrivacyURL == "" {
		t.Fatalf("unexpected response: %#v", response)
	}
}

func TestDPOAPIHandlerReturnsNullPrivacyURLWithoutOrigin(t *testing.T) {
	fd := testSecurityFrontendDeps(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/server/dpo", nil)
	req.Host = ""
	rec := httptest.NewRecorder()
	fd.dpoAPIHandler(rec, req)
	var response struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if string(response.Data["privacy_url"]) != "null" {
		t.Fatalf("privacy_url = %s, want null", response.Data["privacy_url"])
	}
}

func TestPrivacyAPIHandlerIncludesDynamicDisclosureContract(t *testing.T) {
	fd := testSecurityFrontendDeps(t)
	fd.cfg.Server.Privacy.Data.StoredOnServer = true
	fd.cfg.Server.Privacy.Data.Sold = true
	fd.cfg.Server.Privacy.Data.Sharing = []config.PrivacyDataShare{{Condition: "analytics", When: "With consent", Data: "Aggregate usage"}}
	fd.cfg.Server.Privacy.Retention.ExportAvailable = true
	fd.cfg.Server.Privacy.Retention.DeletionAvailable = true
	fd.cfg.Server.Privacy.Cookies.Analytics.Description = "Analytics details"
	fd.cfg.Server.Privacy.Cookies.Analytics.DescriptionSuffixSold = "May be shared."
	fd.cfg.Server.Privacy.Retention.Period = config.PrivacyPeriod{LocalizedPageBody: config.LocalizedPageBody{Plain: "Operator retention period"}}
	fd.cfg.Server.Tracking.Type = "matomo"
	req := httptest.NewRequest(http.MethodGet, "/api/v1/server/privacy", nil)
	req.AddCookie(&http.Cookie{Name: "ccpa_opt_out", Value: "true"})
	rec := httptest.NewRecorder()
	fd.privacyAPIHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response struct {
		OK   bool           `json:"ok"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.OK {
		t.Fatalf("response = %s, want ok", rec.Body.String())
	}
	for _, key := range []string{"summary", "cookies", "data", "tracking", "retention", "third_party", "ccpa", "content"} {
		if _, ok := response.Data[key]; !ok {
			t.Errorf("privacy response missing %q", key)
		}
	}
	ccpa := response.Data["ccpa"].(map[string]any)
	if ccpa["applicable"] != true || ccpa["user_opted_out"] != true {
		t.Errorf("ccpa = %#v, want applicable and opted out", ccpa)
	}
	content := response.Data["content"].(map[string]any)
	if !strings.Contains(content["data_usage"].(string), "Third-party sharing") {
		t.Errorf("data_usage = %#v, want built-in sold-policy text", content["data_usage"])
	}
	if !strings.Contains(content["data_collection"].(string), "Approximate location") || !strings.Contains(content["data_security"].(string), "currently served without TLS") {
		t.Errorf("content = %#v, want built-in disclosure and request-aware TLS details", content)
	}
	cookies := response.Data["cookies"].(map[string]any)
	analytics := cookies["analytics"].(map[string]any)
	if analytics["description"] != "Analytics details May be shared." {
		t.Errorf("analytics description = %#v, want sold-status suffix", analytics["description"])
	}
	retention := response.Data["retention"].(map[string]any)
	if retention["period"] != "Operator retention period" {
		t.Errorf("retention period = %#v, want resolved operator text", retention["period"])
	}
	tracking := response.Data["tracking"].(map[string]any)
	if tracking["enabled"] != true || tracking["type"] != "matomo" || tracking["type_name"] != "Matomo" {
		t.Errorf("tracking = %#v, want configured Matomo provider", tracking)
	}
}

func TestDPOAPIHandlerEmptyValuesRemainPresent(t *testing.T) {
	fd := testSecurityFrontendDeps(t)
	rec := httptest.NewRecorder()
	fd.dpoAPIHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/server/dpo", nil))
	var response struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"name", "email", "privacy_url"} {
		if _, ok := response.Data[key]; !ok {
			t.Errorf("response missing required key %q", key)
		}
	}
	if response.Data["email"] != "" {
		t.Errorf("email = %v, want empty string", response.Data["email"])
	}
}
