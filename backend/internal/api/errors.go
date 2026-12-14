package api

import (
	"errors"
	"log"
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/auth"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/ledger"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/shopping"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/tasks"
)

// errRegistrationClosed answers a registration on a server that takes no new
// accounts.
var errRegistrationClosed = errors.New("registration is closed on this server")

// statusByError lists the errors a client may see, grouped by the HTTP status
// they map to. The text of these errors is sent to the client, so only errors
// that are safe to show belong here. Everything else answers 500.
var statusByError = []struct {
	status int
	errs   []error
}{
	// The request itself is wrong.
	{http.StatusBadRequest, []error{
		ledger.ErrLedgerRequired,
		ledger.ErrInvalidType,
		ledger.ErrAmountNotPositive,
		ledger.ErrInvalidDate,
		ledger.ErrInvalidBalance,
		ledger.ErrCategoryRequired,
		ledger.ErrCategoryForbidden,
		ledger.ErrCounterpartRequired,
		ledger.ErrCounterpartForbidden,
		ledger.ErrSamePot,
		ledger.ErrNoteTooLong,
		ledger.ErrInvalidName,
		ledger.ErrInvalidPayday,
		ledger.ErrInvalidTarget,
		ledger.ErrTargetDateNeedsTarget,
		ledger.ErrInvalidRate,
		ledger.ErrInvalidMultiplier,
		ledger.ErrRateWithTargetDate,
		ledger.ErrInvalidAmount,
		ledger.ErrCategoryKindMismatch,
		ledger.ErrInvalidMonth,
		ledger.ErrInvalidPeriod,
		ledger.ErrSameLedger,
		ledger.ErrSpontaneousExpense,
		ledger.ErrInvalidPurpose,
		ledger.ErrInvalidMoveTarget,
		ledger.ErrPurposeNeedsExpense,
		ledger.ErrInvalidPlanScope,
		ledger.ErrMonthlyPotNeedsMonth,
		ledger.ErrBudgetOnlyMainPot,
		ledger.ErrInvalidInterval,
		ledger.ErrInvalidDueDay,
		ledger.ErrInvalidMonthRange,
		ledger.ErrRecurringNeedsExpense,
		ledger.ErrRecurringAmount,
		ledger.ErrRecurringLinkRequired,
		ledger.ErrNotAnOccurrence,
		ledger.ErrInvalidCategoryScope,
		ledger.ErrSearchTooShort,
		ledger.ErrSearchTooLong,
		ledger.ErrReservePotFixed,
		ledger.ErrPotIsReserve,
		ledger.ErrTopUpNeedsReserve,
		auth.ErrInvalidUsername,
		auth.ErrInvalidPassword,
		auth.ErrInvalidWeekday,
		tasks.ErrInvalidTitle,
		tasks.ErrNoteTooLong,
		tasks.ErrInvalidPoints,
		tasks.ErrInvalidDueDate,
		tasks.ErrInvalidStatus,
		tasks.ErrDayOutOfRange,
		tasks.ErrInvalidName,
		tasks.ErrInvalidAttribute,
		tasks.ErrInvalidToday,
		tasks.ErrHouseholdCategory,
		shopping.ErrInvalidListName,
		shopping.ErrInvalidDefault,
		shopping.ErrInvalidItemText,
		shopping.ErrInvalidQuantityNote,
		shopping.ErrInvalidAisle,
		shopping.ErrInvalidItemState,
		shopping.ErrNoTripLists,
		shopping.ErrInvalidArticleName,
		shopping.ErrInvalidDimension,
		shopping.ErrInvalidPieceGrams,
		shopping.ErrInvalidProductName,
		shopping.ErrInvalidPackageAmount,
		shopping.ErrInvalidPrice,
		shopping.ErrInvalidShop,
		shopping.ErrInvalidCategory,
		shopping.ErrNotFreeText,
		shopping.ErrNotArticleItem,
		shopping.ErrInvalidArticle,
		shopping.ErrInvalidProduct,
		shopping.ErrInvalidAmount,
		shopping.ErrInvalidPackages,
		shopping.ErrSameScope,
		shopping.ErrInvalidUnit,
		shopping.ErrNoPieceGrams,
		shopping.ErrInvalidShopName,
		shopping.ErrInvalidRecipeName,
		shopping.ErrInvalidServings,
		shopping.ErrInvalidRecipeNote,
		shopping.ErrInvalidStep,
		shopping.ErrTooManyIngredients,
		shopping.ErrTooManySteps,
		shopping.ErrDuplicateIngredient,
		shopping.ErrOnlyRestore,
		shopping.ErrNotInCheckout,
		shopping.ErrInvalidPaid,
		shopping.ErrItemNeedsPrice,
		shopping.ErrItemNeedsCategory,
		shopping.ErrInvalidReceiptMode,
		shopping.ErrInvalidReceipt,
		shopping.ErrInvalidTotal,
		shopping.ErrCheckoutTooLarge,
		shopping.ErrLedgerDifferences,
		shopping.ErrDifferenceTarget,
		shopping.ErrInvalidHouseholdPayment,
		shopping.ErrPriceNotOneProduct,
		shopping.ErrInvalidPantryState,
		shopping.ErrCatalogOnlyText,
		tasks.ErrInvalidSubtaskPoints,
		tasks.ErrInvalidStep,
		tasks.ErrInvalidSubtaskOrder,
		tasks.ErrInvalidWeekdays,
		tasks.ErrInvalidPath,
		rewards.ErrInvalidRewardName,
		rewards.ErrInvalidCourse,
		rewards.ErrInvalidPrice,
	}},
	{http.StatusUnauthorized, []error{
		auth.ErrInvalidCredentials,
		auth.ErrInvalidRecovery,
		auth.ErrUnauthenticated,
	}},
	// The user is known but may not do this.
	{http.StatusForbidden, []error{
		errRegistrationClosed,
		ledger.ErrNotAllowed,
		ledger.ErrNotOwner,
		shopping.ErrNotCreator,
		tasks.ErrNotQuestCreator,
		tasks.ErrNotQuestOwner,
		tasks.ErrNotQuestHolder,
		tasks.ErrOwnQuest,
		tasks.ErrNoConfirmRight,
		auth.ErrWrongPassword,
		ErrCSRFHeaderMissing,
	}},
	{http.StatusNotFound, []error{
		shopping.ErrListNotFound,
		shopping.ErrItemNotFound,
		shopping.ErrTripNotFound,
		shopping.ErrArticleNotFound,
		shopping.ErrProductNotFound,
		shopping.ErrShopNotFound,
		shopping.ErrPantryItemNotFound,
		shopping.ErrRecipeNotFound,
		ledger.ErrLedgerNotFound,
		ledger.ErrTransactionNotFound,
		ledger.ErrPotNotFound,
		ledger.ErrPotLineNotFound,
		ledger.ErrCategoryNotFound,
		ledger.ErrRecurringNotFound,
		ledger.ErrOccurrenceNotSkipped,
		ledger.ErrMemberNotFound,
		ledger.ErrNotMember,
		auth.ErrUserNotFound,
		tasks.ErrTaskNotFound,
		tasks.ErrCategoryNotFound,
		tasks.ErrSubtaskNotFound,
		tasks.ErrRoutineNotFound,
		tasks.ErrAssigneeNotFound,
		tasks.ErrMemberNotFound,
		rewards.ErrRewardNotFound,
		rewards.ErrRedemptionNotFound,
	}},
	// The request is valid but does not fit the current state of the data.
	{http.StatusConflict, []error{
		ledger.ErrLinkedTransaction,
		ledger.ErrCorrectionTransaction,
		ledger.ErrNotAnAccount,
		ledger.ErrPotArchived,
		ledger.ErrDefaultPotProtected,
		ledger.ErrGoalRateNotAllowed,
		ledger.ErrSeparateNotAllowed,
		ledger.ErrRoundUpNotAllowed,
		ledger.ErrRoundUpTransaction,
		ledger.ErrAlreadyMember,
		ledger.ErrNameTaken,
		ledger.ErrCategoryLimit,
		ledger.ErrCategoryArchived,
		ledger.ErrFallbackProtected,
		ledger.ErrFallbackNameTaken,
		ledger.ErrCategoryPlannedElsewhere,
		ledger.ErrRecurringArchived,
		ledger.ErrOccurrenceBooked,
		ledger.ErrOccurrenceSkipped,
		ledger.ErrReserveShort,
		ledger.ErrReserveInUse,
		ledger.ErrReviewNotDue,
		auth.ErrUsernameTaken,
		tasks.ErrAlreadyDone,
		tasks.ErrNotDone,
		tasks.ErrCategoryArchived,
		tasks.ErrCategoryLimit,
		tasks.ErrCategoryNameUsed,
		tasks.ErrTodayFull,
		tasks.ErrRoutineLimit,
		tasks.ErrRoutineOccurrence,
		tasks.ErrCarryOverChanged,
		tasks.ErrNotCarriedOver,
		tasks.ErrNoWeeklyRest,
		tasks.ErrSubtaskSizeNotWarden,
		tasks.ErrNoFirstStep,
		tasks.ErrHouseholdQuest,
		tasks.ErrQuestTaken,
		tasks.ErrQuestReported,
		tasks.ErrNotReported,
		tasks.ErrQuestConfirmed,
		tasks.ErrSubtaskLimit,
		tasks.ErrTaskIsDone,
		tasks.ErrSubtaskAlreadyDone,
		tasks.ErrSubtaskNotDone,
		rewards.ErrRewardLimit,
		rewards.ErrNotEnoughCoins,
		rewards.ErrUndoTooLate,
		shopping.ErrListNameUsed,
		shopping.ErrListLimit,
		shopping.ErrDefaultMustStayActive,
		shopping.ErrItemLimit,
		shopping.ErrListArchived,
		shopping.ErrItemInOtherCart,
		shopping.ErrNotShoppingList,
		shopping.ErrTripOpen,
		shopping.ErrArticleLimit,
		shopping.ErrProductLimit,
		shopping.ErrDimensionInUse,
		shopping.ErrArticleArchived,
		shopping.ErrProductArchived,
		shopping.ErrShopArchived,
		shopping.ErrCategoryArchived,
		shopping.ErrShopNameUsed,
		shopping.ErrShopLimit,
		shopping.ErrRecipeArchived,
		shopping.ErrRecipeLimit,
		shopping.ErrCartEmpty,
		shopping.ErrNoPersonalLedger,
	}},
	// The request is well-formed, but its numbers do not work out.
	{http.StatusUnprocessableEntity, []error{
		shopping.ErrBookingNotPositive,
	}},
	{http.StatusTooManyRequests, []error{
		auth.ErrTooManyAttempts,
	}},
}

// fail writes the response for an error from the ledger or auth package.
func fail(w http.ResponseWriter, err error) {
	for _, group := range statusByError {
		for _, known := range group.errs {
			if errors.Is(err, known) {
				// The known error's own text, without details added by wrapping.
				writeError(w, group.status, known.Error())
				return
			}
		}
	}
	if store.IsConstraintViolation(err) {
		// Database rules such as foreign keys and CHECK constraints.
		writeError(w, http.StatusUnprocessableEntity, "the request violates a data rule")
		return
	}
	log.Printf("internal error: %v", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}
