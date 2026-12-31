package query

import (
	"fmt"
	"strings"
	"time"
)

// dateLayouts are the forms of a date value: a year, a month, a day, and an
// hour.
var dateLayouts = []struct {
	layout string
	next   func(time.Time) time.Time
}{
	{"2006", func(t time.Time) time.Time { return t.AddDate(1, 0, 0) }},
	{"2006-01", func(t time.Time) time.Time { return t.AddDate(0, 1, 0) }},
	{"2006-01-02", func(t time.Time) time.Time { return t.AddDate(0, 0, 1) }},
	{"2006-01-02T15", func(t time.Time) time.Time { return t.Add(time.Hour) }},
}

// ParseDate reads a date value of a KindDate field: the period of a year,
// a month, a day, or an hour (UTC). It returns the start of the period and
// the start of the next period, in Unix seconds.
func ParseDate(s string) (lo, hi int64, ok bool) {
	for _, l := range dateLayouts {
		if len(s) != len(l.layout) {
			continue
		}
		t, err := time.Parse(l.layout, s)
		if err != nil {
			continue
		}
		return t.Unix(), l.next(t).Unix(), true
	}
	return 0, 0, false
}

func dateValue(t token, _ FieldInfo, op Op, text string) (Value, error) {
	bad := func() (Value, error) {
		return Value{}, &Error{
			Pos: t.pos,
			Msg: fmt.Sprintf(
				"%q is not a date like 2019, 2019-06, 2019-06-15 or 2019-06-15T08",
				text,
			),
		}
	}
	if lo, hi, ok := strings.Cut(text, ".."); ok {
		a, _, okA := ParseDate(lo)
		_, b, okB := ParseDate(hi)
		if !okA || !okB || op != OpHas || b <= a {
			return bad()
		}
		return Value{Text: text, Num: int(a), Hi: int(b), Range: true}, nil
	}
	a, b, ok := ParseDate(text)
	if !ok {
		return bad()
	}
	return Value{Text: text, Num: int(a), Hi: int(b)}, nil
}

// DateMatch reports whether the time n (Unix seconds) meets the term of a
// KindDate field. A single value is a period: ">=2019-06" is from the start
// of June, ">2019-06" is from the start of July, "<=2019-06" is to the end
// of June, and "2019-06" is the month.
func DateMatch(n int64, t *Term) bool {
	lo, hi := int64(t.Value.Num), int64(t.Value.Hi)
	if t.Value.Range {
		return n >= lo && n < hi
	}
	switch t.Op {
	case OpHas, OpEq:
		return n >= lo && n < hi
	case OpNe:
		return n < lo || n >= hi
	case OpLt:
		return n < lo
	case OpLe:
		return n < hi
	case OpGt:
		return n >= hi
	case OpGe:
		return n >= lo
	}
	return false
}
