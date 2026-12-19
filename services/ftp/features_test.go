package ftp

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

// Serve the login handshake and a fixed listing over loopback.
func ftpFixture(t *testing.T) *Storage {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	data, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.Close() })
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
			case "EPSV":
				fmt.Fprintf(c, "229 Entering Extended Passive Mode (|||%d|)\r\n", data.Addr().(*net.TCPAddr).Port)
			case "LIST":
				fmt.Fprint(c, "150 ready\r\n")
				d, err := data.Accept()
				if err != nil {
					return
				}
				for i := 0; i < 13; i++ {
					fmt.Fprintf(d, "-rw-r--r-- 1 owner group 1 Jan 02 2025 file%02d\r\n", i)
				}
				d.Close()
				fmt.Fprint(c, "226 complete\r\n")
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
	t.Cleanup(func() { s.(*Storage).connection.Quit() })
	return s.(*Storage)
}

func TestStorageFeatures(t *testing.T) {
	s := ftpFixture(t)
	if !s.Features().CreateDir || s.Features() != (&Factory{}).storageFeatures() {
		t.Fatal("FTP features differ from factory")
	}
}

func TestResumeFTP(t *testing.T) {
	s := ftpFixture(t)
	it, err := s.List("")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err := it.Next(); err != nil {
			t.Fatal(err)
		}
	}
	if it.ContinuationToken() != "10" {
		t.Fatalf("offset %q", it.ContinuationToken())
	}
	resumed, err := s.List("", pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	for i := 10; i < 13; i++ {
		o, err := resumed.Next()
		if err != nil || o.Path != fmt.Sprintf("file%02d", i) {
			t.Fatalf("item %d: %v, %v", i, o, err)
		}
	}
	if _, err := resumed.Next(); err != types.IterateDone || resumed.ContinuationToken() != "" {
		t.Fatal("invalid final position")
	}
	for _, token := range []string{"-1", "bad", "99"} {
		bad, err := s.List("", pairs.WithContinuationToken(token))
		if err == nil {
			_, err = bad.Next()
		}
		if !errors.Is(err, types.ErrInvalidContinuationToken) {
			t.Errorf("accepted %q: %v", token, err)
		}
	}
}
