// Copyright 2017 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tests

import (
	"strconv"
	"testing"
	"time"

	"xorm.io/xorm/convert"
	"xorm.io/xorm/schemas"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecAndQuery(t *testing.T) {
	assert.NoError(t, PrepareEngine())

	type UserinfoQuery struct {
		Uid  int
		Name string
	}

	assert.NoError(t, testEngine.Sync(new(UserinfoQuery)))

	res, err := testEngine.Exec("INSERT INTO "+testEngine.TableName("`userinfo_query`", true)+" (`uid`, `name`) VALUES (?, ?)", 1, "user")
	assert.NoError(t, err)
	cnt, err := res.RowsAffected()
	assert.NoError(t, err)
	assert.EqualValues(t, 1, cnt)

	results, err := testEngine.Query("select * from " + testEngine.Quote(testEngine.TableName("userinfo_query", true)))
	assert.NoError(t, err)
	assert.EqualValues(t, 1, len(results))
	id, err := strconv.Atoi(string(results[0]["uid"]))
	assert.NoError(t, err)
	assert.EqualValues(t, 1, id)
	assert.Equal(t, "user", string(results[0]["name"]))
}

func TestExecTime(t *testing.T) {
	assert.NoError(t, PrepareEngine())

	type UserinfoExecTime struct {
		Uid     int
		Name    string
		Created time.Time
	}

	assert.NoError(t, testEngine.Sync(new(UserinfoExecTime)))
	now := time.Now()
	res, err := testEngine.Exec("INSERT INTO "+testEngine.TableName("`userinfo_exec_time`", true)+" (`uid`, `name`, `created`) VALUES (?, ?, ?)", 1, "user", now)
	assert.NoError(t, err)
	cnt, err := res.RowsAffected()
	assert.NoError(t, err)
	assert.EqualValues(t, 1, cnt)

	results, err := testEngine.QueryString("SELECT * FROM " + testEngine.Quote(testEngine.TableName("userinfo_exec_time", true)))
	assert.NoError(t, err)
	assert.EqualValues(t, 1, len(results))
	assert.EqualValues(t, now.In(testEngine.GetTZLocation()).Format("2006-01-02 15:04:05"), results[0]["created"])

	var uet UserinfoExecTime
	has, err := testEngine.Where("`uid`=?", 1).Get(&uet)
	assert.NoError(t, err)
	assert.True(t, has)
	assert.EqualValues(t, now.In(testEngine.GetTZLocation()).Format("2006-01-02 15:04:05"), uet.Created.Format("2006-01-02 15:04:05"))
}

// TestExecTimeArgPostgres checks that a time argument of a raw SQL keeps its
// fraction and offset for both timestamp and timestamptz columns (#2617).
func TestExecTimeArgPostgres(t *testing.T) {
	require.NoError(t, PrepareEngine())
	if testEngine.Dialect().URI().DBType != schemas.POSTGRES {
		t.Skip("only for postgres")
	}

	oldTZ := testEngine.GetTZDatabase()
	testEngine.SetTZDatabase(time.FixedZone("UTC+9", 9*60*60))
	defer testEngine.SetTZDatabase(oldTZ)

	table := testEngine.Quote(testEngine.TableName("exec_time_arg", true))
	_, err := testEngine.Exec("DROP TABLE IF EXISTS " + table)
	require.NoError(t, err)
	_, err = testEngine.Exec("CREATE TABLE " + table + " (id int, ts timestamp, tstz timestamptz)")
	require.NoError(t, err)
	defer testEngine.Exec("DROP TABLE IF EXISTS " + table)

	v := time.Date(2024, 1, 2, 3, 4, 5, 123456000, time.UTC)
	_, err = testEngine.Exec("INSERT INTO "+table+" (id, ts, tstz) VALUES (1, ?, ?)", v, &v)
	require.NoError(t, err)

	// Check the database wall time and the UTC instant independently of argument conversion.
	results, err := testEngine.QueryString("SELECT id FROM " + table +
		" WHERE ts = TIMESTAMP '2024-01-02 12:04:05.123456'" +
		" AND tstz = TIMESTAMPTZ '2024-01-02 03:04:05.123456+00'")
	require.NoError(t, err)
	assert.Len(t, results, 1)

	// the same argument finds the rows again
	for _, col := range []string{"ts", "tstz"} {
		results, err = testEngine.QueryString("SELECT id FROM "+table+" WHERE "+col+" = ?", v)
		assert.NoError(t, err)
		assert.Len(t, results, 1, col)
	}
}

type ConversionData struct {
	MyData string
}

var _ convert.Conversion = new(ConversionData)

func (c ConversionData) ToDB() ([]byte, error) {
	return []byte(c.MyData), nil
}

func (c *ConversionData) FromDB(bs []byte) error {
	if bs != nil {
		c.MyData = string(bs)
	}
	return nil
}

func TestExecCustomTypes(t *testing.T) {
	assert.NoError(t, PrepareEngine())

	type UserinfoExec struct {
		Uid  int
		Name string
		Data string
	}

	assert.NoError(t, testEngine.Sync2(new(UserinfoExec)))

	res, err := testEngine.Exec("INSERT INTO "+testEngine.TableName("`userinfo_exec`", true)+" (`uid`, `name`,`data`) VALUES (?, ?, ?)",
		1, "user", ConversionData{"data"})
	assert.NoError(t, err)
	cnt, err := res.RowsAffected()
	assert.NoError(t, err)
	assert.EqualValues(t, 1, cnt)

	results, err := testEngine.QueryString("select * from " + testEngine.TableName("`userinfo_exec`", true))
	assert.NoError(t, err)
	assert.EqualValues(t, 1, len(results))
	id, err := strconv.Atoi(results[0]["uid"])
	assert.NoError(t, err)
	assert.EqualValues(t, 1, id)
	assert.Equal(t, "user", results[0]["name"])
	assert.EqualValues(t, "data", results[0]["data"])
}
