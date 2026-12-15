package pricelist

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// WriteBuyListCSV writes one award shape as the sheet somebody takes to the
// market: what to order, from whom, at what landed price, and — on every single
// line — who was not in the comparison for it.
//
// The last column is not a nicety. A sheet that says "Parle-G, Anand, ₹9.80"
// with no note that two of five suppliers were never compared on it reads as
// the market's verdict, and it is not.
func WriteBuyListCSV(w io.Writer, out Comparison, shape string) error {
	award := out.Split
	if shape == ShapeSingle {
		award = out.Single
	}
	writer := csv.NewWriter(w)

	must := func(record []string) {
		_ = writer.Write(record)
	}
	must([]string{"Open MSME · Supplier Price Compare (Landed) · " + award.Title})
	must([]string{out.BuyListName, "week of " + out.WeekOf.String()})
	must([]string{out.BasisText})
	must([]string{out.CreditNote})
	if !award.Possible {
		must([]string{"NOT A WHOLE ORDER", award.Why})
	}
	if !award.Placeable && award.Possible {
		must([]string{"CANNOT BE PLACED AS IT STANDS", strings.Join(award.Blockers, " ")})
	}
	must([]string{})

	must([]string{
		"Item", "Description", "Need", "Unit", "Supplier",
		"Order (paid)", "Free", "Receive", "Priced unit",
		"Landed per unit", "Line cost", "Over-supply", "Not compared on this line",
	})
	for _, pick := range award.Picks {
		must([]string{
			pick.SKUCode, pick.Name, pick.Need.Decimal(), pick.Unit, pick.SupplierName,
			pick.Order.Paid.Decimal(), pick.Order.Free.Decimal(), pick.Order.Received.Decimal(), pick.PricedUnit,
			pick.UnitPrice.Decimal(), pick.LineCost.Decimal(), pick.OverSupply.Decimal(), pick.NotCompared,
		})
	}
	must([]string{})
	must([]string{"Goods", award.Goods.Decimal()})
	must([]string{"Carriage", award.Carriage.Decimal()})
	must([]string{"Total", award.Total.Decimal()})
	if award.CreditPriced {
		must([]string{"Credit valued (your own rate)", award.CreditAdj.Decimal()})
		must([]string{"Ranked on", award.Ranked.Decimal()})
	} else {
		must([]string{"Credit", "days listed, NOT priced"})
	}
	if len(award.NotCovered) > 0 {
		must([]string{})
		must([]string{"STILL TO BE SOURCED — no comparable price"})
		for _, line := range award.NotCovered {
			must([]string{line})
		}
	}
	if len(award.Blockers) > 0 {
		must([]string{})
		must([]string{"BLOCKED"})
		for _, line := range award.Blockers {
			must([]string{line})
		}
	}
	if len(award.Assumptions) > 0 {
		must([]string{})
		must([]string{"This figure assumes"})
		for _, line := range award.Assumptions {
			must([]string{line})
		}
	}
	if len(out.Excluded) > 0 {
		must([]string{})
		must([]string{"NOT IN THE COMPARISON — this is not a finding that they are dear"})
		for _, excluded := range out.Excluded {
			must([]string{excluded.Name, strings.Join(excluded.Reasons, " ")})
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("could not write the buy-list: %w", err)
	}
	return nil
}
