package httpapi

import (
	"net/http"
	"testing"
)

// An HDFC-style statement: separate withdrawal/deposit columns, dd/mm/yy dates, quoted commas.
const hdfcCSV = "\ufeffDate,Narration,Chq./Ref.No.,Value Dt,Withdrawal Amt.,Deposit Amt.,Closing Balance\n" +
	"01/12/26,SALARY ACME CORP,REF1,01/12/26,,\"95,000.00\",\"1,20,000.00\"\n" +
	"02/12/26,UPI-SWIGGY,REF2,02/12/26,450.50,,\"1,19,549.50\"\n" +
	"02/12/26,UPI-SWIGGY,REF3,02/12/26,450.50,,\"1,19,099.00\"\n" +
	"03/12/26,UPI-UBER,REF4,03/12/26,212.00,,\"1,18,887.00\"\n" +
	"bad-date,BROKEN ROW,REF5,,10.00,,\n"

func TestCSVImport(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("importer@example.com")

	// Teach a category: a past Uber ride is in Transport.
	transport := categoryID(t, api, "expense", "Transport")
	api.do("POST", "/api/v1/finance/transactions", map[string]any{"kind": "expense", "amount_minor": 100, "category_id": transport, "description": "UPI-UBER", "occurred_on": "2026-11-01"})

	p := api.do("POST", "/api/v1/finance/import/preview", map[string]any{"csv": hdfcCSV}).data()
	m := p["suggested_mapping"].(map[string]any)
	if p["delimiter"] != "," || m["date_column"] != float64(0) || m["description_column"] != float64(1) ||
		m["debit_column"] != float64(4) || m["credit_column"] != float64(5) || m["amount_column"] != nil ||
		m["date_format"] != "02/01/06" || m["has_header"] != true {
		t.Fatalf("suggested mapping: %v", m)
	}

	req := map[string]any{"filename": "hdfc-dec.csv", "csv": hdfcCSV, "mapping": m, "dry_run": true}
	dry := api.do("POST", "/api/v1/finance/import", req).data()
	if dry["valid"] != float64(4) || len(dry["errors"].([]any)) != 1 || dry["batch"] != nil {
		t.Fatalf("dry run: %v", dry)
	}
	sample := dry["sample"].([]any)
	if s0 := sample[0].(map[string]any); s0["kind"] != "income" || s0["amount_minor"] != float64(9_500_000) || s0["occurred_on"] != "2026-12-01" {
		t.Errorf("salary row: %v", s0)
	}
	if uber := sample[3].(map[string]any); uber["category_id"] != transport {
		t.Errorf("learned category not applied: %v", uber)
	}
	if n := api.do("GET", "/api/v1/finance/transactions", nil).body["meta"].(map[string]any)["total_count"]; n != float64(1) {
		t.Errorf("dry run wrote transactions: %v", n)
	}

	req["dry_run"] = false
	r := api.do("POST", "/api/v1/finance/import", req)
	if r.status != http.StatusCreated {
		t.Fatalf("import: %d %v", r.status, r.body)
	}
	batch := r.data()["batch"].(map[string]any)
	if batch["rows_imported"] != float64(4) || batch["rows_skipped"] != float64(1) {
		t.Errorf("batch: %v", batch)
	}
	// Both identical Swiggy orders count.
	if swiggy := api.do("GET", "/api/v1/finance/transactions?q=swiggy", nil).body["data"].([]any); len(swiggy) != 2 {
		t.Errorf("identical same-day rows: %d, want 2", len(swiggy))
	}

	// Importing the same file again adds nothing.
	again := api.do("POST", "/api/v1/finance/import", req)
	if again.data()["valid"] != float64(0) || again.data()["duplicates"] != float64(4) || again.data()["batch"] != nil {
		t.Errorf("re-import: %v", again.data())
	}

	// Signed single-column CSV with semicolons, ISO dates.
	signed := "date;description;amount\n2026-12-05;Coffee;-180\n2026-12-06;Refund;250.75\n"
	r = api.do("POST", "/api/v1/finance/import", map[string]any{"csv": signed, "dry_run": true, "mapping": map[string]any{
		"date_column": 0, "description_column": 1, "amount_column": 2, "date_format": "2006-01-02", "negative_is_expense": true, "has_header": true}})
	s := r.data()["sample"].([]any)
	if len(s) != 2 || s[0].(map[string]any)["kind"] != "expense" || s[1].(map[string]any)["kind"] != "income" || s[1].(map[string]any)["amount_minor"] != float64(25075) {
		t.Errorf("signed import: %v", r.body)
	}

	// Bad mappings and files are rejected.
	for _, bad := range []map[string]any{
		{"csv": signed, "mapping": map[string]any{"date_column": 9, "description_column": 1, "amount_column": 2, "date_format": "2006-01-02"}},
		{"csv": signed, "mapping": map[string]any{"date_column": 0, "description_column": 1, "date_format": "2006-01-02"}},
		{"csv": signed, "mapping": map[string]any{"date_column": 0, "description_column": 1, "amount_column": 2, "date_format": "yyyy"}},
		{"csv": "", "mapping": map[string]any{}},
	} {
		if r := api.do("POST", "/api/v1/finance/import", bad); r.status != 422 {
			t.Errorf("bad import accepted: %d %v", r.status, r.body)
		}
	}

	// Undo removes exactly the imported transactions.
	imports := api.do("GET", "/api/v1/finance/imports", nil).body["data"].([]any)
	if len(imports) != 1 {
		t.Fatalf("imports: %v", imports)
	}
	if r := api.do("DELETE", "/api/v1/finance/imports/"+imports[0].(map[string]any)["id"].(string), nil); r.status != http.StatusNoContent {
		t.Fatalf("undo: %d", r.status)
	}
	if n := api.do("GET", "/api/v1/finance/transactions", nil).body["meta"].(map[string]any)["total_count"]; n != float64(1) {
		t.Errorf("after undo: %v transactions, want the 1 manual one", n)
	}
}
