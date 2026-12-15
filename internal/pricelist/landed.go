package pricelist

import (
	"fmt"
	"math/big"
	"strings"
)

// What one supplier's price for one item came to on the basis — or why there is
// no figure. Only Priced carries an amount. None of the others is nought, and
// none of them is quietly dropped.
const (
	// Priced: the price was reconciled onto the basis and can be compared.
	Priced = "priced"
	// NotQuoted: this supplier has no price on the book for this item. That is
	// not a dear price and it is not a refusal to supply. It is silence.
	NotQuoted = "notQuoted"
	// Unreconcilable: there is a price, and it cannot be put on the same
	// footing as the others without a guess this tool will not make.
	Unreconcilable = "unreconcilable"
)

// Basis is the common footing every price is put on before any of them is
// compared with any other. Nothing in this tool produces a figure without one.
type Basis struct {
	Currency     Currency `json:"currency"`
	TaxMode      string   `json:"taxMode"`      // exclusive | inclusive
	DeliveryMode string   `json:"deliveryMode"` // delivered | collected
	AsOf         Date     `json:"asOf"`

	// FinanceBps is the owner's own cost of money, as an annual simple rate in
	// basis points. Nought means the owner has not given one, and then credit
	// days are shown as a column of their own and are NOT priced. This tool
	// does not have a cost of capital of its own and will not borrow one.
	FinanceBps int `json:"financeBps"`
	// CreditRefDays is the credit period treated as par, so that a supplier
	// giving the usual terms is neither rewarded nor penalised.
	CreditRefDays int `json:"creditRefDays"`

	// StaleDays is how old a standing price has to be before the comparison
	// says so. A price list nobody has refreshed is the other way this tool
	// can quietly mislead.
	StaleDays int `json:"staleDays"`
}

// DefaultBasis is the footing a comparison starts on: before tax, delivered to
// the shop, as at today, with credit terms shown but not priced.
func DefaultBasis(currency Currency) Basis {
	return Basis{
		Currency:      currency,
		TaxMode:       TaxExclusive,
		DeliveryMode:  Delivered,
		AsOf:          Today(),
		CreditRefDays: 0,
		StaleDays:     30,
	}
}

// Validate fills in what was left out and refuses what makes no sense.
func (b *Basis) Validate() error {
	currency, err := ParseCurrency(string(b.Currency), "")
	if err != nil {
		return fmt.Errorf("a comparison has to be struck in one currency: %w", err)
	}
	b.Currency = currency

	switch strings.ToLower(strings.TrimSpace(b.TaxMode)) {
	case "", TaxExclusive:
		b.TaxMode = TaxExclusive
	case TaxInclusive:
		b.TaxMode = TaxInclusive
	default:
		return fmt.Errorf("%q is not a tax footing: use %q or %q", b.TaxMode, TaxExclusive, TaxInclusive)
	}
	switch strings.ToLower(strings.TrimSpace(b.DeliveryMode)) {
	case "", Delivered:
		b.DeliveryMode = Delivered
	case Collected:
		b.DeliveryMode = Collected
	default:
		return fmt.Errorf("%q is not a delivery footing: use %q or %q", b.DeliveryMode, Delivered, Collected)
	}
	if b.AsOf.Zero() {
		b.AsOf = Today()
	}
	if b.FinanceBps < 0 || b.FinanceBps > 10000 {
		return fmt.Errorf("a cost of money of %d basis points a year is not a rate this tool will use", b.FinanceBps)
	}
	if b.CreditRefDays < 0 || b.CreditRefDays > 365 {
		return fmt.Errorf("%d days is not a reference credit period", b.CreditRefDays)
	}
	if b.StaleDays < 0 || b.StaleDays > 3650 {
		return fmt.Errorf("%d days is not a staleness window", b.StaleDays)
	}
	if b.StaleDays == 0 {
		b.StaleDays = 30
	}
	return nil
}

// Describe is the sentence printed above every comparison this tool produces.
// It is not decoration: a figure from here means nothing without it.
func (b Basis) Describe() string {
	parts := []string{}
	if b.TaxMode == TaxInclusive {
		parts = append(parts, "inclusive of tax at each supplier's own stated rate")
	} else {
		parts = append(parts, "before tax")
	}
	if b.DeliveryMode == Delivered {
		parts = append(parts, "delivered to the shop with carriage counted once per supplier")
	} else {
		parts = append(parts, "goods only, carriage NOT counted — you fetch it")
	}
	parts = append(parts, "free goods folded into the unit price")
	parts = append(parts, "in "+string(b.Currency))
	if b.FinanceBps > 0 {
		parts = append(parts, fmt.Sprintf("credit priced at %s a year simple against %s' par",
			bpsText(b.FinanceBps), count(b.CreditRefDays, "day", "days")))
	} else {
		parts = append(parts, "credit days listed but NOT priced")
	}
	return fmt.Sprintf("Compared %s, as at %s.", strings.Join(parts, ", "), b.AsOf)
}

// CreditPriced reports whether the owner has given this tool a rate to price
// credit with. Where they have not, credit days are a column and nothing more.
func (b Basis) CreditPriced() bool { return b.FinanceBps > 0 }

// Landed is one supplier's price for one item, put on the basis, with the whole
// derivation of how it got there — or the reason there is no figure.
//
// UnitPrice is per the unit the SHOP counts in, not the unit the supplier
// quotes in, and it is the landed price: trade discount taken off, free goods
// folded in, tax put on the basis's footing. Carriage is NOT in it: carriage is
// charged once per order rather than once per unit, and spreading it over a
// unit price would make a split buy-list look like something it is not. It is
// counted once per supplier in the totals, and the derivation says so.
type Landed struct {
	Status     string   `json:"status"`
	UnitPrice  Minor    `json:"unitPrice"`
	HavePrice  bool     `json:"havePrice"`
	Derivation []string `json:"derivation"`
	Reason     string   `json:"reason"`

	// Order is what has to be ordered to bring in the need, stated in the
	// supplier's own quoting unit.
	Order      OrderShape `json:"order"`
	PricedUnit string     `json:"pricedUnit"`
	// Received and OverSupply are in the shop's unit.
	Received   Qty `json:"received"`
	OverSupply Qty `json:"overSupply"`
	// Cash is what the order actually costs, on the basis — the paid quantity
	// at the normalised rate. It is not the same figure as the line cost,
	// because a scheme can bring in more than the week needs.
	Cash Minor `json:"cash"`
	// LineCost prices the quantity the shop needs at this supplier's landed
	// unit price. This is the like-for-like figure the comparison ranks on.
	LineCost Minor `json:"lineCost"`

	// Age is how many days ago the price was taken down, where it is dated.
	Age     int  `json:"age"`
	HaveAge bool `json:"haveAge"`
	Stale   bool `json:"stale"`

	// unit is the exact landed price per shop unit, kept as a rational so that
	// ranking never turns on a rounding and a tie is a real tie.
	unit *big.Rat
}

// Rank is the exact landed unit price, for comparing two Landed values without
// letting a rounded paisa decide which supplier gets the week's order.
func (l Landed) Rank() *big.Rat { return l.unit }

// Cheaper reports whether l is strictly cheaper than other, both being priced.
func (l Landed) Cheaper(other Landed) bool {
	if l.unit == nil || other.unit == nil {
		return false
	}
	return l.unit.Cmp(other.unit) < 0
}

// LandedFor puts one price entry on the basis for a given weekly need, and
// shows its working.
//
// Where it cannot be done without a guess, it is not done: the entry comes back
// Unreconcilable with the mismatch named. The cases are the ones that cost real
// money when a tool papers over them —
//
//   - a different currency from the one the comparison is struck in;
//   - a rate inclusive of tax with no rate stated, against a before-tax basis
//     (or the reverse);
//   - a rate quoted per case, bag or carton with nobody having said what one
//     holds, against a shop that counts packets;
//   - a supplier whose carriage basis cannot be put on the comparison's.
//
// None of these is rare and all of them are silent.
func LandedFor(entry PriceEntry, sku SKU, terms Terms, basis Basis, need Qty) Landed {
	out := Landed{
		Status:     Unreconcilable,
		Derivation: []string{},
		PricedUnit: entry.PricedUnit,
	}
	money := basis.Currency.Symbol()

	if !entry.QuotedOn.Zero() {
		out.Age, out.HaveAge = entry.QuotedOn.DaysUntil(basis.AsOf), true
		out.Stale = out.Age > basis.StaleDays
	}

	// --- currency -------------------------------------------------------
	if terms.Currency != basis.Currency {
		out.Reason = fmt.Sprintf("priced in %s and the comparison is in %s. There is no exchange rate in this tool and there is not going to be one: two prices in different currencies are not compared here, they are refused.",
			terms.Currency, basis.Currency)
		return out
	}

	// --- carriage -------------------------------------------------------
	if reason := carriageMismatch(terms, basis); reason != "" {
		out.Reason = reason
		return out
	}

	// --- the rate, per the supplier's own quoting unit -------------------
	rate := new(big.Rat).SetInt64(int64(entry.Price))
	out.Derivation = append(out.Derivation, fmt.Sprintf("list %s%s per %s",
		money, entry.Price.Decimal(), entry.PricedUnit))

	if entry.DiscountBps > 0 {
		rate.Mul(rate, big.NewRat(int64(10000-entry.DiscountBps), 10000))
		out.Derivation = append(out.Derivation, fmt.Sprintf("less %s trade discount → %s%s",
			bpsText(entry.DiscountBps), money, roundMinor(rate).Decimal()))
	}

	// --- tax footing ------------------------------------------------------
	switch {
	case entry.TaxMode == basis.TaxMode:
		if entry.TaxMode == TaxInclusive {
			out.Derivation = append(out.Derivation, "already inclusive of tax, like the basis — left alone")
		} else {
			out.Derivation = append(out.Derivation, "already before tax, like the basis — left alone")
		}
	case entry.TaxMode == TaxUnstated:
		out.Reason = fmt.Sprintf("the price does not say whether it is before tax or inclusive of it, and the comparison is %s. The gap between the two readings of the same number is the whole tax rate, so the price is kept out rather than read one way and hoped for. Mark the footing on the price and it comes back in.",
			basisTaxWords(basis.TaxMode))
		return out
	case entry.TaxBps == TaxNotStated:
		out.Reason = fmt.Sprintf("the price is %s of tax but does not say at what rate, and the comparison is %s. Stripping a rate nobody stated is a guess; the price is kept out instead.",
			taxWords(entry.TaxMode), basisTaxWords(basis.TaxMode))
		return out
	case entry.TaxMode == TaxInclusive && basis.TaxMode == TaxExclusive:
		// inclusive × 10000 ÷ (10000 + rate)
		before := new(big.Rat).Mul(rate, big.NewRat(10000, int64(10000+entry.TaxBps)))
		out.Derivation = append(out.Derivation, fmt.Sprintf("inclusive of %s tax taken out: %s%s ÷ %s → %s%s before tax",
			bpsText(entry.TaxBps), money, roundMinor(rate).Decimal(),
			ratioText(entry.TaxBps), money, roundMinor(before).Decimal()))
		rate = before
	default: // exclusive price onto an inclusive basis
		withTax := new(big.Rat).Mul(rate, big.NewRat(int64(10000+entry.TaxBps), 10000))
		out.Derivation = append(out.Derivation, fmt.Sprintf("tax at %s put on: %s%s → %s%s inclusive",
			bpsText(entry.TaxBps), money, roundMinor(rate).Decimal(), money, roundMinor(withTax).Decimal()))
		rate = withTax
	}

	// --- pack size: the supplier's unit against the shop's ----------------
	perShopUnit := new(big.Rat).Set(rate)
	packUnits := entry.PackUnits
	if entry.PricedUnit == sku.Unit {
		packUnits = 1000 // one shop unit to one quoted unit
		out.Derivation = append(out.Derivation, fmt.Sprintf("quoted in %s, the same unit you count in — nothing converted", sku.Unit))
	} else if packUnits <= 0 {
		out.Reason = fmt.Sprintf("priced per %s and you count in %s, and nobody has said how many %s one %s holds. A %s is a container, not a measurement, and its size is whatever the supplier filled it to. Put the pack size on the price and this line comes straight back into the comparison.",
			entry.PricedUnit, plural(sku.Unit, 0), plural(sku.Unit, 0), entry.PricedUnit, entry.PricedUnit)
		return out
	} else {
		perShopUnit.Quo(perShopUnit, packUnits.Rat())
		out.Derivation = append(out.Derivation, fmt.Sprintf("÷ %s %s a %s → %s%s per %s",
			packUnits.Decimal(), plural(sku.Unit, packUnits), entry.PricedUnit,
			money, roundMinor(perShopUnit).Decimal(), sku.Unit))
	}

	// --- free goods, folded into the unit price ---------------------------
	// The need is turned into the supplier's quoting unit, the order is shaped
	// to cover it, and the cash is then spread over everything that turns up —
	// the free goods included, because they are stock the shop will sell.
	needPriced := needInPricedUnits(need, packUnits)
	order := OrderFor(needPriced, entry.Scheme)
	out.Order = order
	out.Received = receivedInShopUnits(order.Received, packUnits)
	out.OverSupply = out.Received - need
	if out.OverSupply < 0 {
		out.OverSupply = 0
	}

	if order.Received <= 0 {
		out.Reason = "nothing is needed on this line"
		return out
	}

	cash := new(big.Rat).Mul(rate, order.Paid.Rat())
	out.Cash = roundMinor(cash)
	out.unit = new(big.Rat).Quo(cash, out.Received.Rat())
	out.UnitPrice = roundMinor(out.unit)
	out.HavePrice = true
	out.Status = Priced
	out.LineCost = roundMinor(new(big.Rat).Mul(out.unit, need.Rat()))

	if entry.Scheme.Offered() {
		out.Derivation = append(out.Derivation, fmt.Sprintf("scheme %s: %s",
			entry.Scheme.Describe(entry.PricedUnit), order.Reason))
	}
	if order.Applied {
		out.Derivation = append(out.Derivation, fmt.Sprintf(
			"%s%s paid for %s %s brings in %s %s → %s%s per %s landed",
			money, out.Cash.Decimal(), order.Paid.Decimal(), plural(entry.PricedUnit, order.Paid),
			out.Received.Decimal(), plural(sku.Unit, out.Received),
			money, out.UnitPrice.Decimal(), sku.Unit))
	} else {
		out.Derivation = append(out.Derivation, fmt.Sprintf("%s%s per %s landed, before carriage",
			money, out.UnitPrice.Decimal(), sku.Unit))
	}
	if basis.DeliveryMode == Delivered {
		out.Derivation = append(out.Derivation, carriageNote(terms, basis))
	} else {
		out.Derivation = append(out.Derivation, "carriage is not in this figure: the basis is goods only")
	}
	if out.Stale {
		out.Derivation = append(out.Derivation, fmt.Sprintf("taken down %s ago — check it is still the price",
			count(out.Age, "day", "days")))
	}
	return out
}

// carriageMismatch names the carriage basis that cannot be put on the
// comparison's, and says nothing when it can.
func carriageMismatch(terms Terms, basis Basis) string {
	switch basis.DeliveryMode {
	case Delivered:
		switch terms.Carriage {
		case CarriageNotStated:
			return "nobody has said whether this supplier's rates include carriage or whether you fetch it. On a delivered comparison that gap is worth whatever the lorry costs, and filling it with nought picks this supplier every time. Say which it is and the prices come back in."
		case CarriageCharged, CarriageCollect:
			if !terms.HaveCarriageFee {
				if terms.Carriage == CarriageCollect {
					return "you collect from this supplier and no figure has been put on the trip. A collection that costs nothing is not a thing; compare on a goods-only basis, or put the trip cost in, but the prices are not set against delivered ones until one of those is done."
				}
				return "this supplier charges for delivery and no figure has been given for it. The charge is missing, not nought — and a missing charge is exactly what makes a dear supplier look cheapest."
			}
		}
	case Collected:
		if terms.Carriage == CarriageInPrice {
			return "this supplier's rates already have carriage in them and there is no figure to take out. Against goods-only prices they are not comparable: the difference is a delivery charge, not a better rate. Compare on a delivered basis instead."
		}
		if terms.Carriage == CarriageNotStated {
			return "nobody has said whether this supplier's rates include carriage. On a goods-only comparison a rate with carriage buried in it reads as dear when it may not be."
		}
	}
	return ""
}

// carriageNote is the line in a derivation that says where carriage went.
func carriageNote(terms Terms, basis Basis) string {
	switch terms.Carriage {
	case CarriageInPrice:
		return "carriage is already in this rate — nothing added"
	case CarriageCharged:
		return fmt.Sprintf("carriage %s%s is charged once an order, not once a unit: it is in the supplier's total below, not in this figure",
			basis.Currency.Symbol(), terms.CarriageFee.Decimal())
	case CarriageCollect:
		return fmt.Sprintf("the trip to fetch it costs %s%s, counted once an order in the total below",
			basis.Currency.Symbol(), terms.CarriageFee.Decimal())
	}
	return "carriage basis not stated"
}

func taxWords(mode string) string {
	if mode == TaxInclusive {
		return "inclusive"
	}
	return "exclusive"
}

func basisTaxWords(mode string) string {
	if mode == TaxInclusive {
		return "tax-inclusive"
	}
	return "before-tax"
}

// ratioText renders the divisor used to take tax out, so the derivation can be
// checked with a calculator rather than taken on trust.
func ratioText(bps int) string {
	whole, frac := (10000+bps)/10000, (10000+bps)%10000
	return fmt.Sprintf("%d.%04d", whole, frac)
}

// needInPricedUnits turns the week's need, in the unit the shop counts in, into
// the unit the supplier quotes in.
//
// Where a quoted unit holds more than one shop unit, the order is rounded UP to
// a whole one of them: a shop that needs two hundred and fifty packets and buys
// cases of twenty-four buys eleven cases, not ten and a sixth. The extra is
// reported as over-supply rather than hidden, and because the unit price is
// struck over everything that turns up, the shop is not charged for it twice.
func needInPricedUnits(need Qty, packUnits Qty) Qty {
	if packUnits <= 0 || packUnits == 1000 {
		return need
	}
	units := need.Milli() / packUnits.Milli()
	if units*packUnits.Milli() < need.Milli() {
		units++
	}
	if units == 0 {
		units = 1
	}
	return Qty(units * 1000)
}

// receivedInShopUnits converts a quantity in the supplier's quoting unit back
// into the unit the shop counts in.
func receivedInShopUnits(received Qty, packUnits Qty) Qty {
	if packUnits <= 0 || packUnits == 1000 {
		return received
	}
	product := new(big.Int).Mul(big.NewInt(received.Milli()), big.NewInt(packUnits.Milli()))
	return Qty(product.Quo(product, big.NewInt(1000)).Int64())
}
