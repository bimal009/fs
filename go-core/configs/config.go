package configs

import (
	"log"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	App      App
	Database Database
}

type App struct {
	Port           string   `env:"PORT" envDefault:"8080"`
	Env            string   `env:"APP_ENV" envDefault:"production"`
	AllowedOrigins []string `env:"ALLOWED_ORIGINS" envDefault:"http://localhost:3000"`
}

type Database struct {
	URL string `env:"DATABASE_URL" envDefault:"postgres://user:password@localhost:5432/dbname"`
}

type Node struct {
	ID          string
	Address     string
	StoragePath string
}

var StorageNodes = []Node{
	{
		ID:          "nodeone",
		Address:     "localhost:9091",
		StoragePath: "uploads/nodeone",
	},
	{
		ID:          "nodetwo",
		Address:     "localhost:9092",
		StoragePath: "uploads/nodetwo",
	},
	{
		ID:          "nodethree",
		Address:     "localhost:9093",
		StoragePath: "uploads/nodethree",
	},
	{
		ID:          "nodefour",
		Address:     "localhost:9094",
		StoragePath: "uploads/nodefour",
	},
	{
		ID:          "nodefive",
		Address:     "localhost:9095",
		StoragePath: "uploads/nodefive",
	},
	{
		ID:          "nodesix",
		Address:     "localhost:9096",
		StoragePath: "uploads/nodesix",
	},
	{
		ID:          "nodeseven",
		Address:     "localhost:9097",
		StoragePath: "uploads/nodeseven",
	},
	{
		ID:          "nodeeight",
		Address:     "localhost:9098",
		StoragePath: "uploads/nodeeight",
	},
	{
		ID:          "nodenine",
		Address:     "localhost:9099",
		StoragePath: "uploads/nodenine",
	},
	{
		ID:          "nodeten",
		Address:     "localhost:9100",
		StoragePath: "uploads/nodeten",
	},
}

func NodeByStoragePath(path string) (Node, bool) {
	for _, n := range StorageNodes {
		if n.StoragePath == path {
			return n, true
		}
	}
	return Node{}, false
}

func MustLoadConfig() *Config {
	var cfg Config

	if err := env.Parse(&cfg); err != nil {
		log.Fatal(err)
	}

	return &cfg
}
