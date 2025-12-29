package dxt5

import "testing"

func TestDecode_InvalidArgs(t *testing.T) {
	t.Parallel()

	_, err := Decode(nil, nil, 0, 1, 4)
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Decode(nil, nil, 1, 1, 0)
	if err == nil {
		t.Fatalf("expected error")
	}

	src := make([]byte, 16)
	_, err = Decode(nil, src, 1, 1, 3)
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Decode(nil, src[:0], 4, 4, 16)
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestDecodeBlock_AllWhite(t *testing.T) {
	t.Parallel()

	// Alpha block: endpoints 255 and 0, selectors all 0 => alpha is always 255.
	// Color block: endpoints 0xffff and 0x0000, selectors all 0 => color is always white.
	src := [16]byte{
		255, 0,
		0, 0, 0, 0, 0, 0,
		0xff, 0xff, 0, 0,
		0, 0, 0, 0,
	}
	var dst [64]byte
	DecodeBlock(&dst, &src)

	for i := 0; i < 16; i++ {
		j := i * 4
		if dst[j+0] != 255 || dst[j+1] != 255 || dst[j+2] != 255 || dst[j+3] != 255 {
			t.Fatalf("pixel mismatch at %d: got %v", i, dst[j:j+4])
		}
	}
}
