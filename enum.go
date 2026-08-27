// Package enum provides type-safe enums that work front to back: members are
// plain comparable Go values (usable in ==, switch and map keys) that also
// implement fmt.Stringer, encoding.TextMarshaler/TextUnmarshaler and
// database/sql's sql.Scanner/driver.Valuer, so the same enum type flows from
// the database through the domain layer out to JSON and back.
//
// Declare an enum by embedding Member in a struct and registering the members
// with New and Add:
//
//	type Color struct{ enum.Member[Color, string] }
//
//	var (
//		Colors = enum.New[Color]()
//		Red    = Colors.Add("red")
//		Green  = Colors.Add("green")
//		Blue   = Colors.Add("blue")
//	)
//
// Members must be registered during package initialization; enums are
// immutable and safe for concurrent use afterwards.
package enum

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
)

// ErrNotMember is wrapped by every error reporting a value that does not
// belong to the enum, so callers can match with errors.Is.
var ErrNotMember = errors.New("not a member")

// registry maps an enum type E to its *Enum[E, T], so that methods promoted
// onto members (Scan, UnmarshalText, ...) can find the set they belong to.
var registry sync.Map // reflect.Type -> *Enum[E, T]

// Member is the building block of an enum. Embed it in a struct to declare a
// new enum type, passing that type itself as the first type argument:
//
//	type Color struct{ enum.Member[Color, string] }
//
// The embedding promotes String, Get, MarshalText/UnmarshalText and
// Scan/Value onto the enum type. The zero Member is not a valid member:
// marshaling or storing it returns an error unless the zero value of T was
// explicitly registered with Add.
type Member[E any, T comparable] struct {
	value T
}

// Get returns the raw underlying value of the member.
func (m Member[E, T]) Get() T { return m.value }

// String implements fmt.Stringer. It returns the text form of the member,
// which is the underlying value formatted with fmt.Sprint.
func (m Member[E, T]) String() string { return fmt.Sprint(m.value) }

// MarshalText implements encoding.TextMarshaler, which also makes members
// marshal as strings in encoding/json. It fails if the member does not belong
// to the enum (e.g. a zero value that was never registered).
func (m Member[E, T]) MarshalText() ([]byte, error) {
	e, err := enumOf[E, T]()
	if err != nil {
		return nil, err
	}
	if _, ok := e.byValue[m.value]; !ok {
		return nil, notMember[E](m.value)
	}
	return []byte(fmt.Sprint(m.value)), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. The input must be the
// text form of a registered member.
func (m *Member[E, T]) UnmarshalText(text []byte) error {
	e, err := enumOf[E, T]()
	if err != nil {
		return err
	}
	v, ok := e.byText[string(text)]
	if !ok {
		return notMember[E](string(text))
	}
	m.value = v
	return nil
}

// Value implements driver.Valuer. It fails if the member does not belong to
// the enum, so an uninitialized member cannot silently reach the database.
func (m Member[E, T]) Value() (driver.Value, error) {
	e, err := enumOf[E, T]()
	if err != nil {
		return nil, err
	}
	if _, ok := e.byValue[m.value]; !ok {
		return nil, notMember[E](m.value)
	}
	return driver.DefaultParameterConverter.ConvertValue(m.value)
}

// Scan implements sql.Scanner. It accepts the underlying value type directly,
// or any value whose text form (string, []byte, or fmt.Sprint of numeric
// types) matches a registered member. NULL is rejected; scan nullable columns
// into sql.Null[E] instead.
func (m *Member[E, T]) Scan(src any) error {
	e, err := enumOf[E, T]()
	if err != nil {
		return err
	}
	if src == nil {
		name := typeName[E]()
		return fmt.Errorf("enum: cannot scan NULL into %s; use sql.Null[%s] for nullable columns", name, name)
	}
	if v, ok := src.(T); ok {
		if _, ok := e.byValue[v]; !ok {
			return notMember[E](v)
		}
		m.value = v
		return nil
	}
	var text string
	switch s := src.(type) {
	case string:
		text = s
	case []byte:
		text = string(s)
	default:
		text = fmt.Sprint(src)
	}
	v, ok := e.byText[text]
	if !ok {
		return notMember[E](src)
	}
	m.value = v
	return nil
}

// Enum is the set of members of enum type E with underlying value type T.
// Create one with New and populate it with Add during package initialization.
type Enum[E any, T comparable] struct {
	wrap    func(T) E
	members []E
	values  []T
	byValue map[T]E
	byText  map[string]T
}

// New registers the enum for member type E. The value type T is inferred from
// the embedded Member. New panics if called twice for the same E.
func New[E ~struct{ Member[E, T] }, T comparable]() *Enum[E, T] {
	e := &Enum[E, T]{
		wrap:    func(v T) E { return E(struct{ Member[E, T] }{Member[E, T]{value: v}}) },
		byValue: map[T]E{},
		byText:  map[string]T{},
	}
	t := reflect.TypeFor[E]()
	if _, loaded := registry.LoadOrStore(t, e); loaded {
		panic(fmt.Sprintf("enum: New[%s] called more than once", t))
	}
	return e
}

// Add registers value as a member of the enum and returns it. It panics on a
// duplicate value. Call it only during package initialization.
func (e *Enum[E, T]) Add(value T) E {
	if _, ok := e.byValue[value]; ok {
		panic(fmt.Sprintf("enum: duplicate %s value %v", typeName[E](), value))
	}
	m := e.wrap(value)
	e.members = append(e.members, m)
	e.values = append(e.values, value)
	e.byValue[value] = m
	e.byText[fmt.Sprint(value)] = value
	return m
}

// Parse returns the member with the given underlying value.
func (e *Enum[E, T]) Parse(value T) (E, error) {
	m, ok := e.byValue[value]
	if !ok {
		return m, notMember[E](value)
	}
	return m, nil
}

// ParseText returns the member with the given text form. It is the lookup
// counterpart of Member.String.
func (e *Enum[E, T]) ParseText(text string) (E, error) {
	v, ok := e.byText[text]
	if !ok {
		var zero E
		return zero, notMember[E](text)
	}
	return e.byValue[v], nil
}

// Contains reports whether value is the underlying value of a member.
func (e *Enum[E, T]) Contains(value T) bool {
	_, ok := e.byValue[value]
	return ok
}

// Members returns all members in registration order.
func (e *Enum[E, T]) Members() []E { return slices.Clone(e.members) }

// Values returns the underlying values of all members in registration order.
func (e *Enum[E, T]) Values() []T { return slices.Clone(e.values) }

// Len returns the number of members.
func (e *Enum[E, T]) Len() int { return len(e.members) }

// Map returns the result of applying f to every member, in registration order.
func (e *Enum[E, T]) Map[U any](f func(E) U) []U {
	out := make([]U, 0, len(e.members))
	for _, m := range e.members {
		out = append(out, f(m))
	}
	return out
}

func enumOf[E any, T comparable]() (*Enum[E, T], error) {
	v, ok := registry.Load(reflect.TypeFor[E]())
	if !ok {
		name := typeName[E]()
		return nil, fmt.Errorf("enum: no enum registered for %s (missing enum.New[%s]())", name, name)
	}
	e, ok := v.(*Enum[E, T])
	if !ok {
		return nil, fmt.Errorf("enum: %s registered with a different value type", typeName[E]())
	}
	return e, nil
}

func typeName[E any]() string {
	if t := reflect.TypeFor[E](); t.Name() != "" {
		return t.Name()
	}
	return reflect.TypeFor[E]().String()
}

func notMember[E any](v any) error {
	return fmt.Errorf("enum: %v is %w of %s", v, ErrNotMember, typeName[E]())
}
