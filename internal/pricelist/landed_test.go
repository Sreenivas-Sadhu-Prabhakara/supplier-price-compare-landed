package pricelist

import (
	"strings"
	"testing"
)

// deliveredTerms are a supplier who delivers and charges a stated amount for
// it: the only carriage basis that is comparable on both footings.
func deliveredTerms(t *testing.T, fee string) Terms {
	t.Helper()
	terms := Terms{
		Currency: INR, Carriage: CarriageCharged,
		CarriageFee: money(t, fee), HaveCarriageFee: true,
	}
	if err := terms.Validate(); err != nil {
		t.Fatalf("Terms.Validate: %v", err)
	}
	return terms
}

func packetSKU() SKU { return SKU{Code: "PG80", Name: "Parle-G 80g", Unit: "packet"} }

func exclusiveBasis() Basis {
	basis := DefaultBasis(INR)
	basis.AsOf = MustParseDate("2026-12-15")
	return basis
}

// A straight price in the shop's own unit: nothing to convert, nothing to
// fold, and the landed unit price is the price.
func TestLandedPlainPrice(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "9.50"),
		PricedUnit: "packet", TaxMode: TaxExclusive, TaxBps: 500,
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := LandedFor(entry, packetSKU(), deliveredTerms(t, "150"), exclusiveBasis(), qty(t, "100"))

	if got.Status != Priced {
		t.Fatalf("status %s (%s)", got.Status, got.Reason)
	}
	if got.UnitPrice != money(t, "9.50") {
		t.Errorf("unit price %s, want 9.50", got.UnitPrice.Decimal())
	}
	if got.LineCost != money(t, "950") {
		t.Errorf("line cost %s, want 950.00", got.LineCost.Decimal())
	}
	// Carriage is charged once an order and must NOT be inside the unit price.
	for _, line := range got.Derivation {
		if strings.Contains(line, "once an order") {
			return
		}
	}
	t.Error("the derivation does not say where carriage went")
}

// Free goods move the effective price further than most trade discounts on the
// same sheet, and the landed unit price has to show it.
func TestLandedFoldsFreeGoodsIntoTheUnitPrice(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "10.00"),
		PricedUnit: "packet", TaxMode: TaxExclusive, TaxBps: 500,
		Scheme: Scheme{Buy: qty(t, "10"), Free: qty(t, "1")},
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := LandedFor(entry, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "110"))

	// 100 paid at 10.00 brings in 110: 1000.00 over 110 packets.
	if got.Order.Paid != qty(t, "100") || got.Received != qty(t, "110") {
		t.Fatalf("paid %s received %s, want 100 and 110", got.Order.Paid.Decimal(), got.Received.Decimal())
	}
	if got.Cash != money(t, "1000") {
		t.Errorf("cash %s, want 1000.00", got.Cash.Decimal())
	}
	if got.UnitPrice != money(t, "9.09") {
		t.Errorf("landed unit price %s, want 9.09 (1000.00 ÷ 110)", got.UnitPrice.Decimal())
	}
	if got.LineCost != money(t, "1000") {
		t.Errorf("line cost %s, want 1000.00", got.LineCost.Decimal())
	}
	if !got.Order.Applied {
		t.Error("the scheme did not fire")
	}
}

// A scheme below its own minimum must not be applied, and the landed price has
// to be the undiscounted one.
func TestLandedIgnoresASchemeBelowItsMinimum(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "10.00"),
		PricedUnit: "packet", TaxMode: TaxExclusive, TaxBps: 500,
		Scheme: Scheme{Buy: qty(t, "10"), Free: qty(t, "1"), MinQty: qty(t, "50")},
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := LandedFor(entry, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "20"))

	if got.Order.Applied {
		t.Fatal("the scheme fired on an order of 20 against a minimum of 50")
	}
	if got.UnitPrice != money(t, "10.00") {
		t.Errorf("landed unit price %s, want the full 10.00", got.UnitPrice.Decimal())
	}
	if got.Order.Paid != qty(t, "20") || got.Received != qty(t, "20") {
		t.Errorf("paid %s received %s, want 20 and 20", got.Order.Paid.Decimal(), got.Received.Decimal())
	}
	if !derivationSays(got, "NOT applied") {
		t.Errorf("the derivation does not say the scheme was not applied: %v", got.Derivation)
	}
}

// A case of twenty-four packets priced per case, against a shop that counts
// packets: the conversion is stated and the figure is per packet.
func TestLandedConvertsAStatedPackSize(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "228.00"),
		PricedUnit: "case", PackUnits: qty(t, "24"),
		TaxMode: TaxExclusive, TaxBps: 500,
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := LandedFor(entry, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "240"))

	if got.Status != Priced {
		t.Fatalf("status %s (%s)", got.Status, got.Reason)
	}
	if got.UnitPrice != money(t, "9.50") {
		t.Errorf("unit price %s, want 9.50 (228.00 ÷ 24)", got.UnitPrice.Decimal())
	}
	if got.Order.Paid != qty(t, "10") {
		t.Errorf("paid %s cases, want 10 for 240 packets", got.Order.Paid.Decimal())
	}
	if !derivationSays(got, "a case") {
		t.Errorf("the derivation does not show the pack conversion: %v", got.Derivation)
	}
}

// A case with no size stated is a container, not a measurement. Guessing at it
// routes the week's money on a number nobody gave.
func TestLandedRefusesAnUnstatedPackSize(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "228.00"),
		PricedUnit: "case", TaxMode: TaxExclusive, TaxBps: 500,
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := LandedFor(entry, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "240"))

	if got.Status != Unreconcilable {
		t.Fatalf("status %s, want %s", got.Status, Unreconcilable)
	}
	if got.HavePrice || got.UnitPrice != 0 || got.LineCost != 0 {
		t.Error("a refused line carries a figure")
	}
	if !strings.Contains(got.Reason, "how many packets one case holds") {
		t.Errorf("reason does not name the mismatch: %q", got.Reason)
	}
}

// Tax inclusive against tax exclusive is the mismatch that looks most like a
// comparison. With a rate stated it reconciles; without one it is refused.
func TestLandedReconcilesTaxOnlyWithAStatedRate(t *testing.T) {
	withRate := PriceEntry{
		SupplierID: "s2", SKUCode: "PG80", Price: money(t, "10.50"),
		PricedUnit: "packet", TaxMode: TaxInclusive, TaxBps: 500,
	}
	if err := withRate.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := LandedFor(withRate, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "100"))
	if got.Status != Priced {
		t.Fatalf("status %s (%s)", got.Status, got.Reason)
	}
	// 10.50 ÷ 1.05 = 10.00 before tax.
	if got.UnitPrice != money(t, "10.00") {
		t.Errorf("unit price %s, want 10.00 before tax", got.UnitPrice.Decimal())
	}
	if !derivationSays(got, "taken out") {
		t.Errorf("the derivation does not show the tax coming out: %v", got.Derivation)
	}

	noRate := withRate
	noRate.TaxBps = TaxNotStated
	refused := LandedFor(noRate, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "100"))
	if refused.Status != Unreconcilable {
		t.Fatalf("an inclusive price with no rate was compared anyway: %s %s", refused.Status, refused.UnitPrice.Decimal())
	}
	if !strings.Contains(refused.Reason, "at what rate") {
		t.Errorf("reason does not name the missing rate: %q", refused.Reason)
	}

	unstated := withRate
	unstated.TaxMode = TaxUnstated
	silent := LandedFor(unstated, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "100"))
	if silent.Status != Unreconcilable {
		t.Fatalf("a price with no tax footing at all was compared anyway: %s", silent.Status)
	}
}

// A dearer-looking inclusive price can be the cheaper one. This is the whole
// reason the footing is printed on every figure.
func TestInclusivePriceCanBeatExclusiveOne(t *testing.T) {
	inclusive := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "11.00"),
		PricedUnit: "packet", TaxMode: TaxInclusive, TaxBps: 1800,
	}
	exclusive := PriceEntry{
		SupplierID: "s2", SKUCode: "PG80", Price: money(t, "10.00"),
		PricedUnit: "packet", TaxMode: TaxExclusive, TaxBps: 1800,
	}
	for _, entry := range []*PriceEntry{&inclusive, &exclusive} {
		if err := entry.Validate(packetSKU()); err != nil {
			t.Fatalf("Validate: %v", err)
		}
	}
	dear := LandedFor(inclusive, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "100"))
	cheap := LandedFor(exclusive, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "100"))

	// 11.00 ÷ 1.18 = 9.3220…, which is under 10.00.
	if !dear.Cheaper(cheap) {
		t.Errorf("11.00 inclusive of 18%% tax (%s) did not beat 10.00 before tax (%s)",
			dear.UnitPrice.Decimal(), cheap.UnitPrice.Decimal())
	}
	if dear.UnitPrice != money(t, "9.32") {
		t.Errorf("unit price %s, want 9.32", dear.UnitPrice.Decimal())
	}
}

// Delivery included against delivery excluded, and the missing figure that
// makes a dear supplier look cheapest.
func TestLandedRefusesCarriageMismatches(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "9.00"),
		PricedUnit: "packet", TaxMode: TaxExclusive, TaxBps: 500,
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	delivered := exclusiveBasis()
	collected := exclusiveBasis()
	collected.DeliveryMode = Collected

	cases := []struct {
		name  string
		terms Terms
		basis Basis
		want  string
	}{
		{"collect with no trip cost, on a delivered basis",
			Terms{Currency: INR, Carriage: CarriageCollect}, delivered, "no figure has been put on the trip"},
		{"charges carriage but gave no figure",
			Terms{Currency: INR, Carriage: CarriageCharged}, delivered, "missing, not nought"},
		{"carriage basis never stated",
			Terms{Currency: INR, Carriage: CarriageNotStated}, delivered, "whether this supplier's rates include carriage"},
		{"carriage buried in the rate, on a goods-only basis",
			Terms{Currency: INR, Carriage: CarriageInPrice}, collected, "no figure to take out"},
	}
	for _, each := range cases {
		terms := each.terms
		if err := terms.Validate(); err != nil {
			t.Fatalf("%s: Terms.Validate: %v", each.name, err)
		}
		got := LandedFor(entry, packetSKU(), terms, each.basis, qty(t, "100"))
		if got.Status != Unreconcilable {
			t.Errorf("%s: status %s, want refused", each.name, got.Status)
			continue
		}
		if !strings.Contains(got.Reason, each.want) {
			t.Errorf("%s: reason %q does not contain %q", each.name, got.Reason, each.want)
		}
	}

	// Carriage already in the rate IS comparable on a delivered basis.
	inPrice := Terms{Currency: INR, Carriage: CarriageInPrice}
	if err := inPrice.Validate(); err != nil {
		t.Fatalf("Terms.Validate: %v", err)
	}
	if got := LandedFor(entry, packetSKU(), inPrice, delivered, qty(t, "100")); got.Status != Priced {
		t.Errorf("a delivered-inclusive rate on a delivered basis was refused: %s", got.Reason)
	}
}

// Two currencies are not compared here, they are refused. There is no exchange
// rate in this tool.
func TestLandedRefusesAnotherCurrency(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "9.00"),
		PricedUnit: "packet", TaxMode: TaxExclusive, TaxBps: 500,
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	peso := deliveredTerms(t, "0")
	peso.Currency = PHP
	got := LandedFor(entry, packetSKU(), peso, exclusiveBasis(), qty(t, "100"))
	if got.Status != Unreconcilable {
		t.Fatalf("status %s, want refused", got.Status)
	}
	if !strings.Contains(got.Reason, "exchange rate") {
		t.Errorf("reason %q does not say there is no exchange rate", got.Reason)
	}
}

// A trade discount comes off before anything else, and the derivation says so.
func TestLandedTakesTradeDiscountOff(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "10.00"),
		PricedUnit: "packet", TaxMode: TaxExclusive, TaxBps: 500, DiscountBps: 250,
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := LandedFor(entry, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "100"))
	if got.UnitPrice != money(t, "9.75") {
		t.Errorf("unit price %s, want 9.75 (2.5%% off 10.00)", got.UnitPrice.Decimal())
	}
	if !derivationSays(got, "2.5% trade discount") {
		t.Errorf("the derivation does not show the discount: %v", got.Derivation)
	}
}

// A standing price nobody has refreshed is the other way a comparison goes
// quietly wrong, so its age is on the figure.
func TestLandedFlagsAStalePrice(t *testing.T) {
	entry := PriceEntry{
		SupplierID: "s1", SKUCode: "PG80", Price: money(t, "10.00"),
		PricedUnit: "packet", TaxMode: TaxExclusive, TaxBps: 500,
		QuotedOn: MustParseDate("2026-09-01"),
	}
	if err := entry.Validate(packetSKU()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := LandedFor(entry, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "100"))
	if !got.Stale || got.Age != 105 {
		t.Errorf("age %d stale=%v, want 105 days and stale", got.Age, got.Stale)
	}
	if !derivationSays(got, "check it is still the price") {
		t.Errorf("the derivation does not flag the age: %v", got.Derivation)
	}
}

// The basis sentence has to say, in words, that credit is not priced when no
// rate has been given. A reader must never have to guess whether a figure has
// an interest charge inside it.
func TestBasisSaysWhetherCreditIsPriced(t *testing.T) {
	basis := exclusiveBasis()
	if !strings.Contains(basis.Describe(), "credit days listed but NOT priced") {
		t.Errorf("basis does not say credit is unpriced: %q", basis.Describe())
	}
	if basis.CreditPriced() {
		t.Error("credit reported as priced with no rate set")
	}

	basis.FinanceBps = 1400
	basis.CreditRefDays = 7
	if !strings.Contains(basis.Describe(), "credit priced at 14% a year") {
		t.Errorf("basis does not state the rate it was given: %q", basis.Describe())
	}
}

// Rounding is half away from zero, applied once per figure. Stated here and in
// the interface, and tested on the figure the owner actually reads.
func TestLandedRoundingIsHalfAwayFromZero(t *testing.T) {
	// 100.00 over 3 packets is 33.3333…, and 101.00 over 3 is 33.6666….
	down := PriceEntry{SupplierID: "s1", SKUCode: "PG80", Price: money(t, "100.00"),
		PricedUnit: "case", PackUnits: qty(t, "3"), TaxMode: TaxExclusive, TaxBps: 0}
	up := down
	up.Price = money(t, "101.00")
	for _, entry := range []*PriceEntry{&down, &up} {
		if err := entry.Validate(packetSKU()); err != nil {
			t.Fatalf("Validate: %v", err)
		}
	}
	if got := LandedFor(down, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "3")); got.UnitPrice != money(t, "33.33") {
		t.Errorf("unit price %s, want 33.33", got.UnitPrice.Decimal())
	}
	if got := LandedFor(up, packetSKU(), deliveredTerms(t, "0"), exclusiveBasis(), qty(t, "3")); got.UnitPrice != money(t, "33.67") {
		t.Errorf("unit price %s, want 33.67", got.UnitPrice.Decimal())
	}
}

func derivationSays(l Landed, want string) bool {
	for _, line := range l.Derivation {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}
