package services_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/thepeacockproject/Octopussy/internal/api/apitest"
	"github.com/thepeacockproject/Octopussy/internal/content"
)

func TestGetMenuContentRequiresToken(t *testing.T) {
	c, _ := apitest.NewTestController(t)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/services/KntAggregateService/GetMenuContent", nil)
	c.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rr.Code)
	}
}

func TestGetMenuContent(t *testing.T) {
	c, token := apitest.NewTestController(t)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/services/KntAggregateService/GetMenuContent", nil)
	req.Header.Set("Authorization", "Bearer "+token(uuid.Nil.String()))
	c.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}

	var resp content.MenuContent
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.MissionLists) != 1 || resp.MissionLists[0].Name != "KNT_Missions" {
		t.Errorf("unexpected mission lists: %+v", resp.MissionLists)
	}
	if len(resp.Missions) != 1 {
		t.Errorf("got %d missions, want 1", len(resp.Missions))
	}
}

func TestGetMenuContentV2NestsMission(t *testing.T) {
	c, token := apitest.NewTestController(t)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/services/KntAggregateService/GetMenuContentV2", nil)
	req.Header.Set("Authorization", "Bearer "+token(uuid.Nil.String()))
	c.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}

	var resp struct {
		Missions []map[string]json.RawMessage
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Missions) != 1 {
		t.Fatalf("got %d missions, want 1", len(resp.Missions))
	}

	entry := resp.Missions[0]
	var mission content.Mission
	if err := json.Unmarshal(entry["Mission"], &mission); err != nil {
		t.Fatalf("decode nested mission: %v", err)
	}
	if mission.UI.Title != "Test Mission" {
		t.Errorf("title = %q, want Test Mission", mission.UI.Title)
	}
	if _, ok := entry["id"]; ok {
		t.Error("mission fields must be nested under Mission, found id at top level")
	}
	for _, key := range []string{"EnginePackageNames", "IoiAccountEntitlements", "PlatformEntitlements"} {
		if string(entry[key]) != "[]" {
			t.Errorf("%s = %s, want []", key, entry[key])
		}
	}
}
