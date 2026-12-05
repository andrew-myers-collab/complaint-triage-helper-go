package main

// Ordered JSON values. Records keep every key in file order, and the record
// hash must match the hash that the original tool computes, so this file has
// its own small encoder that writes JSON the same way as the original.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Object is a JSON object that keeps its keys in insertion order.
// Values are nil, bool, string, json.Number, []any, or *Object.
type Object struct {
	keys []string
	vals map[string]any
}

func newObject() *Object { return &Object{vals: map[string]any{}} }

// obj builds an object from key, value pairs.
func obj(pairs ...any) *Object {
	o := newObject()
	for i := 0; i+1 < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}

// Get returns the value for key and whether the key exists.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.vals[key]
	return v, ok
}

// Val returns the value for key, or nil.
func (o *Object) Val(key string) any {
	v, _ := o.Get(key)
	return v
}

// Has reports whether key exists.
func (o *Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Set adds or replaces a value. A replaced key keeps its position.
func (o *Object) Set(key string, v any) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

// Keys returns the keys in order.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return o.keys
}

// Len returns the number of keys.
func (o *Object) Len() int { return len(o.Keys()) }

// without returns a shallow copy of o without key.
func (o *Object) without(key string) *Object {
	c := newObject()
	for _, k := range o.keys {
		if k != key {
			c.Set(k, o.vals[k])
		}
	}
	return c
}

// asObject returns v as an object, or an empty object.
func asObject(v any) *Object {
	if o, ok := v.(*Object); ok {
		return o
	}
	return newObject()
}

// parseJSON reads one JSON document with keys in order.
func parseJSON(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("file is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("extra data after the JSON value")
	}
	return v, nil
}

func parseValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '{' {
			o := newObject()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				o.Set(kt.(string), v)
			}
			_, err := dec.Token()
			return o, err
		}
		list := []any{}
		for dec.More() {
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		_, err := dec.Token()
		return list, err
	default:
		return t, nil
	}
}

// encOpts selects the output style of the original tool:
// indented records (non-ASCII kept), indented findings (ASCII only),
// and the compact sorted form that the record hash uses.
type encOpts struct {
	indent bool
	ascii  bool
	sorted bool
}

var (
	recordStyle  = encOpts{indent: true}
	findingStyle = encOpts{indent: true, ascii: true}
	hashStyle    = encOpts{ascii: true, sorted: true}
)

func encode(v any, o encOpts) string {
	var b strings.Builder
	writeValue(&b, v, o, 0)
	return b.String()
}

func writeValue(b *strings.Builder, v any, o encOpts, level int) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(t))
	case int:
		b.WriteString(strconv.Itoa(t))
	case json.Number:
		b.WriteString(pyNumber(t))
	case string:
		writeString(b, t, o.ascii)
	case []any:
		if len(t) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, item := range t {
			sep(b, o, i, level+1)
			writeValue(b, item, o, level+1)
		}
		closeIndent(b, o, level)
		b.WriteByte(']')
	case *Object:
		if t.Len() == 0 {
			b.WriteString("{}")
			return
		}
		keys := append([]string(nil), t.keys...)
		if o.sorted {
			sort.Strings(keys)
		}
		b.WriteByte('{')
		for i, k := range keys {
			sep(b, o, i, level+1)
			writeString(b, k, o.ascii)
			if o.indent {
				b.WriteString(": ")
			} else {
				b.WriteByte(':')
			}
			writeValue(b, t.vals[k], o, level+1)
		}
		closeIndent(b, o, level)
		b.WriteByte('}')
	default:
		writeString(b, fmt.Sprint(t), o.ascii)
	}
}

func sep(b *strings.Builder, o encOpts, i, level int) {
	if i > 0 {
		b.WriteByte(',')
	}
	if o.indent {
		b.WriteByte('\n')
		b.WriteString(strings.Repeat("  ", level))
	}
}

func closeIndent(b *strings.Builder, o encOpts, level int) {
	if o.indent {
		b.WriteByte('\n')
		b.WriteString(strings.Repeat("  ", level))
	}
}

func writeString(b *strings.Builder, s string, ascii bool) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			switch {
			case r < 0x20:
				fmt.Fprintf(b, `\u%04x`, r)
			case ascii && r > 0x7e:
				if r > 0xffff {
					hi, lo := surrogates(r)
					fmt.Fprintf(b, `\u%04x\u%04x`, hi, lo)
				} else {
					fmt.Fprintf(b, `\u%04x`, r)
				}
			default:
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

func surrogates(r rune) (rune, rune) {
	r -= 0x10000
	return 0xd800 + (r>>10)&0x3ff, 0xdc00 + r&0x3ff
}

// pyNumber writes a JSON number the way the original re-writes it:
// integers in plain form, other numbers as the shortest float form.
func pyNumber(n json.Number) string {
	s := string(n)
	if !strings.ContainsAny(s, ".eE") {
		if i, ok := new(big.Int).SetString(s, 10); ok {
			return i.String()
		}
		return s
	}
	f, _ := strconv.ParseFloat(s, 64)
	return pyFloat(f)
}

func pyFloat(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case math.IsNaN(f):
		return "NaN"
	}
	e := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	if exp < -4 || exp >= 16 {
		return e
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// pyStr gives the text form that the original shows for a value.
func pyStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case json.Number:
		return pyNumber(t)
	case []any:
		parts := make([]string, len(t))
		for i, item := range t {
			parts[i] = pyRepr(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Object:
		parts := make([]string, 0, t.Len())
		for _, k := range t.keys {
			parts = append(parts, pyRepr(k)+": "+pyRepr(t.vals[k]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

func pyRepr(v any) string {
	s, ok := v.(string)
	if !ok {
		return pyStr(v)
	}
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = `"`
	}
	r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`, q, `\`+q)
	return q + r.Replace(s) + q
}

// truthy follows the truth rules of the original for JSON values.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		return err != nil || f != 0
	case []any:
		return len(t) > 0
	case *Object:
		return t.Len() > 0
	}
	return true
}

// pyLen counts the items of a list, object, or string.
func pyLen(v any) int {
	switch t := v.(type) {
	case []any:
		return len(t)
	case *Object:
		return t.Len()
	case string:
		return utf8.RuneCountInString(t)
	}
	return 0
}

// pyStrip removes white space at both ends, with the same set of
// white space characters as the original.
func pyStrip(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
	})
}
