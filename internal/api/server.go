package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"billing-app/internal/billing"
	"billing-app/internal/importer"
	"billing-app/internal/mailer"
	"billing-app/internal/store"

	qrcode "github.com/skip2/go-qrcode"
)

type Server struct {
	store        *store.Store
	backupDir    string
	mux          *methodRouter
	renderMu     sync.Mutex
	renderTokens map[string]time.Time
}

func NewServer(st *store.Store, webFS fs.FS, backupDir string) *Server {
	s := &Server{
		store:        st,
		backupDir:    backupDir,
		mux:          newMethodRouter(),
		renderTokens: make(map[string]time.Time),
	}
	s.routes(webFS)
	return s
}

func (s *Server) Handler() http.Handler {
	return s.withMiddleware(s.mux)
}

func (s *Server) routes(webFS fs.FS) {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)
	s.mux.HandleFunc("POST /api/auth/lock", s.handleAuthLock)
	s.mux.HandleFunc("POST /api/auth/unlock-pin", s.handleAuthUnlockPIN)
	s.mux.HandleFunc("GET /api/auth/users", s.handleAuthUsers)
	s.mux.HandleFunc("POST /api/auth/password", s.handleAuthUpdatePassword)
	s.mux.HandleFunc("POST /api/auth/pin", s.handleAuthUpdatePIN)

	s.mux.HandleFunc("GET /api/states", s.handleStates)
	s.mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
	s.mux.HandleFunc("POST /api/open-external", s.handleOpenExternal)

	s.mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	s.mux.HandleFunc("PUT /api/settings", s.handleUpdateSettings)
	s.mux.HandleFunc("POST /api/settings/email/test", s.handleTestEmail)
	s.mux.HandleFunc("GET /api/settings/asset/{kind}", s.handleGetBrandAsset)
	s.mux.HandleFunc("POST /api/settings/asset/{kind}", s.handleUploadBrandAsset)
	s.mux.HandleFunc("DELETE /api/settings/asset/{kind}", s.handleDeleteBrandAsset)

	s.mux.HandleFunc("GET /api/expenses", s.handleListExpenses)
	s.mux.HandleFunc("POST /api/expenses", s.handleCreateExpense)
	s.mux.HandleFunc("PUT /api/expenses/{id}", s.handleUpdateExpense)
	s.mux.HandleFunc("DELETE /api/expenses/{id}", s.handleDeleteExpense)

	s.mux.HandleFunc("GET /api/reports", s.handleGetReport)
	s.mux.HandleFunc("GET /api/reports/gstr1.xlsx", s.handleExportGSTR1)

	s.mux.HandleFunc("GET /api/backup/list", s.handleListBackups)
	s.mux.HandleFunc("GET /api/backup/download", s.handleDownloadBackup)
	s.mux.HandleFunc("GET /api/backup/files/{name}", s.handleDownloadBackupFile)
	s.mux.HandleFunc("DELETE /api/backup/files/{name}", s.handleDeleteBackupFile)
	s.mux.HandleFunc("POST /api/backup/save", s.handleSaveBackup)
	s.mux.HandleFunc("POST /api/backup/restore", s.handleRestoreBackup)
	s.mux.HandleFunc("POST /api/backup/restore/{name}", s.handleRestoreBackupFile)
	s.mux.HandleFunc("GET /api/backup/github/status", s.handleGitHubBackupStatus)
	s.mux.HandleFunc("POST /api/backup/github/push", s.handleGitHubBackupPush)
	s.mux.HandleFunc("POST /api/backup/github/restore", s.handleGitHubBackupRestore)

	s.mux.HandleFunc("GET /api/items", s.handleListItems)
	s.mux.HandleFunc("POST /api/items", s.handleCreateItem)
	s.mux.HandleFunc("POST /api/items/bulk", s.handleBulkCreateItems)
	s.mux.HandleFunc("POST /api/items/import/preview", s.handleImportPreview)
	s.mux.HandleFunc("GET /api/items/template.xlsx", s.handleItemsTemplateXLSX)
	s.mux.HandleFunc("GET /api/items/export.xlsx", s.handleItemsExportXLSX)
	s.mux.HandleFunc("GET /api/items/{id}", s.handleGetItem)
	s.mux.HandleFunc("PUT /api/items/{id}", s.handleUpdateItem)
	s.mux.HandleFunc("DELETE /api/items/{id}", s.handleDeleteItem)

	s.mux.HandleFunc("GET /api/customers", s.handleListCustomers)
	s.mux.HandleFunc("POST /api/customers", s.handleCreateCustomer)
	s.mux.HandleFunc("GET /api/customers/{id}", s.handleGetCustomer)
	s.mux.HandleFunc("GET /api/customers/{id}/ledger", s.handleCustomerLedger)
	s.mux.HandleFunc("PUT /api/customers/{id}", s.handleUpdateCustomer)
	s.mux.HandleFunc("DELETE /api/customers/{id}", s.handleDeleteCustomer)

	s.mux.HandleFunc("GET /api/invoices", s.handleListInvoices)
	s.mux.HandleFunc("GET /api/invoices/export.xlsx", s.handleInvoicesExportXLSX)
	s.mux.HandleFunc("POST /api/invoices", s.handleCreateInvoice)
	s.mux.HandleFunc("GET /api/invoices/{id}", s.handleGetInvoice)
	s.mux.HandleFunc("GET /api/invoices/{id}/pdf", s.handleInvoicePDF)
	s.mux.HandleFunc("POST /api/invoices/{id}/save-pdf", s.handleSaveInvoicePDF)
	s.mux.HandleFunc("POST /api/invoices/{id}/email", s.handleEmailInvoice)
	s.mux.HandleFunc("PUT /api/invoices/{id}", s.handleUpdateInvoice)
	s.mux.HandleFunc("DELETE /api/invoices/{id}", s.handleDeleteInvoice)
	s.mux.HandleFunc("POST /api/invoices/{id}/status", s.handleUpdateInvoiceStatus)
	s.mux.HandleFunc("POST /api/invoices/{id}/convert", s.handleConvertQuote)
	s.mux.HandleFunc("POST /api/invoices/{id}/duplicate", s.handleDuplicateInvoice)
	s.mux.HandleFunc("POST /api/invoices/{id}/payments", s.handleRecordPayment)
	s.mux.HandleFunc("DELETE /api/invoices/{id}/payments/{paymentId}", s.handleDeletePayment)
	s.mux.HandleFunc("POST /api/invoices/{id}/credit-notes", s.handleCreateCreditNote)
	s.mux.HandleFunc("DELETE /api/invoices/{id}/credit-notes/{cnId}", s.handleDeleteCreditNote)
	s.mux.HandleFunc("GET /api/invoices/{id}/upi-qr.png", s.handleInvoiceUPIQR)

	fileServer := http.FileServer(http.FS(webFS))
	s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "endpoint not found")
			return
		}
		clean := path.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if clean == "." || clean == "" {
			clean = "index.html"
		}
		if _, err := fs.Stat(webFS, clean); err != nil {
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}

type ctxKey int

const ctxSessionKey ctxKey = 1

const sessionCookieName = "billing_session"

func sessionFromCtx(ctx context.Context) store.SessionInfo {
	if v, ok := ctx.Value(ctxSessionKey).(store.SessionInfo); ok {
		return v
	}
	return store.SessionInfo{}
}

func adminOnly(w http.ResponseWriter, r *http.Request) bool {
	sess := sessionFromCtx(r.Context())
	if !sess.Authenticated || sess.User == nil || sess.User.Role != "admin" {
		writeError(w, http.StatusForbidden, "admin permission required")
		return false
	}
	return true
}

func isPublicAPIPath(p string) bool {
	switch p {
	case "/api/health", "/api/auth/status", "/api/auth/login", "/api/auth/logout", "/api/auth/unlock-pin":
		return true
	}
	return false
}

func (s *Server) isValidRenderToken(tok string) bool {
	if tok == "" {
		return false
	}
	s.renderMu.Lock()
	defer s.renderMu.Unlock()
	exp, ok := s.renderTokens[tok]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(s.renderTokens, tok)
		return false
	}
	return true
}

func (s *Server) createRenderToken() string {
	buf := make([]byte, 24)
	_, _ = rand.Read(buf)
	tok := hex.EncodeToString(buf)
	s.renderMu.Lock()
	now := time.Now()
	for k, exp := range s.renderTokens {
		if now.After(exp) {
			delete(s.renderTokens, k)
		}
	}
	s.renderTokens[tok] = now.Add(30 * time.Second)
	s.renderMu.Unlock()
	return tok
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/api/") && !isPublicAPIPath(r.URL.Path) {
			tok := strings.TrimSpace(r.Header.Get("X-Render-Token"))
			if tok == "" {
				tok = strings.TrimSpace(r.URL.Query().Get("render_token"))
			}
			if tok != "" && s.isValidRenderToken(tok) {
				next.ServeHTTP(w, r)
				return
			}
			c, err := r.Cookie(sessionCookieName)
			if err != nil || strings.TrimSpace(c.Value) == "" {
				writeError(w, http.StatusUnauthorized, "authentication required")
				return
			}
			sess, err := s.store.GetSession(r.Context(), c.Value)
			if err != nil || !sess.Authenticated {
				writeError(w, http.StatusUnauthorized, "authentication required")
				return
			}
			if sess.Locked {
				writeError(w, http.StatusLocked, "app is locked")
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), ctxSessionKey, sess))
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode json response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func handleStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "record not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, cleanStoreErr(err))
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusBadRequest, cleanStoreErr(err))
	default:
		log.Printf("internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func cleanStoreErr(err error) string {
	msg := err.Error()
	for _, prefix := range []string{"invalid input: ", "conflict: "} {
		if strings.HasPrefix(msg, prefix) {
			return strings.TrimPrefix(msg, prefix)
		}
	}
	return msg
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB max payload
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request body must contain a single JSON object")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(pathParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid "+name)
		return 0, false
	}
	return id, true
}

// ---------- Handlers ----------

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleStates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, billing.IndianStates)
}

func (s *Server) handleGetBrandAsset(w http.ResponseWriter, r *http.Request) {
	kind := pathParam(r, "kind")
	data, mime, err := s.store.GetBrandAsset(r.Context(), kind)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleUploadBrandAsset(w http.ResponseWriter, r *http.Request) {
	kind := pathParam(r, "kind")
	if kind != "logo" && kind != "signature" {
		writeError(w, http.StatusBadRequest, "invalid asset kind")
		return
	}
	const maxSize = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxSize)
	if err := r.ParseMultipartForm(maxSize); err != nil {
		writeError(w, http.StatusBadRequest, "image too large (max 2 MB)")
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "please choose a PNG, JPG, or WebP image")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || len(data) == 0 || len(data) > maxSize {
		writeError(w, http.StatusBadRequest, "invalid image size (max 2 MB)")
		return
	}
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/webp":
	default:
		writeError(w, http.StatusBadRequest, "only PNG, JPEG, or WebP images are supported")
		return
	}
	if err := s.store.SetBrandAsset(r.Context(), kind, data, mime); err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "uploaded"})
}

func (s *Server) handleDeleteBrandAsset(w http.ResponseWriter, r *http.Request) {
	kind := pathParam(r, "kind")
	if kind != "logo" && kind != "signature" {
		writeError(w, http.StatusBadRequest, "invalid asset kind")
		return
	}
	if err := s.store.SetBrandAsset(r.Context(), kind, nil, ""); err != nil {
		handleStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleConvertQuote(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	inv, err := s.store.ConvertQuoteToInvoice(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if inv.Status == "sent" || inv.Status == "paid" {
		s.maybeAutoEmailInvoice(r.Host, inv.ID)
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleCreateCreditNote(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.CreditNoteInput
	if !decodeJSON(w, r, &in) {
		return
	}
	inv, err := s.store.CreateCreditNote(r.Context(), id, in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

func (s *Server) handleDeleteCreditNote(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	cnID, ok := pathID(w, r, "cnId")
	if !ok {
		return
	}
	inv, err := s.store.DeleteCreditNote(r.Context(), id, cnID)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleInvoiceUPIQR(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	inv, err := s.store.GetInvoice(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	st, err := s.store.GetSettings(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	upiID := strings.TrimSpace(st.UPIID)
	if upiID == "" || inv.Currency != "INR" || inv.BalanceDue <= 0 || inv.Status == "void" || inv.Status == "paid" {
		writeError(w, http.StatusNotFound, "UPI QR not available for this invoice")
		return
	}
	payee := strings.TrimSpace(st.UPIPayeeName)
	if payee == "" {
		payee = strings.TrimSpace(st.BusinessName)
	}
	q := url.Values{}
	q.Set("pa", upiID)
	q.Set("pn", payee)
	q.Set("am", fmt.Sprintf("%.2f", float64(inv.BalanceDue)/100.0))
	q.Set("cu", "INR")
	q.Set("tn", inv.InvoiceNumber)
	upiURI := "upi://pay?" + q.Encode()

	png, err := qrcode.Encode(upiURI, qrcode.Medium, 220)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(png)
}

func (s *Server) handleListExpenses(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListExpenses(r.Context(), r.URL.Query().Get("period"), r.URL.Query().Get("q"))
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateExpense(w http.ResponseWriter, r *http.Request) {
	var in store.ExpenseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	e, err := s.store.CreateExpense(r.Context(), in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleUpdateExpense(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.ExpenseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	e, err := s.store.UpdateExpense(r.Context(), id, in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *Server) handleDeleteExpense(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteExpense(r.Context(), id); err != nil {
		handleStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetReport(w http.ResponseWriter, r *http.Request) {
	rep, err := s.store.GetReport(r.Context(), r.URL.Query().Get("period"))
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleExportGSTR1(w http.ResponseWriter, r *http.Request) {
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	rep, err := s.store.GetReport(r.Context(), period)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	st, err := s.store.GetSettings(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	exp := importer.GSTR1Export{
		BusinessName:    st.BusinessName,
		BusinessGSTIN:   st.TaxID,
		Period:          rep.Period,
		GrossSalesCents: rep.GrossSalesCents,
		CreditCents:     rep.CreditNotesCents,
		NetSalesCents:   rep.NetSalesCents,
		OutputGSTCents:  rep.OutputGSTCents,
		OutputCGSTCents: rep.OutputCGSTCents,
		OutputSGSTCents: rep.OutputSGSTCents,
		OutputIGSTCents: rep.OutputIGSTCents,
		InputGSTCents:   rep.InputGSTCents,
		NetGSTPayable:   rep.NetGSTPayable,
		ExpensesCents:   rep.ExpensesCents,
		ProfitCents:     rep.EstimatedProfit,
	}
	for _, srow := range rep.Slabs {
		exp.Slabs = append(exp.Slabs, importer.GSTR1SlabExport{
			RateBPS: srow.GSTRateBPS, TaxableCents: srow.TaxableCents,
			CGSTCents: srow.CGSTCents, SGSTCents: srow.SGSTCents, IGSTCents: srow.IGSTCents,
			TaxCents: srow.TaxCents, TotalCents: srow.TotalCents,
		})
	}
	for _, b := range rep.B2B {
		exp.B2B = append(exp.B2B, importer.GSTR1B2BExport{
			InvoiceNumber: b.InvoiceNumber, IssueDate: b.IssueDate, CustomerName: b.CustomerName,
			CustomerGSTIN: b.CustomerGSTIN, PlaceOfSupply: b.PlaceOfSupply, TaxType: b.TaxType,
			RateBPS: b.GSTRateBPS, TaxableCents: b.TaxableCents, CGSTCents: b.CGSTCents,
			SGSTCents: b.SGSTCents, IGSTCents: b.IGSTCents, TotalCents: b.TotalCents,
		})
	}
	for _, c := range rep.B2CS {
		exp.B2CS = append(exp.B2CS, importer.GSTR1B2CSExport{
			PlaceOfSupply: c.PlaceOfSupply, TaxType: c.TaxType, RateBPS: c.GSTRateBPS,
			TaxableCents: c.TaxableCents, CGSTCents: c.CGSTCents, SGSTCents: c.SGSTCents,
			IGSTCents: c.IGSTCents, TaxCents: c.TaxCents, TotalCents: c.TotalCents,
		})
	}
	data, err := importer.BuildGSTR1XLSX(exp)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	fname := "gstr1-all.xlsx"
	if period != "" {
		fname = fmt.Sprintf("gstr1-%s.xlsx", period)
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	d, err := s.store.GetDashboard(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.GetSettings(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var in store.Settings
	if !decodeJSON(w, r, &in) {
		return
	}
	st, err := s.store.UpdateSettings(r.Context(), in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListItems(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	it, err := s.store.GetItem(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	var in store.ItemInput
	if !decodeJSON(w, r, &in) {
		return
	}
	it, err := s.store.CreateItem(r.Context(), in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, it)
}

func (s *Server) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.ItemInput
	if !decodeJSON(w, r, &in) {
		return
	}
	it, err := s.store.UpdateItem(r.Context(), id, in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) handleBulkCreateItems(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []store.ItemInput `json:"items"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	created, err := s.store.CreateItemsBulk(r.Context(), body.Items)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"count": len(created),
		"items": created,
	})
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	const maxUpload = 15 << 20 // 15 MB
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		writeError(w, http.StatusBadRequest, "could not read upload (max 15 MB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "please choose an Excel (.xlsx), CSV (.csv), or PDF (.pdf) file")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUpload+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read uploaded file")
		return
	}
	if len(data) > maxUpload {
		writeError(w, http.StatusBadRequest, "file is too large (max 15 MB)")
		return
	}

	defs := importer.Defaults{
		PriceMode:  r.FormValue("price_mode"),
		GSTRateBPS: 1800,
	}
	if raw := strings.TrimSpace(r.FormValue("gst_rate")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 && v <= 100 {
			defs.GSTRateBPS = int(math.Round(v * 100))
		}
	} else if st, err := s.store.GetSettings(r.Context()); err == nil {
		defs.GSTRateBPS = st.DefaultTaxRateBPS
		if defs.PriceMode == "" {
			defs.PriceMode = st.DefaultPriceMode
		}
	}

	res, err := importer.ParseFile(header.Filename, data, defs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleItemsTemplateXLSX(w http.ResponseWriter, r *http.Request) {
	data, err := importer.BuildTemplateXLSX()
	if err != nil {
		handleStoreError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="items-template.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleItemsExportXLSX(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListItems(r.Context(), "")
	if err != nil {
		handleStoreError(w, err)
		return
	}
	rows := make([]importer.ExportItem, len(items))
	for i, it := range items {
		rows[i] = importer.ExportItem{
			Name:            it.Name,
			Description:     it.Description,
			HSNCode:         it.HSNCode,
			SKU:             it.SKU,
			Unit:            it.Unit,
			PriceCents:      it.PriceCents,
			PriceMode:       it.PriceMode,
			GSTRateBPS:      it.GSTRateBPS,
			BasePriceCents:  it.BasePriceCents,
			TaxCents:        it.TaxCents,
			FinalPriceCents: it.FinalPriceCents,
		}
	}
	data, err := importer.BuildExportXLSX(rows)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="items-catalog.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteItem(r.Context(), id); err != nil {
		handleStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListCustomers(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListCustomers(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	c, err := s.store.GetCustomer(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleCreateCustomer(w http.ResponseWriter, r *http.Request) {
	var in store.CustomerInput
	if !decodeJSON(w, r, &in) {
		return
	}
	c, err := s.store.CreateCustomer(r.Context(), in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.CustomerInput
	if !decodeJSON(w, r, &in) {
		return
	}
	c, err := s.store.UpdateCustomer(r.Context(), id, in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteCustomer(r.Context(), id); err != nil {
		handleStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListInvoices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var custID int64
	if raw := strings.TrimSpace(q.Get("customer_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			writeError(w, http.StatusBadRequest, "invalid customer_id")
			return
		}
		custID = v
	}
	list, err := s.store.ListInvoices(r.Context(), q.Get("status"), q.Get("q"), custID)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	inv, err := s.store.GetInvoice(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleCreateInvoice(w http.ResponseWriter, r *http.Request) {
	var in store.InvoiceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	inv, err := s.store.CreateInvoice(r.Context(), in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if inv.Status == "sent" || inv.Status == "paid" {
		s.maybeAutoEmailInvoice(r.Host, inv.ID)
	}
	writeJSON(w, http.StatusCreated, inv)
}

func (s *Server) handleUpdateInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.InvoiceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	inv, err := s.store.UpdateInvoice(r.Context(), id, in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if inv.Status == "sent" || inv.Status == "paid" {
		s.maybeAutoEmailInvoice(r.Host, inv.ID)
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleDeleteInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteInvoice(r.Context(), id); err != nil {
		handleStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUpdateInvoiceStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	inv, err := s.store.UpdateInvoiceStatus(r.Context(), id, body.Status)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if inv.Status == "sent" || inv.Status == "paid" {
		s.maybeAutoEmailInvoice(r.Host, inv.ID)
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleDuplicateInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	inv, err := s.store.DuplicateInvoice(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

func (s *Server) handleRecordPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.PaymentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	inv, err := s.store.RecordPayment(r.Context(), id, in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

func (s *Server) handleDeletePayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	paymentID, ok := pathID(w, r, "paymentId")
	if !ok {
		return
	}
	inv, err := s.store.DeletePayment(r.Context(), id, paymentID)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

// ---------- Backup & Restore ----------

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	files, err := store.ListBackupFiles(s.backupDir)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":   s.backupDir,
		"files": files,
	})
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	b, err := s.store.ExportBackup(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	filename := fmt.Sprintf("billing-backup-%s.json", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(b)
}

func (s *Server) handleSaveBackup(w http.ResponseWriter, r *http.Request) {
	info, err := s.store.SaveBackupFile(r.Context(), s.backupDir, false)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

func (s *Server) handleDownloadBackupFile(w http.ResponseWriter, r *http.Request) {
	full, err := store.SafeBackupPath(s.backupDir, pathParam(r, "name"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "backup file not found")
			return
		}
		handleStoreError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, pathParam(r, "name")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleDeleteBackupFile(w http.ResponseWriter, r *http.Request) {
	full, err := store.SafeBackupPath(s.backupDir, pathParam(r, "name"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.Remove(full); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "backup file not found")
			return
		}
		handleStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	const maxBackup = 50 << 20 // 50 MB
	r.Body = http.MaxBytesReader(w, r.Body, maxBackup)

	var raw []byte
	var err error
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err = r.ParseMultipartForm(maxBackup); err != nil {
			writeError(w, http.StatusBadRequest, "could not read uploaded backup file")
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, "please choose a .json backup file")
			return
		}
		defer f.Close()
		raw, err = io.ReadAll(io.LimitReader(f, maxBackup+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, "failed to read backup file")
			return
		}
	} else {
		raw, err = io.ReadAll(io.LimitReader(r.Body, maxBackup+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, "failed to read backup payload")
			return
		}
	}
	if len(raw) > maxBackup {
		writeError(w, http.StatusBadRequest, "backup file is too large (max 50 MB)")
		return
	}

	var b store.BackupData
	if err := json.Unmarshal(raw, &b); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON backup file: "+err.Error())
		return
	}
	counts, err := s.store.RestoreBackup(r.Context(), b)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "restored",
		"counts": counts,
	})
}

func (s *Server) handleRestoreBackupFile(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	full, err := store.SafeBackupPath(s.backupDir, pathParam(r, "name"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "backup file not found")
			return
		}
		handleStoreError(w, err)
		return
	}
	var b store.BackupData
	if err := json.Unmarshal(raw, &b); err != nil {
		writeError(w, http.StatusBadRequest, "backup file is corrupted: "+err.Error())
		return
	}
	counts, err := s.store.RestoreBackup(r.Context(), b)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "restored",
		"counts": counts,
	})
}

func (s *Server) handleCustomerLedger(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	ledger, err := s.store.GetCustomerLedger(r.Context(), id, from, to)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ledger)
}

func (s *Server) handleInvoicesExportXLSX(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var custID int64
	if raw := strings.TrimSpace(q.Get("customer_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid customer_id")
			return
		}
		custID = v
	}
	st, err := s.store.GetSettings(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	invs, err := s.store.ListInvoices(r.Context(), q.Get("status"), q.Get("q"), custID)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	custs, err := s.store.ListCustomers(r.Context(), "")
	if err != nil {
		handleStoreError(w, err)
		return
	}
	gstinByCust := make(map[int64]string, len(custs))
	for _, c := range custs {
		gstinByCust[c.ID] = c.TaxID
	}
	rows := make([]importer.InvoiceExportRow, 0, len(invs))
	for _, inv := range invs {
		status := inv.Status
		if inv.IsOverdue {
			status = "overdue"
		}
		rows = append(rows, importer.InvoiceExportRow{
			InvoiceNumber: inv.InvoiceNumber,
			IssueDate:     inv.IssueDate,
			DueDate:       inv.DueDate,
			Status:        status,
			CustomerName:  inv.CustomerName,
			CustomerGSTIN: gstinByCust[inv.CustomerID],
			PlaceOfSupply: inv.PlaceOfSupply,
			Currency:      inv.Currency,
			SubtotalCents: inv.SubtotalCents,
			DiscountCents: inv.DiscountCents,
			TaxableCents:  inv.TaxableCents,
			CGSTCents:     inv.CGSTCents,
			SGSTCents:     inv.SGSTCents,
			IGSTCents:     inv.IGSTCents,
			RoundOffCents: inv.RoundOffCents,
			TotalCents:    inv.TotalCents,
			PaidCents:     inv.AmountPaid,
			BalanceCents:  inv.BalanceDue,
		})
	}
	data, err := importer.BuildInvoicesExportXLSX(st.BusinessName, rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not build Excel file: "+err.Error())
		return
	}
	fname := fmt.Sprintf("invoices-%s.xlsx", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func safeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), "-.")
	if s == "" {
		return "invoice"
	}
	return s
}

func findHeadlessBrowser() string {
	cands := []string{"google-chrome", "chromium", "chromium-browser"}
	if runtime.GOOS == "windows" {
		cands = append(cands,
			"chrome", "msedge",
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`,
		)
	}
	for _, cand := range cands {
		if filepath.IsAbs(cand) {
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
			continue
		}
		if p, err := exec.LookPath(cand); err == nil {
			return p
		}
	}
	return ""
}

func (s *Server) renderInvoicePDF(ctx context.Context, reqHost string, inv store.Invoice) ([]byte, error) {
	chromeBin := findHeadlessBrowser()
	if chromeBin == "" {
		return nil, errors.New("Chrome/Chromium is not installed for PDF generation")
	}

	port := "8080"
	if h, p, err := net.SplitHostPort(reqHost); err == nil && (h == "127.0.0.1" || h == "localhost" || h == "::1") {
		if pn, err := strconv.Atoi(p); err == nil && pn > 0 && pn < 65536 {
			port = p
		}
	}
	renderTok := s.createRenderToken()
	defer func() {
		s.renderMu.Lock()
		delete(s.renderTokens, renderTok)
		s.renderMu.Unlock()
	}()
	targetURL := fmt.Sprintf("http://127.0.0.1:%s/?render_token=%s#/invoices/%d", port, url.QueryEscape(renderTok), inv.ID)

	tmpDir, err := os.MkdirTemp("", "billing-pdf-*")
	if err != nil {
		return nil, errors.New("could not prepare temp directory")
	}
	defer os.RemoveAll(tmpDir)
	outPath := filepath.Join(tmpDir, "invoice.pdf")

	pdfCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	cmd := exec.CommandContext(
		pdfCtx, chromeBin,
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--no-pdf-header-footer",
		"--virtual-time-budget=4500",
		"--print-to-pdf="+outPath,
		targetURL,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("pdf render failed for invoice %d: %v (%s)", inv.ID, err, strings.TrimSpace(string(out)))
		return nil, errors.New("failed to generate PDF")
	}
	pdfBytes, err := os.ReadFile(outPath)
	if err != nil || len(pdfBytes) == 0 {
		return nil, errors.New("generated PDF was empty")
	}
	return pdfBytes, nil
}

func (s *Server) handleInvoicePDF(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	inv, err := s.store.GetInvoice(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	pdfBytes, err := s.renderInvoicePDF(r.Context(), r.Host, inv)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "not installed") {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, err.Error()+" — use Print instead")
		return
	}
	fname := safeFilename(inv.InvoiceNumber) + ".pdf"
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

func (s *Server) handleSaveInvoicePDF(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	inv, err := s.store.GetInvoice(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	pdfBytes, err := s.renderInvoicePDF(r.Context(), r.Host, inv)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "not installed") {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, err.Error())
		return
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		writeError(w, http.StatusInternalServerError, "could not resolve home directory")
		return
	}
	dlDir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(dlDir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	fname := safeFilename(inv.InvoiceNumber) + ".pdf"
	outPath := filepath.Join(dlDir, fname)
	if err := os.WriteFile(outPath, pdfBytes, 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"filename": fname, "path": outPath})
}

func (s *Server) smtpConfig(ctx context.Context) (store.Settings, mailer.Config, error) {
	st, err := s.store.GetSettings(ctx)
	if err != nil {
		return st, mailer.Config{}, err
	}
	pass, err := s.store.GetSMTPPassword(ctx)
	if err != nil {
		return st, mailer.Config{}, err
	}
	fromName := st.SMTPFromName
	if fromName == "" {
		fromName = st.BusinessName
	}
	fromEmail := st.SMTPFromEmail
	if fromEmail == "" {
		fromEmail = st.SMTPUsername
	}
	cfg := mailer.Config{
		Host:      st.SMTPHost,
		Port:      st.SMTPPort,
		Username:  st.SMTPUsername,
		Password:  pass,
		FromName:  fromName,
		FromEmail: fromEmail,
	}
	return st, cfg, nil
}

func formatMoneyText(cents int64, currency string) string {
	symbol := currency + " "
	switch currency {
	case "INR":
		symbol = "₹"
	case "USD":
		symbol = "$"
	case "EUR":
		symbol = "€"
	case "GBP":
		symbol = "£"
	}
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%s%d.%02d", sign, symbol, cents/100, cents%100)
}

func buildInvoiceEmailBodies(st store.Settings, inv store.Invoice, customNote string) (string, string, string) {
	docLabel := "Tax Invoice"
	if inv.Status == "quote" {
		docLabel = "Estimate / Quote"
	} else if inv.TaxType == "none" {
		docLabel = "Invoice"
	}
	subject := fmt.Sprintf("%s %s from %s", docLabel, inv.InvoiceNumber, st.BusinessName)
	custName := inv.CustomerName
	if inv.Customer != nil && inv.Customer.Name != "" {
		custName = inv.Customer.Name
	}
	amtLabel := "Amount Due"
	amtVal := inv.BalanceDue
	if inv.Status == "paid" {
		amtLabel = "Amount Paid"
		amtVal = inv.TotalCents
	} else if inv.Status == "quote" {
		amtLabel = "Estimated Total"
		amtVal = inv.TotalCents
	}
	amtFmt := formatMoneyText(amtVal, inv.Currency)

	intro := strings.TrimSpace(customNote)
	if intro == "" {
		intro = fmt.Sprintf("Please find attached %s %s from %s.", docLabel, inv.InvoiceNumber, st.BusinessName)
	}

	var txt strings.Builder
	fmt.Fprintf(&txt, "Hello %s,\n\n%s\n\n", custName, intro)
	fmt.Fprintf(&txt, "%s: %s\n", docLabel, inv.InvoiceNumber)
	fmt.Fprintf(&txt, "Issue Date: %s\n", inv.IssueDate)
	fmt.Fprintf(&txt, "Due Date: %s\n", inv.DueDate)
	fmt.Fprintf(&txt, "Total: %s\n", formatMoneyText(inv.TotalCents, inv.Currency))
	fmt.Fprintf(&txt, "%s: %s\n", amtLabel, amtFmt)
	if st.UPIID != "" && inv.Status != "paid" && inv.Status != "quote" && inv.BalanceDue > 0 {
		fmt.Fprintf(&txt, "UPI ID: %s\n", st.UPIID)
	}
	fmt.Fprintf(&txt, "\nThank you,\n%s\n", st.BusinessName)
	if st.BusinessPhone != "" {
		fmt.Fprintf(&txt, "%s\n", st.BusinessPhone)
	}

	esc := html.EscapeString
	upiRow := ""
	if st.UPIID != "" && inv.Status != "paid" && inv.Status != "quote" && inv.BalanceDue > 0 {
		upiRow = fmt.Sprintf(`<tr><td style="padding:6px 0;color:#6d655c;">UPI ID</td><td style="padding:6px 0;text-align:right;font-weight:600;color:#1c1917;">%s</td></tr>`, esc(st.UPIID))
	}
	htmlBody := fmt.Sprintf(`<div style="font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;background:#faf7f2;padding:28px 16px;color:#1c1917;">
  <div style="max-width:520px;margin:0 auto;background:#ffffff;border:1px solid #e9e1d6;border-top:3px solid #ea580c;border-radius:10px;padding:28px;">
    <div style="font-size:11px;font-weight:700;letter-spacing:0.12em;text-transform:uppercase;color:#c2410c;">%s</div>
    <h2 style="margin:6px 0 14px;font-size:20px;color:#1c1917;">%s</h2>
    <p style="margin:0 0 12px;font-size:14px;line-height:1.5;color:#44403c;">Hello %s,</p>
    <p style="margin:0 0 18px;font-size:14px;line-height:1.5;color:#44403c;white-space:pre-line;">%s</p>
    <table style="width:100%%;border-collapse:collapse;border-top:1px solid #e9e1d6;border-bottom:1px solid #e9e1d6;font-size:13.5px;margin:14px 0 18px;">
      <tr><td style="padding:8px 0 6px;color:#6d655c;">Invoice #</td><td style="padding:8px 0 6px;text-align:right;font-weight:600;">%s</td></tr>
      <tr><td style="padding:6px 0;color:#6d655c;">Due Date</td><td style="padding:6px 0;text-align:right;font-weight:600;">%s</td></tr>
      <tr><td style="padding:6px 0;color:#6d655c;">%s</td><td style="padding:6px 0;text-align:right;font-weight:700;color:#c2410c;font-size:15px;">%s</td></tr>
      %s
    </table>
    <p style="margin:0;font-size:12.5px;color:#6d655c;">The PDF bill is attached to this email.<br>Thank you, <strong>%s</strong>%s</p>
  </div>
</div>`,
		esc(docLabel), esc(st.BusinessName), esc(custName), esc(intro),
		esc(inv.InvoiceNumber), esc(inv.DueDate), esc(amtLabel), esc(amtFmt), upiRow,
		esc(st.BusinessName),
		func() string {
			if st.BusinessPhone != "" {
				return " · " + esc(st.BusinessPhone)
			}
			return ""
		}(),
	)
	return subject, txt.String(), htmlBody
}

func (s *Server) sendInvoiceEmailNow(ctx context.Context, reqHost string, inv store.Invoice, toOverride, subjOverride, msgOverride string) error {
	st, cfg, err := s.smtpConfig(ctx)
	if err != nil {
		return err
	}
	if !st.SMTPEnabled {
		return errors.New("email sending is disabled — enable it in Settings → Email (SMTP)")
	}
	if err := mailer.ValidateConfig(cfg); err != nil {
		return err
	}
	to := strings.TrimSpace(toOverride)
	if to == "" && inv.Customer != nil {
		to = strings.TrimSpace(inv.Customer.Email)
	}
	if to == "" {
		to = strings.TrimSpace(inv.CustomerEmail)
	}
	if to == "" {
		return errors.New("customer has no email address — enter a recipient email")
	}

	subject, textBody, htmlBody := buildInvoiceEmailBodies(st, inv, msgOverride)
	if s := strings.TrimSpace(subjOverride); s != "" {
		subject = s
	}

	pdfBytes, err := s.renderInvoicePDF(ctx, reqHost, inv)
	if err != nil {
		_ = s.store.RecordEmailLog(ctx, inv.ID, to, subject, "failed", err.Error())
		return err
	}

	err = mailer.Send(ctx, cfg, mailer.Message{
		To:             to,
		Subject:        subject,
		TextBody:       textBody,
		HTMLBody:       htmlBody,
		AttachmentName: safeFilename(inv.InvoiceNumber) + ".pdf",
		AttachmentMIME: "application/pdf",
		AttachmentData: pdfBytes,
	})
	if err != nil {
		_ = s.store.RecordEmailLog(ctx, inv.ID, to, subject, "failed", err.Error())
		return err
	}
	_ = s.store.RecordEmailLog(ctx, inv.ID, to, subject, "sent", "")
	return nil
}

func (s *Server) maybeAutoEmailInvoice(reqHost string, invoiceID int64) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		st, err := s.store.GetSettings(ctx)
		if err != nil || !st.SMTPEnabled || !st.SMTPAutoSend {
			return
		}
		inv, err := s.store.GetInvoice(ctx, invoiceID)
		if err != nil {
			return
		}
		if inv.Customer == nil || strings.TrimSpace(inv.Customer.Email) == "" {
			return
		}
		if err := s.sendInvoiceEmailNow(ctx, reqHost, inv, inv.Customer.Email, "", ""); err != nil {
			log.Printf("auto-email failed for invoice %s: %v", inv.InvoiceNumber, err)
		}
	}()
}

func (s *Server) handleEmailInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		To      string `json:"to"`
		Subject string `json:"subject"`
		Message string `json:"message"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	inv, err := s.store.GetInvoice(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if err := s.sendInvoiceEmailNow(r.Context(), r.Host, inv, body.To, body.Subject, body.Message); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	updated, err := s.store.GetInvoice(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleTestEmail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		To       string `json:"to"`
		Host     string `json:"smtp_host"`
		Port     int    `json:"smtp_port"`
		Username string `json:"smtp_username"`
		Password string `json:"smtp_password"`
		FromName string `json:"smtp_from_name"`
		FromMail string `json:"smtp_from_email"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	to := strings.TrimSpace(body.To)
	if to == "" {
		writeError(w, http.StatusBadRequest, "enter a recipient email address for the test")
		return
	}
	st, cfg, err := s.smtpConfig(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if h := strings.TrimSpace(body.Host); h != "" {
		cfg.Host = h
	}
	if body.Port > 0 {
		cfg.Port = body.Port
	}
	if u := strings.TrimSpace(body.Username); u != "" {
		cfg.Username = u
	}
	if p := strings.TrimSpace(body.Password); p != "" {
		cfg.Password = p
	}
	if fn := strings.TrimSpace(body.FromName); fn != "" {
		cfg.FromName = fn
	}
	if fm := strings.TrimSpace(body.FromMail); fm != "" {
		cfg.FromEmail = fm
	}
	if cfg.FromName == "" {
		cfg.FromName = st.BusinessName
	}
	if cfg.FromEmail == "" {
		cfg.FromEmail = cfg.Username
	}
	if err := mailer.Send(r.Context(), cfg, mailer.Message{
		To:       to,
		Subject:  fmt.Sprintf("Test Email from %s Billing App", st.BusinessName),
		TextBody: fmt.Sprintf("Great! Automated invoice emailing is working for %s.\n\nYou can now send invoice PDFs directly to customers.", st.BusinessName),
		HTMLBody: fmt.Sprintf(`<div style="font-family:system-ui,sans-serif;padding:24px;background:#faf7f2;"><div style="max-width:480px;margin:0 auto;background:#fff;border:1px solid #e9e1d6;border-top:3px solid #ea580c;border-radius:10px;padding:24px;"><h3 style="margin:0 0 8px;color:#1c1917;">Email setup works!</h3><p style="margin:0;color:#44403c;font-size:14px;">Automated invoice PDF emailing is ready for <strong>%s</strong>.</p></div></div>`, html.EscapeString(st.BusinessName)),
	}); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "sent", "to": to})
}

func (s *Server) handleOpenExternal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	raw := strings.TrimSpace(body.URL)
	u, err := url.ParseRequestURI(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		writeError(w, http.StatusBadRequest, "invalid http/https URL")
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", u.String())
	case "darwin":
		cmd = exec.Command("open", u.String())
	default:
		cmd = exec.Command("xdg-open", u.String())
	}
	if err := cmd.Start(); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("could not open browser: %v", err))
		return
	}
	go func() { _ = cmd.Wait() }()
	writeJSON(w, http.StatusOK, map[string]any{"status": "opened"})
}

func setSessionCookie(w http.ResponseWriter, tok string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    tok,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		writeJSON(w, http.StatusOK, store.SessionInfo{Authenticated: false, Locked: false})
		return
	}
	sess, err := s.store.GetSession(r.Context(), c.Value)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	u, err := s.store.AuthenticateUser(r.Context(), body.Username, body.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	tok, err := s.store.CreateSession(r.Context(), u.ID, false)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	setSessionCookie(w, tok, 30*24*3600)
	writeJSON(w, http.StatusOK, store.SessionInfo{Authenticated: true, Locked: false, User: &u})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		_ = s.store.DeleteSession(r.Context(), c.Value)
	}
	setSessionCookie(w, "", -1)
	writeJSON(w, http.StatusOK, store.SessionInfo{Authenticated: false, Locked: false})
}

func (s *Server) handleAuthLock(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if err := s.store.SetSessionLocked(r.Context(), c.Value, true); err != nil {
		handleStoreError(w, err)
		return
	}
	sess, _ := s.store.GetSession(r.Context(), c.Value)
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleAuthUnlockPIN(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		writeError(w, http.StatusUnauthorized, "sign in with username and password first")
		return
	}
	sess, err := s.store.GetSession(r.Context(), c.Value)
	if err != nil || !sess.Authenticated {
		writeError(w, http.StatusUnauthorized, "sign in with username and password first")
		return
	}
	var body struct {
		PIN string `json:"pin"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	ok, err := s.store.VerifyPIN(r.Context(), body.PIN)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "incorrect PIN")
		return
	}
	if err := s.store.SetSessionLocked(r.Context(), c.Value, false); err != nil {
		handleStoreError(w, err)
		return
	}
	sess.Locked = false
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleAuthUsers(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) handleAuthUpdatePassword(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.store.UpdateUserPassword(r.Context(), body.Username, body.Password); err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

func (s *Server) handleAuthUpdatePIN(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var body struct {
		PIN string `json:"pin"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.store.UpdatePIN(r.Context(), body.PIN); err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

func (s *Server) resolveAppDir() string {
	if _, err := os.Stat("backup-to-github.sh"); err == nil {
		if wd, err := os.Getwd(); err == nil {
			return wd
		}
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	return "."
}

func isValidGitHubRepoURL(raw string) bool {
	u := strings.TrimSpace(raw)
	if u == "" {
		return false
	}
	if strings.ContainsAny(u, " \t\r\n;|&$`") {
		return false
	}
	return strings.HasPrefix(u, "https://github.com/") || strings.HasPrefix(u, "git@github.com:")
}

func (s *Server) handleGitHubBackupStatus(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	dir := s.resolveAppDir()
	out, err := exec.CommandContext(r.Context(), "git", "-C", dir, "remote", "get-url", "origin").CombinedOutput()
	remote := ""
	if err == nil {
		remote = strings.TrimSpace(string(out))
	}
	writeJSON(w, http.StatusOK, map[string]any{"remote": remote})
}

func (s *Server) handleGitHubBackupPush(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var body struct {
		RepoURL string `json:"repo_url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	dir := s.resolveAppDir()
	if repo := strings.TrimSpace(body.RepoURL); repo != "" {
		if !isValidGitHubRepoURL(repo) {
			writeError(w, http.StatusBadRequest, "invalid GitHub repository URL")
			return
		}
		_ = exec.CommandContext(r.Context(), "git", "-C", dir, "remote", "set-url", "origin", repo).Run()
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	script := filepath.Join(dir, "backup-to-github.sh")
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		script = filepath.Join(dir, "BackupToGitHub.bat")
		cmd = exec.CommandContext(ctx, "cmd", "/c", script)
	} else {
		cmd = exec.CommandContext(ctx, script)
	}
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		writeError(w, http.StatusBadGateway, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "output": strings.TrimSpace(string(out))})
}

func (s *Server) handleGitHubBackupRestore(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var body struct {
		RepoURL string `json:"repo_url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	dir := s.resolveAppDir()
	if repo := strings.TrimSpace(body.RepoURL); repo != "" {
		if !isValidGitHubRepoURL(repo) {
			writeError(w, http.StatusBadRequest, "invalid GitHub repository URL")
			return
		}
		if out, err := exec.CommandContext(r.Context(), "git", "-C", dir, "remote", "set-url", "origin", repo).CombinedOutput(); err != nil {
			writeError(w, http.StatusBadRequest, strings.TrimSpace(string(out)))
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "git", "-C", dir, "pull", "--ff-only", "origin", "main").CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		writeError(w, http.StatusBadGateway, msg)
		return
	}
	script := filepath.Join(dir, "restore-from-backup.sh")
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		script = filepath.Join(dir, "RestoreFromBackup.bat")
		cmd = exec.CommandContext(ctx, "cmd", "/c", script)
	} else {
		cmd = exec.CommandContext(ctx, script)
	}
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		writeError(w, http.StatusInternalServerError, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "restored", "output": strings.TrimSpace(string(out))})
}
