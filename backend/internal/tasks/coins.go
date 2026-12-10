package tasks

import (
	"context"
	"database/sql"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
)

// coinsFor is what a size pays: its points, and 1 without a size (rule G2).
func coinsFor(points int) int {
	if points == 0 {
		return 1
	}
	return points
}

// rewardTaskDone credits what a task pays when it is done, once (rules G2,
// G4): a normal task its size; a warden the bonus, but only when all its
// subtasks are done. A warden without subtasks pays nothing.
func rewardTaskDone(ctx context.Context, tx *sql.Tx, userID, taskID string, st taskState, now time.Time) (int, error) {
	if !st.warden {
		return rewards.CreditOnce(ctx, tx, rewards.Credit{
			UserID: userID, Amount: coinsFor(st.points), Reason: rewards.ReasonTask, TaskID: taskID,
		}, now)
	}
	var total, open int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE done_at IS NULL) FROM subtask WHERE task_id = ?`, taskID,
	).Scan(&total, &open); err != nil {
		return 0, err
	}
	if total == 0 || open > 0 {
		return 0, nil
	}
	return rewards.CreditOnce(ctx, tx, rewards.Credit{
		UserID: userID, Amount: rewards.WardenBonus, Reason: rewards.ReasonWardenBonus, TaskID: taskID,
	}, now)
}

// rewardSubtaskDone credits a warden's subtask its size, once (rules G2,
// G4). Subtasks of a normal task pay nothing.
func rewardSubtaskDone(ctx context.Context, tx *sql.Tx, userID, taskID, id string, st taskState, now time.Time) (int, error) {
	if !st.warden {
		return 0, nil
	}
	var points int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(points, 0) FROM subtask WHERE id = ?`, id).Scan(&points); err != nil {
		return 0, err
	}
	return rewards.CreditOnce(ctx, tx, rewards.Credit{
		UserID: userID, Amount: coinsFor(points), Reason: rewards.ReasonSubtask, TaskID: taskID, SubtaskID: id,
	}, now)
}
