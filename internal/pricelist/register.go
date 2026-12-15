package pricelist

import (
	"fmt"
	"sort"
	"strings"
)

// Shop is who is doing the buying. It is here so the buy-list the owner prints
// says whose it is, and for nothing else.
type Shop struct {
	Name  string `json:"name"`
	Place string `json:"place"`
	Note  string `json:"note"`
}

// Book is everything this tool holds: the shop, the basis comparisons are
// struck on, the suppliers and their terms, the items, each supplier's standing
// price for each item, and the weekly buy-lists.
//
// It is NOT a statutory register and this tool does not pretend otherwise: a
// price list is a working document, prices are corrected in place as suppliers
// change them, and there is no hash chain, no append-only rule and no claim of
// being tamper-evident anywhere in it. What it is is commercially sensitive —
// five suppliers' rates to one shop — and it stays on the owner's machine.
type Book struct {
	Shop      Shop         `json:"shop"`
	Basis     Basis        `json:"basis"`
	Suppliers []Supplier   `json:"suppliers"`
	SKUs      []SKU        `json:"skus"`
	Prices    []PriceEntry `json:"prices"`
	BuyLists  []BuyList    `json:"buyLists"`
	NextID    int          `json:"nextId"`
}

// New starts an empty book on the default basis.
func New() *Book {
	return &Book{
		Basis:     DefaultBasis(INR),
		Suppliers: []Supplier{},
		SKUs:      []SKU{},
		Prices:    []PriceEntry{},
		BuyLists:  []BuyList{},
		NextID:    1,
	}
}

// Normalise fills in anything a hand-edited or older data file left out, and
// drops prices whose supplier or item has gone. It never invents a price.
func (b *Book) Normalise() {
	if b.Suppliers == nil {
		b.Suppliers = []Supplier{}
	}
	if b.SKUs == nil {
		b.SKUs = []SKU{}
	}
	if b.Prices == nil {
		b.Prices = []PriceEntry{}
	}
	if b.BuyLists == nil {
		b.BuyLists = []BuyList{}
	}
	if b.NextID < 1 {
		b.NextID = 1
	}
	if err := b.Basis.Validate(); err != nil {
		b.Basis = DefaultBasis(INR)
	}
	for i := range b.Suppliers {
		if b.Suppliers[i].Terms.Currency == "" {
			b.Suppliers[i].Terms.Currency = b.Basis.Currency
		}
		_ = b.Suppliers[i].Terms.Validate()
	}

	known := map[string]bool{}
	for _, supplier := range b.Suppliers {
		known[supplier.ID] = true
	}
	items := map[string]bool{}
	for _, sku := range b.SKUs {
		items[sku.Code] = true
	}
	kept := b.Prices[:0]
	for _, price := range b.Prices {
		if known[price.SupplierID] && items[price.SKUCode] {
			kept = append(kept, price)
		}
	}
	b.Prices = kept

	for i := range b.BuyLists {
		lines := b.BuyLists[i].Lines[:0]
		for _, line := range b.BuyLists[i].Lines {
			if items[line.SKUCode] && line.Need > 0 {
				lines = append(lines, line)
			}
		}
		b.BuyLists[i].Lines = lines
	}
	b.sortAll()
}

func (b *Book) sortAll() {
	sort.SliceStable(b.Suppliers, func(i, j int) bool { return b.Suppliers[i].Name < b.Suppliers[j].Name })
	sort.SliceStable(b.SKUs, func(i, j int) bool { return b.SKUs[i].Code < b.SKUs[j].Code })
	sort.SliceStable(b.Prices, func(i, j int) bool { return b.Prices[i].Key() < b.Prices[j].Key() })
	sort.SliceStable(b.BuyLists, func(i, j int) bool {
		if !b.BuyLists[i].WeekOf.Equal(b.BuyLists[j].WeekOf) {
			return b.BuyLists[j].WeekOf.Before(b.BuyLists[i].WeekOf)
		}
		return b.BuyLists[i].Name < b.BuyLists[j].Name
	})
}

func (b *Book) nextID(prefix string) string {
	id := fmt.Sprintf("%s%d", prefix, b.NextID)
	b.NextID++
	return id
}

// SupplierOf finds a supplier by id.
func (b *Book) SupplierOf(id string) (Supplier, bool) {
	for _, supplier := range b.Suppliers {
		if supplier.ID == id {
			return supplier, true
		}
	}
	return Supplier{}, false
}

// SKUOf finds an item by code.
func (b *Book) SKUOf(code string) (SKU, bool) {
	for _, sku := range b.SKUs {
		if sku.Code == code {
			return sku, true
		}
	}
	return SKU{}, false
}

// BuyListOf finds a buy-list by id.
func (b *Book) BuyListOf(id string) (BuyList, bool) {
	for _, list := range b.BuyLists {
		if list.ID == id {
			return list, true
		}
	}
	return BuyList{}, false
}

// PutSupplier adds or updates a supplier.
func (b *Book) PutSupplier(in Supplier) (Supplier, error) {
	if in.Terms.Currency == "" {
		in.Terms.Currency = b.Basis.Currency
	}
	if err := in.Validate(); err != nil {
		return Supplier{}, err
	}
	for _, other := range b.Suppliers {
		if other.ID != in.ID && strings.EqualFold(other.Name, in.Name) {
			return Supplier{}, fmt.Errorf("%s is already on the book", other.Name)
		}
	}
	if in.ID == "" {
		in.ID = b.nextID("s")
		b.Suppliers = append(b.Suppliers, in)
		b.sortAll()
		return in, nil
	}
	for i := range b.Suppliers {
		if b.Suppliers[i].ID == in.ID {
			b.Suppliers[i] = in
			b.sortAll()
			return in, nil
		}
	}
	return Supplier{}, fmt.Errorf("no supplier with id %q is on the book", in.ID)
}

// RemoveSupplier takes a supplier off the book, and their prices with them.
// Their prices are not kept orphaned: a price with nobody behind it would show
// up in a comparison with no terms, which is exactly the silent gap this tool
// exists to close.
func (b *Book) RemoveSupplier(id string) (int, error) {
	found := false
	kept := b.Suppliers[:0]
	for _, supplier := range b.Suppliers {
		if supplier.ID == id {
			found = true
			continue
		}
		kept = append(kept, supplier)
	}
	if !found {
		return 0, fmt.Errorf("no supplier with id %q is on the book", id)
	}
	b.Suppliers = kept
	dropped := 0
	keptPrices := b.Prices[:0]
	for _, price := range b.Prices {
		if price.SupplierID == id {
			dropped++
			continue
		}
		keptPrices = append(keptPrices, price)
	}
	b.Prices = keptPrices
	return dropped, nil
}

// PutSKU adds or updates an item, returning a warning string where the edit was
// accepted but changes the meaning of prices already on the book. The code is
// the key: changing it is adding a new item, because every price on the book
// points at the old one.
func (b *Book) PutSKU(in SKU) (SKU, string, error) {
	if err := in.Validate(); err != nil {
		return SKU{}, "", err
	}
	for i := range b.SKUs {
		if b.SKUs[i].Code != in.Code {
			continue
		}
		previous := b.SKUs[i]
		b.SKUs[i] = in
		b.sortAll()
		if previous.Unit != in.Unit {
			// The unit every price on this item was entered against has just
			// changed under them. The edit is saved — refusing it would be
			// worse — but it is reported, because silently reinterpreting
			// forty rates as "per kg" when they were "per bag" is the quiet
			// kind of wrong this tool exists to stop.
			return in, fmt.Sprintf(
				"Saved — but the unit changed from %q to %q. Every price on %s was entered per %s and now reads per %s. Check them before you compare anything.",
				previous.Unit, in.Unit, in.Code, previous.Unit, in.Unit), nil
		}
		return in, "", nil
	}
	b.SKUs = append(b.SKUs, in)
	b.sortAll()
	return in, "", nil
}

// RemoveSKU takes an item off the list, and its prices and buy-list lines with
// it.
func (b *Book) RemoveSKU(code string) (int, error) {
	found := false
	kept := b.SKUs[:0]
	for _, sku := range b.SKUs {
		if sku.Code == code {
			found = true
			continue
		}
		kept = append(kept, sku)
	}
	if !found {
		return 0, fmt.Errorf("%q is not an item on your list", code)
	}
	b.SKUs = kept
	dropped := 0
	keptPrices := b.Prices[:0]
	for _, price := range b.Prices {
		if price.SKUCode == code {
			dropped++
			continue
		}
		keptPrices = append(keptPrices, price)
	}
	b.Prices = keptPrices
	for i := range b.BuyLists {
		lines := b.BuyLists[i].Lines[:0]
		for _, line := range b.BuyLists[i].Lines {
			if line.SKUCode != code {
				lines = append(lines, line)
			}
		}
		b.BuyLists[i].Lines = lines
	}
	return dropped, nil
}

// PutPrice adds or updates one supplier's standing price for one item.
func (b *Book) PutPrice(in PriceEntry) (PriceEntry, error) {
	sku, ok := b.SKUOf(in.SKUCode)
	if !ok {
		return PriceEntry{}, fmt.Errorf("%q is not an item on your list — add the item first", in.SKUCode)
	}
	if _, ok := b.SupplierOf(in.SupplierID); !ok {
		return PriceEntry{}, fmt.Errorf("no supplier with id %q is on the book", in.SupplierID)
	}
	if err := in.Validate(sku); err != nil {
		return PriceEntry{}, err
	}
	for i := range b.Prices {
		if b.Prices[i].Key() == in.Key() {
			b.Prices[i] = in
			return in, nil
		}
	}
	b.Prices = append(b.Prices, in)
	b.sortAll()
	return in, nil
}

// RemovePrice takes one standing price off the book.
func (b *Book) RemovePrice(supplierID, skuCode string) error {
	key := supplierID + "\n" + skuCode
	kept := b.Prices[:0]
	found := false
	for _, price := range b.Prices {
		if price.Key() == key {
			found = true
			continue
		}
		kept = append(kept, price)
	}
	if !found {
		return fmt.Errorf("there is no price on the book for that supplier and item")
	}
	b.Prices = kept
	return nil
}

// PriceFor finds one standing price.
func (b *Book) PriceFor(supplierID, skuCode string) (PriceEntry, bool) {
	for _, price := range b.Prices {
		if price.SupplierID == supplierID && price.SKUCode == skuCode {
			return price, true
		}
	}
	return PriceEntry{}, false
}

// PutBuyList adds or updates a week's list.
func (b *Book) PutBuyList(in BuyList) (BuyList, error) {
	if err := in.Validate(b.SKUOf); err != nil {
		return BuyList{}, err
	}
	if in.ID == "" {
		in.ID = b.nextID("w")
		b.BuyLists = append(b.BuyLists, in)
		b.sortAll()
		return in, nil
	}
	for i := range b.BuyLists {
		if b.BuyLists[i].ID == in.ID {
			b.BuyLists[i] = in
			b.sortAll()
			return in, nil
		}
	}
	return BuyList{}, fmt.Errorf("no buy-list with id %q is on the book", in.ID)
}

// RemoveBuyList takes a week's list off the book.
func (b *Book) RemoveBuyList(id string) error {
	kept := b.BuyLists[:0]
	found := false
	for _, list := range b.BuyLists {
		if list.ID == id {
			found = true
			continue
		}
		kept = append(kept, list)
	}
	if !found {
		return fmt.Errorf("no buy-list with id %q is on the book", id)
	}
	b.BuyLists = kept
	return nil
}

// Compare answers one week's list on the basis given, or on the book's own
// basis when none is given.
func (b *Book) Compare(listID string, basis Basis) (Comparison, error) {
	list, ok := b.BuyListOf(listID)
	if !ok {
		return Comparison{}, fmt.Errorf("no buy-list with id %q is on the book", listID)
	}
	if err := basis.Validate(); err != nil {
		return Comparison{}, err
	}
	return Compare(list, b.SKUs, b.Suppliers, b.Prices, basis), nil
}

// Coverage counts how much of the book is actually filled in, for the plain
// statement the interface puts above everything: four suppliers, twelve items,
// nineteen prices of a possible forty-eight.
type Coverage struct {
	Suppliers int `json:"suppliers"`
	SKUs      int `json:"skus"`
	Prices    int `json:"prices"`
	Possible  int `json:"possible"`
	Missing   int `json:"missing"`
}

// Coverage reports it.
func (b *Book) Coverage() Coverage {
	out := Coverage{
		Suppliers: len(b.Suppliers),
		SKUs:      len(b.SKUs),
		Prices:    len(b.Prices),
		Possible:  len(b.Suppliers) * len(b.SKUs),
	}
	out.Missing = out.Possible - out.Prices
	if out.Missing < 0 {
		out.Missing = 0
	}
	return out
}
