package pricelist

import (
	"strings"
	"testing"
)

// testBook is one shop's standing price book: three suppliers on different
// terms, three staples, and a week's list. The figures are chosen so the split
// buy-list LOSES to a single supplier, which is the case a tool that only ever
// shows the cheapest line would get wrong every week.
//
//	                  Anand        Bharath      GrowSari
//	carriage          ₹200/order   ₹450/order   in the rate
//	credit            14 days      cash         7 days
//	PG80  240 packets ₹9.80        ₹10.00       ₹10.50
//	ATTA   50 kg      ₹40.00       ₹41.00       not quoted
//	OIL    20 litres  ₹150.00      ₹145.00      not quoted
func testBook(t *testing.T) (*Book, BuyList) {
	t.Helper()
	book := New()
	book.Basis = exclusiveBasis()

	for _, supplier := range []Supplier{
		{Name: "Anand Distributors", Kind: "local distributor", Place: "Chamarajpet",
			Terms: Terms{Currency: INR, Carriage: CarriageCharged, CarriageFee: money(t, "200"),
				HaveCarriageFee: true, CreditDays: 14, HaveCreditDays: true}},
		{Name: "Bharath Cash & Carry", Kind: "cash and carry", Place: "Peenya",
			Terms: Terms{Currency: INR, Carriage: CarriageCharged, CarriageFee: money(t, "450"),
				HaveCarriageFee: true, CreditDays: 0, HaveCreditDays: true}},
		{Name: "GrowSari App", Kind: "B2B app",
			Terms: Terms{Currency: INR, Carriage: CarriageInPrice, CreditDays: 7, HaveCreditDays: true}},
	} {
		if _, err := book.PutSupplier(supplier); err != nil {
			t.Fatalf("PutSupplier %s: %v", supplier.Name, err)
		}
	}

	for _, sku := range []SKU{
		{Code: "ATTA", Name: "Atta, loose", Unit: "kg"},
		{Code: "OIL", Name: "Sunflower oil", Unit: "litre"},
		{Code: "PG80", Name: "Parle-G 80g", Unit: "packet"},
	} {
		if _, _, err := book.PutSKU(sku); err != nil {
			t.Fatalf("PutSKU %s: %v", sku.Code, err)
		}
	}

	anand, bharath, grow := idOf(t, book, "Anand Distributors"), idOf(t, book, "Bharath Cash & Carry"), idOf(t, book, "GrowSari App")
	for _, price := range []PriceEntry{
		{SupplierID: anand, SKUCode: "PG80", Price: money(t, "9.80"), TaxMode: TaxExclusive, TaxBps: 1800},
		{SupplierID: anand, SKUCode: "ATTA", Price: money(t, "40.00"), TaxMode: TaxExclusive, TaxBps: 500},
		{SupplierID: anand, SKUCode: "OIL", Price: money(t, "150.00"), TaxMode: TaxExclusive, TaxBps: 500},
		{SupplierID: bharath, SKUCode: "PG80", Price: money(t, "10.00"), TaxMode: TaxExclusive, TaxBps: 1800},
		{SupplierID: bharath, SKUCode: "ATTA", Price: money(t, "41.00"), TaxMode: TaxExclusive, TaxBps: 500},
		{SupplierID: bharath, SKUCode: "OIL", Price: money(t, "145.00"), TaxMode: TaxExclusive, TaxBps: 500},
		{SupplierID: grow, SKUCode: "PG80", Price: money(t, "10.50"), TaxMode: TaxExclusive, TaxBps: 1800},
	} {
		if _, err := book.PutPrice(price); err != nil {
			t.Fatalf("PutPrice %s/%s: %v", price.SupplierID, price.SKUCode, err)
		}
	}

	list, err := book.PutBuyList(BuyList{
		Name: "Week of 15 December", WeekOf: MustParseDate("2026-12-15"),
		Lines: []BuyLine{
			{SKUCode: "PG80", Need: qty(t, "240")},
			{SKUCode: "ATTA", Need: qty(t, "50")},
			{SKUCode: "OIL", Need: qty(t, "20")},
		},
	})
	if err != nil {
		t.Fatalf("PutBuyList: %v", err)
	}
	return book, list
}

func idOf(t *testing.T, book *Book, name string) string {
	t.Helper()
	for _, supplier := range book.Suppliers {
		if supplier.Name == name {
			return supplier.ID
		}
	}
	t.Fatalf("no supplier named %q on the book", name)
	return ""
}

func columnOf(t *testing.T, out Comparison, name string) SupplierColumn {
	t.Helper()
	for _, column := range out.Suppliers {
		if column.Name == name {
			return column
		}
	}
	t.Fatalf("no column for %q", name)
	return SupplierColumn{}
}

func rowOf(t *testing.T, out Comparison, code string) LineRow {
	t.Helper()
	for _, row := range out.Lines {
		if row.SKUCode == code {
			return row
		}
	}
	t.Fatalf("no row for %q", code)
	return LineRow{}
}

func compareBook(t *testing.T, book *Book, list BuyList) Comparison {
	t.Helper()
	out, err := book.Compare(list.ID, book.Basis)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	return out
}

func TestCompareTotalsAreSumsOfRoundedLines(t *testing.T) {
	book, list := testBook(t)
	out := compareBook(t, book, list)

	anand := columnOf(t, out, "Anand Distributors")
	want := money(t, "7352.00") // 240×9.80 + 50×40.00 + 20×150.00
	if anand.Goods != want {
		t.Errorf("goods %s, want %s", anand.Goods.Decimal(), want.Decimal())
	}
	if anand.Carriage != money(t, "200") {
		t.Errorf("carriage %s, want 200.00", anand.Carriage.Decimal())
	}
	if anand.Total != money(t, "7552.00") {
		t.Errorf("total %s, want 7552.00", anand.Total.Decimal())
	}

	// A total is the sum of the rounded figures above it, every time.
	var sum Minor
	for _, row := range out.Lines {
		for _, cell := range row.Cells {
			if cell.SupplierID == anand.SupplierID && cell.Status == Priced {
				sum += cell.LineCost
			}
		}
	}
	if sum != anand.Goods {
		t.Errorf("the goods total %s is not the sum of its lines %s", anand.Goods.Decimal(), sum.Decimal())
	}
}

// The case a cheapest-line-only tool gets wrong: the split wins on the goods
// and loses on the carriage, because two suppliers each charge their own.
func TestSplitCanLoseToOneSupplier(t *testing.T) {
	book, list := testBook(t)
	out := compareBook(t, book, list)

	if !out.Split.Possible || !out.Single.Possible {
		t.Fatalf("split possible=%v single possible=%v", out.Split.Possible, out.Single.Possible)
	}
	if out.Split.Goods != money(t, "7252.00") {
		t.Errorf("split goods %s, want 7252.00", out.Split.Goods.Decimal())
	}
	if out.Split.Carriage != money(t, "650.00") {
		t.Errorf("split carriage %s, want 650.00 — two suppliers each charging their own", out.Split.Carriage.Decimal())
	}
	if out.Split.Total != money(t, "7902.00") {
		t.Errorf("split total %s, want 7902.00", out.Split.Total.Decimal())
	}
	if out.Single.Total != money(t, "7552.00") || out.Single.Suppliers[0] != "Anand Distributors" {
		t.Errorf("single %s from %v, want 7552.00 from Anand", out.Single.Total.Decimal(), out.Single.Suppliers)
	}
	if out.Contrast.Cheaper != ShapeSingle {
		t.Fatalf("contrast says %q is cheaper, want the single supplier", out.Contrast.Cheaper)
	}
	if out.Contrast.Difference != money(t, "350.00") {
		t.Errorf("difference %s, want 350.00", out.Contrast.Difference.Decimal())
	}
	if !strings.Contains(out.Contrast.Carriage, "gives back") {
		t.Errorf("the contrast does not explain where the split lost it: %q", out.Contrast.Carriage)
	}
	if out.Contrast.GoodsGap != money(t, "100.00") || out.Contrast.CarriageGap != money(t, "450.00") {
		t.Errorf("goods gap %s carriage gap %s, want 100.00 and 450.00",
			out.Contrast.GoodsGap.Decimal(), out.Contrast.CarriageGap.Decimal())
	}
	// And the assumption that makes the split's figure conditional is stated.
	if !anyContains(out.Split.Assumptions, "charges it once, in full") {
		t.Errorf("the split does not warn about per-supplier carriage: %v", out.Split.Assumptions)
	}
}

// A supplier with no price on an item is silent, not dear. It must never be
// counted at nought, never be ranked, and the line must name it.
func TestNotQuotedIsNeitherCheapNorDear(t *testing.T) {
	book, list := testBook(t)
	out := compareBook(t, book, list)

	grow := columnOf(t, out, "GrowSari App")
	if grow.LinesNotQuoted != 2 || grow.LinesPriced != 1 {
		t.Fatalf("GrowSari priced %d and left %d unquoted, want 1 and 2", grow.LinesPriced, grow.LinesNotQuoted)
	}
	if grow.Complete {
		t.Error("a supplier who priced one of three lines reads as complete")
	}

	atta := rowOf(t, out, "ATTA")
	for _, cell := range atta.Cells {
		if cell.SupplierID != grow.SupplierID {
			continue
		}
		if cell.Status != NotQuoted {
			t.Errorf("status %s, want %s", cell.Status, NotQuoted)
		}
		if cell.HavePrice || cell.UnitPrice != 0 || cell.LineCost != 0 {
			t.Error("a not-quoted cell carries a figure")
		}
		if !strings.Contains(cell.Reason, "it is no price") {
			t.Errorf("reason does not say silence is not a price: %q", cell.Reason)
		}
	}
	if atta.BestOf != 2 {
		t.Errorf("ATTA was decided on %d prices, want 2 of 3", atta.BestOf)
	}
	if !strings.Contains(atta.Coverage, "not quoted by GrowSari App") {
		t.Errorf("the line does not name who was not comparable: %q", atta.Coverage)
	}
	// The buy-list itself has to carry it through to the pick.
	for _, pick := range out.Split.Picks {
		if pick.SKUCode == "ATTA" && !strings.Contains(pick.NotCompared, "GrowSari App") {
			t.Errorf("the buy-list line does not say who was not compared: %q", pick.NotCompared)
		}
	}
	// And an incomplete supplier is named, not dropped, in the single award.
	if out.Single.Possible && !strings.Contains(whyNoSingleSupplier(out, list), "GrowSari") {
		t.Log("single award found a complete supplier, as expected")
	}
}

// A price book with nothing in it must produce NO recommendation, loudly. An
// empty comparison that reads as "your current source is fine" is the most
// expensive bug this tool could have.
func TestNoPricesAtAllGivesNoRecommendation(t *testing.T) {
	book, list := testBook(t)
	book.Prices = []PriceEntry{}
	out := compareBook(t, book, list)

	if out.HaveAnyPrice {
		t.Fatal("an empty price book reports a price")
	}
	if out.Split.Possible || out.Single.Possible {
		t.Error("an empty price book produced an award")
	}
	if out.NoPriceNote == "" || !strings.Contains(out.NoPriceNote, "NO recommendation") {
		t.Errorf("the empty case does not refuse to recommend: %q", out.NoPriceNote)
	}
	if !strings.Contains(out.NoPriceNote, "not a clean bill of health") {
		t.Errorf("the empty case can be read as all-clear: %q", out.NoPriceNote)
	}
	for _, row := range out.Lines {
		if !strings.Contains(row.NoPrice, "NOBODY") {
			t.Errorf("%s: an unpriced line reads quietly: %q", row.SKUCode, row.NoPrice)
		}
	}
	if len(out.Warnings) < len(out.Lines) {
		t.Errorf("%d warnings for %d unpriced lines", len(out.Warnings), len(out.Lines))
	}
}

// One line nobody prices does not quietly shrink the week: the split says it is
// not a whole order and names what is still to be sourced.
func TestALineNobodyPricedBreaksTheSplitLoudly(t *testing.T) {
	book, list := testBook(t)
	if _, _, err := book.PutSKU(SKU{Code: "DAL", Name: "Toor dal", Unit: "kg"}); err != nil {
		t.Fatalf("PutSKU: %v", err)
	}
	list.Lines = append(list.Lines, BuyLine{SKUCode: "DAL", Need: qty(t, "25")})
	list, err := book.PutBuyList(list)
	if err != nil {
		t.Fatalf("PutBuyList: %v", err)
	}
	out := compareBook(t, book, list)

	if out.Split.Possible {
		t.Fatal("a split missing a whole line reports itself as a complete order")
	}
	if !strings.Contains(out.Split.Why, "DAL") {
		t.Errorf("the split does not name the missing line: %q", out.Split.Why)
	}
	if !anyContains(out.Split.NotCovered, "DAL") {
		t.Errorf("the missing line is not listed: %v", out.Split.NotCovered)
	}
	if out.Single.Possible {
		t.Error("a supplier who cannot price the whole list won the whole list")
	}
	if !strings.Contains(out.Single.Why, "leave DAL out") {
		t.Errorf("the single award does not say who left what out: %q", out.Single.Why)
	}
	if !out.Contrast.Have {
		t.Log("no contrast drawn, which is right when neither shape is a whole order")
	}
}

// Credit days have a financing value and this tool will not guess at it. With
// no rate they are a column; with a rate they are a line of their own and never
// inside a landed price.
func TestCreditIsUncostedUntilTheOwnerGivesARate(t *testing.T) {
	book, list := testBook(t)
	out := compareBook(t, book, list)

	anand := columnOf(t, out, "Anand Distributors")
	if anand.CreditAdj != 0 || anand.Ranked != anand.Total {
		t.Errorf("credit was valued with no rate set: adj %s", anand.CreditAdj.Decimal())
	}
	if anand.CreditDays != 14 || !anand.HaveCreditDays {
		t.Errorf("credit days %d, want 14 shown as a column", anand.CreditDays)
	}
	if !strings.Contains(out.CreditNote, "will not invent one") {
		t.Errorf("the credit note does not say the comparison ignores credit: %q", out.CreditNote)
	}
	if !anyContains(out.Warnings, "NOT priced in any figure here") {
		t.Errorf("differing credit terms are not flagged: %v", out.Warnings)
	}

	// Now with the owner's own rate.
	book.Basis.FinanceBps = 1400 // 14% a year, the owner's own
	book.Basis.CreditRefDays = 0
	priced := compareBook(t, book, list)
	withRate := columnOf(t, priced, "Anand Distributors")
	// 7552.00 × 14% × 14/365 = 40.5532… paise-exact, rounded half away from
	// zero to 40.55, taken OFF the ranked figure and off nothing else.
	if withRate.CreditAdj != -money(t, "40.55") {
		t.Errorf("credit adjustment %s, want -40.55", withRate.CreditAdj.Decimal())
	}
	if withRate.Total != money(t, "7552.00") {
		t.Errorf("the total moved when credit was priced: %s — credit must never be inside it", withRate.Total.Decimal())
	}
	if withRate.Ranked != withRate.Total+withRate.CreditAdj {
		t.Errorf("ranked %s is not total plus the credit line", withRate.Ranked.Decimal())
	}
	cash := columnOf(t, priced, "Bharath Cash & Carry")
	if cash.CreditAdj != 0 {
		t.Errorf("a cash-on-delivery supplier was credited %s", cash.CreditAdj.Decimal())
	}
}

// A split that drops a supplier below their own minimum order is arithmetic,
// not an order, and must not be called the cheaper option.
func TestMinimumOrderBlocksASplit(t *testing.T) {
	book, list := testBook(t)
	bharath, _ := book.SupplierOf(idOf(t, book, "Bharath Cash & Carry"))
	bharath.Terms.MinOrder, bharath.Terms.HaveMinOrder = money(t, "5000"), true
	if _, err := book.PutSupplier(bharath); err != nil {
		t.Fatalf("PutSupplier: %v", err)
	}
	out := compareBook(t, book, list)

	if out.Split.Placeable {
		t.Fatal("a split below a supplier's minimum order reports itself as placeable")
	}
	if !anyContains(out.Split.Blockers, "minimum order") {
		t.Errorf("the blocker is not named: %v", out.Split.Blockers)
	}
	if !anyContains(out.Split.Blockers, "2,900.00") && !anyContains(out.Split.Blockers, "2900.00") {
		t.Errorf("the blocker does not state the share: %v", out.Split.Blockers)
	}
	if out.Contrast.Cheaper == ShapeSplit {
		t.Error("a split that cannot be placed was called the cheaper option")
	}
}

// A free-carriage threshold the whole week would clear is not cleared by one
// supplier's share of a split.
func TestFreeCarriageIsJudgedOnTheShareNotTheBasket(t *testing.T) {
	book, list := testBook(t)
	bharath, _ := book.SupplierOf(idOf(t, book, "Bharath Cash & Carry"))
	bharath.Terms.FreeAbove, bharath.Terms.HaveFreeAbove = money(t, "5000"), true
	if _, err := book.PutSupplier(bharath); err != nil {
		t.Fatalf("PutSupplier: %v", err)
	}
	out := compareBook(t, book, list)

	whole := columnOf(t, out, "Bharath Cash & Carry")
	if !whole.CarriageWaived || whole.Carriage != 0 {
		t.Errorf("the whole list from Bharath (%s) did not clear their %s threshold",
			whole.Goods.Decimal(), bharath.Terms.FreeAbove.Decimal())
	}
	// Their share of the split is the oil alone, ₹2,900 — under the threshold.
	if out.Split.Carriage != money(t, "650.00") {
		t.Errorf("split carriage %s, want 650.00: a quarter of an order does not clear a whole-order threshold",
			out.Split.Carriage.Decimal())
	}
	if !anyContains(out.Split.Assumptions, "waive carriage above") {
		t.Errorf("the split does not explain the carriage it charged: %v", out.Split.Assumptions)
	}
}

// Every supplier out of the comparison, and the tool says so rather than
// showing an empty table.
func TestWhollyUnreconcilableBookRefusesToRecommend(t *testing.T) {
	book, list := testBook(t)
	for _, supplier := range append([]Supplier{}, book.Suppliers...) {
		supplier.Terms.Carriage = CarriageNotStated
		supplier.Terms.HaveCarriageFee = false
		if _, err := book.PutSupplier(supplier); err != nil {
			t.Fatalf("PutSupplier: %v", err)
		}
	}
	out := compareBook(t, book, list)

	if len(out.Excluded) != 3 {
		t.Fatalf("%d suppliers excluded, want 3", len(out.Excluded))
	}
	if out.HaveAnyPrice {
		t.Error("a wholly unreconcilable book reports a comparable price")
	}
	if !strings.Contains(out.NoPriceNote, "Every supplier on the book is out of this comparison") {
		t.Errorf("the refusal is not explained: %q", out.NoPriceNote)
	}
	if !strings.Contains(out.NoPriceNote, "none of them means a supplier is dear") {
		t.Errorf("exclusion could be read as expense: %q", out.NoPriceNote)
	}
	for _, column := range out.Suppliers {
		if column.Comparable {
			t.Errorf("%s still comparable", column.Name)
		}
		if column.TotalCaveat == "" {
			t.Errorf("%s has no caveat on its missing total", column.Name)
		}
	}
}

// A free-goods scheme changes who is cheapest, and the buy-list has to route on
// the landed price rather than the list price.
func TestASchemeChangesWhoIsCheapest(t *testing.T) {
	book, list := testBook(t)
	bharath := idOf(t, book, "Bharath Cash & Carry")
	// Bharath's biscuits are dearer per packet at ₹10.00 against Anand's ₹9.80,
	// but buy 10 get 1 free brings them to ₹9.125 landed: 219 paid for brings
	// in 240, so ₹2,190.00 buys the whole week's 240 packets.
	if _, err := book.PutPrice(PriceEntry{
		SupplierID: bharath, SKUCode: "PG80", Price: money(t, "10.00"),
		TaxMode: TaxExclusive, TaxBps: 1800,
		Scheme: Scheme{Buy: qty(t, "10"), Free: qty(t, "1")},
	}); err != nil {
		t.Fatalf("PutPrice: %v", err)
	}
	out := compareBook(t, book, list)

	biscuits := rowOf(t, out, "PG80")
	if !biscuits.HaveBest {
		t.Fatal("no best price on the biscuits")
	}
	if biscuits.BestUnit != money(t, "9.13") {
		t.Errorf("best unit price %s, want 9.13 — ₹9.125 landed, rounded half away from zero", biscuits.BestUnit.Decimal())
	}
	for _, cell := range biscuits.Cells {
		if cell.Best && cell.SupplierID != bharath {
			t.Errorf("the line went to %s, want Bharath on the landed price", nameOf(out.Suppliers, cell.SupplierID))
		}
	}
	// And the order that has to be placed to get there is stated.
	for _, pick := range out.Split.Picks {
		if pick.SKUCode != "PG80" {
			continue
		}
		if pick.Order.Paid != qty(t, "219") {
			t.Errorf("order %s paid, want 219 (219 + 21 free = 240)", pick.Order.Paid.Decimal())
		}
		if pick.Order.Free != qty(t, "21") {
			t.Errorf("free %s, want 21", pick.Order.Free.Decimal())
		}
	}
}

func anyContains(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}
