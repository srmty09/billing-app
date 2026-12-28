package store

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"billing-app/internal/billing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

//go:embed schema.sql
var schemaSQL string

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, schemaSQL); err != nil {
		return err
	}
	return s.EnsureAuthDefaults(ctx)
}

func isPgCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

func parseDate(val string) (time.Time, error) {
	v := strings.TrimSpace(val)
	if v == "" {
		return time.Time{}, errors.New("date is required")
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q (expected YYYY-MM-DD)", val)
	}
	return t, nil
}

func populateItemBreakdown(it *Item) error {
	br, err := billing.ComputeGSTBreakdown(it.PriceCents, it.GSTRateBPS, it.PriceMode)
	if err != nil {
		return err
	}
	it.BasePriceCents = br.BaseCents
	it.TaxCents = br.TaxCents
	it.CGSTCents = br.CGSTCents
	it.SGSTCents = br.SGSTCents
	it.FinalPriceCents = br.TotalCents
	it.IsLowStock = it.TrackStock && it.StockQty <= it.LowStockThreshold
	return nil
}

func shouldDeductStock(status string) bool {
	return status == "sent" || status == "paid"
}

// adjustStockTx changes items.stock_qty by delta * item qty (negative deducts, positive restores)
// for all tracked catalog items referenced by invoiceID.
func adjustStockTx(ctx context.Context, tx pgx.Tx, invoiceID int64, sign float64) error {
	_, err := tx.Exec(ctx, `
		UPDATE items i
		SET stock_qty = i.stock_qty + (agg.qty * $2::numeric),
		    updated_at = NOW()
		FROM (
			SELECT item_id, SUM(quantity) AS qty
			FROM invoice_items
			WHERE invoice_id = $1 AND item_id IS NOT NULL
			GROUP BY item_id
		) agg
		WHERE i.id = agg.item_id AND i.track_stock = TRUE
	`, invoiceID, fmt.Sprintf("%.2f", sign))
	return err
}

// ---------- Settings & Brand Assets ----------

func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	var st Settings
	err := s.pool.QueryRow(ctx, `
		SELECT business_name, business_email, business_phone, business_address, tax_id, state_code,
		       upi_id, upi_payee_name, bank_details, round_off_default,
		       (logo_data IS NOT NULL AND octet_length(logo_data) > 0),
		       (signature_data IS NOT NULL AND octet_length(signature_data) > 0),
		       default_currency, default_tax_rate_bps, default_tax_type, default_price_mode,
		       invoice_prefix, next_invoice_number, next_quote_number, next_credit_note_number,
		       default_payment_terms_days, default_notes,
		       smtp_enabled, smtp_host, smtp_port, smtp_username, (smtp_password <> ''),
		       smtp_from_name, smtp_from_email, smtp_auto_send, updated_at
		FROM settings WHERE id = 1
	`).Scan(
		&st.BusinessName, &st.BusinessEmail, &st.BusinessPhone, &st.BusinessAddress, &st.TaxID, &st.StateCode,
		&st.UPIID, &st.UPIPayeeName, &st.BankDetails, &st.RoundOffDefault,
		&st.HasLogo, &st.HasSignature,
		&st.DefaultCurrency, &st.DefaultTaxRateBPS, &st.DefaultTaxType, &st.DefaultPriceMode,
		&st.InvoicePrefix, &st.NextInvoiceNumber, &st.NextQuoteNumber, &st.NextCreditNoteNumber,
		&st.DefaultPaymentTermsDays, &st.DefaultNotes,
		&st.SMTPEnabled, &st.SMTPHost, &st.SMTPPort, &st.SMTPUsername, &st.SMTPPasswordSet,
		&st.SMTPFromName, &st.SMTPFromEmail, &st.SMTPAutoSend, &st.UpdatedAt,
	)
	return st, err
}

func (s *Store) GetSMTPPassword(ctx context.Context) (string, error) {
	var p string
	err := s.pool.QueryRow(ctx, `SELECT smtp_password FROM settings WHERE id = 1`).Scan(&p)
	return p, err
}

func (s *Store) UpdateSettings(ctx context.Context, in Settings) (Settings, error) {
	name := strings.TrimSpace(in.BusinessName)
	if name == "" {
		return Settings{}, fmt.Errorf("%w: business name is required", ErrInvalid)
	}
	cur, err := billing.NormalizeCurrency(in.DefaultCurrency)
	if err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if in.DefaultTaxRateBPS < 0 || in.DefaultTaxRateBPS > 10000 {
		return Settings{}, fmt.Errorf("%w: default GST rate must be between 0%% and 100%%", ErrInvalid)
	}
	taxType, err := billing.ValidateTaxType(in.DefaultTaxType)
	if err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	priceMode, err := billing.ValidatePriceMode(in.DefaultPriceMode)
	if err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	prefix := strings.ToUpper(strings.TrimSpace(in.InvoicePrefix))
	if prefix == "" {
		prefix = "INV"
	}
	if len(prefix) > 12 {
		return Settings{}, fmt.Errorf("%w: invoice prefix must be 12 characters or fewer", ErrInvalid)
	}
	if in.NextInvoiceNumber < 1 {
		return Settings{}, fmt.Errorf("%w: next invoice number must be at least 1", ErrInvalid)
	}
	if in.NextQuoteNumber < 1 {
		in.NextQuoteNumber = 1
	}
	if in.NextCreditNoteNumber < 1 {
		in.NextCreditNoteNumber = 1
	}
	if in.DefaultPaymentTermsDays < 0 || in.DefaultPaymentTermsDays > 365 {
		return Settings{}, fmt.Errorf("%w: payment terms must be between 0 and 365 days", ErrInvalid)
	}
	smtpPort := in.SMTPPort
	if smtpPort == 0 {
		smtpPort = 587
	}
	if smtpPort < 1 || smtpPort > 65535 {
		return Settings{}, fmt.Errorf("%w: SMTP port must be between 1 and 65535", ErrInvalid)
	}
	taxID := strings.ToUpper(strings.TrimSpace(in.TaxID))
	stateCode := billing.ResolveStateCode(in.StateCode, taxID)

	passArg := strings.TrimSpace(in.SMTPPassword)
	updatePass := in.ClearSMTPPassword || passArg != ""
	if in.ClearSMTPPassword {
		passArg = ""
	}

	var st Settings
	err = s.pool.QueryRow(ctx, `
		UPDATE settings
		SET business_name = $1, business_email = $2, business_phone = $3, business_address = $4,
		    tax_id = $5, state_code = $6, upi_id = $7, upi_payee_name = $8, bank_details = $9,
		    round_off_default = $10, default_currency = $11, default_tax_rate_bps = $12,
		    default_tax_type = $13, default_price_mode = $14, invoice_prefix = $15,
		    next_invoice_number = $16, next_quote_number = $17, next_credit_note_number = $18,
		    default_payment_terms_days = $19, default_notes = $20,
		    smtp_enabled = $21, smtp_host = $22, smtp_port = $23, smtp_username = $24,
		    smtp_password = CASE WHEN $25 THEN $26 ELSE smtp_password END,
		    smtp_from_name = $27, smtp_from_email = $28, smtp_auto_send = $29, updated_at = NOW()
		WHERE id = 1
		RETURNING business_name, business_email, business_phone, business_address, tax_id, state_code,
		          upi_id, upi_payee_name, bank_details, round_off_default,
		          (logo_data IS NOT NULL AND octet_length(logo_data) > 0),
		          (signature_data IS NOT NULL AND octet_length(signature_data) > 0),
		          default_currency, default_tax_rate_bps, default_tax_type, default_price_mode,
		          invoice_prefix, next_invoice_number, next_quote_number, next_credit_note_number,
		          default_payment_terms_days, default_notes,
		          smtp_enabled, smtp_host, smtp_port, smtp_username, (smtp_password <> ''),
		          smtp_from_name, smtp_from_email, smtp_auto_send, updated_at
	`,
		name, strings.TrimSpace(in.BusinessEmail), strings.TrimSpace(in.BusinessPhone),
		strings.TrimSpace(in.BusinessAddress), taxID, stateCode,
		strings.TrimSpace(in.UPIID), strings.TrimSpace(in.UPIPayeeName), strings.TrimSpace(in.BankDetails),
		in.RoundOffDefault, cur, in.DefaultTaxRateBPS, taxType, priceMode, prefix,
		in.NextInvoiceNumber, in.NextQuoteNumber, in.NextCreditNoteNumber,
		in.DefaultPaymentTermsDays, strings.TrimSpace(in.DefaultNotes),
		in.SMTPEnabled, strings.TrimSpace(in.SMTPHost), smtpPort, strings.TrimSpace(in.SMTPUsername),
		updatePass, passArg,
		strings.TrimSpace(in.SMTPFromName), strings.TrimSpace(in.SMTPFromEmail), in.SMTPAutoSend,
	).Scan(
		&st.BusinessName, &st.BusinessEmail, &st.BusinessPhone, &st.BusinessAddress, &st.TaxID, &st.StateCode,
		&st.UPIID, &st.UPIPayeeName, &st.BankDetails, &st.RoundOffDefault,
		&st.HasLogo, &st.HasSignature,
		&st.DefaultCurrency, &st.DefaultTaxRateBPS, &st.DefaultTaxType, &st.DefaultPriceMode,
		&st.InvoicePrefix, &st.NextInvoiceNumber, &st.NextQuoteNumber, &st.NextCreditNoteNumber,
		&st.DefaultPaymentTermsDays, &st.DefaultNotes,
		&st.SMTPEnabled, &st.SMTPHost, &st.SMTPPort, &st.SMTPUsername, &st.SMTPPasswordSet,
		&st.SMTPFromName, &st.SMTPFromEmail, &st.SMTPAutoSend, &st.UpdatedAt,
	)
	return st, err
}

func (s *Store) SetBrandAsset(ctx context.Context, kind string, data []byte, mime string) error {
	var q string
	switch kind {
	case "logo":
		q = `UPDATE settings SET logo_data = $1, logo_mime = $2, updated_at = NOW() WHERE id = 1`
	case "signature":
		q = `UPDATE settings SET signature_data = $1, signature_mime = $2, updated_at = NOW() WHERE id = 1`
	default:
		return fmt.Errorf("%w: invalid asset kind", ErrInvalid)
	}
	_, err := s.pool.Exec(ctx, q, data, mime)
	return err
}

func (s *Store) GetBrandAsset(ctx context.Context, kind string) ([]byte, string, error) {
	var q string
	switch kind {
	case "logo":
		q = `SELECT logo_data, logo_mime FROM settings WHERE id = 1`
	case "signature":
		q = `SELECT signature_data, signature_mime FROM settings WHERE id = 1`
	default:
		return nil, "", ErrNotFound
	}
	var data []byte
	var mime string
	if err := s.pool.QueryRow(ctx, q).Scan(&data, &mime); err != nil {
		return nil, "", err
	}
	if len(data) == 0 {
		return nil, "", ErrNotFound
	}
	return data, mime, nil
}

// ---------- Items Catalog ----------

func (s *Store) ListItems(ctx context.Context, query string) ([]Item, error) {
	q := strings.TrimSpace(query)
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps,
		       track_stock, stock_qty::float8, low_stock_threshold::float8, created_at, updated_at
		FROM items
		WHERE ($1 = '' OR name ILIKE '%' || $1 || '%' OR sku ILIKE '%' || $1 || '%' OR hsn_code ILIKE '%' || $1 || '%' OR description ILIKE '%' || $1 || '%')
		ORDER BY LOWER(name), id
	`, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(
			&it.ID, &it.Name, &it.Description, &it.SKU, &it.HSNCode, &it.Unit,
			&it.PriceCents, &it.PriceMode, &it.GSTRateBPS,
			&it.TrackStock, &it.StockQty, &it.LowStockThreshold, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if err := populateItemBreakdown(&it); err != nil {
			return nil, err
		}
		list = append(list, it)
	}
	return list, rows.Err()
}

func (s *Store) GetItem(ctx context.Context, id int64) (Item, error) {
	var it Item
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps,
		       track_stock, stock_qty::float8, low_stock_threshold::float8, created_at, updated_at
		FROM items WHERE id = $1
	`, id).Scan(
		&it.ID, &it.Name, &it.Description, &it.SKU, &it.HSNCode, &it.Unit,
		&it.PriceCents, &it.PriceMode, &it.GSTRateBPS,
		&it.TrackStock, &it.StockQty, &it.LowStockThreshold, &it.CreatedAt, &it.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}
	if err := populateItemBreakdown(&it); err != nil {
		return Item{}, err
	}
	return it, nil
}

func validateItemInput(in ItemInput) (ItemInput, error) {
	out := ItemInput{
		Name:              strings.TrimSpace(in.Name),
		Description:       strings.TrimSpace(in.Description),
		SKU:               strings.TrimSpace(in.SKU),
		HSNCode:           strings.TrimSpace(in.HSNCode),
		Unit:              strings.TrimSpace(in.Unit),
		PriceCents:        in.PriceCents,
		GSTRateBPS:        in.GSTRateBPS,
		TrackStock:        in.TrackStock,
		StockQty:          math.Round(in.StockQty*100) / 100,
		LowStockThreshold: math.Round(in.LowStockThreshold*100) / 100,
	}
	if out.Name == "" {
		return ItemInput{}, fmt.Errorf("%w: item name is required", ErrInvalid)
	}
	if out.Unit == "" {
		out.Unit = "pcs"
	}
	if out.LowStockThreshold < 0 {
		out.LowStockThreshold = 0
	}
	mode, err := billing.ValidatePriceMode(in.PriceMode)
	if err != nil {
		return ItemInput{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	out.PriceMode = mode
	if _, err := billing.ComputeGSTBreakdown(out.PriceCents, out.GSTRateBPS, out.PriceMode); err != nil {
		return ItemInput{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return out, nil
}

func (s *Store) CreateItem(ctx context.Context, in ItemInput) (Item, error) {
	clean, err := validateItemInput(in)
	if err != nil {
		return Item{}, err
	}
	var it Item
	err = s.pool.QueryRow(ctx, `
		INSERT INTO items (name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps, track_stock, stock_qty, low_stock_threshold)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::numeric, $11::numeric)
		RETURNING id, name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps,
		          track_stock, stock_qty::float8, low_stock_threshold::float8, created_at, updated_at
	`,
		clean.Name, clean.Description, clean.SKU, clean.HSNCode, clean.Unit,
		clean.PriceCents, clean.PriceMode, clean.GSTRateBPS,
		clean.TrackStock, fmt.Sprintf("%.2f", clean.StockQty), fmt.Sprintf("%.2f", clean.LowStockThreshold),
	).Scan(
		&it.ID, &it.Name, &it.Description, &it.SKU, &it.HSNCode, &it.Unit,
		&it.PriceCents, &it.PriceMode, &it.GSTRateBPS,
		&it.TrackStock, &it.StockQty, &it.LowStockThreshold, &it.CreatedAt, &it.UpdatedAt,
	)
	if err != nil {
		return Item{}, err
	}
	if err := populateItemBreakdown(&it); err != nil {
		return Item{}, err
	}
	return it, nil
}

func (s *Store) UpdateItem(ctx context.Context, id int64, in ItemInput) (Item, error) {
	clean, err := validateItemInput(in)
	if err != nil {
		return Item{}, err
	}
	var it Item
	err = s.pool.QueryRow(ctx, `
		UPDATE items
		SET name = $1, description = $2, sku = $3, hsn_code = $4, unit = $5,
		    price_cents = $6, price_mode = $7, gst_rate_bps = $8,
		    track_stock = $9, stock_qty = $10::numeric, low_stock_threshold = $11::numeric,
		    updated_at = NOW()
		WHERE id = $12
		RETURNING id, name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps,
		          track_stock, stock_qty::float8, low_stock_threshold::float8, created_at, updated_at
	`,
		clean.Name, clean.Description, clean.SKU, clean.HSNCode, clean.Unit,
		clean.PriceCents, clean.PriceMode, clean.GSTRateBPS,
		clean.TrackStock, fmt.Sprintf("%.2f", clean.StockQty), fmt.Sprintf("%.2f", clean.LowStockThreshold), id,
	).Scan(
		&it.ID, &it.Name, &it.Description, &it.SKU, &it.HSNCode, &it.Unit,
		&it.PriceCents, &it.PriceMode, &it.GSTRateBPS,
		&it.TrackStock, &it.StockQty, &it.LowStockThreshold, &it.CreatedAt, &it.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}
	if err := populateItemBreakdown(&it); err != nil {
		return Item{}, err
	}
	return it, nil
}

func (s *Store) CreateItemsBulk(ctx context.Context, inputs []ItemInput) ([]Item, error) {
	if len(inputs) == 0 {
		return nil, fmt.Errorf("%w: at least one item is required", ErrInvalid)
	}
	if len(inputs) > 500 {
		return nil, fmt.Errorf("%w: cannot import more than 500 items at once", ErrInvalid)
	}

	cleaned := make([]ItemInput, len(inputs))
	for i, in := range inputs {
		c, err := validateItemInput(in)
		if err != nil {
			return nil, fmt.Errorf("%w: row %d: %v", ErrInvalid, i+1, strings.TrimPrefix(err.Error(), "invalid input: "))
		}
		cleaned[i] = c
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	created := make([]Item, 0, len(cleaned))
	for _, clean := range cleaned {
		var it Item
		if err := tx.QueryRow(ctx, `
			INSERT INTO items (name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps, track_stock, stock_qty, low_stock_threshold)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::numeric, $11::numeric)
			RETURNING id, name, description, sku, hsn_code, unit, price_cents, price_mode, gst_rate_bps,
			          track_stock, stock_qty::float8, low_stock_threshold::float8, created_at, updated_at
		`,
			clean.Name, clean.Description, clean.SKU, clean.HSNCode, clean.Unit,
			clean.PriceCents, clean.PriceMode, clean.GSTRateBPS,
			clean.TrackStock, fmt.Sprintf("%.2f", clean.StockQty), fmt.Sprintf("%.2f", clean.LowStockThreshold),
		).Scan(
			&it.ID, &it.Name, &it.Description, &it.SKU, &it.HSNCode, &it.Unit,
			&it.PriceCents, &it.PriceMode, &it.GSTRateBPS,
			&it.TrackStock, &it.StockQty, &it.LowStockThreshold, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if err := populateItemBreakdown(&it); err != nil {
			return nil, err
		}
		created = append(created, it)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Store) DeleteItem(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM items WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- Dashboard ----------

func (s *Store) GetDashboard(ctx context.Context) (DashboardSummary, error) {
	var d DashboardSummary

	if err := s.pool.QueryRow(ctx, `SELECT default_currency FROM settings WHERE id = 1`).Scan(&d.DefaultCurrency); err != nil {
		return d, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM customers`).Scan(&d.CustomerCount); err != nil {
		return d, err
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int, COUNT(*) FILTER (WHERE track_stock = TRUE AND stock_qty <= low_stock_threshold)::int
		FROM items
	`).Scan(&d.ItemCount, &d.LowStockCount); err != nil {
		return d, err
	}

	rows, err := s.pool.Query(ctx, `
		WITH paid AS (
			SELECT invoice_id, COALESCE(SUM(amount_cents), 0)::bigint AS paid_cents
			FROM payments GROUP BY invoice_id
		),
		credited AS (
			SELECT invoice_id, COALESCE(SUM(total_cents), 0)::bigint AS credited_cents
			FROM credit_notes GROUP BY invoice_id
		),
		inv AS (
			SELECT i.currency, i.status, i.due_date, i.total_cents,
			       COALESCE(p.paid_cents, 0)::bigint AS paid_cents,
			       COALESCE(cr.credited_cents, 0)::bigint AS credited_cents,
			       GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0)::bigint AS balance_cents
			FROM invoices i
			LEFT JOIN paid p ON p.invoice_id = i.id
			LEFT JOIN credited cr ON cr.invoice_id = i.id
		)
		SELECT currency,
		       COUNT(*) FILTER (WHERE status <> 'quote')::int,
		       COUNT(*) FILTER (WHERE status = 'quote')::int,
		       COUNT(*) FILTER (WHERE status = 'draft')::int,
		       COUNT(*) FILTER (WHERE status = 'sent')::int,
		       COUNT(*) FILTER (WHERE status = 'paid')::int,
		       COUNT(*) FILTER (WHERE status = 'void')::int,
		       COUNT(*) FILTER (WHERE status = 'sent' AND balance_cents > 0 AND due_date < CURRENT_DATE)::int,
		       COALESCE(SUM(CASE WHEN status NOT IN ('void','quote') THEN paid_cents ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN status = 'sent' THEN balance_cents ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN status = 'sent' AND balance_cents > 0 AND due_date < CURRENT_DATE THEN balance_cents ELSE 0 END), 0)::bigint
		FROM inv
		GROUP BY currency
		ORDER BY currency
	`)
	if err != nil {
		return d, err
	}
	defer rows.Close()

	d.ByCurrency = []CurrencyTotals{}
	for rows.Next() {
		var ct CurrencyTotals
		var total, quote, draft, sent, paid, voidC, overdue int
		if err := rows.Scan(
			&ct.Currency, &total, &quote, &draft, &sent, &paid, &voidC, &overdue,
			&ct.PaidCents, &ct.OutstandingCents, &ct.OverdueCents,
		); err != nil {
			return d, err
		}
		d.TotalInvoices += total
		d.QuoteCount += quote
		d.DraftCount += draft
		d.SentCount += sent
		d.PaidCount += paid
		d.VoidCount += voidC
		d.OverdueCount += overdue
		d.ByCurrency = append(d.ByCurrency, ct)
		if ct.Currency == d.DefaultCurrency {
			d.PaidCents = ct.PaidCents
			d.OutstandingCents = ct.OutstandingCents
			d.OverdueCents = ct.OverdueCents
		}
	}
	return d, rows.Err()
}

// ---------- Customers ----------

func (s *Store) ListCustomers(ctx context.Context, query string) ([]Customer, error) {
	q := strings.TrimSpace(query)
	rows, err := s.pool.Query(ctx, `
		WITH paid AS (
			SELECT invoice_id, COALESCE(SUM(amount_cents), 0)::bigint AS paid_cents
			FROM payments GROUP BY invoice_id
		),
		credited AS (
			SELECT invoice_id, COALESCE(SUM(total_cents), 0)::bigint AS credited_cents
			FROM credit_notes GROUP BY invoice_id
		)
		SELECT c.id, c.name, c.company, c.email, c.phone, c.address, c.tax_id, c.state_code,
		       COUNT(i.id) FILTER (WHERE i.status <> 'quote')::int AS invoice_count,
		       COALESCE(SUM(CASE WHEN i.status NOT IN ('void','quote') THEN i.total_cents ELSE 0 END), 0)::bigint AS total_billed,
		       COALESCE(SUM(CASE WHEN i.status = 'sent' THEN GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0) ELSE 0 END), 0)::bigint AS balance_due,
		       c.created_at, c.updated_at
		FROM customers c
		LEFT JOIN invoices i ON i.customer_id = c.id
		LEFT JOIN paid p ON p.invoice_id = i.id
		LEFT JOIN credited cr ON cr.invoice_id = i.id
		WHERE ($1 = '' OR c.name ILIKE '%' || $1 || '%' OR c.company ILIKE '%' || $1 || '%' OR c.email ILIKE '%' || $1 || '%' OR c.tax_id ILIKE '%' || $1 || '%')
		GROUP BY c.id
		ORDER BY LOWER(c.name), c.id
	`, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Customer{}
	for rows.Next() {
		var c Customer
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Company, &c.Email, &c.Phone, &c.Address, &c.TaxID, &c.StateCode,
			&c.InvoiceCount, &c.TotalBilled, &c.BalanceDue, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) GetCustomer(ctx context.Context, id int64) (Customer, error) {
	var c Customer
	err := s.pool.QueryRow(ctx, `
		WITH paid AS (
			SELECT invoice_id, COALESCE(SUM(amount_cents), 0)::bigint AS paid_cents
			FROM payments GROUP BY invoice_id
		),
		credited AS (
			SELECT invoice_id, COALESCE(SUM(total_cents), 0)::bigint AS credited_cents
			FROM credit_notes GROUP BY invoice_id
		)
		SELECT c.id, c.name, c.company, c.email, c.phone, c.address, c.tax_id, c.state_code,
		       COUNT(i.id) FILTER (WHERE i.status <> 'quote')::int,
		       COALESCE(SUM(CASE WHEN i.status NOT IN ('void','quote') THEN i.total_cents ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.status = 'sent' THEN GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0) ELSE 0 END), 0)::bigint,
		       c.created_at, c.updated_at
		FROM customers c
		LEFT JOIN invoices i ON i.customer_id = c.id
		LEFT JOIN paid p ON p.invoice_id = i.id
		LEFT JOIN credited cr ON cr.invoice_id = i.id
		WHERE c.id = $1
		GROUP BY c.id
	`, id).Scan(
		&c.ID, &c.Name, &c.Company, &c.Email, &c.Phone, &c.Address, &c.TaxID, &c.StateCode,
		&c.InvoiceCount, &c.TotalBilled, &c.BalanceDue, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Customer{}, ErrNotFound
	}
	return c, err
}

func (s *Store) CreateCustomer(ctx context.Context, in CustomerInput) (Customer, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Customer{}, fmt.Errorf("%w: customer name is required", ErrInvalid)
	}
	taxID := strings.ToUpper(strings.TrimSpace(in.TaxID))
	sc := billing.ResolveStateCode(in.StateCode, taxID)
	var c Customer
	err := s.pool.QueryRow(ctx, `
		INSERT INTO customers (name, company, email, phone, address, tax_id, state_code)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, name, company, email, phone, address, tax_id, state_code, created_at, updated_at
	`,
		name, strings.TrimSpace(in.Company), strings.TrimSpace(in.Email),
		strings.TrimSpace(in.Phone), strings.TrimSpace(in.Address), taxID, sc,
	).Scan(
		&c.ID, &c.Name, &c.Company, &c.Email, &c.Phone, &c.Address, &c.TaxID, &c.StateCode,
		&c.CreatedAt, &c.UpdatedAt,
	)
	return c, err
}

func (s *Store) UpdateCustomer(ctx context.Context, id int64, in CustomerInput) (Customer, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Customer{}, fmt.Errorf("%w: customer name is required", ErrInvalid)
	}
	taxID := strings.ToUpper(strings.TrimSpace(in.TaxID))
	sc := billing.ResolveStateCode(in.StateCode, taxID)
	var c Customer
	err := s.pool.QueryRow(ctx, `
		UPDATE customers
		SET name = $1, company = $2, email = $3, phone = $4, address = $5, tax_id = $6, state_code = $7, updated_at = NOW()
		WHERE id = $8
		RETURNING id, name, company, email, phone, address, tax_id, state_code, created_at, updated_at
	`,
		name, strings.TrimSpace(in.Company), strings.TrimSpace(in.Email),
		strings.TrimSpace(in.Phone), strings.TrimSpace(in.Address), taxID, sc, id,
	).Scan(
		&c.ID, &c.Name, &c.Company, &c.Email, &c.Phone, &c.Address, &c.TaxID, &c.StateCode,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Customer{}, ErrNotFound
	}
	return c, err
}

func (s *Store) DeleteCustomer(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, id)
	if err != nil {
		if isPgCode(err, "23503") || isPgCode(err, "23001") {
			return fmt.Errorf("%w: cannot delete customer with existing invoices", ErrConflict)
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- Invoices & Quotes ----------

func (s *Store) ListInvoices(ctx context.Context, statusFilter, query string, customerID int64) ([]Invoice, error) {
	st := strings.ToLower(strings.TrimSpace(statusFilter))
	if st == "all" {
		st = ""
	}
	if st != "" && st != "quote" && st != "draft" && st != "sent" && st != "paid" && st != "void" && st != "overdue" {
		return nil, fmt.Errorf("%w: invalid status filter %q", ErrInvalid, statusFilter)
	}
	q := strings.TrimSpace(query)

	rows, err := s.pool.Query(ctx, `
		WITH paid AS (
			SELECT invoice_id, COALESCE(SUM(amount_cents), 0)::bigint AS paid_cents
			FROM payments GROUP BY invoice_id
		),
		credited AS (
			SELECT invoice_id, COALESCE(SUM(total_cents), 0)::bigint AS credited_cents
			FROM credit_notes GROUP BY invoice_id
		)
		SELECT i.id, i.invoice_number, i.customer_id, c.name, c.company, c.email,
		       i.status, i.currency, i.price_mode, i.tax_type, i.place_of_supply, i.issue_date, i.due_date,
		       i.subtotal_cents, i.discount_cents, i.taxable_cents, i.tax_rate_bps,
		       i.tax_cents, i.cgst_cents, i.sgst_cents, i.igst_cents, i.round_off_cents, i.total_cents,
		       COALESCE(cr.credited_cents, 0)::bigint AS credited_cents,
		       COALESCE(p.paid_cents, 0)::bigint AS amount_paid_cents,
		       GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0)::bigint AS balance_due_cents,
		       (i.status = 'sent' AND GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0) > 0 AND i.due_date < CURRENT_DATE) AS is_overdue,
		       i.notes, i.created_at, i.updated_at
		FROM invoices i
		JOIN customers c ON c.id = i.customer_id
		LEFT JOIN paid p ON p.invoice_id = i.id
		LEFT JOIN credited cr ON cr.invoice_id = i.id
		WHERE ($1 = 0 OR i.customer_id = $1)
		  AND (
		      ($2 = '' AND i.status <> 'quote')
		      OR ($2 = 'overdue' AND i.status = 'sent' AND GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0) > 0 AND i.due_date < CURRENT_DATE)
		      OR ($2 <> '' AND $2 <> 'overdue' AND i.status = $2)
		  )
		  AND (
		      $3 = ''
		      OR i.invoice_number ILIKE '%' || $3 || '%'
		      OR c.name ILIKE '%' || $3 || '%'
		      OR c.company ILIKE '%' || $3 || '%'
		  )
		ORDER BY i.issue_date DESC, i.id DESC
	`, customerID, st, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Invoice{}
	for rows.Next() {
		var inv Invoice
		var issueDate, dueDate time.Time
		if err := rows.Scan(
			&inv.ID, &inv.InvoiceNumber, &inv.CustomerID, &inv.CustomerName, &inv.Company, &inv.CustomerEmail,
			&inv.Status, &inv.Currency, &inv.PriceMode, &inv.TaxType, &inv.PlaceOfSupply, &issueDate, &dueDate,
			&inv.SubtotalCents, &inv.DiscountCents, &inv.TaxableCents, &inv.TaxRateBPS,
			&inv.TaxCents, &inv.CGSTCents, &inv.SGSTCents, &inv.IGSTCents, &inv.RoundOffCents, &inv.TotalCents,
			&inv.CreditedCents, &inv.AmountPaid, &inv.BalanceDue, &inv.IsOverdue,
			&inv.Notes, &inv.CreatedAt, &inv.UpdatedAt,
		); err != nil {
			return nil, err
		}
		inv.IssueDate = issueDate.Format("2006-01-02")
		inv.DueDate = dueDate.Format("2006-01-02")
		list = append(list, inv)
	}
	return list, rows.Err()
}

func (s *Store) GetInvoice(ctx context.Context, id int64) (Invoice, error) {
	var inv Invoice
	var cust Customer
	var issueDate, dueDate time.Time

	err := s.pool.QueryRow(ctx, `
		WITH paid AS (
			SELECT COALESCE(SUM(amount_cents), 0)::bigint AS paid_cents
			FROM payments WHERE invoice_id = $1
		),
		credited AS (
			SELECT COALESCE(SUM(total_cents), 0)::bigint AS credited_cents
			FROM credit_notes WHERE invoice_id = $1
		)
		SELECT i.id, i.invoice_number, i.customer_id,
		       c.id, c.name, c.company, c.email, c.phone, c.address, c.tax_id, c.state_code,
		       i.status, i.currency, i.price_mode, i.tax_type, i.place_of_supply, i.issue_date, i.due_date,
		       i.subtotal_cents, i.discount_cents, i.taxable_cents, i.tax_rate_bps,
		       i.tax_cents, i.cgst_cents, i.sgst_cents, i.igst_cents, i.round_off_cents, i.total_cents,
		       cr.credited_cents, p.paid_cents,
		       GREATEST(i.total_cents - p.paid_cents - cr.credited_cents, 0)::bigint,
		       (i.status = 'sent' AND GREATEST(i.total_cents - p.paid_cents - cr.credited_cents, 0) > 0 AND i.due_date < CURRENT_DATE),
		       i.notes, i.created_at, i.updated_at
		FROM invoices i
		JOIN customers c ON c.id = i.customer_id
		CROSS JOIN paid p
		CROSS JOIN credited cr
		WHERE i.id = $1
	`, id).Scan(
		&inv.ID, &inv.InvoiceNumber, &inv.CustomerID,
		&cust.ID, &cust.Name, &cust.Company, &cust.Email, &cust.Phone, &cust.Address, &cust.TaxID, &cust.StateCode,
		&inv.Status, &inv.Currency, &inv.PriceMode, &inv.TaxType, &inv.PlaceOfSupply, &issueDate, &dueDate,
		&inv.SubtotalCents, &inv.DiscountCents, &inv.TaxableCents, &inv.TaxRateBPS,
		&inv.TaxCents, &inv.CGSTCents, &inv.SGSTCents, &inv.IGSTCents, &inv.RoundOffCents, &inv.TotalCents,
		&inv.CreditedCents, &inv.AmountPaid, &inv.BalanceDue, &inv.IsOverdue,
		&inv.Notes, &inv.CreatedAt, &inv.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}
	inv.IssueDate = issueDate.Format("2006-01-02")
	inv.DueDate = dueDate.Format("2006-01-02")
	inv.CustomerName = cust.Name
	inv.CustomerEmail = cust.Email
	inv.Company = cust.Company
	inv.Customer = &cust

	itemRows, err := s.pool.Query(ctx, `
		SELECT id, invoice_id, item_id, sort_order, description, hsn_code,
		       quantity::float8, unit_price_cents, gst_rate_bps, taxable_cents, tax_cents, line_total_cents
		FROM invoice_items WHERE invoice_id = $1 ORDER BY sort_order, id
	`, id)
	if err != nil {
		return Invoice{}, err
	}
	defer itemRows.Close()
	inv.Items = []InvoiceItem{}
	for itemRows.Next() {
		var it InvoiceItem
		if err := itemRows.Scan(
			&it.ID, &it.InvoiceID, &it.ItemID, &it.SortOrder, &it.Description, &it.HSNCode,
			&it.Quantity, &it.UnitPriceCents, &it.GSTRateBPS, &it.TaxableCents, &it.TaxCents, &it.LineTotalCents,
		); err != nil {
			return Invoice{}, err
		}
		inv.Items = append(inv.Items, it)
	}
	if err := itemRows.Err(); err != nil {
		return Invoice{}, err
	}

	payRows, err := s.pool.Query(ctx, `
		SELECT id, invoice_id, amount_cents, paid_at, method, reference, note, created_at
		FROM payments WHERE invoice_id = $1 ORDER BY paid_at DESC, id DESC
	`, id)
	if err != nil {
		return Invoice{}, err
	}
	defer payRows.Close()
	inv.Payments = []Payment{}
	for payRows.Next() {
		var p Payment
		var paidAt time.Time
		if err := payRows.Scan(&p.ID, &p.InvoiceID, &p.AmountCents, &paidAt, &p.Method, &p.Reference, &p.Note, &p.CreatedAt); err != nil {
			return Invoice{}, err
		}
		p.PaidAt = paidAt.Format("2006-01-02")
		inv.Payments = append(inv.Payments, p)
	}
	if err := payRows.Err(); err != nil {
		return Invoice{}, err
	}

	cnRows, err := s.pool.Query(ctx, `
		SELECT id, credit_note_number, invoice_id, customer_id, issue_date, reason,
		       taxable_cents, tax_rate_bps, tax_cents, total_cents, created_at
		FROM credit_notes WHERE invoice_id = $1 ORDER BY issue_date DESC, id DESC
	`, id)
	if err != nil {
		return Invoice{}, err
	}
	defer cnRows.Close()
	inv.CreditNotes = []CreditNote{}
	for cnRows.Next() {
		var cn CreditNote
		var cnDate time.Time
		if err := cnRows.Scan(
			&cn.ID, &cn.CreditNoteNumber, &cn.InvoiceID, &cn.CustomerID, &cnDate, &cn.Reason,
			&cn.TaxableCents, &cn.TaxRateBPS, &cn.TaxCents, &cn.TotalCents, &cn.CreatedAt,
		); err != nil {
			return Invoice{}, err
		}
		cn.IssueDate = cnDate.Format("2006-01-02")
		inv.CreditNotes = append(inv.CreditNotes, cn)
	}
	if err := cnRows.Err(); err != nil {
		return Invoice{}, err
	}

	logRows, err := s.pool.Query(ctx, `
		SELECT id, invoice_id, recipient, subject, status, error, sent_at
		FROM email_logs
		WHERE invoice_id = $1
		ORDER BY sent_at DESC, id DESC
		LIMIT 20
	`, id)
	if err != nil {
		return Invoice{}, err
	}
	defer logRows.Close()
	inv.EmailLogs = []EmailLog{}
	for logRows.Next() {
		var l EmailLog
		if err := logRows.Scan(&l.ID, &l.InvoiceID, &l.Recipient, &l.Subject, &l.Status, &l.Error, &l.SentAt); err != nil {
			return Invoice{}, err
		}
		inv.EmailLogs = append(inv.EmailLogs, l)
	}
	return inv, logRows.Err()
}

func (s *Store) RecordEmailLog(ctx context.Context, invoiceID int64, recipient, subject, status, errText string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO email_logs (invoice_id, recipient, subject, status, error)
		VALUES ($1, $2, $3, $4, $5)
	`, invoiceID, strings.TrimSpace(recipient), strings.TrimSpace(subject), status, strings.TrimSpace(errText))
	return err
}

func toLineInputs(items []InvoiceItemInput, defaultRateBPS int) []billing.LineInput {
	out := make([]billing.LineInput, len(items))
	for i, it := range items {
		rate := defaultRateBPS
		if it.GSTRateBPS != nil {
			rate = *it.GSTRateBPS
		}
		out[i] = billing.LineInput{
			ItemID:         it.ItemID,
			Description:    it.Description,
			HSNCode:        it.HSNCode,
			Quantity:       it.Quantity,
			UnitPriceCents: it.UnitPriceCents,
			GSTRateBPS:     rate,
		}
	}
	return out
}

func insertInvoiceItems(ctx context.Context, tx pgx.Tx, invoiceID int64, lines []billing.CalculatedLine) error {
	for i, line := range lines {
		qtyStr := fmt.Sprintf("%.2f", float64(line.QtyHundredths)/100.0)
		_, err := tx.Exec(ctx, `
			INSERT INTO invoice_items (
				invoice_id, item_id, sort_order, description, hsn_code,
				quantity, unit_price_cents, gst_rate_bps, taxable_cents, tax_cents, line_total_cents
			)
			VALUES ($1, $2, $3, $4, $5, $6::numeric, $7, $8, $9, $10, $11)
		`,
			invoiceID, line.ItemID, i, line.Description, line.HSNCode,
			qtyStr, line.UnitPriceCents, line.GSTRateBPS, line.TaxableCents, line.TaxCents, line.LineTotalCents,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateInvoice(ctx context.Context, in InvoiceInput) (Invoice, error) {
	if in.CustomerID <= 0 {
		return Invoice{}, fmt.Errorf("%w: customer is required", ErrInvalid)
	}
	status := "draft"
	if strings.TrimSpace(in.Status) != "" {
		st, err := billing.ValidateStatus(in.Status)
		if err != nil {
			return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if st == "paid" || st == "void" {
			return Invoice{}, fmt.Errorf("%w: new documents must start as quote, draft, or sent", ErrInvalid)
		}
		status = st
	}

	issueDate, err := parseDate(in.IssueDate)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: issue date: %v", ErrInvalid, err)
	}
	dueDate, err := parseDate(in.DueDate)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: due date: %v", ErrInvalid, err)
	}
	if dueDate.Before(issueDate) {
		return Invoice{}, fmt.Errorf("%w: due date cannot be before issue date", ErrInvalid)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invoice{}, err
	}
	defer tx.Rollback(ctx)

	var defCur, defTaxType, defPriceMode, sellerState string
	var defRateBPS int
	var defRoundOff bool
	if err := tx.QueryRow(ctx, `
		SELECT default_currency, default_tax_type, default_price_mode, default_tax_rate_bps, state_code, round_off_default
		FROM settings WHERE id = 1
	`).Scan(&defCur, &defTaxType, &defPriceMode, &defRateBPS, &sellerState, &defRoundOff); err != nil {
		return Invoice{}, err
	}

	var custState, custTaxID string
	err = tx.QueryRow(ctx, `SELECT state_code, tax_id FROM customers WHERE id = $1`, in.CustomerID).Scan(&custState, &custTaxID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, fmt.Errorf("%w: selected customer does not exist", ErrInvalid)
	}
	if err != nil {
		return Invoice{}, err
	}
	pos := billing.ResolveStateCode(in.PlaceOfSupply, "")
	if pos == "" {
		pos = billing.ResolveStateCode(custState, custTaxID)
	}
	if pos == "" {
		pos = sellerState
	}

	cur := strings.TrimSpace(in.Currency)
	if cur == "" {
		cur = defCur
	}
	cur, err = billing.NormalizeCurrency(cur)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	priceMode := strings.TrimSpace(in.PriceMode)
	if priceMode == "" {
		priceMode = defPriceMode
	}
	taxType := strings.TrimSpace(in.TaxType)
	if taxType == "" {
		if sellerState != "" && pos != "" && sellerState != pos {
			taxType = "igst"
		} else {
			taxType = defTaxType
		}
	}
	roundOff := defRoundOff
	if in.RoundOff != nil {
		roundOff = *in.RoundOff
	}
	fallbackRate := in.TaxRateBPS
	if fallbackRate == 0 && defRateBPS > 0 {
		fallbackRate = defRateBPS
	}

	totals, err := billing.CalculateInvoice(toLineInputs(in.Items, fallbackRate), in.DiscountCents, priceMode, taxType, roundOff)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	invNum := strings.TrimSpace(in.InvoiceNumber)
	if invNum == "" {
		if status == "quote" {
			var seq int
			if err := tx.QueryRow(ctx, `
				UPDATE settings SET next_quote_number = next_quote_number + 1, updated_at = NOW()
				WHERE id = 1 RETURNING next_quote_number - 1
			`).Scan(&seq); err != nil {
				return Invoice{}, err
			}
			invNum = billing.FormatQuoteNumber(issueDate.Year(), seq)
		} else {
			var prefix string
			var seq int
			if err := tx.QueryRow(ctx, `
				UPDATE settings SET next_invoice_number = next_invoice_number + 1, updated_at = NOW()
				WHERE id = 1 RETURNING invoice_prefix, next_invoice_number - 1
			`).Scan(&prefix, &seq); err != nil {
				return Invoice{}, err
			}
			invNum = billing.FormatInvoiceNumber(prefix, issueDate.Year(), seq)
		}
	}

	var initPay *PaymentInput
	var initPayDate time.Time
	var initPayMethod string
	if in.InitialPayment != nil && in.InitialPayment.AmountCents > 0 {
		if status == "quote" {
			return Invoice{}, fmt.Errorf("%w: cannot record payment on a quote", ErrInvalid)
		}
		if in.InitialPayment.AmountCents > totals.TotalCents {
			return Invoice{}, fmt.Errorf("%w: payment amount cannot exceed invoice total", ErrInvalid)
		}
		paidAtStr := strings.TrimSpace(in.InitialPayment.PaidAt)
		if paidAtStr == "" {
			initPayDate = issueDate
		} else {
			d, err := parseDate(paidAtStr)
			if err != nil {
				return Invoice{}, fmt.Errorf("%w: payment date: %v", ErrInvalid, err)
			}
			initPayDate = d
		}
		m, err := billing.ValidatePaymentMethod(in.InitialPayment.Method)
		if err != nil {
			return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		initPayMethod = m
		initPay = in.InitialPayment
		if initPay.AmountCents >= totals.TotalCents {
			status = "paid"
		} else if status == "draft" {
			status = "sent"
		}
	}

	deduct := shouldDeductStock(status)
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO invoices (
			invoice_number, customer_id, status, currency, price_mode, tax_type, place_of_supply,
			issue_date, due_date, subtotal_cents, discount_cents, taxable_cents, tax_rate_bps,
			tax_cents, cgst_cents, sgst_cents, igst_cents, round_off_cents, total_cents, stock_deducted, notes
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
		RETURNING id
	`,
		invNum, in.CustomerID, status, cur, totals.PriceMode, totals.TaxType, pos,
		issueDate, dueDate, totals.SubtotalCents, totals.DiscountCents, totals.TaxableCents, totals.TaxRateBPS,
		totals.TaxCents, totals.CGSTCents, totals.SGSTCents, totals.IGSTCents, totals.RoundOffCents, totals.TotalCents,
		deduct, strings.TrimSpace(in.Notes),
	).Scan(&id)
	if err != nil {
		if isPgCode(err, "23505") {
			return Invoice{}, fmt.Errorf("%w: document number %q already exists", ErrConflict, invNum)
		}
		return Invoice{}, err
	}

	if err := insertInvoiceItems(ctx, tx, id, totals.Lines); err != nil {
		return Invoice{}, err
	}
	if initPay != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO payments (invoice_id, amount_cents, paid_at, method, reference, note)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, id, initPay.AmountCents, initPayDate, initPayMethod, strings.TrimSpace(initPay.Reference), strings.TrimSpace(initPay.Note)); err != nil {
			return Invoice{}, err
		}
	}
	if deduct {
		if err := adjustStockTx(ctx, tx, id, -1); err != nil {
			return Invoice{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(ctx, id)
}

func (s *Store) UpdateInvoice(ctx context.Context, id int64, in InvoiceInput) (Invoice, error) {
	if in.CustomerID <= 0 {
		return Invoice{}, fmt.Errorf("%w: customer is required", ErrInvalid)
	}
	issueDate, err := parseDate(in.IssueDate)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: issue date: %v", ErrInvalid, err)
	}
	dueDate, err := parseDate(in.DueDate)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: due date: %v", ErrInvalid, err)
	}
	if dueDate.Before(issueDate) {
		return Invoice{}, fmt.Errorf("%w: due date cannot be before issue date", ErrInvalid)
	}
	cur, err := billing.NormalizeCurrency(in.Currency)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invoice{}, err
	}
	defer tx.Rollback(ctx)

	var currentNum, currentStatus, currentPriceMode, currentTaxType, currentPOS string
	var currentRoundOff int64
	var wasDeducted bool
	err = tx.QueryRow(ctx, `
		SELECT invoice_number, status, price_mode, tax_type, place_of_supply, round_off_cents, stock_deducted
		FROM invoices WHERE id = $1 FOR UPDATE
	`, id).Scan(&currentNum, &currentStatus, &currentPriceMode, &currentTaxType, &currentPOS, &currentRoundOff, &wasDeducted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}

	// Restore previous stock before replacing lines
	if wasDeducted {
		if err := adjustStockTx(ctx, tx, id, +1); err != nil {
			return Invoice{}, err
		}
	}

	priceMode := strings.TrimSpace(in.PriceMode)
	if priceMode == "" {
		priceMode = currentPriceMode
	}
	taxType := strings.TrimSpace(in.TaxType)
	if taxType == "" {
		taxType = currentTaxType
	}
	pos := billing.ResolveStateCode(in.PlaceOfSupply, "")
	if pos == "" {
		pos = currentPOS
	}
	roundOff := currentRoundOff != 0
	if in.RoundOff != nil {
		roundOff = *in.RoundOff
	}

	totals, err := billing.CalculateInvoice(toLineInputs(in.Items, in.TaxRateBPS), in.DiscountCents, priceMode, taxType, roundOff)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	var paidCents, creditedCents int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM payments WHERE invoice_id = $1`, id).Scan(&paidCents); err != nil {
		return Invoice{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(total_cents), 0)::bigint FROM credit_notes WHERE invoice_id = $1`, id).Scan(&creditedCents); err != nil {
		return Invoice{}, err
	}
	if totals.TotalCents < paidCents+creditedCents {
		return Invoice{}, fmt.Errorf("%w: invoice total cannot be less than payments + credit notes already applied", ErrInvalid)
	}

	invNum := strings.TrimSpace(in.InvoiceNumber)
	if invNum == "" {
		invNum = currentNum
	}
	newStatus := currentStatus
	if paidCents+creditedCents > 0 && totals.TotalCents == paidCents+creditedCents && currentStatus != "void" && currentStatus != "quote" {
		newStatus = "paid"
	} else if currentStatus == "paid" && totals.TotalCents > paidCents+creditedCents {
		newStatus = "sent"
	}
	nowDeducted := shouldDeductStock(newStatus)

	_, err = tx.Exec(ctx, `
		UPDATE invoices
		SET invoice_number = $1, customer_id = $2, status = $3, currency = $4, price_mode = $5, tax_type = $6,
		    place_of_supply = $7, issue_date = $8, due_date = $9, subtotal_cents = $10, discount_cents = $11,
		    taxable_cents = $12, tax_rate_bps = $13, tax_cents = $14, cgst_cents = $15, sgst_cents = $16,
		    igst_cents = $17, round_off_cents = $18, total_cents = $19, stock_deducted = $20, notes = $21, updated_at = NOW()
		WHERE id = $22
	`,
		invNum, in.CustomerID, newStatus, cur, totals.PriceMode, totals.TaxType, pos,
		issueDate, dueDate, totals.SubtotalCents, totals.DiscountCents, totals.TaxableCents, totals.TaxRateBPS,
		totals.TaxCents, totals.CGSTCents, totals.SGSTCents, totals.IGSTCents, totals.RoundOffCents, totals.TotalCents,
		nowDeducted, strings.TrimSpace(in.Notes), id,
	)
	if err != nil {
		if isPgCode(err, "23505") {
			return Invoice{}, fmt.Errorf("%w: document number %q already exists", ErrConflict, invNum)
		}
		return Invoice{}, err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM invoice_items WHERE invoice_id = $1`, id); err != nil {
		return Invoice{}, err
	}
	if err := insertInvoiceItems(ctx, tx, id, totals.Lines); err != nil {
		return Invoice{}, err
	}
	if nowDeducted {
		if err := adjustStockTx(ctx, tx, id, -1); err != nil {
			return Invoice{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(ctx, id)
}

func (s *Store) UpdateInvoiceStatus(ctx context.Context, id int64, rawStatus string) (Invoice, error) {
	target, err := billing.ValidateStatus(rawStatus)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invoice{}, err
	}
	defer tx.Rollback(ctx)

	var currentStatus string
	var totalCents int64
	var wasDeducted bool
	err = tx.QueryRow(ctx, `SELECT status, total_cents, stock_deducted FROM invoices WHERE id = $1 FOR UPDATE`, id).Scan(&currentStatus, &totalCents, &wasDeducted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}

	var paidCents, creditedCents int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM payments WHERE invoice_id = $1`, id).Scan(&paidCents); err != nil {
		return Invoice{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(total_cents), 0)::bigint FROM credit_notes WHERE invoice_id = $1`, id).Scan(&creditedCents); err != nil {
		return Invoice{}, err
	}

	switch target {
	case "paid":
		if currentStatus == "void" || currentStatus == "quote" {
			return Invoice{}, fmt.Errorf("%w: convert or reopen before marking paid", ErrInvalid)
		}
		balance := totalCents - paidCents - creditedCents
		if balance > 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO payments (invoice_id, amount_cents, paid_at, method, note)
				VALUES ($1, $2, CURRENT_DATE, 'upi', 'Marked paid')
			`, id, balance); err != nil {
				return Invoice{}, err
			}
		}
	case "void":
		if paidCents > 0 {
			return Invoice{}, fmt.Errorf("%w: delete recorded payments before voiding this invoice", ErrConflict)
		}
	case "draft", "sent":
		if currentStatus == "paid" && paidCents+creditedCents >= totalCents && totalCents > 0 {
			return Invoice{}, fmt.Errorf("%w: delete recorded payments before changing status from paid", ErrConflict)
		}
	}

	nowDeducted := shouldDeductStock(target)
	if !wasDeducted && nowDeducted {
		if err := adjustStockTx(ctx, tx, id, -1); err != nil {
			return Invoice{}, err
		}
	} else if wasDeducted && !nowDeducted {
		if err := adjustStockTx(ctx, tx, id, +1); err != nil {
			return Invoice{}, err
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE invoices SET status = $1, stock_deducted = $2, updated_at = NOW() WHERE id = $3`, target, nowDeducted, id); err != nil {
		return Invoice{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(ctx, id)
}

func (s *Store) ConvertQuoteToInvoice(ctx context.Context, id int64) (Invoice, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invoice{}, err
	}
	defer tx.Rollback(ctx)

	var currentStatus string
	var issueDate time.Time
	err = tx.QueryRow(ctx, `SELECT status, issue_date FROM invoices WHERE id = $1 FOR UPDATE`, id).Scan(&currentStatus, &issueDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}
	if currentStatus != "quote" {
		return Invoice{}, fmt.Errorf("%w: only estimates/quotes can be converted", ErrInvalid)
	}

	var prefix string
	var seq, termsDays int
	if err := tx.QueryRow(ctx, `
		UPDATE settings SET next_invoice_number = next_invoice_number + 1, updated_at = NOW()
		WHERE id = 1 RETURNING invoice_prefix, next_invoice_number - 1, default_payment_terms_days
	`).Scan(&prefix, &seq, &termsDays); err != nil {
		return Invoice{}, err
	}
	today := time.Now()
	due := today.AddDate(0, 0, termsDays)
	newNum := billing.FormatInvoiceNumber(prefix, today.Year(), seq)

	if _, err := tx.Exec(ctx, `
		UPDATE invoices
		SET invoice_number = $1, status = 'sent', issue_date = $2, due_date = $3, stock_deducted = TRUE, updated_at = NOW()
		WHERE id = $4
	`, newNum, today, due, id); err != nil {
		return Invoice{}, err
	}
	if err := adjustStockTx(ctx, tx, id, -1); err != nil {
		return Invoice{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(ctx, id)
}

func (s *Store) DuplicateInvoice(ctx context.Context, id int64) (Invoice, error) {
	orig, err := s.GetInvoice(ctx, id)
	if err != nil {
		return Invoice{}, err
	}
	st, err := s.GetSettings(ctx)
	if err != nil {
		return Invoice{}, err
	}
	today := time.Now()
	due := today.AddDate(0, 0, st.DefaultPaymentTermsDays)
	ro := orig.RoundOffCents != 0

	items := make([]InvoiceItemInput, len(orig.Items))
	for i, it := range orig.Items {
		rate := it.GSTRateBPS
		items[i] = InvoiceItemInput{
			ItemID: it.ItemID, Description: it.Description, HSNCode: it.HSNCode,
			Quantity: it.Quantity, UnitPriceCents: it.UnitPriceCents, GSTRateBPS: &rate,
		}
	}
	status := "draft"
	if orig.Status == "quote" {
		status = "quote"
	}
	return s.CreateInvoice(ctx, InvoiceInput{
		CustomerID: orig.CustomerID, Status: status, Currency: orig.Currency,
		PriceMode: orig.PriceMode, TaxType: orig.TaxType, PlaceOfSupply: orig.PlaceOfSupply,
		IssueDate: today.Format("2006-01-02"), DueDate: due.Format("2006-01-02"),
		DiscountCents: orig.DiscountCents, TaxRateBPS: orig.TaxRateBPS, RoundOff: &ro,
		Notes: orig.Notes, Items: items,
	})
}

func (s *Store) DeleteInvoice(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var wasDeducted bool
	err = tx.QueryRow(ctx, `SELECT stock_deducted FROM invoices WHERE id = $1 FOR UPDATE`, id).Scan(&wasDeducted)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if wasDeducted {
		if err := adjustStockTx(ctx, tx, id, +1); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM invoices WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---------- Payments ----------

func (s *Store) RecordPayment(ctx context.Context, invoiceID int64, in PaymentInput) (Invoice, error) {
	if in.AmountCents <= 0 {
		return Invoice{}, fmt.Errorf("%w: payment amount must be greater than zero", ErrInvalid)
	}
	paidAtStr := strings.TrimSpace(in.PaidAt)
	if paidAtStr == "" {
		paidAtStr = time.Now().Format("2006-01-02")
	}
	paidAt, err := parseDate(paidAtStr)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: payment date: %v", ErrInvalid, err)
	}
	method, err := billing.ValidatePaymentMethod(in.Method)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invoice{}, err
	}
	defer tx.Rollback(ctx)

	var status string
	var totalCents int64
	var wasDeducted bool
	err = tx.QueryRow(ctx, `SELECT status, total_cents, stock_deducted FROM invoices WHERE id = $1 FOR UPDATE`, invoiceID).Scan(&status, &totalCents, &wasDeducted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}
	if status == "void" || status == "quote" {
		return Invoice{}, fmt.Errorf("%w: cannot record payment on a quote or voided invoice", ErrInvalid)
	}

	var paidCents, creditedCents int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM payments WHERE invoice_id = $1`, invoiceID).Scan(&paidCents); err != nil {
		return Invoice{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(total_cents), 0)::bigint FROM credit_notes WHERE invoice_id = $1`, invoiceID).Scan(&creditedCents); err != nil {
		return Invoice{}, err
	}
	balance := totalCents - paidCents - creditedCents
	if balance <= 0 {
		return Invoice{}, fmt.Errorf("%w: invoice is already fully settled", ErrConflict)
	}
	if in.AmountCents > balance {
		return Invoice{}, fmt.Errorf("%w: payment exceeds remaining balance", ErrInvalid)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO payments (invoice_id, amount_cents, paid_at, method, reference, note)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, invoiceID, in.AmountCents, paidAt, method, strings.TrimSpace(in.Reference), strings.TrimSpace(in.Note)); err != nil {
		return Invoice{}, err
	}

	newStatus := status
	if paidCents+creditedCents+in.AmountCents >= totalCents {
		newStatus = "paid"
	} else if status == "draft" {
		newStatus = "sent"
	}
	if newStatus != status {
		if !wasDeducted && shouldDeductStock(newStatus) {
			if err := adjustStockTx(ctx, tx, invoiceID, -1); err != nil {
				return Invoice{}, err
			}
			wasDeducted = true
		}
		if _, err := tx.Exec(ctx, `UPDATE invoices SET status = $1, stock_deducted = $2, updated_at = NOW() WHERE id = $3`, newStatus, wasDeducted, invoiceID); err != nil {
			return Invoice{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(ctx, invoiceID)
}

func (s *Store) DeletePayment(ctx context.Context, invoiceID, paymentID int64) (Invoice, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invoice{}, err
	}
	defer tx.Rollback(ctx)

	var status string
	var totalCents int64
	err = tx.QueryRow(ctx, `SELECT status, total_cents FROM invoices WHERE id = $1 FOR UPDATE`, invoiceID).Scan(&status, &totalCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM payments WHERE id = $1 AND invoice_id = $2`, paymentID, invoiceID)
	if err != nil {
		return Invoice{}, err
	}
	if tag.RowsAffected() == 0 {
		return Invoice{}, ErrNotFound
	}

	var paidCents, creditedCents int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM payments WHERE invoice_id = $1`, invoiceID).Scan(&paidCents); err != nil {
		return Invoice{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(total_cents), 0)::bigint FROM credit_notes WHERE invoice_id = $1`, invoiceID).Scan(&creditedCents); err != nil {
		return Invoice{}, err
	}
	if status == "paid" && paidCents+creditedCents < totalCents {
		if _, err := tx.Exec(ctx, `UPDATE invoices SET status = 'sent', updated_at = NOW() WHERE id = $1`, invoiceID); err != nil {
			return Invoice{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(ctx, invoiceID)
}

// ---------- Credit Notes / Returns ----------

func (s *Store) CreateCreditNote(ctx context.Context, invoiceID int64, in CreditNoteInput) (Invoice, error) {
	if in.TotalCents <= 0 {
		return Invoice{}, fmt.Errorf("%w: credit note amount must be greater than zero", ErrInvalid)
	}
	issueDateStr := strings.TrimSpace(in.IssueDate)
	if issueDateStr == "" {
		issueDateStr = time.Now().Format("2006-01-02")
	}
	issueDate, err := parseDate(issueDateStr)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invoice{}, err
	}
	defer tx.Rollback(ctx)

	var status string
	var custID, totalCents int64
	var invTaxRate int
	err = tx.QueryRow(ctx, `
		SELECT status, customer_id, total_cents, tax_rate_bps FROM invoices WHERE id = $1 FOR UPDATE
	`, invoiceID).Scan(&status, &custID, &totalCents, &invTaxRate)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}
	if status == "quote" || status == "void" {
		return Invoice{}, fmt.Errorf("%w: cannot issue credit note for a quote or voided invoice", ErrInvalid)
	}

	var existingCredited int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(total_cents), 0)::bigint FROM credit_notes WHERE invoice_id = $1`, invoiceID).Scan(&existingCredited); err != nil {
		return Invoice{}, err
	}
	if existingCredited+in.TotalCents > totalCents {
		return Invoice{}, fmt.Errorf("%w: credit note exceeds invoice total", ErrInvalid)
	}

	rate := invTaxRate
	if in.TaxRateBPS != nil {
		rate = *in.TaxRateBPS
	}
	br, err := billing.ComputeGSTBreakdown(in.TotalCents, rate, "inclusive")
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	var seq int
	if err := tx.QueryRow(ctx, `
		UPDATE settings SET next_credit_note_number = next_credit_note_number + 1, updated_at = NOW()
		WHERE id = 1 RETURNING next_credit_note_number - 1
	`).Scan(&seq); err != nil {
		return Invoice{}, err
	}
	cnNum := billing.FormatCreditNoteNumber(issueDate.Year(), seq)

	if _, err := tx.Exec(ctx, `
		INSERT INTO credit_notes (
			credit_note_number, invoice_id, customer_id, issue_date, reason,
			taxable_cents, tax_rate_bps, tax_cents, total_cents
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, cnNum, invoiceID, custID, issueDate, strings.TrimSpace(in.Reason), br.BaseCents, rate, br.TaxCents, br.TotalCents); err != nil {
		return Invoice{}, err
	}

	var paidCents int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM payments WHERE invoice_id = $1`, invoiceID).Scan(&paidCents); err != nil {
		return Invoice{}, err
	}
	if status != "paid" && paidCents+existingCredited+in.TotalCents >= totalCents {
		if _, err := tx.Exec(ctx, `UPDATE invoices SET status = 'paid', updated_at = NOW() WHERE id = $1`, invoiceID); err != nil {
			return Invoice{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(ctx, invoiceID)
}

func (s *Store) DeleteCreditNote(ctx context.Context, invoiceID, cnID int64) (Invoice, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invoice{}, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `DELETE FROM credit_notes WHERE id = $1 AND invoice_id = $2`, cnID, invoiceID)
	if err != nil {
		return Invoice{}, err
	}
	if tag.RowsAffected() == 0 {
		return Invoice{}, ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(ctx, invoiceID)
}

// ---------- Expenses / Purchase Bills ----------

func (s *Store) ListExpenses(ctx context.Context, monthFilter, query string) ([]Expense, error) {
	m := strings.TrimSpace(monthFilter)
	q := strings.TrimSpace(query)
	rows, err := s.pool.Query(ctx, `
		SELECT id, vendor, bill_number, bill_date, category, gstin, price_mode,
		       entered_cents, taxable_cents, gst_rate_bps, gst_cents, total_cents, notes, created_at, updated_at
		FROM expenses
		WHERE ($1 = '' OR TO_CHAR(bill_date, 'YYYY-MM') = $1 OR TO_CHAR(bill_date, 'YYYY') = $1)
		  AND ($2 = '' OR vendor ILIKE '%' || $2 || '%' OR bill_number ILIKE '%' || $2 || '%' OR category ILIKE '%' || $2 || '%')
		ORDER BY bill_date DESC, id DESC
	`, m, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Expense{}
	for rows.Next() {
		var e Expense
		var d time.Time
		if err := rows.Scan(
			&e.ID, &e.Vendor, &e.BillNumber, &d, &e.Category, &e.GSTIN, &e.PriceMode,
			&e.EnteredCents, &e.TaxableCents, &e.GSTRateBPS, &e.GSTCents, &e.TotalCents, &e.Notes, &e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			return nil, err
		}
		e.BillDate = d.Format("2006-01-02")
		list = append(list, e)
	}
	return list, rows.Err()
}

func validateExpenseInput(in ExpenseInput) (ExpenseInput, time.Time, billing.GSTBreakdown, error) {
	vendor := strings.TrimSpace(in.Vendor)
	if vendor == "" {
		return ExpenseInput{}, time.Time{}, billing.GSTBreakdown{}, fmt.Errorf("%w: vendor name is required", ErrInvalid)
	}
	billDate, err := parseDate(in.BillDate)
	if err != nil {
		return ExpenseInput{}, time.Time{}, billing.GSTBreakdown{}, fmt.Errorf("%w: bill date: %v", ErrInvalid, err)
	}
	cat := strings.TrimSpace(in.Category)
	if cat == "" {
		cat = "Purchase"
	}
	mode, err := billing.ValidatePriceMode(in.PriceMode)
	if err != nil {
		return ExpenseInput{}, time.Time{}, billing.GSTBreakdown{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	br, err := billing.ComputeGSTBreakdown(in.EnteredCents, in.GSTRateBPS, mode)
	if err != nil {
		return ExpenseInput{}, time.Time{}, billing.GSTBreakdown{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	clean := ExpenseInput{
		Vendor: vendor, BillNumber: strings.TrimSpace(in.BillNumber), BillDate: billDate.Format("2006-01-02"),
		Category: cat, GSTIN: strings.ToUpper(strings.TrimSpace(in.GSTIN)), PriceMode: mode,
		EnteredCents: in.EnteredCents, GSTRateBPS: in.GSTRateBPS, Notes: strings.TrimSpace(in.Notes),
	}
	return clean, billDate, br, nil
}

func (s *Store) CreateExpense(ctx context.Context, in ExpenseInput) (Expense, error) {
	clean, billDate, br, err := validateExpenseInput(in)
	if err != nil {
		return Expense{}, err
	}
	var e Expense
	var d time.Time
	err = s.pool.QueryRow(ctx, `
		INSERT INTO expenses (
			vendor, bill_number, bill_date, category, gstin, price_mode,
			entered_cents, taxable_cents, gst_rate_bps, gst_cents, total_cents, notes
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING id, vendor, bill_number, bill_date, category, gstin, price_mode,
		          entered_cents, taxable_cents, gst_rate_bps, gst_cents, total_cents, notes, created_at, updated_at
	`,
		clean.Vendor, clean.BillNumber, billDate, clean.Category, clean.GSTIN, clean.PriceMode,
		clean.EnteredCents, br.BaseCents, clean.GSTRateBPS, br.TaxCents, br.TotalCents, clean.Notes,
	).Scan(
		&e.ID, &e.Vendor, &e.BillNumber, &d, &e.Category, &e.GSTIN, &e.PriceMode,
		&e.EnteredCents, &e.TaxableCents, &e.GSTRateBPS, &e.GSTCents, &e.TotalCents, &e.Notes, &e.CreatedAt, &e.UpdatedAt,
	)
	e.BillDate = d.Format("2006-01-02")
	return e, err
}

func (s *Store) UpdateExpense(ctx context.Context, id int64, in ExpenseInput) (Expense, error) {
	clean, billDate, br, err := validateExpenseInput(in)
	if err != nil {
		return Expense{}, err
	}
	var e Expense
	var d time.Time
	err = s.pool.QueryRow(ctx, `
		UPDATE expenses
		SET vendor = $1, bill_number = $2, bill_date = $3, category = $4, gstin = $5, price_mode = $6,
		    entered_cents = $7, taxable_cents = $8, gst_rate_bps = $9, gst_cents = $10, total_cents = $11,
		    notes = $12, updated_at = NOW()
		WHERE id = $13
		RETURNING id, vendor, bill_number, bill_date, category, gstin, price_mode,
		          entered_cents, taxable_cents, gst_rate_bps, gst_cents, total_cents, notes, created_at, updated_at
	`,
		clean.Vendor, clean.BillNumber, billDate, clean.Category, clean.GSTIN, clean.PriceMode,
		clean.EnteredCents, br.BaseCents, clean.GSTRateBPS, br.TaxCents, br.TotalCents, clean.Notes, id,
	).Scan(
		&e.ID, &e.Vendor, &e.BillNumber, &d, &e.Category, &e.GSTIN, &e.PriceMode,
		&e.EnteredCents, &e.TaxableCents, &e.GSTRateBPS, &e.GSTCents, &e.TotalCents, &e.Notes, &e.CreatedAt, &e.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Expense{}, ErrNotFound
	}
	e.BillDate = d.Format("2006-01-02")
	return e, err
}

func (s *Store) DeleteExpense(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM expenses WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- Reports & GSTR-1 ----------

func (s *Store) GetReport(ctx context.Context, period string) (ReportSummary, error) {
	p := strings.TrimSpace(period) // "", "YYYY-MM", or "YYYY"
	rep := ReportSummary{
		Period:        p,
		Slabs:         []GSTSlabRow{},
		B2B:           []GSTR1B2BRow{},
		B2CS:          []GSTR1B2CSRow{},
		TopItems:      []TopItemRow{},
		CustomerAging: []CustomerAgingRow{},
	}
	if err := s.pool.QueryRow(ctx, `SELECT default_currency FROM settings WHERE id = 1`).Scan(&rep.Currency); err != nil {
		return rep, err
	}

	// Invoice totals
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE c.tax_id <> '')::int,
		       COUNT(*) FILTER (WHERE c.tax_id = '')::int,
		       COALESCE(SUM(i.total_cents), 0)::bigint,
		       COALESCE(SUM(i.taxable_cents), 0)::bigint,
		       COALESCE(SUM(i.tax_cents), 0)::bigint,
		       COALESCE(SUM(i.cgst_cents), 0)::bigint,
		       COALESCE(SUM(i.sgst_cents), 0)::bigint,
		       COALESCE(SUM(i.igst_cents), 0)::bigint
		FROM invoices i
		JOIN customers c ON c.id = i.customer_id
		WHERE i.status NOT IN ('quote', 'draft', 'void')
		  AND ($1 = '' OR TO_CHAR(i.issue_date, 'YYYY-MM') = $1 OR TO_CHAR(i.issue_date, 'YYYY') = $1)
	`, p).Scan(
		&rep.InvoiceCount, &rep.B2BCount, &rep.B2CCount,
		&rep.GrossSalesCents, &rep.OutputTaxable, &rep.OutputGSTCents,
		&rep.OutputCGSTCents, &rep.OutputSGSTCents, &rep.OutputIGSTCents,
	); err != nil {
		return rep, err
	}

	// Credit notes
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(total_cents), 0)::bigint, COALESCE(SUM(tax_cents), 0)::bigint
		FROM credit_notes
		WHERE ($1 = '' OR TO_CHAR(issue_date, 'YYYY-MM') = $1 OR TO_CHAR(issue_date, 'YYYY') = $1)
	`, p).Scan(&rep.CreditNotesCents, &rep.CreditGSTCents); err != nil {
		return rep, err
	}

	// Expenses & Input GST (ITC)
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int, COALESCE(SUM(total_cents), 0)::bigint, COALESCE(SUM(gst_cents), 0)::bigint
		FROM expenses
		WHERE ($1 = '' OR TO_CHAR(bill_date, 'YYYY-MM') = $1 OR TO_CHAR(bill_date, 'YYYY') = $1)
	`, p).Scan(&rep.ExpenseCount, &rep.ExpensesCents, &rep.InputGSTCents); err != nil {
		return rep, err
	}

	rep.NetSalesCents = rep.GrossSalesCents - rep.CreditNotesCents
	rep.NetGSTPayable = rep.OutputGSTCents - rep.CreditGSTCents - rep.InputGSTCents
	rep.EstimatedProfit = (rep.OutputTaxable - (rep.CreditNotesCents - rep.CreditGSTCents)) - (rep.ExpensesCents - rep.InputGSTCents)

	// GST Slab breakdown (line-level)
	slabRows, err := s.pool.Query(ctx, `
		SELECT li.gst_rate_bps,
		       COALESCE(SUM(li.taxable_cents), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'cgst_sgst' THEN li.tax_cents / 2 ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'cgst_sgst' THEN li.tax_cents - (li.tax_cents / 2) ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'igst' THEN li.tax_cents ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(li.tax_cents), 0)::bigint,
		       COALESCE(SUM(li.line_total_cents), 0)::bigint
		FROM invoice_items li
		JOIN invoices i ON i.id = li.invoice_id
		WHERE i.status NOT IN ('quote', 'draft', 'void')
		  AND ($1 = '' OR TO_CHAR(i.issue_date, 'YYYY-MM') = $1 OR TO_CHAR(i.issue_date, 'YYYY') = $1)
		GROUP BY li.gst_rate_bps
		ORDER BY li.gst_rate_bps
	`, p)
	if err != nil {
		return rep, err
	}
	defer slabRows.Close()
	for slabRows.Next() {
		var r GSTSlabRow
		if err := slabRows.Scan(&r.GSTRateBPS, &r.TaxableCents, &r.CGSTCents, &r.SGSTCents, &r.IGSTCents, &r.TaxCents, &r.TotalCents); err != nil {
			return rep, err
		}
		rep.Slabs = append(rep.Slabs, r)
	}
	if err := slabRows.Err(); err != nil {
		return rep, err
	}

	// GSTR-1 B2B (registered customers with GSTIN)
	b2bRows, err := s.pool.Query(ctx, `
		SELECT i.invoice_number, i.issue_date, c.name, c.tax_id, i.place_of_supply, i.tax_type,
		       li.gst_rate_bps,
		       COALESCE(SUM(li.taxable_cents), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'cgst_sgst' THEN li.tax_cents / 2 ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'cgst_sgst' THEN li.tax_cents - (li.tax_cents / 2) ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'igst' THEN li.tax_cents ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(li.line_total_cents), 0)::bigint
		FROM invoice_items li
		JOIN invoices i ON i.id = li.invoice_id
		JOIN customers c ON c.id = i.customer_id
		WHERE i.status NOT IN ('quote', 'draft', 'void') AND c.tax_id <> ''
		  AND ($1 = '' OR TO_CHAR(i.issue_date, 'YYYY-MM') = $1 OR TO_CHAR(i.issue_date, 'YYYY') = $1)
		GROUP BY i.id, i.invoice_number, i.issue_date, c.name, c.tax_id, i.place_of_supply, i.tax_type, li.gst_rate_bps
		ORDER BY i.issue_date, i.invoice_number, li.gst_rate_bps
	`, p)
	if err != nil {
		return rep, err
	}
	defer b2bRows.Close()
	for b2bRows.Next() {
		var r GSTR1B2BRow
		var d time.Time
		if err := b2bRows.Scan(&r.InvoiceNumber, &d, &r.CustomerName, &r.CustomerGSTIN, &r.PlaceOfSupply, &r.TaxType, &r.GSTRateBPS, &r.TaxableCents, &r.CGSTCents, &r.SGSTCents, &r.IGSTCents, &r.TotalCents); err != nil {
			return rep, err
		}
		r.IssueDate = d.Format("2006-01-02")
		rep.B2B = append(rep.B2B, r)
	}
	if err := b2bRows.Err(); err != nil {
		return rep, err
	}

	// GSTR-1 B2CS (unregistered customers grouped by state & rate)
	b2cRows, err := s.pool.Query(ctx, `
		SELECT i.place_of_supply, i.tax_type, li.gst_rate_bps,
		       COALESCE(SUM(li.taxable_cents), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'cgst_sgst' THEN li.tax_cents / 2 ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'cgst_sgst' THEN li.tax_cents - (li.tax_cents / 2) ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(CASE WHEN i.tax_type = 'igst' THEN li.tax_cents ELSE 0 END), 0)::bigint,
		       COALESCE(SUM(li.tax_cents), 0)::bigint,
		       COALESCE(SUM(li.line_total_cents), 0)::bigint
		FROM invoice_items li
		JOIN invoices i ON i.id = li.invoice_id
		JOIN customers c ON c.id = i.customer_id
		WHERE i.status NOT IN ('quote', 'draft', 'void') AND c.tax_id = ''
		  AND ($1 = '' OR TO_CHAR(i.issue_date, 'YYYY-MM') = $1 OR TO_CHAR(i.issue_date, 'YYYY') = $1)
		GROUP BY i.place_of_supply, i.tax_type, li.gst_rate_bps
		ORDER BY i.place_of_supply, li.gst_rate_bps
	`, p)
	if err != nil {
		return rep, err
	}
	defer b2cRows.Close()
	for b2cRows.Next() {
		var r GSTR1B2CSRow
		if err := b2cRows.Scan(&r.PlaceOfSupply, &r.TaxType, &r.GSTRateBPS, &r.TaxableCents, &r.CGSTCents, &r.SGSTCents, &r.IGSTCents, &r.TaxCents, &r.TotalCents); err != nil {
			return rep, err
		}
		rep.B2CS = append(rep.B2CS, r)
	}
	if err := b2cRows.Err(); err != nil {
		return rep, err
	}

	// Top selling items
	topRows, err := s.pool.Query(ctx, `
		SELECT li.description, li.hsn_code,
		       COALESCE(SUM(li.quantity), 0)::float8,
		       COALESCE(SUM(li.line_total_cents), 0)::bigint
		FROM invoice_items li
		JOIN invoices i ON i.id = li.invoice_id
		WHERE i.status NOT IN ('quote', 'draft', 'void')
		  AND ($1 = '' OR TO_CHAR(i.issue_date, 'YYYY-MM') = $1 OR TO_CHAR(i.issue_date, 'YYYY') = $1)
		GROUP BY li.description, li.hsn_code
		ORDER BY SUM(li.line_total_cents) DESC
		LIMIT 10
	`, p)
	if err != nil {
		return rep, err
	}
	defer topRows.Close()
	for topRows.Next() {
		var r TopItemRow
		if err := topRows.Scan(&r.Description, &r.HSNCode, &r.Quantity, &r.RevenueCents); err != nil {
			return rep, err
		}
		rep.TopItems = append(rep.TopItems, r)
	}
	if err := topRows.Err(); err != nil {
		return rep, err
	}

	// Customer dues / aging
	ageRows, err := s.pool.Query(ctx, `
		WITH paid AS (
			SELECT invoice_id, COALESCE(SUM(amount_cents), 0)::bigint AS paid_cents
			FROM payments GROUP BY invoice_id
		),
		credited AS (
			SELECT invoice_id, COALESCE(SUM(total_cents), 0)::bigint AS credited_cents
			FROM credit_notes GROUP BY invoice_id
		)
		SELECT c.id, c.name, c.phone,
		       COUNT(i.id)::int,
		       COALESCE(SUM(GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0)), 0)::bigint AS due_cents,
		       COALESCE(SUM(CASE WHEN i.due_date < CURRENT_DATE THEN GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0) ELSE 0 END), 0)::bigint AS overdue_cents
		FROM customers c
		JOIN invoices i ON i.customer_id = c.id
		LEFT JOIN paid p ON p.invoice_id = i.id
		LEFT JOIN credited cr ON cr.invoice_id = i.id
		WHERE i.status = 'sent'
		GROUP BY c.id, c.name, c.phone
		HAVING SUM(GREATEST(i.total_cents - COALESCE(p.paid_cents, 0) - COALESCE(cr.credited_cents, 0), 0)) > 0
		ORDER BY due_cents DESC
		LIMIT 20
	`)
	if err != nil {
		return rep, err
	}
	defer ageRows.Close()
	for ageRows.Next() {
		var r CustomerAgingRow
		if err := ageRows.Scan(&r.CustomerID, &r.CustomerName, &r.Phone, &r.InvoiceCount, &r.DueCents, &r.OverdueCents); err != nil {
			return rep, err
		}
		rep.CustomerAging = append(rep.CustomerAging, r)
	}
	return rep, ageRows.Err()
}

// ---------- Customer Statement / Party Ledger ----------

func (s *Store) GetCustomerLedger(ctx context.Context, customerID int64, fromStr, toStr string) (CustomerLedger, error) {
	cust, err := s.GetCustomer(ctx, customerID)
	if err != nil {
		return CustomerLedger{}, err
	}
	var defCur string
	if err := s.pool.QueryRow(ctx, `SELECT default_currency FROM settings WHERE id = 1`).Scan(&defCur); err != nil {
		return CustomerLedger{}, err
	}
	fromStr = strings.TrimSpace(fromStr)
	toStr = strings.TrimSpace(toStr)
	var fromDate, toDate *time.Time
	if fromStr != "" {
		d, err := parseDate(fromStr)
		if err != nil {
			return CustomerLedger{}, fmt.Errorf("%w: from date: %v", ErrInvalid, err)
		}
		fromDate = &d
	}
	if toStr != "" {
		d, err := parseDate(toStr)
		if err != nil {
			return CustomerLedger{}, fmt.Errorf("%w: to date: %v", ErrInvalid, err)
		}
		toDate = &d
	}
	if fromDate != nil && toDate != nil && toDate.Before(*fromDate) {
		return CustomerLedger{}, fmt.Errorf("%w: end date cannot be before start date", ErrInvalid)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT dt, kind, ref, descr, inv_id, debit, credit
		FROM (
			SELECT i.issue_date AS dt,
			       'invoice' AS kind,
			       i.invoice_number AS ref,
			       CASE WHEN i.status = 'draft' THEN 'Draft Invoice' ELSE 'Tax Invoice' END AS descr,
			       i.id AS inv_id,
			       i.total_cents AS debit,
			       0::bigint AS credit,
			       0 AS ord,
			       i.id AS row_id
			FROM invoices i
			WHERE i.customer_id = $1 AND i.status NOT IN ('quote', 'void')

			UNION ALL

			SELECT p.paid_at AS dt,
			       'payment' AS kind,
			       COALESCE(NULLIF(p.reference, ''), i.invoice_number) AS ref,
			       TRIM(CONCAT('Payment (', p.method, ')', CASE WHEN p.note <> '' THEN ' · ' || p.note ELSE '' END, ' · ', i.invoice_number)) AS descr,
			       i.id AS inv_id,
			       0::bigint AS debit,
			       p.amount_cents AS credit,
			       1 AS ord,
			       p.id AS row_id
			FROM payments p
			JOIN invoices i ON i.id = p.invoice_id
			WHERE i.customer_id = $1 AND i.status NOT IN ('quote', 'void')

			UNION ALL

			SELECT cn.issue_date AS dt,
			       'credit_note' AS kind,
			       cn.credit_note_number AS ref,
			       TRIM(CONCAT('Credit Note', CASE WHEN cn.reason <> '' THEN ' · ' || cn.reason ELSE '' END, ' · ', i.invoice_number)) AS descr,
			       i.id AS inv_id,
			       0::bigint AS debit,
			       cn.total_cents AS credit,
			       2 AS ord,
			       cn.id AS row_id
			FROM credit_notes cn
			JOIN invoices i ON i.id = cn.invoice_id
			WHERE i.customer_id = $1 AND i.status NOT IN ('quote', 'void')
		) txns
		ORDER BY dt ASC, ord ASC, row_id ASC
	`, customerID)
	if err != nil {
		return CustomerLedger{}, err
	}
	defer rows.Close()

	out := CustomerLedger{
		Customer: cust,
		Currency: defCur,
		From:     fromStr,
		To:       toStr,
		Entries:  []LedgerEntry{},
	}
	var running int64
	for rows.Next() {
		var dt time.Time
		var kind, ref, descr string
		var invID, debit, credit int64
		if err := rows.Scan(&dt, &kind, &ref, &descr, &invID, &debit, &credit); err != nil {
			return CustomerLedger{}, err
		}
		if fromDate != nil && dt.Before(*fromDate) {
			out.OpeningCents += debit - credit
			running = out.OpeningCents
			continue
		}
		if toDate != nil && dt.After(*toDate) {
			continue
		}
		running += debit - credit
		out.TotalDebitCents += debit
		if kind == "payment" {
			out.TotalPaidCents += credit
		} else if kind == "credit_note" {
			out.TotalCreditCents += credit
		}
		out.Entries = append(out.Entries, LedgerEntry{
			Date:         dt.Format("2006-01-02"),
			Kind:         kind,
			Ref:          ref,
			Description:  descr,
			InvoiceID:    invID,
			DebitCents:   debit,
			CreditCents:  credit,
			BalanceCents: running,
		})
	}
	if err := rows.Err(); err != nil {
		return CustomerLedger{}, err
	}
	out.ClosingBalanceCents = running
	return out, nil
}

// ---------- Auth & PIN Lock ----------

func (s *Store) EnsureAuthDefaults(ctx context.Context) error {
	var userCount int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		return err
	}
	if userCount == 0 {
		defaults := []struct {
			username    string
			displayName string
			role        string
			password    string
		}{
			{"admin", "Admin", "admin", "srmty_2004"},
			{"rabi", "Rabi", "admin", "rabi_1975"},
		}
		for _, u := range defaults {
			hash, err := bcrypt.GenerateFromPassword([]byte(u.password), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			if _, err := s.pool.Exec(ctx, `
				INSERT INTO users (username, display_name, role, password_hash)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (username) DO NOTHING
			`, u.username, u.displayName, u.role, string(hash)); err != nil {
				return err
			}
		}
	} else {
		_, _ = s.pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE LOWER(username) = 'rabi' AND role <> 'admin'`)
	}

	var pinHash string
	if err := s.pool.QueryRow(ctx, `SELECT pin_hash FROM settings WHERE id = 1`).Scan(&pinHash); err != nil {
		return err
	}
	if strings.TrimSpace(pinHash) == "" {
		hash, err := bcrypt.GenerateFromPassword([]byte("4862"), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, `UPDATE settings SET pin_hash = $1 WHERE id = 1`, string(hash)); err != nil {
			return err
		}
	}
	// Lock existing sessions on startup/reboot and clean up expired nightly sessions.
	_, _ = s.pool.Exec(ctx, `DELETE FROM user_sessions WHERE expires_at <= NOW()`)
	_, _ = s.pool.Exec(ctx, `UPDATE user_sessions SET locked = TRUE WHERE locked = FALSE`)
	return nil
}

func (s *Store) AuthenticateUser(ctx context.Context, username, password string) (User, error) {
	uname := strings.ToLower(strings.TrimSpace(username))
	if uname == "" || password == "" {
		return User{}, fmt.Errorf("%w: username and password are required", ErrInvalid)
	}
	var u User
	var hash string
	err := s.pool.QueryRow(ctx, `
		SELECT id, username, display_name, role, password_hash, created_at, updated_at
		FROM users
		WHERE LOWER(username) = $1
	`, uname).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &hash, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, fmt.Errorf("%w: invalid username or password", ErrInvalid)
		}
		return User{}, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return User{}, fmt.Errorf("%w: invalid username or password", ErrInvalid)
	}
	return u, nil
}

func (s *Store) CreateSession(ctx context.Context, userID int64, locked bool) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf)
	now := time.Now()
	// Expire every night at local midnight so users sign out at night.
	exp := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_sessions (token, user_id, locked, expires_at)
		VALUES ($1, $2, $3, $4)
	`, tok, userID, locked, exp)
	return tok, err
}

func (s *Store) GetSession(ctx context.Context, token string) (SessionInfo, error) {
	if strings.TrimSpace(token) == "" {
		return SessionInfo{}, nil
	}
	var u User
	var locked bool
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.display_name, u.role, u.created_at, u.updated_at, s.locked
		FROM user_sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token = $1 AND s.expires_at > NOW()
	`, token).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.CreatedAt, &u.UpdatedAt, &locked)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SessionInfo{}, nil
		}
		return SessionInfo{}, err
	}
	return SessionInfo{Authenticated: true, Locked: locked, User: &u}, nil
}

func (s *Store) SetSessionLocked(ctx context.Context, token string, locked bool) error {
	if strings.TrimSpace(token) == "" {
		return ErrNotFound
	}
	ct, err := s.pool.Exec(ctx, `UPDATE user_sessions SET locked = $2 WHERE token = $1 AND expires_at > NOW()`, token, locked)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM user_sessions WHERE token = $1`, token)
	return err
}

func (s *Store) VerifyPIN(ctx context.Context, pin string) (bool, error) {
	p := strings.TrimSpace(pin)
	if len(p) != 4 {
		return false, nil
	}
	var hash string
	if err := s.pool.QueryRow(ctx, `SELECT pin_hash FROM settings WHERE id = 1`).Scan(&hash); err != nil {
		return false, err
	}
	if strings.TrimSpace(hash) == "" {
		return false, nil
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(p)) == nil, nil
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, username, display_name, role, created_at, updated_at
		FROM users
		ORDER BY CASE WHEN role = 'admin' THEN 0 ELSE 1 END, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUserPassword(ctx context.Context, username, newPassword string) error {
	uname := strings.ToLower(strings.TrimSpace(username))
	if uname == "" || len(newPassword) < 4 {
		return fmt.Errorf("%w: password must be at least 4 characters", ErrInvalid)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	ct, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = NOW() WHERE LOWER(username) = $1`, uname, string(hash))
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdatePIN(ctx context.Context, newPIN string) error {
	p := strings.TrimSpace(newPIN)
	if len(p) != 4 {
		return fmt.Errorf("%w: PIN must be exactly 4 digits", ErrInvalid)
	}
	for _, ch := range p {
		if ch < '0' || ch > '9' {
			return fmt.Errorf("%w: PIN must contain only digits", ErrInvalid)
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE settings SET pin_hash = $1, updated_at = NOW() WHERE id = 1`, string(hash))
	return err
}
