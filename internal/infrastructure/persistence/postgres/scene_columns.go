package postgres

import (
	"reflect"

	"goonhub/internal/data"

	"gorm.io/gorm"
)

var sceneType = reflect.TypeOf(data.Scene{})

// registerSceneColumns makes every builder query that loads data.Scene rows list the
// model's columns instead of sending SELECT *. The scenes table also holds the
// audio/visual fingerprints (about 12 KB per row, most of the table size), which are not
// part of data.Scene: with SELECT * Postgres would still detoast and send them for every
// row. Queries with an explicit Select are left alone.
func registerSceneColumns(db *gorm.DB) error {
	return db.Callback().Query().Before("gorm:query").Register("goonhub:scene_columns", func(tx *gorm.DB) {
		stmt := tx.Statement
		if stmt.Schema == nil || stmt.Schema.Table != "scenes" || len(stmt.Selects) > 0 || len(stmt.Omits) > 0 {
			return
		}
		if stmt.SQL.Len() > 0 || !loadsScenes(stmt.ReflectValue) {
			return
		}
		// Any omit makes gorm list the schema columns (qualified with the table name).
		// The fingerprint columns are not in the schema, so this omit changes nothing else.
		stmt.Omits = append(stmt.Omits, "audio_fingerprint")
	})
}

// loadsScenes reports whether the destination is a data.Scene, a slice or array of them,
// or pointers to them.
func loadsScenes(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	t := v.Type()
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		t = t.Elem()
		for t.Kind() == reflect.Ptr {
			t = t.Elem()
		}
	}
	return t == sceneType
}
