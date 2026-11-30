package graphql

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/apimgr/shortner/src/common/i18n"
	"github.com/apimgr/shortner/src/routecontract"
	"github.com/graphql-go/graphql/language/parser"
	"github.com/graphql-go/graphql/language/source"
)

func TestEmbeddedSchemaMatchesExecutableSchema(t *testing.T) {
	generated, err := SchemaSDLDocument()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Parse(parser.ParseParams{Source: source.NewSource(&source.Source{Name: "schema.graphql", Body: generated})}); err != nil {
		t.Fatalf("generated GraphQL SDL is invalid: %v", err)
	}
	if !bytes.Equal(SDLDocument(), generated) {
		t.Fatal("embedded GraphQL SDL is stale; review generated API candidates before promotion")
	}
}

func TestDocumentQueriesUsesExecutableSchema(t *testing.T) {
	queries, err := DocumentQueries()
	if err != nil {
		t.Fatal(err)
	}
	foundHealth := false
	foundVersionArgument := false
	for _, query := range queries {
		if query.Name == "getAPIHealth" {
			foundHealth = true
		}
		if query.Name == "getHealth" {
			for _, arg := range query.Args {
				if arg == "api_version: String!" {
					foundVersionArgument = true
				}
			}
		}
	}
	if !foundHealth || !foundVersionArgument {
		t.Errorf("generated query inventory missing expected field or argument: %+v", queries)
	}
}

func TestLocalizedSchemaDescriptions(t *testing.T) {
	generated, err := IntrospectionDocument("es")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(generated, []byte("Consultas de solo lectura")) || !bytes.Contains(generated, []byte("Listar enlaces")) {
		t.Fatalf("localized GraphQL descriptions missing: %s", generated[:min(len(generated), 500)])
	}
}

type testResolver struct {
	readPath string
}

func (testResolver) Link(string) (*Link, error)           { return nil, nil }
func (testResolver) Links(int, int) ([]Link, error)       { return nil, nil }
func (testResolver) LinkStats(string) (*LinkStats, error) { return nil, nil }
func (r *testResolver) APIRead(path string) (any, error) {
	r.readPath = path
	return map[string]any{"ok": true, "data": map[string]any{"status": "healthy"}}, nil
}

func TestSchemaExposesOnlyPublicDocumentedReadRoutes(t *testing.T) {
	schema, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	fields := schema.QueryType().Fields()
	for _, name := range []string{"getAPIHealth", "getHealth", "listLinks", "getLink"} {
		if fields[name] == nil {
			t.Errorf("GraphQL query field %q is missing", name)
		}
	}
	for _, name := range []string{"createLink", "updateLink", "deleteLink", "importSyncedPreferences", "downloadCLIBinary", "executeGraphQLGet", "checkAuthorization", "listTokens", "getMetrics", "getAPIMetrics", "getRootMetrics", "getGrafanaMetrics"} {
		if fields[name] != nil {
			t.Errorf("GraphQL query field %q must not be exposed", name)
		}
	}
}

func TestGraphQLRouteVisibilityExcludesBinaryReads(t *testing.T) {
	route := routecontract.Route{Method: "get", Auth: routecontract.AuthNone, Binary: "application/octet-stream"}
	if isPublicGraphQLReadRoute(route) {
		t.Fatal("binary route must not be exposed in GraphQL")
	}
}

func TestHandlerRunsReadOnlyRESTRoute(t *testing.T) {
	resolver := &testResolver{}
	handler := Handler(func(*http.Request) Resolver { return resolver })
	req := httptest.NewRequest(http.MethodPost, "/api/graphql", strings.NewReader(`{"query":"{ getHealth(api_version: \"v1\") }"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if resolver.readPath != "/api/v1/server/healthz" {
		t.Errorf("read path = %q, want /api/v1/server/healthz", resolver.readPath)
	}
	var result struct {
		Data map[string]map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if got := result.Data["getHealth"]["ok"]; got != true {
		t.Errorf("GraphQL REST result = %v, want ok=true", result.Data["getHealth"])
	}
}

func TestHandlerLocalizesUnsupportedMethodResponse(t *testing.T) {
	handler := Handler(func(*http.Request) Resolver { return &testResolver{} })
	req := httptest.NewRequest(http.MethodPut, "/api/v1/server/graphql", nil)
	req.Header.Set("Accept-Language", "es")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
	if got, want := strings.TrimSpace(response.Body.String()), i18n.Translate("es", "errors.method_not_allowed"); got != want {
		t.Fatalf("body = %q, want localized message %q", got, want)
	}
}

func TestHandlerReadsGetQueryVariablesAndOperationName(t *testing.T) {
	resolver := &testResolver{}
	handler := Handler(func(*http.Request) Resolver { return resolver })
	query := `query Health($version: String!) { getHealth(api_version: $version) }`
	values := url.Values{
		"query":         {query},
		"variables":     {`{"version":"v1"}`},
		"operationName": {"Health"},
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/server/graphql?"+values.Encode(), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if resolver.readPath != "/api/v1/server/healthz" {
		t.Errorf("read path = %q, response %s; want versioned health route", resolver.readPath, rec.Body.String())
	}
}

func TestHandlerGetWithoutQueryReturnsUsage(t *testing.T) {
	handler := Handler(func(*http.Request) Resolver { return &testResolver{} })
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/server/graphql", nil))
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Type") != "application/graphql-response+json" {
		t.Fatalf("GET without query = %d %q, want 422 GraphQL response", rec.Code, rec.Header().Get("Content-Type"))
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["data"]; ok || !strings.Contains(string(body["errors"]), "Missing required query parameter: query") {
		t.Fatalf("GET without query response = %s, want errors only", rec.Body.String())
	}
}

func TestHandlerGetRejectsMalformedVariables(t *testing.T) {
	handler := Handler(func(*http.Request) Resolver { return &testResolver{} })
	values := url.Values{"query": {"{ getAPIHealth }"}, "variables": {"{"}}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/server/graphql?"+values.Encode(), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

func TestHandlerReadsFormVariablesWithoutJavaScript(t *testing.T) {
	resolver := &testResolver{}
	handler := Handler(func(*http.Request) Resolver { return resolver })
	form := "query=" + url.QueryEscape("query Health($version: String!) { getHealth(api_version: $version) }") +
		"&operationName=Health&variables=" + url.QueryEscape(`{"version":"v1"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/graphql", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if resolver.readPath != "/api/v1/server/healthz" {
		t.Errorf("read path = %q, want variable-resolved health path", resolver.readPath)
	}
}

func TestHandlerRejectsMalformedFormVariables(t *testing.T) {
	handler := Handler(func(*http.Request) Resolver { return &testResolver{} })
	form := "query=" + url.QueryEscape("{ getAPIHealth }") + "&variables=" + url.QueryEscape("{")
	req := httptest.NewRequest(http.MethodPost, "/api/graphql", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

func TestHandlerRejectsExcessiveQueryComplexity(t *testing.T) {
	fields := make([]string, maxQueryFields+1)
	for i := range fields {
		fields[i] = fmt.Sprintf("f%d: link(slug: \"abc\") { shortCode }", i)
	}
	query := "{" + strings.Join(fields, " ") + "}"
	if !exceedsQueryComplexity(query) {
		t.Fatal("exceedsQueryComplexity() = false, want true")
	}
	handler := Handler(func(*http.Request) Resolver { return &testResolver{} })
	req := httptest.NewRequest(http.MethodPost, "/api/graphql", strings.NewReader(`{"query":`+strconvQuote(query)+`}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "complexity limit") {
		t.Errorf("response %q does not explain complexity limit", rec.Body.String())
	}
}

func strconvQuote(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
