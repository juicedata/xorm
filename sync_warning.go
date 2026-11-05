// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

// SyncWarningKind identifies the category of a SyncWarning.
type SyncWarningKind string

const (
	// SyncWarningUnknownSQLType means a struct tag token looks like an
	// unrecognised SQL type name (a typo such as VARCAHR(255), or a type
	// xorm does not know) but was accepted as a column name override.
	SyncWarningUnknownSQLType SyncWarningKind = "unknown_sql_type"
	// SyncWarningColumnTypeMismatch means a database column's type differs from
	// the struct's and Sync did not change it.
	SyncWarningColumnTypeMismatch SyncWarningKind = "column_type_mismatch"
	// SyncWarningColumnDefaultMismatch means a database column's default value
	// differs from the struct's and Sync did not change it.
	SyncWarningColumnDefaultMismatch SyncWarningKind = "column_default_mismatch"
	// SyncWarningColumnNullableMismatch means a database column's nullability
	// differs from the struct's and Sync did not change it.
	SyncWarningColumnNullableMismatch SyncWarningKind = "column_nullable_mismatch"
	// SyncWarningColumnMissingInStruct means a database column has no related
	// struct field. Only reported when SyncOptions.WarnIfDatabaseColumnMissed
	// is set.
	SyncWarningColumnMissingInStruct SyncWarningKind = "column_missing_in_struct"
)

// SyncWarningObject is the kind of object a SyncWarning is about.
type SyncWarningObject string

const (
	// SyncWarningObjectTable means the table as a whole.
	SyncWarningObjectTable SyncWarningObject = "table"
	// SyncWarningObjectColumn means a database column.
	SyncWarningObjectColumn SyncWarningObject = "column"
	// SyncWarningObjectIndex means an index.
	SyncWarningObjectIndex SyncWarningObject = "index"
	// SyncWarningObjectField means a struct field that has no database object
	// yet, such as one whose tag could not be understood.
	SyncWarningObjectField SyncWarningObject = "field"
)

// SyncWarning is a non-fatal problem found while parsing a struct or syncing
// it with the database. Kind says what happened, Table/Object/Name say
// where, and Expected/Actual/Tag carry the details, so callers can react
// without parsing Message.
type SyncWarning struct {
	Kind SyncWarningKind
	// Table is the table the warning belongs to, as the engine spells the
	// table name (schema-qualified when the engine has a schema).
	Table string
	// Object is the kind of object the warning is about.
	Object SyncWarningObject
	// Name is the name of that object: the column or index name, or the
	// struct field name (a dotted path such as "Emb.Inner" for a field of
	// an embedded struct). Empty when Object is SyncWarningObjectTable.
	Name string
	// Tag is the offending tag token as written, e.g. "VARCAHR(255)".
	Tag string
	// Expected and Actual are the struct-side and database-side values
	// that disagree (type, default, nullable, ...), when applicable.
	Expected string
	Actual   string
	// Message is a human readable description.
	Message string
}

// String returns the warning's message.
func (w SyncWarning) String() string {
	return w.Message
}
