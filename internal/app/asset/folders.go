package asset

import (
	"context"
	"errors"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
)

type FolderCreateCmd struct {
	SpaceID  string
	ParentID *string
	Name     string
}

func (s *Service) CreateFolder(ctx context.Context, cmd FolderCreateCmd) (asset.Folder, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookAssetFolderCreate, cmd)
	if err != nil {
		return asset.Folder{}, err
	}
	cmd = mutated.(FolderCreateCmd)

	now := s.clock.Now()
	f := asset.Folder{
		ID: s.ids.NewID(), SpaceID: cmd.SpaceID, ParentID: cmd.ParentID,
		Name: cmd.Name, CreatedAt: now, UpdatedAt: now,
	}
	if err := f.Validate(); err != nil {
		return asset.Folder{}, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if cmd.ParentID != nil {
			if _, err := s.folders.Get(ctx, cmd.SpaceID, *cmd.ParentID); err != nil {
				return domain.NewValidation("parent_id", "parent folder does not exist")
			}
		}
		return s.folders.Insert(ctx, f)
	})
	if err != nil {
		return asset.Folder{}, err
	}
	s.hooks.RunAfter(ctx, app.HookAssetFolderCreate, f)
	return f, nil
}

type FolderUpdateCmd struct {
	SpaceID  string
	ID       string
	Name     string
	ParentID *string
}

func (s *Service) UpdateFolder(ctx context.Context, cmd FolderUpdateCmd) (asset.Folder, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookAssetFolderUpdate, cmd)
	if err != nil {
		return asset.Folder{}, err
	}
	cmd = mutated.(FolderUpdateCmd)

	var f asset.Folder
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		f, err = s.folders.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		if cmd.ParentID != nil {
			if err := s.checkFolderCycle(ctx, cmd.SpaceID, cmd.ID, *cmd.ParentID); err != nil {
				return err
			}
		}
		f.Name = cmd.Name
		f.ParentID = cmd.ParentID
		f.UpdatedAt = s.clock.Now()
		if err := f.Validate(); err != nil {
			return err
		}
		return s.folders.Update(ctx, f)
	})
	if err != nil {
		return asset.Folder{}, err
	}
	s.hooks.RunAfter(ctx, app.HookAssetFolderUpdate, f)
	return f, nil
}

func (s *Service) DeleteFolder(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookAssetFolderDelete, DeleteCmd{SpaceID: spaceID, ID: id})
	if err != nil {
		return err
	}
	cmd := mutated.(DeleteCmd)

	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		children, err := s.folders.CountChildren(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		assets, err := s.folders.CountAssets(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		if children > 0 || assets > 0 {
			return domain.ErrConflict
		}
		return s.folders.Delete(ctx, cmd.SpaceID, cmd.ID)
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookAssetFolderDelete, cmd)
	return nil
}

func (s *Service) ListFolders(ctx context.Context, spaceID string) ([]asset.Folder, error) {
	return s.folders.List(ctx, spaceID)
}

// checkFolderCycle walks the parent chain of the proposed parent; finding
// the moved folder (or the folder being its own parent) is a cycle.
func (s *Service) checkFolderCycle(ctx context.Context, spaceID, folderID, newParentID string) error {
	cur := newParentID
	for range 100 { // depth bound; deeper hierarchies are nonsensical
		if cur == folderID {
			return domain.NewValidation("parent_id", "cannot move a folder into its own subtree")
		}
		parent, err := s.folders.Get(ctx, spaceID, cur)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NewValidation("parent_id", "parent folder does not exist")
		}
		if err != nil {
			return err
		}
		if parent.ParentID == nil {
			return nil
		}
		cur = *parent.ParentID
	}
	return domain.NewValidation("parent_id", "folder hierarchy too deep")
}
