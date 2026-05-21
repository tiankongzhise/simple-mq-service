package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func CheckPGMQ(ctx context.Context, database *sql.DB) error {
	var schemaExists bool
	if err := database.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'pgmq')`).Scan(&schemaExists); err != nil {
		return err
	}
	if !schemaExists {
		return errors.New("未找到 pgmq schema，请先在 PostgreSQL 中安装并启用 PGMQ 扩展")
	}

	required := []string{
		"create",
		"drop_queue",
		"send",
		"read",
		"read_with_poll",
		"read_grouped",
		"read_grouped_with_poll",
		"delete",
		"archive",
		"purge_queue",
		"metrics",
		"set_vt",
	}
	for _, fn := range required {
		var exists bool
		err := database.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM pg_proc p
				JOIN pg_namespace n ON n.oid = p.pronamespace
				WHERE n.nspname = 'pgmq' AND p.proname = $1
			)
		`, fn).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("PGMQ 缺少必要函数 pgmq.%s", fn)
		}
	}
	return nil
}
