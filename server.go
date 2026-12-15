package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/supplier-price-compare-landed/internal/pricelist"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: a price book of five suppliers and two hundred items is well inside
// this.
const maxBodyBytes = 2 << 20 // 2 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's supplier rates.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/compare", s.handleCompare)
	s.mux.HandleFunc("GET /api/buy-list.csv", s.handleExportBuyList)

	s.mux.HandleFunc("PUT /api/supplier", s.handlePutSupplier)
	s.mux.HandleFunc("DELETE /api/supplier", s.handleDeleteSupplier)
	s.mux.HandleFunc("PUT /api/item", s.handlePutSKU)
	s.mux.HandleFunc("DELETE /api/item", s.handleDeleteSKU)
	s.mux.HandleFunc("PUT /api/price", s.handlePutPrice)
	s.mux.HandleFunc("DELETE /api/price", s.handleDeletePrice)
	s.mux.HandleFunc("PUT /api/buy-list", s.handlePutBuyList)
	s.mux.HandleFunc("DELETE /api/buy-list", s.handleDeleteBuyList)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type stateResponse struct {
	Today     pricelist.Date         `json:"today"`
	DataFile  string                 `json:"dataFile"`
	Shop      pricelist.Shop         `json:"shop"`
	Basis     pricelist.Basis        `json:"basis"`
	BasisText string                 `json:"basisText"`
	Suppliers []pricelist.Supplier   `json:"suppliers"`
	SKUs      []pricelist.SKU        `json:"skus"`
	Prices    []pricelist.PriceEntry `json:"prices"`
	BuyLists  []pricelist.BuyList    `json:"buyLists"`
	Coverage  pricelist.Coverage     `json:"coverage"`

	Currencies    []pricelist.Currency `json:"currencies"`
	SupplierKinds []string             `json:"supplierKinds"`
	CarriageBases []carriageOption     `json:"carriageBases"`
}

type carriageOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:         pricelist.Today(),
		DataFile:      s.store.Path(),
		Suppliers:     []pricelist.Supplier{},
		SKUs:          []pricelist.SKU{},
		Prices:        []pricelist.PriceEntry{},
		BuyLists:      []pricelist.BuyList{},
		Currencies:    pricelist.Currencies(),
		SupplierKinds: pricelist.SupplierKinds(),
		CarriageBases: []carriageOption{},
	}
	for _, basis := range pricelist.CarriageBases() {
		out.CarriageBases = append(out.CarriageBases, carriageOption{
			Value: basis, Label: pricelist.CarriageLabel(basis, pricelist.Terms{Currency: pricelist.INR}),
		})
	}
	s.store.Read(func(book *pricelist.Book) {
		out.Shop = book.Shop
		out.Basis = book.Basis
		out.BasisText = book.Basis.Describe()
		out.Suppliers = append(out.Suppliers, book.Suppliers...)
		out.SKUs = append(out.SKUs, book.SKUs...)
		out.Prices = append(out.Prices, book.Prices...)
		out.BuyLists = append(out.BuyLists, book.BuyLists...)
		out.Coverage = book.Coverage()
	})
	writeJSON(w, http.StatusOK, out)
}

// comparison reads the basis off the query, falling back to the book's own, and
// answers the buy-list named.
func (s *Server) comparison(r *http.Request) (pricelist.Comparison, error) {
	query := r.URL.Query()
	listID := strings.TrimSpace(query.Get("list"))
	if listID == "" {
		return pricelist.Comparison{}, fmt.Errorf("which buy-list? none was named")
	}

	var basis pricelist.Basis
	s.store.Read(func(book *pricelist.Book) { basis = book.Basis })

	if raw := strings.TrimSpace(query.Get("taxMode")); raw != "" {
		basis.TaxMode = raw
	}
	if raw := strings.TrimSpace(query.Get("deliveryMode")); raw != "" {
		basis.DeliveryMode = raw
	}
	if raw := strings.TrimSpace(query.Get("asOf")); raw != "" {
		parsed, err := pricelist.ParseDate(raw)
		if err != nil {
			return pricelist.Comparison{}, err
		}
		basis.AsOf = parsed
	}
	if err := basis.Validate(); err != nil {
		return pricelist.Comparison{}, err
	}

	var out pricelist.Comparison
	var compareErr error
	s.store.Read(func(book *pricelist.Book) {
		out, compareErr = book.Compare(listID, basis)
	})
	return out, compareErr
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	out, err := s.comparison(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleExportBuyList(w http.ResponseWriter, r *http.Request) {
	out, err := s.comparison(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	shape := strings.TrimSpace(r.URL.Query().Get("shape"))
	if shape != pricelist.ShapeSingle {
		shape = pricelist.ShapeSplit
	}
	// The file name carries nothing about the shop or its suppliers.
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="buy-list.csv"`)
	_ = pricelist.WriteBuyListCSV(w, out, shape)
}

// ---------- writes ----------

func (s *Server) handlePutSupplier(w http.ResponseWriter, r *http.Request) {
	var in pricelist.Supplier
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved pricelist.Supplier
	if err := s.store.Write(func(book *pricelist.Book) error {
		var err error
		saved, err = book.PutSupplier(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteSupplier(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	dropped := 0
	if err := s.store.Write(func(book *pricelist.Book) error {
		var err error
		dropped, err = book.RemoveSupplier(id)
		return err
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"pricesRemoved": dropped})
}

func (s *Server) handlePutSKU(w http.ResponseWriter, r *http.Request) {
	var in pricelist.SKU
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved pricelist.SKU
	var warning string
	if err := s.store.Write(func(book *pricelist.Book) error {
		var err error
		saved, warning, err = book.PutSKU(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": saved, "warning": warning})
}

func (s *Server) handleDeleteSKU(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	dropped := 0
	if err := s.store.Write(func(book *pricelist.Book) error {
		var err error
		dropped, err = book.RemoveSKU(code)
		return err
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"pricesRemoved": dropped})
}

func (s *Server) handlePutPrice(w http.ResponseWriter, r *http.Request) {
	var in pricelist.PriceEntry
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved pricelist.PriceEntry
	if err := s.store.Write(func(book *pricelist.Book) error {
		var err error
		saved, err = book.PutPrice(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeletePrice(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := s.store.Write(func(book *pricelist.Book) error {
		return book.RemovePrice(strings.TrimSpace(query.Get("supplier")), strings.TrimSpace(query.Get("item")))
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": "price"})
}

func (s *Server) handlePutBuyList(w http.ResponseWriter, r *http.Request) {
	var in pricelist.BuyList
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved pricelist.BuyList
	if err := s.store.Write(func(book *pricelist.Book) error {
		var err error
		saved, err = book.PutBuyList(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteBuyList(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(book *pricelist.Book) error {
		return book.RemoveBuyList(id)
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

type settingsRequest struct {
	Shop  *pricelist.Shop  `json:"shop"`
	Basis *pricelist.Basis `json:"basis"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(book *pricelist.Book) error {
		if in.Basis != nil {
			basis := *in.Basis
			if err := basis.Validate(); err != nil {
				return err
			}
			book.Basis = basis
		}
		if in.Shop != nil {
			book.Shop = *in.Shop
		}
		book.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
