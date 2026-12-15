package pricelist

import (
	"fmt"
	"sort"
	"strings"
)

// The two shapes this week's order can take. They are different questions with
// different answers, and this tool answers both, because which one is cheaper
// turns on things the arithmetic cannot see: whether three deliveries on three
// days suit the shop, whether the cheapest source on one line is worth keeping
// an account open for, whether a small order still earns the scheme.
const (
	ShapeSplit  = "split"
	ShapeSingle = "single"
)

// Pick is one line of the buy-list routed to one supplier, with the order that
// has to be placed to bring it in.
type Pick struct {
	SKUCode      string     `json:"skuCode"`
	Name         string     `json:"name"`
	Unit         string     `json:"unit"`
	SupplierID   string     `json:"supplierId"`
	SupplierName string     `json:"supplierName"`
	Need         Qty        `json:"need"`
	UnitPrice    Minor      `json:"unitPrice"`
	LineCost     Minor      `json:"lineCost"`
	Cash         Minor      `json:"cash"`
	Order        OrderShape `json:"order"`
	PricedUnit   string     `json:"pricedUnit"`
	OverSupply   Qty        `json:"overSupply"`
	Tied         []string   `json:"tied"`
	NotCompared  string     `json:"notCompared"`
}

// Award is one way of placing the week's order, with everything it assumes and
// everything that stops it.
//
// Possible says the arithmetic produced a whole order. Placeable says the
// suppliers in it will actually accept their share — a split that drops one
// supplier below their minimum order is arithmetic, not an order, and this tool
// will not call it the cheaper option.
type Award struct {
	Shape     string `json:"shape"`
	Title     string `json:"title"`
	Possible  bool   `json:"possible"`
	Placeable bool   `json:"placeable"`
	Why       string `json:"why"`

	Picks     []Pick   `json:"picks"`
	Suppliers []string `json:"suppliers"`

	Goods        Minor `json:"goods"`
	Carriage     Minor `json:"carriage"`
	Total        Minor `json:"total"`
	CreditAdj    Minor `json:"creditAdj"`
	Ranked       Minor `json:"ranked"`
	CreditPriced bool  `json:"creditPriced"`

	Assumptions []string `json:"assumptions"`
	Blockers    []string `json:"blockers"`
	Ties        []string `json:"ties"`
	NotCovered  []string `json:"notCovered"`

	RunnerUp     string `json:"runnerUp"`
	RunnerUpGap  Minor  `json:"runnerUpGap"`
	HaveRunnerUp bool   `json:"haveRunnerUp"`
}

// splitAward routes every line to its cheapest comparable source and then counts
// each of those suppliers' carriage — once each, in full, which is the whole
// reason a split buy-list can turn out dearer than one order.
func splitAward(out Comparison, basis Basis, suppliers []Supplier) Award {
	money := basis.Currency.Symbol()
	award := Award{
		Shape:        ShapeSplit,
		Title:        "Cheapest source for every item, split between suppliers",
		Picks:        []Pick{},
		Suppliers:    []string{},
		Assumptions:  []string{},
		Blockers:     []string{},
		Ties:         []string{},
		NotCovered:   []string{},
		CreditPriced: basis.CreditPriced(),
	}

	cellsOf := map[string]Cell{}
	shareOf := map[string]Minor{}
	uncovered := []string{}

	for _, row := range out.Lines {
		if !row.HaveBest {
			uncovered = append(uncovered, row.SKUCode)
			award.NotCovered = append(award.NotCovered, fmt.Sprintf("%s — %s", row.SKUCode, row.NoPrice))
			continue
		}
		pick := Pick{
			SKUCode: row.SKUCode, Name: row.Name, Unit: row.Unit,
			Need: row.Need, Tied: []string{},
		}
		for _, cell := range row.Cells {
			if !cell.Best {
				continue
			}
			name := nameOf(out.Suppliers, cell.SupplierID)
			if pick.SupplierID == "" {
				pick.SupplierID, pick.SupplierName = cell.SupplierID, name
				pick.UnitPrice, pick.LineCost, pick.Cash = cell.UnitPrice, cell.LineCost, cell.Cash
				pick.Order, pick.PricedUnit, pick.OverSupply = cell.Order, cell.PricedUnit, cell.OverSupply
				cellsOf[row.SKUCode] = cell
			} else {
				pick.Tied = append(pick.Tied, name)
			}
		}
		if len(pick.Tied) > 0 {
			award.Ties = append(award.Ties, fmt.Sprintf(
				"%s is a dead heat between %s and %s at %s%s a %s — decide it on something this tool cannot see",
				row.SKUCode, pick.SupplierName, strings.Join(pick.Tied, " and "),
				money, pick.UnitPrice.Decimal(), row.Unit))
		}
		// Say on the pick itself who was not in the running for it, so a line
		// routed on two prices out of five cannot read as the market's verdict.
		notCompared := []string{}
		if len(row.NotQuoted) > 0 {
			notCompared = append(notCompared, "not quoted by "+strings.Join(row.NotQuoted, ", "))
		}
		if len(row.NotComparable) > 0 {
			notCompared = append(notCompared, "not comparable: "+strings.Join(row.NotComparable, ", "))
		}
		pick.NotCompared = strings.Join(notCompared, "; ")

		award.Picks = append(award.Picks, pick)
		award.Goods += pick.LineCost
		shareOf[pick.SupplierID] += pick.LineCost
	}

	if len(uncovered) > 0 {
		award.Possible = false
		award.Why = fmt.Sprintf(
			"This is NOT a whole week's order: nobody has a comparable price for %s. What is below is the best of what you do have, and %s still %s to be sourced.",
			strings.Join(uncovered, ", "), strings.Join(uncovered, ", "), haveHas(len(uncovered)))
	} else if len(award.Picks) > 0 {
		award.Possible = true
	} else {
		award.Why = "There is nothing to route: no line on this list has a comparable price."
	}

	// Carriage, once per supplier who wins anything, judged against that
	// supplier's share of the order and not against the whole basket — a
	// free-delivery threshold the whole basket would clear is not cleared by a
	// quarter of it.
	winners := make([]string, 0, len(shareOf))
	for id := range shareOf {
		winners = append(winners, id)
	}
	sort.Slice(winners, func(i, j int) bool {
		return nameOf(out.Suppliers, winners[i]) < nameOf(out.Suppliers, winners[j])
	})

	charging := 0
	award.Placeable = award.Possible
	for _, id := range winners {
		terms := supplierTerms(suppliers, id)
		name := nameOf(out.Suppliers, id)
		award.Suppliers = append(award.Suppliers, name)

		carriage := Minor(0)
		if basis.DeliveryMode == Delivered && terms.HaveCarriageFee {
			carriage = terms.CarriageFee
			if terms.HaveFreeAbove && shareOf[id] >= terms.FreeAbove {
				carriage = 0
			} else if terms.HaveFreeAbove && carriage > 0 {
				award.Assumptions = append(award.Assumptions, fmt.Sprintf(
					"%s waive carriage above %s%s; their share of a split order is only %s%s, so the %s%s is charged here even though the whole week's order from them would not have been.",
					name, money, terms.FreeAbove.Decimal(), money, shareOf[id].Decimal(), money, carriage.Decimal()))
			}
		}
		if carriage > 0 {
			charging++
		}
		award.Carriage += carriage
		award.CreditAdj += creditAdjustment(shareOf[id]+carriage, terms, basis)

		if terms.HaveMinOrder && shareOf[id] < terms.MinOrder {
			award.Placeable = false
			award.Blockers = append(award.Blockers, fmt.Sprintf(
				"%s will not take this: their share of the split is %s%s and their minimum order is %s%s, short by %s%s. Move another line to them or take the whole list elsewhere.",
				name, money, shareOf[id].Decimal(), money, terms.MinOrder.Decimal(),
				money, (terms.MinOrder-shareOf[id]).Decimal()))
		}
	}
	award.Total = award.Goods + award.Carriage
	award.Ranked = award.Total + award.CreditAdj

	if len(award.Suppliers) > 1 {
		award.Assumptions = append(award.Assumptions, fmt.Sprintf(
			"%s, %s and %s to keep straight every week.",
			count(len(award.Suppliers), "order", "separate orders"),
			count(len(award.Suppliers), "delivery", "deliveries"),
			count(len(award.Suppliers), "payment", "payments")))
	}
	if charging > 1 {
		award.Assumptions = append(award.Assumptions, fmt.Sprintf(
			"Each of the %d suppliers charging carriage charges it once, in full, for their part of the week. A charge quoted for a full order may be the same on a quarter of one — check before you split.", charging))
	}
	if len(award.Picks) > 0 {
		award.Assumptions = append(award.Assumptions,
			"Every supplier here can actually supply what they list, this week. This tool knows nothing about anybody's stock.")
	}
	return award
}

// singleAward names the cheapest supplier who can price the whole list on a
// basis that can be compared and will take the order.
func singleAward(out Comparison, list BuyList, basis Basis) Award {
	money := basis.Currency.Symbol()
	award := Award{
		Shape:        ShapeSingle,
		Title:        "Cheapest whole list from one supplier",
		Picks:        []Pick{},
		Suppliers:    []string{},
		Assumptions:  []string{},
		Blockers:     []string{},
		Ties:         []string{},
		NotCovered:   []string{},
		CreditPriced: basis.CreditPriced(),
	}

	candidates := []SupplierColumn{}
	for _, column := range out.Suppliers {
		if column.Comparable && column.Complete && column.MinOrderMet {
			candidates = append(candidates, column)
			continue
		}
		if column.Comparable && column.Complete && !column.MinOrderMet {
			award.Blockers = append(award.Blockers, fmt.Sprintf(
				"%s price the whole list at %s%s, which is below their minimum order of %s%s — short by %s%s.",
				column.Name, money, column.Goods.Decimal(), money, column.MinOrder.Decimal(),
				money, column.MinOrderShort.Decimal()))
		}
	}
	if len(candidates) == 0 {
		award.Possible = false
		award.Why = whyNoSingleSupplier(out, list)
		return award
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Ranked != candidates[j].Ranked {
			return candidates[i].Ranked < candidates[j].Ranked
		}
		return candidates[i].Name < candidates[j].Name
	})

	winner := candidates[0]
	award.Possible, award.Placeable = true, true
	award.Suppliers = []string{winner.Name}
	award.Goods, award.Carriage = winner.Goods, winner.Carriage
	award.Total, award.CreditAdj, award.Ranked = winner.Total, winner.CreditAdj, winner.Ranked

	for _, row := range out.Lines {
		for _, cell := range row.Cells {
			if cell.SupplierID != winner.SupplierID || cell.Status != Priced {
				continue
			}
			award.Picks = append(award.Picks, Pick{
				SKUCode: row.SKUCode, Name: row.Name, Unit: row.Unit,
				SupplierID: winner.SupplierID, SupplierName: winner.Name,
				Need: row.Need, UnitPrice: cell.UnitPrice, LineCost: cell.LineCost, Cash: cell.Cash,
				Order: cell.Order, PricedUnit: cell.PricedUnit, OverSupply: cell.OverSupply,
				Tied: []string{},
			})
		}
	}

	for _, other := range candidates[1:] {
		if other.Ranked == winner.Ranked {
			award.Ties = append(award.Ties, other.Name)
			continue
		}
		if !award.HaveRunnerUp {
			award.RunnerUp, award.RunnerUpGap, award.HaveRunnerUp = other.Name, other.Ranked-winner.Ranked, true
		}
	}
	if len(award.Ties) > 0 {
		award.Assumptions = append(award.Assumptions, fmt.Sprintf(
			"A dead heat on the total: %s come to exactly the same figure on this basis.",
			strings.Join(append([]string{winner.Name}, award.Ties...), " and ")))
	}
	if award.HaveRunnerUp && int64(award.RunnerUpGap)*200 < int64(winner.Ranked) {
		award.Assumptions = append(award.Assumptions, fmt.Sprintf(
			"%s is only %s%s behind, under half a per cent of the week. That is inside the error of anybody's stock count — it is not a reason to move the order.",
			award.RunnerUp, money, award.RunnerUpGap.Decimal()))
	}
	if winner.CarriageWaived {
		award.Assumptions = append(award.Assumptions, "Carriage is waived because the whole list from one supplier clears their free-delivery threshold. Split the order and it may not.")
	}
	award.Assumptions = append(award.Assumptions,
		"One order, one delivery, one account, one person to chase when something is short.")
	if basis.DeliveryMode == Collected {
		award.Assumptions = append(award.Assumptions, "Goods-only basis: what the trip to fetch it costs you is not in this figure.")
	}
	return award
}

// whyNoSingleSupplier explains an empty single-supplier award supplier by
// supplier, rather than leaving a blank panel to be read as "nobody is cheap".
func whyNoSingleSupplier(out Comparison, list BuyList) string {
	if len(out.Suppliers) == 0 {
		return "There are no suppliers on the book."
	}
	if len(list.Lines) == 0 {
		return "There is nothing on this buy-list."
	}
	parts := []string{}
	for _, column := range out.Suppliers {
		switch {
		case !column.Comparable:
			reason := "their prices cannot be put on this basis"
			if len(column.Reasons) > 0 {
				reason = column.Reasons[0]
			}
			parts = append(parts, fmt.Sprintf("%s — %s", column.Name, reason))
		case !column.Complete:
			parts = append(parts, fmt.Sprintf("%s price %d of the %d lines and leave %s out",
				column.Name, column.LinesPriced, len(list.Lines), strings.Join(column.MissingCodes, ", ")))
		case !column.MinOrderMet:
			parts = append(parts, fmt.Sprintf("%s are under their own minimum order by %s%s",
				column.Name, out.Basis.Currency.Symbol(), column.MinOrderShort.Decimal()))
		}
	}
	return "No single supplier can price the whole list on a comparable basis and take the order: " + strings.Join(parts, "; ") + "."
}

// Contrast sets the two shapes side by side. It is not a verdict: both are
// legitimate orders, and the difference between them is often smaller than the
// things this tool cannot weigh.
type Contrast struct {
	Have        bool   `json:"have"`
	Cheaper     string `json:"cheaper"` // split | single | level | blocked
	Difference  Minor  `json:"difference"`
	GoodsGap    Minor  `json:"goodsGap"`
	CarriageGap Minor  `json:"carriageGap"`
	Text        string `json:"text"`
	Carriage    string `json:"carriageNote"`
	Credit      string `json:"creditNote"`
}

// contrastAwards compares the two shapes in words and names where the
// difference comes from — the goods or the carriage.
func contrastAwards(split, single Award, currency Currency) Contrast {
	money := currency.Symbol()
	if !split.Possible || !single.Possible {
		return Contrast{}
	}
	out := Contrast{
		Have:        true,
		GoodsGap:    single.Goods - split.Goods,
		CarriageGap: split.Carriage - single.Carriage,
	}
	switch {
	case !split.Placeable:
		out.Cheaper = "blocked"
		out.Text = fmt.Sprintf(
			"The split comes to %s%s against %s%s from one supplier, but it CANNOT BE PLACED as it stands — see what blocks it below. Do not read the smaller figure as the cheaper order.",
			money, split.Ranked.Decimal(), money, single.Ranked.Decimal())
	case split.Ranked < single.Ranked:
		out.Cheaper, out.Difference = ShapeSplit, single.Ranked-split.Ranked
		out.Text = fmt.Sprintf("Splitting the week across %s comes to %s%s less than the cheapest single supplier, %s.",
			count(len(split.Suppliers), "supplier", "suppliers"), money, out.Difference.Decimal(), single.Suppliers[0])
	case single.Ranked < split.Ranked:
		out.Cheaper, out.Difference = ShapeSingle, split.Ranked-single.Ranked
		out.Text = fmt.Sprintf("Taking the whole list from %s comes to %s%s LESS than routing each item to its cheapest source, even though %s do not have the best price on every line.",
			single.Suppliers[0], money, out.Difference.Decimal(), single.Suppliers[0])
	default:
		out.Cheaper = "level"
		out.Text = fmt.Sprintf("Splitting the week and taking it all from %s come to exactly the same figure on this basis.", single.Suppliers[0])
	}
	switch {
	case out.CarriageGap > 0:
		out.Carriage = fmt.Sprintf("The split wins %s%s on the goods and gives back %s%s in carriage, because %s each charge their own.",
			money, out.GoodsGap.Decimal(), money, out.CarriageGap.Decimal(),
			count(len(split.Suppliers), "supplier", "suppliers"))
	case out.CarriageGap < 0:
		out.Carriage = fmt.Sprintf("The split carries %s%s less carriage than one big order does.", money, (-out.CarriageGap).Decimal())
	}
	if split.CreditPriced && (split.CreditAdj != 0 || single.CreditAdj != 0) {
		out.Credit = fmt.Sprintf("Credit is valued at %s%s on the split and %s%s on the single order, on your own rate, and shown as its own line in each.",
			money, (-split.CreditAdj).Decimal(), money, (-single.CreditAdj).Decimal())
	}
	return out
}
