package transfer

import (
	"bytes"
	"testing"
)

func TestRecommendedSessionChunkSizeRespectsNegotiatedCap(t *testing.T) {
	fileSize := int64(20 << 30)
	initial, _ := RecommendedSessionParallelism(fileSize)

	if chunkSize := RecommendedSessionChunkSizeWithCap(fileSize, initial, AcceleratedMaxPayloadBytes); chunkSize != DefaultSessionChunkSize {
		t.Fatalf("expected negotiated cap %d to bound huge files, got %d", DefaultSessionChunkSize, chunkSize)
	}
	if chunkSize := RecommendedSessionChunkSizeWithCap(fileSize, initial, 8<<20); chunkSize != 8<<20 {
		t.Fatalf("expected 8MB negotiated cap, got %d", chunkSize)
	}
	if chunkSize := RecommendedSessionChunkSizeWithCap(fileSize, initial, AcceleratedMaxPayloadBytes*4); chunkSize != DefaultSessionChunkSize {
		t.Fatalf("expected over-cap negotiation to clamp to %d, got %d", DefaultSessionChunkSize, chunkSize)
	}

	chunkSize, _, _ := ClampSessionProfileWithCap(AcceleratedMaxPayloadBytes*2, 0, 0, 16<<20)
	if chunkSize != 16<<20 {
		t.Fatalf("expected clamp to negotiated cap 16MB, got %d", chunkSize)
	}
}

func TestAcceleratedDataFrameHeaderEnforcesPayloadCap(t *testing.T) {
	var buffer bytes.Buffer
	if err := WriteAcceleratedDataFrameHeader(&buffer, 0, AcceleratedMaxPayloadBytes); err != nil {
		t.Fatalf("expected cap-sized header to pass, got %v", err)
	}
	if err := WriteAcceleratedDataFrameHeader(&buffer, 0, AcceleratedMaxPayloadBytes+1); err == nil {
		t.Fatal("expected over-cap payload length to be rejected")
	}
}

func TestRecommendedSessionProfileKeepsEnoughChunksInFlight(t *testing.T) {
	fileSize := int64(64 << 20)

	chunkSize, initial, max := RecommendedSessionProfile(fileSize)
	if initial < DefaultSessionInitialParallelism {
		t.Fatalf("expected initial parallelism >= %d, got %d", DefaultSessionInitialParallelism, initial)
	}
	if max < initial {
		t.Fatalf("expected max parallelism >= initial, got initial=%d max=%d", initial, max)
	}
	if chunkSize >= DefaultSessionChunkSize {
		t.Fatalf("expected adaptive chunk size smaller than default %d, got %d", DefaultSessionChunkSize, chunkSize)
	}
	partCount := int((fileSize + chunkSize - 1) / chunkSize)
	if partCount < initial*8 {
		t.Fatalf("expected at least 8 waves of chunks, got partCount=%d initial=%d chunkSize=%d", partCount, initial, chunkSize)
	}
}

func TestClampSessionProfileBoundsRemoteSuggestions(t *testing.T) {
	chunkSize, initial, max := ClampSessionProfile(1, 999, 999)
	if chunkSize != sessionMinChunkSize {
		t.Fatalf("expected chunk size to clamp to %d, got %d", sessionMinChunkSize, chunkSize)
	}
	if initial != DefaultSessionMaxParallelism || max != DefaultSessionMaxParallelism {
		t.Fatalf("expected parallelism to clamp to local max %d, got initial=%d max=%d", DefaultSessionMaxParallelism, initial, max)
	}

	chunkSize, initial, max = ClampSessionProfile(DefaultSessionChunkSize*2, 0, 0)
	if chunkSize != DefaultSessionChunkSize {
		t.Fatalf("expected chunk size to clamp to default max %d, got %d", DefaultSessionChunkSize, chunkSize)
	}
	if initial != DefaultSessionInitialParallelism || max != DefaultSessionMaxParallelism {
		t.Fatalf(
			"expected zero suggestions to fall back to defaults initial=%d max=%d, got initial=%d max=%d",
			DefaultSessionInitialParallelism,
			DefaultSessionMaxParallelism,
			initial,
			max,
		)
	}
}

func TestSuggestedSessionParallelismFloorKeepsBackoffHeadroom(t *testing.T) {
	cases := []struct {
		initial int
		want    int
	}{
		{initial: 2, want: 2},
		{initial: 6, want: 4},
		{initial: 12, want: 6},
	}

	for _, testCase := range cases {
		if got := SuggestedSessionParallelismFloor(testCase.initial); got != testCase.want {
			t.Fatalf("expected floor %d for initial %d, got %d", testCase.want, testCase.initial, got)
		}
	}
}

func TestSessionPolicySupportsFastPathRequiresExactVersion(t *testing.T) {
	if !SessionPolicySupportsFastPath(SessionAdaptivePolicyVersion) {
		t.Fatalf("expected %q to enable fast path", SessionAdaptivePolicyVersion)
	}
	if SessionPolicySupportsFastPath("v2-next-experiment") {
		t.Fatal("expected unrelated v2 variant to keep default safety path")
	}
}
