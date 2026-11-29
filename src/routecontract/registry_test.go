package routecontract

import (
	"net/http"
	"testing"
)

func TestRouteRequiresSchemaForEveryPathPlaceholder(t *testing.T) {
	base := Route{Method: http.MethodGet, Path: "/links/{slug}", OperationID: "getLink", Summary: "Get a link"}
	if err := New().Add(base); err == nil {
		t.Fatal("route with an undocumented placeholder was accepted")
	}
	base.PathParams = map[string]any{"slug": map[string]any{"type": "string"}}
	if err := New().Add(base); err != nil {
		t.Fatalf("route with required path schema was rejected: %v", err)
	}
	base.PathParams = map[string]any{"id": map[string]any{"type": "string"}}
	if err := New().Add(base); err == nil {
		t.Fatal("route with a schema for a non-placeholder was accepted")
	}
}
