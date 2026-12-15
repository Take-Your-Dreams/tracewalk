package itf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"sort"
	"strings"
)

// names of the per-state fields Quint adds with --mbt.
const (
	fieldActionTaken = "mbt::actionTaken"
	fieldNondetPicks = "mbt::nondetPicks"
	fieldStateMeta   = "#meta"
)

// Trace is a parsed ITF trace.
type Trace struct {
	// Meta is the raw top-level "#meta" object, when present.
	Meta map[string]any
	// Vars lists the model variables of the trace, in file order and
	// without duplicates. The --mbt metadata fields are not included.
	Vars []string
	// Params is the top-level "params" list, when present.
	Params []string
	// Loop is the top-level "loop" index, when present.
	Loop *int
	// States are the trace states in file order.
	States []State
}

// State is one state of a trace.
type State struct {
	// Index comes from the state's "#meta":{"index":N} when present,
	// otherwise it is the state's position in the file.
	Index int
	// Values holds the model variable values of this state. The --mbt
	// metadata fields, when present, are lifted into Action and Picks
	// and do not appear here.
	Values map[string]Value
	// Action is the "mbt::actionTaken" value of this state, when the
	// trace carries --mbt metadata.
	Action string
	// HasAction reports whether Action came from the trace.
	HasAction bool
	// Picks holds the decoded "mbt::nondetPicks" record of this state,
	// when the trace carries --mbt metadata. Quint wraps each pick in a
	// Some/None variant; the variants are kept as-is.
	Picks map[string]Value
}

// HasMBT reports whether at least one state carries an
// "mbt::actionTaken" field.
func (t *Trace) HasMBT() bool {
	if t == nil {
		return false
	}
	for _, s := range t.States {
		if s.HasAction {
			return true
		}
	}
	return false
}

// Parse reads an ITF trace from r. Integers are decoded with math/big.Int
// (never float64), and trailing data after the trace is rejected. Every
// error names the state index and variable (or nested path) it concerns.
func Parse(r io.Reader) (*Trace, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("itf: invalid JSON: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("itf: trailing data after trace")
		}
		return nil, fmt.Errorf("itf: invalid JSON: %w", err)
	}
	return decodeTrace(raw)
}

// ParseBytes parses an ITF trace from b.
func ParseBytes(b []byte) (*Trace, error) {
	return Parse(bytes.NewReader(b))
}

// decodeTrace validates and converts the generic decoded JSON document.
func decodeTrace(raw any) (*Trace, error) {
	root, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("itf: trace must be a JSON object")
	}
	rawVars, present := root["vars"]
	if !present {
		return nil, fmt.Errorf("itf: missing \"vars\"")
	}
	varList, ok := rawVars.([]any)
	if !ok {
		return nil, fmt.Errorf("itf: \"vars\" must be an array of strings")
	}
	vars := make([]string, 0, len(varList))
	seen := map[string]bool{}
	for i, item := range varList {
		name, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("itf: vars entry %d is not a string", i)
		}
		if name == fieldActionTaken || name == fieldNondetPicks {
			continue
		}
		if !seen[name] {
			seen[name] = true
			vars = append(vars, name)
		}
	}
	rawStates, present := root["states"]
	if !present {
		return nil, fmt.Errorf("itf: missing \"states\"")
	}
	stateList, ok := rawStates.([]any)
	if !ok {
		return nil, fmt.Errorf("itf: \"states\" must be an array")
	}
	if len(stateList) == 0 {
		return nil, fmt.Errorf("itf: \"states\" must not be empty")
	}
	tr := &Trace{Vars: vars}
	if metaRaw, ok := root[fieldStateMeta]; ok {
		if metaMap, ok := metaRaw.(map[string]any); ok {
			tr.Meta = metaMap
		}
	}
	if paramsRaw, ok := root["params"]; ok {
		paramsList, ok := paramsRaw.([]any)
		if !ok {
			return nil, fmt.Errorf("itf: \"params\" must be an array of strings")
		}
		for i, item := range paramsList {
			name, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("itf: params entry %d is not a string", i)
			}
			tr.Params = append(tr.Params, name)
		}
	}
	if loopRaw, ok := root["loop"]; ok {
		switch lv := loopRaw.(type) {
		case json.Number:
			n, err := lv.Int64()
			if err != nil {
				return nil, fmt.Errorf("itf: \"loop\" is not an integer: %v", lv)
			}
			idx := int(n)
			tr.Loop = &idx
		case nil:
		default:
			return nil, fmt.Errorf("itf: \"loop\" must be an integer")
		}
	}
	for i, item := range stateList {
		st := State{Index: i, Values: map[string]Value{}}
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("itf: state %d: not an object", i)
		}
		if metaRaw, ok := obj[fieldStateMeta]; ok {
			if metaMap, ok := metaRaw.(map[string]any); ok {
				if idxRaw, ok := metaMap["index"]; ok {
					num, ok := idxRaw.(json.Number)
					if !ok {
						return nil, fmt.Errorf("itf: state %d: \"#meta.index\" is not a number", i)
					}
					n, err := num.Int64()
					if err != nil {
						return nil, fmt.Errorf("itf: state %d: \"#meta.index\" is not an integer: %v", i, num)
					}
					st.Index = int(n)
				}
			}
		}
		// Decode MBT metadata first so it stays out of Values.
		if actionRaw, ok := obj[fieldActionTaken]; ok {
			action, ok := actionRaw.(string)
			if !ok {
				return nil, fmt.Errorf("itf: state %d: %q is not a string", i, fieldActionTaken)
			}
			st.Action = action
			st.HasAction = true
		}
		if picksRaw, ok := obj[fieldNondetPicks]; ok && picksRaw != nil {
			picksVal, err := decodeValue(picksRaw, fmt.Sprintf("state %d: %s", i, fieldNondetPicks))
			if err != nil {
				return nil, err
			}
			rec, ok := picksVal.(Record)
			if !ok {
				return nil, fmt.Errorf("itf: state %d: %s is not a record", i, fieldNondetPicks)
			}
			st.Picks = map[string]Value(rec)
		}
		for _, name := range vars {
			rawVal, ok := obj[name]
			if !ok {
				return nil, fmt.Errorf("itf: state %d: missing variable %q", i, name)
			}
			v, err := decodeValue(rawVal, fmt.Sprintf("state %d: %s", i, name))
			if err != nil {
				return nil, err
			}
			st.Values[name] = v
		}
		tr.States = append(tr.States, st)
	}
	return tr, nil
}

// decodeValue converts a generic decoded JSON value into a Value. path
// names the location for error messages.
func decodeValue(raw any, path string) (Value, error) {
	switch v := raw.(type) {
	case nil:
		return Unserializable("null"), nil
	case bool:
		return Bool(v), nil
	case string:
		return String(v), nil
	case json.Number:
		return decodeNumber(v, path)
	case []any:
		elems := make(List, len(v))
		for i, item := range v {
			elem, err := decodeValue(item, fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, err
			}
			elems[i] = elem
		}
		return elems, nil
	case map[string]any:
		return decodeObject(v, path)
	default:
		return nil, fmt.Errorf("itf: %s: unsupported JSON value %T", path, raw)
	}
}

// decodeNumber renders a JSON number as an Int without ever going through
// float64: only plain integer literals are accepted.
func decodeNumber(num json.Number, path string) (Value, error) {
	s := num.String()
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, fmt.Errorf("itf: %s: %q is not an integer", path, s)
	}
	return Int{V: n}, nil
}

// decodeObject handles the object forms: the #-prefixed ITF forms, the
// {tag,value} variant, and plain records.
func decodeObject(obj map[string]any, path string) (Value, error) {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	hashKeys := make([]string, 0, len(keys))
	for _, k := range keys {
		if strings.HasPrefix(k, "#") {
			hashKeys = append(hashKeys, k)
		}
	}
	if len(hashKeys) > 0 {
		if len(obj) != 1 {
			return nil, fmt.Errorf("itf: %s: object with %q must have exactly one key", path, hashKeys[0])
		}
		key := hashKeys[0]
		payload := obj[key]
		switch key {
		case "#bigint":
			s, ok := payload.(string)
			if !ok {
				return nil, fmt.Errorf("itf: %s: \"#bigint\" value is not a string", path)
			}
			n, ok := new(big.Int).SetString(s, 10)
			if !ok {
				return nil, fmt.Errorf("itf: %s: malformed \"#bigint\" %q", path, s)
			}
			return Int{V: n}, nil
		case "#set":
			elems, err := decodeArray(payload, path+"#set")
			if err != nil {
				return nil, err
			}
			return Set(elems), nil
		case "#tup":
			elems, err := decodeArray(payload, path+"#tup")
			if err != nil {
				return nil, err
			}
			return Tuple(elems), nil
		case "#map":
			pairs, ok := payload.([]any)
			if !ok {
				return nil, fmt.Errorf("itf: %s: \"#map\" value is not an array", path)
			}
			entries := make(Map, len(pairs))
			for i, item := range pairs {
				pair, ok := item.([]any)
				if !ok || len(pair) != 2 {
					return nil, fmt.Errorf("itf: %s: \"#map\" entry %d is not a [key, value] pair", path, i)
				}
				k, err := decodeValue(pair[0], fmt.Sprintf("%s#map[%d].key", path, i))
				if err != nil {
					return nil, err
				}
				v, err := decodeValue(pair[1], fmt.Sprintf("%s#map[%d].value", path, i))
				if err != nil {
					return nil, err
				}
				entries[i] = MapEntry{Key: k, Value: v}
			}
			return entries, nil
		case "#unserializable":
			s, ok := payload.(string)
			if !ok {
				return nil, fmt.Errorf("itf: %s: \"#unserializable\" value is not a string", path)
			}
			return Unserializable(s), nil
		default:
			return nil, fmt.Errorf("itf: %s: unknown ITF key %q", path, key)
		}
	}
	// Variant: exactly {tag, value}.
	if tagRaw, hasTag := obj["tag"]; hasTag {
		if valRaw, hasValue := obj["value"]; hasValue && len(obj) == 2 {
			tag, ok := tagRaw.(string)
			if !ok {
				return nil, fmt.Errorf("itf: %s: variant \"tag\" is not a string", path)
			}
			inner, err := decodeValue(valRaw, path+".value")
			if err != nil {
				return nil, err
			}
			return Variant{Tag: tag, Value: inner}, nil
		}
	}
	rec := make(Record, len(obj))
	for _, k := range keys {
		v, err := decodeValue(obj[k], path+"."+k)
		if err != nil {
			return nil, err
		}
		rec[k] = v
	}
	return rec, nil
}

// decodeArray decodes a JSON array payload (for #set/#tup) into values.
func decodeArray(raw any, path string) ([]Value, error) {
	arr, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("itf: %s: value is not an array", path)
	}
	elems := make([]Value, len(arr))
	for i, item := range arr {
		elem, err := decodeValue(item, fmt.Sprintf("%s[%d]", path, i))
		if err != nil {
			return nil, err
		}
		elems[i] = elem
	}
	return elems, nil
}
