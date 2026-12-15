package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/supplier-price-compare-landed/internal/pricelist"
)

// A data file that is not valid JSON is an error at startup, never an empty
// book that reads as "no prices yet". Silently starting fresh on top of
// somebody's price list is the worst thing this store could do.
func TestCorruptDataFileIsRefusedNotIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file was opened as an empty book")
	}
}

// An empty file is a file nothing has been saved to yet, which is not an error.
func TestEmptyDataFileStartsAnEmptyBook(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.Read(func(book *pricelist.Book) {
		if len(book.Suppliers) != 0 {
			t.Error("an empty file produced suppliers")
		}
	})
}

// A rejected edit leaves both memory and the file untouched.
func TestRejectedEditSavesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	err = store.Write(func(book *pricelist.Book) error {
		_, err := book.PutSupplier(pricelist.Supplier{Name: ""}) // no name
		return err
	})
	if err == nil {
		t.Fatal("a supplier with no name was accepted")
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Error("a rejected edit wrote the data file")
	}
	store.Read(func(book *pricelist.Book) {
		if len(book.Suppliers) != 0 {
			t.Error("a rejected edit changed memory")
		}
	})
}

// What is written reloads as what was written, prices and all.
func TestSaveAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	var id string
	if err := store.Write(func(book *pricelist.Book) error {
		supplier, err := book.PutSupplier(pricelist.Supplier{
			Name: "Anand", Kind: "local distributor",
			Terms: pricelist.Terms{Currency: pricelist.INR, Carriage: pricelist.CarriageInPrice},
		})
		if err != nil {
			return err
		}
		id = supplier.ID
		if _, _, err := book.PutSKU(pricelist.SKU{Code: "PG80", Name: "Parle-G", Unit: "packet"}); err != nil {
			return err
		}
		_, err = book.PutPrice(pricelist.PriceEntry{
			SupplierID: id, SKUCode: "PG80", Price: 950, PricedUnit: "packet",
			TaxMode: pricelist.TaxExclusive, TaxBps: 1800,
		})
		return err
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	reopened.Read(func(book *pricelist.Book) {
		price, ok := book.PriceFor(id, "PG80")
		if !ok {
			t.Fatal("the price did not survive the round trip")
		}
		if price.Price.Decimal() != "9.50" {
			t.Errorf("price %s, want 9.50 — money must not round-trip through a float", price.Price.Decimal())
		}
	})
}
