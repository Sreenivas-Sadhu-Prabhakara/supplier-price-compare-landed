package pricelist

import (
	"fmt"
	"strings"
)

// TaxNotStated is the tax rate of a price that did not state one. It is not
// zero, because zero is a rate: a supplier who says "no GST on this" has told
// you something, and one who said nothing has not.
const TaxNotStated = -1

// The two footings a comparison can be struck on. Which one is in force is
// printed above every figure this tool produces, because a tax-inclusive rate
// set against a tax-exclusive one is not a comparison — it is a standing
// instruction to buy from the wrong supplier, every week.
const (
	TaxExclusive = "exclusive"
	TaxInclusive = "inclusive"
	TaxUnstated  = "notStated"
)

// Delivered compares what it costs to get the goods into the shop. Collected
// compares the goods alone and leaves carriage to the owner.
const (
	Delivered = "delivered"
	Collected = "collected"
)

// How carriage sits in a supplier's prices. This is the term most often left
// unsaid, and the one that makes a dear supplier look cheap.
const (
	CarriageInPrice   = "inPrice"   // they deliver and the rate already has carriage in it
	CarriageCharged   = "charged"   // they deliver and charge for it, once per order
	CarriageCollect   = "collect"   // you fetch it; what the trip costs you is yours to state
	CarriageNotStated = "notStated" // nobody said
)

// CarriageBases is every carriage basis, in the order the interface offers them.
func CarriageBases() []string {
	return []string{CarriageInPrice, CarriageCharged, CarriageCollect, CarriageNotStated}
}

// CarriageLabel is the plain-words form shown on screen.
func CarriageLabel(basis string, terms Terms) string {
	switch basis {
	case CarriageInPrice:
		return "delivered, carriage already in the rate"
	case CarriageCharged:
		if !terms.HaveCarriageFee {
			return "delivered, charged separately — NO FIGURE GIVEN"
		}
		return "delivered, carriage " + terms.Currency.Symbol() + terms.CarriageFee.Decimal() + " an order"
	case CarriageCollect:
		if !terms.HaveCarriageFee {
			return "you collect — trip cost NOT STATED"
		}
		return "you collect, trip costs " + terms.Currency.Symbol() + terms.CarriageFee.Decimal()
	}
	return "carriage basis NOT STATED"
}

// SupplierKinds are the sorts of source a shop buys the same staples from.
// Nothing in the arithmetic turns on the kind; it is there so the owner can
// tell two columns apart at a glance.
func SupplierKinds() []string {
	return []string{"local distributor", "cash and carry", "B2B app", "wholesale market", "other"}
}

// Terms are the order-level facts about buying from one supplier: what carriage
// costs, how long they give you to pay, and the smallest order they will take.
// These sit on the supplier and not on each price, because they are charged
// once per order and not once per line — which is the whole reason a split
// buy-list can turn out dearer than one big order.
type Terms struct {
	Currency Currency `json:"currency"`

	Carriage        string `json:"carriage"`
	CarriageFee     Minor  `json:"carriageFee"`
	HaveCarriageFee bool   `json:"haveCarriageFee"`

	// FreeAbove is the order value at and above which carriage is not charged.
	FreeAbove     Minor `json:"freeAbove"`
	HaveFreeAbove bool  `json:"haveFreeAbove"`

	// CreditDays is the days they give you to pay. It carries a financing
	// value, but this tool prices it only against a rate the owner supplies
	// and never against one it invented.
	CreditDays     int  `json:"creditDays"`
	HaveCreditDays bool `json:"haveCreditDays"`

	// MinOrder is the smallest order they will accept, by value.
	MinOrder     Minor `json:"minOrder"`
	HaveMinOrder bool  `json:"haveMinOrder"`
}

// Validate tidies and checks the terms.
func (t *Terms) Validate() error {
	currency, err := ParseCurrency(string(t.Currency), INR)
	if err != nil {
		return err
	}
	t.Currency = currency

	switch strings.TrimSpace(t.Carriage) {
	case "":
		t.Carriage = CarriageNotStated
	case CarriageInPrice, CarriageCharged, CarriageCollect, CarriageNotStated:
	default:
		return fmt.Errorf("%q is not a carriage basis this tool knows", t.Carriage)
	}
	if t.Carriage == CarriageInPrice || t.Carriage == CarriageNotStated {
		// Neither basis has a separate figure to hold.
		t.CarriageFee, t.HaveCarriageFee = 0, false
	}
	if t.CarriageFee < 0 {
		return fmt.Errorf("carriage cannot be a negative amount")
	}
	if !t.HaveCarriageFee {
		t.CarriageFee = 0
	}
	if !t.HaveFreeAbove {
		t.FreeAbove = 0
	}
	if t.FreeAbove < 0 {
		return fmt.Errorf("a free-carriage threshold cannot be negative")
	}
	if !t.HaveCreditDays {
		t.CreditDays = 0
	}
	if t.CreditDays < 0 || t.CreditDays > 365 {
		return fmt.Errorf("%d days of credit is not a term this tool will hold", t.CreditDays)
	}
	if !t.HaveMinOrder {
		t.MinOrder = 0
	}
	if t.MinOrder < 0 {
		return fmt.Errorf("a minimum order cannot be a negative amount")
	}
	return nil
}

// Supplier is one source the shop buys from.
//
// The name, the number and the place of somebody's suppliers are details about
// the people who work there, and the prices they give are commercially
// sensitive to both sides. They are held in the local data file and nowhere
// else: no account, no directory, no outbound call, and never in a log line or
// an exported file name.
type Supplier struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Phone string `json:"phone"`
	Place string `json:"place"`
	Notes string `json:"notes"`
	Terms Terms  `json:"terms"`
}

// Validate tidies and checks a supplier record.
func (s *Supplier) Validate() error {
	s.ID = strings.TrimSpace(s.ID)
	s.Name = strings.TrimSpace(s.Name)
	s.Kind = strings.TrimSpace(s.Kind)
	s.Phone = strings.TrimSpace(s.Phone)
	s.Place = strings.TrimSpace(s.Place)
	s.Notes = strings.TrimSpace(s.Notes)
	if s.Name == "" {
		return fmt.Errorf("a supplier needs a name")
	}
	if s.Kind == "" {
		s.Kind = "other"
	}
	known := false
	for _, kind := range SupplierKinds() {
		if kind == s.Kind {
			known = true
		}
	}
	if !known {
		return fmt.Errorf("%q is not a kind of supplier this tool knows", s.Kind)
	}
	return s.Terms.Validate()
}

// SKU is one thing the shop buys, in the unit the shop counts it in. The unit
// is the owner's own: packets, kilogrammes, cases, bottles. Nothing converts it
// except a pack size a supplier actually stated.
type SKU struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Spec  string `json:"spec"`
	Unit  string `json:"unit"`
	Notes string `json:"notes"`
}

// Validate tidies and checks an SKU.
func (s *SKU) Validate() error {
	s.Code = strings.TrimSpace(s.Code)
	s.Name = strings.TrimSpace(s.Name)
	s.Spec = strings.TrimSpace(s.Spec)
	s.Unit = strings.ToLower(strings.TrimSpace(s.Unit))
	s.Notes = strings.TrimSpace(s.Notes)
	if s.Code == "" {
		return fmt.Errorf("every item needs a code of your own — the one you write on the order")
	}
	if strings.ContainsAny(s.Code, "\n\r\t,") {
		return fmt.Errorf("an item code cannot contain a comma, a tab or a line break: %q", s.Code)
	}
	if s.Name == "" {
		return fmt.Errorf("item %s has no name", s.Code)
	}
	if s.Unit == "" {
		return fmt.Errorf("item %s has no unit — say what one of them is: packet, kg, case, bottle", s.Code)
	}
	return nil
}

// Describe renders the SKU for a heading.
func (s SKU) Describe() string {
	out := s.Name
	if s.Spec != "" {
		out += " · " + s.Spec
	}
	return out
}

// Scheme is a free-goods offer, stated in the unit the price is quoted in:
// buy Buy, get Free free, provided the order is at least MinQty.
//
// Free goods are the term most often left out of a comparison and the one that
// moves the effective price furthest. Ten cases plus one free is eleven cases
// for the price of ten, which is a shade over nine per cent off — more than
// most trade discounts on the same sheet.
type Scheme struct {
	Buy    Qty    `json:"buy"`
	Free   Qty    `json:"free"`
	MinQty Qty    `json:"minQty"`
	Note   string `json:"note"`
}

// Offered reports whether there is a scheme here at all.
func (s Scheme) Offered() bool { return s.Buy > 0 && s.Free > 0 }

// Describe renders the scheme in the words a supplier would use.
func (s Scheme) Describe(unit string) string {
	if !s.Offered() {
		return ""
	}
	out := fmt.Sprintf("buy %s get %s free", s.Buy.Decimal(), s.Free.Decimal())
	if s.MinQty > 0 {
		out += fmt.Sprintf(", on orders of %s %s or more", s.MinQty.Decimal(), plural(unit, s.MinQty))
	}
	return out
}

// Validate checks a scheme.
func (s *Scheme) Validate() error {
	s.Note = strings.TrimSpace(s.Note)
	if s.Buy < 0 || s.Free < 0 || s.MinQty < 0 {
		return fmt.Errorf("a scheme cannot have a negative quantity in it")
	}
	if s.Free > 0 && s.Buy == 0 {
		return fmt.Errorf("a free-goods scheme needs the quantity you have to buy to earn it")
	}
	if s.Buy > 0 && s.Free == 0 {
		// Half a scheme is no scheme; clear it rather than carry a trap.
		s.Buy, s.MinQty = 0, 0
	}
	return nil
}

// PriceEntry is one supplier's standing price for one SKU: the rate, the unit
// it is quoted in, what that unit holds, the tax footing it is quoted on, any
// trade discount and any free-goods scheme.
//
// It is a standing price, not a quotation against an enquiry: it holds until
// the supplier changes it. QuotedOn says when it was last taken down, so a
// price nobody has refreshed for two months can be seen for what it is.
type PriceEntry struct {
	SupplierID string `json:"supplierId"`
	SKUCode    string `json:"skuCode"`

	Price      Minor  `json:"price"`
	PricedUnit string `json:"pricedUnit"`
	PackUnits  Qty    `json:"packUnits"`

	TaxMode     string `json:"taxMode"`
	TaxBps      int    `json:"taxBps"`
	DiscountBps int    `json:"discountBps"`

	Scheme   Scheme `json:"scheme"`
	QuotedOn Date   `json:"quotedOn"`
	Note     string `json:"note"`
}

// Key identifies the entry: one standing price per supplier per SKU.
func (p PriceEntry) Key() string { return p.SupplierID + "\n" + p.SKUCode }

// Validate tidies and checks a price entry against the SKU it prices.
func (p *PriceEntry) Validate(sku SKU) error {
	p.SupplierID = strings.TrimSpace(p.SupplierID)
	p.SKUCode = strings.TrimSpace(p.SKUCode)
	p.PricedUnit = strings.ToLower(strings.TrimSpace(p.PricedUnit))
	p.Note = strings.TrimSpace(p.Note)

	if p.SupplierID == "" {
		return fmt.Errorf("a price has to belong to a supplier")
	}
	if p.SKUCode == "" {
		return fmt.Errorf("a price has to be against an item")
	}
	if p.Price <= 0 {
		return fmt.Errorf("%s: a price of nought is not a price — leave the line out instead", p.SKUCode)
	}
	if p.PricedUnit == "" {
		p.PricedUnit = sku.Unit
	}
	if p.PricedUnit == sku.Unit {
		// Priced in the unit you count in: there is nothing to convert, and a
		// pack size here would only invite a double conversion.
		p.PackUnits = 0
	}
	if p.PackUnits < 0 {
		return fmt.Errorf("%s: a pack cannot hold a negative quantity", p.SKUCode)
	}

	switch strings.TrimSpace(p.TaxMode) {
	case "":
		p.TaxMode = TaxUnstated
	case TaxExclusive, TaxInclusive, TaxUnstated:
	default:
		return fmt.Errorf("%s: %q is not a tax footing — use before tax, inclusive of tax, or not stated", p.SKUCode, p.TaxMode)
	}
	if p.TaxMode == TaxUnstated {
		p.TaxBps = TaxNotStated
	}
	if p.TaxBps < TaxNotStated || p.TaxBps > 10000 {
		return fmt.Errorf("%s: %d basis points is not a tax rate this tool will use", p.SKUCode, p.TaxBps)
	}
	if p.DiscountBps < 0 || p.DiscountBps >= 10000 {
		return fmt.Errorf("%s: a trade discount of %s is not one this tool will use", p.SKUCode, bpsText(p.DiscountBps))
	}
	return p.Scheme.Validate()
}

// BuyLine is one item on this week's list, in the quantity the shop needs.
type BuyLine struct {
	SKUCode string `json:"skuCode"`
	Need    Qty    `json:"need"`
	Note    string `json:"note"`
}

// BuyList is one week's buying: what the shop needs, before it is routed to
// anybody. The list is the owner's; the routing is what this tool works out.
type BuyList struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	WeekOf Date      `json:"weekOf"`
	Lines  []BuyLine `json:"lines"`
	Note   string    `json:"note"`
}

// Validate tidies and checks a buy-list.
func (b *BuyList) Validate(skuOf func(string) (SKU, bool)) error {
	b.ID = strings.TrimSpace(b.ID)
	b.Name = strings.TrimSpace(b.Name)
	b.Note = strings.TrimSpace(b.Note)
	if b.Name == "" {
		return fmt.Errorf("a buy-list needs a name — the week it is for will do")
	}
	if b.WeekOf.Zero() {
		b.WeekOf = Today()
	}
	seen := map[string]bool{}
	out := make([]BuyLine, 0, len(b.Lines))
	for _, line := range b.Lines {
		line.SKUCode = strings.TrimSpace(line.SKUCode)
		line.Note = strings.TrimSpace(line.Note)
		if line.SKUCode == "" {
			continue
		}
		if _, ok := skuOf(line.SKUCode); !ok {
			return fmt.Errorf("%q is not an item on your list", line.SKUCode)
		}
		if seen[line.SKUCode] {
			return fmt.Errorf("%s is on the list twice — put the whole week's quantity on one line", line.SKUCode)
		}
		if line.Need <= 0 {
			return fmt.Errorf("%s has no quantity on the list", line.SKUCode)
		}
		seen[line.SKUCode] = true
		out = append(out, line)
	}
	b.Lines = out
	return nil
}

// bpsText renders basis points as a percentage the way a supplier writes it.
// No float anywhere: 1250 basis points is 12.5%, not 12.499999%.
func bpsText(bps int) string {
	sign := ""
	if bps < 0 {
		sign, bps = "-", -bps
	}
	whole, frac := bps/100, bps%100
	switch {
	case frac == 0:
		return fmt.Sprintf("%s%d%%", sign, whole)
	case frac%10 == 0:
		return fmt.Sprintf("%s%d.%d%%", sign, whole, frac/10)
	}
	return fmt.Sprintf("%s%d.%02d%%", sign, whole, frac)
}

// plural puts a unit in the plural when the quantity calls for it. Units here
// are the owner's own words, so this is deliberately crude: an "s" unless the
// word already ends in one.
func plural(unit string, qty Qty) string {
	if qty == 1000 || unit == "" || strings.HasSuffix(unit, "s") {
		return unit
	}
	return unit + "s"
}

// count renders a whole number with a noun, for sentences.
func count(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
