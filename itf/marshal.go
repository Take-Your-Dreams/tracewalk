package itf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
)

// maxSmallInt bounds plain-number rendering: integers with |n| <= 2^53 are
// emitted as JSON numbers, larger ones as {"#bigint":"..."}.
var maxSmallInt = new(big.Int).Lsh(big.NewInt(1), 53)

// Marshal renders v as ITF JSON. Parsing the result yields a value equal
// to v (see Equal): small integers are plain numbers, large ones
// {"#bigint":"..."}, sets {"#set":[...]}, tuples {"#tup":[...]}, maps
// {"#map":[[k,v],...]}, variants {"tag":...,"value":...} and records as
// plain objects.
func Marshal(v Value) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// Encode through a manual writer so record keys stay sorted and the
	// output is deterministic.
	if err := writeValue(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeValue(buf *bytes.Buffer, v Value) error {
	switch val := v.(type) {
	case nil:
		buf.WriteString("null")
		return nil
	case Bool:
		if val {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
		return nil
	case String:
		b, err := json.Marshal(string(val))
		if err != nil {
			return err
		}
		buf.Write(b)
		return nil
	case Int:
		n := val.V
		if n == nil {
			n = big.NewInt(0)
		}
		if new(big.Int).Abs(n).Cmp(maxSmallInt) <= 0 {
			buf.WriteString(n.String())
		} else {
			fmt.Fprintf(buf, `{"#bigint":%s}`, quote(n.String()))
		}
		return nil
	case List:
		buf.WriteByte('[')
		for i, e := range val {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeValue(buf, e); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
		return nil
	case Tuple:
		buf.WriteString(`{"#tup":[`)
		for i, e := range val {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeValue(buf, e); err != nil {
				return err
			}
		}
		buf.WriteString(`]}`)
		return nil
	case Set:
		buf.WriteString(`{"#set":[`)
		for i, e := range val {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeValue(buf, e); err != nil {
				return err
			}
		}
		buf.WriteString(`]}`)
		return nil
	case Map:
		buf.WriteString(`{"#map":[`)
		for i, e := range val {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.WriteByte('[')
			if err := writeValue(buf, e.Key); err != nil {
				return err
			}
			buf.WriteByte(',')
			if err := writeValue(buf, e.Value); err != nil {
				return err
			}
			buf.WriteByte(']')
		}
		buf.WriteString(`]}`)
		return nil
	case Record:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.WriteString(quote(k))
			buf.WriteByte(':')
			if err := writeValue(buf, val[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
		return nil
	case Variant:
		buf.WriteString(`{"tag":`)
		buf.WriteString(quote(val.Tag))
		buf.WriteString(`,"value":`)
		if val.Value == nil {
			buf.WriteString("null")
		} else if err := writeValue(buf, val.Value); err != nil {
			return err
		}
		buf.WriteByte('}')
		return nil
	case Unserializable:
		fmt.Fprintf(buf, `{"#unserializable":%s}`, quote(string(val)))
		return nil
	default:
		return fmt.Errorf("itf: cannot marshal value of type %T", v)
	}
}

func quote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}
