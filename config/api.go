package config

import (
	"time"

	"github.com/kelseyhightower/envconfig"
)

type ServerConfig struct {
	Name              string        `default:"vdms_api"`
	Host              string        `default:"127.0.0.1"`
	Port              string        `default:"8080"`
	FrontendOrigin    string        `split_words:"true" default:"http://localhost:3000"`
	UploadDir         string        `split_words:"true" default:"./uploads"`
	ReadHeaderTimeout time.Duration `split_words:"true" default:"5s"`
	GracefulTimeout   time.Duration `split_words:"true" default:"5s"`
	Environment       string        `default:"development"`
}

func API() ServerConfig {
	var api ServerConfig
	envconfig.MustProcess("API", &api)
	return api
}
