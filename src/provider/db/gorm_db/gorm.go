package gorm_db

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/driver/sqlserver"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	conf "github.com/birukbelay/gocmn/src/config"
	cmn "github.com/birukbelay/gocmn/src/logger"
)

const (
	defaultMaxOpenConns    = 25
	defaultMaxIdleConns    = 5
	defaultConnMaxLifetime = 30 * time.Minute
	defaultConnMaxIdleTime = 5 * time.Minute
)

// NewGormDb connects and calls log.Fatal on failure. Prefer NewGormDbE.
func NewGormDb(config *conf.SqlDbConfig) (*gorm.DB, error) {
	db, err := NewGormDbE(config)
	if err != nil {
		cmn.LogTrace("failed to connect to database:", err.Error())
		log.Fatal(err)
	}
	return db, err
}

// NewGormDbE opens the database, configures the pool and pings it. It never
// logs the connection string (it contains the password) and returns errors
// instead of exiting.
func NewGormDbE(config *conf.SqlDbConfig) (*gorm.DB, error) {
	confg := gorm.Config{
		NowFunc: func() time.Time { return time.Now().UTC() },
	}
	if os.Getenv("ENABLE_GORM_LOGGER") == "" {
		confg.Logger = logger.Default.LogMode(logger.Silent)
	}

	var dial gorm.Dialector
	switch strings.ToLower(config.Driver) {
	case "mysql":
		dsn := config.Username + ":" + config.Password + "@tcp(" + net.JoinHostPort(config.SqlHost, config.SqlPort) + ")/" + config.DbName + "?charset=utf8mb4&collation=utf8mb4_general_ci&parseTime=True&loc=UTC"
		dial = mysql.Open(dsn)
	case "sqlite", "sqllite":
		dial = sqlite.Open(config.DbName)
	case "sqlserver", "mssql":
		q := url.Values{"database": {config.DbName}}
		du := url.URL{
			Scheme:   "sqlserver",
			User:     url.UserPassword(config.Username, config.Password),
			Host:     net.JoinHostPort(config.SqlHost, config.SqlPort),
			RawQuery: q.Encode(),
		}
		dial = sqlserver.Open(du.String())
	case "postgresql", "postgres":
		dial = postgres.Open(PostgresDSN(config))
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", config.Driver)
	}

	db, err := gorm.Open(dial, &confg)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s database %q: %w", config.Driver, config.DbName, err)
	}
	if db == nil {
		return nil, fmt.Errorf("failed to connect to database %q", config.DbName)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(intOr(config.MaxOpenConns, defaultMaxOpenConns))
	sqlDB.SetMaxIdleConns(intOr(config.MaxIdleConns, defaultMaxIdleConns))
	sqlDB.SetConnMaxLifetime(secOr(config.ConnMaxLifetime, defaultConnMaxLifetime))
	sqlDB.SetConnMaxIdleTime(secOr(config.ConnMaxIdleTime, defaultConnMaxIdleTime))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("database ping failed: %w", err)
	}

	cmn.LogTrace("Connection Opened to sql Database", config.DbName)
	return db, nil
}

// PostgresDSN builds a libpq key/value DSN with every value quoted, so
// spaces, quotes and backslashes in passwords are safe.
func PostgresDSN(c *conf.SqlDbConfig) string {
	q := func(v string) string {
		v = strings.ReplaceAll(v, `\`, `\\`)
		v = strings.ReplaceAll(v, `'`, `\'`)
		return "'" + v + "'"
	}
	parts := []string{
		"user=" + q(c.Username),
		"dbname=" + q(c.DbName),
		"password=" + q(c.Password),
		"port=" + q(c.SqlPort),
		"host=" + q(c.SqlHost),
	}
	if c.SSLMode != "" {
		parts = append(parts, "sslmode="+q(c.SSLMode))
	}
	return strings.Join(parts, " ")
}

func intOr(v, d int) int {
	if v > 0 {
		return v
	}
	return d
}

func secOr(v int, d time.Duration) time.Duration {
	if v > 0 {
		return time.Duration(v) * time.Second
	}
	return d
}
