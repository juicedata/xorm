// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package convert

import (
	"database/sql"
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAsInt64Boundaries(t *testing.T) {
	maxU64 := uint64(math.MaxUint64)
	tests := []struct {
		name    string
		in      any
		want    int64
		wantErr error
	}{
		{"max int64", int64(math.MaxInt64), math.MaxInt64, nil},
		{"min int64", int64(math.MinInt64), math.MinInt64, nil},
		{"max int64 string", "9223372036854775807", math.MaxInt64, nil},
		{"min int64 bytes", []byte("-9223372036854775808"), math.MinInt64, nil},
		{"explicit plus sign", "+5", 5, nil},
		{"uint64 max wraps", maxU64, -1, nil},
		{"*uint64 max wraps", &maxU64, -1, nil},
		{"uint32 max widens", uint32(math.MaxUint32), math.MaxUint32, nil},
		{"negative float truncates toward zero", -1.9, -1, nil},
		{"overflow string", "9223372036854775808", math.MaxInt64, strconv.ErrRange},
		{"underflow bytes", []byte("-9223372036854775809"), math.MinInt64, strconv.ErrRange},
		{"leading space", " 1", 0, strconv.ErrSyntax},
		{"decimal string", "1.5", 0, strconv.ErrSyntax},
		{"empty string", "", 0, strconv.ErrSyntax},
		{"invalid NullString", &sql.NullString{}, 0, strconv.ErrSyntax},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AsInt64(tt.in)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestAsUint64Boundaries(t *testing.T) {
	maxU, maxU8, maxU16 := uint(math.MaxUint), uint8(math.MaxUint8), uint16(math.MaxUint16)
	maxU32, maxU64 := uint32(math.MaxUint32), uint64(math.MaxUint64)
	tests := []struct {
		name    string
		in      any
		want    uint64
		wantErr error
	}{
		{"*uint max", &maxU, math.MaxUint, nil},
		{"*uint8 max", &maxU8, math.MaxUint8, nil},
		{"*uint16 max", &maxU16, math.MaxUint16, nil},
		{"*uint32 max", &maxU32, math.MaxUint32, nil},
		{"*uint64 max", &maxU64, math.MaxUint64, nil},
		{"nil *uint", (*uint)(nil), 0, nil},
		{"nil *uint8", (*uint8)(nil), 0, nil},
		{"nil *uint16", (*uint16)(nil), 0, nil},
		{"nil *uint32", (*uint32)(nil), 0, nil},
		{"nil *uint64", (*uint64)(nil), 0, nil},
		{"NullUint32 max", &NullUint32{Uint32: math.MaxUint32, Valid: true}, math.MaxUint32, nil},
		{"NullUint64 max", &NullUint64{Uint64: math.MaxUint64, Valid: true}, math.MaxUint64, nil},
		{"invalid NullUint32", &NullUint32{Uint32: 7}, 0, nil},
		{"invalid NullUint64", &NullUint64{Uint64: 7}, 0, nil},
		{"nil *NullUint32", (*NullUint32)(nil), 0, nil},
		{"nil *NullUint64", (*NullUint64)(nil), 0, nil},
		{"max uint64 string", "18446744073709551615", math.MaxUint64, nil},
		{"negative int wraps", -1, math.MaxUint64, nil},
		{"min int64 wraps", int64(math.MinInt64), 1 << 63, nil},
		{"negative NullInt32 wraps", &sql.NullInt32{Int32: -1, Valid: true}, math.MaxUint64, nil},
		{"overflow string", "18446744073709551616", math.MaxUint64, strconv.ErrRange},
		{"negative bytes", []byte("-1"), 0, strconv.ErrSyntax},
		{"empty NullString", &sql.NullString{Valid: true}, 0, strconv.ErrSyntax},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AsUint64(tt.in)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestAsFloat64Boundaries(t *testing.T) {
	got, err := AsFloat64("1e309")
	assert.ErrorIs(t, err, strconv.ErrRange)
	assert.True(t, math.IsInf(got, 1))

	got, err = AsFloat64("NaN")
	assert.NoError(t, err)
	assert.True(t, math.IsNaN(got))

	for in, want := range map[any]float64{
		"-Inf":                                       math.Inf(-1),
		float32(math.MaxFloat32):                     math.MaxFloat32,
		int64(math.MinInt64):                         math.MinInt64,
		uint64(math.MaxUint64):                       math.MaxUint64,
		"4.9406564584124654e-324":                    math.SmallestNonzeroFloat64,
		"1.7976931348623157e308":                     math.MaxFloat64,
		&sql.NullFloat64{Float64: -0.5, Valid: true}: -0.5,
	} {
		got, err = AsFloat64(in)
		assert.NoError(t, err, "%T %v", in, in)
		assert.Equal(t, want, got, "%T %v", in, in)
	}
}

func TestAsBoolBoundaries(t *testing.T) {
	tests := []struct {
		in      any
		want    bool
		wantErr bool
	}{
		{int64(-1), false, false},
		{int8(math.MinInt8), false, false},
		{int32(math.MaxInt32), true, false},
		{&sql.NullInt64{Int64: -5, Valid: true}, false, false},
		{&sql.NullBool{Bool: true, Valid: true}, true, false},
		{"1", true, false},
		{"t", true, false},
		{"F", false, false},
		{[]byte("0"), false, false}, // ASCII '0', not 0x00
		{[]byte{0x01, 0xff}, true, false},
		{[]byte{0x02}, false, true},
		{"yes", false, true},
		{"", false, true},
		{uint8(1), false, true}, // unsigned ints are not supported
		{nil, false, true},
	}
	for _, tt := range tests {
		got, err := AsBool(tt.in)
		if tt.wantErr {
			assert.Error(t, err, "%T %v", tt.in, tt.in)
			continue
		}
		assert.NoError(t, err, "%T %v", tt.in, tt.in)
		assert.Equal(t, tt.want, got, "%T %v", tt.in, tt.in)
	}
}

func TestNullUintBoundaries(t *testing.T) {
	var u64 NullUint64
	assert.NoError(t, u64.Scan(int64(-1)))
	assert.True(t, u64.Valid)
	assert.Equal(t, uint64(math.MaxUint64), u64.Uint64)
	assert.Error(t, u64.Scan("-1"))
	assert.NoError(t, u64.Scan(nil))
	assert.False(t, u64.Valid)
	assert.Zero(t, u64.Uint64)

	var u32 NullUint32
	assert.NoError(t, u32.Scan(uint64(math.MaxUint32)))
	v, err := u32.Value()
	assert.NoError(t, err)
	assert.Equal(t, int64(math.MaxUint32), v)
	// values above MaxUint32 are truncated to the low 32 bits
	assert.NoError(t, u32.Scan(uint64(1<<32+7)))
	assert.Equal(t, uint32(7), u32.Uint32)
	assert.Error(t, u32.Scan([]byte("4294967296x")))
	assert.NoError(t, u32.Scan(nil))
	assert.False(t, u32.Valid)
	assert.Zero(t, u32.Uint32)
}
