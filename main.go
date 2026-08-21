// gd-demo-3-addons is step 3 of the git-deploy demo: backing services. Its page
// reports what it can reach — a visit counter in the PostgreSQL add-on, a hit
// counter in the redis one — and names the command that is missing when it can
// reach nothing.
package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
)

const version = "v1"

func main() {
	log.Printf("gd-demo-3-addons %s starting on :8080", version)
	logStartup()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")

		hostname, _ := os.Hostname()
		printf(w, "gd-demo-3-addons %s (pod %s)\n", version, hostname)
		printf(w, "\nStep 3 of the git-deploy demo: ask for a backing service, get a URL\n")
		printf(w, "injected into this process. The credentials inside it were never yours\n")
		printf(w, "to handle — and are masked below for the same reason.\n")

		printf(w, "\n== PostgreSQL add-on ==\n")
		printf(w, "DATABASE_URL: %s\n", injected("DATABASE_URL"))
		printf(w, "%s\n", postgresStatus())

		printf(w, "\n== Redis add-on ==\n")
		printf(w, "REDIS_URL: %s\n", injected("REDIS_URL"))
		printf(w, "%s\n", redisStatus())

		log.Printf("%s %s from %s (%s)", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start).Round(time.Millisecond))
	})

	log.Fatal(http.ListenAndServe(":8080", nil))
}

// printf writes one line of the page, discarding the write error on purpose: a
// client hanging up mid-response is this server's normal weather, and there is
// nothing left to send it.
func printf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// logStartup says which add-ons the app can see, so `git-deploy logs` shows the
// application restarting with a new URL the moment an add-on is attached.
func logStartup() {
	for _, name := range []string{"DATABASE_URL", "REDIS_URL"} {
		if v := os.Getenv(name); v != "" {
			log.Printf("%s is set (%s)", name, maskURL(v))
		} else {
			log.Printf("%s is not set", name)
		}
	}
}

// injected renders a connection URL with its password hidden, or says it is
// absent — the "before" state of the demo is worth showing too.
func injected(name string) string {
	v := os.Getenv(name)
	if v == "" {
		return "(not injected)"
	}
	return maskURL(v)
}

var urlPassword = regexp.MustCompile(`(://[^:/@]+:)[^@]+@`)

func maskURL(v string) string {
	return urlPassword.ReplaceAllString(v, "$1***@")
}

// db is opened once: sql.DB pools and reconnects by itself afterwards.
var (
	dbOnce sync.Once
	db     *sql.DB
	dbErr  error
)

// postgresStatus increments and reports a visit counter in the add-on database
// — proof the injected DATABASE_URL actually reaches PostgreSQL, and that the
// data survives a restart of the application.
func postgresStatus() string {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return "(not attached — try: git-deploy addon add postgresql)"
	}
	dbOnce.Do(func() {
		db, dbErr = sql.Open("postgres", dsn)
		if dbErr == nil {
			db.SetConnMaxLifetime(time.Minute)
			_, dbErr = db.Exec(`CREATE TABLE IF NOT EXISTS visits (id int PRIMARY KEY, count bigint NOT NULL)`)
		}
		if dbErr != nil {
			log.Printf("postgres setup failed: %v", dbErr)
		}
	})
	if dbErr != nil {
		return fmt.Sprintf("error: %v", dbErr)
	}
	var count int64
	err := db.QueryRow(`INSERT INTO visits (id, count) VALUES (1, 1)
		ON CONFLICT (id) DO UPDATE SET count = visits.count + 1
		RETURNING count`).Scan(&count)
	if err != nil {
		log.Printf("postgres query failed: %v", err)
		return fmt.Sprintf("error: %v", err)
	}
	return fmt.Sprintf("connected — %d visits recorded in the database", count)
}

// redisStatus increments a counter through a minimal RESP exchange, keeping the
// demo free of a redis client dependency.
func redisStatus() string {
	rawURL := os.Getenv("REDIS_URL")
	if rawURL == "" {
		return "(not attached — try: git-deploy addon add redis)"
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	conn, err := net.DialTimeout("tcp", u.Host, 2*time.Second)
	if err != nil {
		log.Printf("redis dial failed: %v", err)
		return fmt.Sprintf("error: %v", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := fmt.Fprintf(conn, "*2\r\n$4\r\nINCR\r\n$4\r\nhits\r\n"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	reply, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	reply = strings.TrimSpace(reply)
	if !strings.HasPrefix(reply, ":") {
		return fmt.Sprintf("unexpected reply %q", reply)
	}
	return fmt.Sprintf("connected — %s hits counted in redis (a cache: this one is ephemeral)", strings.TrimPrefix(reply, ":"))
}
