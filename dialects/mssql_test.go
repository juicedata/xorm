// Copyright 2019 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"xorm.io/xorm/schemas"
)

func TestParseMSSQL(t *testing.T) {
	tests := []struct {
		in       string
		expected string
		valid    bool
	}{
		{"sqlserver://sa:yourStrong(!)Password@localhost:1433?database=db&connection+timeout=30", "db", true},
		{"server=localhost;user id=sa;password=yourStrong(!)Password;database=db", "db", true},
	}

	driver := QueryDriver("mssql")

	for _, test := range tests {
		uri, err := driver.Parse("mssql", test.in)

		if err != nil && test.valid {
			t.Errorf("%q got unexpected error: %s", test.in, err)
		} else if err == nil && !reflect.DeepEqual(test.expected, uri.DBName) {
			t.Errorf("%q got: %#v want: %#v", test.in, uri.DBName, test.expected)
		}
	}
}

// TestMssqlAliasNumericToDecimal pins mssql's Alias mapping, which mirrors
// the one postgres already has: DECIMAL and NUMERIC are exact synonyms in
// SQL Server, so CompareColumns' base-name level (dialects/compare.go)
// must treat them as the same type regardless of which spelling the
// database reports or the struct tag uses.
func TestMssqlAliasNumericToDecimal(t *testing.T) {
	db := &mssql{}

	tests := []struct {
		in   string
		want string
	}{
		{"numeric", "decimal"},
		{"NUMERIC", "decimal"},
		{"decimal", "decimal"},
		{"varchar", "varchar"},
	}

	for _, tt := range tests {
		if got := db.Alias(tt.in); got != tt.want {
			t.Errorf("Alias(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestMssqlColumnCommentFeatures(t *testing.T) {
	dialect := newTestMSSQL(t, "VARCHAR")
	if !dialect.Features().ColumnSync.ColumnComment {
		t.Fatal("mssql must enable ColumnComment")
	}
	if _, ok := dialect.(ColumnCommentModifier); !ok {
		t.Fatal("mssql must implement ColumnCommentModifier so comment sync never rewrites the type")
	}
}

func TestMssqlModifyColumnCommentSQL(t *testing.T) {
	dialect := newTestMSSQL(t, "VARCHAR").(ColumnCommentModifier)

	set := dialect.ModifyColumnCommentSQL("tbl", &schemas.Column{Name: "col", Comment: "it's"})
	for _, want := range []string{"sp_updateextendedproperty", "sp_addextendedproperty", "N'it''s'", "N'MS_Description'", "@level1name = N'tbl'", "@level2name = N'col'"} {
		if !strings.Contains(set, want) {
			t.Errorf("set comment SQL missing %q:\n%s", want, set)
		}
	}
	if strings.Contains(set, "ALTER") {
		t.Errorf("comment-only SQL must not alter the column:\n%s", set)
	}

	drop := dialect.ModifyColumnCommentSQL("tbl", &schemas.Column{Name: "col"})
	if !strings.Contains(drop, "sp_dropextendedproperty") || strings.Contains(drop, "sp_addextendedproperty") {
		t.Errorf("empty comment must drop the property:\n%s", drop)
	}
}

func TestMssqlAddColumnAndCreateTableCarryComments(t *testing.T) {
	dialect := newTestMSSQL(t, "VARCHAR")

	add := dialect.AddColumnSQL("tbl", &schemas.Column{Name: "col", SQLType: schemas.SQLType{Name: schemas.Int}, Comment: "hi"})
	if !strings.Contains(add, "ADD") || !strings.Contains(add, "sp_addextendedproperty") {
		t.Errorf("AddColumnSQL must add the comment:\n%s", add)
	}
	if plain := dialect.AddColumnSQL("tbl", &schemas.Column{Name: "col", SQLType: schemas.SQLType{Name: schemas.Int}}); strings.Contains(plain, "extendedproperty") {
		t.Errorf("AddColumnSQL without a comment must not touch properties:\n%s", plain)
	}

	table := schemas.NewEmptyTable()
	table.Name = "tbl"
	table.AddColumn(&schemas.Column{Name: "a", SQLType: schemas.SQLType{Name: schemas.Int}, Comment: "first"})
	table.AddColumn(&schemas.Column{Name: "b", SQLType: schemas.SQLType{Name: schemas.Int}, Comment: "second"})
	create, _, err := dialect.CreateTableSQL(context.Background(), nil, table, "tbl")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(create, "sp_addextendedproperty") != 2 {
		t.Errorf("CreateTableSQL must add one property per commented column:\n%s", create)
	}
	// every column in one batch needs its own variable
	if !strings.Contains(create, "@xorm_schema_0") || !strings.Contains(create, "@xorm_schema_1") {
		t.Errorf("CreateTableSQL must use distinct variables per column:\n%s", create)
	}
}

func newTestMSSQL(t *testing.T, defaultVarchar string) Dialect {
	t.Helper()

	dialect := QueryDialect(schemas.MSSQL)
	if err := dialect.Init(&URI{DBType: schemas.MSSQL}); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	dialect.SetParams(map[string]string{"DEFAULT_VARCHAR": defaultVarchar})
	return dialect
}

// TestMssqlUUIDFollowsDefaultVarchar checks that UUID columns use the
// configured default varchar type and always keep length 40 (xorm/xorm#2344).
func TestMssqlUUIDFollowsDefaultVarchar(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]string
		want   string
	}{
		{"unset", nil, "VARCHAR(40)"},
		{"varchar", map[string]string{"DEFAULT_VARCHAR": "varchar"}, "VARCHAR(40)"},
		{"nvarchar", map[string]string{"DEFAULT_VARCHAR": "nvarchar"}, "NVARCHAR(40)"},
		{"invalid", map[string]string{"DEFAULT_VARCHAR": "text"}, "VARCHAR(40)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dialect := QueryDialect(schemas.MSSQL)
			if err := dialect.Init(&URI{DBType: schemas.MSSQL}); err != nil {
				t.Fatal(err)
			}
			if tt.params != nil {
				dialect.SetParams(tt.params)
			}

			for _, length := range []int64{0, 36, 64} {
				col := &schemas.Column{Name: "uuid", SQLType: schemas.SQLType{Name: schemas.Uuid}, Length: length}
				if got := dialect.SQLType(col); got != tt.want {
					t.Errorf("SQLType(UUID, length %d) = %q, want %q", length, got, tt.want)
				}
				if col.Length != 40 {
					t.Errorf("Length = %d, want 40", col.Length)
				}
			}

			table := schemas.NewEmptyTable()
			table.Name = "attachment"
			table.AddColumn(&schemas.Column{Name: "uuid", SQLType: schemas.SQLType{Name: schemas.Uuid}})
			create, _, err := dialect.CreateTableSQL(context.Background(), nil, table, "attachment")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(create, "[uuid] "+tt.want) {
				t.Errorf("CreateTableSQL = %q, want column type %s", create, tt.want)
			}
		})
	}
}

// TestMssqlCompareUUIDWithDefaultVarchar checks that a UUID column matches
// the column created for it, and that an existing VARCHAR(40) column stays
// equal when the default is NVARCHAR, so Sync has nothing to change.
func TestMssqlCompareUUIDWithDefaultVarchar(t *testing.T) {
	tests := []struct {
		defaultVarchar string
		actual         string
		want           ColumnCompareStatus
	}{
		{"VARCHAR", schemas.Varchar, ColumnCompareEqual},
		{"VARCHAR", schemas.NVarchar, ColumnCompareDifferent},
		{"NVARCHAR", schemas.Varchar, ColumnCompareEqual},
		{"NVARCHAR", schemas.NVarchar, ColumnCompareEqual},
	}

	for _, tt := range tests {
		t.Run(tt.defaultVarchar+"/"+tt.actual, func(t *testing.T) {
			dialect := newTestMSSQL(t, tt.defaultVarchar)
			expected := &schemas.Column{Name: "uuid", SQLType: schemas.SQLType{Name: schemas.Uuid}}
			actual := &schemas.Column{Name: "uuid", SQLType: schemas.SQLType{Name: tt.actual}, Length: 40}
			if got := dialect.CompareColumns(expected, actual).Type; got.Status != tt.want {
				t.Errorf("Type = %+v, want status %v", got, tt.want)
			}
		})
	}
}

// TestMssqlModifyColumnLengthSQL checks that widening restates the database
// column's own type name, collation and nullability and only changes length.
func TestMssqlModifyColumnLengthSQL(t *testing.T) {
	dialect := newTestMSSQL(t, "NVARCHAR").(ColumnLengthModifier)

	tests := []struct {
		name     string
		expected *schemas.Column
		actual   *schemas.Column
		want     string
	}{
		{
			"varchar behind nvarchar default stays varchar",
			&schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Varchar}, Length: 255, Nullable: false},
			&schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Varchar}, Length: 64, Nullable: true, Collation: "Latin1_General_CS_AS"},
			`ALTER TABLE [tbl] ALTER COLUMN [c] VARCHAR(255) COLLATE Latin1_General_CS_AS NULL`,
		},
		{
			"unbounded expectation becomes MAX and keeps NOT NULL",
			&schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Text}},
			&schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.NVarchar}, Length: 64, Collation: "SQL_Latin1_General_CP1_CI_AS"},
			`ALTER TABLE [tbl] ALTER COLUMN [c] NVARCHAR(MAX) COLLATE SQL_Latin1_General_CP1_CI_AS NOT NULL`,
		},
		{
			"legacy text does not accept a length",
			&schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Text}},
			&schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Text}, Length: 16},
			`ALTER TABLE [tbl] ALTER COLUMN [c] NVARCHAR(MAX) NOT NULL`,
		},
		{
			"unknown collation is not restated",
			&schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Varchar}, Length: 100},
			&schemas.Column{Name: "c", SQLType: schemas.SQLType{Name: schemas.Varchar}, Length: 50},
			`ALTER TABLE [tbl] ALTER COLUMN [c] VARCHAR(100) NOT NULL`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dialect.ModifyColumnLengthSQL("tbl", tt.expected, tt.actual); got != tt.want {
				t.Fatalf("ModifyColumnLengthSQL() = %s, want %s", got, tt.want)
			}
		})
	}
}
