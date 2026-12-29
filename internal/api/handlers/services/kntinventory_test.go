package services_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/thepeacockproject/Octopussy/internal/api/apitest"
)

func inventoryContent(t *testing.T) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		"menu/mission_lists.json":  {Data: []byte(`[]`)},
		"menu/player_levels.json":  {Data: []byte(`{"XpThresholds":[3950,7900]}`)},
		"privacypolicy_pc_en.json": {Data: []byte(`{}`)},
		"challenges.json":          {Data: []byte(`[]`)},
		"missions/.keep":           {Data: []byte(``)},
		"unlockables.json": {Data: []byte(`[
			{"Title":"UI_UNLOCKABLE_GADGET_SLOT_DEFAULT_SLOT_BLAST_A_NAME","Type":"gadget_slot","IntelShop":false,"UnlockableState":{"Id":"slot-a"},"Unlocks":["gadget-blast"]},
			{"Title":"UI_UNLOCKABLE_GADGET_SLOT_NA_SLOT_BLAST_B_NAME","Type":"gadget_slot","IntelShop":false,"RequiredLevel":8,"RequiredCheckpoint":"cp","UnlockableState":{"Id":"slot-b"},"Unlocks":["gadget-blast"]},
			{"Title":"UI_UNLOCKABLE_OUTFIT_COCACOLA_FIRST_CLASS_NAME","Type":"outfit","UnlockableState":{"Id":"wrapper"},"Unlocks":["real-outfit"]}
		]`)},
	}
}

func loginAs(t *testing.T, h http.Handler, profileId string) string {
	t.Helper()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/oauth/token",
		strings.NewReader("grant_type=external_steam&gs=steam-prod_1&steam_userid=123&pId="+profileId)))
	if rr.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200 (body %s)", rr.Code, rr.Body.String())
	}
	var resp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	return resp.AccessToken
}

type inventoryResponse struct {
	UnlockableItems []struct {
		Id     string
		Amount int
	}
}

func getInventory(t *testing.T, h http.Handler, token string) inventoryResponse {
	t.Helper()
	rr := postJSON(t, h, token, "/services/KntInventoryService/GetInventory", `{"profileId":""}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("GetInventory status = %d, want 200 (body %s)", rr.Code, rr.Body.String())
	}
	var resp inventoryResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode inventory: %v", err)
	}
	return resp
}

func countItems(inv inventoryResponse, id string) int {
	n := 0
	for _, item := range inv.UnlockableItems {
		if item.Id == id {
			n++
		}
	}
	return n
}

func amountOf(inv inventoryResponse, id string) int {
	total := 0
	for _, item := range inv.UnlockableItems {
		if item.Id == id {
			total += item.Amount
		}
	}
	return total
}

func TestInventoryIncludesUnlocksAndGrantsEligibleSlots(t *testing.T) {
	c, _ := apitest.NewTestControllerWithContent(t, inventoryContent(t))
	token := loginAs(t, c.Handler(), "user-1")

	inv := getInventory(t, c.Handler(), token)
	if countItems(inv, "slot-a") != 1 {
		t.Errorf("slot-a count = %d, want 1", countItems(inv, "slot-a"))
	}
	if countItems(inv, "gadget-blast") != 1 || amountOf(inv, "gadget-blast") != 1 {
		t.Errorf("gadget-blast count/amount = %d/%d, want 1/1 (from slot A's Unlocks)", countItems(inv, "gadget-blast"), amountOf(inv, "gadget-blast"))
	}
	if countItems(inv, "slot-b") != 0 {
		t.Errorf("slot-b count = %d, want 0 before rank 8", countItems(inv, "slot-b"))
	}

	ctx := context.Background()
	user, err := c.Persistence.GetUser(ctx, "user-1")
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	user.Rank = 8
	if err := c.Persistence.UpdateUser(ctx, user); err != nil {
		t.Fatalf("update user: %v", err)
	}
	if err := c.Persistence.SetCustomProfileData(ctx, "user-1", "CustomProfileCheckpoints", `{"data":["cp"]}`); err != nil {
		t.Fatalf("set checkpoints: %v", err)
	}

	token = loginAs(t, c.Handler(), "user-1")
	inv = getInventory(t, c.Handler(), token)
	if countItems(inv, "slot-b") != 1 {
		t.Errorf("slot-b count = %d, want 1 at rank 8 with checkpoint", countItems(inv, "slot-b"))
	}
	if countItems(inv, "gadget-blast") != 1 || amountOf(inv, "gadget-blast") != 2 {
		t.Errorf("gadget-blast count/amount = %d/%d, want 1/2 (one entry with Amount = owned slots)", countItems(inv, "gadget-blast"), amountOf(inv, "gadget-blast"))
	}

	if _, err := c.Persistence.CreateUnlockable(ctx, "user-1", "wrapper"); err != nil {
		t.Fatalf("create wrapper: %v", err)
	}
	inv = getInventory(t, c.Handler(), token)
	if countItems(inv, "wrapper") != 1 || countItems(inv, "real-outfit") != 1 {
		t.Errorf("wrapper/real-outfit counts = %d/%d, want 1/1", countItems(inv, "wrapper"), countItems(inv, "real-outfit"))
	}
}
