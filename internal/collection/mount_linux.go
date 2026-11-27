package collection

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var mountEscapes = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, "\\")

func networkAt(table, root string) (networkLocation, error) {
	data, err := os.ReadFile(table)
	if err != nil {
		return networkLocation{}, err
	}
	longest := 0
	var found networkLocation
	for _, line := range strings.Split(string(data), "\n") {
		before, after, ok := strings.Cut(line, " - ")
		if !ok {
			continue
		}
		left, right := strings.Fields(before), strings.Fields(after)
		if len(left) < 5 || len(right) < 2 {
			continue
		}
		point := mountEscapes.Replace(left[4])
		if len(point) < longest || root != point && !strings.HasPrefix(root, strings.TrimSuffix(point, "/")+"/") {
			continue
		}
		longest = len(point)
		found = networkLocation{} // A nested local mount can cover the network filesystem.
		switch right[0] {
		case "cifs", "smb3", "smbfs", "nfs", "nfs4", "fuse.sshfs", "fuse.rclone", "ceph", "glusterfs", "fuse.glusterfs", "davfs", "fuse.davfs", "fuse.gvfsd-fuse":
			found = networkLocation{Source: mountEscapes.Replace(right[1]), Directory: filepath.Join(mountEscapes.Replace(left[3]), strings.TrimPrefix(root, point))}
		}
	}
	return found, nil
}

func (s *Store) initMount(table string) error {
	if table == "" {
		table = "/proc/self/mountinfo"
	}
	if s.networkShare == nil {
		present, err := networkAt(table, s.Root)
		if err != nil || present.Source == "" {
			// Systems without procfs still support ordinary filesystem access.
			return nil
		}
		s.networkShare = &present
		if err := s.saveIndex(s.state); err != nil {
			return err
		}
	} else if s.networkShare.Source == "" || !filepath.IsAbs(s.networkShare.Directory) {
		return errors.New("Ungültige Netzfreigabe im lokalen Cache")
	}
	expected := *s.networkShare
	s.mountAvailable = func() error {
		present, err := networkAt(table, s.Root)
		if err != nil {
			return err
		}
		if expected != present {
			return errors.New("Die gewählte Netzfreigabe ist nicht eingehängt")
		}
		return nil
	}
	return nil
}
