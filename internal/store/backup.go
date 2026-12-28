package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const BackupFormat = "billing-app-backup"
const BackupVersion = 2
const MaxAutoBackups = 30

// BackupData is a complete, portable JSON snapshot of all billing data.
type BackupData struct {
	Format      string       `json:"format"`
	Version     int          `json:"version"`
	CreatedAt   time.Time    `json:"created_at"`
	Settings    Settings     `json:"settings"`
	Items       []Item       `json:"items"`
	Customers   []Customer   `json:"customers"`
	Invoices    []Invoice    `json:"invoices"`
	CreditNotes []CreditNote `json:"credit_notes"`
	Expenses    []Expense    `json:"expenses"`
}

// BackupCounts summarizes the records included in a backup or restore.
type BackupCounts struct {
	Items       int `json:"items"`
	Customers   int `json:"customers"`
	Invoices    int `json:"invoices"`
	Payments    int `json:"payments"`
	CreditNotes int `json:"credit_notes"`
	Expenses    int `json:"expenses"`
}

// BackupFileInfo describes a saved backup file on disk.
type BackupFileInfo struct {
	Name      string    `json:"name"`
	SizeBytes int64     `json:"size_bytes"`
	CreatedAt time.Time `json:"created_at"`
	Auto      bool      `json:"auto"`
}

func (b *BackupData) Counts() BackupCounts {
	var c BackupCounts
	c.Items = len(b.Items)
	c.Customers = len(b.Customers)
	c.Invoices = len(b.Invoices)
	c.CreditNotes = len(b.CreditNotes)
	c.Expenses = len(b.Expenses)
	for _, inv := range b.Invoices {
		c.Payments += len(inv.Payments)
	}
	return c
}

// ExportBackup captures a consistent snapshot of all tables inside a read-only transaction.
func (s *Store) ExportBackup(ctx context.Context) (BackupData, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return BackupData{}, err
	}
	defer tx.Rollback(ctx)

	b := BackupData{
		Format:      BackupFormat,
		Version:     BackupVersion,
		CreatedAt:   time.Now().UTC(),
		Items:       []Item{},
		Customers:   []Customer{},
		Invoices:    []Invoice{},
		CreditNotes: []CreditNote{},
		Expenses:    []Expense{},
	}

	if err := tx.QueryRow(ctx, `
		SELECT business_name, business_email, business_phone, business_address, tax_id, state_code,
		       upi_id, upi_payee_name, bank_details, round_off_default,
		       default_currency, default_tax_rate_bps, default_tax_type, default_price_mode,
		       invoice_prefix, next_invoice_number, next_quote_number, next_credit_note_number,
		       default_payment_terms_days, default_notes, updated_at
		FROM settings WHERE id = 1
	`).Scan(
		&b.Settings.BusinessName, &b.Settings.BusinessEmail, &b.Settings.BusinessPhone, &b.Settings.BusinessAddress,
		&b.Settings.TaxID, &b.Settings.StateCode, &b.Settings.UPIID, &b.Settings.UPIPayeeName,
		&b.Settings.BankDetails, &b.Settings.RoundOffDefault,
		&b.Settings.DefaultCurrency, &b.Settings.DefaultTaxRateBPS, &b.Settings.DefaultTaxType,
		&b.Settings.DefaultPriceMode, &b.Settings.InvoicePrefix, &b.Settings.NextInvoiceNumber,
		&b.Settings.NextQuoteNumber, &b.Settings.NextCreditNoteNumber,
		&b.Settings.DefaultPaymentTermsDays, &b.Settings.DefaultNotes, &b.Settings.UpdatedAt,
	); err != nil {
		return BackupData{}, err
	}

	itemRows, err := tx.Query(ctx, `
		SELECT id, name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps,
		       track_stock, stock_qty::float8, low_stock_threshold::float8, created_at, updated_at
		FROM items ORDER BY id
	`)
	if err != nil {
		return BackupData{}, err
	}
	for itemRows.Next() {
		var it Item
		if err := itemRows.Scan(
			&it.ID, &it.Name, &it.Description, &it.SKU, &it.HSNCode, &it.Unit,
			&it.PriceCents, &it.PriceMode, &it.GSTRateBPS,
			&it.TrackStock, &it.StockQty, &it.LowStockThreshold, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			itemRows.Close()
			return BackupData{}, err
		}
		b.Items = append(b.Items, it)
	}
	itemRows.Close()

	custRows, err := tx.Query(ctx, `
		SELECT id, name, company, email, phone, address, tax_id, state_code, created_at, updated_at
		FROM customers ORDER BY id
	`)
	if err != nil {
		return BackupData{}, err
	}
	for custRows.Next() {
		var c Customer
		if err := custRows.Scan(
			&c.ID, &c.Name, &c.Company, &c.Email, &c.Phone, &c.Address, &c.TaxID, &c.StateCode, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			custRows.Close()
			return BackupData{}, err
		}
		b.Customers = append(b.Customers, c)
	}
	custRows.Close()

	invRows, err := tx.Query(ctx, `
		SELECT id, invoice_number, customer_id, status, currency, price_mode, tax_type, place_of_supply,
		       issue_date, due_date, subtotal_cents, discount_cents, taxable_cents, tax_rate_bps,
		       tax_cents, cgst_cents, sgst_cents, igst_cents, round_off_cents, total_cents, notes, created_at, updated_at
		FROM invoices ORDER BY id
	`)
	if err != nil {
		return BackupData{}, err
	}
	invIndex := make(map[int64]int)
	for invRows.Next() {
		var inv Invoice
		var issueDate, dueDate time.Time
		if err := invRows.Scan(
			&inv.ID, &inv.InvoiceNumber, &inv.CustomerID, &inv.Status, &inv.Currency, &inv.PriceMode, &inv.TaxType, &inv.PlaceOfSupply,
			&issueDate, &dueDate, &inv.SubtotalCents, &inv.DiscountCents, &inv.TaxableCents, &inv.TaxRateBPS,
			&inv.TaxCents, &inv.CGSTCents, &inv.SGSTCents, &inv.IGSTCents, &inv.RoundOffCents, &inv.TotalCents, &inv.Notes,
			&inv.CreatedAt, &inv.UpdatedAt,
		); err != nil {
			invRows.Close()
			return BackupData{}, err
		}
		inv.IssueDate = issueDate.Format("2006-01-02")
		inv.DueDate = dueDate.Format("2006-01-02")
		inv.Items = []InvoiceItem{}
		inv.Payments = []Payment{}
		invIndex[inv.ID] = len(b.Invoices)
		b.Invoices = append(b.Invoices, inv)
	}
	invRows.Close()

	liRows, err := tx.Query(ctx, `
		SELECT id, invoice_id, item_id, sort_order, description, hsn_code,
		       quantity::float8, unit_price_cents, gst_rate_bps, taxable_cents, tax_cents, line_total_cents
		FROM invoice_items ORDER BY invoice_id, sort_order, id
	`)
	if err != nil {
		return BackupData{}, err
	}
	for liRows.Next() {
		var it InvoiceItem
		if err := liRows.Scan(
			&it.ID, &it.InvoiceID, &it.ItemID, &it.SortOrder, &it.Description, &it.HSNCode,
			&it.Quantity, &it.UnitPriceCents, &it.GSTRateBPS, &it.TaxableCents, &it.TaxCents, &it.LineTotalCents,
		); err != nil {
			liRows.Close()
			return BackupData{}, err
		}
		if idx, ok := invIndex[it.InvoiceID]; ok {
			b.Invoices[idx].Items = append(b.Invoices[idx].Items, it)
		}
	}
	liRows.Close()

	pRows, err := tx.Query(ctx, `
		SELECT id, invoice_id, amount_cents, paid_at, method, reference, note, created_at
		FROM payments ORDER BY invoice_id, id
	`)
	if err != nil {
		return BackupData{}, err
	}
	for pRows.Next() {
		var p Payment
		var paidAt time.Time
		if err := pRows.Scan(&p.ID, &p.InvoiceID, &p.AmountCents, &paidAt, &p.Method, &p.Reference, &p.Note, &p.CreatedAt); err != nil {
			pRows.Close()
			return BackupData{}, err
		}
		p.PaidAt = paidAt.Format("2006-01-02")
		if idx, ok := invIndex[p.InvoiceID]; ok {
			b.Invoices[idx].Payments = append(b.Invoices[idx].Payments, p)
		}
	}
	pRows.Close()

	cnRows, err := tx.Query(ctx, `
		SELECT id, credit_note_number, invoice_id, customer_id, issue_date, reason,
		       taxable_cents, tax_rate_bps, tax_cents, total_cents, created_at
		FROM credit_notes ORDER BY id
	`)
	if err != nil {
		return BackupData{}, err
	}
	for cnRows.Next() {
		var cn CreditNote
		var d time.Time
		if err := cnRows.Scan(
			&cn.ID, &cn.CreditNoteNumber, &cn.InvoiceID, &cn.CustomerID, &d, &cn.Reason,
			&cn.TaxableCents, &cn.TaxRateBPS, &cn.TaxCents, &cn.TotalCents, &cn.CreatedAt,
		); err != nil {
			cnRows.Close()
			return BackupData{}, err
		}
		cn.IssueDate = d.Format("2006-01-02")
		b.CreditNotes = append(b.CreditNotes, cn)
	}
	cnRows.Close()

	expRows, err := tx.Query(ctx, `
		SELECT id, vendor, bill_number, bill_date, category, gstin, price_mode,
		       entered_cents, taxable_cents, gst_rate_bps, gst_cents, total_cents, notes, created_at, updated_at
		FROM expenses ORDER BY id
	`)
	if err != nil {
		return BackupData{}, err
	}
	for expRows.Next() {
		var e Expense
		var d time.Time
		if err := expRows.Scan(
			&e.ID, &e.Vendor, &e.BillNumber, &d, &e.Category, &e.GSTIN, &e.PriceMode,
			&e.EnteredCents, &e.TaxableCents, &e.GSTRateBPS, &e.GSTCents, &e.TotalCents, &e.Notes, &e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			expRows.Close()
			return BackupData{}, err
		}
		e.BillDate = d.Format("2006-01-02")
		b.Expenses = append(b.Expenses, e)
	}
	expRows.Close()

	return b, tx.Commit(ctx)
}

func resetSeq(ctx context.Context, tx pgx.Tx, table string) error {
	query := fmt.Sprintf(
		`SELECT setval(pg_get_serial_sequence('%s', 'id'), COALESCE((SELECT MAX(id) FROM %s), 1), (SELECT COUNT(*) > 0 FROM %s))`,
		table, table, table,
	)
	_, err := tx.Exec(ctx, query)
	return err
}

// RestoreBackup atomically replaces all database records with the contents of b.
func (s *Store) RestoreBackup(ctx context.Context, b BackupData) (BackupCounts, error) {
	if b.Format != BackupFormat {
		return BackupCounts{}, fmt.Errorf("%w: invalid backup file format", ErrInvalid)
	}
	if b.Version != 1 && b.Version != BackupVersion {
		return BackupCounts{}, fmt.Errorf("%w: unsupported backup version %d", ErrInvalid, b.Version)
	}
	if strings.TrimSpace(b.Settings.BusinessName) == "" {
		b.Settings.BusinessName = "My Business"
	}
	if b.Settings.DefaultCurrency == "" {
		b.Settings.DefaultCurrency = "INR"
	}
	if b.Settings.DefaultTaxType == "" {
		b.Settings.DefaultTaxType = "cgst_sgst"
	}
	if b.Settings.DefaultPriceMode == "" {
		b.Settings.DefaultPriceMode = "exclusive"
	}
	if b.Settings.InvoicePrefix == "" {
		b.Settings.InvoicePrefix = "INV"
	}
	if b.Settings.NextInvoiceNumber < 1 {
		b.Settings.NextInvoiceNumber = 1
	}
	if b.Settings.NextQuoteNumber < 1 {
		b.Settings.NextQuoteNumber = 1
	}
	if b.Settings.NextCreditNoteNumber < 1 {
		b.Settings.NextCreditNoteNumber = 1
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BackupCounts{}, err
	}
	defer tx.Rollback(ctx)

	for _, tbl := range []string{"credit_notes", "payments", "invoice_items", "invoices", "expenses", "customers", "items"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+tbl); err != nil {
			return BackupCounts{}, err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE settings
		SET business_name = $1, business_email = $2, business_phone = $3, business_address = $4,
		    tax_id = $5, state_code = $6, upi_id = $7, upi_payee_name = $8, bank_details = $9,
		    round_off_default = $10, default_currency = $11, default_tax_rate_bps = $12,
		    default_tax_type = $13, default_price_mode = $14, invoice_prefix = $15,
		    next_invoice_number = $16, next_quote_number = $17, next_credit_note_number = $18,
		    default_payment_terms_days = $19, default_notes = $20, updated_at = NOW()
		WHERE id = 1
	`,
		b.Settings.BusinessName, b.Settings.BusinessEmail, b.Settings.BusinessPhone, b.Settings.BusinessAddress,
		b.Settings.TaxID, b.Settings.StateCode, b.Settings.UPIID, b.Settings.UPIPayeeName,
		b.Settings.BankDetails, b.Settings.RoundOffDefault,
		strings.ToUpper(b.Settings.DefaultCurrency), b.Settings.DefaultTaxRateBPS,
		b.Settings.DefaultTaxType, b.Settings.DefaultPriceMode, strings.ToUpper(b.Settings.InvoicePrefix),
		b.Settings.NextInvoiceNumber, b.Settings.NextQuoteNumber, b.Settings.NextCreditNoteNumber,
		b.Settings.DefaultPaymentTermsDays, b.Settings.DefaultNotes,
	); err != nil {
		return BackupCounts{}, fmt.Errorf("%w: restore settings: %v", ErrInvalid, err)
	}

	for _, it := range b.Items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO items (id, name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps, track_stock, stock_qty, low_stock_threshold, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::numeric,$12::numeric,$13,$14)
		`, it.ID, it.Name, it.Description, it.SKU, it.HSNCode, it.Unit, it.PriceCents, it.PriceMode, it.GSTRateBPS,
			it.TrackStock, fmt.Sprintf("%.2f", it.StockQty), fmt.Sprintf("%.2f", it.LowStockThreshold),
			nonZeroTime(it.CreatedAt), nonZeroTime(it.UpdatedAt)); err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore item %q: %v", ErrInvalid, it.Name, err)
		}
	}

	for _, c := range b.Customers {
		if _, err := tx.Exec(ctx, `
			INSERT INTO customers (id, name, company, email, phone, address, tax_id, state_code, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		`, c.ID, c.Name, c.Company, c.Email, c.Phone, c.Address, c.TaxID, c.StateCode,
			nonZeroTime(c.CreatedAt), nonZeroTime(c.UpdatedAt)); err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore customer %q: %v", ErrInvalid, c.Name, err)
		}
	}

	for _, inv := range b.Invoices {
		issueDate, err := parseDate(inv.IssueDate)
		if err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore invoice %q issue_date: %v", ErrInvalid, inv.InvoiceNumber, err)
		}
		dueDate, err := parseDate(inv.DueDate)
		if err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore invoice %q due_date: %v", ErrInvalid, inv.InvoiceNumber, err)
		}
		pm := inv.PriceMode
		if pm == "" {
			pm = "exclusive"
		}
		tt := inv.TaxType
		if tt == "" {
			tt = "cgst_sgst"
		}
		deduct := shouldDeductStock(inv.Status)
		if _, err := tx.Exec(ctx, `
			INSERT INTO invoices (
				id, invoice_number, customer_id, status, currency, price_mode, tax_type, place_of_supply,
				issue_date, due_date, subtotal_cents, discount_cents, taxable_cents, tax_rate_bps,
				tax_cents, cgst_cents, sgst_cents, igst_cents, round_off_cents, total_cents, stock_deducted, notes, created_at, updated_at
			)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
		`,
			inv.ID, inv.InvoiceNumber, inv.CustomerID, inv.Status, strings.ToUpper(inv.Currency), pm, tt, inv.PlaceOfSupply,
			issueDate, dueDate, inv.SubtotalCents, inv.DiscountCents, inv.TaxableCents, inv.TaxRateBPS,
			inv.TaxCents, inv.CGSTCents, inv.SGSTCents, inv.IGSTCents, inv.RoundOffCents, inv.TotalCents, deduct, inv.Notes,
			nonZeroTime(inv.CreatedAt), nonZeroTime(inv.UpdatedAt),
		); err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore invoice %q: %v", ErrInvalid, inv.InvoiceNumber, err)
		}
		for _, li := range inv.Items {
			qtyStr := fmt.Sprintf("%.2f", li.Quantity)
			if _, err := tx.Exec(ctx, `
				INSERT INTO invoice_items (
					id, invoice_id, item_id, sort_order, description, hsn_code,
					quantity, unit_price_cents, gst_rate_bps, taxable_cents, tax_cents, line_total_cents
				)
				VALUES ($1,$2,$3,$4,$5,$6,$7::numeric,$8,$9,$10,$11,$12)
			`,
				li.ID, inv.ID, li.ItemID, li.SortOrder, li.Description, li.HSNCode,
				qtyStr, li.UnitPriceCents, li.GSTRateBPS, li.TaxableCents, li.TaxCents, li.LineTotalCents,
			); err != nil {
				return BackupCounts{}, fmt.Errorf("%w: restore invoice line: %v", ErrInvalid, err)
			}
		}
		for _, p := range inv.Payments {
			paidAt, err := parseDate(p.PaidAt)
			if err != nil {
				return BackupCounts{}, fmt.Errorf("%w: restore payment date: %v", ErrInvalid, err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO payments (id, invoice_id, amount_cents, paid_at, method, reference, note, created_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			`, p.ID, inv.ID, p.AmountCents, paidAt, p.Method, p.Reference, p.Note, nonZeroTime(p.CreatedAt)); err != nil {
				return BackupCounts{}, fmt.Errorf("%w: restore payment: %v", ErrInvalid, err)
			}
		}
	}

	for _, cn := range b.CreditNotes {
		d, err := parseDate(cn.IssueDate)
		if err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore credit note date: %v", ErrInvalid, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO credit_notes (
				id, credit_note_number, invoice_id, customer_id, issue_date, reason,
				taxable_cents, tax_rate_bps, tax_cents, total_cents, created_at
			)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		`, cn.ID, cn.CreditNoteNumber, cn.InvoiceID, cn.CustomerID, d, cn.Reason,
			cn.TaxableCents, cn.TaxRateBPS, cn.TaxCents, cn.TotalCents, nonZeroTime(cn.CreatedAt)); err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore credit note: %v", ErrInvalid, err)
		}
	}

	for _, e := range b.Expenses {
		d, err := parseDate(e.BillDate)
		if err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore expense date: %v", ErrInvalid, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO expenses (
				id, vendor, bill_number, bill_date, category, gstin, price_mode,
				entered_cents, taxable_cents, gst_rate_bps, gst_cents, total_cents, notes, created_at, updated_at
			)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		`, e.ID, e.Vendor, e.BillNumber, d, e.Category, e.GSTIN, e.PriceMode,
			e.EnteredCents, e.TaxableCents, e.GSTRateBPS, e.GSTCents, e.TotalCents, e.Notes,
			nonZeroTime(e.CreatedAt), nonZeroTime(e.UpdatedAt)); err != nil {
			return BackupCounts{}, fmt.Errorf("%w: restore expense: %v", ErrInvalid, err)
		}
	}

	for _, tbl := range []string{"items", "customers", "invoices", "invoice_items", "payments", "credit_notes", "expenses"} {
		if err := resetSeq(ctx, tx, tbl); err != nil {
			return BackupCounts{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return BackupCounts{}, err
	}
	return b.Counts(), nil
}

func nonZeroTime(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t
}

func (s *Store) SaveBackupFile(ctx context.Context, dir string, auto bool) (BackupFileInfo, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return BackupFileInfo{}, err
	}
	b, err := s.ExportBackup(ctx)
	if err != nil {
		return BackupFileInfo{}, err
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return BackupFileInfo{}, err
	}
	prefix := "billing-backup"
	if auto {
		prefix = "auto-backup"
	}
	name := fmt.Sprintf("%s-%s.json", prefix, time.Now().Format("2006-01-02-150405"))
	full := filepath.Join(dir, name)
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return BackupFileInfo{}, err
	}
	if err := os.Rename(tmp, full); err != nil {
		_ = os.Remove(tmp)
		return BackupFileInfo{}, err
	}
	if auto {
		pruneAutoBackups(dir, MaxAutoBackups)
	}
	return BackupFileInfo{Name: name, SizeBytes: int64(len(raw)), CreatedAt: b.CreatedAt, Auto: auto}, nil
}

func pruneAutoBackups(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var autos []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "auto-backup-") && strings.HasSuffix(e.Name(), ".json") {
			autos = append(autos, e)
		}
	}
	sort.Slice(autos, func(i, j int) bool { return autos[i].Name() > autos[j].Name() })
	for i := keep; i < len(autos); i++ {
		_ = os.Remove(filepath.Join(dir, autos[i].Name()))
	}
}

func ListBackupFiles(dir string) ([]BackupFileInfo, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	list := []BackupFileInfo{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, BackupFileInfo{
			Name: e.Name(), SizeBytes: info.Size(), CreatedAt: info.ModTime(),
			Auto: strings.HasPrefix(e.Name(), "auto-backup-"),
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		}
		return list[i].Name > list[j].Name
	})
	return list, nil
}

func SafeBackupPath(dir, name string) (string, error) {
	clean := filepath.Base(strings.TrimSpace(name))
	if clean == "" || clean == "." || clean == ".." || !strings.HasSuffix(clean, ".json") || clean != name {
		return "", errors.New("invalid backup filename")
	}
	return filepath.Join(dir, clean), nil
}
