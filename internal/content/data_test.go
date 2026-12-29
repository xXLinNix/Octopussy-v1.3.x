package content

import (
	"os"
	"testing"
)

func TestRealDataUnlockables(t *testing.T) {
	s, err := Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatalf("Load real data: %v", err)
	}

	unlockables := s.Unlockables()
	ids := make(map[string]bool, len(unlockables))
	for _, u := range unlockables {
		id := u.UnlockableState.Id
		if id == "" {
			t.Errorf("unlockable %q has an empty id", u.Title)
		}
		if ids[id] {
			t.Errorf("duplicate unlockable id %s", id)
		}
		ids[id] = true
	}

	for _, id := range []string{
		"0801d362-036a-48c5-ad07-cf63be609c3f", // G2 Glasses
		"33bad293-09f9-4e72-be1e-44ae40f10850", // Radius Increase
		"bb1aa723-ba4a-4a0f-b658-126509632cc4", // Burst Missile
		"762a1357-c76d-4730-b570-f12ddfcaa001", // Electric Missile
		"91ab1552-9ca0-4580-a758-a6972a84a19b", // K&S Burst Pistol
		"3d236b74-900c-46b1-bf5a-e9e65e0ff96d", // Zukovsky-95 AR
		"05a55a2a-1745-443c-ba41-21902a030015", // Gilded SMG
		"8f75c791-cc47-4f88-8242-7917fb53943f", // Hoarfrost
		"bfd2bbf5-cc13-449a-b8d6-d94764a90945", // The Wraith
		"c7d77370-3e30-4bca-a0b4-dd3a6340a55c", // Forest Operative
		"c7836f4d-b26c-4685-9bf8-9449a4ad587b", // Crimson Soirée
		"18fdc1a7-6dac-41b7-a076-376606931e72", // Fit for a King
		"fcf2c21c-4765-426f-9269-5042601ec8f4", // Crewman's Outfit
	} {
		if !ids[id] {
			t.Errorf("missing 1.4 unlockable %s", id)
		}
	}

	for _, id := range []string{
		"33bad293-09f9-4e72-be1e-44ae40f10850",
		"bb1aa723-ba4a-4a0f-b658-126509632cc4",
		"762a1357-c76d-4730-b570-f12ddfcaa001",
	} {
		u, ok := s.Unlockable(id)
		if !ok {
			t.Fatalf("missing unlockable %s", id)
		}
		if u.Type != "gadget_upgrade" || u.Category != "gadget_missile" {
			t.Errorf("%s type/category = %s/%s, want gadget_upgrade/gadget_missile", id, u.Type, u.Category)
		}
	}

	for _, id := range []string{
		"68e40298-7ef1-5eec-8a8c-27b3e86c0366", // Missile slot A
		"566f0d62-0a52-5f01-99d1-68e435db6aae", // Missile slot B
		"f354ce2e-8e1b-544c-8159-a8fac3505bb0", // Missile slot C
	} {
		u, ok := s.Unlockable(id)
		if !ok {
			t.Fatalf("missing missile slot %s", id)
		}
		if u.Type != "gadget_slot" || u.Category != "gadget_missile" {
			t.Errorf("%s type/category = %s/%s, want gadget_slot/gadget_missile", id, u.Type, u.Category)
		}
	}
}
