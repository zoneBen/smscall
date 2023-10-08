package db

import (
	"flag"
	"fmt"
	"gorm.io/driver/sqlite" // Sqlite driver based on CGO
	// "github.com/glebarez/sqlite" // Pure go SQLite driver, checkout https://github.com/glebarez/sqlite for details
	"gorm.io/gorm"
)

var DB *gorm.DB

func init() {
	var err error
	var filePath string
	flag.StringVar(&filePath, "f", "./data.db", "数据库存放地址")
	flag.Parse()
	DB, err = gorm.Open(sqlite.Open(filePath), &gorm.Config{})
	if err != nil {
		fmt.Printf("连接数据库失败")
	}
	Migration()
}

func Migration() {

	DB.AutoMigrate(&Setting{})
	DB.AutoMigrate(&Messages{})
	DB.AutoMigrate(&Call{})
	DB.AutoMigrate(&Values{})
}
