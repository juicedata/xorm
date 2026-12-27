// Copyright 2017 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

// Exist returns true if the record exist otherwise return false
func (session *Session) Exist(bean ...any) (bool, error) {
	if session.isAutoClose {
		defer session.Close()
	}

	if err := session.statement.LastError; err != nil {
		session.resetStatement()
		return false, err
	}

	sqlStr, args, err := session.statement.GenExistSQL(bean...)
	if err != nil {
		// queryRows normally clears the statement, but no query will run here.
		session.resetStatement()
		return false, err
	}

	rows, err := session.queryRows(sqlStr, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	if rows.Next() {
		return true, nil
	}
	return false, rows.Err()
}
