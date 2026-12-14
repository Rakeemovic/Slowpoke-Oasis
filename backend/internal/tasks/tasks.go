package tasks

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for tasks.
var (
	ErrTaskNotFound   = errors.New("task not found")
	ErrInvalidTitle   = errors.New("title must have between 1 and 200 characters")
	ErrNoteTooLong    = errors.New("note may have at most 2000 characters")
	ErrInvalidPoints  = errors.New("points must be 1, 2, 3, 5, 8 or 13 (XS to XXL), or 0 for no size")
	ErrInvalidDueDate = errors.New("due_on must be a date as YYYY-MM-DD")
	ErrAlreadyDone    = errors.New("this task is already done")
	ErrNotDone        = errors.New("this task is not done")
	ErrInvalidStep    = errors.New("first_step must have between 1 and 200 characters, or be empty to remove it")
	ErrNoFirstStep    = errors.New("this task has no first step to check off")
	ErrHouseholdQuest = errors.New("household quests are changed on the household board")
)

// maxNoteRunes limits a task's note (rule Q2).
const maxNoteRunes = 2000

// QuickPoints is the size XS. A task of this size is a quick quest that
// takes under two minutes (rule Q3).
const QuickPoints = 1

// validPoints reports whether points is a size from XS (1) to XXL (13), or 0
// for no size (rule Q3).
func validPoints(points int) bool {
	switch points {
	case 0, 1, 2, 3, 5, 8, 13:
		return true
	}
	return false
}

// Task is a stored personal task. Optional values are empty or 0 when not set.
type Task struct {
	ID         string
	Title      string
	Note       string
	Points     int
	CategoryID string
	DueOn      string
	IsCourage  bool
	// IsWarden marks a big task whose subtasks carry sizes (rule Q16).
	IsWarden bool
	// FirstStep is a step under two minutes that Today shows until
	// FirstStepDoneAt is set (rules Q21, Q22).
	FirstStep       string
	FirstStepDoneAt string
	// SubtaskCount and SubtasksDone count the task's subtasks (rule Q17).
	SubtaskCount int
	SubtasksDone int
	// NextSubtaskID and NextSubtaskTitle name the first open subtask in
	// order, which Today shows once the first step is done (rule Q22);
	// both are empty without one.
	NextSubtaskID    string
	NextSubtaskTitle string
	// FocusDate is the day the task is on Today (rule Q12), or empty.
	FocusDate string
	// RoutineID and RoutineOn name the routine and day of an occurrence
	// (rule Q24); both are empty for other tasks.
	RoutineID string
	RoutineOn string
	// HouseholdID is set for a household quest (rule H1); CreatedBy is its
	// creator, AssigneeID its holder (empty in the backlog) and ReportedAt
	// when the holder reported it done (rule H5).
	HouseholdID string
	CreatedBy   string
	AssigneeID  string
	ReportedAt  string
	// DoneAt is when the task was completed, empty while it is open.
	DoneAt    string
	CreatedAt string
	UpdatedAt string
}

// DeletedTask is a soft-deleted task that can still be restored (rule Q7).
type DeletedTask struct {
	Task
	DeletedAt string
}

// NewTask is the input for creating a task. Only UserID and Title are
// required, so a task can be captured quickly (rule Q2).
type NewTask struct {
	UserID string
	// HouseholdID makes the task a household quest created by UserID; it
	// has no category (rule H1).
	HouseholdID string
	Title       string
	Note        string
	Points      int
	CategoryID  string
	DueOn       string
	IsCourage   bool
	IsWarden    bool
}

// TaskPatch changes a task. Nil fields stay unchanged; an empty string or 0
// removes an optional value. Today is the app's current date; it is needed
// when Points change, because a task on Today that stops being a quick quest
// must fit into the limit of main quests (rule Q13).
type TaskPatch struct {
	Today      string
	Title      *string
	Note       *string
	Points     *int
	CategoryID *string
	DueOn      *string
	IsCourage  *bool
	IsWarden   *bool
	// FirstStep "" removes the first step; a different text resets its check
	// (rule Q21). FirstStepDone checks it off or clears the check (rule Q22).
	FirstStep     *string
	FirstStepDone *bool
}

// Status selects tasks in a list.
type Status string

const (
	StatusAll  Status = ""
	StatusOpen Status = "open"
	StatusDone Status = "done"
)

// ListFilter selects a user's tasks.
type ListFilter struct {
	// UserID lists the tasks the user holds (rule H3); HouseholdID, if set,
	// lists the household's quests instead.
	UserID      string
	HouseholdID string
	Status      Status
	// Limit and Offset page through the result. A limit of 0 returns everything.
	Limit  int
	Offset int
}

// ErrInvalidStatus is returned for an unknown Status.
var ErrInvalidStatus = errors.New("status must be open, done or empty")

// cleanTitle trims a title and checks its length (rule Q2).
func cleanTitle(title string) (string, error) {
	t := strings.TrimSpace(title)
	if l := utf8.RuneCountInString(t); l < 1 || l > 200 {
		return "", ErrInvalidTitle
	}
	return t, nil
}

// checkNote checks the length of a note (rule Q2).
func checkNote(note string) error {
	if utf8.RuneCountInString(note) > maxNoteRunes {
		return ErrNoteTooLong
	}
	return nil
}

// checkDueOn checks an optional due date (rule Q4).
func checkDueOn(dueOn string) error {
	if dueOn != "" && !store.ValidDate(dueOn) {
		return ErrInvalidDueDate
	}
	return nil
}

// nullIfZero maps 0 to SQL NULL, used for the optional size.
func nullIfZero(v int) any {
	if v == 0 {
		return nil
	}
	return v
}

// taskColumns lists the columns of a Task for queries on task t; scanTargets
// returns the matching targets.
const taskColumns = `t.id, t.title, COALESCE(t.note, ''), COALESCE(t.points, 0),
	COALESCE(t.category_id, ''), COALESCE(t.due_on, ''), t.is_courage, t.is_warden,
	COALESCE(t.first_step, ''), COALESCE(t.first_step_done_at, ''),
	(SELECT COUNT(*) FROM subtask s WHERE s.task_id = t.id),
	(SELECT COUNT(*) FROM subtask s WHERE s.task_id = t.id AND s.done_at IS NOT NULL),
	COALESCE((SELECT s.id FROM subtask s WHERE s.task_id = t.id AND s.done_at IS NULL ORDER BY s.position LIMIT 1), ''),
	COALESCE((SELECT s.title FROM subtask s WHERE s.task_id = t.id AND s.done_at IS NULL ORDER BY s.position LIMIT 1), ''),
	COALESCE(t.focus_date, ''), COALESCE(t.routine_id, ''), COALESCE(t.routine_on, ''),
	COALESCE(t.household_id, ''), t.user_id, COALESCE(t.assignee_id, ''), COALESCE(t.reported_at, ''),
	COALESCE(t.done_at, ''), t.created_at, t.updated_at`

func (t *Task) scanTargets() []any {
	return []any{&t.ID, &t.Title, &t.Note, &t.Points, &t.CategoryID, &t.DueOn,
		&t.IsCourage, &t.IsWarden, &t.FirstStep, &t.FirstStepDoneAt, &t.SubtaskCount, &t.SubtasksDone, &t.NextSubtaskID, &t.NextSubtaskTitle, &t.FocusDate, &t.RoutineID, &t.RoutineOn, &t.HouseholdID, &t.CreatedBy, &t.AssigneeID, &t.ReportedAt, &t.DoneAt, &t.CreatedAt, &t.UpdatedAt}
}

// CreateTask adds a task for a user and returns its ID. A chosen category
// must be the user's own and active (rule Q5).
func (s *Store) CreateTask(ctx context.Context, in NewTask, now time.Time) (string, error) {
	title, err := cleanTitle(in.Title)
	if err != nil {
		return "", err
	}
	if err := checkNote(in.Note); err != nil {
		return "", err
	}
	if !validPoints(in.Points) {
		return "", ErrInvalidPoints
	}
	if err := checkDueOn(in.DueOn); err != nil {
		return "", err
	}
	if in.CategoryID != "" && in.HouseholdID != "" {
		return "", ErrHouseholdCategory
	}
	if in.CategoryID != "" {
		if err := s.ensureCategory(ctx, s.db, in.UserID, in.CategoryID, true); err != nil {
			return "", err
		}
	}
	id, ts := store.NewID(), store.Timestamp(now)
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO task (id, user_id, household_id, title, note, points, category_id, due_on, is_courage, is_warden, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.UserID, store.NullIfEmpty(in.HouseholdID), title, store.NullIfEmpty(in.Note), nullIfZero(in.Points),
		store.NullIfEmpty(in.CategoryID), store.NullIfEmpty(in.DueOn), in.IsCourage, in.IsWarden, ts, ts)
	if err != nil {
		return "", err
	}
	return id, nil
}

// GetTask returns one of the user's tasks that is not deleted. Tasks of other
// users are not found, so their existence stays hidden (rule Q1).
func (s *Store) GetTask(ctx context.Context, userID, id string) (Task, error) {
	var t Task
	err := s.db.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM task t
		WHERE t.id = ? AND t.holder_id = ? AND t.deleted_at IS NULL`, id, userID,
	).Scan(t.scanTargets()...)
	return t, orNotFound(err, ErrTaskNotFound)
}

// ListTasks returns the user's tasks that are not deleted: open ones first,
// newest first, then done ones, most recently done first. Occurrences of
// routines are left out; Today lists them (rule Q26).
func (s *Store) ListTasks(ctx context.Context, f ListFilter) ([]Task, error) {
	query := `SELECT ` + taskColumns + ` FROM task t
		WHERE t.holder_id = ? AND t.deleted_at IS NULL AND t.routine_id IS NULL`
	args := []any{f.UserID}
	if f.HouseholdID != "" {
		query = `SELECT ` + taskColumns + ` FROM task t WHERE t.household_id = ? AND t.deleted_at IS NULL`
		args = []any{f.HouseholdID}
	}
	switch f.Status {
	case StatusAll:
	case StatusOpen:
		query += ` AND t.done_at IS NULL`
	case StatusDone:
		query += ` AND t.done_at IS NOT NULL`
	default:
		return nil, ErrInvalidStatus
	}
	query += ` ORDER BY t.done_at IS NOT NULL, t.done_at DESC, t.created_at DESC, t.id`
	pc, pargs := store.PageClause(f.Limit, f.Offset)
	rows, err := s.db.QueryContext(ctx, query+pc, append(args, pargs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Task
	for rows.Next() {
		var t Task
		if err := rows.Scan(t.scanTargets()...); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// UpdateTask changes a task of the user. A newly chosen category must be the
// user's own and active; keeping an archived one is fine (rule Q5).
func (s *Store) UpdateTask(ctx context.Context, userID, id string, p TaskPatch, now time.Time) error {
	sets, args, err := taskChanges(p)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		current, err := loadPersonal(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if p.Points != nil {
			if err := current.checkSizeChange(ctx, tx, userID, id, *p.Points, p.Today); err != nil {
				return err
			}
		}
		if p.CategoryID != nil && *p.CategoryID != "" && *p.CategoryID != current.categoryID {
			if err := s.ensureCategory(ctx, tx, userID, *p.CategoryID, true); err != nil {
				return err
			}
		}
		stepSets, stepArgs, err := current.firstStepChanges(p, store.Timestamp(now))
		if err != nil {
			return err
		}
		sets, args := append(sets, stepSets...), append(args, stepArgs...)
		if len(sets) == 0 {
			return nil
		}
		sets, args = append(sets, "updated_at = ?"), append(args, store.Timestamp(now))
		_, err = tx.ExecContext(ctx,
			`UPDATE task SET `+strings.Join(sets, ", ")+` WHERE id = ? AND holder_id = ?`,
			append(args, id, userID)...)
		return err
	})
}

// taskChanges checks the fields of a patch and turns them into SET clauses.
func taskChanges(p TaskPatch) ([]string, []any, error) {
	var sets []string
	var args []any
	set := func(clause string, value any) {
		sets, args = append(sets, clause), append(args, value)
	}
	if p.Title != nil {
		title, err := cleanTitle(*p.Title)
		if err != nil {
			return nil, nil, err
		}
		set("title = ?", title)
	}
	if p.Note != nil {
		if err := checkNote(*p.Note); err != nil {
			return nil, nil, err
		}
		set("note = ?", store.NullIfEmpty(*p.Note))
	}
	if p.Points != nil {
		if !validPoints(*p.Points) {
			return nil, nil, ErrInvalidPoints
		}
		set("points = ?", nullIfZero(*p.Points))
	}
	if p.CategoryID != nil {
		set("category_id = ?", store.NullIfEmpty(*p.CategoryID))
	}
	if p.DueOn != nil {
		if err := checkDueOn(*p.DueOn); err != nil {
			return nil, nil, err
		}
		set("due_on = ?", store.NullIfEmpty(*p.DueOn))
	}
	if p.IsCourage != nil {
		set("is_courage = ?", *p.IsCourage)
	}
	if p.IsWarden != nil {
		set("is_warden = ?", *p.IsWarden)
	}
	return sets, args, nil
}

// firstStepChanges turns the first-step fields of a patch into SET clauses.
// A different text is a new step and starts unchecked; clearing the text
// clears the check (rule Q21). Checking off needs a first step, the new one
// if the patch sets it (rule Q22); checking off a done step keeps its time.
func (st taskState) firstStepChanges(p TaskPatch, ts string) ([]string, []any, error) {
	var sets []string
	var args []any
	step, doneAt := st.firstStep, st.firstStepDoneAt
	if p.FirstStep != nil {
		next := strings.TrimSpace(*p.FirstStep)
		if utf8.RuneCountInString(next) > 200 {
			return nil, nil, ErrInvalidStep
		}
		if next != step {
			step, doneAt = next, ""
			sets, args = append(sets, "first_step = ?"), append(args, store.NullIfEmpty(step))
		}
	}
	if p.FirstStepDone != nil {
		switch {
		case *p.FirstStepDone && step == "":
			return nil, nil, ErrNoFirstStep
		case *p.FirstStepDone && doneAt == "":
			doneAt = ts
		case !*p.FirstStepDone:
			doneAt = ""
		}
	}
	if doneAt != st.firstStepDoneAt {
		sets, args = append(sets, "first_step_done_at = ?"), append(args, store.NullIfEmpty(doneAt))
	}
	return sets, args, nil
}

// Completion is what checking off a task did.
type Completion struct {
	rewards.Paid
	// AwaitingConfirmation is true when a household quest was reported done
	// and waits for another member to confirm it (rule H5).
	AwaitingConfirmation bool
}

// CompleteTask marks an open task of the user as done (rule Q6). A task on
// Today stays there, shown as done, and frees its place (rule Q13).
// It returns the coins the task paid now and a level they reached (rules
// G2, G4, G6). A household quest the user holds is reported done instead
// (rule H5).
func (s *Store) CompleteTask(ctx context.Context, userID, id string, now time.Time) (Completion, error) {
	var c Completion
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		current, err := loadState(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if current.household != "" {
			c, err = reportQuest(ctx, tx, userID, id, current, now)
			return err
		}
		c.Paid, err = payTask(ctx, tx, userID, id, current, now)
		return err
	})
	return c, err
}

// payTask marks an open personal task done and pays for it.
func payTask(ctx context.Context, tx *sql.Tx, userID, id string, current taskState, now time.Time) (rewards.Paid, error) {
	if current.done {
		return rewards.Paid{}, ErrAlreadyDone
	}
	if err := setTaskDone(ctx, tx, userID, id, current, true, "", store.Timestamp(now)); err != nil {
		return rewards.Paid{}, err
	}
	coins, err := rewardTaskDone(ctx, tx, userID, id, current, now)
	if err != nil {
		return rewards.Paid{}, err
	}
	bonus, err := rewardStreak(ctx, tx, userID, current.routineOn, now)
	if err != nil {
		return rewards.Paid{}, err
	}
	paid, err := rewards.Settle(ctx, tx, userID, coins+bonus)
	paid.StreakBonus = bonus
	return paid, err
}

// ReopenTask makes a done task of the user open again (rule Q6). today is the
// app's current date: a main quest on Today must fit into the limit again
// (rule Q13). For a household quest it withdraws the report (rule H5).
func (s *Store) ReopenTask(ctx context.Context, userID, id, today string, now time.Time) error {
	if !store.ValidDate(today) {
		return ErrInvalidToday
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		current, err := loadState(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if current.household != "" {
			return withdrawReport(ctx, tx, userID, id, today, current, now)
		}
		if !current.done {
			return ErrNotDone
		}
		return setTaskDone(ctx, tx, userID, id, current, false, today, store.Timestamp(now))
	})
}

// setTaskDone stores the new state of a task whose current state is known to
// differ. Reopening a main quest on Today needs room there (rule Q13).
func setTaskDone(ctx context.Context, tx *sql.Tx, userID, id string, current taskState, done bool, today, ts string) error {
	if !done && current.focusDate == today && current.points != QuickPoints {
		if err := checkTodayRoom(ctx, tx, userID, id, today); err != nil {
			return err
		}
	}
	var doneAt any
	if done {
		doneAt = ts
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE task SET done_at = ?, updated_at = ? WHERE id = ? AND holder_id = ?`, doneAt, ts, id, userID)
	return err
}

// DeleteTask soft-deletes a task of the user (rule Q7): it is hidden and can
// be restored until the cleanup job removes it after 30 days. It also leaves
// Today, so restoring it never breaks the limit of main quests (rule Q12).
func (s *Store) DeleteTask(ctx context.Context, userID, id string, now time.Time) error {
	ts := store.Timestamp(now)
	res, err := s.db.ExecContext(ctx,
		`UPDATE task SET deleted_at = ?, focus_date = NULL, updated_at = ?
		 WHERE id = ? AND user_id = ? AND household_id IS NULL AND deleted_at IS NULL`,
		ts, ts, id, userID)
	if err != nil {
		return err
	}
	return requireAffected(res, ErrTaskNotFound)
}

// ListDeletedTasks returns the user's soft-deleted tasks that can still be
// restored, most recently deleted first.
func (s *Store) ListDeletedTasks(ctx context.Context, userID string, now time.Time, limit, offset int) ([]DeletedTask, error) {
	pc, pargs := store.PageClause(limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT `+taskColumns+`, t.deleted_at FROM task t
		WHERE t.user_id = ? AND t.household_id IS NULL AND t.deleted_at IS NOT NULL AND t.deleted_at >= ?
		ORDER BY t.deleted_at DESC, t.id`+pc,
		append([]any{userID, store.RetentionCutoff(now)}, pargs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DeletedTask
	for rows.Next() {
		var d DeletedTask
		if err := rows.Scan(append(d.scanTargets(), &d.DeletedAt)...); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RestoreTask brings back a soft-deleted task of the user within the
// retention period (rule Q7). Its category stays, even if archived meanwhile.
func (s *Store) RestoreTask(ctx context.Context, userID, id string, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE task SET deleted_at = NULL, updated_at = ?
		WHERE id = ? AND user_id = ? AND household_id IS NULL AND deleted_at IS NOT NULL AND deleted_at >= ?`,
		store.Timestamp(now), id, userID, store.RetentionCutoff(now))
	if err != nil {
		return err
	}
	return requireAffected(res, ErrTaskNotFound)
}

// PurgeDeletedTasks permanently removes tasks that were soft-deleted more
// than 30 days before now (rule Q7). It returns how many were removed.
func (s *Store) PurgeDeletedTasks(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM task WHERE deleted_at IS NOT NULL AND deleted_at < ?`, store.RetentionCutoff(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
