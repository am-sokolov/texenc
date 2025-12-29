package bc5

import "testing"

func TestDecode_InvalidArgs(t *testing.T) {
	t.Parallel()

	_, err := Decode(nil, nil, 0, 1, 4, FormatXY)
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Decode(nil, nil, 1, 1, 0, FormatXY)
	if err == nil {
		t.Fatalf("expected error")
	}

	src := make([]byte, 16)
	_, err = Decode(nil, src, 1, 1, 3, FormatXY)
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Decode(nil, src[:0], 4, 4, 16, FormatXY)
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Decode(nil, src, 4, 4, 16, Format(99))
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestDecodeBlock_AllRed(t *testing.T) {
	t.Parallel()

	// First BC4 block: endpoints 255 and 0, selectors all 0 => channel is always 255.
	// Second BC4 block: endpoints 0 and 255, selectors all 0 => channel is always 0.
	src := [16]byte{
		255, 0,
		0, 0, 0, 0, 0, 0,
		0, 255,
		0, 0, 0, 0, 0, 0,
	}
	var dst [64]byte
	if err := DecodeBlock(&dst, &src, FormatXY); err != nil {
		t.Fatalf("DecodeBlock: %v", err)
	}

	for i := 0; i < 16; i++ {
		j := i * 4
		if dst[j+0] != 255 || dst[j+1] != 0 || dst[j+2] != 0 || dst[j+3] != 255 {
			t.Fatalf("pixel mismatch at %d: got %v", i, dst[j:j+4])
		}
	}
}
