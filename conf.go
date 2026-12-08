package main

import (
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"strings"
)

// Socket paths used by current FreePBX installs. Debian / FreePBX 17 listens
// on /run/mysqld/mysqld.sock. The Sangoma distro uses the MariaDB default
// under /var/lib/mysql. /tmp/mysql.sock is a symlink some installers add.
var defaultSocketPaths = []string{
	"/run/mysqld/mysqld.sock",
	"/var/run/mysqld/mysqld.sock",
	"/var/lib/mysql/mysql.sock",
	"/tmp/mysql.sock",
}

const fallbackSocket = "/run/mysqld/mysqld.sock"

func loadSQLConfig() (SQLConfig, error) {
	confPath := "/etc/freepbx.conf"
	if v, ok := os.LookupEnv("FREEPBX_CONF"); ok && v != "" {
		confPath = v
	}

	amp := map[string]string{}
	data, err := ioutil.ReadFile(confPath)
	switch {
	case err == nil:
		amp = parseAmpConf(string(data))
		if _, ok := amp["AMPDBUSER"]; !ok {
			log.Printf("Read %s but found no AMPDBUSER assignment", confPath)
		}
	case os.IsNotExist(err):
		log.Printf("No %s; using environment variables or defaults", confPath)
	default:
		return SQLConfig{}, fmt.Errorf("read %s: %v", confPath, err)
	}

	socketEnv, _ := os.LookupEnv("FREEPBX_SQLSOCKET")
	serverEnv, _ := os.LookupEnv("FREEPBX_SQLSERVER")
	netName, addr := chooseTransport(
		socketEnv,
		serverEnv,
		amp["AMPDBSOCK"],
		amp["AMPDBHOST"],
		amp["AMPDBPORT"],
		existingSockets(defaultSocketPaths),
	)

	return SQLConfig{
		Net:    netName,
		Addr:   addr,
		User:   envOrAmp("FREEPBX_SQLUSER", "AMPDBUSER", amp, "freepbxuser"),
		Passwd: envOrAmp("FREEPBX_SQLPASS", "AMPDBPASS", amp, ""),
		DBName: envOrAmp("FREEPBX_SQLDB", "AMPDBNAME", amp, "asterisk"),
	}, nil
}

func envOrAmp(envKey, ampKey string, amp map[string]string, fallback string) string {
	if v, ok := os.LookupEnv(envKey); ok {
		return v
	}
	if v, ok := amp[ampKey]; ok {
		return v
	}
	return fallback
}

// chooseTransport picks a Unix socket unless a TCP server is requested.
//
// MariaDB treats the account host "localhost" as the Unix socket. FreePBX
// creates freepbxuser@localhost and sets AMPDBHOST=localhost, so a TCP
// connection to 127.0.0.1 does not match that account.
func chooseTransport(socketEnv, serverEnv, ampSock, ampHost, ampPort string, sockets []string) (string, string) {
	if socketEnv != "" {
		return "unix", socketEnv
	}
	if serverEnv != "" {
		return "tcp", normalizeTCP(serverEnv)
	}
	if ampSock != "" {
		return "unix", ampSock
	}
	if host := strings.TrimSpace(ampHost); host != "" && !isLocalSocketHost(host) {
		return "tcp", normalizeTCPHost(host, ampPort)
	}
	if len(sockets) > 0 {
		return "unix", sockets[0]
	}
	return "unix", fallbackSocket
}

func isLocalSocketHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "localhost", "localhost.localdomain":
		return true
	default:
		return false
	}
}

func normalizeTCP(server string) string {
	server = strings.TrimSpace(server)
	if server == "" {
		return "127.0.0.1:3306"
	}
	if strings.Contains(server, ":") {
		return server
	}
	return server + ":3306"
}

func normalizeTCPHost(host, port string) string {
	host = strings.TrimSpace(host)
	if strings.Contains(host, ":") {
		return host
	}
	port = strings.TrimSpace(port)
	if port == "" {
		port = "3306"
	}
	return host + ":" + port
}

func existingSockets(paths []string) []string {
	found := []string{}
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if fi.Mode()&os.ModeSocket != 0 {
			found = append(found, p)
		}
	}
	return found
}

// parseAmpConf reads $amp_conf["KEY"] = "value"; assignments from freepbx.conf.
// The file is PHP, but the database settings are plain assignments written by
// fwconsole, so the service does not need a PHP interpreter.
func parseAmpConf(src string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "/*") || strings.HasPrefix(line, "*") {
			continue
		}
		key, val, ok := parseAmpAssign(line)
		if ok {
			out[key] = val
		}
	}
	return out
}

func parseAmpAssign(line string) (string, string, bool) {
	const prefix = "$amp_conf"
	if !strings.HasPrefix(line, prefix) {
		return "", "", false
	}
	rest := strings.TrimSpace(line[len(prefix):])
	if !strings.HasPrefix(rest, "[") {
		return "", "", false
	}
	rest = strings.TrimSpace(rest[1:])

	key, rest, ok := parseQuoted(rest)
	if !ok {
		return "", "", false
	}
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, "]") {
		return "", "", false
	}
	rest = strings.TrimSpace(rest[1:])
	if !strings.HasPrefix(rest, "=") {
		return "", "", false
	}
	rest = strings.TrimSpace(rest[1:])
	if rest == "" {
		return "", "", false
	}

	var val string
	if rest[0] == '"' || rest[0] == '\'' {
		val, rest, ok = parseQuoted(rest)
		if !ok {
			return "", "", false
		}
	} else {
		i := strings.IndexByte(rest, ';')
		if i < 0 {
			return "", "", false
		}
		val = strings.TrimSpace(rest[:i])
		rest = rest[i:]
	}
	if !strings.HasPrefix(strings.TrimSpace(rest), ";") {
		return "", "", false
	}
	return key, val, true
}

// parseQuoted parses one PHP single- or double-quoted string.
func parseQuoted(s string) (string, string, bool) {
	if s == "" {
		return "", "", false
	}
	quote := s[0]
	if quote != '"' && quote != '\'' {
		return "", "", false
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			n := s[i+1]
			if quote == '\'' {
				if n == '\\' || n == '\'' {
					b.WriteByte(n)
					i++
					continue
				}
			} else if n == '\\' || n == '\'' || n == '"' {
				b.WriteByte(n)
				i++
				continue
			}
			b.WriteByte('\\')
			continue
		}
		if c == quote {
			return b.String(), s[i+1:], true
		}
		b.WriteByte(c)
	}
	return "", "", false
}
