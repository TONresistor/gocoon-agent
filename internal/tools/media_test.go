package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type fakeDownloader struct {
	bytes []byte
	err   error
	gotID string
}

func (f *fakeDownloader) DownloadFile(_ context.Context, fileID string) ([]byte, error) {
	f.gotID = fileID
	return f.bytes, f.err
}

type fakeMediaStore struct {
	path    string
	content []byte
}

func (f *fakeMediaStore) WriteMedia(path string, content []byte) error {
	f.path, f.content = path, content
	return nil
}

func TestSaveMediaDownloadsAndStores(t *testing.T) {
	dl := &fakeDownloader{bytes: []byte("PNGDATA")}
	st := &fakeMediaStore{}
	out, err := NewSaveMedia(dl, st).Execute(context.Background(), json.RawMessage(`{"file_id":"AgAC123","name":"example.png"}`))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if dl.gotID != "AgAC123" {
		t.Fatalf("downloaded file_id = %q, want AgAC123", dl.gotID)
	}
	if st.path != "media/example.png" {
		t.Fatalf("stored path = %q, want media/example.png", st.path)
	}
	if string(st.content) != "PNGDATA" {
		t.Fatalf("stored content = %q, want PNGDATA", st.content)
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(out), &m)
	if m["saved"] != true {
		t.Fatalf("saved = %v, want true", m["saved"])
	}
}

func TestSaveMediaSanitizesName(t *testing.T) {
	cases := map[string]string{
		"logo":             "media/logo.jpg",
		"../../etc/passwd": "media/passwd.jpg",
		"sub/dir/pic.png":  "media/pic.png",
	}
	for in, want := range cases {
		st := &fakeMediaStore{}
		args, _ := json.Marshal(map[string]string{"file_id": "X", "name": in})
		if _, err := NewSaveMedia(&fakeDownloader{bytes: []byte("x")}, st).Execute(context.Background(), args); err != nil {
			t.Fatalf("execute %q: %v", in, err)
		}
		if st.path != want {
			t.Fatalf("name %q -> path %q, want %q", in, st.path, want)
		}
	}
}

func TestSaveMediaRequiresFileID(t *testing.T) {
	if _, err := NewSaveMedia(&fakeDownloader{}, &fakeMediaStore{}).Execute(context.Background(), json.RawMessage(`{"name":"x.png"}`)); err == nil {
		t.Fatal("expected error when file_id missing")
	}
}

func TestSaveMediaSurfacesDownloadError(t *testing.T) {
	dl := &fakeDownloader{err: errors.New("boom")}
	if _, err := NewSaveMedia(dl, &fakeMediaStore{}).Execute(context.Background(), json.RawMessage(`{"file_id":"X","name":"x.png"}`)); err == nil {
		t.Fatal("expected download error to surface")
	}
}
