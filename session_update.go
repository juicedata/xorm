// Copyright 2016 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"errors"
	"fmt"
	"reflect"

	"xorm.io/builder"
	"xorm.io/xorm/internal/statements"
	"xorm.io/xorm/internal/utils"
	"xorm.io/xorm/schemas"
)

// enumerated all errors
var (
	ErrNoColumnsTobeUpdated = statements.ErrNoColumnsTobeUpdated
	// ErrNeedUpdateCond update needs at least one condition error, only
	// returned when EngineOptions.RequireUpdateCond is enabled
	ErrNeedUpdateCond = errors.New("Update action needs at least one condition")
	// ErrUnknownColumn is returned by Update and Insert when Cols, MustCols or
	// Omit names a column that does not exist, only when
	// EngineOptions.StrictCols is enabled
	ErrUnknownColumn = errors.New("unknown column")
)

func (session *Session) genAutoCond(condiBean any) (builder.Cond, error) {
	return session.genAutoCondEx(condiBean, false)
}

// genAutoCondEx generates conditions from condiBean. If ignoreDeleted is true,
// the automatic soft delete condition is not included.
func (session *Session) genAutoCondEx(condiBean any, ignoreDeleted bool) (builder.Cond, error) {
	if session.statement.NoAutoCondition {
		return builder.NewCond(), nil
	}

	if c, ok := condiBean.(map[string]any); ok {
		eq := make(builder.Eq)
		for k, v := range c {
			eq[session.engine.Quote(k)] = v
		}

		if !ignoreDeleted {
			if cond := session.statement.CondNotDeleted(session.statement.RefTable); cond != nil { // tag "deleted" is enabled
				return eq.And(cond), nil
			}
		}
		return eq, nil
	}

	ct := reflect.TypeOf(condiBean)
	k := ct.Kind()
	if k == reflect.Ptr {
		k = ct.Elem().Kind()
	}
	if k != reflect.Struct {
		return nil, ErrConditionType
	}

	condTable, err := session.engine.TableInfo(condiBean)
	if err != nil {
		return nil, err
	}
	if ignoreDeleted {
		return session.statement.BuildCondsUnscoped(condTable, condiBean, true, true, false, true, false)
	}
	return session.statement.BuildConds(condTable, condiBean, true, true, false, true, false)
}

// Update records, bean's non-empty fields are updated contents,
// condiBean' non-empty filds are conditions
// CAUTION:
//
//	1.bool will defaultly be updated content nor conditions
//	 You should call UseBool if you have bool to use.
//	2.float32 & float64 may be not inexact as conditions
func (session *Session) Update(bean any, condiBean ...any) (int64, error) {
	if session.isAutoClose {
		defer session.Close()
	}

	defer cleanupProcessorsClosures(&session.afterClosures)

	defer session.resetStatement()

	if session.statement.LastError != nil {
		return 0, session.statement.LastError
	}

	v := utils.ReflectValue(bean)
	t := v.Type()

	// handle before update processors
	for _, closure := range session.beforeClosures {
		closure(bean)
	}
	cleanupProcessorsClosures(&session.beforeClosures) // cleanup after used
	if processor, ok := bean.(BeforeUpdateProcessor); ok {
		processor.BeforeUpdate()
	}
	// --

	var colNames []string
	var args []any
	var autoUpdateClosures []func(any)
	var err error
	isMap := t.Kind() == reflect.Map
	isStruct := t.Kind() == reflect.Struct
	switch {
	case isStruct:
		if err := session.statement.SetRefBean(bean); err != nil {
			return 0, err
		}

		if len(session.statement.TableName()) == 0 {
			return 0, ErrTableNotFound
		}

		if session.statement.ColumnStr() == "" {
			colNames, args, err = session.statement.BuildUpdates(v, false, false,
				false, false, true)
		} else {
			colNames, args, autoUpdateClosures, err = session.genUpdateColumns(bean)
		}
		if err != nil {
			return 0, err
		}
	case isMap:
		colNames = make([]string, 0)
		args = make([]any, 0)
		bValue := reflect.Indirect(reflect.ValueOf(bean))

		for _, v := range bValue.MapKeys() {
			colNames = append(colNames, session.engine.Quote(v.String())+" = ?")
			args = append(args, bValue.MapIndex(v).Interface())
		}
	default:
		return 0, ErrParamsType
	}

	table := session.statement.RefTable

	// checked for struct and map updates alike, after the table is known
	if session.engine.options.StrictCols {
		if err := session.checkStrictCols(condiBean...); err != nil {
			return 0, err
		}
	}

	if session.statement.UseAutoTime && table != nil && table.Updated != "" {
		if !session.statement.ColumnMap.Contain(table.Updated) &&
			!session.statement.OmitColumnMap.Contain(table.Updated) {
			colNames = append(colNames, session.engine.Quote(table.Updated)+" = ?")
			col := table.UpdatedColumn()
			val, t, err := session.engine.nowTime(col)
			if err != nil {
				return 0, err
			}
			if session.engine.dialect.URI().DBType == schemas.ORACLE {
				args = append(args, t)
			} else {
				args = append(args, val)
			}

			colName := col.Name
			if isStruct {
				autoUpdateClosures = append(autoUpdateClosures, func(bean any) {
					col := table.GetColumn(colName)
					setColumnTime(bean, col, t)
				})
			}
		}
	}

	if err = session.statement.ProcessIDParam(); err != nil {
		return 0, err
	}

	var autoCond builder.Cond
	hasUserCond := session.statement.Conds().IsValid()
	if len(condiBean) > 0 {
		autoCond, err = session.genAutoCond(condiBean[0])
		if err != nil {
			return 0, err
		}
		// the auto generated "deleted" condition is not a user condition
		if session.engine.options.RequireUpdateCond && !hasUserCond {
			userCond, err := session.genAutoCondEx(condiBean[0], true)
			if err != nil {
				return 0, err
			}
			hasUserCond = userCond != nil && userCond.IsValid()
		}
	} else if table != nil {
		autoCond = session.statement.CondNotDeleted(table) // tag "deleted" is enabled
	}

	if session.engine.options.RequireUpdateCond && !hasUserCond &&
		(session.statement.LimitN == nil || *session.statement.LimitN == 0) {
		return 0, ErrNeedUpdateCond
	}

	var (
		cond     = session.statement.Conds().And(autoCond)
		doIncVer = isStruct && (table != nil && table.Version != "" && session.statement.CheckVersion)
		verValue *reflect.Value
	)
	if doIncVer {
		verValue, err = table.VersionColumn().ValueOfV(&v)
		if err != nil {
			return 0, err
		}

		if verValue != nil {
			cond = cond.And(builder.Eq{session.engine.Quote(table.Version): verValue.Interface()})
		}
	}

	updateWriter := builder.NewWriter()
	if err := session.statement.WriteUpdate(updateWriter, cond, v, colNames, args); err != nil {
		return 0, err
	}

	tableName := session.statement.TableName() // table name must been get before exec because statement will be reset
	useCache := session.statement.UseCache

	res, err := session.exec(updateWriter.String(), updateWriter.Args()...)
	if err != nil {
		return 0, err
	} else if doIncVer {
		if verValue != nil && verValue.IsValid() && verValue.CanSet() {
			session.incrVersionFieldValue(verValue)
		}
	}
	if isStruct {
		for _, closure := range autoUpdateClosures {
			closure(bean)
		}
	}

	if cacher := session.engine.GetCacher(tableName); cacher != nil && useCache {
		session.engine.logger.Debugf("[cache] clear table: %v", tableName)
		cacher.ClearIds(tableName)
		cacher.ClearBeans(tableName)
	}

	// handle after update processors
	if session.isAutoCommit {
		for _, closure := range session.afterClosures {
			closure(bean)
		}
		if processor, ok := bean.(AfterUpdateProcessor); ok {
			session.engine.logger.Debugf("[event] %v has after update processor", tableName)
			processor.AfterUpdate()
		}
	} else {
		lenAfterClosures := len(session.afterClosures)
		if lenAfterClosures > 0 {
			if value, has := session.afterUpdateBeans[bean]; has && value != nil {
				*value = append(*value, session.afterClosures...)
			} else {
				afterClosures := make([]func(any), lenAfterClosures)
				copy(afterClosures, session.afterClosures)
				// FIXME: if bean is a map type, it will panic because map cannot be as map key
				session.afterUpdateBeans[bean] = &afterClosures
			}
		} else {
			if _, ok := bean.(AfterUpdateProcessor); ok {
				session.afterUpdateBeans[bean] = nil
			}
		}
	}
	cleanupProcessorsClosures(&session.afterClosures) // cleanup after used
	// --

	return res.RowsAffected()
}

// checkStrictCols returns an error wrapping ErrUnknownColumn if a column name
// of Cols, MustCols or Omit does not exist in the table of the statement.
// MustCols (and UseBool) names are also applied to the struct condition bean
// of Update, so a name is accepted when it exists in either table.
func (session *Session) checkStrictCols(condiBean ...any) error {
	table := session.statement.RefTable

	var condTable *schemas.Table
	if len(condiBean) > 0 && condiBean[0] != nil {
		ct := reflect.Indirect(reflect.ValueOf(condiBean[0])).Kind()
		if ct == reflect.Struct {
			var err error
			if condTable, err = session.engine.TableInfo(condiBean[0]); err != nil {
				return err
			}
		}
	}

	has := func(name string, tables ...*schemas.Table) bool {
		for _, tb := range tables {
			if tb != nil && tb.GetColumn(name) != nil {
				return true
			}
		}
		return false
	}
	unknown := func(kind, name string) error {
		tableName := ""
		if table != nil {
			tableName = table.Name
		}
		return fmt.Errorf("%w: %s(%q) of table %s", ErrUnknownColumn, kind, name, tableName)
	}

	if table != nil {
		for _, name := range session.statement.ColumnMap {
			if !has(name, table) {
				return unknown("Cols", name)
			}
		}
		for _, name := range session.statement.OmitColumnMap {
			if !has(name, table) {
				return unknown("Omit", name)
			}
		}
	}
	if table != nil || condTable != nil {
		for name := range session.statement.MustColumnMap {
			if !has(name, table, condTable) {
				return unknown("MustCols", name)
			}
		}
	}
	return nil
}

func (session *Session) genUpdateColumns(bean any) ([]string, []any, []func(any), error) {
	table := session.statement.RefTable
	colNames := make([]string, 0, len(table.ColumnsSeq()))
	args := make([]any, 0, len(table.ColumnsSeq()))
	autoUpdateClosures := make([]func(any), 0)

	for _, col := range table.Columns() {
		if !col.IsVersion && !col.IsCreated && !col.IsUpdated {
			if session.statement.OmitColumnMap.Contain(col.Name) {
				continue
			}
		}
		if col.MapType == schemas.ONLYFROMDB {
			continue
		}

		fieldValuePtr, err := col.ValueOf(bean)
		if err != nil {
			return nil, nil, nil, err
		}
		fieldValue := *fieldValuePtr

		if col.IsAutoIncrement && utils.IsValueZero(fieldValue) {
			continue
		}

		if col.IsDeleted && !session.statement.GetUnscoped() {
			continue
		}
		if col.IsCreated && !session.statement.ColumnMap.Contain(col.Name) {
			continue
		}

		// if only update specify columns
		if len(session.statement.ColumnMap) > 0 && !session.statement.ColumnMap.Contain(col.Name) {
			continue
		}

		switch {
		case session.statement.IncrColumns.IsColExist(col.Name):
			continue
		case session.statement.DecrColumns.IsColExist(col.Name):
			continue
		case session.statement.ExprColumns.IsColExist(col.Name):
			continue
		}

		// !evalphobia! set fieldValue as nil when column is nullable and zero-value
		if getFlagForColumn(session.statement.NullableMap, col) {
			if col.Nullable && utils.IsValueZero(fieldValue) {
				var nilValue *int
				fieldValue = reflect.ValueOf(nilValue)
			}
		}

		switch {
		case col.IsUpdated && session.statement.UseAutoTime: /*&& isZero(fieldValue.Interface())*/
			// if time is non-empty, then set to auto time
			val, t, err := session.engine.nowTime(col)
			if err != nil {
				return nil, nil, nil, err
			}
			args = append(args, val)

			colName := col.Name
			autoUpdateClosures = append(autoUpdateClosures, func(bean any) {
				col := table.GetColumn(colName)
				setColumnTime(bean, col, t)
			})
		case col.IsVersion && session.statement.CheckVersion:
			args = append(args, 1)
		default:
			arg, err := session.statement.Value2Interface(col, fieldValue)
			if err != nil {
				return colNames, args, nil, err
			}
			args = append(args, arg)
		}

		colNames = append(colNames, session.engine.Quote(col.Name)+" = ?")
	}
	return colNames, args, autoUpdateClosures, nil
}
