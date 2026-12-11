package config

import (
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Database struct {
	Driver                 string `required:"true"`
	Host                   string `default:"localhost"`
	Port                   uint16 `default:"3306"`
	Name                   string
	User                   string
	Pass                   string
	SSLMode                string        `split_words:"true" default:"disable"`
	CreateDatabase         bool          `split_words:"true" default:"false"`
	MigrateOnStartup       bool          `split_words:"true" default:"true"`
	MaxConnectionPool      int           `split_words:"true" default:"10"`
	MaxIdleConnections     int           `split_words:"true" default:"5"`
	ConnectionsMaxLifeTime time.Duration `split_words:"true" default:"5m"`
}

func NewStore() Database {
	var database Database
	envconfig.MustProcess("DB", &database)
	return database
}
