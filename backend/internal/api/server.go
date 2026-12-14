// Package api exposes the ledger functions over HTTP as JSON.
//
// Requests that act on a user's data carry a bearer token obtained from /auth/login.
package api

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/auth"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/ledger"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/shopping"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/tasks"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// Server holds the dependencies of the HTTP handlers.
type Server struct {
	store    *ledger.Store
	tasks    *tasks.Store
	rewards  *rewards.Store
	shopping *shopping.Store
	accounts *auth.Service
	now      func() time.Time
	// insecureCookies drops the Secure flag from the session cookie. The zero
	// value keeps it, so a server is safe unless told otherwise.
	insecureCookies bool
	// registrationClosed refuses new accounts. The zero value leaves
	// registration open.
	registrationClosed bool
	// clientIPHeader names the header a reverse proxy puts the client
	// address in. Empty: the address of the connection counts.
	clientIPHeader string
}

// NewServer returns a Server that uses the given stores.
func NewServer(store *ledger.Store, tasks *tasks.Store, rewards *rewards.Store, shopping *shopping.Store, accounts *auth.Service) *Server {
	return &Server{store: store, tasks: tasks, rewards: rewards, shopping: shopping, accounts: accounts, now: time.Now}
}

// AllowInsecureCookies sends the session cookie without the Secure flag, so
// browsers also keep it over plain HTTP. Only meant for a home network
// without HTTPS: anyone on the network can then read the cookie.
func (s *Server) AllowInsecureCookies() {
	s.insecureCookies = true
}

// CloseRegistration refuses new accounts, for a server on the internet whose
// users all have one. Everything else keeps working.
func (s *Server) CloseRegistration() {
	s.registrationClosed = true
}

// TrustClientIPHeader takes the client address for the rate limits from the
// named header, set by a reverse proxy. The server must then only be
// reachable through that proxy, or clients could send any address.
func (s *Server) TrustClientIPHeader(name string) {
	s.clientIPHeader = name
}

// Routes returns the HTTP handler with all endpoints registered.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// Accounts and logins
	mux.HandleFunc("POST /auth/register", s.register)
	mux.HandleFunc("POST /auth/login", s.login)
	mux.HandleFunc("POST /auth/logout", s.logout)
	mux.HandleFunc("POST /auth/recover", s.recoverAccount)
	mux.HandleFunc("PUT /auth/password", s.changePassword)
	mux.HandleFunc("DELETE /auth/account", s.deleteAccount)
	mux.HandleFunc("GET /me", s.me)
	mux.HandleFunc("PUT /me/review-weekday", s.setReviewWeekday)

	// Personal tasks and the Today view (rules Q1-Q15).
	mux.HandleFunc("GET /me/tasks", s.listTasks)
	mux.HandleFunc("POST /me/tasks", s.createTask)
	mux.HandleFunc("GET /me/tasks/deleted", s.listDeletedTasks)
	mux.HandleFunc("GET /me/tasks/{task}", s.getTask)
	mux.HandleFunc("PATCH /me/tasks/{task}", s.updateTask)
	mux.HandleFunc("DELETE /me/tasks/{task}", s.deleteTask)
	mux.HandleFunc("POST /me/tasks/{task}/complete", s.completeTask)
	mux.HandleFunc("POST /me/tasks/{task}/reopen", s.reopenTask)
	mux.HandleFunc("POST /me/tasks/{task}/restore", s.restoreTask)
	mux.HandleFunc("GET /me/coins", s.getCoins)
	mux.HandleFunc("GET /me/rewards", s.listRewards)
	mux.HandleFunc("POST /me/rewards", s.createReward)
	mux.HandleFunc("PATCH /me/rewards/{reward}", s.updateReward)
	mux.HandleFunc("DELETE /me/rewards/{reward}", s.deleteReward)
	mux.HandleFunc("POST /me/rewards/{reward}/redeem", s.redeemReward)
	mux.HandleFunc("GET /me/redemptions", s.listRedemptions)
	mux.HandleFunc("DELETE /me/redemptions/{redemption}", s.undoRedemption)
	mux.HandleFunc("GET /me/tasks/{task}/subtasks", s.listSubtasks)
	mux.HandleFunc("POST /me/tasks/{task}/subtasks", s.createSubtask)
	mux.HandleFunc("PUT /me/tasks/{task}/subtasks/order", s.reorderSubtasks)
	mux.HandleFunc("PATCH /me/tasks/{task}/subtasks/{subtask}", s.updateSubtask)
	mux.HandleFunc("DELETE /me/tasks/{task}/subtasks/{subtask}", s.deleteSubtask)
	mux.HandleFunc("POST /me/tasks/{task}/subtasks/{subtask}/complete", s.completeSubtask)
	mux.HandleFunc("POST /me/tasks/{task}/subtasks/{subtask}/reopen", s.reopenSubtask)
	mux.HandleFunc("GET /me/today", s.todayView)
	mux.HandleFunc("GET /households/{household}/quests", s.listHouseholdQuests)
	mux.HandleFunc("POST /households/{household}/quests", s.createHouseholdQuest)
	mux.HandleFunc("GET /households/{household}/quests/{quest}", s.getHouseholdQuest)
	mux.HandleFunc("PATCH /households/{household}/quests/{quest}", s.updateHouseholdQuest)
	mux.HandleFunc("DELETE /households/{household}/quests/{quest}", s.deleteHouseholdQuest)
	mux.HandleFunc("POST /households/{household}/quests/{quest}/take", s.takeHouseholdQuest)
	mux.HandleFunc("PUT /households/{household}/quests/{quest}/assignee", s.assignHouseholdQuest)
	mux.HandleFunc("POST /households/{household}/quests/{quest}/give-back", s.giveBackHouseholdQuest)
	mux.HandleFunc("POST /households/{household}/quests/{quest}/confirm", s.confirmHouseholdQuest)
	mux.HandleFunc("PUT /households/{household}/members/{user}/confirm-right", s.setConfirmRight)
	mux.HandleFunc("POST /me/today/carry-over", s.answerCarryOver)
	mux.HandleFunc("PUT /me/today/{task}", s.putOnToday)
	mux.HandleFunc("DELETE /me/today/{task}", s.takeOffToday)
	mux.HandleFunc("PUT /me/rest-week", s.setRestWeek)
	mux.HandleFunc("GET /me/weekly-rest", s.getWeeklyRest)
	mux.HandleFunc("POST /me/weekly-rest", s.completeWeeklyRest)
	mux.HandleFunc("GET /me/routines", s.listRoutines)
	mux.HandleFunc("POST /me/routines", s.createRoutine)
	mux.HandleFunc("GET /me/routines/{routine}", s.getRoutine)
	mux.HandleFunc("PATCH /me/routines/{routine}", s.updateRoutine)
	mux.HandleFunc("GET /me/task-categories", s.listTaskCategories)
	mux.HandleFunc("POST /me/task-categories", s.createTaskCategory)
	mux.HandleFunc("PATCH /me/task-categories/{category}", s.updateTaskCategory)

	// Households
	mux.HandleFunc("POST /households", s.createHousehold)
	mux.HandleFunc("GET /households", s.listHouseholds)
	mux.HandleFunc("GET /households/{household}/members", s.listHouseholdMembers)
	mux.HandleFunc("POST /households/{household}/members", s.addHouseholdMember)
	mux.HandleFunc("DELETE /households/{household}/members/{user}", s.removeHouseholdMember)
	mux.HandleFunc("PUT /households/{household}/owner/{user}", s.transferHouseholdOwnership)

	// Shopping lists, their items and the catalog, personal or of a household (rules S, C).
	for _, prefix := range []string{"/me", "/households/{household}"} {
		mux.HandleFunc("GET "+prefix+"/shopping-lists", s.listShoppingLists)
		mux.HandleFunc("POST "+prefix+"/shopping-lists", s.createShoppingList)
		mux.HandleFunc("PATCH "+prefix+"/shopping-lists/{list}", s.updateShoppingList)
		mux.HandleFunc("GET "+prefix+"/shopping-lists/{list}/items", s.listShoppingItems)
		mux.HandleFunc("GET "+prefix+"/shopping-lists/{list}/estimate", s.shoppingEstimate)
		mux.HandleFunc("GET "+prefix+"/shopping-lists/{list}/recipe-suggestions", s.recipeSuggestions)
		mux.HandleFunc("POST "+prefix+"/shopping-lists/{list}/items", s.createShoppingItem)
		mux.HandleFunc("PATCH "+prefix+"/shopping-lists/{list}/items/{item}", s.updateShoppingItem)
		mux.HandleFunc("DELETE "+prefix+"/shopping-lists/{list}/items/{item}", s.deleteShoppingItem)
		mux.HandleFunc("POST "+prefix+"/shopping-lists/{list}/items/{item}/move", s.moveShoppingItem)
		mux.HandleFunc("POST "+prefix+"/shopping-lists/{list}/recipes", s.addRecipeToList)
		mux.HandleFunc("DELETE "+prefix+"/shopping-lists/{list}/recipes/{recipe}", s.removeRecipeFromList)
		mux.HandleFunc("GET "+prefix+"/articles", s.listArticles)
		mux.HandleFunc("POST "+prefix+"/articles", s.createArticle)
		mux.HandleFunc("PATCH "+prefix+"/articles/{article}", s.updateArticle)
		mux.HandleFunc("DELETE "+prefix+"/articles/{article}", s.removeArticle)
		mux.HandleFunc("POST "+prefix+"/articles/{article}/copy", s.copyArticle)
		mux.HandleFunc("POST "+prefix+"/articles/{article}/products", s.createProduct)
		mux.HandleFunc("PATCH "+prefix+"/articles/{article}/products/{product}", s.updateProduct)
		mux.HandleFunc("DELETE "+prefix+"/articles/{article}/products/{product}", s.removeProduct)
		mux.HandleFunc("GET "+prefix+"/articles/{article}/products/{product}/prices", s.listProductPrices)
		mux.HandleFunc("GET "+prefix+"/shops", s.listShops)
		mux.HandleFunc("POST "+prefix+"/shops", s.createShop)
		mux.HandleFunc("PATCH "+prefix+"/shops/{shop}", s.updateShop)
		mux.HandleFunc("DELETE "+prefix+"/shops/{shop}", s.removeShop)
		mux.HandleFunc("GET "+prefix+"/pantry", s.listPantry)
		mux.HandleFunc("PUT "+prefix+"/pantry/{article}", s.addToPantry)
		mux.HandleFunc("PATCH "+prefix+"/pantry/{article}", s.setPantryState)
		mux.HandleFunc("DELETE "+prefix+"/pantry/{article}", s.removeFromPantry)
		mux.HandleFunc("GET "+prefix+"/recipes", s.listRecipes)
		mux.HandleFunc("POST "+prefix+"/recipes", s.createRecipe)
		mux.HandleFunc("GET "+prefix+"/recipes/{recipe}", s.getRecipe)
		mux.HandleFunc("PATCH "+prefix+"/recipes/{recipe}", s.updateRecipe)
		mux.HandleFunc("DELETE "+prefix+"/recipes/{recipe}", s.deleteRecipe)
		mux.HandleFunc("POST "+prefix+"/recipes/{recipe}/copy", s.copyRecipe)
	}
	// Shopping trips (rules B1-B3).
	mux.HandleFunc("POST /me/shopping-trip", s.startShoppingTrip)
	mux.HandleFunc("GET /me/shopping-trip", s.getShoppingTrip)
	mux.HandleFunc("DELETE /me/shopping-trip", s.cancelShoppingTrip)
	mux.HandleFunc("GET /me/shopping-trip/cart", s.shoppingCart)
	mux.HandleFunc("POST /me/shopping-trip/preview", s.previewCheckout)
	mux.HandleFunc("POST /me/shopping-trip/finish", s.finishShoppingTrip)

	// Ledgers and categories
	mux.HandleFunc("POST /users/{user}/ledgers", s.createPersonalLedger)
	mux.HandleFunc("POST /ledgers/{ledger}/categories", s.createCategory)
	mux.HandleFunc("GET /ledgers/{ledger}/categories", s.listCategories)
	mux.HandleFunc("PATCH /ledgers/{ledger}/categories/{category}", s.updateCategory)
	mux.HandleFunc("DELETE /ledgers/{ledger}/categories/{category}", s.deleteCategory)

	// Pots and planned amounts
	mux.HandleFunc("POST /ledgers/{ledger}/pots", s.createPot)
	mux.HandleFunc("GET /ledgers/{ledger}/pots", s.listPots)
	mux.HandleFunc("PATCH /ledgers/{ledger}/pots/{pot}", s.updatePot)
	mux.HandleFunc("PUT /ledgers/{ledger}/pots/{pot}/lines/{category}", s.setPlannedAmount)
	mux.HandleFunc("DELETE /ledgers/{ledger}/pots/{pot}/lines/{category}", s.deletePlannedAmount)

	// Recurring payments and their occurrences.
	mux.HandleFunc("GET /ledgers/{ledger}/recurring-payments", s.listRecurringPayments)
	mux.HandleFunc("POST /ledgers/{ledger}/recurring-payments", s.createRecurringPayment)
	mux.HandleFunc("GET /ledgers/{ledger}/recurring-payments/due", s.listOpenOccurrences)
	mux.HandleFunc("GET /ledgers/{ledger}/recurring-payments/reserves", s.listReserveRates)
	mux.HandleFunc("PATCH /ledgers/{ledger}/recurring-payments/{payment}", s.updateRecurringPayment)
	mux.HandleFunc("PUT /ledgers/{ledger}/recurring-payments/{payment}/skips/{due_on}", s.skipOccurrence)
	mux.HandleFunc("DELETE /ledgers/{ledger}/recurring-payments/{payment}/skips/{due_on}", s.undoSkip)

	// Transactions
	mux.HandleFunc("POST /ledgers/{ledger}/transactions", s.createTransaction)
	mux.HandleFunc("GET /ledgers/{ledger}/transactions", s.listTransactions)
	mux.HandleFunc("GET /ledgers/{ledger}/transactions/{id}", s.getTransaction)
	mux.HandleFunc("PATCH /ledgers/{ledger}/transactions/{id}", s.updateTransaction)
	mux.HandleFunc("DELETE /ledgers/{ledger}/transactions/{id}", s.deleteTransaction)
	mux.HandleFunc("GET /ledgers/{ledger}/transactions/deleted", s.listDeletedTransactions)
	mux.HandleFunc("POST /ledgers/{ledger}/transactions/{id}/restore", s.restoreTransaction)
	mux.HandleFunc("POST /transfers", s.createLinkedTransfer)
	mux.HandleFunc("GET /transactions/search", s.searchTransactions)

	// Reports
	mux.HandleFunc("GET /ledgers/{ledger}/budget", s.budget)
	mux.HandleFunc("GET /ledgers/{ledger}/pots/{pot}/summary", s.potSummary)
	mux.HandleFunc("GET /ledgers/{ledger}/analytics", s.analytics)
	mux.HandleFunc("GET /ledgers/{ledger}/balance", s.ledgerBalance)
	mux.HandleFunc("GET /ledgers/{ledger}/safe-to-spend", s.safeToSpend)
	mux.HandleFunc("GET /ledgers/{ledger}/purpose-report", s.purposeReport)
	mux.HandleFunc("POST /ledgers/{ledger}/reconciliations", s.reconcile)
	mux.HandleFunc("GET /ledgers/{ledger}/weekly-review", s.weeklyReview)
	mux.HandleFunc("POST /ledgers/{ledger}/weekly-review", s.completeWeeklyReview)
	mux.HandleFunc("GET /ledgers/{ledger}/savings-goals", s.listSavingsGoals)

	return mux
}

// decodeJSON reads a JSON body with a size limit and rejects unknown fields.
// It writes 400 and returns false if the body is invalid.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

// writeJSON sends v as JSON. Every answer forbids caching: the data is
// private and changes with each booking, so a browser must never show a
// stored copy instead of asking again.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
