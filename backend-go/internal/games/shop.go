package games

// The arcade shop: things bought once with gold and kept for good.
//
// The catalogue lives here rather than in the database because an item is code
// as much as it is a row: a theme needs its colours and decorations shipped in
// the frontend before it can be sold. What a member owns is in game_purchases.

// ShopItem is one thing on sale.
type ShopItem struct {
	Code  string `json:"code"`
	Kind  string `json:"kind"` // "theme"
	Name  string `json:"name"`
	Blurb string `json:"blurb"`
	Price int    `json:"price"` // gold
	// Theme is the site theme the item unlocks, for Kind "theme".
	Theme string `json:"theme,omitempty"`
}

// Shop is everything for sale, in the order the shop shows it.
//
// Never remove an item once anyone has bought it: what a member owns is looked
// up here, so a deleted theme would vanish from everyone who paid for it. To stop
// selling something, add an off-sale flag and keep the entry.
var Shop = []ShopItem{
	{
		Code: "theme_halloween", Kind: "theme", Theme: "halloween", Price: 1000,
		Name:  "Tema de Halloween",
		Blurb: "Tot site-ul în portocaliu cu pânze de păianjen și fantome. A ta pentru totdeauna.",
	},
	{
		Code: "theme_christmas", Kind: "theme", Theme: "christmas", Price: 1000,
		Name:  "Tema de Crăciun",
		Blurb: "Tot site-ul într-o noapte de iarnă înghețată: albastru de gheață, țurțuri, luminițe și ninsoare. A ta pentru totdeauna.",
	},
}

// ShopItemByCode finds an item, or false when nothing by that code is on sale.
func ShopItemByCode(code string) (ShopItem, bool) {
	for _, it := range Shop {
		if it.Code == code {
			return it, true
		}
	}
	return ShopItem{}, false
}
