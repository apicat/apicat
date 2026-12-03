package cloudcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/apicat/apicat/v3/internal/project"
	"github.com/apicat/apicat/v3/internal/snapshot"
)

type sourceRevision struct {
	Revision int64           `json:"revision"`
	Source   snapshot.Bundle `json:"source"`
}

func (w *workingCopy) source(ctx context.Context, revision int64) (sourceRevision, error) {
	path := w.path + "/source"
	if revision > 0 {
		path += "?revision=" + strconv.FormatInt(revision, 10)
	}
	var result sourceRevision
	if err := w.client.callLimit(ctx, "GET", path, nil, &result, snapshot.MaxWireBytes); err != nil {
		return result, err
	}
	if result.Revision <= 0 || (revision != 0 && result.Revision != revision) {
		return result, errors.New("unexpected source revision")
	}
	if err := result.Source.Validate(ctx); err != nil {
		return result, fmt.Errorf("invalid source for revision %d: %w", result.Revision, err)
	}
	return result, nil
}

func pull(ctx context.Context, args []string) error {
	args = args[1:]
	confirm := false
	if len(args) > 0 && args[0] == "--continue" {
		confirm = true
		args = args[1:]
	}
	if len(args) > 1 || (len(args) == 1 && strings.HasPrefix(args[0], "--")) {
		return errors.New("usage: apicat-cli pull [--continue] [spec-directory]")
	}
	w, release, err := openCopy(args)
	if err != nil {
		return err
	}
	defer release()
	pending := w.state.Pending
	if confirm && (pending == nil || !pending.Review) {
		return errors.New("no completed pull awaiting conflict resolution")
	}
	// An interrupted pull always resumes the same immutable revision, even if
	// someone has published again. The server will check the version on publish.
	var want int64
	if pending != nil {
		want = pending.Revision
	}
	remote, err := w.source(ctx, want)
	if err != nil {
		return err
	}
	if pending != nil && pending.Review {
		if !confirm {
			return fmt.Errorf("revision %d awaits resolution: %s", want, w.pendingInstructions())
		}
		if err := validateWorkingFiles(ctx, w.dir); err != nil {
			return err
		}
		return w.finishPull()
	}
	if remote.Revision == w.state.Revision {
		fmt.Printf("Already based on revision %d. Local files preserved.\n", remote.Revision)
		return nil
	}
	if remote.Revision < w.state.Revision {
		return fmt.Errorf("cloud revision %d precedes local base %d", remote.Revision, w.state.Revision)
	}
	var base snapshot.Bundle
	if w.state.Revision > 0 {
		old, err := w.source(ctx, w.state.Revision)
		if err != nil {
			return fmt.Errorf("retrieving common base %d: %w", w.state.Revision, err)
		}
		base = old.Source
	}
	return w.applyPull(ctx, base, remote)
}

func (w *workingCopy) applyPull(ctx context.Context, base snapshot.Bundle, remote sourceRevision) error {
	if err := os.MkdirAll(w.dir, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(w.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	protectsSettings, err := containsProjectSettings(w.dir)
	if err != nil {
		return err
	}
	changes, conflicts, err := planPull(ctx, root, base, remote.Source, protectsSettings)
	if err != nil {
		return err
	}
	// Persist the target before touching files. Publish is now blocked until
	// all writes succeed and the resulting working document renders.
	if previous := w.state.Pending; previous != nil {
		conflicts = append(conflicts, previous.Conflicts...)
	}
	slices.Sort(conflicts)
	conflicts = slices.Compact(conflicts)
	w.state.Pending = &pendingPull{Revision: remote.Revision, Conflicts: conflicts}
	if err := w.save(); err != nil {
		return err
	}
	for _, change := range changes {
		if _, needsReview := slices.BinarySearch(conflicts, change.name); needsReview {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := applyChange(root, change); err != nil {
			return fmt.Errorf("applying %s: %w", change.name, err)
		}
	}
	var validationErr error
	if len(conflicts) == 0 {
		validationErr = validateWorkingFiles(ctx, w.dir)
		if validationErr == nil {
			return w.finishPull()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if err := saveComparison(w.reviewDir(), base, remote.Source); err != nil {
		return err
	}
	w.state.Pending.Review = true
	if err := w.save(); err != nil {
		return err
	}
	if validationErr != nil {
		return fmt.Errorf("%w\n%s", validationErr, w.pendingInstructions())
	}
	return fmt.Errorf("conflicts pulling revision %d: %s", remote.Revision, w.pendingInstructions())
}

// The default spec directory can also contain the project fallback setting.json.
func containsProjectSettings(dir string) (bool, error) {
	projectsDir, err := project.Root()
	if err != nil {
		return false, err
	}
	physical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false, err
	}
	projectsInfo, statErr := os.Stat(projectsDir)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return false, statErr
	}
	parentInfo, err := os.Stat(filepath.Dir(physical))
	if err != nil {
		return false, err
	}
	return projectsInfo != nil && os.SameFile(parentInfo, projectsInfo), nil
}

func validateWorkingFiles(ctx context.Context, dir string) error {
	b, err := snapshot.Collect(ctx, dir)
	if err == nil {
		_, err = b.Render(ctx)
	}
	if err != nil {
		return fmt.Errorf("validating merged document in %s: %w", dir, err)
	}
	return nil
}

func (w *workingCopy) finishPull() error {
	pending := w.state.Pending
	reviewDir := w.reviewDir()
	w.state.Revision = pending.Revision
	w.state.Pending = nil
	if err := w.save(); err != nil {
		return err
	}
	if pending.Review {
		if err := os.RemoveAll(reviewDir); err != nil {
			fmt.Fprintf(os.Stderr, "Removing comparison files: %v\n", err)
		}
	}
	fmt.Printf("Pulled revision %d into %s.\n", w.state.Revision, w.dir)
	return nil
}
