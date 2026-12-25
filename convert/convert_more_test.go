// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package convert

import (
	"database/sql"
	"errors"
	"math/big"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestAsInt64Kinds(t *testing.T) {
	i8, i16, i32, i64, i := int8(1), int16(2), int32(3), int64(4), 5
	u, u8, u16, u32, u64 := uint(6), uint8(7), uint16(8), uint32(9), uint64(10)
	type myInt int
	type myUint uint
	type myFloat float64
	type myStr string
	tests := []struct {
		in   any
		want int64
	}{
		{int8(1), 1}, {int16(2), 2}, {int32(3), 3}, {int64(4), 4}, {5, 5},
		{uint(6), 6}, {uint8(7), 7}, {uint16(8), 8}, {uint32(9), 9}, {uint64(10), 10},
		{&i8, 1}, {&i16, 2}, {&i32, 3}, {&i64, 4}, {&i, 5},
		{&u, 6}, {&u8, 7}, {&u16, 8}, {&u32, 9}, {&u64, 10},
		{[]byte("11"), 11}, {"12", 12},
		{&sql.NullString{String: "13", Valid: true}, 13},
		{&sql.NullInt32{Int32: 14, Valid: true}, 14},
		{&sql.NullInt64{Int64: 15, Valid: true}, 15},
		{myInt(16), 16}, {myUint(17), 17}, {myFloat(18.9), 18}, {myStr("19"), 19},
		{float64(20.5), 20}, {float32(21), 21},
	}
	for _, tt := range tests {
		got, err := AsInt64(tt.in)
		assert.NoError(t, err, "%T", tt.in)
		assert.Equal(t, tt.want, got, "%T", tt.in)
	}

	// nil pointers are zero
	for _, in := range []any{
		(*int)(nil), (*int8)(nil), (*int16)(nil), (*int32)(nil), (*int64)(nil),
		(*uint)(nil), (*uint8)(nil), (*uint16)(nil), (*uint32)(nil), (*uint64)(nil),
	} {
		got, err := AsInt64(in)
		assert.NoError(t, err, "%T", in)
		assert.Equal(t, int64(0), got)
	}

	for _, in := range []any{"abc", []byte("x"), struct{}{}, true, nil} {
		_, err := AsInt64(in)
		assert.Error(t, err, "%T", in)
	}
}

func TestAsUint64Kinds(t *testing.T) {
	type myInt int
	type myUint uint
	type myFloat float64
	type myStr string
	for _, in := range []any{
		int8(3), int16(3), int32(3), int64(3), 3, uint(3), uint8(3), uint16(3), uint32(3), uint64(3),
		[]byte("3"), "3", &sql.NullString{String: "3", Valid: true},
		&sql.NullInt32{Int32: 3, Valid: true}, &sql.NullInt64{Int64: 3, Valid: true},
		myInt(3), myUint(3), myFloat(3), myStr("3"), float32(3),
	} {
		got, err := AsUint64(in)
		assert.NoError(t, err, "%T", in)
		assert.Equal(t, uint64(3), got, "%T", in)
	}
	for _, in := range []any{"-1", "abc", struct{}{}, nil} {
		_, err := AsUint64(in)
		assert.Error(t, err, "%T", in)
	}
}

func TestAsFloat64Kinds(t *testing.T) {
	type myInt int
	type myUint uint
	type myFloat float32
	type myStr string
	for _, in := range []any{
		int8(2), int16(2), int32(2), int64(2), 2, uint(2), uint8(2), uint16(2), uint32(2), uint64(2),
		[]byte("2"), "2", float64(2), float32(2),
		&sql.NullString{String: "2", Valid: true},
		&sql.NullInt32{Int32: 2, Valid: true}, &sql.NullInt64{Int64: 2, Valid: true},
		&sql.NullFloat64{Float64: 2, Valid: true},
		myInt(2), myUint(2), myFloat(2), myStr("2"),
	} {
		got, err := AsFloat64(in)
		assert.NoError(t, err, "%T", in)
		assert.Equal(t, 2.0, got, "%T", in)
	}
	for _, in := range []any{"abc", struct{}{}, nil} {
		_, err := AsFloat64(in)
		assert.Error(t, err, "%T", in)
	}
}

func TestAsBigFloatKinds(t *testing.T) {
	type myInt int
	type myUint uint
	type myFloat float64
	type myStr string
	for _, in := range []any{
		int8(2), int16(2), int32(2), int64(2), 2, uint(2), uint8(2), uint16(2), uint32(2), uint64(2),
		[]byte("2"), "2", float64(2), float32(2),
		&sql.NullString{String: "2", Valid: true},
		&sql.NullInt32{Int32: 2, Valid: true}, &sql.NullInt64{Int64: 2, Valid: true},
		myInt(2), myUint(2), myFloat(2), myStr("2"),
	} {
		got, err := AsBigFloat(in)
		assert.NoError(t, err, "%T", in)
		assert.Equal(t, 0, got.Cmp(big.NewFloat(2)), "%T", in)
	}
	for _, in := range []any{&sql.NullString{}, &sql.NullInt32{}, &sql.NullInt64{}} {
		got, err := AsBigFloat(in)
		assert.NoError(t, err)
		assert.Nil(t, got)
	}
	_, err := AsBigFloat(struct{}{})
	assert.Error(t, err)
}

func TestAsStringAndBytes(t *testing.T) {
	type myInt int
	assert.Equal(t, "a", AsString("a"))
	assert.Equal(t, "b", AsString([]byte("b")))
	assert.Equal(t, "c", AsString(&sql.NullString{String: "c"}))
	assert.Equal(t, "5", AsString(&sql.NullInt32{Int32: 5}))
	assert.Equal(t, "6", AsString(&sql.NullInt64{Int64: 6}))
	assert.Equal(t, "-7", AsString(-7))
	assert.Equal(t, "8", AsString(uint8(8)))
	assert.Equal(t, "1.5", AsString(1.5))
	assert.Equal(t, "2.5", AsString(float32(2.5)))
	assert.Equal(t, "true", AsString(true))
	assert.Equal(t, "9", AsString(myInt(9)))
	assert.Equal(t, "{1}", AsString(struct{ A int }{1}))

	b, ok := AsBytes([]byte("x"))
	assert.True(t, ok)
	assert.Equal(t, []byte("x"), b)
	b, ok = AsBytes(&sql.NullString{String: "y", Valid: true})
	assert.True(t, ok)
	assert.Equal(t, []byte("y"), b)
	b, ok = AsBytes(&sql.NullString{})
	assert.True(t, ok)
	assert.Nil(t, b)
	raw := sql.RawBytes("z")
	b, ok = AsBytes(&raw)
	assert.True(t, ok)
	assert.Equal(t, []byte("z"), b)
	for in, want := range map[any]string{-3: "-3", uint(4): "4", float32(1.5): "1.5", 2.5: "2.5", true: "true", "s": "s"} {
		b, ok = AsBytes(in)
		assert.True(t, ok, "%T", in)
		assert.Equal(t, want, string(b))
	}
	_, ok = AsBytes(struct{}{})
	assert.False(t, ok)
}

func TestInterface2Interface(t *testing.T) {
	loc := time.FixedZone("x", 3600)
	i64, i8 := int64(5), int8(6)
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	raw := sql.RawBytes("abc")
	emptyRaw := sql.RawBytes{}
	var driverTime any = now

	v, err := Interface2Interface(loc, nil)
	assert.NoError(t, err)
	assert.Nil(t, v)
	for in, want := range map[any]any{
		new(any): nil, &driverTime: now,
		&i64: int64(5), &i8: int8(6),
		&sql.NullString{String: "s"}:           "s",
		&sql.NullInt32{Int32: 7}:               int32(7),
		&sql.NullInt64{Int64: 8}:               int64(8),
		&sql.NullFloat64{Float64: 1.5}:         1.5,
		&sql.NullBool{Bool: true, Valid: true}: true,
		&sql.NullTime{Time: now, Valid: true}:  now.In(loc),
	} {
		v, err = Interface2Interface(loc, in)
		assert.NoError(t, err, "%T", in)
		assert.Equal(t, want, v, "%T", in)
	}
	v, err = Interface2Interface(loc, &sql.NullBool{})
	assert.NoError(t, err)
	assert.Nil(t, v)
	v, err = Interface2Interface(loc, &sql.NullTime{})
	assert.NoError(t, err)
	assert.Nil(t, v)

	v, err = Interface2Interface(loc, &raw)
	assert.NoError(t, err)
	assert.Equal(t, []byte("abc"), v)
	// the copy is independent of the driver buffer
	raw[0] = 'X'
	assert.Equal(t, []byte("abc"), v)
	v, err = Interface2Interface(loc, &emptyRaw)
	assert.NoError(t, err)
	assert.Nil(t, v)

	_, err = Interface2Interface(loc, 12)
	assert.Error(t, err)
}

func TestEmptyScannerAndConvertHelpers(t *testing.T) {
	assert.NoError(t, EmptyScanner{}.Scan("anything"))

	assert.Nil(t, cloneBytes(nil))
	src := []byte("ab")
	c := cloneBytes(src)
	src[0] = 'x'
	assert.Equal(t, []byte("ab"), c)

	numErr := &strconv.NumError{Func: "f", Num: "x", Err: strconv.ErrSyntax}
	assert.Equal(t, strconv.ErrSyntax, strconvErr(numErr))
	other := errors.New("other")
	assert.Equal(t, other, strconvErr(other))
}

func TestAsTimeKinds(t *testing.T) {
	db := time.UTC
	ui := time.FixedZone("ui", 8*3600)
	want := time.Date(2024, 1, 2, 3, 4, 5, 0, db).In(ui)

	check := func(in any) {
		t.Helper()
		got, err := AsTime(in, db, ui)
		assert.NoError(t, err, "%T", in)
		if assert.NotNil(t, got, "%T", in) {
			assert.True(t, want.Equal(*got), "%T: %v", in, got)
		}
	}
	check("2024-01-02 03:04:05")
	check([]byte("2024-01-02 03:04:05"))
	check(&sql.NullString{String: "2024-01-02 03:04:05", Valid: true})
	check(time.Date(2024, 1, 2, 3, 4, 5, 0, db))
	tm := time.Date(2024, 1, 2, 3, 4, 5, 0, db)
	check(&tm)
	check(&sql.NullTime{Time: tm, Valid: true})
	// a time in a different zone keeps its wall clock in the db location
	other := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("o", 3600))
	got, err := AsTime(other, db, ui)
	assert.NoError(t, err)
	assert.True(t, want.Equal(*got))

	// unix timestamps
	ts := time.Unix(1700000000, 0).In(ui)
	for _, in := range []any{1700000000, int64(1700000000), &sql.NullInt64{Int64: 1700000000, Valid: true}} {
		got, err = AsTime(in, db, ui)
		assert.NoError(t, err, "%T", in)
		assert.True(t, ts.Equal(*got))
	}

	// zero values
	for _, in := range []any{
		0, int64(0), &sql.NullInt64{Valid: true}, time.Time{}, &time.Time{},
		&sql.NullTime{Time: time.Time{}, Valid: true}, "0000-00-00 00:00:00",
	} {
		got, err = AsTime(in, db, ui)
		assert.NoError(t, err, "%T", in)
		assert.True(t, got.IsZero(), "%T", in)
	}

	// nulls
	for _, in := range []any{&sql.NullString{}, &sql.NullTime{}, []uint8(nil)} {
		got, err = AsTime(in, db, ui)
		assert.NoError(t, err, "%T", in)
		assert.Nil(t, got)
	}

	_, err = AsTime(struct{}{}, db, ui)
	assert.Error(t, err)
	_, err = AsTime("garbage", db, ui)
	assert.Error(t, err)
}

func TestString2TimeLayouts(t *testing.T) {
	utc := time.UTC
	ui := time.FixedZone("ui", 3600)
	cases := map[string]time.Time{
		"2024-01-02 03:04:05":           time.Date(2024, 1, 2, 3, 4, 5, 0, utc),
		"2024-01-02T03:04:05Z":          time.Date(2024, 1, 2, 3, 4, 5, 0, utc),
		"2024-01-02T03:04:05+01:00":     time.Date(2024, 1, 2, 2, 4, 5, 0, utc),
		"2024-01-02T03:04:05.123Z":      time.Date(2024, 1, 2, 3, 4, 5, 123000000, utc),
		"2024-01-02T03:04:05.123+01:00": time.Date(2024, 1, 2, 2, 4, 5, 123000000, utc),
		"2024-01-02 03:04:05.123456":    time.Date(2024, 1, 2, 3, 4, 5, 123456000, utc),
		"2024-01-02":                    time.Date(2024, 1, 2, 0, 0, 0, 0, utc),
		"1700000000":                    time.Unix(1700000000, 0),
	}
	for in, want := range cases {
		got, err := String2Time(in, utc, ui)
		assert.NoError(t, err, in)
		if err == nil {
			assert.True(t, want.Equal(*got), "%s: got %v want %v", in, got, want)
		}
	}

	// time only strings keep the zero year
	got, err := String2Time("03:04:05", utc, ui)
	assert.NoError(t, err)
	assert.Equal(t, 4, got.Minute())
	assert.Equal(t, 5, got.Second())

	for _, in := range []string{
		"0000-00-00 00:00:00", "0001-01-01 00:00:00", "0000-00-00T00:00:00Z", "0001-01-01T00:00:00Z",
		"0000-00-00T00:00:00+00:00", "0000-00-00T00:00:00.000Z", "0000-00-00T00:00:00.0000Z", "0000-00-00T00:00:00.000+00:00", "0001-01-01T00:00:00.000000Z", "0001-01-01T00:00:00.000+00:00",
		"0000-00-00 00:00:00.000", "0000-00-00", "0001-01-01", "0",
	} {
		got, err = String2Time(in, utc, ui)
		assert.NoError(t, err, in)
		if assert.NotNil(t, got, in) {
			assert.True(t, got.IsZero(), in)
		}
	}

	for _, in := range []string{
		"2024-13-45 99:99:99", "2024-13-45T99:99:99Z", "2024-01-02T03:04:05+0x:00",
		"2024-01-02T03:04:05.zzzZ", "2024-01-02 03:04:05.zzz", "2024-99-99", "99:99:99", "nonsense",
	} {
		_, err = String2Time(in, utc, ui)
		assert.Error(t, err, in)
	}
}

func TestAssignFastPaths(t *testing.T) {
	loc := time.UTC
	var s string
	var bs []byte
	var a any
	var i int
	var i8 int8
	var i16 int16
	var i32 int32
	var i64 int64
	var f64 float64
	var b bool
	var u8 uint8
	var u16 uint16
	var u uint
	var u64 uint64
	var tm time.Time
	var nt sql.NullTime
	var bf big.Float

	must := func(dest, src any) {
		t.Helper()
		assert.NoError(t, Assign(dest, src, loc, loc), "%T <- %T", dest, src)
	}

	must(&s, "x")
	assert.Equal(t, "x", s)
	must(&bs, "y")
	assert.Equal(t, []byte("y"), bs)
	must(&s, []byte("z"))
	assert.Equal(t, "z", s)
	must(&a, []byte("q"))
	assert.Equal(t, []byte("q"), a)
	must(&bs, []byte("w"))
	assert.Equal(t, []byte("w"), bs)

	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	must(&s, ts)
	assert.Equal(t, ts.Format(time.RFC3339Nano), s)
	must(&bs, ts)
	assert.Equal(t, []byte(ts.Format(time.RFC3339Nano)), bs)

	a = 1
	must(&a, nil)
	assert.Nil(t, a)
	bs = []byte("x")
	must(&bs, nil)
	assert.Nil(t, bs)

	// *sql.NullString
	must(&i, &sql.NullString{String: "12", Valid: true})
	assert.Equal(t, 12, i)
	must(&i64, &sql.NullString{String: "13", Valid: true})
	assert.Equal(t, int64(13), i64)
	must(&s, &sql.NullString{String: "str", Valid: true})
	assert.Equal(t, "str", s)
	must(&tm, &sql.NullString{String: "2024-01-02 03:04:05", Valid: true})
	assert.True(t, tm.Equal(ts))
	must(&nt, &sql.NullString{String: "2024-01-02 03:04:05", Valid: true})
	assert.True(t, nt.Valid && nt.Time.Equal(ts))
	must(&bf, &sql.NullString{String: "1.5", Valid: true})
	assert.Equal(t, "1.5", bf.String())
	assert.Error(t, Assign(&tm, &sql.NullString{String: "bad", Valid: true}, loc, loc))
	assert.Error(t, Assign(&nt, &sql.NullString{String: "bad", Valid: true}, loc, loc))
	// invalid null strings leave dest untouched
	i = 99
	must(&i, &sql.NullString{})
	assert.Equal(t, 99, i)

	// *sql.NullInt32 / NullInt64
	must(&i, &sql.NullInt32{Int32: 1, Valid: true})
	must(&i8, &sql.NullInt32{Int32: 2, Valid: true})
	must(&i16, &sql.NullInt32{Int32: 3, Valid: true})
	must(&i32, &sql.NullInt32{Int32: 4, Valid: true})
	must(&i64, &sql.NullInt32{Int32: 5, Valid: true})
	assert.Equal(t, []int64{1, 2, 3, 4, 5}, []int64{int64(i), int64(i8), int64(i16), int64(i32), i64})
	must(&i, &sql.NullInt64{Int64: 6, Valid: true})
	must(&i8, &sql.NullInt64{Int64: 7, Valid: true})
	must(&i16, &sql.NullInt64{Int64: 8, Valid: true})
	must(&i32, &sql.NullInt64{Int64: 9, Valid: true})
	must(&i64, &sql.NullInt64{Int64: 10, Valid: true})
	assert.Equal(t, []int64{6, 7, 8, 9, 10}, []int64{int64(i), int64(i8), int64(i16), int64(i32), i64})

	// floats, bools
	must(&i, &sql.NullFloat64{Float64: 3.9, Valid: true})
	assert.Equal(t, 3, i)
	must(&f64, &sql.NullFloat64{Float64: 3.5, Valid: true})
	assert.Equal(t, 3.5, f64)
	must(&b, &sql.NullBool{Bool: true, Valid: true})
	assert.True(t, b)

	// times
	must(&tm, &sql.NullTime{Time: ts, Valid: true})
	assert.True(t, tm.Equal(ts))
	must(&s, &sql.NullTime{Time: ts, Valid: true})
	assert.Equal(t, "2024-01-02 03:04:05", s)

	// unsigned
	must(&u8, &NullUint32{Uint32: 1, Valid: true})
	must(&u16, &NullUint32{Uint32: 2, Valid: true})
	must(&u, &NullUint32{Uint32: 3, Valid: true})
	must(&u64, &NullUint64{Uint64: 4, Valid: true})
	assert.Equal(t, []uint64{1, 2, 3, 4}, []uint64{uint64(u8), uint64(u16), uint64(u), u64})

	// generic conversions
	s = ""
	must(&s, 42)
	assert.Equal(t, "42", s)
	must(&s, 1.5)
	assert.Equal(t, "1.5", s)
	must(&s, true)
	assert.Equal(t, "true", s)
	must(&bs, 7)
	assert.Equal(t, []byte("7"), bs)
	must(&b, 1)
	assert.True(t, b)
	assert.Error(t, Assign(&b, "notbool", loc, loc))
	must(&a, 5)
	assert.Equal(t, 5, a)

	// pointer to interface source
	var src any = "deref"
	must(&s, &src)
	assert.Equal(t, "deref", s)
}

type assignScanner struct{ got any }

func (a *assignScanner) Scan(v any) error { a.got = v; return nil }

type assignConv struct{ data []byte }

func (a *assignConv) FromDB(b []byte) error { a.data = append([]byte(nil), b...); return nil }
func (a *assignConv) ToDB() ([]byte, error) { return a.data, nil }

func TestAssignReflectPaths(t *testing.T) {
	loc := time.UTC

	// Conversion via RawBytes
	raw := sql.RawBytes("payload")
	conv := &assignConv{}
	assert.NoError(t, Assign(conv, &raw, loc, loc))
	assert.Equal(t, []byte("payload"), conv.data)

	// ints, uints, floats, strings, bools through reflection
	type myInt int16
	type myUint uint32
	type myFloat float32
	type myStr string
	type myBool bool
	var mi myInt
	var mu myUint
	var mf myFloat
	var ms myStr
	var mb myBool
	assert.NoError(t, Assign(&mi, "12", loc, loc))
	assert.Equal(t, myInt(12), mi)
	assert.NoError(t, Assign(&mu, int64(13), loc, loc))
	assert.Equal(t, myUint(13), mu)
	assert.NoError(t, Assign(&mf, "1.5", loc, loc))
	assert.Equal(t, myFloat(1.5), mf)
	assert.NoError(t, Assign(&ms, 14, loc, loc))
	assert.Equal(t, myStr("14"), ms)
	assert.NoError(t, Assign(&mb, "true", loc, loc))
	assert.True(t, bool(mb))

	// conversion errors mention the types
	assert.Error(t, Assign(&mi, "x", loc, loc))
	assert.Error(t, Assign(&mu, "-1", loc, loc))
	assert.Error(t, Assign(&mf, "x", loc, loc))
	assert.Error(t, Assign(&mb, "x", loc, loc))

	// pointers are allocated
	var pi *int
	assert.NoError(t, Assign(&pi, "7", loc, loc))
	if assert.NotNil(t, pi) {
		assert.Equal(t, 7, *pi)
	}

	// scanners
	sc := &assignScanner{}
	assert.NoError(t, Assign(sc, "scan-me", loc, loc))
	assert.Equal(t, "scan-me", sc.got)

	// slices, maps and structs are decoded from JSON
	var sl []int
	assert.NoError(t, Assign(&sl, []byte("[1,2,3]"), loc, loc))
	assert.Equal(t, []int{1, 2, 3}, sl)
	var mp map[string]int
	assert.NoError(t, Assign(&mp, "{\"a\":1}", loc, loc))
	assert.Equal(t, map[string]int{"a": 1}, mp)
	var st struct{ A int }
	assert.NoError(t, Assign(&st, []byte(`{"A":4}`), loc, loc))
	assert.Equal(t, 4, st.A)
	assert.Error(t, Assign(&sl, []byte("not json"), loc, loc))
	assert.Error(t, Assign(&sl, struct{}{}, loc, loc))

	// nil source is a no-op for reflect values
	sl = []int{1}
	assert.NoError(t, AssignValue(reflect.ValueOf(&sl).Elem(), nil))
	assert.Equal(t, []int{1}, sl)

	// unsupported kinds
	var ch chan int
	assert.Error(t, Assign(&ch, 1, loc, loc))
}
