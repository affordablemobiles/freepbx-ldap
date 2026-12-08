package main

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	dbConn *sql.DB
)

// SQLConfig is the MariaDB connection FreePBX should use.
// Net is "unix" for a socket path in Addr, or "tcp" for host:port.
type SQLConfig struct {
	Net    string
	Addr   string
	User   string
	Passwd string
	DBName string
}

func mysqlConfig(cfg SQLConfig) *mysql.Config {
	c := mysql.NewConfig()
	c.User = cfg.User
	c.Passwd = cfg.Passwd
	c.Net = cfg.Net
	c.Addr = cfg.Addr
	c.DBName = cfg.DBName
	c.Timeout = 5 * time.Second
	c.Params = map[string]string{
		"charset": "utf8mb4",
	}
	return c
}

func SQLConnect(cfg SQLConfig) error {
	db, err := sql.Open("mysql", mysqlConfig(cfg).FormatDSN())
	if err != nil {
		return err
	}
	if err = db.Ping(); err != nil {
		db.Close()
		return err
	}
	dbConn = db
	return nil
}

type PhonebookEntry struct {
	Name      string
	Extension string
}

func SQLSearch(sqlQuery string, sqlVals []interface{}) ([]*PhonebookEntry, error) {
	var (
		rows   *sql.Rows
		err    error
		result []*PhonebookEntry = []*PhonebookEntry{}
	)
	rows, err = dbConn.Query(sqlQuery, sqlVals...)
	if err != nil {
		return nil, fmt.Errorf("Database Error: %s", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			name      string
			extension string
		)
		err := rows.Scan(&name, &extension)
		if err != nil {
			return nil, fmt.Errorf("Database Error: %s", err)
		}
		result = append(result, &PhonebookEntry{
			Name:      name,
			Extension: extension,
		})
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("Database Error: %s", err)
	}

	return result, nil
}
