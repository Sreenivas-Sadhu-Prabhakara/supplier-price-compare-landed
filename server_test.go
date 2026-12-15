package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/supplier-price-compare-landed/internal/pricelist"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "book.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui), store
}

func do(t *testing.T, server *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, target, reader)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	return recorder
}

func TestStateStartsEmptyAndSaysSo(t *testing.T) {
	server, _ := newTestServer(t)
	response := do(t, server, http.MethodGet, "/api/state", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status %d", response.Code)
	}
	var state stateResponse
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(state.Suppliers) != 0 || len(state.SKUs) != 0 || len(state.Prices) != 0 {
		t.Error("a fresh book is not empty")
	}
	if state.Coverage.Possible != 0 {
		t.Errorf("coverage %+v on an empty book", state.Coverage)
	}
	if !strings.Contains(state.BasisText, "NOT priced") {
		t.Errorf("the basis does not say credit is unpriced: %q", state.BasisText)
	}
	if len(state.CarriageBases) != 4 {
		t.Errorf("%d carriage bases offered, want 4", len(state.CarriageBases))
	}
	// Every option the interface renders has to carry an explicit value, so a
	// placeholder label can never be submitted as data.
	for _, option := range state.CarriageBases {
		if option.Value == "" {
			t.Errorf("a carriage option has no value: %+v", option)
		}
	}
}

// Nothing is written to disk by looking at the tool.
func TestNothingIsWrittenUntilSomethingIsSaved(t *testing.T) {
	server, store := newTestServer(t)
	do(t, server, http.MethodGet, "/api/state", nil)
	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Errorf("the data file exists after a read: %v", err)
	}
	if response := do(t, server, http.MethodPut, "/api/item",
		pricelist.SKU{Code: "PG80", Name: "Parle-G 80g", Unit: "packet"}); response.Code != http.StatusOK {
		t.Fatalf("PUT item: %d %s", response.Code, response.Body)
	}
	info, err := os.Stat(store.Path())
	if err != nil {
		t.Fatalf("the data file was not written: %v", err)
	}
	// Somebody's supplier rates: readable by its owner and nobody else.
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("data file mode %o, want 600", mode)
	}
}

// A whole round trip: suppliers, items, prices, a buy-list, a comparison.
func TestRoundTripToAComparison(t *testing.T) {
	server, _ := newTestServer(t)

	response := do(t, server, http.MethodPut, "/api/supplier", pricelist.Supplier{
		Name: "Anand Distributors", Kind: "local distributor",
		Terms: pricelist.Terms{Currency: pricelist.INR, Carriage: pricelist.CarriageCharged,
			CarriageFee: 20000, HaveCarriageFee: true, CreditDays: 14, HaveCreditDays: true},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("PUT supplier: %d %s", response.Code, response.Body)
	}
	var supplier pricelist.Supplier
	if err := json.Unmarshal(response.Body.Bytes(), &supplier); err != nil {
		t.Fatalf("decode supplier: %v", err)
	}
	if supplier.ID == "" {
		t.Fatal("the saved supplier has no id")
	}

	if response := do(t, server, http.MethodPut, "/api/item",
		pricelist.SKU{Code: "PG80", Name: "Parle-G 80g", Unit: "packet"}); response.Code != http.StatusOK {
		t.Fatalf("PUT item: %d %s", response.Code, response.Body)
	}
	if response := do(t, server, http.MethodPut, "/api/price", pricelist.PriceEntry{
		SupplierID: supplier.ID, SKUCode: "PG80", Price: 1000, PricedUnit: "packet",
		TaxMode: pricelist.TaxExclusive, TaxBps: 1800,
		Scheme: pricelist.Scheme{Buy: 10000, Free: 1000},
	}); response.Code != http.StatusOK {
		t.Fatalf("PUT price: %d %s", response.Code, response.Body)
	}

	response = do(t, server, http.MethodPut, "/api/buy-list", pricelist.BuyList{
		Name: "This week", Lines: []pricelist.BuyLine{{SKUCode: "PG80", Need: 110000}},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("PUT buy-list: %d %s", response.Code, response.Body)
	}
	var list pricelist.BuyList
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode buy-list: %v", err)
	}

	response = do(t, server, http.MethodGet, "/api/compare?list="+list.ID, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("GET compare: %d %s", response.Code, response.Body)
	}
	var out pricelist.Comparison
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode comparison: %v", err)
	}
	if !out.HaveAnyPrice || len(out.Lines) != 1 {
		t.Fatalf("comparison has %d lines, any price = %v", len(out.Lines), out.HaveAnyPrice)
	}
	// 100 paid at 10.00 brings in 110: 9.09 a packet landed.
	if out.Lines[0].BestUnit.Decimal() != "9.09" {
		t.Errorf("landed unit price %s, want 9.09", out.Lines[0].BestUnit.Decimal())
	}
	if !out.Split.Possible || out.Split.Total.Decimal() != "1200.00" {
		t.Errorf("split total %s, want 1200.00 (1000.00 goods + 200.00 carriage)", out.Split.Total.Decimal())
	}

	// The CSV carries the basis and the per-line coverage, not just figures.
	response = do(t, server, http.MethodGet, "/api/buy-list.csv?list="+list.ID, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("GET buy-list.csv: %d", response.Code)
	}
	if got := response.Header().Get("Content-Disposition"); !strings.Contains(got, "buy-list.csv") {
		t.Errorf("content-disposition %q", got)
	}
	body := response.Body.String()
	for _, want := range []string{"before tax", "credit days listed but NOT priced", "Landed per unit", "PG80"} {
		if !strings.Contains(body, want) {
			t.Errorf("the export does not carry %q", want)
		}
	}
	// The file name must say nothing about the shop or its suppliers.
	if strings.Contains(response.Header().Get("Content-Disposition"), "Anand") {
		t.Error("a supplier's name is in the exported file name")
	}
}

// A comparison for a buy-list that is not there is an error, not an empty
// answer that reads as "nothing to buy".
func TestCompareRefusesAnUnknownList(t *testing.T) {
	server, _ := newTestServer(t)
	if response := do(t, server, http.MethodGet, "/api/compare?list=nope", nil); response.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400", response.Code)
	}
	if response := do(t, server, http.MethodGet, "/api/compare", nil); response.Code != http.StatusBadRequest {
		t.Errorf("status %d with no list named, want 400", response.Code)
	}
}

// A selection the form should never have offered is refused at the API, not
// trusted because it came from our own page.
func TestUnknownSelectionsAreRefusedServerSide(t *testing.T) {
	server, _ := newTestServer(t)

	bad := do(t, server, http.MethodPut, "/api/supplier", pricelist.Supplier{
		Name: "Someone", Kind: "— choose —",
		Terms: pricelist.Terms{Currency: pricelist.INR, Carriage: pricelist.CarriageInPrice},
	})
	if bad.Code != http.StatusBadRequest {
		t.Errorf("a placeholder submitted as a supplier kind was accepted: %d %s", bad.Code, bad.Body)
	}

	badCarriage := do(t, server, http.MethodPut, "/api/supplier", pricelist.Supplier{
		Name: "Someone", Kind: "other",
		Terms: pricelist.Terms{Currency: pricelist.INR, Carriage: "— not stated —"},
	})
	if badCarriage.Code != http.StatusBadRequest {
		t.Errorf("a placeholder submitted as a carriage basis was accepted: %d %s", badCarriage.Code, badCarriage.Body)
	}

	badBasis := do(t, server, http.MethodPut, "/api/settings", settingsRequest{
		Basis: &pricelist.Basis{Currency: pricelist.INR, TaxMode: "— pick one —", DeliveryMode: pricelist.Delivered},
	})
	if badBasis.Code != http.StatusBadRequest {
		t.Errorf("a placeholder submitted as a tax basis was accepted: %d %s", badBasis.Code, badBasis.Body)
	}
}

// Deleting a supplier takes their prices with them: a price with nobody behind
// it would show up in a comparison with no terms at all.
func TestDeletingASupplierTakesTheirPrices(t *testing.T) {
	server, store := newTestServer(t)
	response := do(t, server, http.MethodPut, "/api/supplier", pricelist.Supplier{
		Name: "Bharath", Kind: "cash and carry",
		Terms: pricelist.Terms{Currency: pricelist.INR, Carriage: pricelist.CarriageInPrice},
	})
	var supplier pricelist.Supplier
	if err := json.Unmarshal(response.Body.Bytes(), &supplier); err != nil {
		t.Fatalf("decode: %v", err)
	}
	do(t, server, http.MethodPut, "/api/item", pricelist.SKU{Code: "OIL", Name: "Oil", Unit: "litre"})
	do(t, server, http.MethodPut, "/api/price", pricelist.PriceEntry{
		SupplierID: supplier.ID, SKUCode: "OIL", Price: 15000, PricedUnit: "litre",
		TaxMode: pricelist.TaxExclusive, TaxBps: 500,
	})

	gone := do(t, server, http.MethodDelete, "/api/supplier?id="+supplier.ID, nil)
	if gone.Code != http.StatusOK {
		t.Fatalf("DELETE supplier: %d %s", gone.Code, gone.Body)
	}
	store.Read(func(book *pricelist.Book) {
		if len(book.Prices) != 0 {
			t.Errorf("%d orphaned prices left behind", len(book.Prices))
		}
	})
}

// Changing an item's unit is saved and reported, never saved quietly.
func TestChangingAnItemUnitWarns(t *testing.T) {
	server, _ := newTestServer(t)
	do(t, server, http.MethodPut, "/api/item", pricelist.SKU{Code: "ATTA", Name: "Atta", Unit: "bag"})
	response := do(t, server, http.MethodPut, "/api/item", pricelist.SKU{Code: "ATTA", Name: "Atta", Unit: "kg"})
	if response.Code != http.StatusOK {
		t.Fatalf("PUT item: %d %s", response.Code, response.Body)
	}
	var out struct {
		Warning string `json:"warning"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(out.Warning, "now reads per kg") {
		t.Errorf("no warning on a changed unit: %q", out.Warning)
	}
}

// The interface is served from the binary and the API answers on the same
// origin. There is no other origin and no outbound request anywhere.
func TestInterfaceIsServedFromTheBinary(t *testing.T) {
	server, _ := newTestServer(t)
	response := do(t, server, http.MethodGet, "/", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status %d", response.Code)
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff header missing")
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Error("a page holding supplier rates is cacheable")
	}
}
