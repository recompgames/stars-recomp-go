package engine

import "testing"

func TestPasswordHash(t *testing.T) {
	for text, want := range map[string]uint32{"abc": 9605, "a": 97, "": 0, "\xff\x01\x01": 1, "\xff": 0xffffffff} {
		if got := PasswordHash([]byte(text)); got != want {
			t.Errorf("PasswordHash(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestFormatShort(t *testing.T) {
	for v, want := range map[int32]string{0: "0", -12: "-12", 9999: "9999", 10000: "10k", 999999: "999k", 1500000: "2M", 2000000000: "999M"} {
		if got := FormatShort(v); got != want {
			t.Errorf("FormatShort(%d) = %q, want %q", v, got, want)
		}
	}
}

func TestText32(t *testing.T) {
	var text Text32
	text.Set("0123456789012345678901234567890123456789")
	if got := text.String(); len(got) != 31 {
		t.Errorf("%q has %d bytes", got, len(got))
	}
	text.Set("ab")
	if got := text.String(); got != "ab" {
		t.Errorf("%q", got)
	}
}
