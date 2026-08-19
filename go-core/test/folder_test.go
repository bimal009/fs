package test

import (
	"os"
	"testing"

	"github.com/bimal009/distributed-file-system/cmd/coordinator"
	"github.com/bimal009/distributed-file-system/configs"
)

func TestFolder(t *testing.T) {
	for _, node := range configs.StorageNodes {
		stat, err := coordinator.FindOrCreateDirs(node.StoragePath, node.Address)
		if err != nil {
			t.Fatal(err)
		}

		if !stat.IsDirectory {
			t.Fatalf("%s exists but is not a directory", node.StoragePath)
		}

		info, err := os.Stat(node.StoragePath)
		if err != nil {
			t.Fatalf("folder %s was not created: %v", node.StoragePath, err)
		}

		if !info.IsDir() {
			t.Fatalf("%s exists but is not a directory", node.StoragePath)
		}
	}
}
