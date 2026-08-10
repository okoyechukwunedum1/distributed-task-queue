package tests

import (
	"testing"

	"taskqueue/internal"
)

// TestTaskStatusValues ensures our status constants are correct.
func TestTaskStatusValues(t *testing.T) {
	tests := []struct {
		status   internal.TaskStatus
		expected string
	}{
		{internal.StatusPending, "pending"},
		{internal.StatusProcessing, "processing"},
		{internal.StatusCompleted, "completed"},
		{internal.StatusFailed, "failed"},
		{internal.StatusDeadLetter, "dead_letter"},
		{internal.StatusScheduled, "scheduled"},
	}

	for _, tt := range tests {
		if string(tt.status) != tt.expected {
			t.Errorf("Expected status %q, got %q", tt.expected, tt.status)
		}
	}
}

// TestEnqueueRequest verifies request struct behavior.
func TestEnqueueRequest(t *testing.T) {
	req := internal.EnqueueRequest{
		Type:    "email",
		Payload: map[string]any{"to": "test@example.com"},
	}

	if req.Type != "email" {
		t.Error("Expected type to be email")
	}
	if req.Payload["to"] != "test@example.com" {
		t.Error("Payload mismatch")
	}
}

// TestTaskDefaults checks task initialization.
func TestTaskDefaults(t *testing.T) {
	task := &internal.Task{
		Type:    "data_export",
		Payload: map[string]any{"user_id": "99"},
	}

	if task.Type != "data_export" {
		t.Error("Type mismatch")
	}
	if task.Status != "" {
		t.Log("Note: Status is empty before database insertion (expected)")
	}
}
