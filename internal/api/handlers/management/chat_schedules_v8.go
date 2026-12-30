package management

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/misc"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/util"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	log "github.com/sirupsen/logrus"
)

type chatSchedule struct {
	chatPlan
	ID     string    `json:"id"`
	Paused bool      `json:"paused"`
	Next   time.Time `json:"next,omitzero"`
	Last   time.Time `json:"last,omitzero"`
	Status string    `json:"status,omitempty"`
	Failed []string  `json:"failed,omitempty"`
}

type chatState struct {
	DefaultPrompt string         `json:"default_prompt"`
	Tasks         []chatSchedule `json:"tasks"`
}

type chatStore struct {
	mu    sync.Mutex
	path  string
	state chatState
}

func (s *chatStore) load(dir string) error {
	resolved, errDir := util.ResolveAuthDir(dir)
	if errDir != nil {
		return errDir
	}
	path := filepath.Join(resolved, ".cpa", "chat-schedules.state")
	state := chatState{DefaultPrompt: "Hello! Please reply with OK.", Tasks: []chatSchedule{}}
	data, err := os.ReadFile(path)
	if err == nil {
		if errDecode := json.Unmarshal(data, &state); errDecode != nil {
			return errDecode
		}
		for i := range state.Tasks {
			task := &state.Tasks[i]
			if errValidate := task.validate(); errValidate != nil {
				return errValidate
			}
			if task.Status == "running" {
				task.Status = "interrupted"
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.path, s.state = path, state
	return nil
}

// Call with mu held. Published snapshots are immutable, including nested slices.
func (s *chatStore) save(state chatState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if len(data) > 16<<20 {
		return errors.New("schedule storage full")
	}
	if errWrite := misc.WriteFileAtomic(s.path, data, 0600); errWrite != nil {
		return errWrite
	}
	s.state = state
	return nil
}

func (h *Handler) scheduledTarget(id, model string) *coreauth.Auth {
	if h.authManager == nil {
		return nil
	}
	a, ok := h.authManager.GetByID(id)
	if !ok || a == nil || a.Disabled || a.Status == coreauth.StatusDisabled || a.RequiresSignIn || a.AuthKind() != coreauth.AuthKindOAuth || isRuntimeOnlyAuth(a) || !h.pelicanTargetAccessible(a) {
		return nil
	}
	for _, m := range registry.GetGlobalRegistry().GetModelsForClient(id) {
		if m != nil && m.ID == model {
			return a
		}
	}
	return nil
}

type scheduleChange struct {
	Action        string   `json:"action"`
	ID            string   `json:"id"`
	Plan          chatPlan `json:"plan"`
	DefaultPrompt string   `json:"default_prompt"`
}

func (h *Handler) ChatSchedulesV8(c *gin.Context) {
	s := &h.chats
	c.Header("Cache-Control", "no-store")
	if s.path == "" || h.authManager == nil {
		c.JSON(503, gin.H{"error": "schedule storage unavailable"})
		return
	}
	if c.Request.Method == http.MethodGet {
		s.mu.Lock()
		state := s.state
		s.mu.Unlock()
		c.JSON(200, state)
		return
	}
	var change scheduleChange
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10))
	if err != nil || json.Unmarshal(body, &change) != nil {
		c.JSON(400, gin.H{"error": "invalid schedule request"})
		return
	}
	if change.Action == "save" {
		if errValidate := change.Plan.validate(); errValidate != nil {
			c.JSON(400, gin.H{"error": errValidate.Error()})
			return
		}
		for _, id := range change.Plan.AuthIDs {
			if h.scheduledTarget(id, change.Plan.Model) == nil {
				c.JSON(400, gin.H{"error": "model unavailable for one or more selected OAuth credentials"})
				return
			}
		}
	}
	state, status, message := s.change(change, time.Now())
	if status != 200 {
		c.JSON(status, gin.H{"error": message})
		return
	}
	c.JSON(200, state)
}

func (s *chatStore) change(change scheduleChange, now time.Time) (chatState, int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.state
	state.Tasks = slices.Clone(state.Tasks)
	i := slices.IndexFunc(state.Tasks, func(t chatSchedule) bool { return t.ID == change.ID })
	if change.ID != "" && i < 0 {
		return state, 404, "schedule not found"
	}
	if i >= 0 && state.Tasks[i].Status == "running" {
		return state, 409, "schedule is running"
	}
	switch change.Action {
	case "default":
		if !validChatPrompt(change.DefaultPrompt) {
			return state, 400, "invalid default message"
		}
		state.DefaultPrompt = change.DefaultPrompt
	case "save":
		task := chatSchedule{chatPlan: change.Plan, ID: change.ID, Next: change.Plan.next(now)}
		if task.Next.IsZero() {
			return state, 400, "no future occurrence"
		}
		if i < 0 {
			if len(state.Tasks) >= 1000 {
				return state, 400, "schedule limit reached"
			}
			task.ID = uuid.NewString()
			state.Tasks = append(state.Tasks, task)
		} else {
			task.Paused = state.Tasks[i].Paused
			state.Tasks[i] = task
		}
	case "delete", "pause", "resume":
		if i < 0 {
			return state, 400, "schedule id required"
		}
		if change.Action == "delete" {
			state.Tasks = slices.Delete(state.Tasks, i, i+1)
		} else {
			task := &state.Tasks[i]
			task.Paused = change.Action == "pause"
			if !task.Paused {
				task.Next = task.next(now)
				if task.Next.IsZero() {
					return state, 400, "no future occurrence"
				}
			}
		}
	default:
		return state, 400, "unknown schedule action"
	}
	if err := s.save(state); err != nil {
		return state, 500, "failed to save schedules"
	}
	return state, 200, ""
}

// Claim before dispatch so a restart cannot replay a billed occurrence. Multiple
// missed occurrences are coalesced into one, never a burst of catch-up calls.
func (s *chatStore) claim(now time.Time) (chatSchedule, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, t := range s.state.Tasks {
		if t.Paused || t.Next.IsZero() || t.Next.After(now) || t.Status == "running" {
			continue
		}
		t.Last, t.Next, t.Status, t.Failed = now.UTC(), t.next(now), "running", nil
		state := s.state
		state.Tasks = slices.Clone(state.Tasks)
		state.Tasks[i] = t
		if err := s.save(state); err != nil {
			log.Error("Cannot persist scheduled chat claim; skipping dispatch")
			break
		}
		return t, true
	}
	return chatSchedule{}, false
}

func (h *Handler) runScheduledChat(ctx context.Context, task chatSchedule) {
	task.Status = "success"
	for _, id := range task.AuthIDs {
		if ctx.Err() != nil {
			task.Status = "interrupted"
			break
		}
		target := h.scheduledTarget(id, task.Model)
		if target != nil {
			resp, err := h.executePinnedChat(ctx, target, pelicanRequest{Model: task.Model, Prompt: task.Prompt})
			if err == nil && !resp.Incomplete {
				continue
			}
		}
		task.Failed = append(task.Failed, id)
		task.Status = "failed"
	}
	s := &h.chats
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.state
	state.Tasks = slices.Clone(state.Tasks)
	for i := range state.Tasks {
		if state.Tasks[i].ID == task.ID {
			state.Tasks[i] = task
			if err := s.save(state); err != nil {
				// The next occurrence was already durably committed at claim time.
				s.state = state
				log.Error("Cannot persist scheduled chat result")
			}
			return
		}
	}
}

// RunChatSchedules runs a bounded set of dispatchers for the server lifetime.
func (h *Handler) RunChatSchedules(ctx context.Context, enabled func() bool) {
	if h == nil || h.chats.path == "" || h.authManager == nil {
		return
	}
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
				for ctx.Err() == nil && enabled() {
					task, ok := h.chats.claim(time.Now())
					if !ok {
						break
					}
					h.runScheduledChat(ctx, task)
				}
			}
		})
	}
	workers.Wait()
}
