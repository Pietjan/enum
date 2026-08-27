package enum_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/pietjan/enum"
)

type Color struct{ enum.Member[Color, string] }

var (
	Colors = enum.New[Color]()
	Red    = Colors.Add("red")
	Green  = Colors.Add("green")
	Blue   = Colors.Add("blue")
)

type Priority struct{ enum.Member[Priority, int] }

var (
	Priorities = enum.New[Priority]()
	Low        = Priorities.Add(1)
	High       = Priorities.Add(2)
)

// Unregistered is embedded correctly but enum.New is never called for it.
type Unregistered struct {
	enum.Member[Unregistered, string]
}

func TestComparableAndSwitch(t *testing.T) {
	c, err := Colors.Parse("green")
	if err != nil {
		t.Fatal(err)
	}
	if c != Green {
		t.Fatalf("Parse(green) = %v, want Green", c)
	}
	switch c {
	case Red, Blue:
		t.Fatalf("switch matched wrong member: %v", c)
	case Green:
	default:
		t.Fatalf("switch matched no member: %v", c)
	}
	if _, ok := map[Color]int{Red: 1}[Red]; !ok {
		t.Fatal("member not usable as map key")
	}
}

func TestAccessors(t *testing.T) {
	if got := Red.Get(); got != "red" {
		t.Fatalf("Get() = %q, want red", got)
	}
	if got := High.String(); got != "2" {
		t.Fatalf("String() = %q, want 2", got)
	}
	if got := Colors.Len(); got != 3 {
		t.Fatalf("Len() = %d, want 3", got)
	}
	if got := Colors.Values(); !slices.Equal(got, []string{"red", "green", "blue"}) {
		t.Fatalf("Values() = %v", got)
	}
	if got := Colors.Members(); !slices.Equal(got, []Color{Red, Green, Blue}) {
		t.Fatalf("Members() = %v", got)
	}
	if !Colors.Contains("blue") || Colors.Contains("mauve") {
		t.Fatal("Contains misreported membership")
	}
}

func TestParse(t *testing.T) {
	if _, err := Colors.Parse("mauve"); !errors.Is(err, enum.ErrNotMember) {
		t.Fatalf("Parse(mauve) err = %v, want ErrNotMember", err)
	}
	m, err := Priorities.ParseText("2")
	if err != nil || m != High {
		t.Fatalf("ParseText(2) = %v, %v; want High", m, err)
	}
	if _, err := Priorities.ParseText("9"); !errors.Is(err, enum.ErrNotMember) {
		t.Fatalf("ParseText(9) err = %v, want ErrNotMember", err)
	}
}

func TestMap(t *testing.T) {
	got := Colors.Map(func(c Color) string { return "#" + c.Get() })
	if !slices.Equal(got, []string{"#red", "#green", "#blue"}) {
		t.Fatalf("Map() = %v", got)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	type payload struct {
		Color    Color    `json:"color"`
		Priority Priority `json:"priority"`
	}
	data, err := json.Marshal(payload{Color: Blue, Priority: High})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), `{"color":"blue","priority":"2"}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}

	var back payload
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Color != Blue || back.Priority != High {
		t.Fatalf("round trip = %+v", back)
	}

	if err := json.Unmarshal([]byte(`{"color":"mauve"}`), &back); !errors.Is(err, enum.ErrNotMember) {
		t.Fatalf("Unmarshal(mauve) err = %v, want ErrNotMember", err)
	}
}

func TestMarshalZeroValue(t *testing.T) {
	var c Color
	if _, err := json.Marshal(c); !errors.Is(err, enum.ErrNotMember) {
		t.Fatalf("marshal of zero member err = %v, want ErrNotMember", err)
	}
}

func TestValuer(t *testing.T) {
	v, err := Red.Value()
	if err != nil {
		t.Fatal(err)
	}
	if v != "red" {
		t.Fatalf("Value() = %v (%T), want red", v, v)
	}

	pv, err := High.Value()
	if err != nil {
		t.Fatal(err)
	}
	if pv != int64(2) {
		t.Fatalf("Value() = %v (%T), want int64(2)", pv, pv)
	}

	var zero Color
	if _, err := zero.Value(); !errors.Is(err, enum.ErrNotMember) {
		t.Fatalf("zero Value() err = %v, want ErrNotMember", err)
	}
}

func TestScanner(t *testing.T) {
	var c Color
	for _, src := range []any{"green", []byte("green")} {
		c = Color{}
		if err := c.Scan(src); err != nil {
			t.Fatalf("Scan(%T) failed: %v", src, err)
		}
		if c != Green {
			t.Fatalf("Scan(%T) = %v, want Green", src, c)
		}
	}

	var p Priority
	for _, src := range []any{int64(2), 2, float64(2), "2", []byte("2")} {
		p = Priority{}
		if err := p.Scan(src); err != nil {
			t.Fatalf("Scan(%T) failed: %v", src, err)
		}
		if p != High {
			t.Fatalf("Scan(%T) = %v, want High", src, p)
		}
	}

	if err := c.Scan("mauve"); !errors.Is(err, enum.ErrNotMember) {
		t.Fatalf("Scan(mauve) err = %v, want ErrNotMember", err)
	}
	if err := c.Scan(nil); err == nil {
		t.Fatal("Scan(nil) should fail")
	}
}

func TestSQLNull(t *testing.T) {
	var n sql.Null[Color]
	if err := n.Scan("red"); err != nil {
		t.Fatal(err)
	}
	if !n.Valid || n.V != Red {
		t.Fatalf("Null scan = %+v", n)
	}

	if err := n.Scan(nil); err != nil {
		t.Fatal(err)
	}
	if n.Valid {
		t.Fatal("Null scan of NULL should clear Valid")
	}

	n = sql.Null[Color]{V: Blue, Valid: true}
	v, err := n.Value()
	if err != nil {
		t.Fatal(err)
	}
	if v != "blue" {
		t.Fatalf("Null Value() = %v (%T), want blue", v, v)
	}
}

func TestUnregisteredEnum(t *testing.T) {
	var u Unregistered
	if err := u.Scan("x"); err == nil {
		t.Fatal("Scan on unregistered enum should fail")
	}
	if _, err := u.MarshalText(); err == nil {
		t.Fatal("MarshalText on unregistered enum should fail")
	}
}

func TestDuplicatePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Add of duplicate value should panic")
		}
	}()
	Colors.Add("red")
}

func TestDoubleNewPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("second New for same type should panic")
		}
	}()
	enum.New[Color]()
}
