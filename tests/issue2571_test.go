// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tests

import (
	"testing"

	"xorm.io/xorm"
	"xorm.io/xorm/contexts"

	"github.com/stretchr/testify/assert"
)

type Issue2571Foo struct {
	Id   int64
	Name string
}

type Issue2571Ext struct {
	Id    int64
	FooId int64
	Ext   string
}

type Issue2571Group struct {
	Issue2571Foo `xorm:"extends"`
	Ext          string
}

// The statement (Table/Alias/Join/...) is reset after every executed query,
// so a Find that follows a Count on the same session must rebuild it, or use
// FindAndCount which keeps the statement for both queries.
func TestIssue2571ContextCacheFindWithJoin(t *testing.T) {
	assert.NoError(t, PrepareEngine())
	assertSync(t, new(Issue2571Foo), new(Issue2571Ext))

	_, err := testEngine.Insert(&Issue2571Foo{Name: "a"}, &Issue2571Foo{Name: "b"})
	assert.NoError(t, err)
	_, err = testEngine.Insert(&Issue2571Ext{FooId: 1, Ext: "x"})
	assert.NoError(t, err)

	cache := contexts.NewMemoryContextCache()
	sess := testEngine.NewSession()
	defer sess.Close()

	build := func() *xorm.Session {
		return sess.Table(new(Issue2571Foo)).Alias("t").
			Join("LEFT", "issue2571_ext", "`issue2571_ext`.`foo_id` = `t`.`id`").
			ContextCache(cache)
	}

	// rebuilding the statement for each query works
	cnt, err := build().Count(&Issue2571Group{})
	assert.NoError(t, err)
	assert.EqualValues(t, 2, cnt)

	var groups []Issue2571Group
	assert.NoError(t, build().Limit(10, 0).Find(&groups))
	assert.Len(t, groups, 2)

	// FindAndCount reuses the statement for both queries
	groups = nil
	cnt, err = build().Limit(1, 0).FindAndCount(&groups)
	assert.NoError(t, err)
	assert.EqualValues(t, 2, cnt)
	assert.Len(t, groups, 1)

	// without rebuilding, the statement was reset and the table name is
	// derived from the bean, which is the reported "table doesn't exist"
	groups = nil
	assert.Error(t, sess.ContextCache(cache).Find(&groups))
}
