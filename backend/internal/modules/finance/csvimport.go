package finance

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

const (
	maxImportBytes = 2 << 20 // 2 MiB of CSV text
	maxImportRows  = 5000
	previewRows    = 15
)

// DateFormats are the layouts the importer understands (Go reference time).
var DateFormats = []string{"2006-01-02", "02/01/2006", "01/02/2006", "02-01-2006", "02.01.2006", "02/01/06", "2 Jan 2006", "02 Jan 2006", "Jan 2, 2006", "02-Jan-2006", "02-Jan-06"}

type ImportBatch struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID       uuid.UUID `gorm:"type:uuid" json:"-"`
	Filename     string    `json:"filename"`
	RowsImported int       `json:"rows_imported"`
	RowsSkipped  int       `json:"rows_skipped"`
	CreatedAt    time.Time `json:"created_at"`
}

// Mapping tells the importer how to read a bank's CSV. Either AmountColumn (signed amounts)
// or DebitColumn/CreditColumn (separate columns) must be set. Columns are 0-based indexes.
type Mapping struct {
	DateColumn        int    `json:"date_column"`
	DescriptionColumn int    `json:"description_column"`
	AmountColumn      *int   `json:"amount_column"`
	DebitColumn       *int   `json:"debit_column"`
	CreditColumn      *int   `json:"credit_column"`
	DateFormat        string `json:"date_format"`
	// NegativeIsExpense: with a single amount column, negative numbers are expenses (most banks).
	NegativeIsExpense bool `json:"negative_is_expense"`
	HasHeader         bool `json:"has_header"`
}

type ImportRequest struct {
	Filename string  `json:"filename" binding:"max=200"`
	CSV      string  `json:"csv" binding:"required"`
	Mapping  Mapping `json:"mapping"`
	DryRun   bool    `json:"dry_run"`
}

type PreviewRequest struct {
	CSV string `json:"csv" binding:"required"`
}

type Preview struct {
	Delimiter   string     `json:"delimiter"`
	Rows        [][]string `json:"rows"` // first rows, including the header if any
	TotalRows   int        `json:"total_rows"`
	Suggested   Mapping    `json:"suggested_mapping"`
	DateFormats []string   `json:"date_formats"`
}

type ParsedRow struct {
	Line        int        `json:"line"`
	OccurredOn  string     `json:"occurred_on"`
	Description string     `json:"description"`
	Kind        string     `json:"kind"`
	AmountMinor int64      `json:"amount_minor"`
	CategoryID  *uuid.UUID `json:"category_id"`
	Duplicate   bool       `json:"duplicate"`
}

type RowError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

type ImportResult struct {
	Batch      *ImportBatch `json:"batch,omitempty"`
	Valid      int          `json:"valid"`
	Duplicates int          `json:"duplicates"`
	Errors     []RowError   `json:"errors"`
	Sample     []ParsedRow  `json:"sample"`
}

func readCSV(text string) ([][]string, rune, error) {
	if len(text) > maxImportBytes {
		return nil, 0, fields.ValidationError{"csv": "file is larger than 2 MB"}
	}
	text = strings.TrimPrefix(text, "\ufeff") // Excel's UTF-8 BOM
	if !utf8.ValidString(text) {
		return nil, 0, fields.ValidationError{"csv": "file must be UTF-8 text (re-export it as CSV UTF-8)"}
	}
	delim := detectDelimiter(text)
	r := csv.NewReader(strings.NewReader(text))
	r.Comma, r.LazyQuotes, r.FieldsPerRecord, r.TrimLeadingSpace = delim, true, -1, true
	var rows [][]string
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, fields.ValidationError{"csv": "could not read CSV: " + err.Error()}
		}
		if len(rows) >= maxImportRows+1 {
			return nil, 0, fields.ValidationError{"csv": fmt.Sprintf("at most %d rows per import", maxImportRows)}
		}
		if strings.TrimSpace(strings.Join(rec, "")) != "" {
			rows = append(rows, rec)
		}
	}
	if len(rows) == 0 {
		return nil, 0, fields.ValidationError{"csv": "file is empty"}
	}
	return rows, delim, nil
}

func detectDelimiter(text string) rune {
	first, _, _ := strings.Cut(text, "\n")
	best, bestN := ',', 0
	for _, d := range []rune{',', ';', '\t', '|'} {
		if n := strings.Count(first, string(d)); n > bestN {
			best, bestN = d, n
		}
	}
	return best
}

var (
	reDate   = regexp.MustCompile(`(?i)^(txn |transaction |value |posting )?date`)
	reDesc   = regexp.MustCompile(`(?i)(description|narration|particulars|details|remarks|payee|merchant|memo)`)
	reDebit  = regexp.MustCompile(`(?i)(debit|withdrawal|paid out|money out|dr\b)`)
	reCredit = regexp.MustCompile(`(?i)(credit|deposit|paid in|money in|cr\b)`)
	reAmount = regexp.MustCompile(`(?i)^(amount|amt|value|transaction amount)`)
)

// PreviewCSV reads the file and guesses a mapping from the header.
func (s *Service) PreviewCSV(in PreviewRequest) (*Preview, error) {
	rows, delim, err := readCSV(in.CSV)
	if err != nil {
		return nil, err
	}
	p := &Preview{Delimiter: string(delim), TotalRows: len(rows), DateFormats: DateFormats, Rows: rows[:min(len(rows), previewRows)]}
	m := Mapping{DateColumn: -1, DescriptionColumn: -1, NegativeIsExpense: true, DateFormat: DateFormats[0]}
	header := rows[0]
	for i, h := range header {
		h = strings.TrimSpace(h)
		switch {
		case m.DateColumn < 0 && reDate.MatchString(h):
			m.DateColumn = i
		case m.DescriptionColumn < 0 && reDesc.MatchString(h):
			m.DescriptionColumn = i
		case m.DebitColumn == nil && reDebit.MatchString(h):
			m.DebitColumn = intPtr(i)
		case m.CreditColumn == nil && reCredit.MatchString(h):
			m.CreditColumn = intPtr(i)
		case m.AmountColumn == nil && reAmount.MatchString(h):
			m.AmountColumn = intPtr(i)
		}
	}
	m.HasHeader = m.DateColumn >= 0 || m.DescriptionColumn >= 0
	if m.DebitColumn != nil && m.CreditColumn != nil {
		m.AmountColumn = nil
	}
	m.DateColumn, m.DescriptionColumn = max(m.DateColumn, 0), max(m.DescriptionColumn, min(1, len(header)-1))
	// Pick the first date format that parses the first data row.
	if len(rows) > 1 || !m.HasHeader {
		sample := rows[min(1, len(rows)-1)]
		if m.DateColumn < len(sample) {
			for _, f := range DateFormats {
				if _, err := time.Parse(f, strings.TrimSpace(sample[m.DateColumn])); err == nil {
					m.DateFormat = f
					break
				}
			}
		}
	}
	p.Suggested = m
	return p, nil
}

// ImportCSV parses every row with the mapping. With DryRun it only reports what would happen.
func (s *Service) ImportCSV(ctx context.Context, userID uuid.UUID, in ImportRequest) (*ImportResult, error) {
	rows, _, err := readCSV(in.CSV)
	if err != nil {
		return nil, err
	}
	m := in.Mapping
	if errs := validateMapping(m, len(rows[0])); len(errs) > 0 {
		return nil, errs
	}
	if err := s.ensureDefaults(ctx, userID); err != nil {
		return nil, err
	}
	_, currency := s.profile(ctx, userID)
	exp, ok := minorExponent[currency]
	if !ok {
		exp = 2
	}
	learned, fallback, err := s.categoryHints(ctx, userID)
	if err != nil {
		return nil, err
	}

	res := &ImportResult{Errors: []RowError{}, Sample: []ParsedRow{}}
	var parsed []ParsedRow
	var hashes []string
	seen := map[string]int{} // identical rows within the file are numbered, not merged
	start := 0
	if m.HasHeader {
		start = 1
	}
	for i := start; i < len(rows); i++ {
		line := i + 1
		row, rowErr := parseRow(rows[i], m, exp)
		if rowErr != "" {
			res.Errors = append(res.Errors, RowError{Line: line, Message: rowErr})
			continue
		}
		row.Line = line
		key := strings.Join([]string{row.OccurredOn, row.Kind, fmt.Sprint(row.AmountMinor), strings.ToLower(row.Description)}, "|")
		seen[key]++
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", userID, key, seen[key])))
		hashes = append(hashes, hex.EncodeToString(sum[:]))
		if c, ok := learned[strings.ToLower(row.Description)]; ok && c.kind == row.Kind {
			row.CategoryID = &c.id
		} else if id, ok := fallback[row.Kind]; ok {
			row.CategoryID = &id
		}
		parsed = append(parsed, row)
	}

	// Which fingerprints are already in the database?
	existing := map[string]bool{}
	if len(hashes) > 0 {
		var found []string
		if err := s.db.WithContext(ctx).Model(&Transaction{}).Where("user_id = ? AND import_hash IN ?", userID, hashes).
			Pluck("import_hash", &found).Error; err != nil {
			return nil, err
		}
		for _, h := range found {
			existing[h] = true
		}
	}
	for i := range parsed {
		if existing[hashes[i]] {
			parsed[i].Duplicate = true
			res.Duplicates++
		} else {
			res.Valid++
		}
		if len(res.Sample) < 20 {
			res.Sample = append(res.Sample, parsed[i])
		}
	}
	if in.DryRun || res.Valid == 0 {
		return res, nil
	}

	filename := strings.TrimSpace(in.Filename)
	if filename == "" {
		filename = "import.csv"
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		batch := &ImportBatch{UserID: userID, Filename: filename, RowsSkipped: res.Duplicates + len(res.Errors)}
		if err := tx.Create(batch).Error; err != nil {
			return err
		}
		inserted := 0
		for i, p := range parsed {
			if p.Duplicate {
				continue
			}
			date, _ := fields.ParseDate(p.OccurredOn)
			hash := hashes[i]
			t := map[string]any{
				"user_id": userID, "kind": p.Kind, "amount_minor": p.AmountMinor, "occurred_on": date,
				"category_id": p.CategoryID, "description": p.Description, "tags": fields.Tags{"imported"},
				"import_id": batch.ID, "import_hash": hash,
			}
			r := tx.Table("transactions").Clauses(clause.OnConflict{DoNothing: true}).Create(t)
			if r.Error != nil {
				return r.Error
			}
			inserted += int(r.RowsAffected)
		}
		batch.RowsImported = inserted
		res.Batch = batch
		return tx.Model(batch).Update("rows_imported", inserted).Error
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func validateMapping(m Mapping, columns int) fields.ValidationError {
	errs := fields.ValidationError{}
	col := func(name string, v int) {
		if v < 0 || v >= columns {
			errs[name] = fmt.Sprintf("must be a column from 0 to %d", columns-1)
		}
	}
	col("mapping.date_column", m.DateColumn)
	col("mapping.description_column", m.DescriptionColumn)
	switch {
	case m.AmountColumn != nil:
		col("mapping.amount_column", *m.AmountColumn)
	case m.DebitColumn != nil && m.CreditColumn != nil:
		col("mapping.debit_column", *m.DebitColumn)
		col("mapping.credit_column", *m.CreditColumn)
	default:
		errs["mapping.amount_column"] = "set amount_column, or both debit_column and credit_column"
	}
	known := false
	for _, f := range DateFormats {
		known = known || f == m.DateFormat
	}
	if !known {
		errs["mapping.date_format"] = "is not a supported date format"
	}
	return errs
}

func parseRow(rec []string, m Mapping, exp int) (ParsedRow, string) {
	get := func(i int) string {
		if i < 0 || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	var row ParsedRow
	d, err := time.Parse(m.DateFormat, get(m.DateColumn))
	if err != nil {
		return row, fmt.Sprintf("date %q doesn't match the format", get(m.DateColumn))
	}
	row.OccurredOn = d.Format(time.DateOnly)
	row.Description = strings.Join(strings.Fields(get(m.DescriptionColumn)), " ")
	if row.Description == "" {
		return row, "description is empty"
	}
	if utf8.RuneCountInString(row.Description) > 200 {
		row.Description = string([]rune(row.Description)[:200])
	}

	if m.AmountColumn != nil {
		v, err := parseAmount(get(*m.AmountColumn), exp)
		if err != nil {
			return row, err.Error()
		}
		negative := v < 0
		row.AmountMinor = abs(v)
		row.Kind = KindIncome
		if negative == m.NegativeIsExpense {
			row.Kind = KindExpense
		}
	} else {
		debit, errD := parseAmount(get(*m.DebitColumn), exp)
		credit, errC := parseAmount(get(*m.CreditColumn), exp)
		switch {
		case errD == nil && debit != 0:
			row.Kind, row.AmountMinor = KindExpense, abs(debit)
		case errC == nil && credit != 0:
			row.Kind, row.AmountMinor = KindIncome, abs(credit)
		default:
			return row, "no debit or credit amount"
		}
	}
	if row.AmountMinor == 0 {
		return row, "amount is zero"
	}
	if row.AmountMinor > maxAmountMinor {
		return row, "amount is too large"
	}
	return row, ""
}

var (
	reAmountJunk     = regexp.MustCompile(`[^\d.\-+()]`)
	reCurrencyPrefix = regexp.MustCompile(`(?i)^\s*(rs\.?|inr|usd|eur|gbp|₹|\$|€|£)\s*`)
)

// parseAmount turns "₹1,234.50", "(99.00)", "-12", "1,234.50 Dr" into signed minor units without
// floating point. "Dr" (debit) makes the amount negative.
func parseAmount(s string, exp int) (int64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return 0, errors.New("amount is empty")
	}
	upper := strings.ToUpper(raw)
	negative := strings.HasSuffix(upper, "DR") || strings.HasPrefix(raw, "-") || (strings.HasPrefix(raw, "(") && strings.HasSuffix(raw, ")"))
	clean := strings.Trim(reAmountJunk.ReplaceAllString(reCurrencyPrefix.ReplaceAllString(raw, ""), ""), "()+-")
	if clean == "" || strings.Count(clean, ".") > 1 {
		return 0, fmt.Errorf("amount %q is not a number", raw)
	}
	whole, frac, _ := strings.Cut(clean, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > exp {
		frac = frac[:exp] // truncate beyond the currency's precision
	}
	frac += strings.Repeat("0", exp-len(frac))
	var v int64
	for _, ch := range whole + frac {
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("amount %q is not a number", raw)
		}
		if v > (1<<62)/10 {
			return 0, errors.New("amount is too large")
		}
		v = v*10 + int64(ch-'0')
	}
	if negative {
		v = -v
	}
	return v, nil
}

type categoryHint struct {
	id   uuid.UUID
	kind string
}

// categoryHints learns description -> category from the user's history, plus "Other" fallbacks.
func (s *Service) categoryHints(ctx context.Context, userID uuid.UUID) (map[string]categoryHint, map[string]uuid.UUID, error) {
	var rows []struct {
		Description string
		CategoryID  uuid.UUID
		Kind        string
	}
	err := s.db.WithContext(ctx).Raw(`
		SELECT DISTINCT ON (lower(description)) lower(description) AS description, category_id, kind
		FROM transactions WHERE user_id = ? AND category_id IS NOT NULL
		ORDER BY lower(description), occurred_on DESC, created_at DESC`, userID).Scan(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	learned := make(map[string]categoryHint, len(rows))
	for _, r := range rows {
		learned[r.Description] = categoryHint{id: r.CategoryID, kind: r.Kind}
	}
	var others []Category
	if err := s.db.WithContext(ctx).Where("user_id = ? AND name IN ?", userID, []string{"Other", "Other income"}).Find(&others).Error; err != nil {
		return nil, nil, err
	}
	fallback := map[string]uuid.UUID{}
	for _, c := range others {
		fallback[c.Kind] = c.ID
	}
	return learned, fallback, nil
}

func (s *Service) ImportBatches(ctx context.Context, userID uuid.UUID) ([]ImportBatch, error) {
	var out []ImportBatch
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Limit(50).Find(&out).Error
	if out == nil {
		out = []ImportBatch{}
	}
	return out, err
}

// UndoImport deletes a batch and every transaction it created.
func (s *Service) UndoImport(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&ImportBatch{}))
}

func intPtr(i int) *int { return &i }

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
