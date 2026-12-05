package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

// searchAs runs GET /transactions/search as token and returns the results.
func searchAs(t *testing.T, h http.Handler, token, query string) []searchResultResponse {
	t.Helper()
	rec := doToken(t, h, http.MethodGet, "/transactions/search?q="+url.QueryEscape(query), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("search %q: status %d, body %s", query, rec.Code, rec.Body)
	}
	var out []searchResultResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Bob moves money from his personal ledger into the household. Searching for
// the household's name finds the leg in his personal ledger; Alice, a member,
// cannot find Bob's personal ledger by its name (rules X17, X23).
func TestSearchFindsTransfersByTheOtherLedger(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	_, aliceToken := register(t, h, "alice")
	bob := decodeMe(t, doToken(t, h, http.MethodGet, "/me", bobToken, nil).Body.Bytes())
	personalID := *bob.PersonalLedgerID

	rec := doToken(t, h, http.MethodPost, "/households", bobToken, map[string]any{"name": "Flat"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create household: status %d, body %s", rec.Code, rec.Body)
	}
	householdID := decodeID(t, rec.Body.Bytes())
	householdLedger := decodeField(t, rec.Body.Bytes(), "ledger_id")
	rec = doToken(t, h, http.MethodPost, "/households/"+householdID+"/members", bobToken, map[string]any{"username": "alice"})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("add alice: status %d, body %s", rec.Code, rec.Body)
	}
	rec = doToken(t, h, http.MethodPost, "/transfers", bobToken, map[string]any{
		"from_ledger_id": personalID, "to_ledger_id": householdLedger,
		"amount_cents": 30000, "booked_on": "2026-11-19",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("transfer: status %d, body %s", rec.Code, rec.Body)
	}

	got := searchAs(t, h, bobToken, "flat")
	if len(got) != 1 || got[0].LedgerID != personalID || got[0].LedgerName != "Personal" ||
		got[0].Type != "transfer_out" || got[0].Counterpart == nil || got[0].Counterpart.Name != "Flat" {
		t.Errorf("bob searching flat = %+v, want the outgoing leg in Personal", got)
	}
	if got := searchAs(t, h, aliceToken, "personal"); len(got) != 0 {
		t.Errorf("alice searching personal = %+v, want nothing", got)
	}
	// 300 € is an amount: Alice finds the leg in the household, with its rights.
	got = searchAs(t, h, aliceToken, "300")
	if len(got) != 1 || got[0].LedgerName != "Flat" || got[0].CanDelete {
		t.Errorf("alice searching 300 = %+v, want the incoming leg in Flat, not deletable", got)
	}
}

func TestSearchValidatesTheQuery(t *testing.T) {
	h := newTestHandler(t)
	tests := []struct {
		path string
		want int
	}{
		{"/transactions/search", http.StatusBadRequest},
		{"/transactions/search?q=a", http.StatusBadRequest},
		{"/transactions/search?q=ab&limit=0", http.StatusBadRequest},
		{"/transactions/search?q=5", http.StatusOK},
	}
	for _, tt := range tests {
		if rec := do(t, h, http.MethodGet, tt.path, "u1", nil); rec.Code != tt.want {
			t.Errorf("%s: status %d, want %d", tt.path, rec.Code, tt.want)
		}
	}
	if rec := do(t, h, http.MethodGet, "/transactions/search?q=ab", "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without login: status %d, want 401", rec.Code)
	}
}
