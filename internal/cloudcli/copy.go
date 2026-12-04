package cloudcli

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/apicat/apicat/v3/internal/project"
)

type pendingPull struct {
	Revision  int64    `json:"revision"`
	Review    bool     `json:"review,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
}

// Revision and CopyID are also present in state written by pre-pull clients.
type revisionState struct {
	Revision int64        `json:"revision"`
	CopyID   string       `json:"copyId"`
	Pending  *pendingPull `json:"pending,omitempty"`
}

type workingCopy struct {
	client                       client
	path, dir, stateFile, dirArg string
	state                        revisionState
}

func openCopy(dirArgs []string) (*workingCopy, func(), error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, nil, err
	}
	target, err := project.ReadBinding(cwd)
	if err != nil {
		return nil, nil, err
	}
	if target == nil {
		return nil, nil, errors.New("bind this project before synchronizing documents")
	}
	if !idPattern.MatchString(target.ID) {
		return nil, nil, errors.New("invalid bound project ID")
	}
	c, err := active(target.Server)
	if err != nil {
		return nil, nil, err
	}
	w := &workingCopy{client: c, path: "/projects/" + target.ID}
	if len(dirArgs) == 1 {
		w.dirArg = dirArgs[0]
		w.dir, err = filepath.Abs(w.dirArg)
	} else {
		w.dir, err = project.DirFor(cwd)
	}
	if err != nil {
		return nil, nil, err
	}
	// Preserve the exact path used in revision keys by older CLI versions.
	w.stateFile, err = privatePath("revisions", strings.Join([]string{cwd, w.dir, target.Server, target.ID, c.session.Email}, "\x00"))
	if err != nil {
		return nil, nil, err
	}
	// Different logins or projects can point at the same physical spec directory.
	w.dir = filepath.Clean(w.dir)
	physical, err := physicalDir(w.dir)
	if err != nil {
		return nil, nil, err
	}
	lock, err := privatePath("locks", physical)
	if err != nil {
		return nil, nil, err
	}
	release, err := project.LockFile(lock + ".lock")
	if err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(w.stateFile)
	if errors.Is(err, os.ErrNotExist) {
		w.state.CopyID = rand.Text()
		return w, release, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &w.state)
	}
	if err == nil && (len(w.state.CopyID) != 26 || w.state.Revision < 0 || (w.state.Pending != nil && w.state.Pending.Revision <= w.state.Revision)) {
		err = errors.New("invalid revision or working copy ID")
	}
	if err != nil {
		release()
		return nil, nil, fmt.Errorf("reading %s: %w", w.stateFile, err)
	}
	return w, release, nil
}

// Resolve through the nearest existing ancestor for a first pull into a new directory.
func physicalDir(dir string) (string, error) {
	path, err := filepath.EvalSymlinks(dir)
	if !errors.Is(err, os.ErrNotExist) {
		return path, err
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		return "", err
	}
	path, err = physicalDir(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(path, filepath.Base(dir)), nil
}

func (w *workingCopy) save() error { return project.WriteJSON(w.stateFile, w.state) }

func (w *workingCopy) command(args string) string {
	return syncCommand(args, w.dirArg)
}

func syncCommand(args, dir string) string {
	cmd := "apicat-cli " + args
	if dir != "" {
		cmd += " '" + strings.ReplaceAll(dir, "'", "'\\''") + "'"
	}
	return cmd
}

func (w *workingCopy) reviewDir() string {
	return fmt.Sprintf("%s.merge-%d", w.stateFile, w.state.Pending.Revision)
}

func (w *workingCopy) pendingInstructions() string {
	p := w.state.Pending
	if !p.Review {
		return "resume with " + w.command("pull")
	}
	files := strings.Join(p.Conflicts, ", ")
	if files == "" {
		files = "merged document failed validation"
	}
	return fmt.Sprintf("%s\nCompare base/ and remote/ in %s (missing files indicate deletions or additions). Edit the working files in %s, then confirm with %s", files, w.reviewDir(), w.dir, w.command("pull --continue"))
}
