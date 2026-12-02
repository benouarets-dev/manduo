package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
)

func multipartChat(r *http.Request) (boundary string, ok bool) {
	if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/messages") {
		return "", false
	}
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return params["boundary"], err == nil && mediaType == "multipart/form-data"
}

func readChatUpload(boundary string, body []byte) (collab.MessageInput, []byte, error) {
	var message collab.MessageInput
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	total := 0
	hasMessage := false
	var files []collab.MessageFile
	type fileDigest struct {
		Name string
		Hash [sha256.Size]byte
	}
	var digests []fileDigest
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return message, nil, fail(http.StatusBadRequest, "invalid_multipart")
		}
		switch part.FormName() {
		case "message":
			if hasMessage || part.FileName() != "" {
				return message, nil, fail(http.StatusBadRequest, "invalid_multipart")
			}
			hasMessage = true
			data, err := io.ReadAll(io.LimitReader(part, 128*1024+1))
			if err != nil || len(data) > 128*1024 {
				return message, nil, fail(http.StatusBadRequest, "invalid_multipart")
			}
			decoder := json.NewDecoder(bytes.NewReader(data))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&message); err != nil || decoder.Decode(new(any)) != io.EOF {
				return message, nil, fail(http.StatusBadRequest, "invalid_json")
			}
		case "file":
			name := part.FileName()
			if name == "" {
				return message, nil, fail(http.StatusBadRequest, "invalid_filename")
			}
			if len(files) >= collab.MaxChatFiles {
				return message, nil, customers.ValidationError{"file": "Pro Nachricht sind höchstens 10 Anhänge erlaubt."}
			}
			content, err := io.ReadAll(io.LimitReader(part, int64(collab.MaxUpload-total)+1))
			if err != nil {
				return message, nil, fail(http.StatusBadRequest, "invalid_multipart")
			}
			if len(content) == 0 {
				return message, nil, customers.ValidationError{"file": "Ein Anhang ist leer."}
			}
			total += len(content)
			if total > collab.MaxUpload {
				return message, nil, fail(http.StatusRequestEntityTooLarge, "body_too_large")
			}
			files = append(files, collab.MessageFile{Name: name, Content: content})
			digests = append(digests, fileDigest{Name: name, Hash: sha256.Sum256(content)})
		default:
			return message, nil, fail(http.StatusBadRequest, "invalid_multipart")
		}
	}
	if !hasMessage || len(files) == 0 {
		return message, nil, fail(http.StatusBadRequest, "invalid_multipart")
	}
	// Multipart-Grenzen ändern sich bei Wiederholungen. Inhalt und Reihenfolge bleiben relevant.
	fingerprint, err := json.Marshal(struct {
		Message collab.MessageInput
		Files   []fileDigest
	}{message, digests})
	message.Files = files
	return message, fingerprint, err
}
