package etc2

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

	_, err := Encode(nil, rgba, maxInt, 1, 4, Options{Format: FormatRGB8})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestEncodedSize_InvalidFormatReturnsZero(t *testing.T) {
	t.Parallel()

	if got := EncodedSize(4, 4, Format(99)); got != 0 {
		t.Fatalf("EncodedSize(invalid format) = %d, want 0", got)
	}
}
