package rogue

import (
	"slices"
	"strings"
	"testing"
)

// priceShop is a room that is a shop, the player in it, with the kinds ids
// not identified, all others known.
func priceShop(t *testing.T, ids ...string) (*Game, Room) {
	t.Helper()
	g, r := roomGame(t, 6, 4)
	g.Shop = &Shop{Room: g.Level.RoomAt(g.Player), Area: r}
	g.Shop.Keepers = []*Monster{place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})}
	g.Shop.Keepers[0].Keeper = true
	if !g.shopOpen() {
		t.Fatal("the shop is closed")
	}
	for _, id := range ids {
		if g.fakeNames[id] == "" {
			t.Fatalf("%s has no fake name", id)
		}
		delete(g.identified, id)
	}
	return g, r
}

// samePrice are two kinds of grass of one price.
func samePrice(t *testing.T) (a, b string) {
	t.Helper()
	d := cave()
	for i, x := range d.Items {
		for _, y := range d.Items[i+1:] {
			if x.Category == CategoryGrass && y.Category == x.Category && x.Price == y.Price && x.Price > 0 {
				return x.ID, y.ID
			}
		}
	}
	t.Fatal("no two grasses of a price")
	return "", ""
}

// TestTellByPrice: an item carried in a shop, or for sale there, is
// identified when its price leaves one kind; not while two are left, but
// once the other is known, out of the shop too.
func TestTellByPrice(t *testing.T) {
	a, b := samePrice(t)

	// One candidate: carried, then for sale on the floor.
	g, _ := priceShop(t, a)
	carry(g, a, 0)
	if g.endTurn(false); !g.identified[a] || !strings.Contains(g.Message, "値段からの候補が1つに決まった。") {
		t.Errorf("carried: %q", g.Message)
	}
	g, r := priceShop(t, a)
	g.Items = []*Item{{Def: g.Dungeon.Item(a), Pos: Point{r.X + 2, r.Y + 1}, ForSale: true}}
	if g.endTurn(false); !g.identified[a] {
		t.Errorf("for sale: %q", g.Message)
	}

	// Out of a shop, no price is seen.
	g, _ = priceShop(t, a)
	g.Shop = nil
	carry(g, a, 0)
	if g.endTurn(false); g.identified[a] {
		t.Error("identified out of a shop")
	}

	// Two candidates; then the other is identified, out of the shop.
	g, _ = priceShop(t, a, b)
	it := carry(g, a, 0)
	if g.endTurn(false); g.identified[a] || g.identified[b] {
		t.Fatalf("two candidates: %q", g.Message)
	}
	g.Shop = nil
	g.identify(&Item{Def: g.Dungeon.Item(b)})
	if g.endTurn(false); !g.identified[a] || !slices.Contains(g.Inventory, it) {
		t.Errorf("one left: %q", g.Message)
	}
}

// TestForgetPrice: a kind forgotten is not told again by the price seen
// before, but is in a shop.
func TestForgetPrice(t *testing.T) {
	a, _ := samePrice(t)
	g, _ := priceShop(t, a)
	carry(g, a, 0)
	g.endTurn(false)
	shop := g.Shop
	g.Shop = nil
	g.forgetKind(g.Dungeon.Item(a))
	if g.endTurn(false); g.identified[a] {
		t.Error("told at once")
	}
	g.Shop = shop
	if g.endTurn(false); !g.identified[a] {
		t.Error("not told in the shop")
	}
}
