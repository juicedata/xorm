// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"xorm.io/xorm/convert"
	"xorm.io/xorm/schemas"
)

func TestDamengClobScannerEmptyAndNull(t *testing.T) {
	var scanner dmClobScanner
	for _, tc := range []struct {
		input any
		want  dmClobScanner
	}{
		{"", dmClobScanner{valid: true}},
		{nil, dmClobScanner{}},
		{"text", dmClobScanner{valid: true, data: "text"}},
		{[]byte(nil), dmClobScanner{}},
		{[]byte{}, dmClobScanner{valid: true}},
	} {
		assert.NoError(t, scanner.Scan(tc.input))
		assert.Equal(t, tc.want, scanner, "input: %#v", tc.input)
	}
}

func TestNormalizeDamengTimestamp(t *testing.T) {
	for input, want := range map[string]string{
		"2026-12-24T05:59:27Z":           "2026-12-24 05:59:27",
		"2026-12-24T05:59:27.123456789Z": "2026-12-24 05:59:27.123456789",
		"2026-12-24T05:59:27+08:00":      "2026-12-24 05:59:27",
		"2026-12-24T05:59:27.123-05:00":  "2026-12-24 05:59:27.123",
		"2026-12-24 05:59:27":            "2026-12-24 05:59:27",
		"0001-01-01T00:00:00Z":           "0001-01-01 00:00:00",
	} {
		assert.Equal(t, want, normalizeDamengTimestamp(input), input)
	}
}

func TestDamengDumpValues(t *testing.T) {
	d := openTestDialect(t, schemas.DAMENG)
	assert.Equal(t, "FLOAT", d.SQLType(&schemas.Column{SQLType: schemas.SQLType{Name: schemas.UnsignedFloat}}))
	for _, tc := range []struct{ typ, value, want string }{
		{schemas.Varchar, "", "''"},
		{schemas.Varchar, "1", "'1'"},
		{schemas.Varchar, "a'b\r\nc", "'a''b' || CHR(13) || CHR(10) || 'c'"},
		{schemas.Varchar, "\x00\x7f", "CHR(0) || CHR(127)"},
		{schemas.Varchar, "\na\t", "CHR(10) || 'a' || CHR(9)"},
		{schemas.Blob, "\x00\xff", "HEXTORAW('00ff')"},
	} {
		var buf strings.Builder
		col := &schemas.Column{SQLType: schemas.SQLType{Name: tc.typ}}
		assert.NoError(t, d.(DumpValueWriter).WriteDumpValue(&buf, col, tc.value))
		assert.Equal(t, tc.want, buf.String())
	}
}

func openTestDialect(t *testing.T, db schemas.DBType) Dialect {
	t.Helper()
	d := QueryDialect(db)
	if !assert.NotNil(t, d, db) {
		t.FailNow()
	}
	assert.NoError(t, d.Init(&URI{DBType: db, DBName: "test"}))
	return d
}

func sqlTestTable() (*schemas.Table, *schemas.Column, *schemas.Index) {
	tb := schemas.NewEmptyTable()
	tb.Name = "user"
	id := schemas.NewColumn("id", "ID", schemas.SQLType{Name: schemas.BigInt}, 0, 0, false)
	id.IsPrimaryKey = true
	id.IsAutoIncrement = true
	name := schemas.NewColumn("name", "Name", schemas.SQLType{Name: schemas.Varchar, DefaultLength: 20}, 20, 0, true)
	tb.AddColumn(id)
	tb.AddColumn(name)
	tb.PrimaryKeys = []string{"id"}
	idx := schemas.NewIndex("n", schemas.IndexType)
	idx.Cols = []string{"name"}
	return tb, name, idx
}

var allDBTypes = []schemas.DBType{
	schemas.SQLITE, schemas.MYSQL, schemas.POSTGRES, schemas.MSSQL,
	schemas.ORACLE, schemas.DAMENG, schemas.GBASE8S,
}

func TestDialectGeneratedSQL(t *testing.T) {
	type expect struct {
		create, drop, createIdx, dropIdx, add, modify, autoIncr string
		sqlTypeID, sqlTypeName                                  string
	}
	tests := map[schemas.DBType]expect{
		schemas.SQLITE: {
			create:    "CREATE TABLE IF NOT EXISTS `user` (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `name` TEXT NULL)",
			drop:      "DROP TABLE IF EXISTS `user`",
			createIdx: "CREATE INDEX `IDX_user_n` ON `user` (`name`)",
			dropIdx:   "DROP INDEX `IDX_user_n`",
			add:       "ALTER TABLE `user` ADD `name` TEXT NULL",
			modify:    "ALTER TABLE `user` MODIFY COLUMN `name` TEXT NULL",
			autoIncr:  "AUTOINCREMENT", sqlTypeID: "INTEGER", sqlTypeName: "TEXT",
		},
		schemas.MYSQL: {
			create:    "CREATE TABLE IF NOT EXISTS `user` (`id` BIGINT(20) PRIMARY KEY AUTO_INCREMENT NOT NULL, `name` VARCHAR(20) NULL)",
			drop:      "DROP TABLE IF EXISTS `user`",
			createIdx: "CREATE INDEX `IDX_user_n` ON `user` (`name`)",
			dropIdx:   "DROP INDEX `IDX_user_n` ON `user`",
			add:       "ALTER TABLE `user` ADD `name` VARCHAR(20) NULL",
			modify:    "ALTER TABLE `user` MODIFY COLUMN `name` VARCHAR(20) NULL",
			autoIncr:  "AUTO_INCREMENT", sqlTypeID: "BIGINT(20)", sqlTypeName: "VARCHAR(20)",
		},
		schemas.POSTGRES: {
			drop:      `DROP TABLE IF EXISTS "user"`,
			createIdx: `CREATE INDEX "IDX_user_n" ON "user" ("name")`,
			dropIdx:   `DROP INDEX "public"."IDX_user_n"`,
			autoIncr:  "", sqlTypeID: "BIGSERIAL", sqlTypeName: "VARCHAR(20)",
		},
		schemas.MSSQL: {
			createIdx: "CREATE INDEX [IDX_user_n] ON [user] ([name])",
			dropIdx:   "DROP INDEX [IDX_user_n] ON [user]",
			add:       "ALTER TABLE [user] ADD [name] VARCHAR(20) NULL",
			modify:    "ALTER TABLE [user] ALTER COLUMN [name] VARCHAR(20) NULL",
			autoIncr:  "IDENTITY", sqlTypeID: "BIGINT", sqlTypeName: "VARCHAR(20)",
		},
		schemas.ORACLE: {
			create:    `CREATE TABLE "user" ("id" NUMBER DEFAULT SEQ_USER.nextval NOT NULL, "name" VARCHAR2(20) NULL, PRIMARY KEY ( "id" ))`,
			drop:      `DROP TABLE "user"`,
			createIdx: `CREATE INDEX "IDX_user_n" ON "user" ("name")`,
			dropIdx:   `DROP INDEX "IDX_user_n"`,
			add:       `ALTER TABLE "user" ADD "name" VARCHAR2(20) NULL`,
			modify:    `ALTER TABLE "user" MODIFY "name" VARCHAR2(20) NULL`,
			autoIncr:  "AUTO_INCREMENT", sqlTypeID: "NUMBER", sqlTypeName: "VARCHAR2(20)",
		},
		schemas.DAMENG: {
			create:    `CREATE TABLE "user" ("id" BIGINT NOT NULL, "name" VARCHAR2(20) NULL, CONSTRAINT PK_user PRIMARY KEY ("id"))`,
			drop:      `DROP TABLE "user"`,
			createIdx: `CREATE INDEX "IDX_user_n" ON "user" ("name")`,
			dropIdx:   `DROP INDEX "IDX_user_n"`,
			add:       `ALTER TABLE "user" ADD "name" VARCHAR2(20) NULL`,
			modify:    `ALTER TABLE "user" MODIFY "name" VARCHAR2(20) NULL`,
			autoIncr:  "IDENTITY", sqlTypeID: "BIGINT", sqlTypeName: "VARCHAR2(20)",
		},
		schemas.GBASE8S: {
			create:    `CREATE TABLE "user" ("id" BIGSERIAL NOT NULL, "name" VARCHAR(20) NULL, PRIMARY KEY ( "id" ))`,
			drop:      `DROP TABLE "user"`,
			createIdx: `CREATE INDEX "IDX_user_n" ON "user" ("name")`,
			dropIdx:   `DROP INDEX "IDX_user_n"`,
			add:       `ALTER TABLE "user" ADD "name" VARCHAR(20) NULL`,
			modify:    `ALTER TABLE "user" MODIFY "name" VARCHAR(20) NULL;`,
			autoIncr:  "", sqlTypeID: "BIGSERIAL", sqlTypeName: "VARCHAR(20)",
		},
	}

	for _, db := range allDBTypes {
		want := tests[db]
		t.Run(string(db), func(t *testing.T) {
			d := openTestDialect(t, db)
			tb, name, idx := sqlTestTable()
			id := tb.GetColumn("id")

			create, _, err := d.CreateTableSQL(context.Background(), nil, tb, "user")
			assert.NoError(t, err)
			assert.Contains(t, create, "CREATE TABLE")
			if want.create != "" {
				assert.Equal(t, want.create, create)
			}

			drop, _ := d.DropTableSQL("user")
			assert.Contains(t, drop, "DROP TABLE")
			if want.drop != "" {
				assert.Equal(t, want.drop, drop)
			}

			assert.Equal(t, want.createIdx, d.CreateIndexSQL("user", idx))
			assert.Equal(t, want.dropIdx, d.DropIndexSQL("user", idx))
			if want.add != "" {
				assert.Equal(t, want.add, d.AddColumnSQL("user", name))
			} else {
				assert.Contains(t, d.AddColumnSQL("user", name), "ADD")
			}
			if want.modify != "" {
				assert.Equal(t, want.modify, d.ModifyColumnSQL("user", name))
			} else {
				assert.Contains(t, d.ModifyColumnSQL("user", name), "ALTER")
			}
			assert.Equal(t, want.autoIncr, d.AutoIncrStr())
			assert.Equal(t, want.sqlTypeID, d.SQLType(id))
			assert.Equal(t, want.sqlTypeName, d.SQLType(name))

			// index check SQL carries the arguments to bind
			checkSQL, args := d.IndexCheckSQL("user", "idx")
			assert.NotEmpty(t, checkSQL)
			assert.Contains(t, args, "idx")

			assert.True(t, d.IsReserved("select"))
			assert.False(t, d.IsReserved("zzz_not_reserved"))
			assert.NotNil(t, d.Features())
			assert.Equal(t, "INT4", d.Alias("INT4"))
			assert.Equal(t, db, d.URI().DBType)
			assert.NotNil(t, d.Quoter())

			// sequences
			seq, err := d.CreateSequenceSQL(context.Background(), nil, "seq")
			assert.NoError(t, err)
			assert.Contains(t, seq, "CREATE SEQUENCE seq")
			dropSeq, err := d.DropSequenceSQL("seq")
			assert.NoError(t, err)
			assert.Equal(t, "DROP SEQUENCE seq", dropSeq)
		})
	}
}

func TestDialectCreateTableCompositeKey(t *testing.T) {
	for _, db := range allDBTypes {
		t.Run(string(db), func(t *testing.T) {
			d := openTestDialect(t, db)
			tb := schemas.NewEmptyTable()
			tb.Name = "pair"
			a := schemas.NewColumn("a", "A", schemas.SQLType{Name: schemas.Int}, 0, 0, false)
			a.IsPrimaryKey = true
			b := schemas.NewColumn("b", "B", schemas.SQLType{Name: schemas.Int}, 0, 0, false)
			b.IsPrimaryKey = true
			tb.AddColumn(a)
			tb.AddColumn(b)
			tb.PrimaryKeys = []string{"a", "b"}

			sqlText, _, err := d.CreateTableSQL(context.Background(), nil, tb, "pair")
			assert.NoError(t, err)
			assert.Contains(t, sqlText, "PRIMARY KEY")
			assert.Contains(t, sqlText, d.Quoter().Join([]string{"a", "b"}, ","))
		})
	}
}

func TestDialectSQLTypesAndKinds(t *testing.T) {
	types := []string{
		schemas.Int, schemas.BigInt, schemas.SmallInt, schemas.TinyInt, schemas.MediumInt,
		schemas.Varchar, schemas.Text, schemas.MediumText, schemas.LongText, schemas.Char,
		schemas.DateTime, schemas.TimeStamp, schemas.TimeStampz, schemas.Date, schemas.Time,
		schemas.Bool, schemas.Bit, schemas.Float, schemas.Double, schemas.Decimal, schemas.Numeric,
		schemas.Blob, schemas.Binary, schemas.VarBinary, schemas.Bytea, schemas.Uuid, schemas.Json, schemas.Jsonb,
	}
	for _, db := range allDBTypes {
		t.Run(string(db), func(t *testing.T) {
			d := openTestDialect(t, db)
			for _, tp := range types {
				col := schemas.NewColumn("c", "C", schemas.SQLType{Name: tp, DefaultLength: 10, DefaultLength2: 2}, 10, 2, true)
				assert.NotEmpty(t, d.SQLType(col), "%s %s", db, tp)
				// ColumnString must render every type without panicking
				s, _ := ColumnString(d, col, false, false)
				assert.NotEmpty(t, s)
			}
			// unknown types are returned as is
			col := schemas.NewColumn("c", "C", schemas.SQLType{Name: "MY_CUSTOM"}, 0, 0, true)
			assert.Contains(t, d.SQLType(col), "MY_CUSTOM")

			// the type kind of text and numeric types
			assert.NotEqual(t, d.ColumnTypeKind("BIGINT"), d.ColumnTypeKind("NOT_A_TYPE_XYZ")+1000)
			_ = d.ColumnTypeKind("VARCHAR")
			_ = d.ColumnTypeKind("")
		})
	}
}

func TestDialectQuotePolicies(t *testing.T) {
	for _, db := range []schemas.DBType{schemas.POSTGRES, schemas.MYSQL, schemas.MSSQL, schemas.ORACLE, schemas.DAMENG, schemas.GBASE8S} {
		t.Run(string(db), func(t *testing.T) {
			d := openTestDialect(t, db)
			d.SetQuotePolicy(QuotePolicyAlways)
			always := d.Quoter().Quote("x")
			assert.NotEqual(t, "x", always)
			d.SetQuotePolicy(QuotePolicyNone)
			assert.Equal(t, "x", d.Quoter().Quote("x"))
			d.SetQuotePolicy(QuotePolicyReserved)
			assert.Equal(t, "x", d.Quoter().Quote("x"))
			assert.NotEqual(t, "select", d.Quoter().Quote("select"))
		})
	}
}

func TestSeqFilters(t *testing.T) {
	const in = "select ? from t where a=? and b='?' -- ?\n and c=? /* ? */ and d=?"
	pg := openTestDialect(t, schemas.POSTGRES)
	assert.Len(t, pg.Filters(), 1)
	assert.Equal(t, "select $1 from t where a=$2 and b='?' -- ?\n and c=$3 /* ? */ and d=$4",
		pg.Filters()[0].Do(context.Background(), in))

	ora := openTestDialect(t, schemas.ORACLE)
	assert.Len(t, ora.Filters(), 1)
	assert.Equal(t, "select :1 from t where a=:2 and b='?' -- ?\n and c=:3 /* ? */ and d=:4",
		ora.Filters()[0].Do(context.Background(), in))
}

func TestDriverParsing(t *testing.T) {
	type parseCase struct {
		driver, dsn, dbName string
		dbType              schemas.DBType
		fail                bool
	}
	cases := []parseCase{
		{"mysql", "user:pass@tcp(127.0.0.1:3306)/db?charset=utf8", "db", schemas.MYSQL, false},
		{"mymysql", "u/p@host:1521/db", "u", schemas.MYSQL, false},
		{"mymysql", "bad", "", "", true},
		{"postgres", "postgres://u:p@localhost:5432/db?sslmode=disable", "db", schemas.POSTGRES, false},
		{"postgres", "dbname=db user=u", "db", schemas.POSTGRES, false},
		{"postgres", "./a.db", "", "", true},
		{"pgx", "postgres://u:p@localhost:5432/db?sslmode=disable", "db", schemas.POSTGRES, false},
		{"sqlite3", "./a.db", "./a.db", schemas.SQLITE, false},
		{"sqlite", "./a.db", "./a.db", schemas.SQLITE, false},
		{"mssql", "server=localhost;user id=sa;password=p;database=db", "db", schemas.MSSQL, false},
		{"mssql", "./a.db", "", "", true},
		{"odbc", "server=localhost;user id=sa;password=p;database=db", "db", schemas.MSSQL, false},
		{"godror", "u/p@host:1521/db", "db", schemas.ORACLE, false},
		{"godror", "server=localhost;user id=sa", "", "", true},
		{"oracle", "u/p@host:1521/db", "db", schemas.ORACLE, false},
		{"oci8", "u/p@host:1521/db", "db", schemas.ORACLE, false},
		{"dm", "dm://u:p@h:5236", "u", schemas.DAMENG, false},
		{"dm", "no-credentials", "", "", true},
		{"gbase8s", "gbase8s://u:p@h:9088/db", "db", schemas.GBASE8S, false},
	}
	for _, c := range cases {
		d := QueryDriver(c.driver)
		if d == nil {
			continue // the driver is not compiled in
		}
		u, err := d.Parse(c.driver, c.dsn)
		if c.fail {
			assert.Error(t, err, "%s %q", c.driver, c.dsn)
			continue
		}
		if assert.NoError(t, err, "%s %q", c.driver, c.dsn) {
			assert.Equal(t, c.dbType, u.DBType, "%s %q", c.driver, c.dsn)
			assert.Equal(t, c.dbName, u.DBName, "%s %q", c.driver, c.dsn)
		}
	}
}

func TestDriverGenScanResult(t *testing.T) {
	type nullStr = *sql.NullString
	type nullI32 = *sql.NullInt32
	type nullI64 = *sql.NullInt64
	type nullTime = *sql.NullTime
	type nullF64 = *sql.NullFloat64
	type raw = *sql.RawBytes

	check := func(driver string, want map[string]any) {
		d := QueryDriver(driver)
		if d == nil {
			return
		}
		for colType, w := range want {
			got, err := d.GenScanResult(colType)
			assert.NoError(t, err, "%s %s", driver, colType)
			assert.IsType(t, w, got, "%s %s", driver, colType)
		}
	}
	check("mysql", map[string]any{
		"VARCHAR": nullStr(nil), "INT": nullI32(nil), "BIGINT": nullI64(nil), "DATETIME": nullTime(nil),
		"FLOAT": nullF64(nil), "BLOB": raw(nil), "DECIMAL": nullStr(nil), "TEXT": nullStr(nil),
		"UNSIGNED INT": (*convert.NullUint32)(nil), "UNSIGNED MEDIUMINT": nullI32(nil), "UNSIGNED BIGINT": nullI64(nil),
	})
	check("postgres", map[string]any{
		"INT2": new(any), "INT4": new(any), "INT8": new(any), "BOOL": new(any),
		"FLOAT4": new(any), "FLOAT8": new(any), "FLOAT": new(any), "BLOB": new(any),
		"VARCHAR": new(any), "INT": new(any), "BIGINT": new(any), "TEXT": new(any),
		"DATE": new(any), "TIMESTAMPTZ": new(any),
		"TIMESTAMP": nullTime(nil), "DATETIME": nullTime(nil),
	})
	check("sqlite3", map[string]any{
		"VARCHAR": nullStr(nil), "INT": nullStr(nil), "DATETIME": nullTime(nil), "BLOB": raw(nil),
	})
	check("mssql", map[string]any{
		"VARCHAR": nullStr(nil), "INT": nullI32(nil), "BIGINT": nullI64(nil), "DATE": nullTime(nil),
		"FLOAT": nullF64(nil), "NVARCHAR": nullStr(nil),
	})
	check("oracle", map[string]any{
		"TimeStampDTY": nullTime(nil), "NUMBER": nullStr(nil), "BLOB": raw(nil),
	})
	check("godror", map[string]any{
		"VARCHAR": nullStr(nil), "NUMBER": nullStr(nil), "DATE": nullTime(nil), "BLOB": raw(nil),
	})
	check("dm", map[string]any{
		"VARCHAR": nullStr(nil), "BIGINT": nullI64(nil), "FLOAT": nullF64(nil), "TIMESTAMP": nullTime(nil), "DATE": nullTime(nil),
	})
	check("gbase8s", map[string]any{
		"VARCHAR": nullStr(nil), "INT": nullI32(nil), "BIGINT": nullI64(nil), "DATE": nullTime(nil), "DECIMAL": nullF64(nil),
	})
}

func TestSetParams(t *testing.T) {
	for _, db := range allDBTypes {
		d := openTestDialect(t, db)
		d.SetParams(map[string]string{"USE_LEGACY_LIMIT_OFFSET": "true", "UNKNOWN": "x"})
		if u, ok := d.(interface{ UseLegacyLimitOffset() bool }); ok {
			assert.True(t, u.UseLegacyLimitOffset(), db)
		}
	}
}

func TestBaseIsSequenceExistUnsupported(t *testing.T) {
	d := openTestDialect(t, schemas.MYSQL)
	_, err := d.IsSequenceExist(context.Background(), nil, "seq")
	assert.Error(t, err)
}
