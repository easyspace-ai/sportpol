package risk

import "testing"

func TestTrailingStopTriggered(t *testing.T) {
	if TrailingStopTriggered(0, 0.5, 0.1) {
		t.Fatal("highWater 0 should not trigger")
	}
	if !TrailingStopTriggered(0.8, 0.71, 0.1) {
		t.Fatal("expected trigger when bid is below highWater*(1-trail)")
	}
	if TrailingStopTriggered(0.8, 0.75, 0.1) {
		t.Fatal("bid above trail line should not trigger")
	}
}

func TestGlobalTakeProfitTriggered(t *testing.T) {
	if GlobalTakeProfitTriggered(100, 100, 0.3) {
		t.Fatal("no profit should not trigger")
	}
	if !GlobalTakeProfitTriggered(100, 135, 0.3) {
		t.Fatal("35% profit on cost should trigger at 30% threshold")
	}
	if GlobalTakeProfitTriggered(100, 128, 0.3) {
		t.Fatal("28% profit should not trigger at 30% threshold")
	}
}
