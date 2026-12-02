package cursor

import "testing"

func TestRoundTrip(t *testing.T) {
	const nanos = int64(1_765_000_000_123_456_789)
	const id = "01JF8Z3K7Q0000000000000000"
	c := Cursor{Nanos: nanos, ID: id}
	enc := c.Encode()

	got, err := Decode(enc)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Nanos != nanos || got.ID != id {
		t.Fatalf("mismatch: got %+v want %+v", got, c)
	}
}

func TestDecodeEmpty(t *testing.T) {
	c, err := Decode("")
	if err != nil || c != nil {
		t.Fatalf("empty cursor: got %+v err %v", c, err)
	}
}

func TestDecodeInvalid(t *testing.T) {
	for _, s := range []string{"not-base64!!", "bm9waXBl"} {
		if _, err := Decode(s); err == nil {
			t.Fatalf("expected error for %q", s)
		}
	}
}
