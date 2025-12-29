package bc5

import "testing"

func TestEncode_HugeWidthDoesNotPanic(t *testing.T) {
	t.Parallel()

	maxInt := int(^uint(0) >> 1)
	rgba := make([]byte, 4)

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Encode panicked: %v", r)
		}
	}()

	_, err := Encode(nil, rgba, maxInt, 1, 4, Options{Format: FormatXY})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestEncodedSize_OverflowReturnsZero(t *testing.T) {
	t.Parallel()

	maxInt := int(^uint(0) >> 1)
	if got := EncodedSize(maxInt, 1); got != 0 {
		t.Fatalf("EncodedSize(%d, 1) = %d, want 0", maxInt, got)
	}
}
