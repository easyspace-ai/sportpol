package paper

import "testing"

func TestEventSlugFromPolymarketURL(t *testing.T) {
	slug, err := EventSlugFromPolymarketURL("https://polymarket.com/event/btc-updown-15m-1776703500")
	if err != nil || slug != "btc-updown-15m-1776703500" {
		t.Fatalf("got %q err=%v", slug, err)
	}
	slug, err = EventSlugFromPolymarketURL("https://www.polymarket.com/event/foo?x=1")
	if err != nil || slug != "foo" {
		t.Fatalf("www variant: got %q err=%v", slug, err)
	}
	if _, err := EventSlugFromPolymarketURL("https://example.com/event/foo"); err == nil {
		t.Fatal("expected error for wrong host")
	}
	slug, err = EventSlugFromPolymarketURL("https://polymarket.com/sports/atp/atp-rocha-choinsk-2026-04-20")
	if err != nil || slug != "atp-rocha-choinsk-2026-04-20" {
		t.Fatalf("sports url: got %q err=%v", slug, err)
	}
}
