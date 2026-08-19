package coordinator

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bimal009/distributed-file-system/configs"
)

type FolderStats struct {
	Name        string      `json:"name"`
	Path        string      `json:"path"`
	Address     string      `json:"address"`
	IsDirectory bool        `json:"is_directory"`
	Size        int64       `json:"size"`
	Permissions os.FileMode `json:"permissions"`
	ModifiedAt  time.Time   `json:"modified_at"`
}

type HealthStats struct {
	Address   string        `json:"address"`
	IsHealthy bool          `json:"is_healthy"`
	Stats     []FolderStats `json:"stats"`
	Error     error         `json:"error,omitempty"`
	Path      string        `json:"path"`
}

func FindOrCreateDirs(path, addr string) (FolderStats, error) {
	info, err := os.Stat(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return FolderStats{}, err
		}

		if err := os.MkdirAll(path, 0755); err != nil {
			return FolderStats{}, err
		}

		info, err = os.Stat(path)
		if err != nil {
			return FolderStats{}, err
		}
	}

	return FolderStats{
		Name:        info.Name(),
		Path:        path,
		IsDirectory: info.IsDir(),
		Size:        info.Size(),
		Permissions: info.Mode().Perm(),
		ModifiedAt:  info.ModTime(),
		Address:     addr,
	}, nil
}

func FindRunningHealthyNodes(nodes []configs.Node) ([]HealthStats, error) {
	var (
		healthStats []HealthStats
		mu          sync.Mutex
		wg          sync.WaitGroup
	)

	for _, node := range nodes {
		wg.Add(1)

		go func(node configs.Node) {
			defer wg.Done()

			conn, err := net.DialTimeout("tcp", node.Address, 2*time.Second)
			if err != nil {
				mu.Lock()
				healthStats = append(healthStats, HealthStats{
					Address:   node.Address,
					IsHealthy: false,
					Error:     err,
					Path:      node.StoragePath,
				})
				mu.Unlock()
				return
			}
			defer conn.Close()

			if _, err := conn.Write([]byte("PING\n")); err != nil {
				mu.Lock()
				healthStats = append(healthStats, HealthStats{
					Address:   node.Address,
					IsHealthy: false,
					Error:     err,
					Path:      node.StoragePath,
				})
				mu.Unlock()
				return
			}

			if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
				mu.Lock()
				healthStats = append(healthStats, HealthStats{
					Address:   node.Address,
					IsHealthy: false,
					Error:     err,
					Path:      node.StoragePath,
				})
				mu.Unlock()
				return
			}

			buffer := make([]byte, 1024)
			n, err := conn.Read(buffer)
			if err != nil {
				mu.Lock()
				healthStats = append(healthStats, HealthStats{
					Address:   node.Address,
					IsHealthy: false,
					Error:     err,
					Path:      node.StoragePath,
				})
				mu.Unlock()
				return
			}

			response := strings.TrimSpace(string(buffer[:n]))
			if response != "PONG" {
				mu.Lock()
				healthStats = append(healthStats, HealthStats{
					Address:   node.Address,
					IsHealthy: false,
					Error:     errors.New("pong response not received"),
					Path:      node.StoragePath,
				})
				mu.Unlock()
				return
			}

			stat, err := FindOrCreateDirs(node.StoragePath, node.Address)
			if err != nil {
				mu.Lock()
				healthStats = append(healthStats, HealthStats{
					Address:   node.Address,
					IsHealthy: false,
					Error:     err,
					Path:      node.StoragePath,
				})
				mu.Unlock()
				return
			}

			jsonData, err := json.Marshal(stat)
			if err != nil {
				mu.Lock()
				healthStats = append(healthStats, HealthStats{
					Address:   node.Address,
					IsHealthy: false,
					Error:     err,
					Path:      node.StoragePath,
				})
				mu.Unlock()
				return
			}

			if _, err := conn.Write(jsonData); err != nil {
				mu.Lock()
				healthStats = append(healthStats, HealthStats{
					Address:   node.Address,
					IsHealthy: false,
					Error:     err,
					Path:      node.StoragePath,
				})
				mu.Unlock()
				return
			}

			mu.Lock()
			healthStats = append(healthStats, HealthStats{
				Address:   node.Address,
				IsHealthy: true,
				Stats:     []FolderStats{stat},
				Path:      node.StoragePath,
			})
			mu.Unlock()
		}(node)
	}

	wg.Wait()

	if len(healthStats) == 0 {
		return nil, errors.New("no healthy nodes available")
	}

	return healthStats, nil
}

var ReplicaCount = 2
var maxRetries = 3

var (
	healthCacheMu sync.Mutex
	healthCache   []HealthStats
	healthCacheAt time.Time
)

const healthCacheTTL = 3 * time.Second

// GetHealthyNodesCached returns the last known healthy nodes if they were
// checked within healthCacheTTL, avoiding a TCP round-trip to every node on
// every chunk upload. Callers that need a fresh view (e.g. after repeated
// replication failures) should clear the cache via InvalidateHealthCache.
func GetHealthyNodesCached() ([]HealthStats, error) {
	healthCacheMu.Lock()
	if time.Since(healthCacheAt) < healthCacheTTL && len(healthCache) > 0 {
		cached := healthCache
		healthCacheMu.Unlock()
		return cached, nil
	}
	healthCacheMu.Unlock()

	nodes, err := FindRunningHealthyNodes(configs.StorageNodes)
	if err != nil {
		return nil, err
	}

	healthCacheMu.Lock()
	healthCache = nodes
	healthCacheAt = time.Now()
	healthCacheMu.Unlock()

	return nodes, nil
}

// InvalidateHealthCache forces the next GetHealthyNodesCached call to
// re-check node health instead of serving a stale cached result.
func InvalidateHealthCache() {
	healthCacheMu.Lock()
	healthCacheAt = time.Time{}
	healthCacheMu.Unlock()
}

func UploadChunk(nodes []HealthStats, fileID string, chunkIndex, totalChunks int, chunk []byte) error {
	return uploadChunkToNodes(nodes, fileID, chunkIndex, totalChunks, chunk)
}

func uploadChunkToNodes(nodes []HealthStats, fileID string, chunkIndex, totalChunks int, chunk []byte) error {
	for _, node := range nodes {
		var err error

		for attempt := 0; attempt < maxRetries; attempt++ {
			if attempt > 0 {
				time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
			}

			err = uploadChunkToNode(node.Address, fileID, chunkIndex, totalChunks, chunk)
			if err == nil {
				break
			}
		}

		if err != nil {
			return fmt.Errorf("failed to upload chunk %d to node %s: %w", chunkIndex, node.Address, err)
		}
	}

	return nil
}

func uploadChunkToNode(addr, fileID string, chunkIndex, totalChunks int, chunk []byte) error {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("UPLOAD\n")); err != nil {
		return err
	}

	header := fmt.Sprintf("%s|%d|%d|%d\n", fileID, chunkIndex, totalChunks, len(chunk))
	if _, err := conn.Write([]byte(header)); err != nil {
		return err
	}

	if _, err := conn.Write(chunk); err != nil {
		return err
	}

	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}

	reader := bufio.NewReader(conn)
	resp, err := reader.ReadString('\n')
	if err != nil {
		return err
	}

	if strings.TrimSpace(resp) != "UPLOADED" {
		return errors.New("node rejected chunk")
	}

	return nil
}

var ErrChunkNotFound = errors.New("chunk not found on node")

func DownloadChunk(addr, fileID string, chunkIndex int) ([]byte, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("DOWNLOAD\n")); err != nil {
		return nil, err
	}

	header := fmt.Sprintf("%s|%d\n", fileID, chunkIndex)
	if _, err := conn.Write([]byte(header)); err != nil {
		return nil, err
	}

	if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return nil, err
	}

	reader := bufio.NewReader(conn)
	resp, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	resp = strings.TrimSpace(resp)

	if resp == "NOTFOUND" {
		return nil, ErrChunkNotFound
	}

	parts := strings.SplitN(resp, "|", 2)
	if len(parts) != 2 || parts[0] != "OK" {
		return nil, fmt.Errorf("node %s rejected download: %q", addr, resp)
	}

	size, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid chunk size from node %s: %w", addr, err)
	}

	data := make([]byte, size)
	if _, err := io.ReadFull(reader, data); err != nil {
		return nil, fmt.Errorf("read chunk from node %s: %w", addr, err)
	}

	return data, nil
}

func GetReplicaNodes(nodes []HealthStats, chunkIndex int, replicationFactor int) ([]HealthStats, error) {
	if len(nodes) == 0 {
		return nil, errors.New("no nodes available")
	}

	if replicationFactor <= 0 {
		return nil, errors.New("invalid replication factor")
	}

	if replicationFactor > len(nodes) {
		return nil, errors.New("not enough nodes for replication factor")
	}

	startIndex := chunkIndex % len(nodes)

	selected := make([]HealthStats, 0, replicationFactor)

	for i := 0; i < len(nodes) && len(selected) < replicationFactor; i++ {
		index := (startIndex + i) % len(nodes)

		if nodes[index].IsHealthy {
			selected = append(selected, nodes[index])
		}
	}

	if len(selected) < replicationFactor {
		return nil, errors.New("not enough healthy nodes")
	}

	return selected, nil
}
