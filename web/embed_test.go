package web

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesFilesFromSelectedDirectory(t *testing.T) {
	tests := []struct {
		directory string
		path      string
		contains  string
	}{
		{"launcher", "/", "TV Launcher"},
		{"admin", "/", "TV Launcher Admin"},
		{"shared", "/app.css", ":root"},
	}

	for _, tt := range tests {
		t.Run(tt.directory, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			Handler(tt.directory).ServeHTTP(recorder, httptest.NewRequest("GET", tt.path, nil))
			if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), tt.contains) {
				t.Fatalf("unexpected response: status=%d body=%q", recorder.Code, recorder.Body.String())
			}
		})
	}
}
