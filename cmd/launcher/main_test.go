package main

import (
	"testing"
)

func TestValidateURL(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "https", input: " https://example.com/path ", want: "https://example.com/path"},
		{name: "http", input: "http://localhost:8080", want: "http://localhost:8080"},
		{name: "missing scheme", input: "example.com", wantErr: true},
		{name: "unsupported scheme", input: "ftp://example.com", wantErr: true},
		{name: "missing host", input: "https:///path", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateURL(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("validateURL() expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("validateURL() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("validateURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUploadLimitMB(t *testing.T) {
	t.Setenv("MAX_UPLOAD_SIZE_MB", "12")
	if got := uploadLimitMB(); got != 12 {
		t.Fatalf("uploadLimitMB() = %d, want 12", got)
	}

	t.Setenv("MAX_UPLOAD_SIZE_MB", "invalid")
	if got := uploadLimitMB(); got != defaultUploadSizeMB {
		t.Fatalf("uploadLimitMB() = %d, want fallback %d", got, defaultUploadSizeMB)
	}
}
