package base_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/thepeacockproject/Octopussy/internal/api/apitest"
)

func TestHealthAndPing(t *testing.T) {
	c, _ := apitest.NewTestController(t)

	for _, path := range []string{"/health", "/ping"} {
		rr := httptest.NewRecorder()
		c.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, rr.Code)
		}
	}
}
