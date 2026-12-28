package billing

import "testing"

func TestComputeGSTBreakdownExclusive(t *testing.T) {
	// 1000.00 before tax + 18% GST = 180.00 tax -> 1180.00 final
	b, err := ComputeGSTBreakdown(100000, 1800, "exclusive")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.BaseCents != 100000 || b.TaxCents != 18000 || b.TotalCents != 118000 {
		t.Fatalf("unexpected breakdown: %+v", b)
	}
	if b.CGSTCents != 9000 || b.SGSTCents != 9000 {
		t.Fatalf("unexpected split: cgst=%d sgst=%d", b.CGSTCents, b.SGSTCents)
	}
}

func TestComputeGSTBreakdownInclusive(t *testing.T) {
	// 1180.00 after tax with 18% GST -> 1000.00 before tax + 180.00 tax
	b, err := ComputeGSTBreakdown(118000, 1800, "inclusive")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.BaseCents != 100000 || b.TaxCents != 18000 || b.TotalCents != 118000 {
		t.Fatalf("unexpected breakdown: %+v", b)
	}
	// Odd tax split must still sum exactly to total tax
	b2, err := ComputeGSTBreakdown(10000, 500, "inclusive") // 100.00 incl 5% -> 95.24 + 4.76
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b2.BaseCents+b2.TaxCents != 10000 || b2.CGSTCents+b2.SGSTCents != b2.TaxCents {
		t.Fatalf("rounding invariant broken: %+v", b2)
	}
}

func TestCalculateInvoiceExclusiveWithGST(t *testing.T) {
	tot, err := CalculateInvoice([]LineInput{
		{Description: "Design sprint", Quantity: 2.5, UnitPriceCents: 15000, GSTRateBPS: 1800},
		{Description: "Hosting setup", Quantity: 1, UnitPriceCents: 9999, GSTRateBPS: 1800},
	}, 2499, "exclusive", "cgst_sgst")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tot.SubtotalCents != 47499 {
		t.Fatalf("expected subtotal 47499, got %d", tot.SubtotalCents)
	}
	if tot.TaxableCents != 45000 || tot.TaxCents != 8100 || tot.TotalCents != 53100 {
		t.Fatalf("unexpected totals: %+v", tot)
	}
	if tot.CGSTCents != 4050 || tot.SGSTCents != 4050 || tot.IGSTCents != 0 {
		t.Fatalf("unexpected GST split: %+v", tot)
	}
}

func TestCalculateInvoiceInclusiveMixedRates(t *testing.T) {
	tot, err := CalculateInvoice([]LineInput{
		{Description: "Laptop (incl 18%)", Quantity: 1, UnitPriceCents: 118000, GSTRateBPS: 1800},
		{Description: "Notebook (incl 5%)", Quantity: 1, UnitPriceCents: 10500, GSTRateBPS: 500},
	}, 0, "inclusive", "igst")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tot.SubtotalCents != 110000 || tot.TaxCents != 18500 || tot.TotalCents != 128500 {
		t.Fatalf("unexpected totals: %+v", tot)
	}
	if tot.IGSTCents != 18500 || tot.CGSTCents != 0 || tot.SGSTCents != 0 {
		t.Fatalf("expected IGST=18500, got %+v", tot)
	}
	if tot.TaxRateBPS != 0 {
		t.Fatalf("expected mixed effective rate 0, got %d", tot.TaxRateBPS)
	}
}

func TestCalculateInvoiceNoGST(t *testing.T) {
	tot, err := CalculateInvoice([]LineInput{
		{Description: "Exempt service", Quantity: 1, UnitPriceCents: 50000, GSTRateBPS: 1800},
	}, 0, "exclusive", "none")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tot.TaxCents != 0 || tot.TotalCents != 50000 {
		t.Fatalf("expected no tax, got %+v", tot)
	}
}

func TestCalculateInvoiceValidation(t *testing.T) {
	cases := []struct {
		name     string
		items    []LineInput
		discount int64
		mode     string
		taxType  string
	}{
		{"empty items", nil, 0, "exclusive", "cgst_sgst"},
		{"blank description", []LineInput{{Description: "  ", Quantity: 1, UnitPriceCents: 100}}, 0, "exclusive", "cgst_sgst"},
		{"zero qty", []LineInput{{Description: "Item", Quantity: 0, UnitPriceCents: 100}}, 0, "exclusive", "cgst_sgst"},
		{"negative price", []LineInput{{Description: "Item", Quantity: 1, UnitPriceCents: -1}}, 0, "exclusive", "cgst_sgst"},
		{"negative discount", []LineInput{{Description: "Item", Quantity: 1, UnitPriceCents: 100}}, -1, "exclusive", "cgst_sgst"},
		{"discount exceeds subtotal", []LineInput{{Description: "Item", Quantity: 1, UnitPriceCents: 100}}, 101, "exclusive", "cgst_sgst"},
		{"tax too high", []LineInput{{Description: "Item", Quantity: 1, UnitPriceCents: 100, GSTRateBPS: 10001}}, 0, "exclusive", "cgst_sgst"},
		{"bad price mode", []LineInput{{Description: "Item", Quantity: 1, UnitPriceCents: 100}}, 0, "bogus", "cgst_sgst"},
		{"bad tax type", []LineInput{{Description: "Item", Quantity: 1, UnitPriceCents: 100}}, 0, "exclusive", "vat"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := CalculateInvoice(tc.items, tc.discount, tc.mode, tc.taxType); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestNormalizeAndFormat(t *testing.T) {
	cur, err := NormalizeCurrency(" inr ")
	if err != nil || cur != "INR" {
		t.Fatalf("expected INR, got %q (%v)", cur, err)
	}
	if _, err := NormalizeCurrency("US"); err == nil {
		t.Fatal("expected error for invalid currency")
	}
	if got := FormatInvoiceNumber("bill", 2026, 7); got != "BILL-2026-0007" {
		t.Fatalf("unexpected invoice number: %s", got)
	}
}
