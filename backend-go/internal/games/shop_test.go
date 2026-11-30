package games

import "testing"

func TestShopCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, it := range Shop {
		if seen[it.Code] {
			t.Errorf("%s is listed twice", it.Code)
		}
		seen[it.Code] = true
		if it.Price <= 0 {
			t.Errorf("%s has no price", it.Code)
		}
		if it.Kind == "theme" && it.Theme == "" {
			t.Errorf("%s is a theme but names none", it.Code)
		}
	}
	it, ok := ShopItemByCode("theme_halloween")
	if !ok || it.Price != 1000 || it.Theme != "halloween" {
		t.Fatalf("halloween theme = %+v, %v", it, ok)
	}
	if _, ok := ShopItemByCode("nope"); ok {
		t.Fatal("unknown code found")
	}
}
