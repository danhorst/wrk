package workspace

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"
	"unicode/utf8"
)

func openSafe(path string, flags int) (*os.File, error) {
	return os.OpenFile(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
}
func safeRead(path string, info os.FileInfo, name, code string) []byte {
	stream, err := openSafe(path, os.O_RDONLY)
	if err != nil {
		fail(code, "Could not read the "+name+".", path)
	}
	defer stream.Close()
	actual, err := stream.Stat()
	if err != nil {
		fail(code, "Could not read the "+name+".", path)
	}
	if identity(info) != identity(actual) {
		fail("conflict", "The "+name+" changed during inspection.", path)
	}
	data, err := io.ReadAll(stream)
	if err != nil {
		fail(code, "Could not read the "+name+".", path)
	}
	return data
}
func metadata(admin string, create bool) string {
	dir := filepath.Join(admin, "wrk")
	info := entry(dir)
	if info == nil && create {
		err := os.Mkdir(dir, 0700)
		if !errors.Is(err, os.ErrExist) {
			check(err)
		}
		info = entry(dir)
	}
	if info != nil && !info.IsDir() {
		fail("conflict", "The wrk metadata directory is invalid.", dir)
	}
	return dir
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Decode every nested object with duplicate-key detection.
func uniqueValue(d *json.Decoder) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		fields := map[string]any{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, fmt.Errorf("invalid JSON field")
			}
			if _, exists := fields[name]; exists {
				return nil, fmt.Errorf("duplicate JSON field")
			}
			value, err := uniqueValue(d)
			if err != nil {
				return nil, err
			}
			fields[name] = value
		}
		_, err = d.Token()
		return fields, err
	case json.Delim('['):
		for d.More() {
			if _, err := uniqueValue(d); err != nil {
				return nil, err
			}
		}
		_, err = d.Token()
		return nil, err
	default:
		return token, nil
	}
}
func readRecord(path string, keys ...string) map[string]any {
	info, err := attempt(func() os.FileInfo { return entry(path) })
	if err != nil {
		fail("conflict", "Could not inspect the wrk identity record.", path)
	}
	if info == nil {
		return nil
	}
	if !info.Mode().IsRegular() {
		fail("conflict", "The wrk identity record is not a regular file.", path)
	}
	body := safeRead(path, info, "wrk identity record", "conflict")
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	raw, err := uniqueValue(decoder)
	_, trailing := decoder.Token()
	if err != nil || trailing != io.EOF || !utf8.Valid(body) {
		fail("conflict", "The wrk identity record is malformed.", path)
	}
	data, ok := raw.(map[string]any)
	schema := func() { fail("conflict", "The wrk identity record has an unsupported schema or invalid ID.", path) }
	if !ok || data["schema_version"] != json.Number("1") {
		schema()
	}
	for _, key := range keys {
		value, ok := data[key].(string)
		if !ok || !uuidPattern.MatchString(value) {
			schema()
		}
	}
	return data
}

type ids struct{ Repository, Workspace string }

func identities(c *checkout) ids {
	repositoryPath := filepath.Join(metadata(c.common, false), "repository.json")
	workspacePath := filepath.Join(metadata(c.admin, false), "workspace.json")
	repository := readRecord(repositoryPath, "repository_id")
	workspace := readRecord(workspacePath, "repository_id", "workspace_id")
	repoID, _ := repository["repository_id"].(string)
	workspaceID, _ := workspace["workspace_id"].(string)
	if workspace != nil && workspace["repository_id"] != repository["repository_id"] {
		fail("conflict", "The workspace identity has no matching repository identity.", workspacePath)
	}
	return ids{repoID, workspaceID}
}
func acquire(c *checkout) (lock *os.File) {
	path := filepath.Join(metadata(c.common, true), "preparation.lock")
	stream, err := openSafe(path, os.O_CREATE|os.O_RDONLY)
	if err != nil {
		code := "failed"
		if errors.Is(err, syscall.ELOOP) {
			code = "conflict"
		}
		fail(code, "Could not open the repository preparation lock.", path)
	}
	defer func() {
		if lock == nil {
			stream.Close()
		}
	}()
	opened, err := stream.Stat()
	if err != nil || !opened.Mode().IsRegular() {
		fail("conflict", "The repository preparation lock is invalid.", path)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := syscall.Flock(int(stream.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			check(err)
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			fail("busy", "Repository preparation is busy. Retry after the active operation finishes.", path)
		}
		time.Sleep(min(remaining, 50*time.Millisecond))
	}
	current := entry(path)
	if current == nil || identity(current) != identity(opened) {
		fail("conflict", "The repository preparation lock changed during acquisition.", path)
	}
	return stream
}
func persist(path string, fields map[string]any) {
	ensure := func(err error) {
		if errors.Is(err, os.ErrExist) {
			fail("conflict", "A wrk identity record appeared during publication. Inspect the checkout.", path)
		}
		if err != nil {
			fail("failed", "Could not persist wrk identity. Inspect Git registration and metadata before retrying.", path)
		}
	}
	dir := filepath.Dir(path)
	stream, err := os.CreateTemp(dir, ".record-")
	ensure(err)
	defer os.Remove(stream.Name())
	defer stream.Close()
	fields["schema_version"] = 1
	ensure(json.NewEncoder(stream).Encode(fields))
	ensure(stream.Sync())
	ensure(os.Link(stream.Name(), path))
	ensure(os.Remove(stream.Name()))
	directory, err := os.Open(dir)
	ensure(err)
	defer directory.Close()
	ensure(directory.Sync())
}
func uuid() string {
	var b [16]byte
	_, err := rand.Read(b[:])
	check(err)
	b[6] = (b[6] & 15) | 0x40
	b[8] = (b[8] & 63) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func assign(c *checkout, repository string) ids {
	if repository == "" {
		repository = uuid()
		persist(filepath.Join(metadata(c.common, true), "repository.json"), map[string]any{"repository_id": repository})
	}
	workspace := uuid()
	persist(filepath.Join(metadata(c.admin, true), "workspace.json"), map[string]any{"repository_id": repository, "workspace_id": workspace})
	return ids{repository, workspace}
}
