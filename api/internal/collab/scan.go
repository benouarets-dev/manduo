package collab

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// ClamAV ist die Adresse von clamd. Leer wird nicht geprüft.
var ClamAV string

var (
	ErrInfected    = errors.New("file is infected")
	ErrScanFailed  = errors.New("virus scan failed")
	scanTimeout    = 30 * time.Second
	scanChunkBytes = 64 << 10
)

// scan prüft mit INSTREAM. Ist clamd nicht erreichbar, wird die Datei abgelehnt.
func scan(ctx context.Context, content []byte) error {
	if ClamAV == "" {
		return nil
	}
	reply, err := instream(ctx, content)
	switch {
	case err != nil:
		return fmt.Errorf("%w: %v", ErrScanFailed, err)
	case strings.HasSuffix(reply, " FOUND"):
		return ErrInfected
	case reply != "stream: OK":
		return fmt.Errorf("%w: %q", ErrScanFailed, reply)
	}
	return nil
}

func instream(ctx context.Context, content []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", ClamAV)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return "", err
	}
	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return "", err
	}
	for len(content) > 0 {
		n := min(len(content), scanChunkBytes)
		if _, err := conn.Write(append(binary.BigEndian.AppendUint32(nil, uint32(n)), content[:n]...)); err != nil {
			return "", err
		}
		content = content[n:]
	}
	if _, err := conn.Write(make([]byte, 4)); err != nil {
		return "", err
	}
	reply, err := io.ReadAll(io.LimitReader(conn, 4096))
	return strings.TrimRight(string(reply), "\x00\n"), err
}

// ScanFile prüft eine Datei auf Schadsoftware (ErrInfected, ErrScanFailed).
func ScanFile(ctx context.Context, content []byte) error {
	return scan(ctx, content)
}
