// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"xorm.io/builder"
)

// SoftDeleteCond returns the condition xorm adds automatically to select the
// records of bean's table that are not soft deleted, i.e. whose column tagged
// "deleted" holds the zero value (or NULL when the column is nullable). It
// is meant for hand-written conditions, joins and sub queries, where xorm
// does not add the condition itself.
//
// The optional tableAlias qualifies the column with a table name or alias,
// which is needed when several joined tables have a "deleted" column.
//
// If the table has no "deleted" column, an empty condition is returned.
func (session *Session) SoftDeleteCond(bean any, tableAlias ...string) (builder.Cond, error) {
	// the session's statement is left untouched, so this can be called in the
	// middle of a chained call.
	table, err := session.engine.TableInfo(bean)
	if err != nil {
		return nil, err
	}

	col := table.DeletedColumn()
	if col == nil {
		return builder.NewCond(), nil
	}

	var prefix string
	if len(tableAlias) > 0 {
		prefix = tableAlias[0]
	}
	return session.statement.CondDeletedWithPrefix(col, prefix), nil
}

// SoftDeleteCond returns the condition selecting the records of bean's table
// that are not soft deleted. See Session.SoftDeleteCond.
func (engine *Engine) SoftDeleteCond(bean any, tableAlias ...string) (builder.Cond, error) {
	session := engine.NewSession()
	defer session.Close()
	return session.SoftDeleteCond(bean, tableAlias...)
}
