package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAssignmentIdentity(t *testing.T) {
	source := Source{Type: SourceMoodle, ExternalID: "42"}
	first, err := NewAssignment("go-basics", "Лабораторная № 1", source)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewAssignment("databases", first.Title, source)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || second.ID == "" || first.ID == second.ID {
		t.Fatalf("expected distinct course-scoped IDs, got %q and %q", first.ID, second.ID)
	}

	due := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	first.DueAt = &due
	updated, err := NewAssignment(first.CourseID, "Лабораторная № 1. Файлы", source)
	if err != nil {
		t.Fatal(err)
	}
	rescheduled := due.AddDate(0, 0, 7)
	updated.DueAt = &rescheduled
	if updated.ID != first.ID {
		t.Fatalf("renamed and rescheduled assignment got ID %q, want %q", updated.ID, first.ID)
	}
}

func TestManualAssignmentIDSurvivesJSONRoundTrip(t *testing.T) {
	assignment, err := NewAssignment("go-basics", "Лабораторная № 1", Source{Type: SourceManual})
	if err != nil {
		t.Fatal(err)
	}
	id := assignment.ID
	assignment.Title = "Лабораторная № 1. Файлы"
	due := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	assignment.DueAt = &due
	encoded, err := json.Marshal(assignment)
	if err != nil {
		t.Fatal(err)
	}
	var restored Assignment
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if id == "" || restored.ID != id || restored.Source.ExternalID != "" {
		t.Fatalf("expected manual ID %q without an external ID, got %+v", id, restored)
	}
}

func TestAssignmentAbsentDatesInJSON(t *testing.T) {
	for _, test := range []struct {
		name string
		data string
	}{
		{name: "omitted", data: `{}`},
		{name: "null", data: `{"due_at":null,"target_at":null}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var assignment Assignment
			if err := json.Unmarshal([]byte(test.data), &assignment); err != nil {
				t.Fatal(err)
			}
			if assignment.DueAt != nil || assignment.TargetAt != nil {
				t.Fatalf("expected absent dates, got due=%v and target=%v", assignment.DueAt, assignment.TargetAt)
			}
			encoded, err := json.Marshal(assignment)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"due_at", "target_at"} {
				if value, present := fields[key]; present && string(value) != "null" {
					t.Errorf("expected %s to be omitted or null, got %s", key, value)
				}
			}
		})
	}
}

func TestAssignmentTargetDoesNotChangeOfficialDueDate(t *testing.T) {
	due := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	source := Source{Type: SourceMoodle, ExternalID: "calendar-15"}
	initialTarget := due.AddDate(0, 0, -2)
	newTarget := due.AddDate(0, 0, 2)
	assignment := Assignment{DueAt: &due, DueSource: &source, TargetAt: &initialTarget}
	originalDue, originalSource := *assignment.DueAt, *assignment.DueSource
	assignment.TargetAt = &newTarget
	if assignment.DueAt == nil || !assignment.DueAt.Equal(originalDue) ||
		assignment.DueSource == nil || *assignment.DueSource != originalSource {
		t.Fatalf("official deadline changed to %v from %+v", assignment.DueAt, assignment.DueSource)
	}
}

func TestAssignmentStatusTransitions(t *testing.T) {
	assignment, err := NewAssignment("go-basics", "Лабораторная № 1", Source{Type: SourceManual})
	if err != nil {
		t.Fatal(err)
	}
	if err := assignment.TransitionTo(StatusSubmitted); err == nil || assignment.Status != StatusTodo {
		t.Fatalf("todo → submitted must fail and keep todo, got %q and %v", assignment.Status, err)
	}
	for _, next := range []AssignmentStatus{StatusInProgress, StatusReady, StatusInProgress, StatusReady, StatusSubmitted} {
		if err := assignment.TransitionTo(next); err != nil || assignment.Status != next {
			t.Fatalf("expected transition to %q, got %q and %v", next, assignment.Status, err)
		}
	}
}

func TestAssignmentOverdueUsesOfficialDeadline(t *testing.T) {
	due := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	target := due.AddDate(0, 0, 2)
	assignment := Assignment{DueAt: &due, TargetAt: &target, Status: StatusInProgress}
	afterDue := due.Add(time.Hour)
	if assignment.IsOverdue(due) || !assignment.IsOverdue(afterDue) || assignment.Status != StatusInProgress {
		t.Fatal("assignment should become overdue after the official deadline and stay in progress")
	}
	assignment.Status = StatusSubmitted
	if assignment.IsOverdue(afterDue) {
		t.Fatal("submitted assignment should not be overdue")
	}
	assignment.Status = StatusInProgress
	assignment.DueAt = nil
	if assignment.IsOverdue(due.AddDate(0, 0, 3)) {
		t.Fatal("personal target alone should not make the assignment overdue")
	}
}
