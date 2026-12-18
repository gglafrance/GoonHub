// Package bencode decodes and encodes bencoded data (BEP 3), as used by .torrent files.
//
// Decoded values are int64 (integers), string (byte strings, which may hold arbitrary
// bytes), []any (lists) and map[string]any (dictionaries). DecodeDictRaw keeps the raw
// encoded bytes of the values of a top-level dictionary: the info hash of a torrent is the
// hash of the raw bytes of its "info" value, which must not be re-encoded.
package bencode

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
)

// MaxDepth is the maximum nesting of lists and dictionaries accepted by the decoder.
const MaxDepth = 512

// RawMessage is an already-encoded bencode value. Encode writes it as is.
type RawMessage []byte

// SyntaxError describes malformed input.
type SyntaxError struct {
	Offset int
	Msg    string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("bencode: %s at offset %d", e.Msg, e.Offset)
}

// ErrUnsupportedType is returned by Encode for values it cannot encode.
var ErrUnsupportedType = errors.New("bencode: unsupported type")

type decoder struct {
	data []byte
	pos  int
}

func (d *decoder) fail(msg string) error {
	return &SyntaxError{Offset: d.pos, Msg: msg}
}

// Decode decodes one bencoded value; the input must hold exactly that value.
func Decode(data []byte) (any, error) {
	d := &decoder{data: data}
	v, err := d.value(0)
	if err != nil {
		return nil, err
	}
	if d.pos != len(d.data) {
		return nil, d.fail("trailing data")
	}
	return v, nil
}

// DecodeDictRaw decodes a top-level dictionary and returns the raw encoded bytes of each of
// its values (sub-slices of data). The whole input is validated.
func DecodeDictRaw(data []byte) (map[string]RawMessage, error) {
	d := &decoder{data: data}
	if d.pos >= len(d.data) || d.data[d.pos] != 'd' {
		return nil, d.fail("expected a dictionary")
	}
	d.pos++
	out := make(map[string]RawMessage)
	for {
		if d.pos >= len(d.data) {
			return nil, d.fail("unterminated dictionary")
		}
		if d.data[d.pos] == 'e' {
			d.pos++
			break
		}
		key, err := d.key()
		if err != nil {
			return nil, err
		}
		if _, dup := out[key]; dup {
			return nil, d.fail("duplicate dictionary key")
		}
		start := d.pos
		if _, err := d.value(1); err != nil {
			return nil, err
		}
		out[key] = RawMessage(d.data[start:d.pos])
	}
	if d.pos != len(d.data) {
		return nil, d.fail("trailing data")
	}
	return out, nil
}

func (d *decoder) key() (string, error) {
	if d.pos >= len(d.data) || d.data[d.pos] < '0' || d.data[d.pos] > '9' {
		return "", d.fail("dictionary key must be a byte string")
	}
	return d.str()
}

func (d *decoder) value(depth int) (any, error) {
	if d.pos >= len(d.data) {
		return nil, d.fail("unexpected end of data")
	}
	switch c := d.data[d.pos]; {
	case c == 'i':
		return d.integer()
	case c >= '0' && c <= '9':
		return d.str()
	case c == 'l':
		if depth >= MaxDepth {
			return nil, d.fail("nesting too deep")
		}
		d.pos++
		list := []any{}
		for {
			if d.pos >= len(d.data) {
				return nil, d.fail("unterminated list")
			}
			if d.data[d.pos] == 'e' {
				d.pos++
				return list, nil
			}
			v, err := d.value(depth + 1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
	case c == 'd':
		if depth >= MaxDepth {
			return nil, d.fail("nesting too deep")
		}
		d.pos++
		dict := map[string]any{}
		for {
			if d.pos >= len(d.data) {
				return nil, d.fail("unterminated dictionary")
			}
			if d.data[d.pos] == 'e' {
				d.pos++
				return dict, nil
			}
			k, err := d.key()
			if err != nil {
				return nil, err
			}
			if _, dup := dict[k]; dup {
				return nil, d.fail("duplicate dictionary key")
			}
			v, err := d.value(depth + 1)
			if err != nil {
				return nil, err
			}
			dict[k] = v
		}
	default:
		return nil, d.fail(fmt.Sprintf("unexpected byte %q", c))
	}
}

func (d *decoder) integer() (int64, error) {
	d.pos++ // 'i'
	end := bytes.IndexByte(d.data[d.pos:], 'e')
	if end < 0 {
		return 0, d.fail("unterminated integer")
	}
	s := string(d.data[d.pos : d.pos+end])
	if !validIntText(s) {
		return 0, d.fail("invalid integer")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, d.fail("integer out of range")
	}
	d.pos += end + 1
	return n, nil
}

// validIntText accepts "0", "123", "-123" but not "", "-", "-0", "01", "+1".
func validIntText(s string) bool {
	digits := s
	if len(digits) > 0 && digits[0] == '-' {
		digits = digits[1:]
		if digits == "0" {
			return false
		}
	}
	if digits == "" {
		return false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	return !(len(digits) > 1 && digits[0] == '0')
}

func (d *decoder) str() (string, error) {
	colon := bytes.IndexByte(d.data[d.pos:], ':')
	if colon < 0 {
		return "", d.fail("unterminated string length")
	}
	lenText := string(d.data[d.pos : d.pos+colon])
	if lenText == "" || (len(lenText) > 1 && lenText[0] == '0') {
		return "", d.fail("invalid string length")
	}
	for i := 0; i < len(lenText); i++ {
		if lenText[i] < '0' || lenText[i] > '9' {
			return "", d.fail("invalid string length")
		}
	}
	n, err := strconv.ParseUint(lenText, 10, 63)
	if err != nil {
		return "", d.fail("string length out of range")
	}
	start := d.pos + colon + 1
	if n > uint64(len(d.data)-start) {
		return "", d.fail("string longer than the data")
	}
	end := start + int(n)
	d.pos = end
	return string(d.data[start:end]), nil
}

// Encode encodes a value. Supported: string, []byte, RawMessage, every integer type,
// []any, []string, [][]string, []map[string]any, map[string]any (keys sorted by their raw
// bytes) and, through reflection, other slices and maps with string keys of those. Booleans,
// floats and nil are not supported.
func Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := encodeValue(&buf, v, 0); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeString(buf *bytes.Buffer, s string) {
	buf.WriteString(strconv.Itoa(len(s)))
	buf.WriteByte(':')
	buf.WriteString(s)
}

func encodeValue(buf *bytes.Buffer, v any, depth int) error {
	if depth > MaxDepth {
		return errors.New("bencode: nesting too deep")
	}
	switch x := v.(type) {
	case RawMessage:
		if len(x) == 0 {
			return errors.New("bencode: empty RawMessage")
		}
		buf.Write(x)
	case string:
		writeString(buf, x)
	case []byte:
		buf.WriteString(strconv.Itoa(len(x)))
		buf.WriteByte(':')
		buf.Write(x)
	case int:
		writeInt(buf, int64(x))
	case int8:
		writeInt(buf, int64(x))
	case int16:
		writeInt(buf, int64(x))
	case int32:
		writeInt(buf, int64(x))
	case int64:
		writeInt(buf, x)
	case uint:
		return writeUint(buf, uint64(x))
	case uint8:
		return writeUint(buf, uint64(x))
	case uint16:
		return writeUint(buf, uint64(x))
	case uint32:
		return writeUint(buf, uint64(x))
	case uint64:
		return writeUint(buf, x)
	case []any:
		buf.WriteByte('l')
		for _, e := range x {
			if err := encodeValue(buf, e, depth+1); err != nil {
				return err
			}
		}
		buf.WriteByte('e')
	case []string:
		buf.WriteByte('l')
		for _, e := range x {
			writeString(buf, e)
		}
		buf.WriteByte('e')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // Go string comparison is bytewise
		buf.WriteByte('d')
		for _, k := range keys {
			writeString(buf, k)
			if err := encodeValue(buf, x[k], depth+1); err != nil {
				return fmt.Errorf("key %q: %w", k, err)
			}
		}
		buf.WriteByte('e')
	default:
		return encodeReflect(buf, v, depth)
	}
	return nil
}

func encodeReflect(buf *bytes.Buffer, v any, depth int) error {
	if v == nil {
		return fmt.Errorf("%w: nil", ErrUnsupportedType)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		buf.WriteByte('l')
		for i := 0; i < rv.Len(); i++ {
			if err := encodeValue(buf, rv.Index(i).Interface(), depth+1); err != nil {
				return err
			}
		}
		buf.WriteByte('e')
		return nil
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("%w: map key %s", ErrUnsupportedType, rv.Type().Key())
		}
		m := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			m[iter.Key().String()] = iter.Value().Interface()
		}
		return encodeValue(buf, m, depth)
	case reflect.String:
		writeString(buf, rv.String())
		return nil
	}
	return fmt.Errorf("%w: %T", ErrUnsupportedType, v)
}

func writeInt(buf *bytes.Buffer, n int64) {
	buf.WriteByte('i')
	buf.WriteString(strconv.FormatInt(n, 10))
	buf.WriteByte('e')
}

func writeUint(buf *bytes.Buffer, n uint64) error {
	if n > math.MaxInt64 {
		return errors.New("bencode: unsigned integer out of range")
	}
	writeInt(buf, int64(n))
	return nil
}
