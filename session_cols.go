// Copyright 2017 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"database/sql"
	"reflect"
	"strings"
	"time"

	"xorm.io/xorm/schemas"
)

func setColumnInt(bean any, col *schemas.Column, t int64) {
	v, err := col.ValueOf(bean)
	if err != nil {
		return
	}
	if v.CanSet() {
		switch v.Type().Kind() {
		case reflect.Int, reflect.Int64, reflect.Int32:
			v.SetInt(t)
		case reflect.Uint, reflect.Uint64, reflect.Uint32:
			v.SetUint(uint64(t))
		}
	}
}

func setColumnTime(bean any, col *schemas.Column, t time.Time) {
	v, err := col.ValueOf(bean)
	if err != nil {
		return
	}
	if v.CanSet() {
		switch v.Type().Kind() {
		case reflect.Struct:
			if schemas.TimeType.ConvertibleTo(v.Type()) {
				v.Set(reflect.ValueOf(t).Convert(v.Type()))
				return
			}
			setNullTime(*v, t)
		case reflect.Int, reflect.Int64, reflect.Int32:
			v.SetInt(t.Unix())
		case reflect.Uint, reflect.Uint64, reflect.Uint32:
			v.SetUint(uint64(t.Unix()))
		}
	}
}

// setNullTime updates just the nullable timestamp, preserving other wrapper fields.
func setNullTime(v reflect.Value, t time.Time) {
	nt := sql.NullTime{Time: t, Valid: true}
	value := reflect.ValueOf(nt)
	if value.CanConvert(v.Type()) {
		v.Set(value.Convert(v.Type()))
		return
	}
	f, ok := v.Type().FieldByName("NullTime")
	if !ok || !f.Anonymous {
		return
	}
	field, err := v.FieldByIndexErr(f.Index)
	if err != nil || !field.CanSet() {
		return
	}
	switch f.Type {
	case value.Type():
		field.Set(value)
	case reflect.TypeOf(&nt):
		if field.IsNil() {
			field.Set(reflect.ValueOf(&nt))
		} else {
			field.Elem().Set(value)
		}
	}
}

func getFlagForColumn(m map[string]bool, col *schemas.Column) bool {
	if len(m) == 0 {
		return false
	}

	n := len(col.Name)

	for mk := range m {
		if len(mk) != n {
			continue
		}
		if strings.EqualFold(mk, col.Name) {
			return true
		}
	}

	return false
}

// Incr provides a query string like "count = count + 1"
func (session *Session) Incr(column string, arg ...any) *Session {
	session.statement.Incr(column, arg...)
	return session
}

// Decr provides a query string like "count = count - 1"
func (session *Session) Decr(column string, arg ...any) *Session {
	session.statement.Decr(column, arg...)
	return session
}

// SetExpr provides a query string like "column = {expression}"
func (session *Session) SetExpr(column string, expression any) *Session {
	session.statement.SetExpr(column, expression)
	return session
}

// Select provides some columns to special
func (session *Session) Select(str string) *Session {
	session.statement.Select(str)
	return session
}

// Cols provides some columns to special. For Update only these columns are
// written, even if they are zero values. Names that match no column are
// silently ignored, unless EngineOptions.StrictCols is enabled and the
// statement is an Update or a struct Insert.
func (session *Session) Cols(columns ...string) *Session {
	session.statement.Cols(columns...)
	return session
}

// AllCols ask all columns
func (session *Session) AllCols() *Session {
	session.statement.AllCols()
	return session
}

// MustCols specify some columns must use even if they are empty
func (session *Session) MustCols(columns ...string) *Session {
	session.statement.MustCols(columns...)
	return session
}

// UseBool automatically retrieve condition according struct, but
// if struct has bool field, it will ignore them. So use UseBool
// to tell system to do not ignore them.
// If no parameters, it will use all the bool field of struct, or
// it will use parameters's columns
func (session *Session) UseBool(columns ...string) *Session {
	session.statement.UseBool(columns...)
	return session
}

// Distinct use for distinct columns. Caution: when you are using cache,
// distinct will not be cached because cache system need id,
// but distinct will not provide id
func (session *Session) Distinct(columns ...string) *Session {
	session.statement.Distinct(columns...)
	return session
}

// Omit Only not use the parameters as select or update columns
func (session *Session) Omit(columns ...string) *Session {
	session.statement.Omit(columns...)
	return session
}

// Nullable Set null when column is zero-value and nullable for update
func (session *Session) Nullable(columns ...string) *Session {
	session.statement.Nullable(columns...)
	return session
}

// NoAutoTime means do not automatically give created field and updated field
// the current time on the current session temporarily. Without it a column
// tagged "updated" is always written by Update.
func (session *Session) NoAutoTime() *Session {
	session.statement.UseAutoTime = false
	return session
}
