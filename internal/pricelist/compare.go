package pricelist

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// Cell is one supplier's answer on one line of the buy-list, put on the basis —
// or the reason there is no figure.
//
// HavePrice is the only thing that makes UnitPrice and LineCost mean anything.
// A supplier with no price on the book is NotQuoted, which is silence and not a
// high price; a supplier whose price cannot be reconciled is Unreconcilable,
// which is a mismatch and not a refusal to supply. Neither is nought and
// neither is dropped.
type Cell struct {
	SupplierID string     `json:"supplierId"`
	Status     string     `json:"status"`
	UnitPrice  Minor      `json:"unitPrice"`
	LineCost   Minor      `json:"lineCost"`
	Cash       Minor      `json:"cash"`
	HavePrice  bool       `json:"havePrice"`
	Derivation []string   `json:"derivation"`
	Reason     string     `json:"reason"`
	Order      OrderShape `json:"order"`
	PricedUnit string     `json:"pricedUnit"`
	OverSupply Qty        `json:"overSupply"`
	Age        int        `json:"age"`
	HaveAge    bool       `json:"haveAge"`
	Stale      bool       `json:"stale"`
	Best       bool       `json:"best"`

	unit *big.Rat
}

// LineRow is one item across every supplier.
type LineRow struct {
	SKUCode  string `json:"skuCode"`
	Name     string `json:"name"`
	Spec     string `json:"spec"`
	Unit     string `json:"unit"`
	Need     Qty    `json:"need"`
	NeedText string `json:"needText"`
	Note     string `json:"note"`

	Cells    []Cell `json:"cells"`
	BestUnit Minor  `json:"bestUnit"`
	BestCost Minor  `json:"bestCost"`
	HaveBest bool   `json:"haveBest"`
	BestOf   int    `json:"bestOf"`
	Tied     int    `json:"tied"`

	// Who could not be compared on this line, and why. The buy-list is not
	// honest without it: a comparison between two of five suppliers is a
	// comparison between two of five, and it has to say so.
	NotQuoted     []string `json:"notQuoted"`
	NotComparable []string `json:"notComparable"`
	Coverage      string   `json:"coverage"`
	NoPrice       string   `json:"noPrice"`

	// The gap to the next-cheapest, per unit. A hair's breadth is not a
	// reason to move the week's order to another supplier.
	RunnerUp     string `json:"runnerUp"`
	RunnerUpGap  Minor  `json:"runnerUpGap"`
	HaveRunnerUp bool   `json:"haveRunnerUp"`
}

// SupplierColumn is one supplier's whole side of the buy-list, totalled on the
// basis.
type SupplierColumn struct {
	SupplierID string `json:"supplierId"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Place      string `json:"place"`

	Comparable   bool     `json:"comparable"`
	Reasons      []string `json:"reasons"`
	CarriageText string   `json:"carriageText"`
	TermsText    string   `json:"termsText"`

	CreditDays     int  `json:"creditDays"`
	HaveCreditDays bool `json:"haveCreditDays"`

	LinesPriced         int      `json:"linesPriced"`
	LinesNotQuoted      int      `json:"linesNotQuoted"`
	LinesUnreconcilable int      `json:"linesUnreconcilable"`
	MissingCodes        []string `json:"missingCodes"`
	Complete            bool     `json:"complete"`
	StalePrices         int      `json:"stalePrices"`

	Goods          Minor `json:"goods"`
	Carriage       Minor `json:"carriage"`
	CarriageWaived bool  `json:"carriageWaived"`
	Total          Minor `json:"total"`
	CreditAdj      Minor `json:"creditAdj"`
	Ranked         Minor `json:"ranked"`
	HaveTotal      bool  `json:"haveTotal"`

	MinOrder      Minor  `json:"minOrder"`
	HaveMinOrder  bool   `json:"haveMinOrder"`
	MinOrderMet   bool   `json:"minOrderMet"`
	MinOrderShort Minor  `json:"minOrderShort"`
	TotalCaveat   string `json:"totalCaveat"`
}

// Excluded is a supplier kept out of the comparison, and why. Every supplier on
// the book appears either as a column with figures or here: none is ever
// dropped quietly, and none is ever shown as dear because it is absent.
type Excluded struct {
	SupplierID string   `json:"supplierId"`
	Name       string   `json:"name"`
	Reasons    []string `json:"reasons"`
}

// Comparison is the whole answer for one week's buy-list.
type Comparison struct {
	BuyListID   string `json:"buyListId"`
	BuyListName string `json:"buyListName"`
	WeekOf      Date   `json:"weekOf"`
	Basis       Basis  `json:"basis"`
	BasisText   string `json:"basisText"`
	CreditNote  string `json:"creditNote"`

	Suppliers []SupplierColumn `json:"suppliers"`
	Lines     []LineRow        `json:"lines"`
	Excluded  []Excluded       `json:"excluded"`

	Split    Award    `json:"split"`
	Single   Award    `json:"single"`
	Contrast Contrast `json:"contrast"`

	Warnings     []string `json:"warnings"`
	HaveAnyPrice bool     `json:"haveAnyPrice"`
	NoPriceNote  string   `json:"noPriceNote"`
}

// Compare puts every supplier's standing price for every line of the buy-list
// onto one basis and works out both ways of placing the order.
//
// It is pure: it reads the book and returns the answer, touching nothing. Every
// refusal is a refusal with a reason attached, and nothing missing is ever
// counted as nought.
func Compare(list BuyList, skus []SKU, suppliers []Supplier, entries []PriceEntry, basis Basis) Comparison {
	money := basis.Currency.Symbol()
	out := Comparison{
		BuyListID:   list.ID,
		BuyListName: list.Name,
		WeekOf:      list.WeekOf,
		Basis:       basis,
		BasisText:   basis.Describe(),
		Suppliers:   []SupplierColumn{},
		Lines:       []LineRow{},
		Excluded:    []Excluded{},
		Warnings:    []string{},
	}
	if basis.CreditPriced() {
		out.CreditNote = fmt.Sprintf("Credit is priced at %s a year simple, against %s treated as par, on the delivered total. It is shown as its own line and is never inside a landed price.",
			bpsText(basis.FinanceBps), count(basis.CreditRefDays, "day", "days"))
	} else {
		out.CreditNote = "Credit days are listed and NOT priced. This tool has no cost of money of its own and will not invent one: give it your own rate in Settings and it will value the terms, as a separate line. Until then the comparison ignores credit altogether, and a supplier giving you thirty days is ranked exactly like one wanting cash."
	}

	skuOf := map[string]SKU{}
	for _, sku := range skus {
		skuOf[sku.Code] = sku
	}
	entryOf := map[string]PriceEntry{}
	for _, entry := range entries {
		entryOf[entry.Key()] = entry
	}

	ordered := append([]Supplier{}, suppliers...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })

	// --- one pass over the suppliers, before any line ---------------------
	// Currency and carriage are facts about the supplier, not about an item,
	// so they are settled once. A supplier who fails either is out of the
	// whole comparison with the reason said once and loudly, rather than the
	// same sentence repeated down forty lines.
	columns := make([]SupplierColumn, 0, len(ordered))
	blocked := map[string]string{}
	for _, supplier := range ordered {
		column := SupplierColumn{
			SupplierID:   supplier.ID,
			Name:         supplier.Name,
			Kind:         supplier.Kind,
			Place:        supplier.Place,
			Comparable:   true,
			Reasons:      []string{},
			MissingCodes: []string{},
			CarriageText: CarriageLabel(supplier.Terms.Carriage, supplier.Terms),
			TermsText:    termsText(supplier.Terms, basis),

			CreditDays:     supplier.Terms.CreditDays,
			HaveCreditDays: supplier.Terms.HaveCreditDays,
			MinOrder:       supplier.Terms.MinOrder,
			HaveMinOrder:   supplier.Terms.HaveMinOrder,
			MinOrderMet:    true,
		}
		if supplier.Terms.Currency != basis.Currency {
			column.Comparable = false
			column.Reasons = append(column.Reasons, fmt.Sprintf(
				"prices are in %s and the comparison is in %s; there is no exchange rate in this tool",
				supplier.Terms.Currency, basis.Currency))
		}
		if reason := carriageMismatch(supplier.Terms, basis); reason != "" {
			column.Comparable = false
			column.Reasons = append(column.Reasons, reason)
		}
		if !column.Comparable {
			blocked[supplier.ID] = column.Reasons[0]
		}
		columns = append(columns, column)
	}

	// --- the matrix -------------------------------------------------------
	for _, line := range list.Lines {
		sku := skuOf[line.SKUCode]
		row := LineRow{
			SKUCode:       line.SKUCode,
			Name:          sku.Name,
			Spec:          sku.Spec,
			Unit:          sku.Unit,
			Need:          line.Need,
			NeedText:      line.Need.Decimal() + " " + plural(sku.Unit, line.Need),
			Note:          line.Note,
			Cells:         []Cell{},
			NotQuoted:     []string{},
			NotComparable: []string{},
		}

		for index := range columns {
			column := &columns[index]
			cell := Cell{SupplierID: column.SupplierID, Derivation: []string{}}

			if reason, isBlocked := blocked[column.SupplierID]; isBlocked {
				cell.Status, cell.Reason = Unreconcilable, reason
				row.NotComparable = append(row.NotComparable, column.Name)
				row.Cells = append(row.Cells, cell)
				continue
			}

			entry, found := entryOf[column.SupplierID+"\n"+line.SKUCode]
			if !found {
				cell.Status = NotQuoted
				cell.Reason = "no price on the book for this item from this supplier — ask them for one; it is not a high price, it is no price"
				column.LinesNotQuoted++
				column.MissingCodes = append(column.MissingCodes, line.SKUCode)
				row.NotQuoted = append(row.NotQuoted, column.Name)
				row.Cells = append(row.Cells, cell)
				continue
			}

			landed := LandedFor(entry, sku, supplierTerms(ordered, column.SupplierID), basis, line.Need)
			cell.Status = landed.Status
			cell.UnitPrice, cell.LineCost, cell.Cash = landed.UnitPrice, landed.LineCost, landed.Cash
			cell.HavePrice = landed.HavePrice
			cell.Derivation = landed.Derivation
			cell.Reason = landed.Reason
			cell.Order, cell.PricedUnit, cell.OverSupply = landed.Order, landed.PricedUnit, landed.OverSupply
			cell.Age, cell.HaveAge, cell.Stale = landed.Age, landed.HaveAge, landed.Stale
			cell.unit = landed.Rank()

			switch cell.Status {
			case Priced:
				column.LinesPriced++
				column.Goods += cell.LineCost
				if cell.Stale {
					column.StalePrices++
				}
			case Unreconcilable:
				column.LinesUnreconcilable++
				column.MissingCodes = append(column.MissingCodes, line.SKUCode)
				row.NotComparable = append(row.NotComparable, column.Name)
			}
			row.Cells = append(row.Cells, cell)
		}

		// Cheapest on this line, on the exact rate rather than the rounded
		// one, so a tie is a real tie and not a rounding.
		var best *big.Rat
		for i := range row.Cells {
			cell := row.Cells[i]
			if cell.Status != Priced || cell.unit == nil {
				continue
			}
			row.BestOf++
			if best == nil || cell.unit.Cmp(best) < 0 {
				best = cell.unit
				row.BestUnit, row.BestCost, row.HaveBest = cell.UnitPrice, cell.LineCost, true
			}
		}
		if best != nil {
			var runnerUp *big.Rat
			for i := range row.Cells {
				if row.Cells[i].status(Priced) && row.Cells[i].unit.Cmp(best) == 0 {
					row.Cells[i].Best = true
					row.Tied++
					continue
				}
				if !row.Cells[i].status(Priced) {
					continue
				}
				if runnerUp == nil || row.Cells[i].unit.Cmp(runnerUp) < 0 {
					runnerUp = row.Cells[i].unit
					row.RunnerUp, row.HaveRunnerUp = nameOf(columns, row.Cells[i].SupplierID), true
					row.RunnerUpGap = row.Cells[i].UnitPrice - row.BestUnit
				}
			}
		}
		row.Coverage = coverageText(row, len(columns), money)
		if !row.HaveBest {
			row.NoPrice = noPriceText(row, len(columns))
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s (%s): %s", line.SKUCode, sku.Name, row.NoPrice))
		}
		if row.Tied > 1 {
			row.Tied-- // Tied counts the winner too; report the others
		} else {
			row.Tied = 0
		}
		out.Lines = append(out.Lines, row)
		if row.HaveBest {
			out.HaveAnyPrice = true
		}
	}

	// --- the columns, totalled --------------------------------------------
	for index := range columns {
		column := &columns[index]
		terms := supplierTerms(ordered, column.SupplierID)
		column.Complete = column.Comparable && column.LinesPriced == len(list.Lines) && len(list.Lines) > 0
		column.HaveTotal = column.LinesPriced > 0

		if basis.DeliveryMode == Delivered && terms.HaveCarriageFee {
			column.Carriage = terms.CarriageFee
			if terms.HaveFreeAbove && column.Goods >= terms.FreeAbove {
				column.Carriage, column.CarriageWaived = 0, true
			}
		}
		column.Total = column.Goods + column.Carriage
		if basis.CreditPriced() {
			column.CreditAdj = creditAdjustment(column.Total, terms, basis)
		}
		column.Ranked = column.Total + column.CreditAdj

		if column.HaveMinOrder && column.HaveTotal && column.Goods < column.MinOrder {
			column.MinOrderMet = false
			column.MinOrderShort = column.MinOrder - column.Goods
		}
		column.TotalCaveat = caveatText(*column, len(list.Lines), money)

		if !column.Comparable {
			out.Excluded = append(out.Excluded, Excluded{
				SupplierID: column.SupplierID, Name: column.Name, Reasons: column.Reasons,
			})
		}
		if column.StalePrices > 0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"%s: %s on this list %s more than %s old. A standing price nobody has refreshed is the other way a comparison goes quietly wrong.",
				column.Name, count(column.StalePrices, "price", "prices"),
				isAre(column.StalePrices), count(basis.StaleDays, "day", "days")))
		}
	}
	out.Suppliers = columns

	for _, excluded := range out.Excluded {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%s is NOT in the comparison: %s",
			excluded.Name, excluded.Reasons[0]))
	}
	if !basis.CreditPriced() {
		for _, column := range columns {
			if column.HaveCreditDays && column.CreditDays > 0 {
				out.Warnings = append(out.Warnings, "Credit days differ between these suppliers and are NOT priced in any figure here. Set your own cost of money in Settings if you want them valued.")
				break
			}
		}
	}

	// --- the two award shapes ---------------------------------------------
	out.Split = splitAward(out, basis, ordered)
	out.Single = singleAward(out, list, basis)
	out.Contrast = contrastAwards(out.Split, out.Single, basis.Currency)

	if !out.HaveAnyPrice {
		out.NoPriceNote = noRecommendationText(list, columns, out.Excluded)
	}
	return out
}

// status is a small helper so the best-price loop reads cleanly and never
// dereferences a nil rate.
func (c Cell) status(want string) bool { return c.Status == want && c.unit != nil }

func nameOf(columns []SupplierColumn, id string) string {
	for _, column := range columns {
		if column.SupplierID == id {
			return column.Name
		}
	}
	return id
}

func supplierTerms(suppliers []Supplier, id string) Terms {
	for _, supplier := range suppliers {
		if supplier.ID == id {
			return supplier.Terms
		}
	}
	return Terms{}
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// creditAdjustment values the days a supplier gives you to pay, against the
// owner's own rate and nothing else.
//
// Simple interest on the delivered total, over the days beyond par, on a
// 365-day year. Longer credit is worth money and shortens the ranked figure;
// shorter credit than par lengthens it. The adjustment is never folded into a
// landed price: it sits on its own line, under its own heading, and it only
// exists at all when the owner has set a rate.
func creditAdjustment(total Minor, terms Terms, basis Basis) Minor {
	if !basis.CreditPriced() || !terms.HaveCreditDays {
		return 0
	}
	days := terms.CreditDays - basis.CreditRefDays
	if days == 0 {
		return 0
	}
	value := new(big.Rat).SetInt64(int64(total))
	value.Mul(value, big.NewRat(int64(basis.FinanceBps), 10000))
	value.Mul(value, big.NewRat(int64(days), 365))
	return -roundMinor(value)
}

// coverageText says, on every line, how much of the comparison was actually a
// comparison. "Cheapest of two" is a different claim from "cheapest of five".
func coverageText(row LineRow, total int, money string) string {
	if total == 0 {
		return "no suppliers on the book"
	}
	parts := []string{fmt.Sprintf("%s of %d compared", count(row.BestOf, "price", "prices"), total)}
	if len(row.NotQuoted) > 0 {
		parts = append(parts, "not quoted by "+strings.Join(row.NotQuoted, ", "))
	}
	if len(row.NotComparable) > 0 {
		parts = append(parts, "not comparable: "+strings.Join(row.NotComparable, ", "))
	}
	return strings.Join(parts, " · ")
}

// noPriceText explains an empty line rather than leaving a blank row to be read
// as a cheap one.
func noPriceText(row LineRow, total int) string {
	switch {
	case total == 0:
		return "there are no suppliers on the book at all"
	case len(row.NotQuoted) == total:
		return fmt.Sprintf("NOBODY has a price on the book for this item — all %d suppliers are silent on it, which is not the same as it being dear. Get a price before you order it.", total)
	case len(row.NotComparable) > 0 && len(row.NotQuoted) > 0:
		return fmt.Sprintf("no comparable price: %s %s no price on the book, and %s cannot be put on this basis.",
			strings.Join(row.NotQuoted, ", "), haveHas(len(row.NotQuoted)), strings.Join(row.NotComparable, ", "))
	case len(row.NotComparable) > 0:
		return fmt.Sprintf("there are prices for this item, and none of them can be put on this basis: %s. Fix the mismatch or change the basis — do not order on the strength of a blank row.",
			strings.Join(row.NotComparable, ", "))
	}
	return "no comparable price on this line"
}

func haveHas(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}

// caveatText is the sentence under a supplier's total that says what the total
// is not. A column with four of six lines priced has a smaller total than one
// with six, and that is not a discount.
func caveatText(column SupplierColumn, lines int, money string) string {
	if !column.Comparable {
		return "no total: this supplier is not in the comparison"
	}
	if column.LinesPriced == 0 {
		return "no total: this supplier has no comparable price on any line of this list"
	}
	parts := []string{}
	if column.LinesPriced < lines {
		parts = append(parts, fmt.Sprintf(
			"covers %d of the %d lines only — %s is NOT in this total and the figure is therefore smaller than the week, not cheaper than the week",
			column.LinesPriced, lines, strings.Join(column.MissingCodes, ", ")))
	}
	if column.HaveMinOrder && !column.MinOrderMet {
		parts = append(parts, fmt.Sprintf("below their minimum order of %s%s by %s%s — they will not take this order as it stands",
			money, column.MinOrder.Decimal(), money, column.MinOrderShort.Decimal()))
	}
	if column.CarriageWaived {
		parts = append(parts, "carriage waived: the order is at or above their free-delivery threshold")
	}
	return strings.Join(parts, "; ")
}

// termsText renders the credit and minimum-order terms for the column heading.
func termsText(terms Terms, basis Basis) string {
	parts := []string{}
	switch {
	case !terms.HaveCreditDays:
		parts = append(parts, "credit terms not stated")
	case terms.CreditDays == 0:
		parts = append(parts, "cash on delivery")
	default:
		parts = append(parts, count(terms.CreditDays, "day", "days")+" credit")
	}
	if !basis.CreditPriced() {
		parts = append(parts, "not priced")
	}
	if terms.HaveMinOrder && terms.MinOrder > 0 {
		parts = append(parts, fmt.Sprintf("min order %s%s", terms.Currency.Symbol(), terms.MinOrder.Decimal()))
	}
	if terms.HaveFreeAbove {
		parts = append(parts, fmt.Sprintf("free carriage above %s%s", terms.Currency.Symbol(), terms.FreeAbove.Decimal()))
	}
	return strings.Join(parts, " · ")
}

// noRecommendationText is what the tool says when it has nothing to say. An
// empty buy-list that reads as "nothing to buy" or a price book with no prices
// that reads as "no cheaper source found" is the most expensive bug this tool
// could have, so the empty case is written out in words.
func noRecommendationText(list BuyList, columns []SupplierColumn, excluded []Excluded) string {
	switch {
	case len(list.Lines) == 0:
		return "There is nothing on this buy-list yet, so there is nothing to compare and no recommendation. Add what the shop needs this week."
	case len(columns) == 0:
		return "There are no suppliers on the book, so there is nothing to compare and NO recommendation. This is not a finding that your current source is cheapest — it is an empty price book."
	case len(excluded) == len(columns):
		return "Every supplier on the book is out of this comparison, so there is NO recommendation. The reasons are listed above and each of them is fixable; none of them means a supplier is dear."
	}
	return "No supplier has a comparable price on any line of this list, so there is NO recommendation and no cheapest source. An empty comparison is not a clean bill of health: it means the prices have not been entered, or they cannot be put on one footing. Nothing here says your current source is the cheapest one."
}
