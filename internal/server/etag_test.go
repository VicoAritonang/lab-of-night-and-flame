package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCacheableGETRevalidates(t *testing.T) {
	first := httptest.NewRecorder()
	writeCacheable(first, httptest.NewRequest("GET", "/api/x", nil), M{"a": 1})
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag == "" || first.Body.Len() == 0 || first.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatal(first.Code, first.Header())
	}
	req := httptest.NewRequest("GET", "/api/x", nil)
	req.Header.Set("If-None-Match", tag)
	again := httptest.NewRecorder()
	writeCacheable(again, req, M{"a": 1})
	if again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Fatal("unchanged representation must answer 304 without a body", again.Code)
	}
	changed := httptest.NewRecorder()
	writeCacheable(changed, req, M{"a": 2})
	if changed.Code != 200 || changed.Header().Get("ETag") == tag {
		t.Fatal("changed representation must answer 200 with a new tag")
	}
}
