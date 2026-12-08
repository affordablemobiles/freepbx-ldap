package main

import (
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestMySQLDSNUsesUnixSocket(t *testing.T) {
	cfg := mysqlConfig(SQLConfig{
		Net:    "unix",
		Addr:   "/run/mysqld/mysqld.sock",
		User:   "freepbxuser",
		Passwd: "p@ss/word",
		DBName: "asterisk",
	})

	parsed, err := mysql.ParseDSN(cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Net != "unix" || parsed.Addr != "/run/mysqld/mysqld.sock" {
		t.Fatalf("transport = %s %s", parsed.Net, parsed.Addr)
	}
	if parsed.User != "freepbxuser" || parsed.Passwd != "p@ss/word" || parsed.DBName != "asterisk" {
		t.Fatalf("user=%s db=%s", parsed.User, parsed.DBName)
	}
	if !parsed.AllowNativePasswords {
		t.Fatal("native password auth disabled")
	}
	if parsed.Params["charset"] != "utf8mb4" {
		t.Fatalf("params = %#v", parsed.Params)
	}
	if strings.Contains(cfg.FormatDSN(), "@tcp(") {
		t.Fatalf("dsn = %s", cfg.FormatDSN())
	}
}
