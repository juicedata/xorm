// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package statements

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"math/big"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"xorm.io/xorm/schemas"
)

var errTestValuer = errors.New("valuer failed")

type valueReceiverValuer struct {
	Data string
	Err  error
}

func (v valueReceiverValuer) Value() (driver.Value, error) {
	if v.Err != nil {
		return nil, v.Err
	}
	return "value:" + v.Data, nil
}

type pointerReceiverValuer struct {
	Data string
	Null bool
	Err  error
}

func (v *pointerReceiverValuer) Value() (driver.Value, error) {
	if v.Err != nil {
		return nil, v.Err
	}
	if v.Null {
		return nil, nil
	}
	return "pointer:" + v.Data, nil
}

// conversionValuer implements both convert.Conversion and driver.Valuer
type conversionValuer struct {
	Data string
}

func (c *conversionValuer) FromDB(data []byte) error {
	c.Data = string(data)
	return nil
}

func (c *conversionValuer) ToDB() ([]byte, error) {
	return []byte("conversion:" + c.Data), nil
}

func (c *conversionValuer) Value() (driver.Value, error) {
	return nil, errTestValuer
}

// The following types are convertible to specially handled types, which take
// precedence over driver.Valuer.
type (
	timeValuer      time.Time
	nullFloatValuer sql.NullFloat64
	bigFloatValuer  big.Float
)

func (*timeValuer) Value() (driver.Value, error)      { return nil, errTestValuer }
func (*nullFloatValuer) Value() (driver.Value, error) { return nil, errTestValuer }
func (*bigFloatValuer) Value() (driver.Value, error)  { return nil, errTestValuer }

type relatedStruct struct {
	ID   int64 `xorm:"pk"`
	Name string
}

func TestValue2InterfaceStructValuer(t *testing.T) {
	type bean struct {
		ValueVal   valueReceiverValuer
		ValuePtr   *valueReceiverValuer
		PointerVal pointerReceiverValuer
		PointerPtr *pointerReceiverValuer
	}

	s := newTypedStatement(t, schemas.SQLITE)
	col := &schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Varchar}}

	// convert every field the same way as inserting or updating a bean pointer
	convertField := func(b *bean, field string) (any, error) {
		return s.Value2Interface(col, reflect.ValueOf(b).Elem().FieldByName(field))
	}

	t.Run("values", func(t *testing.T) {
		b := &bean{
			ValueVal:   valueReceiverValuer{Data: "a"},
			ValuePtr:   &valueReceiverValuer{Data: "b"},
			PointerVal: pointerReceiverValuer{Data: "c"},
			PointerPtr: &pointerReceiverValuer{Data: "d"},
		}
		for field, expected := range map[string]string{
			"ValueVal":   "value:a",
			"ValuePtr":   "value:b",
			"PointerVal": "pointer:c",
			"PointerPtr": "pointer:d",
		} {
			v, err := convertField(b, field)
			assert.NoError(t, err, field)
			assert.Equal(t, expected, v, field)
		}
	})

	t.Run("non-addressable", func(t *testing.T) {
		v, err := s.Value2Interface(col, reflect.ValueOf(valueReceiverValuer{Data: "a"}))
		assert.NoError(t, err)
		assert.Equal(t, "value:a", v)

		v, err = s.Value2Interface(col, reflect.ValueOf(&pointerReceiverValuer{Data: "b"}))
		assert.NoError(t, err)
		assert.Equal(t, "pointer:b", v)
	})

	t.Run("nil pointers", func(t *testing.T) {
		for _, field := range []string{"ValuePtr", "PointerPtr"} {
			v, err := convertField(&bean{}, field)
			assert.NoError(t, err, field)
			assert.Nil(t, v, field)
		}
	})

	t.Run("nil results", func(t *testing.T) {
		b := &bean{
			PointerVal: pointerReceiverValuer{Null: true},
			PointerPtr: &pointerReceiverValuer{Null: true},
		}
		for _, field := range []string{"PointerVal", "PointerPtr"} {
			v, err := convertField(b, field)
			assert.NoError(t, err, field)
			assert.Nil(t, v, field)
		}
	})

	t.Run("errors", func(t *testing.T) {
		b := &bean{
			ValueVal:   valueReceiverValuer{Err: errTestValuer},
			ValuePtr:   &valueReceiverValuer{Err: errTestValuer},
			PointerVal: pointerReceiverValuer{Err: errTestValuer},
			PointerPtr: &pointerReceiverValuer{Err: errTestValuer},
		}
		for _, field := range []string{"ValueVal", "ValuePtr", "PointerVal", "PointerPtr"} {
			v, err := convertField(b, field)
			assert.ErrorIs(t, err, errTestValuer, field)
			assert.Nil(t, v, field)
		}
	})
}

func TestValue2InterfaceStructValuerPrecedence(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tm := timeValuer(now)

	varchar := &schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Varchar}}
	text := &schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Text}, IsJSON: true}
	datetime := &schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.DateTime}}

	expectedTime, err := s.Value2Interface(datetime, reflect.ValueOf(now))
	assert.NoError(t, err)

	for _, tt := range []struct {
		name     string
		col      *schemas.Column
		ptr      any
		expected any
	}{
		{"conversion", varchar, &conversionValuer{Data: "a"}, "conversion:a"},
		{"time", datetime, &tm, expectedTime},
		{"null float", varchar, &nullFloatValuer{Float64: 1.5, Valid: true}, 1.5},
		{"big float", varchar, (*bigFloatValuer)(big.NewFloat(2.5)), "2.5"},
		{"json", text, &pointerReceiverValuer{Data: "a"}, `{"Data":"a","Null":false,"Err":null}`},
		{"null string", varchar, &sql.NullString{String: "a", Valid: true}, "a"},
		{"related struct", varchar, &relatedStruct{ID: 7}, int64(7)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			v, err := s.Value2Interface(tt.col, reflect.ValueOf(tt.ptr))
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, v)

			// an addressable struct value
			v, err = s.Value2Interface(tt.col, reflect.ValueOf(tt.ptr).Elem())
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, v)
		})
	}
}
