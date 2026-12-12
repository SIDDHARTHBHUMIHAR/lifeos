package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"github.com/siddharth/lifeos/backend/internal/modules/finance"
)

func TestSubscriptions(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("subs@example.com")
	ctx := context.Background()
	svc := finance.NewService(api.db, api.notifications)
	today := time.Now().UTC()
	subsCat := categoryID(t, api, "expense", "Subscriptions")

	r := api.do("POST", "/api/v1/finance/subscriptions", map[string]any{
		"name": "Netflix", "amount_minor": 64_900, "cycle": "monthly", "started_on": today.AddDate(0, -3, 0).Format(time.DateOnly),
		"category_id": subsCat, "remind_days_before": 3, "url": "https://netflix.com",
	})
	if r.status != http.StatusCreated {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	netflix := r.data()
	// A past start date isn't back-filled: the next charge is today or later.
	if netflix["next_renewal"].(string) < today.Format(time.DateOnly) {
		t.Errorf("next_renewal in the past: %v", netflix["next_renewal"])
	}
	api.do("POST", "/api/v1/finance/subscriptions", map[string]any{"name": "Domain", "amount_minor": 120_000, "cycle": "yearly"})
	paused := api.do("POST", "/api/v1/finance/subscriptions", map[string]any{"name": "Gym", "amount_minor": 200_000, "cycle": "monthly", "status": "paused"}).data()

	list := api.do("GET", "/api/v1/finance/subscriptions", nil).data()
	if list["monthly_total_minor"] != float64(64_900+10_000) || list["yearly_total_minor"] != float64((64_900+10_000)*12) {
		t.Errorf("totals (paused excluded): %v", list)
	}

	for _, bad := range []map[string]any{
		{"name": "x", "amount_minor": 100, "cycle": "daily"},
		{"name": "x", "amount_minor": 0},
		{"name": "x", "amount_minor": 100, "url": "javascript:alert(1)"},
		{"name": "x", "amount_minor": 100, "category_id": categoryID(t, api, "income", "Salary")},
	} {
		if r := api.do("POST", "/api/v1/finance/subscriptions", bad); r.status != 422 {
			t.Errorf("invalid subscription %v accepted: %d", bad, r.status)
		}
	}

	// Simulate three missed renewals (billing #1, #2 and today's #3), then run the job twice.
	id := netflix["id"].(string)
	api.db.Exec("UPDATE subscriptions SET next_renewal = started_on + interval '1 month' WHERE id = ?", id)
	api.db.Exec("UPDATE subscriptions SET next_renewal = current_date - 1 WHERE id = ?", paused["id"])
	for i := 0; i < 2; i++ {
		if err := svc.HandleRenewals(ctx, asynq.NewTask(finance.TypeRenewals, nil)); err != nil {
			t.Fatal(err)
		}
	}
	txs := api.do("GET", "/api/v1/finance/transactions?q=Netflix", nil).body["data"].([]any)
	if len(txs) != 3 {
		t.Fatalf("logged payments = %d, want 3 (catch-up, no duplicates): %v", len(txs), txs)
	}
	first := txs[0].(map[string]any)
	if first["subscription_id"] != id || first["category_id"] != subsCat || first["tags"].([]any)[0] != "subscription" {
		t.Errorf("logged payment: %v", first)
	}
	if gym := api.do("GET", "/api/v1/finance/transactions?q=Gym", nil).body["data"].([]any); len(gym) != 0 {
		t.Errorf("paused subscription was charged")
	}
	next := api.do("GET", "/api/v1/finance/subscriptions", nil).data()["subscriptions"].([]any)
	for _, s := range next {
		sub := s.(map[string]any)
		if sub["id"] == id && sub["next_renewal"].(string) <= today.Format(time.DateOnly) {
			t.Errorf("next_renewal not advanced past today: %v", sub["next_renewal"])
		}
	}

	// Renewal reminder: renewing in 2 days with a 3-day reminder.
	api.db.Exec("UPDATE subscriptions SET next_renewal = current_date + 2 WHERE id = ?", id)
	_ = svc.HandleRenewals(ctx, asynq.NewTask(finance.TypeRenewals, nil))
	_ = svc.HandleRenewals(ctx, asynq.NewTask(finance.TypeRenewals, nil))
	titles := strings.Join(api.notificationTitles(), " | ")
	if strings.Count(titles, "Netflix renews in 2 days") != 1 {
		t.Errorf("renewal reminder: %s", titles)
	}

	// Resuming a paused plan reschedules instead of back-charging.
	r = api.do("PATCH", "/api/v1/finance/subscriptions/"+paused["id"].(string), map[string]any{"status": "active"})
	if r.data()["next_renewal"].(string) < today.Format(time.DateOnly) {
		t.Errorf("resumed plan should renew today or later: %v", r.data())
	}

	other := api.as()
	other.register("subs-thief@example.com")
	if r := other.do("DELETE", "/api/v1/finance/subscriptions/"+id, nil); r.status != http.StatusNotFound {
		t.Errorf("other user deleted a subscription: %d", r.status)
	}
}
