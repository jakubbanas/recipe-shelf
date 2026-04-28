package fetcher

import (
	"testing"
)

func TestExtractVideoID(t *testing.T) {
	tests := []struct {
		url    string
		want   string
		wantErr bool
	}{
		{"https://www.youtube.com/watch?v=aqz-KE-bpKQ", "aqz-KE-bpKQ", false},
		{"https://youtube.com/watch?v=aqz-KE-bpKQ&t=10s", "aqz-KE-bpKQ", false},
		{"https://youtu.be/aqz-KE-bpKQ", "aqz-KE-bpKQ", false},
		{"https://www.youtube.com/embed/aqz-KE-bpKQ", "aqz-KE-bpKQ", false},
		{"https://www.youtube.com/v/aqz-KE-bpKQ", "aqz-KE-bpKQ", false},
		{"https://www.youtube.com/shorts/aqz-KE-bpKQ", "aqz-KE-bpKQ", false},
		{"https://m.youtube.com/watch?v=aqz-KE-bpKQ", "aqz-KE-bpKQ", false},
		{"https://example.com/not-youtube", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			got, err := extractVideoID(tt.url)
			if (err != nil) != tt.wantErr {
				t.Errorf("extractVideoID() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("extractVideoID() = %v, want %v", got, tt.want)
			}
		})
	}
}
