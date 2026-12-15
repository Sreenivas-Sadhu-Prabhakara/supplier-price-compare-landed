package pricelist

import "fmt"

// OrderShape is what an order has to look like to bring in a given quantity,
// once a free-goods scheme is counted: what you pay for, what comes free, what
// turns up, and whether the scheme fired at all.
//
// Every quantity here is in the unit the price is quoted in — cases, bags,
// cartons — because that is the unit a scheme is written in. The conversion to
// the unit the shop counts in happens after, and only where a supplier actually
// stated a pack size.
type OrderShape struct {
	Paid     Qty `json:"paid"`
	Free     Qty `json:"free"`
	Received Qty `json:"received"`

	// Applied is false when there is no scheme, and false when there is one
	// that this order is too small to earn. The two are different and the
	// reason says which.
	Applied bool   `json:"applied"`
	Reason  string `json:"reason"`

	// Bundles is how many times the scheme fired, and Remainder is the paid
	// quantity that earned nothing because it did not fill another bundle.
	Bundles   int64 `json:"bundles"`
	Remainder Qty   `json:"remainder"`
}

// freeOn is the free quantity earned by paying for `paid` under this scheme.
//
// The minimum, where there is one, is tested against the quantity ordered and
// PAID for. An order below it earns nothing at all: not a pro-rata share, not
// the scheme on the part above the minimum. Nothing. A scheme that reads "buy
// 10 get 1 free, minimum 12 cases" gives a 10-case order no free goods, and
// treating it otherwise overstates the discount on exactly the small orders a
// one-shop grocer places.
func (s Scheme) freeOn(paid Qty) (free Qty, bundles int64, remainder Qty, applied bool, reason string) {
	if !s.Offered() {
		return 0, 0, 0, false, "no free-goods scheme on this price"
	}
	if paid < s.MinQty {
		return 0, 0, 0, false, fmt.Sprintf(
			"scheme NOT applied: it needs %s on the order and this one is %s",
			s.MinQty.Decimal(), paid.Decimal())
	}
	bundles = paid.Milli() / s.Buy.Milli()
	if bundles == 0 {
		return 0, 0, 0, false, fmt.Sprintf(
			"scheme NOT applied: it takes %s to earn %s free and this order is %s",
			s.Buy.Decimal(), s.Free.Decimal(), paid.Decimal())
	}
	free = Qty(bundles * s.Free.Milli())
	remainder = Qty(paid.Milli() - bundles*s.Buy.Milli())
	reason = fmt.Sprintf("%s free on %s paid (%s)",
		free.Decimal(), paid.Decimal(), count(int(bundles), "bundle", "bundles"))
	if remainder > 0 {
		reason += fmt.Sprintf("; the last %s earns nothing — it does not fill another bundle of %s",
			remainder.Decimal(), s.Buy.Decimal())
	}
	return free, bundles, remainder, true, reason
}

// OrderFor works out the smallest order that brings in at least `need`, with
// the scheme counted.
//
// With "buy 10 get 1 free" you pay for ten and twenty-three brings in
// twenty-five, so an order for twenty-five is an order for twenty-three. Paying
// for the full twenty-five would hand the supplier two cases for nothing, which
// is the quiet cost of not doing this arithmetic.
//
// The quantity received is a step function of the quantity paid for, and it
// never falls as the order grows, so the smallest paid quantity that covers the
// need is found by bisection between nothing and the need itself. Paying for
// the whole need always covers it, so there is always an answer.
func OrderFor(need Qty, s Scheme) OrderShape {
	if need <= 0 {
		return OrderShape{Reason: "nothing needed"}
	}
	received := func(paid Qty) Qty {
		free, _, _, _, _ := s.freeOn(paid)
		return paid + free
	}
	lo, hi := Qty(0), need
	for lo < hi {
		mid := lo + (hi-lo)/2
		if received(mid) >= need {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	paid := lo
	free, bundles, remainder, applied, reason := s.freeOn(paid)
	return OrderShape{
		Paid:      paid,
		Free:      free,
		Received:  paid + free,
		Applied:   applied,
		Reason:    reason,
		Bundles:   bundles,
		Remainder: remainder,
	}
}

// OverSupply is what turns up beyond the need, which a scheme can force: ask
// for eleven under "buy 10 get 1 free" and you pay for ten and receive eleven,
// but ask for twelve and you pay for eleven and receive twelve. Where the
// bundles do not divide into the need, the extra is real stock the shop has
// paid for and will sell, so it is reported rather than treated as waste.
func (o OrderShape) OverSupply(need Qty) Qty {
	if o.Received <= need {
		return 0
	}
	return o.Received - need
}

// Describe renders the order shape for the screen, with every quantity carrying
// its unit.
func (o OrderShape) Describe(unit string) string {
	if o.Free == 0 {
		return fmt.Sprintf("order %s %s", o.Paid.Decimal(), plural(unit, o.Paid))
	}
	return fmt.Sprintf("order %s %s, receive %s (%s free)",
		o.Paid.Decimal(), plural(unit, o.Paid), o.Received.Decimal(), o.Free.Decimal())
}
