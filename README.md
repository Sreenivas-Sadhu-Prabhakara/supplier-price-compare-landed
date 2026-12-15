# Supplier Price Compare (Landed)

Keep every supplier's **standing price** for every staple the shop buys, see what each one actually costs once the scheme, the free goods, the pack size, the tax footing and the delivery charge are counted, and build **this week's buy-list** from the result — two ways, because routing each item to its cheapest source is not always the cheaper order.

"Buy 10 get 1 free" means you pay for ten and receive eleven: ₹10.00 a packet is ₹9.09 landed, and it beats ₹9.80 flat. A case at ₹240 is cheap or dear depending on whether it holds twenty-four packets or twenty, and nobody wrote it down. A ₹200 delivery charge is nothing on a full order and everything on a quarter of one. No owner holds five price lists in their head with all of that in them, so they buy from habit and overpay on staples every week.

This tool works it out, shows every step of every figure, and **refuses to compare prices that cannot be reconciled** rather than guessing at the difference.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. **It sends nothing.**

## What it does

- **A standing price book, not a quotation file.** One price per supplier per item, held as they quote it — per case if they quote per case — with the unit, the pack size, the tax footing, the trade discount and the scheme. Prices carry the date you took them down, and one nobody has refreshed is flagged with its age.
- **Order-level terms where they belong.** Carriage, credit days, minimum order and free-delivery threshold sit on the **supplier**, not on each price, because they are charged once an order. That is exactly why a split buy-list can cost more than one big one, and the tool can only see it if the model is right.
- **Free goods folded into the landed unit price.** With the arithmetic done properly: you pay for fewer than you receive, the part that does not fill another bundle earns nothing, a minimum means a minimum, and over-supply is reported rather than hidden.
- **A flat refusal to compare the unreconcilable.** A case with no stated size, a tax-inclusive rate with no rate named, a supplier whose carriage is anybody's guess, a different currency. The mismatch is named, the line is kept out of the recommendation, and the fix is stated.
- **Both award shapes, with their assumptions.** Cheapest source per item (split across suppliers) and cheapest whole list from one supplier. A split that drops a supplier below their own minimum order is reported as **not placeable** and is never called the cheaper option.
- **"Not quoted" is not "expensive".** A supplier with no price for an item is silent, and every line says how much of the comparison was actually a comparison.

### What a comparison looks like

```
Compared before tax, delivered to the shop with carriage counted once per supplier,
free goods folded into the unit price, in INR, credit days listed but NOT priced,
as at 2026-12-15.

                   Anand Distributors   Bharath Cash & Carry   GrowSari App      Krishna Traders
                   carriage ₹200/order  carriage ₹450/order    carriage in rate  NOT COMPARABLE
                   14 days, not priced  cash on delivery       7 days            carriage basis
                                                                                 never stated

PG80  240 packets  ₹9.80 / packet       ₹9.09 / packet         NOT COMPARABLE    NOT COMPARABLE
                   ₹2,352.00            ₹2,181.82              priced per carton
                                        10 cases → 11 free-    and nobody said
                                        goods in; 24 packets   how many packets
                                        over the week's need   one carton holds
                   2 prices of 4 compared · not comparable: GrowSari App, Krishna Traders

ATTA     50 kg     ₹40.00 / kg          ₹41.00 / kg            NOT COMPARABLE    NOT COMPARABLE
                   ₹2,000.00            ₹2,050.00              the price does not
                                                               say whether it is
                                                               before tax or not

OIL   20 litres    ₹150.00 / litre      ₹145.00 / litre        NOT QUOTED        NOT COMPARABLE
                   ₹3,000.00            ₹2,900.00

Goods              ₹7,352.00            ₹7,131.82              no total          no total
Carriage             ₹200.00              ₹450.00
TOTAL              ₹7,552.00            ₹7,581.82

Split, item by item  ₹7,731.82   biscuits and oil from Bharath, atta from Anand
One supplier         ₹7,552.00   everything from Anand  ← ₹179.82 cheaper

The split wins ₹270.18 on the goods and gives back ₹450.00 in carriage,
because 2 suppliers each charge their own.

Krishna Traders is NOT in the comparison: nobody has said whether their rates
include carriage or whether you fetch it. They quote the lowest number on the
sheet. That is not a finding that they are cheap, and it is not a finding that
they are dear — it is a gap, and it is a fixable one.
```

Note what the biscuits do: Bharath's ₹240.00 a case of twenty-four is ₹10.00 a packet, **dearer** than Anand's ₹9.80, and with the scheme it lands at ₹9.09. And it still is not enough to make the split the better order.

## Who it's for

Kirana and sari-sari owners and small self-service grocers in **India** and the **Philippines** who buy the same staples from several sources — a local distributor, a cash-and-carry, a wholesale market, a B2B app — and who lose money two ways: by comparing list prices that were never on the same footing, and by never finding out that the free goods on a dearer sheet beat the discount on a cheaper one.

Companion tool, which this one deliberately does not duplicate:

| For | Use |
| --- | --- |
| A **one-off** enquiry for a job: send a materials list to several dealers and compare what comes back | [QuoteBlast — multi-dealer material RFQ](https://sreenivas-sadhu-prabhakara.github.io/quoteblast-multi-dealer-material-rfq/) |

QuoteBlast compares **quotations against an enquiry**, with validity dates and a prepare-and-send flow. This tool owns the **standing price list and the weekly buy-list**. Both share the same discipline — state the basis on every figure, and refuse to compare what cannot be reconciled — and this one does not rebuild QuoteBlast's RFQ flow.

## The rules it implements

There is no statute behind a supplier's price list, and this tool therefore **asserts no tax rate, no scheme, no carriage charge, no credit term and no cost of capital**. Every one of those comes off a price somebody gave you, or a rate you set yourself. What it does implement is arithmetic, and the arithmetic is stated:

| Rule the tool implements | Where it comes from | Where it lives |
| --- | --- | --- |
| Money is held as whole paise or centavos, never as a binary fraction | Arithmetic: ₹9.80 × 240 must be the same figure every time | `internal/pricelist/money.go` |
| Rounding is **half away from zero**, applied once per figure; a total is the sum of the rounded figures above it | Stated here, in the interface and in the docs | `roundMinor` in `money.go` |
| Quantities are whole thousandths of their unit, with the unit always a separate field | Same reason as money | `Qty` in `money.go` |
| Free goods: paying for `p` earns `floor(p ÷ buy) × free`, and the smallest order covering a need of `n` is the smallest `p` whose receipt reaches `n` | Arithmetic; bisection over a step function that never falls | `OrderFor` in `scheme.go` |
| A scheme below its stated minimum earns **nothing** — not a pro-rata share | Stated on the price form and in every derivation | `freeOn` in `scheme.go` |
| Tax is stripped as `inclusive × 10000 ÷ (10000 + rate in basis points)` and added as the inverse | Arithmetic | `LandedFor` in `landed.go` |
| A price inclusive of a tax rate nobody stated is **not** put on a before-tax footing | Guessing a rate is guessing the answer | `LandedFor` |
| A quoted unit that is not the shop's unit needs a **stated** pack size, or the line is refused | A case is a container, not a measurement | `LandedFor` |
| Carriage is charged once an **order** and never spread over a unit price | It is why a split award can lose | `splitAward` in `award.go` |
| A free-carriage threshold is judged on the share a supplier actually wins, not on the whole basket | A quarter of an order does not clear a whole-order threshold | `splitAward` |
| Credit is valued **only** against a rate the owner supplies — simple interest over the days beyond par, on a 365-day year — and never inside a landed figure; **off by default** | Stated in the basis line on every comparison | `creditAdjustment` in `compare.go` |
| Ranking is on the exact rate held as a rational, so a tie is a real tie | A rounded paisa must not decide where the week's money goes | `Cheaper` in `landed.go` |

Nothing in that table is a regulation, and the tool claims none. Tax rates on groceries differ by item and change; the rate is **yours to enter, per price**, exactly as the supplier stated it, and a price that does not state one is refused rather than assumed.

## Install and run

Go 1.25 or later. Standard library only — no dependencies.

```sh
git clone https://github.com/Sreenivas-Sadhu-Prabhakara/supplier-price-compare-landed.git
cd supplier-price-compare-landed
go build .
./supplier-price-compare-landed
```

Then open `http://127.0.0.1:8080`.

| Flag | Default | What it does |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only unless you deliberately change it. |
| `-data` | `./supplier-price-compare-landed-data.json` | Where the price book lives. Point it at a folder that is already backed up, or a pen drive. |

```sh
go test ./...                 # the arithmetic, the refusals, both award shapes
gofmt -l . && go vet ./...
```

## Who can read your price book

**Five suppliers' rates to one shop is commercially sensitive to every one of them.** The data file named by `-data` holds all of it, along with your suppliers' names and places.

- It is written **mode 0600** — readable and writable by the account that runs this tool, and by no other account on the machine.
- Anyone with **administrator or root** on that machine can read it, as they can read any file on it.
- Anyone who can **sign in as you**, or who has your unlocked machine, can read it.
- If you copy it to a shared drive, a backup service or a pen drive, **whoever can read that copy can read every rate in it.** The tool cannot follow it there.
- The tool makes **no outbound network connection of any kind**: no telemetry, no update check, no price feed, no account, no sync.
- Exported file names carry nothing about the shop or its suppliers (`buy-list.csv`, always), and no supplier name or price is ever written to a log line.

That is the whole of the security model. It is stated plainly so it can be relied on.

## Scope and accuracy — what it does NOT do

- **It does not send anything to anybody.** No order, no enquiry, no message. It builds the list; you place the order on your own phone, in your own shop.
- **It knows nothing about stock.** Every award assumes the supplier can actually supply what they list, on the day you need it. That assumption is printed under every total.
- **It asserts no rate of any kind.** Not tax, not carriage, not credit, not a scheme, not a cost of capital. If a figure is in this tool, you or your supplier put it there. Where something was not stated, the tool says "NOT STATED" and keeps the line out of the comparison — it never fills a gap with nought.
- **Credit days are not priced until you give it your own rate.** Until then they are a column, and the basis line says in words that the comparison ignores them.
- **It is not a statutory register and is not tamper-evident.** A price list is a working document: prices are corrected in place as suppliers change them, there is no hash chain, and no claim of one. Do not use it as a purchase ledger or a book of account.
- **It does not convert currencies.** Two prices in different currencies are refused, not converted.
- **It does not sync between devices.** There is no server. The price book is one file on one machine.
- **The landed unit price is per unit received, and the line figure prices the quantity you need at that rate.** What you actually order may be a little more, because schemes come in whole bundles; the order column always shows the paid quantity, the free quantity and any over-supply.
- **It is not advice.** The cheaper figure is a figure. Whether three deliveries on three days suit the shop, whether a supplier's last load was short, whether the cheapest source is worth keeping an account open for — none of that is in here, and all of it matters.

## Part of Open MSME

One of a catalogue of small, free, single-purpose tools for micro and small businesses in India and the Philippines: [all tools](https://sreenivas-sadhu-prabhakara.github.io/openmsme/).

MIT licence. Contributions welcome, particularly worked examples where this tool got a comparison wrong.
