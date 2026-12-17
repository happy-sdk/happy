// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

// Package vars provides the API to parse variables from various input
// formats/kinds to common key value pair. Or key value pair sets to Variable collections.
package vars

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var (
	EmptyVariable = Variable{ro: true}
	EmptyValue    = Value{}
	NilValue      = Value{
		kind: KindInvalid,
		str:  "nil",
	}
)

var (
	Error       = errors.New("vars")
	ErrReadOnly = errors.New("vars.readonly")

	// Key errors
	ErrKey                      = errors.New("key error")
	ErrKeyPrefix                = fmt.Errorf("%w: key can not start with [0-9]", ErrKey)
	ErrKeyIsEmpty               = fmt.Errorf("%w: key was empty string", ErrKey)
	ErrKeyHasIllegalChar        = fmt.Errorf("%w: key has illegal characters", ErrKey)
	ErrKeyHasIllegalStarterByte = fmt.Errorf("%w: key has illegal starter byte", ErrKey)
	ErrKeyHasControlChar        = fmt.Errorf("%w: key contains some of unicode control character(s)", ErrKey)
	ErrKeyNotValidUTF8          = fmt.Errorf("%w: provided key was not valid UTF-8 string", ErrKey)
	ErrKeyHasNonPrintChar       = fmt.Errorf("%w: key contains some of non print character(s)", ErrKey)
	ErrKeyOutOfRange            = fmt.Errorf("%w: key contained utf8 character out of allowed range", ErrKey)

	// Value errors
	ErrValue        = errors.New("value error")
	ErrValueInvalid = fmt.Errorf("%w: invalid value", ErrValue)
	ErrValueConv    = fmt.Errorf("%w: failed to convert value", ErrValue)
	// Parser errors

	// ErrRange indicates that a value is out of range for the target type.
	ErrRange = fmt.Errorf("%w: value out of range", ErrValue)
	// ErrSyntax indicates that a value does not have the right syntax for the target type.
	ErrSyntax = fmt.Errorf("%w: invalid syntax", ErrValue)
)

// KindOf returns kind for provided  value.
func KindOf(in any) (kind Kind) {
	_, kind = underlyingValueOf(in, false)
	return
}

// New parses key and value into Variable.
// Error is returned when parsing of key or value fails.
func New(name string, val any, ro bool) (Variable, error) {
	name, err := parseKey(name)
	if err != nil {
		return EmptyVariable, err
	}
	v, err := NewValue(val)
	return Variable{
		name: name,
		val:  v,
		ro:   ro,
	}, err
}

func String(key string, val string) Variable {
	return Variable{
		name: key,
		val: Value{
			raw: val,
			str: val,
		},
	}
}

func StringValue(val string) Value {
	return Value{
		raw: val,
		str: val,
	}
}

func NewAs(name string, val any, ro bool, kind Kind) (Variable, error) {
	v, err := NewValueAs(val, kind)
	if err != nil {
		return EmptyVariable, err
	}
	return New(name, v, ro)
}

func EmptyNamedVariable(name string) (Variable, error) {
	v := EmptyVariable
	name, err := parseKey(name)
	if err != nil {
		return EmptyVariable, err
	}
	v.name = name
	return v, nil
}

// ParseVariableFromString parses variable from single key=val pair and returns a Variable
// if parsing is successful. EmptyVariable and error is returned when parsing fails.
func ParseVariableFromString(kv string) (Variable, error) {
	if len(kv) == 0 {
		return EmptyVariable, ErrKey
	}
	k, v, _ := stringsCut(kv, '=')

	key, err := parseKey(k)
	if err != nil {
		return EmptyVariable, fmt.Errorf("%w: failed to parse variable key", err)
	}

	return New(key, normalizeValue(v), false)
}

// NewValue parses provided val into Value
// Error is returned if parsing fails.
func NewValue(val any) (Value, error) {

	if vv, ok := val.(Value); ok {
		if vv.kind == KindInvalid {
			return EmptyValue, fmt.Errorf("%w: %#v", ErrValueInvalid, val)
		}
		return vv, nil
	}

	if vv, ok := val.(Variable); ok {
		if vv.Kind() == KindInvalid {
			return EmptyValue, fmt.Errorf("%w: variable value %#v", ErrValueInvalid, val)
		}
		return vv.val, nil
	}
	p := getParser()
	defer p.free()

	kind, err := p.parseValue(val)
	v := Value{
		raw:      p.val,
		kind:     kind,
		str:      string(p.buf),
		isCustom: p.isCustom,
	}
	return v, err
}

func NewValueAs(val any, kind Kind) (Value, error) {
	if ss, ok := val.([]string); ok {
		// A []string has no builtin parser: join it with the unit separator,
		// the same form settings.StringSlice uses.
		if kind != KindSlice && kind != KindString {
			return EmptyValue, fmt.Errorf("%w: %v to %s", ErrValueConv, ss, kind.String())
		}
		str := strings.Join(ss, "\x1f")
		return Value{raw: str, kind: kind, str: str}, nil
	}
	p := getParser()
	akind, err := p.parseValue(val)
	if err != nil {
		p.free()
		return EmptyValue, err
	}
	if kind == akind {
		defer p.free()
		return Value{
			raw:      p.val,
			kind:     kind,
			str:      string(p.buf),
			isCustom: p.isCustom,
		}, nil
	}

	str := string(p.buf)
	p.free()

	if v, ok, err := convertNumber(val, kind); ok {
		return v, err
	}
	if v, err := convert(val, akind, kind); err == nil {
		return v, nil
	}

	return ParseValueAs(str, kind)
}

// convertNumber converts a builtin numeric val to kind through its canonical
// text, so the result carries its string form and the same range checks as
// ParseValueAs. ok is false when val is not a builtin numeric type.
func convertNumber(val any, to Kind) (v Value, ok bool, err error) {
	var text string
	var f float64
	isFloat := false
	switch n := val.(type) {
	case int:
		text = strconv.FormatInt(int64(n), 10)
	case int8:
		text = strconv.FormatInt(int64(n), 10)
	case int16:
		text = strconv.FormatInt(int64(n), 10)
	case int32:
		text = strconv.FormatInt(int64(n), 10)
	case int64:
		text = strconv.FormatInt(n, 10)
	case uint:
		text = strconv.FormatUint(uint64(n), 10)
	case uint8:
		text = strconv.FormatUint(uint64(n), 10)
	case uint16:
		text = strconv.FormatUint(uint64(n), 10)
	case uint32:
		text = strconv.FormatUint(uint64(n), 10)
	case uint64:
		text = strconv.FormatUint(n, 10)
	case uintptr:
		text = strconv.FormatUint(uint64(n), 10)
	case float32:
		f, isFloat = float64(n), true
		text = strconv.FormatFloat(f, 'g', -1, 32)
	case float64:
		f, isFloat = n, true
		text = strconv.FormatFloat(f, 'g', -1, 64)
	default:
		return EmptyValue, false, nil
	}
	if isFloat {
		switch to {
		case KindInt, KindInt8, KindInt16, KindInt32, KindInt64,
			KindUint, KindUint8, KindUint16, KindUint32, KindUint64, KindUintptr:
			if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
				return EmptyValue, true, fmt.Errorf("%w: can not convert %s to %s", ErrRange, text, to.String())
			}
			text = strconv.FormatFloat(f, 'f', -1, 64)
		}
	}
	v, err = ParseValueAs(text, to)
	return v, true, err
}

func convert(raw any, from, to Kind) (Value, error) {
	p := getParser()
	defer p.free()

	if v, ok, err := convertNumber(raw, to); ok {
		return v, err
	} else if from == KindBool {
		// Custom kinds wrapping bool (e.g. a named bool type) are converted
		// to their canonical int64 form (1/0) and routed through
		// convertInt64, mirroring the int64/uint64/float64 branches above.
		// This is the proper typed path for bool->numeric conversion; it
		// must not be confused with parsing the literal text "true"/"false"
		// out of an arbitrary KindString value, which is not a valid numeric
		// conversion and is rejected by parseInt/parseUint/parseFloat.
		underlying, _ := underlyingValueOf(raw, true)
		if b, ok := underlying.(bool); ok {
			var i int64
			if b {
				i = 1
			}
			if to != KindString {
				return ParseValueAs(strconv.FormatInt(i, 10), to)
			}
		}
	} else if to == KindDuration && from == KindString {
		val, ok := raw.(string)
		if ok {
			v := Value{}
			v.kind = KindDuration
			d, err := time.ParseDuration(val)
			if err != nil {
				return EmptyValue, err
			}
			v.str = val
			v.raw = d
			return v, nil
		}
	}

	return EmptyValue, fmt.Errorf("%w: %v to %s", ErrValueConv, raw, to.String())
}

func ParseValueAs(val string, kind Kind) (Value, error) {
	if kind == KindString {
		return Value{
			kind: KindString,
			str:  val,
			raw:  val,
		}, nil
	}
	var str string
	var err error
	var raw any
	switch kind {
	case KindBool:
		raw, str, err = parseBool(val)
	case KindFloat32:
		var rawd float64
		rawd, str, err = parseFloat(val, 32)
		raw = float32(rawd)
	case KindFloat64:
		raw, str, err = parseFloat(val, 64)
	case KindComplex64:
		raw, str, err = parseComplex64(val)
	case KindComplex128:
		raw, str, err = parseComplex128(val)
	case KindInt, KindInt8, KindInt16, KindInt32, KindInt64:
		raw, str, err = parseInts(val, kind)
	case KindUint, KindUint8, KindUint16, KindUint32, KindUint64:
		raw, str, err = parseUints(val, kind)
	case KindUintptr:
		var rawd uint64
		rawd, str, err = parseUint(val, 10, 64)
		raw = uintptr(rawd)
	case KindDuration:
		var d time.Duration
		d, err = time.ParseDuration(val)
		raw, str = d, val
	case KindSlice:
		raw, str = val, val
	default:
		err = fmt.Errorf("%w: can not create kind value %s from %s", ErrValue, kind.String(), val)
	}

	if err != nil {
		err = fmt.Errorf("%w: can not parse %s as %s", err, val, kind.String())
		kind = KindInvalid
	}

	return Value{
		raw:  raw,
		kind: kind,
		str:  str,
	}, err
}

// ParseVariableAs parses variable and returns parser error for given kind
// if parsing to requested kind fails.
func ParseVariableAs(key, val string, ro bool, kind Kind) (Variable, error) {
	v, err := ParseValueAs(val, kind)
	if err != nil {
		return EmptyVariable, err
	}
	return New(key, v, ro)
}

func AsVariable[VAR VariableIface[VAL], VAL ValueIface](in Variable) VAR {
	var v VariableIface[VAL] = GenericVariable[VAL]{
		ro:   in.ReadOnly(),
		name: in.Name(),
		val:  in.Value(),
	}
	return v.(VAR)
}

func ValueOf(val any) Value {
	v, _ := NewValue(val)
	return v
}

// ParseMapFromBytes parses []bytes to string, creates []string by new line
// and calls ParseMapFromSlice.
func ParseMapFromBytes(b []byte) (*Map, error) {
	slice := stringsSplit(string(b[0:]), '\n')
	return ParseMapFromSlice(slice)
}

// ParseMapFromSlice parses variables from any []"key=val" slice and
// returns *Map.
func ParseMapFromSlice(kv []string) (*Map, error) {
	vars := new(Map)

	if len(kv) == 0 {
		return vars, nil
	}

	for _, v := range kv {
		// allow empty lines
		if len(v) == 0 {
			continue
		}
		vv, err := ParseVariableFromString(v)
		if err != nil {
			return nil, err
		}
		if err := vars.Store(vv.Name(), vv.Value()); err != nil {
			return nil, err
		}
	}
	return vars, nil
}

func ParseMapFromGoMap(m map[string]string) (*Map, error) {
	mm := new(Map)

	if m == nil {
		return mm, nil
	}

	for k, v := range m {
		if err := mm.Store(k, v); err != nil {
			return nil, err
		}
	}

	return mm, nil
}

func errorf(format string, a ...any) error {
	return fmt.Errorf(format, a...)
}
