package store

import (
	"errors"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid input")
)

type Settings struct {
	BusinessName            string    `json:"business_name"`
	BusinessEmail           string    `json:"business_email"`
	BusinessPhone           string    `json:"business_phone"`
	BusinessAddress         string    `json:"business_address"`
	TaxID                   string    `json:"tax_id"`
	StateCode               string    `json:"state_code"`
	UPIID                   string    `json:"upi_id"`
	UPIPayeeName            string    `json:"upi_payee_name"`
	BankDetails             string    `json:"bank_details"`
	RoundOffDefault         bool      `json:"round_off_default"`
	HasLogo                 bool      `json:"has_logo"`
	HasSignature            bool      `json:"has_signature"`
	DefaultCurrency         string    `json:"default_currency"`
	DefaultTaxRateBPS       int       `json:"default_tax_rate_bps"`
	DefaultTaxType          string    `json:"default_tax_type"`
	DefaultPriceMode        string    `json:"default_price_mode"`
	InvoicePrefix           string    `json:"invoice_prefix"`
	NextInvoiceNumber       int       `json:"next_invoice_number"`
	NextQuoteNumber         int       `json:"next_quote_number"`
	NextCreditNoteNumber    int       `json:"next_credit_note_number"`
	DefaultPaymentTermsDays int       `json:"default_payment_terms_days"`
	DefaultNotes            string    `json:"default_notes"`
	SMTPEnabled             bool      `json:"smtp_enabled"`
	SMTPHost                string    `json:"smtp_host"`
	SMTPPort                int       `json:"smtp_port"`
	SMTPUsername            string    `json:"smtp_username"`
	SMTPPassword            string    `json:"smtp_password,omitempty"`
	SMTPPasswordSet         bool      `json:"smtp_password_set"`
	ClearSMTPPassword       bool      `json:"clear_smtp_password,omitempty"`
	SMTPFromName            string    `json:"smtp_from_name"`
	SMTPFromEmail           string    `json:"smtp_from_email"`
	SMTPAutoSend            bool      `json:"smtp_auto_send"`
	UpdatedAt               time.Time `json:"updated_at"`
}

type Item struct {
	ID                int64     `json:"id"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	SKU               string    `json:"sku"`
	HSNCode           string    `json:"hsn_code"`
	Unit              string    `json:"unit"`
	PriceCents        int64     `json:"price_cents"`
	PriceMode         string    `json:"price_mode"`
	GSTRateBPS        int       `json:"gst_rate_bps"`
	TrackStock        bool      `json:"track_stock"`
	StockQty          float64   `json:"stock_qty"`
	LowStockThreshold float64   `json:"low_stock_threshold"`
	IsLowStock        bool      `json:"is_low_stock"`
	BasePriceCents    int64     `json:"base_price_cents"`
	TaxCents          int64     `json:"tax_cents"`
	CGSTCents         int64     `json:"cgst_cents"`
	SGSTCents         int64     `json:"sgst_cents"`
	FinalPriceCents   int64     `json:"final_price_cents"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type ItemInput struct {
	Name              string  `json:"name"`
	Description       string  `json:"description"`
	SKU               string  `json:"sku"`
	HSNCode           string  `json:"hsn_code"`
	Unit              string  `json:"unit"`
	PriceCents        int64   `json:"price_cents"`
	PriceMode         string  `json:"price_mode"`
	GSTRateBPS        int     `json:"gst_rate_bps"`
	TrackStock        bool    `json:"track_stock"`
	StockQty          float64 `json:"stock_qty"`
	LowStockThreshold float64 `json:"low_stock_threshold"`
}

type Customer struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Company      string    `json:"company"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	Address      string    `json:"address"`
	TaxID        string    `json:"tax_id"`
	StateCode    string    `json:"state_code"`
	InvoiceCount int       `json:"invoice_count"`
	TotalBilled  int64     `json:"total_billed_cents"`
	BalanceDue   int64     `json:"balance_due_cents"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type CustomerInput struct {
	Name      string `json:"name"`
	Company   string `json:"company"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Address   string `json:"address"`
	TaxID     string `json:"tax_id"`
	StateCode string `json:"state_code"`
}

type InvoiceItem struct {
	ID             int64   `json:"id"`
	InvoiceID      int64   `json:"invoice_id"`
	ItemID         *int64  `json:"item_id,omitempty"`
	SortOrder      int     `json:"sort_order"`
	Description    string  `json:"description"`
	HSNCode        string  `json:"hsn_code"`
	Quantity       float64 `json:"quantity"`
	UnitPriceCents int64   `json:"unit_price_cents"`
	GSTRateBPS     int     `json:"gst_rate_bps"`
	TaxableCents   int64   `json:"taxable_cents"`
	TaxCents       int64   `json:"tax_cents"`
	LineTotalCents int64   `json:"line_total_cents"`
}

type InvoiceItemInput struct {
	ItemID         *int64  `json:"item_id"`
	Description    string  `json:"description"`
	HSNCode        string  `json:"hsn_code"`
	Quantity       float64 `json:"quantity"`
	UnitPriceCents int64   `json:"unit_price_cents"`
	GSTRateBPS     *int    `json:"gst_rate_bps"`
}

type Payment struct {
	ID          int64     `json:"id"`
	InvoiceID   int64     `json:"invoice_id"`
	AmountCents int64     `json:"amount_cents"`
	PaidAt      string    `json:"paid_at"`
	Method      string    `json:"method"`
	Reference   string    `json:"reference"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

type PaymentInput struct {
	AmountCents int64  `json:"amount_cents"`
	PaidAt      string `json:"paid_at"`
	Method      string `json:"method"`
	Reference   string `json:"reference"`
	Note        string `json:"note"`
}

type CreditNote struct {
	ID               int64     `json:"id"`
	CreditNoteNumber string    `json:"credit_note_number"`
	InvoiceID        int64     `json:"invoice_id"`
	CustomerID       int64     `json:"customer_id"`
	IssueDate        string    `json:"issue_date"`
	Reason           string    `json:"reason"`
	TaxableCents     int64     `json:"taxable_cents"`
	TaxRateBPS       int       `json:"tax_rate_bps"`
	TaxCents         int64     `json:"tax_cents"`
	TotalCents       int64     `json:"total_cents"`
	CreatedAt        time.Time `json:"created_at"`
}

type CreditNoteInput struct {
	IssueDate    string `json:"issue_date"`
	Reason       string `json:"reason"`
	TotalCents   int64  `json:"total_cents"`
	TaxRateBPS   *int   `json:"tax_rate_bps"`
	PriceMode    string `json:"price_mode"`
}

type Expense struct {
	ID           int64     `json:"id"`
	Vendor       string    `json:"vendor"`
	BillNumber   string    `json:"bill_number"`
	BillDate     string    `json:"bill_date"`
	Category     string    `json:"category"`
	GSTIN        string    `json:"gstin"`
	PriceMode    string    `json:"price_mode"`
	EnteredCents int64     `json:"entered_cents"`
	TaxableCents int64     `json:"taxable_cents"`
	GSTRateBPS   int       `json:"gst_rate_bps"`
	GSTCents     int64     `json:"gst_cents"`
	TotalCents   int64     `json:"total_cents"`
	Notes        string    `json:"notes"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ExpenseInput struct {
	Vendor       string `json:"vendor"`
	BillNumber   string `json:"bill_number"`
	BillDate     string `json:"bill_date"`
	Category     string `json:"category"`
	GSTIN        string `json:"gstin"`
	PriceMode    string `json:"price_mode"`
	EnteredCents int64  `json:"entered_cents"`
	GSTRateBPS   int    `json:"gst_rate_bps"`
	Notes        string `json:"notes"`
}

type Invoice struct {
	ID            int64         `json:"id"`
	InvoiceNumber string        `json:"invoice_number"`
	CustomerID    int64         `json:"customer_id"`
	CustomerName  string        `json:"customer_name"`
	CustomerEmail string        `json:"customer_email,omitempty"`
	Company       string        `json:"customer_company,omitempty"`
	Status        string        `json:"status"`
	IsOverdue     bool          `json:"is_overdue"`
	Currency      string        `json:"currency"`
	PriceMode     string        `json:"price_mode"`
	TaxType       string        `json:"tax_type"`
	PlaceOfSupply string        `json:"place_of_supply"`
	IssueDate     string        `json:"issue_date"`
	DueDate       string        `json:"due_date"`
	SubtotalCents int64         `json:"subtotal_cents"`
	DiscountCents int64         `json:"discount_cents"`
	TaxableCents  int64         `json:"taxable_cents"`
	TaxRateBPS    int           `json:"tax_rate_bps"`
	TaxCents      int64         `json:"tax_cents"`
	CGSTCents     int64         `json:"cgst_cents"`
	SGSTCents     int64         `json:"sgst_cents"`
	IGSTCents     int64         `json:"igst_cents"`
	RoundOffCents int64         `json:"round_off_cents"`
	TotalCents    int64         `json:"total_cents"`
	CreditedCents int64         `json:"credited_cents"`
	AmountPaid    int64         `json:"amount_paid_cents"`
	BalanceDue    int64         `json:"balance_due_cents"`
	Notes         string        `json:"notes"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
	Customer      *Customer     `json:"customer,omitempty"`
	Items         []InvoiceItem `json:"items,omitempty"`
	Payments      []Payment     `json:"payments,omitempty"`
	CreditNotes   []CreditNote  `json:"credit_notes,omitempty"`
	EmailLogs     []EmailLog    `json:"email_logs,omitempty"`
}

type EmailLog struct {
	ID        int64     `json:"id"`
	InvoiceID int64     `json:"invoice_id"`
	Recipient string    `json:"recipient"`
	Subject   string    `json:"subject"`
	Status    string    `json:"status"` // sent | failed
	Error     string    `json:"error"`
	SentAt    time.Time `json:"sent_at"`
}

type InvoiceInput struct {
	InvoiceNumber string             `json:"invoice_number"`
	CustomerID    int64              `json:"customer_id"`
	Status        string             `json:"status"`
	Currency      string             `json:"currency"`
	PriceMode     string             `json:"price_mode"`
	TaxType       string             `json:"tax_type"`
	PlaceOfSupply string             `json:"place_of_supply"`
	IssueDate     string             `json:"issue_date"`
	DueDate       string             `json:"due_date"`
	DiscountCents int64              `json:"discount_cents"`
	TaxRateBPS    int                `json:"tax_rate_bps"`
	RoundOff      *bool              `json:"round_off"`
	Notes          string             `json:"notes"`
	Items          []InvoiceItemInput `json:"items"`
	InitialPayment *PaymentInput      `json:"initial_payment,omitempty"`
}

type CurrencyTotals struct {
	Currency         string `json:"currency"`
	PaidCents        int64  `json:"paid_cents"`
	OutstandingCents int64  `json:"outstanding_cents"`
	OverdueCents     int64  `json:"overdue_cents"`
}

type DashboardSummary struct {
	DefaultCurrency  string           `json:"default_currency"`
	TotalInvoices    int              `json:"total_invoices"`
	QuoteCount       int              `json:"quote_count"`
	DraftCount       int              `json:"draft_count"`
	SentCount        int              `json:"sent_count"`
	PaidCount        int              `json:"paid_count"`
	OverdueCount     int              `json:"overdue_count"`
	VoidCount        int              `json:"void_count"`
	CustomerCount    int              `json:"customer_count"`
	ItemCount        int              `json:"item_count"`
	LowStockCount    int              `json:"low_stock_count"`
	PaidCents        int64            `json:"paid_cents"`
	OutstandingCents int64            `json:"outstanding_cents"`
	OverdueCents     int64            `json:"overdue_cents"`
	ByCurrency       []CurrencyTotals `json:"by_currency"`
}

// ---------- Reports & GSTR-1 ----------

type GSTSlabRow struct {
	GSTRateBPS   int   `json:"gst_rate_bps"`
	TaxableCents int64 `json:"taxable_cents"`
	CGSTCents    int64 `json:"cgst_cents"`
	SGSTCents    int64 `json:"sgst_cents"`
	IGSTCents    int64 `json:"igst_cents"`
	TaxCents     int64 `json:"tax_cents"`
	TotalCents   int64 `json:"total_cents"`
}

type GSTR1B2BRow struct {
	InvoiceNumber string `json:"invoice_number"`
	IssueDate     string `json:"issue_date"`
	CustomerName  string `json:"customer_name"`
	CustomerGSTIN string `json:"customer_gstin"`
	PlaceOfSupply string `json:"place_of_supply"`
	TaxType       string `json:"tax_type"`
	GSTRateBPS    int    `json:"gst_rate_bps"`
	TaxableCents  int64  `json:"taxable_cents"`
	CGSTCents     int64  `json:"cgst_cents"`
	SGSTCents     int64  `json:"sgst_cents"`
	IGSTCents     int64  `json:"igst_cents"`
	TotalCents    int64  `json:"total_cents"`
}

type GSTR1B2CSRow struct {
	PlaceOfSupply string `json:"place_of_supply"`
	TaxType       string `json:"tax_type"`
	GSTRateBPS    int    `json:"gst_rate_bps"`
	TaxableCents  int64  `json:"taxable_cents"`
	CGSTCents     int64  `json:"cgst_cents"`
	SGSTCents     int64  `json:"sgst_cents"`
	IGSTCents     int64  `json:"igst_cents"`
	TaxCents      int64  `json:"tax_cents"`
	TotalCents    int64  `json:"total_cents"`
}

type TopItemRow struct {
	Description  string  `json:"description"`
	HSNCode      string  `json:"hsn_code"`
	Quantity     float64 `json:"quantity"`
	RevenueCents int64   `json:"revenue_cents"`
}

type CustomerAgingRow struct {
	CustomerID   int64  `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	Phone        string `json:"phone"`
	InvoiceCount int    `json:"invoice_count"`
	DueCents     int64  `json:"due_cents"`
	OverdueCents int64  `json:"overdue_cents"`
}

type ReportSummary struct {
	Period            string             `json:"period"`
	Currency          string             `json:"currency"`
	InvoiceCount      int                `json:"invoice_count"`
	B2BCount          int                `json:"b2b_count"`
	B2CCount          int                `json:"b2c_count"`
	GrossSalesCents   int64              `json:"gross_sales_cents"`
	CreditNotesCents  int64              `json:"credit_notes_cents"`
	CreditGSTCents    int64              `json:"credit_gst_cents"`
	NetSalesCents     int64              `json:"net_sales_cents"`
	OutputTaxable     int64              `json:"output_taxable_cents"`
	OutputGSTCents    int64              `json:"output_gst_cents"`
	OutputCGSTCents   int64              `json:"output_cgst_cents"`
	OutputSGSTCents   int64              `json:"output_sgst_cents"`
	OutputIGSTCents   int64              `json:"output_igst_cents"`
	ExpenseCount      int                `json:"expense_count"`
	ExpensesCents     int64              `json:"expenses_cents"`
	InputGSTCents     int64              `json:"input_gst_cents"`
	NetGSTPayable     int64              `json:"net_gst_payable_cents"`
	EstimatedProfit   int64              `json:"estimated_profit_cents"`
	Slabs             []GSTSlabRow       `json:"slabs"`
	B2B               []GSTR1B2BRow      `json:"b2b"`
	B2CS              []GSTR1B2CSRow     `json:"b2cs"`
	TopItems          []TopItemRow       `json:"top_items"`
	CustomerAging     []CustomerAgingRow `json:"customer_aging"`
}

// ---------- Customer Statement / Party Ledger ----------

type LedgerEntry struct {
	Date         string `json:"date"`
	Kind         string `json:"kind"` // invoice | payment | credit_note
	Ref          string `json:"ref"`
	Description  string `json:"description"`
	InvoiceID    int64  `json:"invoice_id"`
	DebitCents   int64  `json:"debit_cents"`
	CreditCents  int64  `json:"credit_cents"`
	BalanceCents int64  `json:"balance_cents"`
}

type CustomerLedger struct {
	Customer            Customer      `json:"customer"`
	Currency            string        `json:"currency"`
	From                string        `json:"from"`
	To                  string        `json:"to"`
	OpeningCents        int64         `json:"opening_cents"`
	TotalDebitCents     int64         `json:"total_debit_cents"`
	TotalPaidCents      int64         `json:"total_paid_cents"`
	TotalCreditCents    int64         `json:"total_credit_cents"`
	ClosingBalanceCents int64         `json:"closing_balance_cents"`
	Entries             []LedgerEntry `json:"entries"`
}

// ---------- Auth & PIN Lock ----------

type User struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"` // admin | user
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type SessionInfo struct {
	Authenticated bool  `json:"authenticated"`
	Locked        bool  `json:"locked"`
	User          *User `json:"user,omitempty"`
}
