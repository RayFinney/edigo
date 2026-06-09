// Package asset implements the asset and asset-folder use cases.
package asset

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif" // DecodeConfig support for the dimension sniff
	_ "image/jpeg"
	_ "image/png"
	"io"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/space"
)

// sniffLimit caps how much of an upload is buffered for content sniffing
// and dimension extraction (A6) — never the whole file.
const sniffLimit = 1 << 20 // 1 MiB

type ListQuery struct {
	SpaceID           string
	FolderID          *string
	RootsOnly         bool
	ContentTypePrefix string
	Search            string
	Page              int
	PerPage           int
}

type Repo interface {
	Insert(ctx context.Context, a asset.Asset) error
	Update(ctx context.Context, a asset.Asset) error
	SoftDelete(ctx context.Context, a asset.Asset) error
	Get(ctx context.Context, spaceID, id string) (asset.Asset, error)
	List(ctx context.Context, q ListQuery) ([]asset.Asset, int, error)
}

type FolderRepo interface {
	Insert(ctx context.Context, f asset.Folder) error
	Update(ctx context.Context, f asset.Folder) error
	Delete(ctx context.Context, spaceID, id string) error
	Get(ctx context.Context, spaceID, id string) (asset.Folder, error)
	List(ctx context.Context, spaceID string) ([]asset.Folder, error)
	CountChildren(ctx context.Context, spaceID, id string) (int, error)
	CountAssets(ctx context.Context, spaceID, id string) (int, error)
}

type Spaces interface {
	Get(ctx context.Context, id string) (space.Space, error)
}

type Logger interface {
	Warn(msg string, args ...any)
}

// ContentSniffer detects a media type from a content prefix. Wired to
// http.DetectContentType in main (net/http stays out of the app layer).
type ContentSniffer func(prefix []byte) string

type Service struct {
	repo    Repo
	folders FolderRepo
	spaces  Spaces
	blob    app.BlobStore
	tx      app.Tx
	clock   app.Clock
	ids     app.IDGenerator
	outbox  app.OutboxAppender
	hooks   app.HookRegistry
	sniff   ContentSniffer
	log     Logger
}

func NewService(repo Repo, folders FolderRepo, spaces Spaces, blob app.BlobStore, tx app.Tx, clock app.Clock, ids app.IDGenerator, outbox app.OutboxAppender, hooks app.HookRegistry, sniff ContentSniffer, log Logger) *Service {
	return &Service{repo: repo, folders: folders, spaces: spaces, blob: blob, tx: tx, clock: clock, ids: ids, outbox: outbox, hooks: hooks, sniff: sniff, log: log}
}

type UploadCmd struct {
	SpaceID  string
	FolderID *string
	Filename string
	Body     io.Reader
}

func (s *Service) Upload(ctx context.Context, cmd UploadCmd) (asset.Asset, error) {
	// Hooks run before anything touches storage: a veto prevents the Put.
	mutated, err := s.hooks.RunBefore(ctx, app.HookAssetUpload, cmd)
	if err != nil {
		return asset.Asset{}, err
	}
	cmd = mutated.(UploadCmd)

	filename, err := asset.SanitizeFilename(cmd.Filename)
	if err != nil {
		return asset.Asset{}, err
	}
	contentType, ok := asset.ContentTypeForFilename(filename)
	if !ok {
		return asset.Asset{}, domain.NewValidation("filename", "file type is not allowed")
	}

	// Buffer a capped prefix for sniffing + dimensions; stream the rest.
	prefix := &bytes.Buffer{}
	if _, err := io.CopyN(prefix, cmd.Body, sniffLimit); err != nil && !errors.Is(err, io.EOF) {
		return asset.Asset{}, err
	}
	if prefix.Len() == 0 {
		return asset.Asset{}, domain.NewValidation("file", "must not be empty")
	}
	sniffed := s.sniff(prefix.Bytes())
	if !asset.SniffCompatible(contentType, sniffed) {
		return asset.Asset{}, domain.NewValidation("file", "content does not match the file extension")
	}
	var width, height *int
	if contentType == "image/png" || contentType == "image/jpeg" || contentType == "image/gif" {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(prefix.Bytes())); err == nil {
			w, h := cfg.Width, cfg.Height
			width, height = &w, &h
		}
	}

	a := asset.Asset{
		ID: s.ids.NewID(), SpaceID: cmd.SpaceID, FolderID: cmd.FolderID,
		Filename: filename, ContentType: contentType,
		Width: width, Height: height, Alt: map[string]string{},
		CreatedAt: s.clock.Now(), UpdatedAt: s.clock.Now(),
	}

	key := asset.StorageKey(a.SpaceID, a.ID, a.Filename)
	counter := &countingReader{r: io.MultiReader(bytes.NewReader(prefix.Bytes()), cmd.Body)}
	if err := s.blob.Put(ctx, key, contentType, -1, counter); err != nil {
		return asset.Asset{}, err
	}
	a.SizeBytes = counter.n

	if err := a.Validate(nil); err != nil {
		s.cleanupBlob(ctx, key)
		return asset.Asset{}, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if cmd.FolderID != nil {
			if _, err := s.folders.Get(ctx, cmd.SpaceID, *cmd.FolderID); err != nil {
				return domain.NewValidation("folder_id", "folder does not exist")
			}
		}
		if err := s.repo.Insert(ctx, a); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.AssetUploaded{
			Space: a.SpaceID, ID: a.ID, Filename: a.Filename, ContentType: a.ContentType,
		})
	})
	if err != nil {
		s.cleanupBlob(ctx, key)
		return asset.Asset{}, err
	}
	s.hooks.RunAfter(ctx, app.HookAssetUpload, a)
	return a, nil
}

type UpdateCmd struct {
	SpaceID  string
	ID       string
	Filename string
	FolderID *string
	Alt      map[string]string
}

// Update changes metadata only; the binary is immutable (re-upload = new
// asset). A filename change moves the blob to the new storage key so the
// public URL and storage stay consistent.
func (s *Service) Update(ctx context.Context, cmd UpdateCmd) (asset.Asset, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookAssetUpdate, cmd)
	if err != nil {
		return asset.Asset{}, err
	}
	cmd = mutated.(UpdateCmd)

	var a asset.Asset
	var oldKey string
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		a, err = s.repo.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		sp, err := s.spaces.Get(ctx, cmd.SpaceID)
		if err != nil {
			return err
		}
		newName, err := asset.SanitizeFilename(cmd.Filename)
		if err != nil {
			return err
		}
		if newName != a.Filename {
			newType, ok := asset.ContentTypeForFilename(newName)
			if !ok || newType != a.ContentType {
				return domain.NewValidation("filename", "renaming must not change the file type")
			}
			oldKey = asset.StorageKey(a.SpaceID, a.ID, a.Filename)
			a.Filename = newName
		}
		if cmd.FolderID != nil {
			if _, err := s.folders.Get(ctx, cmd.SpaceID, *cmd.FolderID); err != nil {
				return domain.NewValidation("folder_id", "folder does not exist")
			}
		}
		a.FolderID = cmd.FolderID
		a.Alt = cmd.Alt
		if a.Alt == nil {
			a.Alt = map[string]string{}
		}
		a.UpdatedAt = s.clock.Now()
		if err := a.Validate(sp.Languages); err != nil {
			return err
		}
		if oldKey != "" {
			// copy blob to the new key inside the use case; old key removed
			// post-commit
			r, _, err := s.blob.Get(ctx, oldKey)
			if err != nil {
				return err
			}
			defer r.Close()
			if err := s.blob.Put(ctx, asset.StorageKey(a.SpaceID, a.ID, a.Filename), a.ContentType, a.SizeBytes, r); err != nil {
				return err
			}
		}
		if err := s.repo.Update(ctx, a); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.AssetUpdated{
			Space: a.SpaceID, ID: a.ID, Filename: a.Filename, ContentType: a.ContentType,
		})
	})
	if err != nil {
		return asset.Asset{}, err
	}
	if oldKey != "" {
		s.cleanupBlob(ctx, oldKey)
	}
	s.hooks.RunAfter(ctx, app.HookAssetUpdate, a)
	return a, nil
}

type DeleteCmd struct {
	SpaceID string
	ID      string
}

func (s *Service) Delete(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookAssetDelete, DeleteCmd{SpaceID: spaceID, ID: id})
	if err != nil {
		return err
	}
	cmd := mutated.(DeleteCmd)

	var a asset.Asset
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		a, err = s.repo.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		a.DeletedAt = &now
		if err := s.repo.SoftDelete(ctx, a); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.AssetDeleted{
			Space: a.SpaceID, ID: a.ID, Filename: a.Filename, ContentType: a.ContentType,
		})
	})
	if err != nil {
		return err
	}
	// Row is the source of truth; blob removal is best-effort post-commit.
	s.cleanupBlob(ctx, asset.StorageKey(a.SpaceID, a.ID, a.Filename))
	s.hooks.RunAfter(ctx, app.HookAssetDelete, a)
	return nil
}

func (s *Service) Get(ctx context.Context, spaceID, id string) (asset.Asset, error) {
	return s.repo.Get(ctx, spaceID, id)
}

func (s *Service) List(ctx context.Context, q ListQuery) ([]asset.Asset, int, error) {
	if q.Page < 1 {
		return nil, 0, domain.NewValidation("page", "must be >= 1")
	}
	if q.PerPage < 1 || q.PerPage > 100 {
		return nil, 0, domain.NewValidation("per_page", "must be between 1 and 100")
	}
	return s.repo.List(ctx, q)
}

func (s *Service) cleanupBlob(ctx context.Context, key string) {
	if err := s.blob.Delete(ctx, key); err != nil {
		s.log.Warn("asset: orphan blob cleanup failed", "key", key, "err", err)
	}
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
