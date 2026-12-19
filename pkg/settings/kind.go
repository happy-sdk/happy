// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package settings

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/happy-sdk/happy/pkg/vars"
)

type Kind uint8

const (
	KindSettings = Kind(vars.KindInterface)
	KindCustom   = Kind(vars.KindByteSlice)

	KindInvalid     = Kind(vars.KindInvalid)
	KindBool        = Kind(vars.KindBool)
	KindInt         = Kind(vars.KindInt)
	KindUint        = Kind(vars.KindUint)
	KindString      = Kind(vars.KindString)
	KindDuration    = Kind(vars.KindDuration)
	KindStringSlice = Kind(vars.KindSlice)
)

// Kinds of structured values. They live far above the range borrowed from
// vars.Kind so they can never collide with it.
const (
	// KindList is a list of values, scalars or objects.
	KindList Kind = 0xF0
	// KindObject is an object: named fields in a stable order.
	KindObject Kind = 0xF1
)

// String returns the kind name.
func (k Kind) String() string {
	switch k {
	case KindCustom:
		return "custom"
	case KindSettings:
		return "settings"
	case KindList:
		return "list"
	case KindObject:
		return "object"
	}
	return vars.Kind(k).String()
}

// String represents a setting type based on a string.
type String string

// MarshalSetting converts the String setting to a byte slice for storage or transmission.
func (s *String) MarshalSetting() ([]byte, error) {
	// Simply cast the String to a byte slice.
	return []byte(*s), nil
}

// UnmarshalSetting updates the String setting from a byte slice, typically read from storage or received in a message.
func (s *String) UnmarshalSetting(data []byte) error {
	// Directly convert the byte slice to String.
	*s = String(data)
	return nil
}

// Stringer implementation for String type
func (s String) String() string {
	return string(s)
}

// SettingKind returns the kind of setting
func (s String) SettingKind() Kind {
	return KindString
}

// Bool represents a setting type based on a boolean.
type Bool bool

// MarshalSetting converts the Bool setting to a byte slice, representing "true" or "false".
func (b Bool) MarshalSetting() ([]byte, error) {
	return []byte(b.String()), nil
}

// UnmarshalSetting updates the Bool setting from a byte slice, interpreting it as "true" or "false".
func (b *Bool) UnmarshalSetting(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	// Parse the byte slice as a boolean and store it in Bool.
	val, err := strconv.ParseBool(string(data))
	if err != nil {
		return err
	}
	*b = Bool(val)
	return nil
}

// String returns the Bool value as a string.
func (b Bool) String() string {
	return strconv.FormatBool(bool(b))
}

// SettingKind returns the kind of the Bool setting.
func (b Bool) SettingKind() Kind {
	return KindBool
}

// Int represents a setting type based on an integer.
type Int int

// MarshalSetting converts the Int setting to a byte slice for storage or transmission.
func (i Int) MarshalSetting() ([]byte, error) {
	// Convert Int to a string and then to a byte slice.
	return []byte(i.String()), nil
}

// String returns the Int value as a string.
func (i Int) String() string {
	return strconv.Itoa(int(i))
}

// SettingKind returns the kind of the Int setting.
func (i Int) SettingKind() Kind {
	return KindInt
}

// UnmarshalSetting updates the Int setting from a byte slice, interpreting it as an integer.
func (i *Int) UnmarshalSetting(data []byte) error {
	if len(data) == 0 {
		*i = 0
		return nil
	}
	// Convert the byte slice to a string, then parse it as an integer.
	val, err := strconv.Atoi(string(data))
	if err != nil {
		return err
	}
	*i = Int(val)
	return nil
}

// Uint represents a setting type based on an unsigned integer.
type Uint uint

// MarshalSetting converts the Uint setting to a byte slice for storage or transmission.
func (u Uint) MarshalSetting() ([]byte, error) {
	// Convert Uint to a string and then to a byte slice.
	return []byte(u.String()), nil
}

// SettingKind returns the kind of the Uint setting.
func (u Uint) SettingKind() Kind {
	return KindUint
}

// UnmarshalSetting updates the Uint setting from a byte slice, interpreting it as an unsigned integer.
func (u *Uint) UnmarshalSetting(data []byte) error {
	str := string(data)
	if str == "" {
		return nil
	}
	// Convert the byte slice to a string, then parse it as an unsigned integer.
	val, err := strconv.ParseUint(str, 10, 64)
	if err != nil {
		return err
	}
	*u = Uint(val)
	return nil
}

// String returns the Uint value as a string.
func (u Uint) String() string {
	return fmt.Sprint(uint(u))
}

type Duration time.Duration

// String returns the Duration value as a string.
func (d Duration) String() string {
	return time.Duration(d).String()
}

// MarshalSetting encodes the Duration setting as bytes.
func (d Duration) MarshalSetting() ([]byte, error) {
	return []byte(d.String()), nil
}

// UnmarshalSetting decodes the Duration setting from bytes.
func (d *Duration) UnmarshalSetting(data []byte) error {
	if len(data) == 0 {
		*d = 0
		return nil
	}
	val, err := time.ParseDuration(string(data))
	if err != nil {
		return err
	}
	*d = Duration(val)
	return nil
}

// SettingKind returns the kind of the Duration setting.
func (d Duration) SettingKind() Kind {
	return KindDuration
}

type StringSlice []string

// String returns the StringSlice value as a string.
func (ss StringSlice) String() string {
	return strings.Join(ss, "\x1f") // Unit Separator
}

// MarshalSetting encodes the StringSlice setting as bytes.
func (ss StringSlice) MarshalSetting() ([]byte, error) {
	return []byte(ss.String()), nil
}

// UnmarshalSetting decodes the StringSlice setting from bytes.
func (ss *StringSlice) UnmarshalSetting(data []byte) error {
	if len(data) == 0 {
		*ss = StringSlice{}
		return nil
	}
	*ss = strings.Split(string(data), "\x1f")
	return nil
}

// SettingKind returns the kind of the StringSlice setting.
func (ss StringSlice) SettingKind() Kind {
	return KindStringSlice
}
