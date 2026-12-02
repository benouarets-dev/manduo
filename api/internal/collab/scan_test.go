package collab

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
)

func TestScan(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			head := make([]byte, 10)
			io.ReadFull(conn, head)
			var got []byte
			for {
				size := make([]byte, 4)
				if _, err := io.ReadFull(conn, size); err != nil {
					break
				}
				n := binary.BigEndian.Uint32(size)
				if n == 0 {
					break
				}
				chunk := make([]byte, n)
				io.ReadFull(conn, chunk)
				got = append(got, chunk...)
			}
			reply := "stream: OK\x00"
			if string(head) != "zINSTREAM\x00" || strings.Contains(string(got), "broken") {
				reply = "INSTREAM size limit exceeded. ERROR\x00"
			} else if strings.HasSuffix(string(got), "virus") {
				reply = "stream: Eicar-Test FOUND\x00"
			}
			conn.Write([]byte(reply))
			conn.Close()
		}
	}()
	t.Cleanup(func() { ClamAV = "" })
	ClamAV = l.Addr().String()
	for content, want := range map[string]error{"ok": nil, strings.Repeat("x", 200<<10) + "virus": ErrInfected, "broken": ErrScanFailed} {
		if err := scan(context.Background(), []byte(content)); !errors.Is(err, want) {
			t.Errorf("%.10q: %v, want %v", content, err, want)
		}
	}
	l.Close()
	if err := scan(context.Background(), []byte("ok")); !errors.Is(err, ErrScanFailed) {
		t.Errorf("unreachable: %v", err)
	}
}
