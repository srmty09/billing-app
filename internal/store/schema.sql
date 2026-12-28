CREATE TABLE IF NOT EXISTS settings (
    id                         INT PRIMARY KEY CHECK (id = 1),
    business_name              TEXT NOT NULL DEFAULT 'My Business',
    business_email             TEXT NOT NULL DEFAULT '',
    business_phone             TEXT NOT NULL DEFAULT '',
    business_address           TEXT NOT NULL DEFAULT '',
    tax_id                     TEXT NOT NULL DEFAULT '',
    state_code                 TEXT NOT NULL DEFAULT '',
    upi_id                     TEXT NOT NULL DEFAULT '',
    upi_payee_name             TEXT NOT NULL DEFAULT '',
    bank_details               TEXT NOT NULL DEFAULT '',
    round_off_default          BOOLEAN NOT NULL DEFAULT TRUE,
    logo_data                  BYTEA,
    logo_mime                  TEXT NOT NULL DEFAULT '',
    signature_data             BYTEA,
    signature_mime             TEXT NOT NULL DEFAULT '',
    default_currency           TEXT NOT NULL DEFAULT 'INR' CHECK (char_length(default_currency) = 3),
    default_tax_rate_bps       INT  NOT NULL DEFAULT 1800 CHECK (default_tax_rate_bps BETWEEN 0 AND 10000),
    default_tax_type           TEXT NOT NULL DEFAULT 'cgst_sgst' CHECK (default_tax_type IN ('cgst_sgst', 'igst', 'none')),
    default_price_mode         TEXT NOT NULL DEFAULT 'exclusive' CHECK (default_price_mode IN ('exclusive', 'inclusive')),
    invoice_prefix             TEXT NOT NULL DEFAULT 'INV',
    next_invoice_number        INT  NOT NULL DEFAULT 1 CHECK (next_invoice_number >= 1),
    next_quote_number          INT  NOT NULL DEFAULT 1 CHECK (next_quote_number >= 1),
    next_credit_note_number    INT  NOT NULL DEFAULT 1 CHECK (next_credit_note_number >= 1),
    default_payment_terms_days INT  NOT NULL DEFAULT 30 CHECK (default_payment_terms_days BETWEEN 0 AND 365),
    default_notes              TEXT NOT NULL DEFAULT 'Thank you for your business. Please pay via UPI or Bank Transfer.',
    updated_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE settings ADD COLUMN IF NOT EXISTS default_tax_type TEXT NOT NULL DEFAULT 'cgst_sgst';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS default_price_mode TEXT NOT NULL DEFAULT 'exclusive';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS state_code TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS upi_id TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS upi_payee_name TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS bank_details TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS round_off_default BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS logo_data BYTEA;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS logo_mime TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS signature_data BYTEA;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS signature_mime TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS next_quote_number INT NOT NULL DEFAULT 1;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS next_credit_note_number INT NOT NULL DEFAULT 1;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS smtp_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS smtp_host TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS smtp_port INT NOT NULL DEFAULT 587;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS smtp_username TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS smtp_password TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS smtp_from_name TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS smtp_from_email TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS smtp_auto_send BOOLEAN NOT NULL DEFAULT FALSE;

INSERT INTO settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS items (
    id                  BIGSERIAL PRIMARY KEY,
    name                TEXT   NOT NULL,
    description         TEXT   NOT NULL DEFAULT '',
    sku                 TEXT   NOT NULL DEFAULT '',
    hsn_code            TEXT   NOT NULL DEFAULT '',
    unit                TEXT   NOT NULL DEFAULT 'pcs',
    price_cents         BIGINT NOT NULL CHECK (price_cents >= 0),
    price_mode          TEXT   NOT NULL DEFAULT 'exclusive' CHECK (price_mode IN ('exclusive', 'inclusive')),
    gst_rate_bps        INT    NOT NULL DEFAULT 1800 CHECK (gst_rate_bps BETWEEN 0 AND 10000),
    track_stock         BOOLEAN NOT NULL DEFAULT FALSE,
    stock_qty           NUMERIC(12,2) NOT NULL DEFAULT 0,
    low_stock_threshold NUMERIC(12,2) NOT NULL DEFAULT 5,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE items ADD COLUMN IF NOT EXISTS track_stock BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE items ADD COLUMN IF NOT EXISTS stock_qty NUMERIC(12,2) NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS low_stock_threshold NUMERIC(12,2) NOT NULL DEFAULT 5;

CREATE INDEX IF NOT EXISTS idx_items_name ON items (LOWER(name));

CREATE TABLE IF NOT EXISTS customers (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL,
    company    TEXT NOT NULL DEFAULT '',
    email      TEXT NOT NULL DEFAULT '',
    phone      TEXT NOT NULL DEFAULT '',
    address    TEXT NOT NULL DEFAULT '',
    tax_id     TEXT NOT NULL DEFAULT '',
    state_code TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE customers ADD COLUMN IF NOT EXISTS state_code TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_customers_name ON customers (LOWER(name));

CREATE TABLE IF NOT EXISTS invoices (
    id              BIGSERIAL PRIMARY KEY,
    invoice_number  TEXT NOT NULL UNIQUE,
    customer_id     BIGINT NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    status          TEXT NOT NULL DEFAULT 'draft',
    currency        TEXT NOT NULL DEFAULT 'INR' CHECK (char_length(currency) = 3),
    price_mode      TEXT NOT NULL DEFAULT 'exclusive' CHECK (price_mode IN ('exclusive', 'inclusive')),
    tax_type        TEXT NOT NULL DEFAULT 'cgst_sgst' CHECK (tax_type IN ('cgst_sgst', 'igst', 'none')),
    place_of_supply TEXT NOT NULL DEFAULT '',
    issue_date      DATE NOT NULL,
    due_date        DATE NOT NULL,
    subtotal_cents  BIGINT NOT NULL DEFAULT 0 CHECK (subtotal_cents >= 0),
    discount_cents  BIGINT NOT NULL DEFAULT 0 CHECK (discount_cents >= 0),
    taxable_cents   BIGINT NOT NULL DEFAULT 0 CHECK (taxable_cents >= 0),
    tax_rate_bps    INT    NOT NULL DEFAULT 0 CHECK (tax_rate_bps BETWEEN 0 AND 10000),
    tax_cents       BIGINT NOT NULL DEFAULT 0 CHECK (tax_cents >= 0),
    cgst_cents      BIGINT NOT NULL DEFAULT 0 CHECK (cgst_cents >= 0),
    sgst_cents      BIGINT NOT NULL DEFAULT 0 CHECK (sgst_cents >= 0),
    igst_cents      BIGINT NOT NULL DEFAULT 0 CHECK (igst_cents >= 0),
    round_off_cents BIGINT NOT NULL DEFAULT 0,
    total_cents     BIGINT NOT NULL DEFAULT 0 CHECK (total_cents >= 0),
    stock_deducted  BOOLEAN NOT NULL DEFAULT FALSE,
    notes           TEXT   NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE invoices ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'exclusive';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS tax_type TEXT NOT NULL DEFAULT 'cgst_sgst';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS place_of_supply TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS taxable_cents BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS cgst_cents BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS sgst_cents BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS igst_cents BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS round_off_cents BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS stock_deducted BOOLEAN NOT NULL DEFAULT FALSE;

-- Widen invoices_status_check safely to support quotes
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'invoices_status_check' AND conrelid = 'invoices'::regclass) THEN
        ALTER TABLE invoices DROP CONSTRAINT invoices_status_check;
    END IF;
    ALTER TABLE invoices ADD CONSTRAINT invoices_status_check CHECK (status IN ('quote', 'draft', 'sent', 'paid', 'void'));
END $$;

UPDATE invoices
SET taxable_cents = GREATEST(subtotal_cents - discount_cents, 0),
    cgst_cents = CASE WHEN tax_type = 'cgst_sgst' THEN tax_cents / 2 ELSE 0 END,
    sgst_cents = CASE WHEN tax_type = 'cgst_sgst' THEN tax_cents - (tax_cents / 2) ELSE 0 END,
    igst_cents = CASE WHEN tax_type = 'igst' THEN tax_cents ELSE 0 END
WHERE taxable_cents = 0 AND subtotal_cents > 0;

CREATE INDEX IF NOT EXISTS idx_invoices_customer_id ON invoices (customer_id);
CREATE INDEX IF NOT EXISTS idx_invoices_status ON invoices (status);
CREATE INDEX IF NOT EXISTS idx_invoices_due_date ON invoices (due_date);

CREATE TABLE IF NOT EXISTS invoice_items (
    id               BIGSERIAL PRIMARY KEY,
    invoice_id       BIGINT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    item_id          BIGINT REFERENCES items(id) ON DELETE SET NULL,
    sort_order       INT    NOT NULL DEFAULT 0,
    description      TEXT   NOT NULL,
    hsn_code         TEXT   NOT NULL DEFAULT '',
    quantity         NUMERIC(12,2) NOT NULL CHECK (quantity > 0),
    unit_price_cents BIGINT NOT NULL CHECK (unit_price_cents >= 0),
    gst_rate_bps     INT    NOT NULL DEFAULT 0 CHECK (gst_rate_bps BETWEEN 0 AND 10000),
    taxable_cents    BIGINT NOT NULL DEFAULT 0 CHECK (taxable_cents >= 0),
    tax_cents        BIGINT NOT NULL DEFAULT 0 CHECK (tax_cents >= 0),
    line_total_cents BIGINT NOT NULL CHECK (line_total_cents >= 0)
);

ALTER TABLE invoice_items ADD COLUMN IF NOT EXISTS item_id BIGINT REFERENCES items(id) ON DELETE SET NULL;
ALTER TABLE invoice_items ADD COLUMN IF NOT EXISTS hsn_code TEXT NOT NULL DEFAULT '';
ALTER TABLE invoice_items ADD COLUMN IF NOT EXISTS gst_rate_bps INT NOT NULL DEFAULT 0;
ALTER TABLE invoice_items ADD COLUMN IF NOT EXISTS taxable_cents BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoice_items ADD COLUMN IF NOT EXISTS tax_cents BIGINT NOT NULL DEFAULT 0;

UPDATE invoice_items
SET taxable_cents = line_total_cents
WHERE taxable_cents = 0 AND line_total_cents > 0;

CREATE INDEX IF NOT EXISTS idx_invoice_items_invoice_id ON invoice_items (invoice_id, sort_order);

CREATE TABLE IF NOT EXISTS payments (
    id           BIGSERIAL PRIMARY KEY,
    invoice_id   BIGINT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    paid_at      DATE   NOT NULL,
    method       TEXT   NOT NULL DEFAULT 'upi'
                 CHECK (method IN ('bank_transfer', 'card', 'cash', 'upi', 'check', 'other')),
    reference    TEXT   NOT NULL DEFAULT '',
    note         TEXT   NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_payments_invoice_id ON payments (invoice_id, paid_at DESC);

CREATE TABLE IF NOT EXISTS credit_notes (
    id                 BIGSERIAL PRIMARY KEY,
    credit_note_number TEXT   NOT NULL UNIQUE,
    invoice_id         BIGINT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    customer_id        BIGINT NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    issue_date         DATE   NOT NULL,
    reason             TEXT   NOT NULL DEFAULT '',
    taxable_cents      BIGINT NOT NULL CHECK (taxable_cents >= 0),
    tax_rate_bps       INT    NOT NULL DEFAULT 0 CHECK (tax_rate_bps BETWEEN 0 AND 10000),
    tax_cents          BIGINT NOT NULL DEFAULT 0 CHECK (tax_cents >= 0),
    total_cents        BIGINT NOT NULL CHECK (total_cents > 0),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_credit_notes_invoice_id ON credit_notes (invoice_id);
CREATE INDEX IF NOT EXISTS idx_credit_notes_issue_date ON credit_notes (issue_date DESC);

CREATE TABLE IF NOT EXISTS expenses (
    id            BIGSERIAL PRIMARY KEY,
    vendor        TEXT   NOT NULL,
    bill_number   TEXT   NOT NULL DEFAULT '',
    bill_date     DATE   NOT NULL,
    category      TEXT   NOT NULL DEFAULT 'Purchase',
    gstin         TEXT   NOT NULL DEFAULT '',
    price_mode    TEXT   NOT NULL DEFAULT 'exclusive' CHECK (price_mode IN ('exclusive', 'inclusive')),
    entered_cents BIGINT NOT NULL CHECK (entered_cents >= 0),
    taxable_cents BIGINT NOT NULL CHECK (taxable_cents >= 0),
    gst_rate_bps  INT    NOT NULL DEFAULT 0 CHECK (gst_rate_bps BETWEEN 0 AND 10000),
    gst_cents     BIGINT NOT NULL DEFAULT 0 CHECK (gst_cents >= 0),
    total_cents   BIGINT NOT NULL CHECK (total_cents >= 0),
    notes         TEXT   NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_expenses_bill_date ON expenses (bill_date DESC);

CREATE TABLE IF NOT EXISTS email_logs (
    id         BIGSERIAL PRIMARY KEY,
    invoice_id BIGINT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    recipient  TEXT NOT NULL,
    subject    TEXT NOT NULL,
    status     TEXT NOT NULL CHECK (status IN ('sent', 'failed')),
    error      TEXT NOT NULL DEFAULT '',
    sent_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_email_logs_invoice_id ON email_logs (invoice_id, sent_at DESC);

ALTER TABLE settings ADD COLUMN IF NOT EXISTS pin_hash TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'user')),
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS user_sessions (
    token      TEXT PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    locked     BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_sessions_expires_at ON user_sessions (expires_at);
