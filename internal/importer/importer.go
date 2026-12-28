package importer

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ParsedItem is an extracted candidate item returned during preview before saving.
type ParsedItem struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	SKU         string  `json:"sku"`
	HSNCode     string  `json:"hsn_code"`
	Unit        string  `json:"unit"`
	Quantity    float64 `json:"quantity"`
	PriceCents  int64   `json:"price_cents"`
	PriceMode   string  `json:"price_mode"`
	GSTRateBPS  int     `json:"gst_rate_bps"`
}

// PreviewResult contains parsed items plus user-friendly notes/warnings.
type PreviewResult struct {
	Source   string       `json:"source"`
	Filename string       `json:"filename"`
	Items    []ParsedItem `json:"items"`
	Warnings []string     `json:"warnings"`
}

// ExportItem is a catalog item row written into an exported Excel sheet.
type ExportItem struct {
	Name            string
	Description     string
	HSNCode         string
	SKU             string
	Unit            string
	PriceCents      int64
	PriceMode       string
	GSTRateBPS      int
	BasePriceCents  int64
	TaxCents        int64
	FinalPriceCents int64
}

type Defaults struct {
	PriceMode  string
	GSTRateBPS int
}

var (
	multiSpaceRe = regexp.MustCompile(`\s{2,}|\t+`)
	hsnRe        = regexp.MustCompile(`^\d{4}(\d{2}(\d{2})?)?$`)
	pctRe        = regexp.MustCompile(`^(\d{1,2}(?:\.\d{1,2})?)\s*%$`)
	rowNumRe     = regexp.MustCompile(`^\d{1,3}[.)]?$`)
	cleanNumRe   = regexp.MustCompile(`^(?:INR|USD|EUR|GBP|RS\.?|₹|\$|€|£)?\s*([\d,]+(?:\.\d{1,2})?)$`)
	qtyUnitRe    = regexp.MustCompile(`^(\d+(?:\.\d{1,2})?)\s*([A-Za-z]{1,6})?$`)
)

func normalizeDefaults(d Defaults) Defaults {
	if d.PriceMode != "inclusive" {
		d.PriceMode = "exclusive"
	}
	if d.GSTRateBPS < 0 || d.GSTRateBPS > 10000 {
		d.GSTRateBPS = 1800
	}
	return d
}

// ParseFile inspects file extension and dispatches to the appropriate parser.
func ParseFile(filename string, data []byte, defs Defaults) (PreviewResult, error) {
	defs = normalizeDefaults(defs)
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".xlsx":
		return ParseXLSX(filename, data, defs)
	case ".csv":
		return ParseCSV(filename, data, defs)
	case ".pdf":
		return ParsePDF(filename, data, defs)
	default:
		return PreviewResult{}, fmt.Errorf("unsupported file type %q (upload .xlsx, .csv, or .pdf)", ext)
	}
}

func ParseXLSX(filename string, data []byte, defs Defaults) (PreviewResult, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return PreviewResult{}, fmt.Errorf("could not read Excel file: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return PreviewResult{}, errors.New("Excel file contains no sheets")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return PreviewResult{}, fmt.Errorf("could not read sheet %q: %w", sheets[0], err)
	}
	items, warnings := parseTableRows(rows, defs)
	return PreviewResult{
		Source:   "excel",
		Filename: filename,
		Items:    items,
		Warnings: warnings,
	}, nil
}

func ParseCSV(filename string, data []byte, defs Defaults) (PreviewResult, error) {
	// Strip UTF-8 BOM if present.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true

	var rows [][]string
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return PreviewResult{}, fmt.Errorf("could not read CSV file: %w", err)
		}
		rows = append(rows, rec)
	}
	items, warnings := parseTableRows(rows, defs)
	return PreviewResult{
		Source:   "csv",
		Filename: filename,
		Items:    items,
		Warnings: warnings,
	}, nil
}

type colMap struct {
	name   int
	desc   int
	hsn    int
	sku    int
	unit   int
	qty    int
	price  int
	gst    int
	mode   int
	isMRP  bool
	isInit bool
}

func newColMap() colMap {
	return colMap{name: -1, desc: -1, hsn: -1, sku: -1, unit: -1, qty: -1, price: -1, gst: -1, mode: -1}
}

func normalizeHeader(h string) string {
	s := strings.ToLower(strings.TrimSpace(h))
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.ReplaceAll(s, ".", "")
	return strings.Join(strings.Fields(s), " ")
}

func detectHeader(row []string) (colMap, int) {
	cm := newColMap()
	score := 0
	for i, raw := range row {
		h := normalizeHeader(raw)
		if h == "" {
			continue
		}
		switch {
		case cm.name == -1 && (h == "name" || h == "item" || h == "item name" || h == "product" || h == "product name" || h == "particulars" || h == "service" || h == "title"):
			cm.name = i
			score += 2
		case cm.desc == -1 && (strings.Contains(h, "description") || h == "details" || h == "item description" || h == "desc"):
			cm.desc = i
			score++
		case cm.hsn == -1 && (strings.Contains(h, "hsn") || strings.Contains(h, "sac")):
			cm.hsn = i
			score += 2
		case cm.sku == -1 && (h == "sku" || h == "code" || h == "item code" || h == "part no"):
			cm.sku = i
			score++
		case cm.unit == -1 && (h == "unit" || h == "uom" || h == "units"):
			cm.unit = i
			score++
		case cm.qty == -1 && (h == "qty" || h == "quantity"):
			cm.qty = i
			score++
		case cm.price == -1 && (strings.Contains(h, "mrp") || strings.Contains(h, "price") || strings.Contains(h, "rate") || h == "cost" || strings.Contains(h, "amount")):
			cm.price = i
			if strings.Contains(h, "mrp") || strings.Contains(h, "incl") || strings.Contains(h, "after tax") || strings.Contains(h, "after gst") {
				cm.isMRP = true
			}
			score += 2
		case cm.gst == -1 && (strings.Contains(h, "gst") || strings.Contains(h, "tax")):
			if strings.Contains(h, "mode") || strings.Contains(h, "type") {
				continue
			}
			cm.gst = i
			score += 2
		case cm.mode == -1 && (strings.Contains(h, "mode") || strings.Contains(h, "price type") || strings.Contains(h, "tax incl")):
			cm.mode = i
			score++
		}
	}
	if cm.name == -1 && cm.desc != -1 {
		cm.name = cm.desc
		cm.desc = -1
	}
	if score >= 3 && cm.name != -1 {
		cm.isInit = true
	}
	return cm, score
}

func getCell(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func parsePriceCents(raw string) (int64, bool) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" || s == "-" || s == "—" {
		return 0, false
	}
	m := cleanNumRe.FindStringSubmatch(s)
	if len(m) != 2 {
		return 0, false
	}
	numStr := strings.ReplaceAll(m[1], ",", "")
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
		return 0, false
	}
	return int64(math.Round(val * 100)), true
}

func parseGSTRateBPS(raw string) (int, bool) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
	if s == "" || s == "-" {
		return 0, false
	}
	val, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val < 0 || val > 100 {
		return 0, false
	}
	// If someone entered 0.18 in an Excel % formatted cell exported without %, keep it sane:
	if val > 0 && val < 1 && !strings.Contains(raw, "%") {
		val *= 100
	}
	return int(math.Round(val * 100)), true
}

func parsePriceMode(raw, fallback string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return fallback
	}
	if strings.Contains(s, "incl") || strings.Contains(s, "after") || strings.Contains(s, "mrp") || s == "yes" || s == "true" {
		return "inclusive"
	}
	if strings.Contains(s, "excl") || strings.Contains(s, "before") || s == "no" || s == "false" {
		return "exclusive"
	}
	return fallback
}

func parseTableRows(rows [][]string, defs Defaults) ([]ParsedItem, []string) {
	var warnings []string
	if len(rows) == 0 {
		return []ParsedItem{}, []string{"The file appears to be empty."}
	}

	headerIdx := -1
	cm := newColMap()
	limit := len(rows)
	if limit > 8 {
		limit = 8
	}
	for i := 0; i < limit; i++ {
		cand, _ := detectHeader(rows[i])
		if cand.isInit {
			cm = cand
			headerIdx = i
			break
		}
	}

	startRow := 0
	if headerIdx >= 0 {
		startRow = headerIdx + 1
	} else {
		// Fallback positional assumption: Name | Price | GST%
		cm.name = 0
		cm.price = 1
		cm.gst = 2
		warnings = append(warnings, "No header row detected — assumed columns: Name, Price, GST %. Please review before importing.")
	}

	fallbackMode := defs.PriceMode
	if cm.isMRP {
		fallbackMode = "inclusive"
	}

	items := []ParsedItem{}
	for i := startRow; i < len(rows); i++ {
		row := rows[i]
		name := getCell(row, cm.name)
		if name == "" {
			continue
		}
		// Skip total/summary rows inside spreadsheets.
		lowName := strings.ToLower(name)
		if strings.HasPrefix(lowName, "total") || strings.HasPrefix(lowName, "sub total") || strings.HasPrefix(lowName, "subtotal") || strings.HasPrefix(lowName, "grand total") {
			continue
		}

		priceCents, _ := parsePriceCents(getCell(row, cm.price))
		gstBPS := defs.GSTRateBPS
		if rawGST := getCell(row, cm.gst); rawGST != "" {
			if parsed, ok := parseGSTRateBPS(rawGST); ok {
				gstBPS = parsed
			}
		}
		qty := 1.0
		if rawQty := getCell(row, cm.qty); rawQty != "" {
			if v, err := strconv.ParseFloat(strings.ReplaceAll(rawQty, ",", ""), 64); err == nil && v > 0 {
				qty = math.Round(v*100) / 100
			}
		}
		unit := getCell(row, cm.unit)
		if unit == "" {
			unit = "pcs"
		}
		mode := parsePriceMode(getCell(row, cm.mode), fallbackMode)

		items = append(items, ParsedItem{
			Name:        name,
			Description: getCell(row, cm.desc),
			SKU:         getCell(row, cm.sku),
			HSNCode:     getCell(row, cm.hsn),
			Unit:        unit,
			Quantity:    qty,
			PriceCents:  priceCents,
			PriceMode:   mode,
			GSTRateBPS:  gstBPS,
		})
	}

	if len(items) == 0 {
		warnings = append(warnings, "No item rows were found. Download the Excel template to see the expected format.")
	}
	return items, warnings
}

// ParsePDF extracts table text using pdftotext -layout and identifies item rows.
func ParsePDF(filename string, data []byte, defs Defaults) (PreviewResult, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return PreviewResult{}, errors.New("pdftotext is not installed on this system; please upload an Excel (.xlsx) or CSV file")
	}

	tmp, err := os.CreateTemp("", "billing-import-*.pdf")
	if err != nil {
		return PreviewResult{}, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return PreviewResult{}, err
	}
	tmp.Close()

	cmd := exec.Command("pdftotext", "-layout", tmpPath, "-")
	out, err := cmd.Output()
	if err != nil {
		return PreviewResult{}, fmt.Errorf("could not extract text from PDF: %w", err)
	}

	text := strings.TrimSpace(string(out))
	if text == "" {
		return PreviewResult{
			Source:   "pdf",
			Filename: filename,
			Items:    []ParsedItem{},
			Warnings: []string{"No selectable text found in this PDF (it may be a scanned photo). Please upload an Excel (.xlsx) or CSV file instead."},
		}, nil
	}

	items, warnings := ParsePDFText(text, defs)
	return PreviewResult{
		Source:   "pdf",
		Filename: filename,
		Items:    items,
		Warnings: warnings,
	}, nil
}

func isSkipPDFLine(line string) bool {
	l := strings.ToLower(strings.TrimSpace(line))
	if l == "" || len(l) < 4 {
		return true
	}
	skipPrefixes := []string{
		"invoice", "tax invoice", "bill to", "ship to", "sold by", "from", "gstin",
		"subtotal", "sub total", "grand total", "total ", "total:", "taxable value",
		"cgst", "sgst", "igst", "cess", "round off", "discount", "balance due",
		"amount paid", "amount in words", "rupees ", "dollars ", "thank you",
		"authorised signatory", "authorized signatory", "computer-generated",
		"page ", "bank ", "ifsc", "account no", "upi ", "date:", "issue date", "due date",
		"sr.", "sl.", "s.no", "# ", "item & description", "description ", "particulars ",
	}
	for _, p := range skipPrefixes {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	if strings.Contains(l, "gstin:") || strings.Contains(l, "authorised signatory") || strings.Contains(l, "hsn/sac") {
		return true
	}
	return false
}

// ParsePDFText parses column-aligned text (as emitted by pdftotext -layout) into candidate items.
func ParsePDFText(text string, defs Defaults) ([]ParsedItem, []string) {
	defs = normalizeDefaults(defs)
	lines := strings.Split(text, "\n")
	items := []ParsedItem{}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if isSkipPDFLine(trimmed) {
			continue
		}
		cols := multiSpaceRe.Split(trimmed, -1)
		if len(cols) < 2 {
			continue
		}

		// Strip optional leading serial number.
		if rowNumRe.MatchString(strings.TrimSpace(cols[0])) {
			cols = cols[1:]
		}
		if len(cols) < 2 {
			continue
		}

		// Must start with a textual item description.
		name := strings.TrimSpace(cols[0])
		if name == "" || !containsLetter(name) {
			continue
		}

		type numTok struct {
			cents  int64
			hasCur bool
		}
		var hsn string
		unit := "pcs"
		qty := 1.0
		gstBPS := defs.GSTRateBPS
		var nums []numTok
		var explicitQty bool

		for _, c := range cols[1:] {
			tok := strings.TrimSpace(c)
			if tok == "" || tok == "—" || tok == "-" {
				continue
			}
			// Check GST % token like "18%" or "₹450.00 (18%)"
			if m := pctRe.FindStringSubmatch(tok); len(m) == 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= 0 && v <= 100 {
					gstBPS = int(math.Round(v * 100))
				}
				continue
			}
			if idx := strings.Index(tok, "("); idx >= 0 && strings.HasSuffix(tok, "%)") {
				inside := strings.TrimSuffix(tok[idx+1:], ")")
				if m := pctRe.FindStringSubmatch(inside); len(m) == 2 {
					if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= 0 && v <= 100 {
						gstBPS = int(math.Round(v * 100))
					}
				}
				tok = strings.TrimSpace(tok[:idx])
				if tok == "" {
					continue
				}
			}
			// Check HSN/SAC (4, 6, or 8 digits with no decimal/currency symbol)
			if hsn == "" && hsnRe.MatchString(tok) && !strings.Contains(tok, ".") {
				hsn = tok
				continue
			}
			// Check numeric / price token
			if cents, ok := parsePriceCents(tok); ok {
				nums = append(nums, numTok{cents: cents, hasCur: hasCurrencyPrefix(tok)})
				continue
			}
			// Check qty+unit token like "2.5 hrs" or "10 kg"
			if m := qtyUnitRe.FindStringSubmatch(tok); len(m) >= 2 && containsLetter(tok) {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
					qty = math.Round(v*100) / 100
					if len(m) >= 3 && m[2] != "" {
						unit = strings.ToLower(m[2])
					}
					explicitQty = true
				}
			}
		}

		if len(nums) == 0 {
			continue
		}
		priceIdx := 0
		if !explicitQty && len(nums) >= 2 && !nums[0].hasCur && nums[0].cents > 0 && nums[0].cents <= 100000 {
			qty = float64(nums[0].cents) / 100.0
			priceIdx = 1
		}
		priceCents := nums[priceIdx].cents

		items = append(items, ParsedItem{
			Name:       name,
			HSNCode:    hsn,
			Unit:       unit,
			Quantity:   qty,
			PriceCents: priceCents,
			PriceMode:  defs.PriceMode,
			GSTRateBPS: gstBPS,
		})
	}

	var warnings []string
	if len(items) == 0 {
		warnings = append(warnings, "Could not detect item rows automatically in this PDF. Try uploading an Excel (.xlsx) or CSV file instead.")
	} else {
		warnings = append(warnings, "Please carefully review prices, quantities, and GST % extracted from the PDF before importing.")
	}
	return items, warnings
}

func containsLetter(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

func hasCurrencyPrefix(s string) bool {
	u := strings.ToUpper(strings.TrimSpace(s))
	return strings.HasPrefix(u, "₹") || strings.HasPrefix(u, "$") || strings.HasPrefix(u, "€") ||
		strings.HasPrefix(u, "£") || strings.HasPrefix(u, "RS") || strings.HasPrefix(u, "INR") || strings.HasPrefix(u, "USD")
}

// BuildTemplateXLSX creates a foolproof Excel workbook with dropdowns, live GST formulas, and an Instructions sheet.
func BuildTemplateXLSX() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Items"
	f.SetSheetName("Sheet1", sheet)

	headers := []string{
		"Name", "Description", "HSN Code", "SKU", "Unit",
		"Price", "Price Mode", "GST %",
		"Before GST (Auto)", "GST Amount (Auto)", "Final Price (Auto)",
	}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}

	sampleRows := [][]any{
		{"Consulting Hour", "Strategy & setup", "998314", "SRV-001", "hrs", 1000.00, "exclusive", 18},
		{"Printed Guide", "MRP includes 5% GST", "4901", "BK-001", "pcs", 105.00, "inclusive", 5},
		{"Paper Ream (A4)", "500 sheets bundle", "4802", "STN-010", "pack", 250.00, "exclusive", 12},
		{"Fresh Produce", "Exempt item (0% GST)", "0709", "EX-001", "kg", 80.00, "exclusive", 0},
	}
	for rIdx, row := range sampleRows {
		rowNum := rIdx + 2
		for cIdx, val := range row {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rowNum)
			_ = f.SetCellValue(sheet, cell, val)
		}
	}

	// Add live Excel/LibreOffice GST preview formulas for rows 2..500.
	const lastRow = 500
	for r := 2; r <= lastRow; r++ {
		iCell := fmt.Sprintf("I%d", r)
		jCell := fmt.Sprintf("J%d", r)
		kCell := fmt.Sprintf("K%d", r)
		_ = f.SetCellFormula(sheet, iCell, fmt.Sprintf(`IF(OR(A%d="",F%d=""),"",IF(LOWER(G%d)="inclusive",ROUND(F%d/(1+IF(H%d="",0,H%d)/100),2),ROUND(F%d,2)))`, r, r, r, r, r, r, r))
		_ = f.SetCellFormula(sheet, jCell, fmt.Sprintf(`IF(OR(A%d="",F%d=""),"",ROUND(K%d-I%d,2))`, r, r, r, r))
		_ = f.SetCellFormula(sheet, kCell, fmt.Sprintf(`IF(OR(A%d="",F%d=""),"",IF(LOWER(G%d)="inclusive",ROUND(F%d,2),ROUND(F%d*(1+IF(H%d="",0,H%d)/100),2)))`, r, r, r, r, r, r, r))
	}

	// Styling
	inputHeaderStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"0F172A"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	autoHeaderStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"1D4ED8"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	textStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 49}) // "@" keep HSN/SKU leading zeros
	moneyStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 4}) // "#,##0.00"
	autoMoneyStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt: 4,
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
		Font:   &excelize.Font{Color: "334155"},
	})
	finalAutoStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt: 4,
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"EFF6FF"}, Pattern: 1},
		Font:   &excelize.Font{Bold: true, Color: "1D4ED8"},
	})

	_ = f.SetCellStyle(sheet, "A1", "H1", inputHeaderStyle)
	_ = f.SetCellStyle(sheet, "I1", "K1", autoHeaderStyle)
	_ = f.SetRowHeight(sheet, 1, 24)
	_ = f.SetCellStyle(sheet, "C2", fmt.Sprintf("D%d", lastRow), textStyle)
	_ = f.SetCellStyle(sheet, "F2", fmt.Sprintf("F%d", lastRow), moneyStyle)
	_ = f.SetCellStyle(sheet, "I2", fmt.Sprintf("J%d", lastRow), autoMoneyStyle)
	_ = f.SetCellStyle(sheet, "K2", fmt.Sprintf("K%d", lastRow), finalAutoStyle)

	// Freeze header & add auto-filter
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, Split: false, XSplit: 0, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	_ = f.AutoFilter(sheet, "A1:H1", nil)

	// Dropdown validations (friendly warning style for Unit/GST so custom values still work)
	dvMode := excelize.NewDataValidation(true)
	dvMode.Sqref = fmt.Sprintf("G2:G%d", lastRow)
	_ = dvMode.SetDropList([]string{"exclusive", "inclusive"})
	dvMode.SetInput("Price Mode", "exclusive = price before GST\ninclusive = final price after GST")
	_ = f.AddDataValidation(sheet, dvMode)

	infoStyle := "information"

	dvGST := excelize.NewDataValidation(true)
	dvGST.Sqref = fmt.Sprintf("H2:H%d", lastRow)
	_ = dvGST.SetDropList([]string{"0", "5", "12", "18", "28"})
	dvGST.ErrorStyle = &infoStyle
	dvGST.SetInput("GST %", "Pick a slab (0, 5, 12, 18, 28) or type any rate.")
	_ = f.AddDataValidation(sheet, dvGST)

	dvUnit := excelize.NewDataValidation(true)
	dvUnit.Sqref = fmt.Sprintf("E2:E%d", lastRow)
	_ = dvUnit.SetDropList([]string{"pcs", "hrs", "kg", "g", "ltr", "box", "pack", "set", "service"})
	dvUnit.ErrorStyle = &infoStyle
	_ = f.AddDataValidation(sheet, dvUnit)

	widths := map[string]float64{
		"A": 22, "B": 26, "C": 13, "D": 12, "E": 10,
		"F": 13, "G": 14, "H": 10, "I": 18, "J": 18, "K": 18,
	}
	for col, w := range widths {
		_ = f.SetColWidth(sheet, col, col, w)
	}

	// Second sheet: Simple instructions
	helpSheet := "Instructions"
	_, _ = f.NewSheet(helpSheet)
	_ = f.SetColWidth(helpSheet, "A", "A", 22)
	_ = f.SetColWidth(helpSheet, "B", "B", 68)
	helpRows := [][]string{
		{"How to Use This File", "Fill your items on the 'Items' sheet (delete or edit the 4 sample rows), save, then upload it in Billing App → Items & GST → Import Excel / PDF."},
		{"Name (Required)", "Short product or service name shown on invoices (e.g. Consulting Hour)."},
		{"Description", "Optional extra detail shown below the name."},
		{"HSN Code", "Optional 4, 6, or 8 digit HSN/SAC code for GST invoices."},
		{"SKU", "Optional internal product code."},
		{"Unit", "Pick from dropdown (pcs, hrs, kg, box, pack, etc.) or type your own."},
		{"Price", "Enter the price number only (no ₹ or $ sign needed)."},
		{"Price Mode", "Choose 'exclusive' if Price is BEFORE GST, or 'inclusive' if Price is AFTER GST (MRP)."},
		{"GST %", "Pick 0, 5, 12, 18, 28 from dropdown or type any custom rate (e.g. 1.5)."},
		{"Blue Auto Columns", "Columns I, J, K calculate Before GST, GST Amount, and Final Price automatically in Excel. They are ignored on import because the app recalculates them accurately."},
		{"Tip", "You can also leave rows blank at the bottom — only filled rows are imported."},
	}
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "0F172A"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
	})
	wrapStyle, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "center"}})
	for i, hr := range helpRows {
		r := i + 1
		_ = f.SetCellValue(helpSheet, fmt.Sprintf("A%d", r), hr[0])
		_ = f.SetCellValue(helpSheet, fmt.Sprintf("B%d", r), hr[1])
		_ = f.SetCellStyle(helpSheet, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), titleStyle)
		_ = f.SetCellStyle(helpSheet, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), wrapStyle)
		_ = f.SetRowHeight(helpSheet, r, 26)
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// BuildExportXLSX exports the items catalog to a clean Excel workbook.
func BuildExportXLSX(items []ExportItem) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Items"
	f.SetSheetName("Sheet1", sheet)

	headers := []string{"Name", "Description", "HSN Code", "SKU", "Unit", "Entered Price", "Price Mode", "GST %", "Before GST", "GST Amount", "Final Price"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for rIdx, it := range items {
		row := []any{
			it.Name,
			it.Description,
			it.HSNCode,
			it.SKU,
			it.Unit,
			float64(it.PriceCents) / 100.0,
			it.PriceMode,
			float64(it.GSTRateBPS) / 100.0,
			float64(it.BasePriceCents) / 100.0,
			float64(it.TaxCents) / 100.0,
			float64(it.FinalPriceCents) / 100.0,
		}
		for cIdx, val := range row {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			_ = f.SetCellValue(sheet, cell, val)
		}
	}

	styleID, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"0F172A"}, Pattern: 1},
	})
	_ = f.SetCellStyle(sheet, "A1", "K1", styleID)
	widths := map[string]float64{"A": 22, "B": 26, "C": 12, "D": 12, "E": 8, "F": 14, "G": 12, "H": 9, "I": 13, "J": 12, "K": 13}
	for col, w := range widths {
		_ = f.SetColWidth(sheet, col, col, w)
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
