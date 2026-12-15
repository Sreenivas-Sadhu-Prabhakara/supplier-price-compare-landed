package pricelist

import (
	"strings"
	"testing"
)

func qty(t *testing.T, raw string) Qty {
	t.Helper()
	parsed, err := ParseQty(raw)
	if err != nil {
		t.Fatalf("ParseQty(%q): %v", raw, err)
	}
	return parsed
}

func money(t *testing.T, raw string) Minor {
	t.Helper()
	parsed, err := ParseMinor(raw)
	if err != nil {
		t.Fatalf("ParseMinor(%q): %v", raw, err)
	}
	return parsed
}

// Buy ten get one free: an order for ten brings in eleven, and an order for
// eleven is still an order for ten. Paying for all eleven is the mistake this
// arithmetic exists to stop.
func TestOrderForFoldsFreeGoods(t *testing.T) {
	scheme := Scheme{Buy: qty(t, "10"), Free: qty(t, "1")}

	for _, want := range []struct {
		need           string
		paid, received string
	}{
		{"10", "10", "11"},
		{"11", "10", "11"},
		{"20", "19", "20"}, // 19 paid earns 1 free
		{"22", "20", "22"},
		{"1", "1", "1"},
	} {
		got := OrderFor(qty(t, want.need), scheme)
		if got.Paid != qty(t, want.paid) || got.Received != qty(t, want.received) {
			t.Errorf("need %s: paid %s receive %s, want paid %s receive %s",
				want.need, got.Paid.Decimal(), got.Received.Decimal(), want.paid, want.received)
		}
		if got.Received < qty(t, want.need) {
			t.Errorf("need %s: order brings in only %s", want.need, got.Received.Decimal())
		}
	}
}

// The free quantity rarely divides evenly into what the shop needs, and the
// part that does not fill another bundle earns nothing. A tool that pro-rates
// it overstates the discount on every order.
func TestOrderForRemainderEarnsNothing(t *testing.T) {
	scheme := Scheme{Buy: qty(t, "10"), Free: qty(t, "1")}
	got := OrderFor(qty(t, "25"), scheme)

	if got.Paid != qty(t, "23") {
		t.Fatalf("paid %s, want 23 (23 paid + 2 free = 25)", got.Paid.Decimal())
	}
	if got.Free != qty(t, "2") || got.Received != qty(t, "25") {
		t.Fatalf("free %s received %s, want 2 and 25", got.Free.Decimal(), got.Received.Decimal())
	}
	if got.Bundles != 2 {
		t.Errorf("bundles %d, want 2", got.Bundles)
	}
	if got.Remainder != qty(t, "3") {
		t.Errorf("remainder %s, want 3 — the last three earn nothing", got.Remainder.Decimal())
	}
	if !strings.Contains(got.Reason, "earns nothing") {
		t.Errorf("reason does not say the remainder earns nothing: %q", got.Reason)
	}
	if got.OverSupply(qty(t, "25")) != 0 {
		t.Errorf("over-supply %s, want none", got.OverSupply(qty(t, "25")).Decimal())
	}
}

// Over-supply is real: ask for twelve under buy-ten-get-one and eleven paid
// brings in twelve exactly, but ask for thirteen and twelve paid brings in
// thirteen. Where the bundles force extra stock in, it is reported.
func TestOrderForReportsOverSupply(t *testing.T) {
	scheme := Scheme{Buy: qty(t, "10"), Free: qty(t, "2")}
	got := OrderFor(qty(t, "11"), scheme)
	// 10 paid earns 2 free = 12 received for a need of 11.
	if got.Paid != qty(t, "10") || got.Received != qty(t, "12") {
		t.Fatalf("paid %s received %s, want 10 and 12", got.Paid.Decimal(), got.Received.Decimal())
	}
	if got.OverSupply(qty(t, "11")) != qty(t, "1") {
		t.Errorf("over-supply %s, want 1", got.OverSupply(qty(t, "11")).Decimal())
	}
}

// A scheme with a minimum does NOT apply below it. Not pro-rata, not on the
// part above the minimum: not at all. Applying it anyway overstates the
// discount on exactly the small orders a one-shop grocer places.
func TestSchemeMinimumBlocksTheScheme(t *testing.T) {
	scheme := Scheme{Buy: qty(t, "10"), Free: qty(t, "1"), MinQty: qty(t, "12")}

	below := OrderFor(qty(t, "10"), scheme)
	if below.Free != 0 {
		t.Errorf("free %s on an order of 10 under a 12 minimum, want none", below.Free.Decimal())
	}
	if below.Applied {
		t.Error("scheme reported as applied below its own minimum")
	}
	if below.Paid != qty(t, "10") || below.Received != qty(t, "10") {
		t.Errorf("paid %s received %s, want 10 and 10", below.Paid.Decimal(), below.Received.Decimal())
	}
	if !strings.Contains(below.Reason, "NOT applied") {
		t.Errorf("reason does not say the scheme was not applied: %q", below.Reason)
	}

	// At the minimum exactly, it fires.
	at := OrderFor(qty(t, "13"), scheme)
	if !at.Applied {
		t.Fatalf("scheme did not fire at an order of %s against a minimum of 12", at.Paid.Decimal())
	}
	if at.Paid != qty(t, "12") || at.Free != qty(t, "1") || at.Received != qty(t, "13") {
		t.Errorf("paid %s free %s received %s, want 12, 1 and 13",
			at.Paid.Decimal(), at.Free.Decimal(), at.Received.Decimal())
	}
}

// The minimum is tested on the paid quantity, so a need that could only be met
// by crossing the minimum does cross it, and one that cannot does not.
func TestSchemeMinimumBoundary(t *testing.T) {
	scheme := Scheme{Buy: qty(t, "5"), Free: qty(t, "1"), MinQty: qty(t, "5")}
	if got := OrderFor(qty(t, "4"), scheme); got.Applied || got.Paid != qty(t, "4") {
		t.Errorf("need 4: applied=%v paid=%s, want not applied and 4 paid", got.Applied, got.Paid.Decimal())
	}
	if got := OrderFor(qty(t, "5"), scheme); !got.Applied || got.Paid != qty(t, "5") || got.Received != qty(t, "6") {
		t.Errorf("need 5: applied=%v paid=%s received=%s, want applied, 5 paid, 6 received",
			got.Applied, got.Paid.Decimal(), got.Received.Decimal())
	}
}

// Half a scheme is no scheme. A buy quantity with no free quantity is cleared
// rather than carried as a trap that quietly divides by nothing later.
func TestHalfASchemeIsCleared(t *testing.T) {
	scheme := Scheme{Buy: qty(t, "10")}
	if err := scheme.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if scheme.Offered() {
		t.Error("a scheme with no free quantity reports itself as offered")
	}
	broken := Scheme{Free: qty(t, "1")}
	if err := broken.Validate(); err == nil {
		t.Error("a free quantity with no buy quantity was accepted")
	}
}
