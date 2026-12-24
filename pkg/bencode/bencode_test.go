package bencode

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeValid(t *testing.T) {
	tests := []struct {
		in   string
		want any
	}{
		{"i0e", int64(0)},
		{"i42e", int64(42)},
		{"i-42e", int64(-42)},
		{"i9223372036854775807e", int64(9223372036854775807)},
		{"i-9223372036854775808e", int64(-9223372036854775808)},
		{"0:", ""},
		{"4:spam", "spam"},
		{"3:\x00\xff\x01", "\x00\xff\x01"},
		{"le", []any{}},
		{"l4:spami7ee", []any{"spam", int64(7)}},
		{"de", map[string]any{}},
		{"d3:cow3:moo4:spaml1:a1:bee", map[string]any{"cow": "moo", "spam": []any{"a", "b"}}},
		// unsorted keys are accepted
		{"d1:bi1e1:ai2ee", map[string]any{"a": int64(2), "b": int64(1)}},
		{"lli1eeldeee", []any{[]any{int64(1)}, []any{map[string]any{}}}},
	}
	for _, tt := range tests {
		got, err := Decode([]byte(tt.in))
		if err != nil {
			t.Fatalf("Decode(%q): %v", tt.in, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("Decode(%q) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}

func TestDecodeInvalid(t *testing.T) {
	tests := []string{
		"",
		"i",
		"ie",
		"i-e",
		"i-0e",
		"i01e",
		"i+1e",
		"i1.5e",
		"i9223372036854775808e",
		"i42",
		"5:abc",
		"01:a",
		"-1:a",
		":a",
		"4",
		"l",
		"li1e",
		"d",
		"d1:a",
		"di1ei2ee",               // integer key
		"d1:ai1e1:ai2ee",         // duplicate key
		"i1ei2e",                 // trailing data
		"4:spamx",                // trailing data
		"x",                      // unknown type
		"99999999999999999999:a", // length overflow
	}
	for _, in := range tests {
		if _, err := Decode([]byte(in)); err == nil {
			t.Fatalf("Decode(%q): expected an error", in)
		} else {
			var se *SyntaxError
			if !errors.As(err, &se) {
				t.Fatalf("Decode(%q): error %v is not a SyntaxError", in, err)
			}
		}
	}
}

func TestDecodeDepthLimit(t *testing.T) {
	ok := strings.Repeat("l", MaxDepth) + strings.Repeat("e", MaxDepth)
	if _, err := Decode([]byte(ok)); err != nil {
		t.Fatalf("depth %d: %v", MaxDepth, err)
	}
	deep := strings.Repeat("l", MaxDepth+1) + strings.Repeat("e", MaxDepth+1)
	if _, err := Decode([]byte(deep)); err == nil {
		t.Fatal("expected a depth error")
	}
}

func TestDecodeDictRaw(t *testing.T) {
	in := "d8:announce3:url4:infod4:name1:x6:lengthi3eee"
	raw, err := DecodeDictRaw([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw["announce"]) != "3:url" {
		t.Fatalf("announce raw = %q", raw["announce"])
	}
	if string(raw["info"]) != "d4:name1:x6:lengthi3ee" {
		t.Fatalf("info raw = %q", raw["info"])
	}
	for _, bad := range []string{"", "le", "d", "d1:ai1e", "d1:ai1eex", "di1ei2ee", "d1:ai1e1:ai1ee", "d1:a01:xe"} {
		if _, err := DecodeDictRaw([]byte(bad)); err == nil {
			t.Fatalf("DecodeDictRaw(%q): expected an error", bad)
		}
	}
}

func TestEncode(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{"spam", "4:spam"},
		{[]byte{0, 1}, "2:\x00\x01"},
		{0, "i0e"},
		{-3, "i-3e"},
		{int8(-1), "i-1e"},
		{int16(2), "i2e"},
		{int32(3), "i3e"},
		{int64(4), "i4e"},
		{uint(5), "i5e"},
		{uint8(6), "i6e"},
		{uint16(7), "i7e"},
		{uint32(8), "i8e"},
		{uint64(9), "i9e"},
		{[]any{"a", 1}, "l1:ai1ee"},
		{[]string{"a", "bc"}, "l1:a2:bce"},
		{[][]string{{"a"}, {"b", "c"}}, "ll1:ael1:b1:cee"},
		{[]map[string]any{{"a": 1}}, "ld1:ai1eee"},
		{map[string]any{"b": 1, "a": "x", "\xff": 2, "B": 3}, "d1:Bi3e1:a1:x1:bi1e1:\xffi2ee"},
		{map[string]any{"info": RawMessage("d1:xi1ee")}, "d4:infod1:xi1eee"},
		{map[string]int64{"z": 1, "y": 2}, "d1:yi2e1:zi1ee"},
		{[]int{1, 2}, "li1ei2ee"},
	}
	for _, tt := range tests {
		got, err := Encode(tt.in)
		if err != nil {
			t.Fatalf("Encode(%#v): %v", tt.in, err)
		}
		if string(got) != tt.want {
			t.Fatalf("Encode(%#v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestEncodeUnsupported(t *testing.T) {
	for _, v := range []any{true, 1.5, nil, map[int]any{1: 1}, struct{}{}, uint64(1 << 63), RawMessage(nil), []any{false}} {
		if _, err := Encode(v); err == nil {
			t.Fatalf("Encode(%#v): expected an error", v)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	inputs := []string{
		"d3:cow3:moo4:spaml1:a1:bee",
		"d4:infod6:lengthi1024e4:name5:a.bin12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee",
		"lli-1ei0ei1ee0:d0:0:ee",
	}
	for _, in := range inputs {
		v, err := Decode([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		out, err := Encode(v)
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != in {
			t.Fatalf("round trip: %q -> %q", in, out)
		}
	}
	// unsorted input is canonicalized
	v, err := Decode([]byte("d1:bi1e1:ai2ee"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Encode(v)
	if err != nil || string(out) != "d1:ai2e1:bi1ee" {
		t.Fatalf("canonical: %q, %v", out, err)
	}
}
