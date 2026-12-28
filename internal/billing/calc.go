package billing

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
var stateCodeRe = regexp.MustCompile(`^\d{2}$`)

// IndianStates maps 2-digit GST state codes to state/UT names.
var IndianStates = map[string]string{
	"01": "Jammu & Kashmir", "02": "Himachal Pradesh", "03": "Punjab",
	"04": "Chandigarh", "05": "Uttarakhand", "06": "Haryana",
	"07": "Delhi", "08": "Rajasthan", "09": "Uttar Pradesh",
	"10": "Bihar", "11": "Sikkim", "12": "Arunachal Pradesh",
	"13": "Nagaland", "14": "Manipur", "15": "Mizoram",
	"16": "Tripura", "17": "Meghalaya", "18": "Assam",
	"19": "West Bengal", "20": "Jharkhand", "21": "Odisha",
	"22": "Chhattisgarh", "23": "Madhya Pradesh", "24": "Gujarat",
	"26": "Dadra & Nagar Haveli and Daman & Diu", "27": "Maharashtra",
	"29": "Karnataka", "30": "Goa", "31": "Lakshadweep",
	"32": "Kerala", "33": "Tamil Nadu", "34": "Puducherry",
	"35": "Andaman & Nicobar", "36": "Telangana", "37": "Andhra Pradesh",
	"38": "Ladakh",
}

// LineInput represents a raw invoice line item to validate and calculate.
type LineInput struct {
	ItemID         *int64
	Description    string
	HSNCode        string
	Quantity       float64
	UnitPriceCents int64
	GSTRateBPS     int
}

// CalculatedLine holds the validated line item with server-computed GST breakdown.
type CalculatedLine struct {
	ItemID         *int64
	Description    string
	HSNCode        string
	Quantity       float64
	QtyHundredths  int64
	UnitPriceCents int64
	GSTRateBPS     int
	TaxableCents   int64
	TaxCents       int64
	LineTotalCents int64
}

// GSTBreakdown holds the tax-exclusive, tax, and tax-inclusive amounts for a single price.
type GSTBreakdown struct {
	BaseCents  int64 `json:"base_cents"`
	TaxCents   int64 `json:"tax_cents"`
	CGSTCents  int64 `json:"cgst_cents"`
	SGSTCents  int64 `json:"sgst_cents"`
	TotalCents int64 `json:"total_cents"`
}

// Totals holds exact integer minor-unit totals for an invoice.
type Totals struct {
	PriceMode     string
	TaxType       string
	Lines         []CalculatedLine
	SubtotalCents int64 // Taxable value before discount & GST
	DiscountCents int64
	TaxableCents  int64 // Subtotal - discount (after discount, before GST)
	TaxRateBPS    int   // Invoice fallback/effective single rate (0 if mixed)
	TaxCents      int64 // Total GST
	CGSTCents     int64
	SGSTCents     int64
	IGSTCents     int64
	RoundOffCents int64 // Difference to round grand total to nearest whole unit (₹1)
	TotalCents    int64 // Final payable after GST & round-off
}

// RoundDiv performs integer division of non-negative values with half-up rounding.
func RoundDiv(num, den int64) int64 {
	if den <= 0 {
		return 0
	}
	return (num + den/2) / den
}

// NormalizeCurrency uppercases and validates a 3-letter ISO currency code.
func NormalizeCurrency(cur string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(cur))
	if !currencyRe.MatchString(c) {
		return "", errors.New("currency must be a 3-letter code like INR, USD, EUR")
	}
	return c, nil
}

// StateCodeFromGSTIN extracts a valid 2-digit Indian GST state code if present.
func StateCodeFromGSTIN(gstin string) string {
	s := strings.TrimSpace(gstin)
	if len(s) >= 2 && stateCodeRe.MatchString(s[:2]) {
		if _, ok := IndianStates[s[:2]]; ok {
			return s[:2]
		}
	}
	return ""
}

// ResolveStateCode uses explicit state_code if valid, else extracts it from GSTIN.
func ResolveStateCode(explicit, gstin string) string {
	sc := strings.TrimSpace(explicit)
	if len(sc) == 2 && stateCodeRe.MatchString(sc) {
		if _, ok := IndianStates[sc]; ok {
			return sc
		}
	}
	return StateCodeFromGSTIN(gstin)
}

// ValidatePriceMode checks whether prices are tax-exclusive or tax-inclusive.
func ValidatePriceMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return "exclusive", nil
	}
	switch m {
	case "exclusive", "inclusive":
		return m, nil
	default:
		return "", fmt.Errorf("invalid price_mode %q (expected exclusive or inclusive)", mode)
	}
}

// ValidateTaxType checks how GST/tax is displayed and applied on an invoice.
func ValidateTaxType(taxType string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(taxType))
	if t == "" {
		return "cgst_sgst", nil
	}
	switch t {
	case "cgst_sgst", "igst", "none":
		return t, nil
	default:
		return "", fmt.Errorf("invalid tax_type %q (expected cgst_sgst, igst, or none)", taxType)
	}
}

// ValidateStatus ensures an invoice status is one of the allowed stored values.
func ValidateStatus(status string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case "quote", "draft", "sent", "paid", "void":
		return s, nil
	default:
		return "", fmt.Errorf("invalid status %q", status)
	}
}

// ValidatePaymentMethod normalizes and checks the payment method.
func ValidatePaymentMethod(method string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(method))
	if m == "" {
		return "upi", nil
	}
	switch m {
	case "bank_transfer", "card", "cash", "upi", "check", "other":
		return m, nil
	default:
		return "", fmt.Errorf("invalid payment method %q", method)
	}
}

// FormatInvoiceNumber builds a readable sequential invoice number such as INV-2026-0001.
func FormatInvoiceNumber(prefix string, year, seq int) string {
	p := strings.ToUpper(strings.TrimSpace(prefix))
	if p == "" {
		p = "INV"
	}
	return fmt.Sprintf("%s-%d-%04d", p, year, seq)
}

// FormatQuoteNumber builds a readable sequential quote number such as QT-2026-0001.
func FormatQuoteNumber(year, seq int) string {
	return fmt.Sprintf("QT-%d-%04d", year, seq)
}

// FormatCreditNoteNumber builds a readable sequential credit note number such as CN-2026-0001.
func FormatCreditNoteNumber(year, seq int) string {
	return fmt.Sprintf("CN-%d-%04d", year, seq)
}

// ComputeGSTBreakdown calculates before-tax, tax, CGST/SGST split, and after-tax prices.
func ComputeGSTBreakdown(priceCents int64, gstRateBPS int, priceMode string) (GSTBreakdown, error) {
	if priceCents < 0 {
		return GSTBreakdown{}, errors.New("price cannot be negative")
	}
	if gstRateBPS < 0 || gstRateBPS > 10000 {
		return GSTBreakdown{}, errors.New("GST rate must be between 0% and 100%")
	}
	mode, err := ValidatePriceMode(priceMode)
	if err != nil {
		return GSTBreakdown{}, err
	}

	var base, tax, total int64
	if mode == "inclusive" {
		total = priceCents
		if total > 0 && 10000 > math.MaxInt64/total {
			return GSTBreakdown{}, errors.New("price exceeds supported range")
		}
		base = RoundDiv(total*10000, int64(10000+gstRateBPS))
		tax = total - base
	} else {
		base = priceCents
		if base > 0 && int64(gstRateBPS) > math.MaxInt64/base {
			return GSTBreakdown{}, errors.New("tax calculation exceeds supported range")
		}
		tax = RoundDiv(base*int64(gstRateBPS), 10000)
		total = base + tax
	}
	cgst := tax / 2
	sgst := tax - cgst
	return GSTBreakdown{
		BaseCents:  base,
		TaxCents:   tax,
		CGSTCents:  cgst,
		SGSTCents:  sgst,
		TotalCents: total,
	}, nil
}

// CalculateInvoice validates line items, price mode, GST type, discount, and computes exact totals.
func CalculateInvoice(inputs []LineInput, discountCents int64, priceMode, taxType string, roundOff ...bool) (Totals, error) {
	if len(inputs) == 0 {
		return Totals{}, errors.New("at least one line item is required")
	}
	if discountCents < 0 {
		return Totals{}, errors.New("discount cannot be negative")
	}
	mode, err := ValidatePriceMode(priceMode)
	if err != nil {
		return Totals{}, err
	}
	tt, err := ValidateTaxType(taxType)
	if err != nil {
		return Totals{}, err
	}

	const maxSafeMoney int64 = 1_000_000_000_000

	lines := make([]CalculatedLine, 0, len(inputs))
	var rawSubtotal int64
	var grossBeforeDiscount int64
	var totalTax int64
	var totalFinal int64

	sameRate := true
	firstRate := 0

	for i, in := range inputs {
		desc := strings.TrimSpace(in.Description)
		if desc == "" {
			return Totals{}, fmt.Errorf("line item %d requires a description", i+1)
		}
		if math.IsNaN(in.Quantity) || math.IsInf(in.Quantity, 0) || in.Quantity <= 0 {
			return Totals{}, fmt.Errorf("line item %d quantity must be greater than zero", i+1)
		}
		qtyHundredths := int64(math.Round(in.Quantity * 100))
		if qtyHundredths <= 0 {
			return Totals{}, fmt.Errorf("line item %d quantity must be at least 0.01", i+1)
		}
		if in.UnitPriceCents < 0 || in.UnitPriceCents > maxSafeMoney {
			return Totals{}, fmt.Errorf("line item %d unit price is out of range", i+1)
		}
		if qtyHundredths > 100_000_000 {
			return Totals{}, fmt.Errorf("line item %d quantity is too large", i+1)
		}
		rate := in.GSTRateBPS
		if tt == "none" {
			rate = 0
		}
		if rate < 0 || rate > 10000 {
			return Totals{}, fmt.Errorf("line item %d GST rate must be between 0%% and 100%%", i+1)
		}
		if i == 0 {
			firstRate = rate
		} else if rate != firstRate {
			sameRate = false
		}

		if in.UnitPriceCents > 0 && qtyHundredths > math.MaxInt64/in.UnitPriceCents {
			return Totals{}, fmt.Errorf("line item %d total overflows supported range", i+1)
		}
		enteredLine := RoundDiv(qtyHundredths*in.UnitPriceCents, 100)
		if enteredLine > maxSafeMoney {
			return Totals{}, errors.New("invoice line exceeds supported range")
		}

		br, err := ComputeGSTBreakdown(enteredLine, rate, mode)
		if err != nil {
			return Totals{}, fmt.Errorf("line item %d: %v", i+1, err)
		}
		if rawSubtotal > maxSafeMoney-br.BaseCents || grossBeforeDiscount > maxSafeMoney-br.TotalCents {
			return Totals{}, errors.New("invoice total exceeds supported range")
		}
		rawSubtotal += br.BaseCents
		grossBeforeDiscount += br.TotalCents
		totalTax += br.TaxCents
		totalFinal += br.TotalCents

		lines = append(lines, CalculatedLine{
			ItemID:         in.ItemID,
			Description:    desc,
			HSNCode:        strings.TrimSpace(in.HSNCode),
			Quantity:       float64(qtyHundredths) / 100.0,
			QtyHundredths:  qtyHundredths,
			UnitPriceCents: in.UnitPriceCents,
			GSTRateBPS:     rate,
			TaxableCents:   br.BaseCents,
			TaxCents:       br.TaxCents,
			LineTotalCents: br.TotalCents,
		})
	}

	var taxableTotal int64
	if mode == "inclusive" {
		if discountCents > grossBeforeDiscount {
			return Totals{}, errors.New("discount cannot exceed invoice total")
		}
		if discountCents == 0 {
			taxableTotal = rawSubtotal
		} else {
			remaining := discountCents
			taxableTotal, totalTax, totalFinal = 0, 0, 0
			for i := range lines {
				var share int64
				if i == len(lines)-1 {
					share = remaining
				} else if grossBeforeDiscount > 0 {
					share = RoundDiv(lines[i].LineTotalCents*discountCents, grossBeforeDiscount)
					if share > remaining {
						share = remaining
					}
					if share > lines[i].LineTotalCents {
						share = lines[i].LineTotalCents
					}
				}
				remaining -= share
				br, err := ComputeGSTBreakdown(lines[i].LineTotalCents-share, lines[i].GSTRateBPS, "inclusive")
				if err != nil {
					return Totals{}, err
				}
				taxableTotal += br.BaseCents
				totalTax += br.TaxCents
				totalFinal += br.TotalCents
			}
		}
	} else {
		if discountCents > rawSubtotal {
			return Totals{}, errors.New("discount cannot exceed subtotal")
		}
		if discountCents == 0 {
			taxableTotal = rawSubtotal
		} else {
			remaining := discountCents
			taxableTotal, totalTax, totalFinal = 0, 0, 0
			for i := range lines {
				var share int64
				if i == len(lines)-1 {
					share = remaining
				} else if rawSubtotal > 0 {
					share = RoundDiv(lines[i].TaxableCents*discountCents, rawSubtotal)
					if share > remaining {
						share = remaining
					}
					if share > lines[i].TaxableCents {
						share = lines[i].TaxableCents
					}
				}
				remaining -= share
				br, err := ComputeGSTBreakdown(lines[i].TaxableCents-share, lines[i].GSTRateBPS, "exclusive")
				if err != nil {
					return Totals{}, err
				}
				taxableTotal += br.BaseCents
				totalTax += br.TaxCents
				totalFinal += br.TotalCents
			}
		}
	}

	var roundOffCents int64
	if len(roundOff) > 0 && roundOff[0] {
		rounded := RoundDiv(totalFinal, 100) * 100
		roundOffCents = rounded - totalFinal
		totalFinal = rounded
	}

	var cgst, sgst, igst int64
	if tt == "cgst_sgst" {
		cgst = totalTax / 2
		sgst = totalTax - cgst
	} else if tt == "igst" {
		igst = totalTax
	}

	effectiveRate := 0
	if sameRate {
		effectiveRate = firstRate
	}

	return Totals{
		PriceMode:     mode,
		TaxType:       tt,
		Lines:         lines,
		SubtotalCents: rawSubtotal,
		DiscountCents: discountCents,
		TaxableCents:  taxableTotal,
		TaxRateBPS:    effectiveRate,
		TaxCents:      totalTax,
		CGSTCents:     cgst,
		SGSTCents:     sgst,
		IGSTCents:     igst,
		RoundOffCents: roundOffCents,
		TotalCents:    totalFinal,
	}, nil
}
