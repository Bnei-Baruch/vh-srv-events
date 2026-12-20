package repo

import (
	"reflect"
	"testing"
)

func assertQuery(t *testing.T, wantSQL string, wantArgs []interface{}, sql string, args []interface{}) {
	t.Helper()
	if sql != wantSQL {
		t.Errorf("sql = %q, want %q", sql, wantSQL)
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("args = %v, want %v", args, wantArgs)
	}
}

func TestColumns_InsertNumbersPlaceholdersInOrder(t *testing.T) {
	var c columns
	c.set("a", "x")
	c.set("b", "y")

	sql, args := c.insert("t")

	assertQuery(t, "INSERT INTO t (a,b) VALUES ($1,$2)", []interface{}{"x", "y"}, sql, args)
}

func TestColumns_UpdatePutsTheWhereValueLast(t *testing.T) {
	var c columns
	c.set("a", "x")
	c.set("b", "y")

	sql, args := c.update("t", "id", 9)

	assertQuery(t, "UPDATE t SET a=$1,b=$2 WHERE id=$3", []interface{}{"x", "y", 9}, sql, args)
}

func TestSetIf_SkipsANilPointer(t *testing.T) {
	var c columns
	name := "n"
	setIf(&c, "name", &name)
	setIf[string](&c, "logo", nil)

	sql, args := c.insert("t")

	assertQuery(t, "INSERT INTO t (name) VALUES ($1)", []interface{}{"n"}, sql, args)
}

func TestColumns_EmptyWhenNothingSet(t *testing.T) {
	var c columns
	setIf[int](&c, "a", nil)

	if !c.empty() {
		t.Errorf("empty() = false after only nil values")
	}
}

// Placeholders added after setClause continue the numbering, as a WHERE
// clause with more than one condition needs.
func TestColumns_ArgsAddedAfterSetClauseContinueTheNumbering(t *testing.T) {
	var c columns
	c.set("a", "x")
	c.set("b", "y")

	set := c.setClause()
	first, second := c.args.add(7), c.args.add(8)

	if set != "a=$1,b=$2" || first != "$3" || second != "$4" {
		t.Errorf("got %q, %q, %q; want a=$1,b=$2, $3, $4", set, first, second)
	}
	if want := (sqlArgs{"x", "y", 7, 8}); !reflect.DeepEqual(c.args, want) {
		t.Errorf("args = %v, want %v", c.args, want)
	}
}
