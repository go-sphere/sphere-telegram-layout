package client

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	atlas "ariga.io/atlas/sql/schema"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/sql/schema"
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/database/ent"
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/database/ent/migrate"
	"github.com/go-sphere/sphere/infra/sqlite"
	_ "github.com/go-sql-driver/mysql"
)

func init() {
	sqlite.Register(dialect.SQLite)
}

type Config struct {
	Type  string `json:"type" yaml:"type"`
	Path  string `json:"path" yaml:"path"`
	Debug bool   `json:"debug" yaml:"debug"`
	// AutoMigrateDrop enables Ent WithDropColumn/WithDropIndex on startup.
	// Leave false in production: removing or renaming a field would otherwise
	// drop its column and indexes, which discards data.
	AutoMigrateDrop bool `json:"auto_migrate_drop" yaml:"auto_migrate_drop"`
}

func NewDataBaseClient(config Config) (*ent.Client, error) {
	if config.Type == dialect.SQLite {
		if err := ensureSQLiteDir(config.Path); err != nil {
			return nil, err
		}
	}
	client, err := ent.Open(config.Type, config.Path)
	if err != nil {
		return nil, err
	}
	var migrateOpts []schema.MigrateOption
	if config.AutoMigrateDrop {
		migrateOpts = append(migrateOpts,
			migrate.WithDropIndex(true),
			migrate.WithDropColumn(true),
		)
	} else if config.Type == dialect.SQLite {
		migrateOpts = append(migrateOpts, schema.WithDiffHook(keepRemoved))
	}
	err = client.Schema.Create(context.Background(), migrateOpts...)
	if err != nil {
		return nil, errors.Join(err, client.Close())
	}
	if config.Debug {
		client = client.Debug()
	}
	return client, nil
}

// keepRemoved adds the columns and indexes that only the database has to the
// tables that change. For most changes SQLite writes a new table from its
// definition and drops the old one, so what is not in the definition is lost,
// even though no change says that it is dropped.
func keepRemoved(next schema.Differ) schema.Differ {
	return schema.DiffFunc(func(current, desired *atlas.Schema) ([]atlas.Change, error) {
		changes, err := next.Diff(current, desired)
		if err != nil {
			return nil, err
		}
		for _, change := range changes {
			modify, ok := change.(*atlas.ModifyTable)
			if !ok {
				continue
			}
			old, ok := current.Table(modify.T.Name)
			if !ok {
				continue
			}
			for _, column := range old.Columns {
				if _, ok := modify.T.Column(column.Name); ok {
					continue
				}
				if column.Default == nil {
					// New rows no longer have a value for it.
					column.Type.Null = true
				}
				modify.T.Columns = append(modify.T.Columns, column)
			}
			for _, index := range old.Indexes {
				if _, ok := modify.T.Index(index.Name); !ok {
					modify.T.Indexes = append(modify.T.Indexes, index)
				}
			}
		}
		return changes, nil
	})
}

func ensureSQLiteDir(dsn string) error {
	pathPart, queryPart, _ := strings.Cut(dsn, "?")
	if query, err := url.ParseQuery(queryPart); err == nil && query.Get("mode") == "memory" {
		return nil
	}
	pathPart = strings.TrimPrefix(pathPart, "file:")
	if strings.HasPrefix(pathPart, "//localhost/") {
		pathPart = strings.TrimPrefix(pathPart, "//localhost")
	}
	if pathPart == "" || pathPart == ":memory:" {
		return nil
	}
	cleanPath := filepath.Clean(pathPart)
	dir := filepath.Dir(cleanPath)
	if dir == "" || dir == "." {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}
