package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/dapr/durabletask-go/api"
	"github.com/dapr/durabletask-go/workflow"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type StartResponse struct {
	InstanceID string `json:"instanceId"`
	StatusURL  string `json:"statusUrl"`
}

type StatusResponse struct {
	InstanceID string          `json:"instanceId"`
	Workflow   string          `json:"workflow"`
	Status     string          `json:"status"`
	CreatedAt  time.Time       `json:"createdAt"`
	UpdatedAt  time.Time       `json:"updatedAt"`
	Input      json.RawMessage `json:"input,omitempty"`
	Output     json.RawMessage `json:"output,omitempty"`
	Error      string          `json:"error,omitempty"`
}

type RerunRequest struct {
	EventID *uint32 `json:"eventId"`
}

// newAPI returns the operator's HTTP API: one endpoint per workflow management operation.
func newAPI(client *workflow.Client) http.Handler {
	mux := http.NewServeMux()

	// Start: schedule the launch and answer straight away, without waiting for it.
	mux.HandleFunc("POST /launches", func(w http.ResponseWriter, r *http.Request) {
		var m Mission
		if !readJSON(w, r, &m) {
			return
		}
		if m.MissionID == "" || len(m.Stages) == 0 || m.HoldSeconds <= 0 {
			http.Error(w, "missionId, stages and a positive holdSeconds are required", http.StatusBadRequest)
			return
		}
		id, err := client.ScheduleWorkflow(r.Context(), "LaunchWorkflow", workflow.WithInput(m))
		if err != nil {
			writeError(w, err)
			return
		}
		writeStarted(w, r, id)
	})

	mux.HandleFunc("GET /launches/{id}", func(w http.ResponseWriter, r *http.Request) {
		meta, err := client.FetchWorkflowMetadata(r.Context(), r.PathValue("id"), workflow.WithFetchPayloads(true))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, StatusResponse{
			InstanceID: meta.InstanceId,
			Workflow:   meta.Name,
			Status:     meta.String(),
			CreatedAt:  meta.CreatedAt.AsTime(),
			UpdatedAt:  meta.LastUpdatedAt.AsTime(),
			Input:      json.RawMessage(meta.Input.GetValue()),
			Output:     json.RawMessage(meta.Output.GetValue()),
			Error:      meta.FailureDetails.GetErrorMessage(),
		})
	})

	mux.HandleFunc("POST /launches/{id}/pause", func(w http.ResponseWriter, r *http.Request) {
		writeDone(w, client.SuspendWorkflow(r.Context(), r.PathValue("id"), "paused by operator"))
	})

	mux.HandleFunc("POST /launches/{id}/resume", func(w http.ResponseWriter, r *http.Request) {
		writeDone(w, client.ResumeWorkflow(r.Context(), r.PathValue("id"), "resumed by operator"))
	})

	mux.HandleFunc("POST /launches/{id}/terminate", func(w http.ResponseWriter, r *http.Request) {
		writeDone(w, client.TerminateWorkflow(r.Context(), r.PathValue("id")))
	})

	mux.HandleFunc("POST /launches/{id}/go-no-go", func(w http.ResponseWriter, r *http.Request) {
		var d Decision
		if !readJSON(w, r, &d) {
			return
		}
		if d.Decision != "go" && d.Decision != "no-go" {
			http.Error(w, `decision must be "go" or "no-go"`, http.StatusBadRequest)
			return
		}
		writeDone(w, client.RaiseEvent(r.Context(), r.PathValue("id"), goNoGoEvent, workflow.WithEventPayload(d)))
	})

	// Rerun: fly a finished launch again from a chosen event, as a new instance.
	mux.HandleFunc("POST /launches/{id}/rerun", func(w http.ResponseWriter, r *http.Request) {
		var req RerunRequest
		if !readJSON(w, r, &req) {
			return
		}
		if req.EventID == nil {
			http.Error(w, "eventId is required", http.StatusBadRequest)
			return
		}
		id, err := client.RerunWorkflowFromEvent(r.Context(), r.PathValue("id"), *req.EventID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeStarted(w, r, id)
	})

	mux.HandleFunc("DELETE /launches/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeDone(w, client.PurgeWorkflowState(r.Context(), r.PathValue("id"), workflow.WithRecursivePurge(true)))
	})

	return mux
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		http.Error(w, "invalid JSON body: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// writeStarted is the async HTTP API answer: 202 with where to check the status.
func writeStarted(w http.ResponseWriter, r *http.Request, id string) {
	statusURL := "http://" + r.Host + "/launches/" + id
	w.Header().Set("Location", statusURL)
	writeJSON(w, http.StatusAccepted, StartResponse{InstanceID: id, StatusURL: statusURL})
}

func writeDone(w http.ResponseWriter, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func writeError(w http.ResponseWriter, err error) {
	// Dapr returns most of these as codes.Unknown, so the message is all there is to go on.
	is := func(target error) bool { return strings.Contains(err.Error(), target.Error()) }
	code := http.StatusInternalServerError
	switch {
	case is(api.ErrInstanceNotFound), status.Code(err) == codes.NotFound:
		code = http.StatusNotFound
	case is(api.ErrNotCompleted):
		code = http.StatusConflict
	case status.Code(err) == codes.InvalidArgument:
		code = http.StatusBadRequest
	}
	http.Error(w, err.Error(), code)
}
