package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	WorkflowRunning   = "running"
	WorkflowCompleted = "completed"
	WorkflowFailed    = "failed"
)

// StepFunc runs one workflow step from the persisted JSON input and returns
// the next JSON state. Steps may be retried, so they should be idempotent.
type StepFunc func(ctx context.Context, input json.RawMessage) (json.RawMessage, error)

// WorkflowStep is one named stage of a sequential workflow.
type WorkflowStep struct {
	Name string
	Run  StepFunc
}

// Workflow is a sequential list of steps persisted in Redis between attempts.
type Workflow struct {
	Name  string
	Steps []WorkflowStep
}

// WorkflowState is stored in Redis under the workflow ID.
type WorkflowState struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Status    string          `json:"status"`
	Step      int             `json:"step"`
	Data      json.RawMessage `json:"data,omitempty"`
	Error     string          `json:"error,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type workflowPayload struct {
	WorkflowID string `json:"workflowId"`
}

// RegisterWorkflow defines a workflow available to StartWorkflow. It can be
// called while jobs are disabled so wiring stays unconditional.
func (s *Service) RegisterWorkflow(def Workflow) error {
	if s == nil {
		return errors.New("jobs: nil service")
	}
	if def.Name == "" {
		return errors.New("jobs: workflow name cannot be empty")
	}
	if len(def.Steps) == 0 {
		return fmt.Errorf("jobs: workflow %q needs at least one step", def.Name)
	}
	steps := make([]WorkflowStep, len(def.Steps))
	seen := map[string]bool{}
	for i, step := range def.Steps {
		if step.Name == "" {
			return fmt.Errorf("jobs: workflow %q step %d needs a name", def.Name, i)
		}
		if step.Run == nil {
			return fmt.Errorf("jobs: workflow %q step %q needs a handler", def.Name, step.Name)
		}
		if seen[step.Name] {
			return fmt.Errorf("jobs: workflow %q has duplicate step %q", def.Name, step.Name)
		}
		seen[step.Name] = true
		steps[i] = step
	}
	def.Steps = steps

	s.workflowsMu.Lock()
	defer s.workflowsMu.Unlock()
	if _, exists := s.workflows[def.Name]; exists {
		return fmt.Errorf("%w: workflow %s", ErrDuplicateName, def.Name)
	}
	s.workflows[def.Name] = def
	return nil
}

func (s *Service) workflowDef(name string) (Workflow, bool) {
	s.workflowsMu.RLock()
	defer s.workflowsMu.RUnlock()
	def, ok := s.workflows[name]
	return def, ok
}

// StartWorkflow persists a new workflow state and enqueues its runner job.
func (s *Service) StartWorkflow(ctx context.Context, name string, input any) (string, error) {
	if !s.Enabled() || s.rdb == nil {
		return "", ErrDisabled
	}
	if _, ok := s.workflowDef(name); !ok {
		return "", fmt.Errorf("jobs: unknown workflow %q", name)
	}
	data, err := marshalPayload(input)
	if err != nil {
		return "", fmt.Errorf("jobs: marshal workflow input: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("jobs: generate workflow id: %w", err)
	}
	now := time.Now().UTC()
	state := WorkflowState{
		ID:        id.String(),
		Name:      name,
		Status:    WorkflowRunning,
		Step:      0,
		Data:      data,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.saveWorkflow(ctx, state); err != nil {
		return "", err
	}
	if _, err := s.Enqueue(ctx, workflowJobName, workflowPayload{WorkflowID: state.ID},
		WithMaxRetries(s.cfg.MaxRetries), WithWorkflowID(state.ID)); err != nil {
		_ = s.rdb.Del(ctx, s.key("workflow", state.ID)).Err()
		return "", err
	}
	return state.ID, nil
}

// WorkflowStatus loads the persisted state of a workflow.
func (s *Service) WorkflowStatus(ctx context.Context, id string) (WorkflowState, error) {
	if !s.Enabled() || s.rdb == nil {
		return WorkflowState{}, ErrDisabled
	}
	if id == "" {
		return WorkflowState{}, ErrWorkflowGone
	}
	raw, err := s.rdb.Get(ctx, s.key("workflow", id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return WorkflowState{}, ErrWorkflowGone
	}
	if err != nil {
		return WorkflowState{}, fmt.Errorf("jobs: load workflow: %w", err)
	}
	var state WorkflowState
	if err := json.Unmarshal(raw, &state); err != nil {
		return WorkflowState{}, fmt.Errorf("jobs: decode workflow: %w", err)
	}
	return state, nil
}

func (s *Service) saveWorkflow(ctx context.Context, state WorkflowState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("jobs: encode workflow: %w", err)
	}
	ttl := s.cfg.WorkflowTTL.Milliseconds()
	if ttl < 1 {
		ttl = 1
	}
	if err := s.rdb.Set(ctx, s.key("workflow", state.ID), raw, time.Duration(ttl)*time.Millisecond).Err(); err != nil {
		return fmt.Errorf("jobs: save workflow: %w", err)
	}
	return nil
}

func (s *Service) handleWorkflowRun(ctx context.Context, job Job) error {
	var payload workflowPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return fmt.Errorf("jobs: decode workflow job: %w", err)
	}
	state, err := s.WorkflowStatus(ctx, payload.WorkflowID)
	if errors.Is(err, ErrWorkflowGone) {
		return nil
	}
	if err != nil {
		return err
	}
	if state.Status != WorkflowRunning {
		return nil
	}
	def, ok := s.workflowDef(state.Name)
	if !ok {
		state.Status = WorkflowFailed
		state.Error = "workflow definition not registered"
		state.UpdatedAt = time.Now().UTC()
		_ = s.saveWorkflow(ctx, state)
		return nil
	}

	for state.Step < len(def.Steps) {
		step := def.Steps[state.Step]
		out, err := step.Run(ctx, state.Data)
		if err != nil {
			state.Error = truncateError(err)
			state.UpdatedAt = time.Now().UTC()
			final := job.Attempts > job.MaxRetries
			if final {
				state.Status = WorkflowFailed
			}
			saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			saveErr := s.saveWorkflow(saveCtx, state)
			cancel()
			if saveErr != nil {
				s.log.Error("jobs: save failed workflow", "workflow_id", state.ID, "error", saveErr)
			}
			return fmt.Errorf("jobs: workflow %s step %s: %w", state.Name, step.Name, err)
		}
		if len(out) == 0 {
			out = json.RawMessage("null")
		}
		if !json.Valid(out) {
			return fmt.Errorf("jobs: workflow %s step %s returned invalid json", state.Name, step.Name)
		}
		state.Data = out
		state.Step++
		state.Error = ""
		state.UpdatedAt = time.Now().UTC()
		if err := s.saveWorkflow(ctx, state); err != nil {
			return err
		}
	}
	state.Status = WorkflowCompleted
	state.UpdatedAt = time.Now().UTC()
	return s.saveWorkflow(ctx, state)
}
