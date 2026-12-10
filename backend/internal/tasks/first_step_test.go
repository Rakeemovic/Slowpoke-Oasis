package tasks

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestFirstStep(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	task := create(t, s, NewTask{UserID: "u1", Title: "Tax return"}, now)
	patch := func(p TaskPatch) error {
		p.Today = today
		return s.UpdateTask(ctx, "u1", task, p, now)
	}
	state := func() (string, bool) {
		t.Helper()
		got, err := s.GetTask(ctx, "u1", task)
		if err != nil {
			t.Fatal(err)
		}
		return got.FirstStep, got.FirstStepDoneAt != ""
	}
	str := func(v string) *string { return &v }
	yes, no := true, false

	// Q22: nothing to check off without a first step.
	if err := patch(TaskPatch{FirstStepDone: &yes}); !errors.Is(err, ErrNoFirstStep) {
		t.Errorf("check off without step: err = %v, want ErrNoFirstStep", err)
	}
	if err := patch(TaskPatch{FirstStep: str(strings.Repeat("x", 201))}); !errors.Is(err, ErrInvalidStep) {
		t.Errorf("201 characters: err = %v, want ErrInvalidStep", err)
	}

	if err := patch(TaskPatch{FirstStep: str("  Open the folder ")}); err != nil {
		t.Fatal(err)
	}
	if step, done := state(); step != "Open the folder" || done {
		t.Errorf("step = %q, done %v; want trimmed and open", step, done)
	}
	if err := patch(TaskPatch{FirstStepDone: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, done := state(); !done {
		t.Error("first step not checked off")
	}
	// The same text keeps the check, another text is a new step (Q21).
	if err := patch(TaskPatch{FirstStep: str("Open the folder")}); err != nil {
		t.Fatal(err)
	}
	if _, done := state(); !done {
		t.Error("same text cleared the check")
	}
	if err := patch(TaskPatch{FirstStep: str("Find the letter")}); err != nil {
		t.Fatal(err)
	}
	if step, done := state(); step != "Find the letter" || done {
		t.Errorf("step = %q, done %v; want the new step unchecked", step, done)
	}
	// A new step can be set and checked off at once, and unchecked again.
	if err := patch(TaskPatch{FirstStep: str("Get a pen"), FirstStepDone: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, done := state(); !done {
		t.Error("new step set and checked off at once is not done")
	}
	if err := patch(TaskPatch{FirstStepDone: &no}); err != nil {
		t.Fatal(err)
	}
	if _, done := state(); done {
		t.Error("check not cleared")
	}
	// Clearing the text clears the check too.
	if err := patch(TaskPatch{FirstStepDone: &yes}); err != nil {
		t.Fatal(err)
	}
	if err := patch(TaskPatch{FirstStep: str(" ")}); err != nil {
		t.Fatal(err)
	}
	if step, done := state(); step != "" || done {
		t.Errorf("after clearing: step = %q, done %v; want none", step, done)
	}
}
