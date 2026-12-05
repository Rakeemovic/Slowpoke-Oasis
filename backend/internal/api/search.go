package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/ledger"
)

// searchResultResponse is a transaction found by a search: the fields of the
// normal list plus the name of its ledger, because results mix ledgers.
type searchResultResponse struct {
	listedTransactionResponse
	LedgerName string `json:"ledger_name"`
}

// GET /transactions/search?q=&limit=&offset=
// Searches the bookings of every ledger the user may access (rule X23).
func (s *Server) searchTransactions(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, offset, err := parsePaging(q)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	results, err := s.store.SearchTransactions(r.Context(), ledger.SearchFilter{
		UserID: userID,
		Query:  q.Get("q"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		fail(w, err)
		return
	}

	plain := make([]ledger.Transaction, 0, len(results))
	for _, res := range results {
		plain = append(plain, res.Transaction)
	}
	listed, err := s.listedResponses(r.Context(), userID, plain)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]searchResultResponse, 0, len(results))
	for i, res := range results {
		out = append(out, searchResultResponse{listedTransactionResponse: listed[i], LedgerName: res.LedgerName})
	}
	writeJSON(w, http.StatusOK, out)
}
