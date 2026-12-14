package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nayaccr/nyasub/internal/auth"
)

func TestNodeManagementRequiresAdministrator(t *testing.T) {
	server := &Server{}
	for name, handler := range map[string]http.HandlerFunc{
		"detail": server.adminNodeDetail, "create": server.adminNodesCreate,
		"update": server.adminNodesUpdate, "delete": server.adminNodesDelete,
		"reset": server.adminNodeOverrideDelete, "groups": server.adminNodeGroupsList,
		"probe capabilities": server.adminProbeCapabilities, "probe start": server.adminProbeStart,
		"probe results": server.adminProbeGet, "probe cancel": server.adminProbeCancel,
	} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request = request.WithContext(context.WithValue(request.Context(), userKey, auth.User{ID: "member", Role: "member"}))
			response := httptest.NewRecorder()
			handler(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("member received status %d", response.Code)
			}
		})
	}
}
