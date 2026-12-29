package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	"github.com/dapr/durabletask-go/api"
	"github.com/dapr/durabletask-go/api/protos"
	"github.com/dapr/durabletask-go/workflow"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeConn records the management call an endpoint makes, and answers with err if set.
type fakeConn struct {
	grpc.ClientConnInterface
	called string
	err    error
}

func (f *fakeConn) Invoke(_ context.Context, method string, _, reply any, _ ...grpc.CallOption) error {
	f.called = path.Base(method)
	switch r := reply.(type) {
	case *protos.CreateInstanceResponse:
		r.InstanceId = "abc"
	case *protos.RerunWorkflowFromEventResponse:
		r.NewInstanceID = "abc"
	case *protos.PurgeInstancesResponse:
		r.DeletedInstanceCount = 1
	case *protos.GetInstanceResponse:
		r.Exists = true
		r.WorkflowState = &protos.WorkflowState{InstanceId: "abc"}
	}
	return f.err
}

func TestEndpoints(t *testing.T) {
	const mission = `{"missionId":"M","stages":["fuel"],"holdSeconds":1}`
	notFound := status.Error(codes.Unknown, api.ErrInstanceNotFound.Error())
	noEvent := status.Error(codes.NotFound, "does not have history event")
	running := status.Error(codes.Unknown, api.ErrNotCompleted.Error())
	tests := []struct {
		name, method, url, body string
		err                     error
		wantCode                int
		wantCall                string
	}{
		{"start", "POST", "/launches", mission, nil, 202, "StartInstance"},
		{"start without stages", "POST", "/launches", `{"missionId":"M","holdSeconds":1}`, nil, 400, ""},
		{"start with bad JSON", "POST", "/launches", `{`, nil, 400, ""},
		{"status", "GET", "/launches/abc", "", nil, 200, "GetInstance"},
		{"pause", "POST", "/launches/abc/pause", "", nil, 202, "SuspendInstance"},
		{"pause unknown", "POST", "/launches/nope/pause", "", notFound, 404, "SuspendInstance"},
		{"resume", "POST", "/launches/abc/resume", "", nil, 202, "ResumeInstance"},
		{"terminate", "POST", "/launches/abc/terminate", "", nil, 202, "TerminateInstance"},
		{"go", "POST", "/launches/abc/go-no-go", `{"decision":"go"}`, nil, 202, "RaiseEvent"},
		{"bad decision", "POST", "/launches/abc/go-no-go", `{"decision":"maybe"}`, nil, 400, ""},
		{"rerun from event 0", "POST", "/launches/abc/rerun", `{"eventId":0}`, nil, 202, "RerunWorkflowFromEvent"},
		{"rerun without event", "POST", "/launches/abc/rerun", `{}`, nil, 400, ""},
		{"rerun from unknown event", "POST", "/launches/abc/rerun", `{"eventId":99}`, noEvent, 404, "RerunWorkflowFromEvent"},
		{"purge while running", "DELETE", "/launches/abc", "", running, 409, "PurgeInstances"},
		{"purge", "DELETE", "/launches/abc", "", nil, 202, "PurgeInstances"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &fakeConn{err: tt.err}
			w := httptest.NewRecorder()
			newAPI(workflow.NewClient(conn)).ServeHTTP(w, httptest.NewRequest(tt.method, tt.url, strings.NewReader(tt.body)))
			if w.Code != tt.wantCode || conn.called != tt.wantCall {
				t.Errorf("got %d calling %q, want %d calling %q: %s", w.Code, conn.called, tt.wantCode, tt.wantCall, w.Body)
			}
		})
	}
}

func TestStartReturnsStatusURL(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "http://localhost:5100/launches", strings.NewReader(`{"missionId":"M","stages":["fuel"],"holdSeconds":1}`))
	newAPI(workflow.NewClient(&fakeConn{})).ServeHTTP(w, req)
	var got StartResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.InstanceID != "abc" || got.StatusURL != "http://localhost:5100/launches/abc" {
		t.Errorf("got %+v", got)
	}
}
