package importer

import (
	"bytes"
	"fmt"

	"github.com/xuri/excelize/v2"
)

type GSTR1Export struct {
	BusinessName    string
	BusinessGSTIN   string
	Period          string
	GrossSalesCents int64
	CreditCents     int64
	NetSalesCents   int64
	OutputGSTCents  int64
	OutputCGSTCents int64
	OutputSGSTCents int64
	OutputIGSTCents int64
	InputGSTCents   int64
	NetGSTPayable   int64
	ExpensesCents   int64
	ProfitCents     int64
	Slabs           []GSTR1SlabExport
	B2B             []GSTR1B2BExport
	B2CS            []GSTR1B2CSExport
}

type GSTR1SlabExport struct {
	RateBPS      int
	TaxableCents int64
	CGSTCents    int64
	SGSTCents    int64
	IGSTCents    int64
	TaxCents     int64
	TotalCents   int64
}

type GSTR1B2BExport struct {
	InvoiceNumber string
	IssueDate     string
	CustomerName  string
	CustomerGSTIN string
	PlaceOfSupply string
	TaxType       string
	RateBPS       int
	TaxableCents  int64
	CGSTCents     int64
	SGSTCents     int64
	IGSTCents     int64
	TotalCents    int64
}

type GSTR1B2CSExport struct {
	PlaceOfSupply string
	TaxType       string
	RateBPS       int
	TaxableCents  int64
	CGSTCents     int64
	SGSTCents     int64
	IGSTCents     int64
	TaxCents      int64
	TotalCents    int64
}

func money(c int64) float64 { return float64(c) / 100.0 }

// BuildGSTR1XLSX produces a CA-ready Excel workbook with Summary, B2B, and B2CS sheets.
func BuildGSTR1XLSX(rep GSTR1Export) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	hdrStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"0F766E"}, Pattern: 1},
	})
	numStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 4})
	boldStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})

	// Sheet 1: Summary
	sum := "Summary"
	f.SetSheetName("Sheet1", sum)
	periodLabel := rep.Period
	if periodLabel == "" {
		periodLabel = "All Time"
	}
	_ = f.SetCellValue(sum, "A1", "GSTR-1 / GST Summary Report")
	_ = f.SetCellStyle(sum, "A1", "B1", hdrStyle)
	_ = f.SetCellValue(sum, "A2", "Business")
	_ = f.SetCellValue(sum, "B2", rep.BusinessName)
	_ = f.SetCellValue(sum, "A3", "GSTIN")
	_ = f.SetCellValue(sum, "B3", rep.BusinessGSTIN)
	_ = f.SetCellValue(sum, "A4", "Period")
	_ = f.SetCellValue(sum, "B4", periodLabel)

	kv := []struct {
		k string
		v int64
	}{
		{"Gross Sales (Incl. GST)", rep.GrossSalesCents},
		{"Credit Notes / Returns", rep.CreditCents},
		{"Net Sales", rep.NetSalesCents},
		{"Output GST (CGST)", rep.OutputCGSTCents},
		{"Output GST (SGST)", rep.OutputSGSTCents},
		{"Output GST (IGST)", rep.OutputIGSTCents},
		{"Total Output GST", rep.OutputGSTCents},
		{"Expenses / Purchases", rep.ExpensesCents},
		{"Input GST Credit (ITC)", rep.InputGSTCents},
		{"Net GST Payable", rep.NetGSTPayable},
		{"Estimated Profit (Excl. GST)", rep.ProfitCents},
	}
	for i, row := range kv {
		r := 6 + i
		_ = f.SetCellValue(sum, fmt.Sprintf("A%d", r), row.k)
		_ = f.SetCellValue(sum, fmt.Sprintf("B%d", r), money(row.v))
		_ = f.SetCellStyle(sum, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), numStyle)
		if row.k == "Net Sales" || row.k == "Net GST Payable" || row.k == "Estimated Profit (Excl. GST)" {
			_ = f.SetCellStyle(sum, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), boldStyle)
		}
	}

	slabStart := 19
	slabHdr := []string{"GST Rate %", "Taxable Value", "CGST", "SGST", "IGST", "Total GST", "Invoice Value"}
	for i, h := range slabHdr {
		cell, _ := excelize.CoordinatesToCellName(i+1, slabStart)
		_ = f.SetCellValue(sum, cell, h)
	}
	_ = f.SetCellStyle(sum, fmt.Sprintf("A%d", slabStart), fmt.Sprintf("G%d", slabStart), hdrStyle)
	for idx, s := range rep.Slabs {
		r := slabStart + 1 + idx
		vals := []any{float64(s.RateBPS) / 100.0, money(s.TaxableCents), money(s.CGSTCents), money(s.SGSTCents), money(s.IGSTCents), money(s.TaxCents), money(s.TotalCents)}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, r)
			_ = f.SetCellValue(sum, cell, v)
		}
		_ = f.SetCellStyle(sum, fmt.Sprintf("B%d", r), fmt.Sprintf("G%d", r), numStyle)
	}
	_ = f.SetColWidth(sum, "A", "A", 30)
	_ = f.SetColWidth(sum, "B", "G", 16)

	// Sheet 2: B2B
	b2b := "B2B"
	_, _ = f.NewSheet(b2b)
	b2bHdr := []string{"Invoice #", "Date", "Customer", "GSTIN", "Place of Supply", "Tax Type", "GST %", "Taxable", "CGST", "SGST", "IGST", "Total"}
	for i, h := range b2bHdr {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(b2b, cell, h)
	}
	_ = f.SetCellStyle(b2b, "A1", "L1", hdrStyle)
	for idx, row := range rep.B2B {
		r := idx + 2
		vals := []any{
			row.InvoiceNumber, row.IssueDate, row.CustomerName, row.CustomerGSTIN,
			row.PlaceOfSupply, row.TaxType, float64(row.RateBPS) / 100.0,
			money(row.TaxableCents), money(row.CGSTCents), money(row.SGSTCents), money(row.IGSTCents), money(row.TotalCents),
		}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, r)
			_ = f.SetCellValue(b2b, cell, v)
		}
		_ = f.SetCellStyle(b2b, fmt.Sprintf("H%d", r), fmt.Sprintf("L%d", r), numStyle)
	}
	_ = f.SetColWidth(b2b, "A", "D", 18)
	_ = f.SetColWidth(b2b, "E", "L", 14)

	// Sheet 3: B2CS
	b2cs := "B2CS"
	_, _ = f.NewSheet(b2cs)
	b2csHdr := []string{"Place of Supply", "Tax Type", "GST %", "Taxable", "CGST", "SGST", "IGST", "Total GST", "Total"}
	for i, h := range b2csHdr {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(b2cs, cell, h)
	}
	_ = f.SetCellStyle(b2cs, "A1", "I1", hdrStyle)
	for idx, row := range rep.B2CS {
		r := idx + 2
		vals := []any{
			row.PlaceOfSupply, row.TaxType, float64(row.RateBPS) / 100.0,
			money(row.TaxableCents), money(row.CGSTCents), money(row.SGSTCents), money(row.IGSTCents), money(row.TaxCents), money(row.TotalCents),
		}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, r)
			_ = f.SetCellValue(b2cs, cell, v)
		}
		_ = f.SetCellStyle(b2cs, fmt.Sprintf("D%d", r), fmt.Sprintf("I%d", r), numStyle)
	}
	_ = f.SetColWidth(b2cs, "A", "I", 15)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type InvoiceExportRow struct {
	InvoiceNumber string
	IssueDate     string
	DueDate       string
	Status        string
	CustomerName  string
	CustomerGSTIN string
	PlaceOfSupply string
	Currency      string
	SubtotalCents int64
	DiscountCents int64
	TaxableCents  int64
	CGSTCents     int64
	SGSTCents     int64
	IGSTCents     int64
	RoundOffCents int64
	TotalCents    int64
	PaidCents     int64
	BalanceCents  int64
}

// BuildInvoicesExportXLSX produces a clean invoice register Excel workbook.
func BuildInvoicesExportXLSX(businessName string, rows []InvoiceExportRow) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Invoices"
	f.SetSheetName("Sheet1", sheet)

	hdrStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"7C2D12"}, Pattern: 1},
	})
	numStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 4})
	boldNumStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 4})
	boldStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})

	title := "Invoice Register"
	if businessName != "" {
		title = businessName + " — Invoice Register"
	}
	_ = f.SetCellValue(sheet, "A1", title)
	_ = f.SetCellStyle(sheet, "A1", "A1", boldStyle)

	headers := []string{
		"Invoice #", "Issue Date", "Due Date", "Status", "Customer", "GSTIN",
		"Place of Supply", "Currency", "Subtotal", "Discount", "Taxable",
		"CGST", "SGST", "IGST", "Round Off", "Total", "Paid", "Balance",
	}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 3)
		_ = f.SetCellValue(sheet, cell, h)
	}
	_ = f.SetCellStyle(sheet, "A3", "R3", hdrStyle)

	var sumTaxable, sumCGST, sumSGST, sumIGST, sumTotal, sumPaid, sumBal int64
	for idx, row := range rows {
		r := idx + 4
		vals := []any{
			row.InvoiceNumber, row.IssueDate, row.DueDate, row.Status, row.CustomerName, row.CustomerGSTIN,
			row.PlaceOfSupply, row.Currency, money(row.SubtotalCents), money(row.DiscountCents), money(row.TaxableCents),
			money(row.CGSTCents), money(row.SGSTCents), money(row.IGSTCents), money(row.RoundOffCents),
			money(row.TotalCents), money(row.PaidCents), money(row.BalanceCents),
		}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, r)
			_ = f.SetCellValue(sheet, cell, v)
		}
		_ = f.SetCellStyle(sheet, fmt.Sprintf("I%d", r), fmt.Sprintf("R%d", r), numStyle)
		if row.Status != "void" && row.Status != "quote" {
			sumTaxable += row.TaxableCents
			sumCGST += row.CGSTCents
			sumSGST += row.SGSTCents
			sumIGST += row.IGSTCents
			sumTotal += row.TotalCents
			sumPaid += row.PaidCents
			sumBal += row.BalanceCents
		}
	}

	totRow := len(rows) + 4
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", totRow), "TOTAL (excl. void/quotes)")
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", totRow), fmt.Sprintf("A%d", totRow), boldStyle)
	_ = f.SetCellValue(sheet, fmt.Sprintf("K%d", totRow), money(sumTaxable))
	_ = f.SetCellValue(sheet, fmt.Sprintf("L%d", totRow), money(sumCGST))
	_ = f.SetCellValue(sheet, fmt.Sprintf("M%d", totRow), money(sumSGST))
	_ = f.SetCellValue(sheet, fmt.Sprintf("N%d", totRow), money(sumIGST))
	_ = f.SetCellValue(sheet, fmt.Sprintf("P%d", totRow), money(sumTotal))
	_ = f.SetCellValue(sheet, fmt.Sprintf("Q%d", totRow), money(sumPaid))
	_ = f.SetCellValue(sheet, fmt.Sprintf("R%d", totRow), money(sumBal))
	_ = f.SetCellStyle(sheet, fmt.Sprintf("K%d", totRow), fmt.Sprintf("R%d", totRow), boldNumStyle)

	_ = f.SetColWidth(sheet, "A", "A", 18)
	_ = f.SetColWidth(sheet, "B", "C", 13)
	_ = f.SetColWidth(sheet, "D", "D", 11)
	_ = f.SetColWidth(sheet, "E", "E", 24)
	_ = f.SetColWidth(sheet, "F", "F", 18)
	_ = f.SetColWidth(sheet, "G", "H", 13)
	_ = f.SetColWidth(sheet, "I", "R", 13)
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, Split: false, XSplit: 0, YSplit: 3, TopLeftCell: "A4", ActivePane: "bottomLeft"})
	lastRow := len(rows) + 3
	if lastRow < 3 {
		lastRow = 3
	}
	_ = f.AutoFilter(sheet, fmt.Sprintf("A3:R%d", lastRow), nil)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
