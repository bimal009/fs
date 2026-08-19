package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/bimal009/distributed-file-system/cmd/coordinator"
	"github.com/bimal009/distributed-file-system/configs"
)

func main() {

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	for _, node := range configs.StorageNodes {
		go func(node configs.Node) {
			if err := Server(ctx, node); err != nil {
				panic(err)
			}
		}(node)
		fmt.Println("Server started on ", node.Address)
	}

	<-ctx.Done()
	fmt.Println("shutting down")
}

func Server(ctx context.Context, node configs.Node) error {
	ln, err := net.Listen("tcp", node.Address)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				fmt.Println("accept error:", err)
				continue
			}
		}
		go handleConn(conn, node.StoragePath)
	}
}

func handleConn(conn net.Conn, storagePath string) {
	defer conn.Close()

	reader := bufio.NewReader(conn)

	for {
		message, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				fmt.Println("Client disconnected")
				return
			}

			fmt.Println("Read error:", err)
			return
		}
		fmt.Println("Received message:", message)

		message = strings.TrimSpace(message)

		switch {
		case message == "PING":
			_, err := conn.Write([]byte("PONG\n"))
			if err != nil {
				fmt.Println("Write error:", err)
				return
			}

		case message == "HEALTH":
			stats, err := coordinator.FindRunningHealthyNodes(configs.StorageNodes)
			if err != nil {
				fmt.Println("Health check error:", err)
				return
			}
			jsonData, err := json.Marshal(stats)
			if err != nil {
				fmt.Println("JSON marshal error:", err)
				return
			}
			_, err = conn.Write([]byte(string(jsonData)))
			if err != nil {
				fmt.Println("Write error:", err)
				return
			}

		case message == "UPLOAD":
			if err := handleUpload(conn, reader, storagePath); err != nil {
				fmt.Println("Upload error:", err)
				conn.Write([]byte("ERROR\n"))
				return
			}

			if _, err := conn.Write([]byte("UPLOADED\n")); err != nil {
				fmt.Println("Write error:", err)
				return
			}

		case message == "DOWNLOAD":
			if err := handleDownload(conn, reader, storagePath); err != nil {
				fmt.Println("Download error:", err)
				return
			}

		default:
			fmt.Printf("Unknown message: %s\n", message)
		}
	}
}

type Upload struct {
	FileSize    int
	ChunksCount int
	FileHash    string
}

func handleUpload(conn net.Conn, reader *bufio.Reader, storagePath string) error {
	headerLine, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read header: %w", err)
	}
	headerLine = strings.TrimSpace(headerLine)

	parts := strings.Split(headerLine, "|")
	if len(parts) != 4 {
		return fmt.Errorf("malformed upload header: %q", headerLine)
	}

	fileID := parts[0]
	chunkIndex := parts[1]

	size, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid chunk size: %w", err)
	}

	fileDir := filepath.Join(storagePath, fileID)
	if err := os.MkdirAll(fileDir, 0755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	chunkPath := filepath.Join(fileDir, chunkIndex)

	f, err := os.Create(chunkPath)
	if err != nil {
		return fmt.Errorf("create chunk file: %w", err)
	}
	defer f.Close()

	if _, err := io.CopyN(f, reader, size); err != nil {
		return fmt.Errorf("write chunk: %w", err)
	}

	return nil
}

func handleDownload(conn net.Conn, reader *bufio.Reader, storagePath string) error {
	headerLine, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read header: %w", err)
	}
	headerLine = strings.TrimSpace(headerLine)

	parts := strings.Split(headerLine, "|")
	if len(parts) != 2 {
		conn.Write([]byte("ERROR\n"))
		return fmt.Errorf("malformed download header: %q", headerLine)
	}

	fileID, chunkIndex := parts[0], parts[1]
	chunkPath := filepath.Join(storagePath, fileID, chunkIndex)

	f, err := os.Open(chunkPath)
	if err != nil {
		if os.IsNotExist(err) {
			_, werr := conn.Write([]byte("NOTFOUND\n"))
			return werr
		}
		conn.Write([]byte("ERROR\n"))
		return fmt.Errorf("open chunk: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		conn.Write([]byte("ERROR\n"))
		return fmt.Errorf("stat chunk: %w", err)
	}

	if _, err := fmt.Fprintf(conn, "OK|%d\n", info.Size()); err != nil {
		return fmt.Errorf("write header: %w", err)
	}

	if _, err := io.Copy(conn, f); err != nil {
		return fmt.Errorf("write chunk: %w", err)
	}

	return nil
}
