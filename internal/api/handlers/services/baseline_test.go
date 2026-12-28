package services_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/thepeacockproject/Octopussy/internal/api/apitest"
	"github.com/thepeacockproject/Octopussy/internal/content"
)

func TestLoginGrantsDefaultUnlockables(t *testing.T) {
	c, _ := apitest.NewTestController(t)
	token := steamLogin(t, c.Handler(), "123")

	rr := postJSON(t, c.Handler(), token, "/services/KntInventoryService/GetUnlockables", `{"profileId":""}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("GetUnlockables status = %d, want 200 (body %s)", rr.Code, rr.Body.String())
	}
	var unlockables []content.UnlockableWithState
	if err := json.Unmarshal(rr.Body.Bytes(), &unlockables); err != nil {
		t.Fatalf("decode unlockables: %v", err)
	}

	states := map[string]content.UnlockedState{}
	for _, u := range unlockables {
		states[u.UnlockableState.Id] = u.UnlockableState.State
	}
	if states["default-watch"] != content.UnlockState_Unlocked {
		t.Errorf("default-watch state = %d, want unlocked (%d)", states["default-watch"], content.UnlockState_Unlocked)
	}
	if states["lotus-outfit"] != content.UnlockState_Locked {
		t.Errorf("lotus-outfit state = %d, want locked (%d)", states["lotus-outfit"], content.UnlockState_Locked)
	}

	rr = postJSON(t, c.Handler(), token, "/services/KntInventoryService/GetInventory", `{"profileId":""}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("GetInventory status = %d, want 200 (body %s)", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"default-watch"`) {
		t.Errorf("GetInventory body %s does not contain the default watch", rr.Body.String())
	}
}

func TestLoginDoesNotDuplicateBaseline(t *testing.T) {
	c, _ := apitest.NewTestController(t)
	steamLogin(t, c.Handler(), "123")
	token := steamLogin(t, c.Handler(), "123")

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/services/KntInventoryService/GetInventory", strings.NewReader(`{"profileId":""}`))
	req.Header.Set("Authorization", "Bearer "+token)
	c.Handler().ServeHTTP(rr, req)

	var resp struct {
		UnlockableItems []struct{ Id string }
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode inventory: %v", err)
	}
	count := 0
	for _, item := range resp.UnlockableItems {
		if item.Id == "default-watch" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("default-watch appears %d times in inventory after two logins, want 1", count)
	}
}
