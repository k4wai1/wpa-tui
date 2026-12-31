package native

import (
	"net"
	"path/filepath"
)

func writeUnixSocket(dir, name string) error {
	path := filepath.Join(dir, name)
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	return nil
}
