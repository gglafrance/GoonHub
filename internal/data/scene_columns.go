package data

import (
	"strings"
	"sync"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

var (
	sceneColumnsOnce sync.Once
	sceneColumnNames []string
)

// SceneColumns returns the select list of the Scene model's columns qualified with the
// given table alias, for raw queries that would otherwise use "alias.*" and load the
// fingerprint columns that Scene does not map.
func SceneColumns(db *gorm.DB, alias string) string {
	sceneColumnsOnce.Do(func() {
		s, err := schema.Parse(&Scene{}, &sync.Map{}, db.NamingStrategy)
		if err != nil {
			return
		}
		sceneColumnNames = s.DBNames
	})
	if len(sceneColumnNames) == 0 {
		return alias + ".*"
	}
	parts := make([]string, len(sceneColumnNames))
	for i, c := range sceneColumnNames {
		parts[i] = alias + `."` + c + `"`
	}
	return strings.Join(parts, ", ")
}
