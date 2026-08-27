# enum

Type-safe enums for Go that work front to back. Inspired by
[orsinium-labs/enum](https://github.com/orsinium-labs/enum), rebuilt for
modern Go: members are plain comparable values (`==`, `switch`, map keys)
that also implement `fmt.Stringer`, `encoding.TextMarshaler` /
`TextUnmarshaler` and `database/sql`'s `sql.Scanner` / `driver.Valuer` —
so one enum type flows from the database through your domain layer out to
JSON and back, with validation at every boundary.

Requires Go 1.27+.

## Usage

Declare an enum by embedding `enum.Member` in a struct, passing the type
itself as the first type argument:

```go
type Color struct{ enum.Member[Color, string] }

var (
    Colors = enum.New[Color]()
    Red    = Colors.Add("red")
    Green  = Colors.Add("green")
    Blue   = Colors.Add("blue")
)
```

That's all the boilerplate there is. The embedding promotes every method
onto `Color`:

```go
// Plain Go value semantics.
var c Color = Red
switch c {
case Red, Green, Blue:
}

// JSON (via TextMarshaler): {"color":"red"}
json.Marshal(struct{ Color Color `json:"color"` }{Red})

// Database, both directions — invalid values are rejected on Scan,
// uninitialized zero values are rejected on Value.
db.Exec(`INSERT INTO items (color) VALUES ($1)`, Red)
row.Scan(&c)

// Nullable columns.
var n sql.Null[Color]
row.Scan(&n)

// Lookups.
c, err := Colors.Parse("red")        // by underlying value
c, err = Colors.ParseText("red")     // by text form
ok := Colors.Contains("mauve")       // false
Colors.Members()                     // [Red Green Blue]
Colors.Values()                      // [red green blue]
hex := Colors.Map(func(c Color) string { return "#" + c.Get() })
```

Non-string underlying types work too; the text form is `fmt.Sprint` of the
value, and `Scan` accepts the driver's native type (`int64`, `float64`,
`string`, `[]byte`):

```go
type Priority struct{ enum.Member[Priority, int] }

var (
    Priorities = enum.New[Priority]()
    Low        = Priorities.Add(1)
    High       = Priorities.Add(2)
)
```

Failed lookups, scans and unmarshals all wrap `enum.ErrNotMember`, so
`errors.Is` works at any layer.

## Rules

- Register members with `Add` during package initialization only; enums are
  immutable and safe for concurrent use afterwards.
- The zero value of an enum type is invalid (unless you registered the zero
  value of `T`): marshaling or storing it returns an error, so an
  uninitialized member can't silently reach the database.
- `New` panics if called twice for the same type; `Add` panics on
  duplicate values. Both are init-time programmer errors.
