package media

import "testing"

func TestStreamPathEscapesSegments(t *testing.T) {
	got := StreamPath(42, "1080/p", "video")
	want := "/api/stream/42/1080%2Fp/video"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got := StreamPath(1, "720p", "audio"); got != "/api/stream/1/720p/audio" {
		t.Fatalf("got %q", got)
	}
}
