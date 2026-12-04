package main

import (
	"crypto/rand"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type SourceType string

const (
	SourceManual SourceType = "manual"
	SourceMoodle SourceType = "moodle"
)

type Source struct {
	Type       SourceType `json:"type"`
	ExternalID string     `json:"external_id,omitempty"`
}

type Requirement struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type AssignmentStatus string

const (
	StatusTodo       AssignmentStatus = "todo"
	StatusInProgress AssignmentStatus = "in_progress"
	StatusReady      AssignmentStatus = "ready"
	StatusSubmitted  AssignmentStatus = "submitted"
)

type Assignment struct {
	ID           string           `json:"id"`
	CourseID     string           `json:"course_id"`
	Title        string           `json:"title"`
	Requirements []Requirement    `json:"requirements"`
	SourceURL    string           `json:"source_url,omitempty"`
	Source       Source           `json:"source"`
	DueAt        *time.Time       `json:"due_at,omitempty"`
	DueSource    *Source          `json:"due_source,omitempty"`
	TargetAt     *time.Time       `json:"target_at,omitempty"`
	Status       AssignmentStatus `json:"status"`
}

// NewAssignment assigns the ID once. Save it with the assignment for later edits.
func NewAssignment(courseID, title string, source Source) (Assignment, error) {
	if strings.TrimSpace(courseID) == "" {
		return Assignment{}, fmt.Errorf("course ID is required")
	}
	if source.Type != SourceManual && source.Type != SourceMoodle {
		return Assignment{}, fmt.Errorf("unknown assignment source %q", source.Type)
	}
	recordKind, recordID := "external", source.ExternalID
	if recordID == "" {
		recordKind, recordID = "local", rand.Text()
	}
	id := fmt.Sprintf("%s/%s/%s/%s", url.PathEscape(courseID), source.Type, recordKind, url.PathEscape(recordID))
	return Assignment{ID: id, CourseID: courseID, Title: title, Source: source, Status: StatusTodo}, nil
}

func (a *Assignment) TransitionTo(next AssignmentStatus) error {
	var allowed bool
	switch a.Status {
	case StatusTodo:
		allowed = next == StatusInProgress
	case StatusInProgress:
		allowed = next == StatusReady
	case StatusReady:
		allowed = next == StatusSubmitted || next == StatusInProgress
	}
	if !allowed {
		return fmt.Errorf("invalid assignment status transition from %q to %q", a.Status, next)
	}
	a.Status = next
	return nil
}

func (a Assignment) IsOverdue(now time.Time) bool {
	return a.DueAt != nil && a.Status != StatusSubmitted && now.After(*a.DueAt)
}
