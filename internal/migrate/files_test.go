package migrate

import (
	"reflect"
	"testing"
)

func TestLoadFiles(t *testing.T) {
	files, err := loadFiles()
	if err != nil {
		t.Fatalf("loadFiles() error = %v", err)
	}

	if want := []int64{1, 2, 3, 4}; !reflect.DeepEqual(files.versions, want) {
		t.Errorf("versions = %v, want %v", files.versions, want)
	}
	for _, version := range files.versions {
		if files.up[version] == "" {
			t.Errorf("missing up migration for version %d", version)
		}
		if files.down[version] == "" {
			t.Errorf("missing down migration for version %d", version)
		}
	}
}

func TestQueryNames(t *testing.T) {
	for _, name := range []string{
		"schema_migrations_create",
		"migration_lock_acquire",
		"migration_lock_release",
		"migration_applied_list",
		"migration_latest_version",
		"migration_version_record",
		"migration_version_delete",
	} {
		if query(name) == "" {
			t.Errorf("query %q is empty", name)
		}
	}
}
