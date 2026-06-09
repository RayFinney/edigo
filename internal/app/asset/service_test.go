package asset

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"testing"

	"github.com/sunzinet/edigo/internal/app/apptest"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
	"github.com/sunzinet/edigo/internal/domain/space"
)

// --- fakes ---

type fakeBlob struct {
	objects map[string][]byte
	puts    int
	deletes []string
	failPut bool
}

func newFakeBlob() *fakeBlob { return &fakeBlob{objects: map[string][]byte{}} }

func (b *fakeBlob) Put(_ context.Context, key, _ string, _ int64, r io.Reader) error {
	if b.failPut {
		return errors.New("storage down")
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	b.puts++
	b.objects[key] = data
	return nil
}

func (b *fakeBlob) Get(_ context.Context, key string) (io.ReadCloser, int64, error) {
	data, ok := b.objects[key]
	if !ok {
		return nil, 0, domain.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), nil
}

func (b *fakeBlob) Delete(_ context.Context, key string) error {
	b.deletes = append(b.deletes, key)
	delete(b.objects, key)
	return nil
}

type fakeRepo struct {
	assets  map[string]asset.Asset
	failTxn bool
}

func newFakeRepo() *fakeRepo { return &fakeRepo{assets: map[string]asset.Asset{}} }

func (r *fakeRepo) Insert(_ context.Context, a asset.Asset) error {
	if r.failTxn {
		return errors.New("db down")
	}
	r.assets[a.ID] = a
	return nil
}

func (r *fakeRepo) Update(_ context.Context, a asset.Asset) error {
	r.assets[a.ID] = a
	return nil
}

func (r *fakeRepo) SoftDelete(_ context.Context, a asset.Asset) error {
	r.assets[a.ID] = a
	return nil
}

func (r *fakeRepo) Get(_ context.Context, _, id string) (asset.Asset, error) {
	a, ok := r.assets[id]
	if !ok || a.DeletedAt != nil {
		return asset.Asset{}, domain.ErrNotFound
	}
	return a, nil
}

func (r *fakeRepo) List(context.Context, ListQuery) ([]asset.Asset, int, error) { return nil, 0, nil }

type fakeFolders struct {
	folders map[string]asset.Folder
	assets  map[string]int // folderID -> asset count
}

func newFakeFolders() *fakeFolders {
	return &fakeFolders{folders: map[string]asset.Folder{}, assets: map[string]int{}}
}

func (f *fakeFolders) Insert(_ context.Context, fl asset.Folder) error {
	f.folders[fl.ID] = fl
	return nil
}

func (f *fakeFolders) Update(_ context.Context, fl asset.Folder) error {
	f.folders[fl.ID] = fl
	return nil
}

func (f *fakeFolders) Delete(_ context.Context, _, id string) error {
	delete(f.folders, id)
	return nil
}

func (f *fakeFolders) Get(_ context.Context, _, id string) (asset.Folder, error) {
	fl, ok := f.folders[id]
	if !ok {
		return asset.Folder{}, domain.ErrNotFound
	}
	return fl, nil
}

func (f *fakeFolders) List(context.Context, string) ([]asset.Folder, error) { return nil, nil }

func (f *fakeFolders) CountChildren(_ context.Context, _, id string) (int, error) {
	n := 0
	for _, fl := range f.folders {
		if fl.ParentID != nil && *fl.ParentID == id {
			n++
		}
	}
	return n, nil
}

func (f *fakeFolders) CountAssets(_ context.Context, _, id string) (int, error) {
	return f.assets[id], nil
}

type fakeSpaces struct{}

func (fakeSpaces) Get(context.Context, string) (space.Space, error) {
	return space.Space{ID: "sp", DefaultLanguage: "en", Languages: []string{"en", "de"}}, nil
}

type nopLog struct{}

func (nopLog) Warn(string, ...any) {}

func newSvc() (*Service, *fakeRepo, *fakeFolders, *fakeBlob, *apptest.Outbox, *apptest.Hooks) {
	repo, folders, blob := newFakeRepo(), newFakeFolders(), newFakeBlob()
	outbox, hooks := &apptest.Outbox{}, &apptest.Hooks{}
	svc := NewService(repo, folders, fakeSpaces{}, blob, apptest.Tx{}, apptest.Clock{}, &apptest.IDGen{}, outbox, hooks, http.DetectContentType, nopLog{})
	return svc, repo, folders, blob, outbox, hooks
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// --- tests ---

func TestUploadHappyPath(t *testing.T) {
	svc, repo, _, blob, outbox, _ := newSvc()
	a, err := svc.Upload(context.Background(), UploadCmd{
		SpaceID: "sp", Filename: "Hero Image.png", Body: bytes.NewReader(pngBytes(t, 12, 7)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Filename != "Hero-Image.png" || a.ContentType != "image/png" {
		t.Fatalf("asset %+v", a)
	}
	if a.Width == nil || *a.Width != 12 || a.Height == nil || *a.Height != 7 {
		t.Fatalf("dimensions: %v x %v", a.Width, a.Height)
	}
	if a.SizeBytes <= 0 {
		t.Fatal("size not recorded")
	}
	key := asset.StorageKey("sp", a.ID, a.Filename)
	if _, ok := blob.objects[key]; !ok {
		t.Fatalf("blob missing at %s", key)
	}
	if _, ok := repo.assets[a.ID]; !ok {
		t.Fatal("row missing")
	}
	if len(outbox.Events) != 1 || outbox.Events[0].Type() != "asset.uploaded" {
		t.Fatalf("events: %v", outbox.Events)
	}
}

func TestUploadRejections(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		body     []byte
	}{
		{"disallowed extension", "evil.exe", []byte("MZ....")},
		{"no extension", "README", []byte("hi")},
		{"sniff mismatch png-as-pdf", "doc.pdf", nil}, // body set below to png
		{"html polyglot as gif", "page.gif", []byte("<!DOCTYPE html><html><script>alert(1)</script></html>")},
		{"empty body", "empty.png", []byte{}},
		{"dot-leading", ".env.txt", []byte("secret")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, _, blob, outbox, _ := newSvc()
			body := tc.body
			if tc.name == "sniff mismatch png-as-pdf" {
				body = pngBytes(t, 2, 2)
			}
			_, err := svc.Upload(context.Background(), UploadCmd{
				SpaceID: "sp", Filename: tc.filename, Body: bytes.NewReader(body),
			})
			if _, ok := domain.AsValidation(err); !ok {
				t.Fatalf("expected validation error, got %v", err)
			}
			if blob.puts != 0 {
				t.Fatal("rejected upload must not reach storage")
			}
			if len(repo.assets) != 0 || len(outbox.Events) != 0 {
				t.Fatal("rejected upload must not persist or emit")
			}
		})
	}
}

func TestUploadHookVetoPreventsPut(t *testing.T) {
	svc, _, _, blob, _, hooks := newSvc()
	veto := errors.New("vetoed")
	hooks.Before = func(useCase string, cmd any) (any, error) { return nil, veto }
	_, err := svc.Upload(context.Background(), UploadCmd{
		SpaceID: "sp", Filename: "a.png", Body: bytes.NewReader(pngBytes(t, 1, 1)),
	})
	if !errors.Is(err, veto) {
		t.Fatalf("expected veto, got %v", err)
	}
	if blob.puts != 0 {
		t.Fatal("veto must prevent the storage put")
	}
}

func TestUploadTxFailureCleansBlob(t *testing.T) {
	svc, repo, _, blob, _, _ := newSvc()
	repo.failTxn = true
	_, err := svc.Upload(context.Background(), UploadCmd{
		SpaceID: "sp", Filename: "a.png", Body: bytes.NewReader(pngBytes(t, 1, 1)),
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if len(blob.objects) != 0 || len(blob.deletes) != 1 {
		t.Fatalf("orphan blob not cleaned: %v / %v", blob.objects, blob.deletes)
	}
}

func TestUploadUnknownFolder(t *testing.T) {
	svc, _, _, _, _, _ := newSvc()
	ghost := "ghost"
	_, err := svc.Upload(context.Background(), UploadCmd{
		SpaceID: "sp", Filename: "a.png", FolderID: &ghost, Body: bytes.NewReader(pngBytes(t, 1, 1)),
	})
	v, ok := domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
	if _, found := v.Details["folder_id"]; !found {
		t.Fatalf("details: %v", v.Details)
	}
}

func TestUpdateAltLanguageVeto(t *testing.T) {
	svc, _, _, _, _, _ := newSvc()
	a, err := svc.Upload(context.Background(), UploadCmd{
		SpaceID: "sp", Filename: "a.png", Body: bytes.NewReader(pngBytes(t, 1, 1)),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(context.Background(), UpdateCmd{
		SpaceID: "sp", ID: a.ID, Filename: a.Filename, Alt: map[string]string{"fr": "non"},
	})
	if _, ok := domain.AsValidation(err); !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
	if _, err := svc.Update(context.Background(), UpdateCmd{
		SpaceID: "sp", ID: a.ID, Filename: a.Filename, Alt: map[string]string{"de": "Held"},
	}); err != nil {
		t.Fatalf("declared language must pass: %v", err)
	}
}

func TestUpdateRenameMovesBlob(t *testing.T) {
	svc, _, _, blob, _, _ := newSvc()
	a, err := svc.Upload(context.Background(), UploadCmd{
		SpaceID: "sp", Filename: "old.png", Body: bytes.NewReader(pngBytes(t, 1, 1)),
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.Update(context.Background(), UpdateCmd{
		SpaceID: "sp", ID: a.ID, Filename: "new.png", Alt: map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Filename != "new.png" {
		t.Fatalf("filename %q", updated.Filename)
	}
	if _, ok := blob.objects[asset.StorageKey("sp", a.ID, "new.png")]; !ok {
		t.Fatal("blob not at new key")
	}
	if _, ok := blob.objects[asset.StorageKey("sp", a.ID, "old.png")]; ok {
		t.Fatal("old blob not removed")
	}
	// renaming across types is forbidden
	if _, err := svc.Update(context.Background(), UpdateCmd{
		SpaceID: "sp", ID: a.ID, Filename: "new.pdf", Alt: map[string]string{},
	}); err == nil {
		t.Fatal("type-changing rename must be rejected")
	}
}

func TestDeleteSoftDeletesAndCleansBlob(t *testing.T) {
	svc, repo, _, blob, outbox, _ := newSvc()
	a, err := svc.Upload(context.Background(), UploadCmd{
		SpaceID: "sp", Filename: "a.png", Body: bytes.NewReader(pngBytes(t, 1, 1)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(context.Background(), "sp", a.ID); err != nil {
		t.Fatal(err)
	}
	if repo.assets[a.ID].DeletedAt == nil {
		t.Fatal("not soft-deleted")
	}
	if len(blob.objects) != 0 {
		t.Fatal("blob not cleaned post-commit")
	}
	last := outbox.Events[len(outbox.Events)-1]
	if last.Type() != "asset.deleted" {
		t.Fatalf("last event %s", last.Type())
	}
}

func TestFolderCycleRejected(t *testing.T) {
	svc, _, _, _, _, _ := newSvc()
	top, err := svc.CreateFolder(context.Background(), FolderCreateCmd{SpaceID: "sp", Name: "Top"})
	if err != nil {
		t.Fatal(err)
	}
	mid, err := svc.CreateFolder(context.Background(), FolderCreateCmd{SpaceID: "sp", ParentID: &top.ID, Name: "Mid"})
	if err != nil {
		t.Fatal(err)
	}
	// moving Top under Mid is a cycle; under itself too
	if _, err := svc.UpdateFolder(context.Background(), FolderUpdateCmd{SpaceID: "sp", ID: top.ID, Name: "Top", ParentID: &mid.ID}); err == nil {
		t.Fatal("cycle must be rejected")
	}
	if _, err := svc.UpdateFolder(context.Background(), FolderUpdateCmd{SpaceID: "sp", ID: top.ID, Name: "Top", ParentID: &top.ID}); err == nil {
		t.Fatal("self-parent must be rejected")
	}
}

func TestDeleteNonEmptyFolderConflicts(t *testing.T) {
	svc, _, folders, _, _, _ := newSvc()
	f, err := svc.CreateFolder(context.Background(), FolderCreateCmd{SpaceID: "sp", Name: "F"})
	if err != nil {
		t.Fatal(err)
	}
	folders.assets[f.ID] = 2
	if err := svc.DeleteFolder(context.Background(), "sp", f.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	folders.assets[f.ID] = 0
	if err := svc.DeleteFolder(context.Background(), "sp", f.ID); err != nil {
		t.Fatal(err)
	}
}

func TestUploadSniffBufferBounded(t *testing.T) {
	// a body far larger than the sniff limit must still stream through
	svc, _, _, blob, _, _ := newSvc()
	big := append(pngBytes(t, 1, 1), bytes.Repeat([]byte{0}, 2<<20)...) // padded png > 1MiB
	a, err := svc.Upload(context.Background(), UploadCmd{
		SpaceID: "sp", Filename: "big.png", Body: bytes.NewReader(big),
	})
	if err != nil {
		t.Fatal(err)
	}
	stored := blob.objects[asset.StorageKey("sp", a.ID, "big.png")]
	if len(stored) != len(big) || a.SizeBytes != int64(len(big)) {
		t.Fatalf("streamed bytes lost: stored=%d size=%d want=%d", len(stored), a.SizeBytes, len(big))
	}
}

func TestListBounds(t *testing.T) {
	svc, _, _, _, _, _ := newSvc()
	if _, _, err := svc.List(context.Background(), ListQuery{SpaceID: "sp", Page: 0, PerPage: 10}); err == nil {
		t.Fatal("page bound")
	}
	if _, _, err := svc.List(context.Background(), ListQuery{SpaceID: "sp", Page: 1, PerPage: 101}); err == nil {
		t.Fatal("per_page bound")
	}
}
