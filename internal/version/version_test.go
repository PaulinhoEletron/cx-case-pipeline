package version

import "testing"

func TestVersion(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{name: "default is dev", want: "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if Version != tt.want {
				t.Fatalf("Version = %q, want %q", Version, tt.want)
			}
		})
	}
}
