package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func categoryID(t *testing.T, api *testAPI, kind, name string) string {
	t.Helper()
	for _, c := range api.do("GET", "/api/v1/finance/categories", nil).body["data"].([]any) {
		cat := c.(map[string]any)
		if cat["kind"] == kind && cat["name"] == name {
			return cat["id"].(string)
		}
	}
	t.Fatalf("category %s/%s not found", kind, name)
	return ""
}

func TestFinanceTransactionsAndSummary(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("money@example.com")

	// Defaults appear on first use; currency is in the profile.
	cats := api.do("GET", "/api/v1/finance/categories", nil).body["data"].([]any)
	if len(cats) != 17 {
		t.Fatalf("default categories = %d", len(cats))
	}
	if r := api.do("PATCH", "/api/v1/users/me", map[string]any{"currency": "usd"}); r.status != 422 {
		t.Errorf("lowercase currency accepted: %d", r.status)
	}
	food := categoryID(t, api, "expense", "Food & dining")
	rent := categoryID(t, api, "expense", "Rent & housing")
	salary := categoryID(t, api, "income", "Salary")

	month := time.Now().UTC().Format("2006-01")
	day := func(d int) string { return month + "-" + []string{"01", "02", "03", "04", "05"}[d-1] }
	for _, tx := range []map[string]any{
		{"kind": "income", "amount_minor": 10_000_000, "category_id": salary, "description": "December salary", "occurred_on": day(1)},
		{"kind": "expense", "amount_minor": 2_500_000, "category_id": rent, "description": "Rent", "occurred_on": day(1)},
		{"kind": "expense", "amount_minor": 45_050, "category_id": food, "description": "Swiggy", "occurred_on": day(2), "tags": []string{"#Takeout"}},
		{"kind": "expense", "amount_minor": 30_000, "category_id": food, "description": "Swiggy", "occurred_on": day(3)},
		{"kind": "expense", "amount_minor": 12_000, "description": "Parking", "occurred_on": day(3)},
	} {
		if r := api.do("POST", "/api/v1/finance/transactions", tx); r.status != http.StatusCreated {
			t.Fatalf("create %v: %d %v", tx["description"], r.status, r.body)
		}
	}

	// Validation: wrong-kind category, zero amount, missing description.
	for _, bad := range []map[string]any{
		{"kind": "expense", "amount_minor": 100, "category_id": salary, "description": "x"},
		{"kind": "expense", "amount_minor": 0, "description": "x"},
		{"kind": "income", "amount_minor": 100, "description": ""},
		{"kind": "gift", "amount_minor": 100, "description": "x"},
	} {
		if r := api.do("POST", "/api/v1/finance/transactions", bad); r.status != 422 {
			t.Errorf("invalid transaction %v accepted: %d", bad, r.status)
		}
	}

	r := api.do("GET", "/api/v1/finance/transactions?kind=expense&q=swig", nil)
	if n := r.body["meta"].(map[string]any)["total_count"]; n != float64(2) {
		t.Errorf("search swig = %v", n)
	}
	if list := api.do("GET", "/api/v1/finance/transactions?tag=takeout", nil).body["data"].([]any); len(list) != 1 {
		t.Errorf("tag filter: %d", len(list))
	}

	s := api.do("GET", "/api/v1/finance/summary?month="+month, nil).data()
	if s["currency"] != "INR" || s["income_minor"] != float64(10_000_000) || s["expense_minor"] != float64(2_587_050) || s["net_minor"] != float64(7_412_950) {
		t.Fatalf("summary totals: %v", s)
	}
	byCat := s["expense_by_category"].([]any)
	if first := byCat[0].(map[string]any); first["name"] != "Rent & housing" || len(byCat) != 3 {
		t.Errorf("by category: %v", byCat)
	}
	if last := byCat[2].(map[string]any); last["name"] != "Uncategorised" {
		t.Errorf("uncategorised bucket: %v", byCat)
	}
	if top := s["top_payees"].([]any)[1].(map[string]any); top["name"] != "Swiggy" || top["total_minor"] != float64(75_050) {
		t.Errorf("top payees: %v", s["top_payees"])
	}
	if months := s["last_12_months"].([]any); len(months) != 12 || months[11].(map[string]any)["month"] != month {
		t.Errorf("last 12 months: %v", months)
	}
	if len(s["daily_expenses"].([]any)) < 28 {
		t.Errorf("daily series should cover the month")
	}

	// Deleting a category keeps its transactions (uncategorised).
	api.do("DELETE", "/api/v1/finance/categories/"+food, nil)
	if list := api.do("GET", "/api/v1/finance/transactions?q=swiggy", nil).body["data"].([]any); len(list) != 2 || list[0].(map[string]any)["category_id"] != nil {
		t.Errorf("transactions after category delete: %v", list)
	}

	// Isolation.
	other := api.as()
	other.register("broke@example.com")
	if list := other.do("GET", "/api/v1/finance/transactions", nil).body["data"].([]any); len(list) != 0 {
		t.Errorf("other user sees transactions")
	}
	if r := other.do("POST", "/api/v1/finance/transactions", map[string]any{"kind": "income", "amount_minor": 1, "description": "x", "category_id": salary}); r.status != 422 {
		t.Errorf("other user used someone else's category: %d", r.status)
	}
}

func TestBudgetsAlertsAndSavings(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("budget@example.com")
	food := categoryID(t, api, "expense", "Food & dining")
	today := time.Now().UTC().Format(time.DateOnly)

	if r := api.do("PUT", "/api/v1/finance/budgets", map[string]any{"category_id": food, "amount_minor": 100_000}); r.status != 200 {
		t.Fatalf("set budget: %d %v", r.status, r.body)
	}
	if r := api.do("PUT", "/api/v1/finance/budgets", map[string]any{"category_id": categoryID(t, api, "income", "Salary"), "amount_minor": 1}); r.status != 422 {
		t.Errorf("budget on income category accepted: %d", r.status)
	}
	// Setting again replaces rather than duplicates.
	api.do("PUT", "/api/v1/finance/budgets", map[string]any{"category_id": food, "amount_minor": 100_000})
	api.do("PUT", "/api/v1/finance/budgets", map[string]any{"amount_minor": 1_000_000}) // overall

	spend := func(amount int) {
		api.do("POST", "/api/v1/finance/transactions", map[string]any{"kind": "expense", "amount_minor": amount, "category_id": food, "description": "Food", "occurred_on": today})
	}
	spend(50_000)
	if titles := api.notificationTitles(); len(titles) != 0 {
		t.Errorf("alert at 50%%: %v", titles)
	}
	spend(35_000) // 85%
	spend(1_000)  // still 86%: no second 80% alert
	spend(20_000) // 106%
	titles := strings.Join(api.notificationTitles(), " | ")
	if strings.Count(titles, "Food & dining budget") != 2 || !strings.Contains(titles, "exceeded") || !strings.Contains(titles, "at 85%") {
		t.Errorf("budget alerts: %s", titles)
	}

	budgets := api.do("GET", "/api/v1/finance/budgets", nil).body["data"].([]any)
	if len(budgets) != 2 {
		t.Fatalf("budgets: %v", budgets)
	}
	overall := budgets[0].(map[string]any)
	if overall["category_id"] != nil || overall["spent_minor"] != float64(106_000) {
		t.Errorf("overall budget: %v", overall)
	}

	// Savings goals.
	r := api.do("POST", "/api/v1/finance/savings-goals", map[string]any{"name": "Emergency fund", "target_minor": 30_000_000, "target_date": "2027-06-30"})
	if r.status != http.StatusCreated {
		t.Fatalf("savings goal: %d %v", r.status, r.body)
	}
	id := r.data()["id"].(string)
	g := api.do("POST", "/api/v1/finance/savings-goals/"+id+"/contribute", map[string]any{"amount_minor": 30_000_000}).data()
	if g["saved_minor"] != float64(30_000_000) || g["achieved_at"] == nil {
		t.Errorf("reaching the target marks it achieved: %v", g)
	}
	g = api.do("POST", "/api/v1/finance/savings-goals/"+id+"/contribute", map[string]any{"amount_minor": -50_000_000}).data()
	if g["saved_minor"] != float64(0) || g["achieved_at"] != nil {
		t.Errorf("withdrawal floors at 0 and clears achieved: %v", g)
	}
}
