package db

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite" // 纯 Go SQLite 驱动，支持无 CGO 跨平台编译
	"gorm.io/gorm"
)

var DB *gorm.DB

// Init 初始化数据库连接并执行迁移
func Init(filePath string) error {
	if filePath == "" {
		filePath = "data.db"
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return fmt.Errorf("创建数据库目录失败: %w", err)
	}

	var err error
	DB, err = gorm.Open(sqlite.Open(filePath), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("连接数据库失败: %w", err)
	}
	if err := Migration(); err != nil {
		return fmt.Errorf("数据库迁移失败: %w", err)
	}
	return nil
}

func Migration() error {
	if err := DB.AutoMigrate(&Setting{}); err != nil {
		return err
	}
	if err := DB.AutoMigrate(&Messages{}); err != nil {
		return err
	}
	if err := DB.AutoMigrate(&Call{}); err != nil {
		return err
	}
	return DB.AutoMigrate(&Values{})
}
