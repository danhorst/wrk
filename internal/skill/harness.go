package skill

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const receiptDirectory = ".wrk-workspaces"
const receiptEntry = "skill-link.json"
const stagedEntry = "pending-skill-link"

// Harness manages the skill component of the effective harness profile.
func Harness(action, host, skillRoot string, embedded []byte) (profile, status string, err error) {
	return manage(action, host, skillRoot, embedded, os.Executable, true)
}

type installation struct {
	link, target, receipt string
	current               os.FileInfo
	witness               *linkReceipt
	standalone            bool
}

func inspect(profile, target string, standalone bool) (installation, error) {
	s := installation{
		link: filepath.Join(profile, "skills", name), target: target,
		receipt: filepath.Join(profile, receiptDirectory), standalone: standalone,
	}
	for _, dir := range []string{profile, filepath.Dir(s.link), s.receipt} {
		if err := safeDirectory(dir); err != nil {
			return s, err
		}
	}
	if info, err := os.Lstat(s.receipt); err == nil && info.Mode().Perm() != 0o700 {
		return s, fmt.Errorf("expected private receipt directory %q", s.receipt)
	}
	var err error
	s.witness, err = readReceipt(s.receiptLink())
	if err != nil {
		return s, err
	}
	stage := filepath.Join(s.receipt, stagedEntry)
	pending, err := optionalEntry(stage)
	if err != nil {
		return s, err
	}
	if pending != nil && (!ownedLink(stage, target) ||
		pending.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid())) {
		return s, fmt.Errorf("preserving changed pending skill link %q", stage)
	}
	s.current, err = optionalEntry(s.link)
	if pending != nil && (s.current != nil || (s.witness != nil && !s.witness.matches(stage, pending))) {
		return s, fmt.Errorf("conflicting pending skill link %q", stage)
	}
	return s, err
}

func optionalEntry(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return info, err
}

func (s installation) receiptLink() string {
	return filepath.Join(s.receipt, receiptEntry)
}

func (s installation) ownsCurrent() bool {
	return s.current != nil && s.witness != nil && s.witness.matches(s.link, s.current)
}

func (s installation) status() string {
	if s.current == nil {
		return "missing"
	}
	if (s.witness == nil || s.ownsCurrent()) && ownedLink(s.link, s.target) && s.verifySource() == nil {
		return "installed"
	}
	return "changed"
}

func manage(action, host, skillRoot string, embedded []byte, executable func() (string, error), harness bool) (string, string, error) {
	profile, err := effectiveProfile(host)
	if err != nil {
		return profile, "unknown", err
	}
	standalone := skillRoot == ""
	if standalone {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil || !filepath.IsAbs(home) || filepath.Clean(home) != home {
			return profile, "unknown", errors.New("an absolute home directory is required")
		}
		skillRoot = filepath.Join(home, ".local", "share", "wrk", "skills")
	}
	target := filepath.Join(skillRoot, name)
	source := systemPath(skillRoot)
	if !filepath.IsAbs(source) || containsPath(profile, source) || containsPath(source, profile) {
		return profile, "unknown", errors.New("the profile and shared skill source require separate absolute paths")
	}
	if standalone && action != "uninstall" {
		if err := safeDirectory(target); err != nil {
			return profile, "unknown", err
		}
	}
	s, err := inspect(profile, target, standalone)
	if err != nil {
		return profile, "unknown", err
	}
	status := s.status()
	if action == "install" || action == "check" {
		var capabilities []string
		if harness {
			capabilities = []string{"workspace_verify", "guarded_register"}
		}
		if err := probePackage(executable, capabilities...); err != nil {
			return profile, status, err
		}
	}
	// A stable package path can survive a downgrade or a partial upgrade.
	// Validate its contents before creating any profile entries.
	if (!standalone && harness && action != "uninstall") || (standalone && action == "check" && status == "installed") {
		current, err := readRegular(filepath.Join(target, "SKILL.md"))
		if err != nil {
			return profile, "unknown", err
		}
		if len(embedded) == 0 || !bytes.Equal(current, embedded) {
			return profile, "incompatible", errors.New("the installed skill does not match this wrk release")
		}
	}
	if action == "check" {
		return profile, status, nil
	}
	if action == "install" && standalone {
		for _, entry := range []string{"SKILL.md", ".wrk-owner"} {
			path := filepath.Join(target, entry)
			info, err := optionalEntry(path)
			if err != nil {
				return profile, status, err
			}
			if info != nil && !info.Mode().IsRegular() {
				return profile, status, fmt.Errorf("unsafe shared skill entry %q", path)
			}
		}
	}
	if action == "uninstall" && s.current == nil && s.witness == nil {
		return profile, status, nil
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return profile, status, err
	}
	unlock, err := lockDirectory(profile)
	if err != nil {
		return profile, status, err
	}
	defer unlock()
	s, err = inspect(profile, target, standalone)
	if err != nil {
		return profile, "unknown", err
	}
	if action == "uninstall" {
		err = s.uninstall(harness)
	} else {
		err = s.install(harness, standalone, embedded)
	}
	current, inspectErr := inspect(profile, target, standalone)
	if inspectErr != nil {
		return profile, "unknown", errors.Join(err, inspectErr)
	}
	if !harness && err == nil {
		if s.current == nil && current.current != nil {
			fmt.Printf("Linked wrk workspace skill: %s -> %s\n", s.link, s.target)
		}
		if s.current != nil && current.current == nil {
			fmt.Printf("Removed wrk workspace skill link: %s\n", s.link)
		}
	}
	return profile, current.status(), err
}

func (s installation) install(harness, standalone bool, embedded []byte) error {
	if s.current != nil && !ownedLink(s.link, s.target) {
		if harness {
			return fmt.Errorf("preserving changed skill entry %q", s.link)
		}
		fmt.Fprintln(os.Stderr, "Preserving unrelated skill entry", s.link)
		return nil
	}
	if s.witness != nil && s.witness.Target != s.target {
		return fmt.Errorf("preserving changed ownership receipt %q", s.receiptLink())
	}
	if s.current != nil && s.witness != nil && !s.ownsCurrent() {
		return fmt.Errorf("preserving replaced skill link %q", s.link)
	}
	if standalone {
		if err := prepareSource(s.target, embedded); err != nil {
			return err
		}
	}
	if err := packagedSkill(s.target); err != nil {
		return err
	}
	if s.current != nil {
		if !harness && s.witness != nil {
			return s.removeReceipt()
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.link), 0o755); err != nil {
		return err
	}
	if !harness {
		if s.witness != nil {
			if err := s.removeReceipt(); err != nil {
				return err
			}
		}
		return os.Symlink(s.target, s.link)
	}

	return s.publish()
}

func prepareSource(target string, embedded []byte) error {
	if !filepath.IsAbs(target) {
		return errors.New("an absolute skill source is required")
	}
	if err := safeDirectory(target); err != nil {
		return err
	}
	parent := systemPath(filepath.Dir(target))
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	unlock, err := lockDirectory(parent)
	if err != nil {
		return err
	}
	defer unlock()
	return materialize(target, embedded)
}

func containsPath(parent, child string) bool {
	// Conservatively reject aliases on case-insensitive and normalizing
	// filesystems. Locking the same directory twice would deadlock.
	fold := cases.Fold()
	parent = norm.NFC.String(fold.String(parent))
	child = norm.NFC.String(fold.String(child))
	return child == parent || strings.HasPrefix(child, parent+string(filepath.Separator))
}

func (s installation) verifySource() error {
	if err := packagedSkill(s.target); err != nil {
		return err
	}
	if s.standalone {
		if err := safeDirectory(s.target); err != nil {
			return err
		}
		marker, markerErr := readRegular(filepath.Join(s.target, ".wrk-owner"))
		current, currentErr := readRegular(filepath.Join(s.target, "SKILL.md"))
		if markerErr != nil || currentErr != nil || string(marker) != digest(current) {
			return fmt.Errorf("shared skill source changed at %q", s.target)
		}
	}
	return nil
}

func packagedSkill(target string) error {
	if info, err := os.Stat(filepath.Join(target, "SKILL.md")); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("the packaged skill is missing at %s", target)
	}
	return nil
}

func (s installation) uninstall(harness bool) error {
	if harness && s.witness == nil {
		return nil
	}
	if s.current != nil {
		if s.witness != nil && !s.ownsCurrent() {
			return fmt.Errorf("preserving replaced skill link %q", s.link)
		}
		if !harness && !ownedLink(s.link, s.target) {
			return nil
		}
		if err := os.Remove(s.link); err != nil {
			return err
		}
	}
	if s.witness != nil {
		return s.removeReceipt()
	}
	return nil
}

type linkReceipt struct {
	Target   string `json:"target"`
	Device   uint64 `json:"device"`
	Inode    uint64 `json:"inode"`
	Modified int64  `json:"modified_unix_nano"`
}

func readReceipt(path string) (*linkReceipt, error) {
	info, err := optionalEntry(path)
	if err != nil || info == nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 ||
		info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || info.Size() > 8192 {
		return nil, fmt.Errorf("unsafe ownership receipt %q", path)
	}
	data, err := readRegular(path)
	if err != nil {
		return nil, err
	}
	var receipt linkReceipt
	if json.Unmarshal(data, &receipt) != nil || !filepath.IsAbs(receipt.Target) || receipt.Inode == 0 {
		return nil, fmt.Errorf("invalid ownership receipt %q", path)
	}
	// Receipts are private, machine-written files. Refuse ambiguous JSON
	// (including repeated or unknown fields) before using it for removal.
	canonical, err := json.Marshal(receipt)
	if err != nil || !bytes.Equal(data, canonical) {
		return nil, fmt.Errorf("changed ownership receipt %q", path)
	}
	return &receipt, nil
}

func identity(info os.FileInfo, target string) linkReceipt {
	stat := info.Sys().(*syscall.Stat_t)
	return linkReceipt{target, uint64(stat.Dev), uint64(stat.Ino), info.ModTime().UnixNano()}
}

func (r linkReceipt) matches(path string, info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0 && identity(info, r.Target) == r && ownedLink(path, r.Target)
}

func (s installation) publish() error {
	if err := os.Mkdir(s.receipt, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	stage := filepath.Join(s.receipt, stagedEntry)
	pending, err := optionalEntry(stage)
	if err != nil {
		return err
	}
	if pending == nil {
		if err := os.Symlink(s.target, stage); err != nil {
			return err
		}
		pending, err = os.Lstat(stage)
		if err != nil {
			return err
		}
	}
	if !ownedLink(stage, s.target) {
		return fmt.Errorf("preserving changed pending skill link %q", stage)
	}
	receipt := identity(pending, s.target)
	if s.witness == nil || *s.witness != receipt {
		if err := s.writeReceipt(receipt); err != nil {
			return err
		}
	}
	// Publish only after the private receipt proves which inode belongs to wrk.
	// Keep the original directory locked throughout the recheck and publish.
	if current, err := optionalEntry(s.link); err != nil {
		return err
	} else if current != nil {
		return fmt.Errorf("preserving changed skill entry %q", s.link)
	}
	return os.Rename(stage, s.link)
}

func (s installation) writeReceipt(receipt linkReceipt) error {
	data, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(s.receipt, ".skill-link-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), s.receiptLink())
}

func (s installation) removeReceipt() error {
	stage := filepath.Join(s.receipt, stagedEntry)
	info, err := optionalEntry(stage)
	if err != nil {
		return err
	}
	if info != nil {
		if !s.witness.matches(stage, info) {
			return fmt.Errorf("preserving changed pending skill link %q", stage)
		}
		if err := os.Remove(stage); err != nil {
			return err
		}
	}
	return os.Remove(s.receiptLink())
}
