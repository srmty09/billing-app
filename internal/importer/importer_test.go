package importer

import "testing"

func TestParseCSV(t *testing.T) {
	csvData := "\xef\xbb\xbfName,Description,HSN Code,SKU,Unit,Price,Price Mode,GST %\n" +
		"Wireless Mouse,Optical,8471,MS-01,pcs,₹500.00,exclusive,18\n" +
		"Notebook,Rule page,4820,NB-02,pcs,105.00,inclusive,5%\n" +
		"Total,,,,,605.00,,\n"

	res, err := ParseCSV("items.csv", []byte(csvData), Defaults{PriceMode: "exclusive", GSTRateBPS: 1800})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("expected 2 items, got %d: %+v", len(res.Items), res.Items)
	}
	if res.Items[0].Name != "Wireless Mouse" || res.Items[0].PriceCents != 50000 || res.Items[0].GSTRateBPS != 1800 || res.Items[0].HSNCode != "8471" {
		t.Fatalf("unexpected item 0: %+v", res.Items[0])
	}
	if res.Items[1].PriceMode != "inclusive" || res.Items[1].PriceCents != 10500 || res.Items[1].GSTRateBPS != 500 {
		t.Fatalf("unexpected item 1: %+v", res.Items[1])
	}
}

func TestTemplateAndRoundTripXLSX(t *testing.T) {
	xlsx, err := BuildTemplateXLSX()
	if err != nil {
		t.Fatalf("build template: %v", err)
	}
	res, err := ParseXLSX("template.xlsx", xlsx, Defaults{PriceMode: "exclusive", GSTRateBPS: 1800})
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}
	if len(res.Items) != 4 {
		t.Fatalf("expected 4 template items, got %d", len(res.Items))
	}
	if res.Items[0].Name != "Consulting Hour" || res.Items[0].PriceCents != 100000 || res.Items[0].GSTRateBPS != 1800 {
		t.Fatalf("unexpected item 0: %+v", res.Items[0])
	}
	if res.Items[1].PriceMode != "inclusive" || res.Items[1].GSTRateBPS != 500 {
		t.Fatalf("unexpected item 1: %+v", res.Items[1])
	}
	if res.Items[2].Name != "Paper Ream (A4)" || res.Items[2].GSTRateBPS != 1200 {
		t.Fatalf("unexpected item 2: %+v", res.Items[2])
	}
	if res.Items[3].Name != "Fresh Produce" || res.Items[3].GSTRateBPS != 0 {
		t.Fatalf("unexpected item 3: %+v", res.Items[3])
	}
}

func TestParsePDFText(t *testing.T) {
	sample := `
TAX INVOICE
Bill To: Northstar Labs
GSTIN: 29ABCDE1234F1Z5

#   Item & Description          HSN/SAC    Qty    Rate         Taxable      GST            Amount
1   API Integration Service     998314     2.5    ₹1,000.00    ₹2,500.00    ₹450.00 (18%)  ₹2,950.00
2   Printed Manual              4901       2      ₹105.00      ₹200.00      ₹10.00 (5%)    ₹210.00

Subtotal                                                                                    ₹2,700.00
Grand Total                                                                                 ₹3,160.00
Authorised Signatory
`
	items, _ := ParsePDFText(sample, Defaults{PriceMode: "exclusive", GSTRateBPS: 1800})
	if len(items) != 2 {
		t.Fatalf("expected 2 pdf items, got %d: %+v", len(items), items)
	}
	if items[0].Name != "API Integration Service" || items[0].HSNCode != "998314" || items[0].PriceCents != 100000 || items[0].GSTRateBPS != 1800 {
		t.Fatalf("unexpected pdf item 0: %+v", items[0])
	}
	if items[1].Name != "Printed Manual" || items[1].HSNCode != "4901" || items[1].PriceCents != 10500 || items[1].GSTRateBPS != 500 {
		t.Fatalf("unexpected pdf item 1: %+v", items[1])
	}
}
