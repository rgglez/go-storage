package ftp

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/rgglez/go-storage/v5/pairs"
)

// Serve only the login handshake. No data channel or external FTP service is needed.
func TestStorageFeatures(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprint(c, "220 ready\r\n")
		scanner := bufio.NewScanner(c)
		for scanner.Scan() {
			cmd, _, _ := strings.Cut(scanner.Text(), " ")
			switch cmd {
			case "USER":
				fmt.Fprint(c, "230 logged in\r\n")
			case "FEAT":
				fmt.Fprint(c, "500 unsupported\r\n")
			case "CWD":
				fmt.Fprint(c, "250 changed\r\n")
			case "QUIT":
				return
			default:
				fmt.Fprint(c, "200 ok\r\n")
			}
		}
	}()
	s, err := NewStorager(pairs.WithEndpoint("tcp:" + l.Addr().String()))
	if err != nil {
		t.Fatal(err)
	}
	defer s.(*Storage).connection.Quit()
	if s.Features() != (&Factory{}).storageFeatures() {
		t.Fatal("FTP features differ from factory")
	}
}
