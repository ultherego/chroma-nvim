package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ultherego/chroma-nvim/cli/internal/installstate"
)

// unremovable makes one directory impossible to delete, by taking the write bit
// off the directory that holds it. The entry cannot be unlinked, so RemoveAll
// fails on it and on nothing else.
func unremovable(t *testing.T, dir string) {
	t.Helper()

	if os.Geteuid() == 0 {
		t.Skip("running as root, which is not stopped by a permission bit")
	}

	parent := filepath.Dir(dir)
	before, err := os.Stat(parent)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, before.Mode()) })
}

// **Point 10A.** An isolated installation whose data directory cannot be
// removed. The question is whether the record — the only map of what is left to
// clean up — survives the failure.
func TestAnIsolatedUninstallKeepsItsRecordWhenCleanupFails(t *testing.T) {
	fixed(t)

	paths, record := installed(t, nil)
	for _, dir := range []string{paths.DataDir, paths.CacheDir} {
		put(t, filepath.Join(dir, "something"), "chroma's own\n")
	}
	unremovable(t, paths.DataDir)

	installer := &Installer{}
	_, err := installer.Uninstall(paths, record)
	if err == nil {
		t.Fatal("the uninstall reported success although a removal could not happen")
	}

	if !exists(paths.DataDir) {
		t.Fatal("the data directory was removed after all, so this measures nothing")
	}

	t.Logf("data directory left behind: %v", exists(paths.DataDir))
	t.Logf("state directory still there: %v", exists(paths.StateDir))
	t.Logf("record still there:          %v", exists(paths.InstallState))

	if !exists(paths.InstallState) {
		t.Error("the record is gone while Chroma's own data directory is still there: nothing left can say what to finish")
	}
}

// **Point 10B.** A takeover where a Chroma-owned directory cannot be cleaned up
// before the borrowed state directory is handed back.
//
// State is the terminal resource: install.json lives under it, so handing it
// back is the moment Chroma loses the record. Doing that while an earlier
// obligation has failed is the same fault as 10A, in the shape schema 6 gives
// it.
func TestATakeoverDoesNotHandBackStateWhileCleanupIsUnfinished(t *testing.T) {
	fixed(t)

	paths := neovims(t, t.TempDir())
	theirs(t, paths)
	record := takeoverOver(t, paths)

	if len(record.Borrowed) != 4 {
		t.Fatalf("borrowed %d, want 4", len(record.Borrowed))
	}

	// Chroma's own directories, as a bootstrap would leave them.
	for _, dir := range []string{paths.DataDir, paths.CacheDir, paths.StateDir} {
		put(t, filepath.Join(dir, "chroma-put-this-here"), "not the user's\n")
	}

	// The cache cannot be moved out of the way, so its hand-back fails.
	unremovable(t, paths.CacheDir)

	installer := &Installer{}
	_, err := installer.Uninstall(paths, record)

	t.Logf("uninstall failed:            %v", err != nil)
	t.Logf("record still there:          %v", exists(paths.InstallState))
	t.Logf("user's cache back:           %v", !exists(borrowedBackup(record, "cache")))
	t.Logf("user's state back:           %v", !exists(borrowedBackup(record, "state")))

	if err == nil {
		t.Error("the uninstall reported success although the cache could not be handed back")
	}
	if !exists(paths.InstallState) {
		t.Error("the record is gone while a borrowed directory is still owed: a second run cannot finish what this one started")
	}
	if exists(borrowedBackup(record, "cache")) && !exists(borrowedBackup(record, "state")) {
		t.Error("the state directory was handed back while the cache was still owed, which is the order that loses the record")
	}
}

// reload reads the record back, which is the whole point of keeping it.
func reload(t *testing.T, paths Paths) installstate.State {
	t.Helper()

	record, found, err := installstate.Load(paths.InstallState)
	if err != nil || !found {
		t.Fatalf("the record a second run needs is unreadable: %v found=%v", err, found)
	}
	return record
}

// The other half of 10A: once whatever stopped the removal is out of the way, a
// second run finishes what the first one started.
func TestASecondUninstallFinishesWhatTheFirstCouldNot(t *testing.T) {
	fixed(t)

	paths, record := installed(t, nil)
	for _, dir := range []string{paths.DataDir, paths.CacheDir} {
		put(t, filepath.Join(dir, "something"), "chroma's own\n")
	}

	parent := filepath.Dir(paths.DataDir)
	before, err := os.Stat(parent)
	if err != nil {
		t.Fatal(err)
	}
	unremovable(t, paths.DataDir)

	installer := &Installer{}
	if _, err := installer.Uninstall(paths, record); err == nil {
		t.Fatal("the first run reported success")
	}

	// Whatever was in the way is gone now — a full disk emptied, a permission
	// restored, a file no longer open.
	if err := os.Chmod(parent, before.Mode()); err != nil {
		t.Fatal(err)
	}

	if _, err := installer.Uninstall(paths, reload(t, paths)); err != nil {
		t.Fatalf("the second run could not finish: %v", err)
	}

	for _, path := range []string{paths.DataDir, paths.CacheDir, paths.StateDir, paths.InstallState, paths.ConfigDir} {
		if exists(path) {
			t.Errorf("%s is still there after the second run", path)
		}
	}
}

// **The most important regression after schema 6.** A takeover that stops
// partway leaves some directories handed back and some still owed, and a second
// run must finish exactly the rest: not touch what has already gone home, and
// not leave the record behind when it is done.
func TestASecondUninstallFinishesATakeoverWithoutTouchingWhatWentHome(t *testing.T) {
	fixed(t)

	paths := neovims(t, t.TempDir())
	homes := theirs(t, paths)
	before := map[string]map[string]string{}
	for _, home := range homes {
		before[home] = manifest(t, home)
	}

	record := takeoverOver(t, paths)
	for _, dir := range []string{paths.DataDir, paths.CacheDir, paths.StateDir} {
		put(t, filepath.Join(dir, "chroma-put-this-here"), "not the user's\n")
	}

	parent := filepath.Dir(paths.CacheDir)
	mode, err := os.Stat(parent)
	if err != nil {
		t.Fatal(err)
	}
	unremovable(t, paths.CacheDir)

	installer := &Installer{}
	if _, err := installer.Uninstall(paths, record); err == nil {
		t.Fatal("the first run reported success although the cache could not be handed back")
	}

	// What the record has to say at this point: the configuration and the data
	// are somebody else's again, the cache and the state are still owed.
	stopped := reload(t, paths)
	for _, one := range stopped.Borrowed {
		switch one.Kind {
		case "configuration", "data":
			if one.Handover != installstate.HandoverHandedBack {
				t.Errorf("your %s went home but the record says %q", one.Kind, one.Handover)
			}
		case "cache", "state":
			if one.Handover == installstate.HandoverHandedBack {
				t.Errorf("your %s is still at %s but the record says it was given back", one.Kind, one.Backup)
			}
		}
	}

	// The two that went home are not moved again by the second run, which is
	// what "ownership does not come back" means in practice.
	returned := map[string]map[string]string{}
	for _, home := range []string{paths.ConfigDir, paths.DataDir} {
		returned[home] = manifest(t, home)
	}

	if err := os.Chmod(parent, mode.Mode()); err != nil {
		t.Fatal(err)
	}
	if _, err := installer.Uninstall(paths, stopped); err != nil {
		t.Fatalf("the second run could not finish: %v", err)
	}

	for home, was := range returned {
		compare(t, home+" (already handed back)", was, manifest(t, home))
	}
	for _, home := range homes {
		compare(t, home, before[home], manifest(t, home))
	}
	if exists(paths.InstallState) {
		t.Error("the record is still there after a finished uninstall")
	}
}

// And the ordinary case: everything works, and the record disappears at the very
// end rather than somewhere in the middle.
func TestAFinishedUninstallRemovesTheRecordLast(t *testing.T) {
	fixed(t)

	paths, record := installed(t, nil)
	for _, dir := range []string{paths.DataDir, paths.CacheDir} {
		put(t, filepath.Join(dir, "something"), "chroma's own\n")
	}

	installer := &Installer{}
	removal, err := installer.Uninstall(paths, record)
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}

	if last := removal.Removed[len(removal.Removed)-1]; last != paths.StateDir {
		t.Errorf("the last thing removed was %s, want the state directory %s", last, paths.StateDir)
	}
	for _, path := range []string{paths.StateDir, paths.InstallState} {
		if exists(path) {
			t.Errorf("%s survived a finished uninstall", path)
		}
	}
}

// Regression, and the worst thing found in this package: a takeover, one
// update, and an uninstall killed after the configuration had gone home. The
// copy of Chroma's tree it had moved aside carried a backup's name, the kept
// generation was already gone, and recovery read the pair as an interrupted
// rollback — renaming Chroma's tree over the configuration just given back, and
// the next uninstall then deleted that configuration as a generation.
func TestAKilledUninstallNeverTakesBackWhatItGave(t *testing.T) {
	stepping(t)

	paths := neovims(t, t.TempDir())
	homes := theirs(t, paths)
	before := map[string]map[string]string{}
	for _, home := range homes {
		before[home] = manifest(t, home)
	}

	record := takeoverOver(t, paths)
	updating := &Installer{Runner: &failAt{}}
	result, err := updating.Update(context.Background(), paths, prepared(t), shipped(t), nil, record)
	if err != nil {
		t.Fatalf("the update: %v", err)
	}
	record = result.State

	stopAt(t, faultAfterUserRestore)
	installer := &Installer{}
	if _, err := installer.Uninstall(paths, record); err == nil {
		t.Fatal("the uninstall was meant to stop partway")
	}
	faults = nil

	stopped := reload(t, paths)
	given := manifest(t, paths.ConfigDir)
	compare(t, "the configuration, once given back", before[paths.ConfigDir], given)

	// An update or a rollback has nothing to work on here, and must not treat
	// what stands at the configuration's path as a generation of Chroma's.
	var only *UninstallOnly
	if _, err := Recover(paths, stopped); !errors.As(err, &only) {
		t.Fatalf("recovery answered %v, want a refusal that only an uninstall may pass", err)
	}

	// The rest of what the killed process would have got through before it
	// died: the kept generation is gone, Chroma's own tree is still aside.
	if err := os.RemoveAll(stopped.Previous.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := Recover(paths, stopped); !errors.As(err, &only) {
		t.Fatalf("recovery answered %v, want a refusal that only an uninstall may pass", err)
	}
	compare(t, "the configuration, after recovery looked at it", before[paths.ConfigDir], manifest(t, paths.ConfigDir))

	removal, err := installer.Uninstall(paths, stopped)
	if err != nil {
		t.Fatalf("the second run could not finish: %v", err)
	}
	for _, home := range homes {
		compare(t, home, before[home], manifest(t, home))
	}
	if exists(paths.InstallState) {
		t.Error("the record is still there after a finished uninstall")
	}

	// What the first run moved aside is named for somebody to delete, under a
	// name recovery does not read as a generation.
	if len(removal.Leftover) != 1 || !strings.Contains(removal.Leftover[0], heldMark) {
		t.Fatalf("Leftover = %v, want the one tree the first run moved aside", removal.Leftover)
	}
	if matches, _ := filepath.Glob(paths.ConfigDir + backupMark + "*"); len(matches) != 0 {
		t.Errorf("%v would be read as a generation by the next recovery", matches)
	}
}

// Regression: an uninstall that could not finish keeps its record "so this can
// be run again" — and had already deleted the kept generation the record names,
// so the run again was refused before it began.
func TestAnUninstallCanBeRunAgainOnceTheKeptGenerationHasGone(t *testing.T) {
	stepping(t)

	paths, record := twoGenerations(t, nil)
	put(t, filepath.Join(paths.DataDir, "something"), "chroma's own\n")

	parent := filepath.Dir(paths.DataDir)
	mode, err := os.Stat(parent)
	if err != nil {
		t.Fatal(err)
	}
	unremovable(t, paths.DataDir)

	installer := &Installer{}
	if _, err := installer.Uninstall(paths, record); err == nil {
		t.Fatal("the first run reported success")
	}
	if err := os.Chmod(parent, mode.Mode()); err != nil {
		t.Fatal(err)
	}

	stopped := reload(t, paths)
	if exists(stopped.Previous.Path) {
		t.Fatal("the kept generation survived, so this is not the case under test")
	}

	// Every other command stops here; the uninstall is what this state is for.
	var only *UninstallOnly
	if _, err := Recover(paths, stopped); !errors.As(err, &only) {
		t.Fatalf("recovery answered %v, want a refusal that only an uninstall may pass", err)
	}

	if _, err := installer.Uninstall(paths, stopped); err != nil {
		t.Fatalf("the second run could not finish: %v", err)
	}
	for _, path := range []string{paths.DataDir, paths.StateDir, paths.ConfigDir} {
		if exists(path) {
			t.Errorf("%s is still there after the second run", path)
		}
	}
}

// Regression, from a machine it happened on: the directory holding the kept
// generation was removed by something that was not Chroma, and from then on
// `chroma update` refused — "an earlier operation did not finish and this cannot
// tell what to put back". Nothing had been interrupted and nothing needed
// putting back; the installed generation was whole. Losing the way back had
// been turned into losing the way forward.
func TestAKeptGenerationThatHasGoneCostsTheRollbackAndNothingElse(t *testing.T) {
	paths, record := twoGenerations(t, nil)
	before := manifest(t, paths.ConfigDir)

	gone := record.Previous.Path
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}

	// Looking is not repairing: a dry run reads this and writes nothing.
	found, err := DetectInterruption(paths, record)
	if err != nil {
		t.Fatalf("detection refused: %v", err)
	}
	if found == nil || found.Lost != gone {
		t.Fatalf("detection answered %+v, want the lost generation at %s", found, gone)
	}
	if kept := reload(t, paths); kept.Previous == nil {
		t.Fatal("looking rewrote the record")
	}

	why, err := Recover(paths, record)
	if err != nil {
		t.Fatalf("recovery refused: %v", err)
	}
	if !strings.Contains(why, gone) || !strings.Contains(why, "rollback") {
		t.Errorf("the explanation does not say what was lost and what that costs:\n%s", why)
	}

	// The record stops naming what is not there, so the next command has
	// nothing to explain and the rollback says there is nothing to go back to.
	after := reload(t, paths)
	if after.Previous != nil {
		t.Errorf("the record still names a previous generation at %s", after.Previous.Path)
	}
	if after.Version != record.Version {
		t.Errorf("the installed version changed from %q to %q", record.Version, after.Version)
	}
	compare(t, "the configuration", before, manifest(t, paths.ConfigDir))

	if again, err := DetectInterruption(paths, after); err != nil || again != nil {
		t.Errorf("a second look answered %+v, %v; want nothing left to say", again, err)
	}
}

// The other half of that rule. A kept generation that has gone is harmless only
// while the installed one is there to be carried forward; with the
// configuration gone too, or replaced by something that is not Chroma's, there
// is no generation at all and the uninstall is still the only way out.
func TestAKeptGenerationThatHasGoneIsStillARefusalWithoutAnInstalledOne(t *testing.T) {
	for name, spoil := range map[string]func(*testing.T, Paths){
		"the configuration is gone": func(t *testing.T, paths Paths) {
			if err := os.RemoveAll(paths.ConfigDir); err != nil {
				t.Fatal(err)
			}
		},
		"the configuration is not Chroma's": func(t *testing.T, paths Paths) {
			if err := os.RemoveAll(paths.ConfigDir); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(paths.ConfigDir, "init.lua"), "-- somebody else's\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			paths, record := twoGenerations(t, nil)
			if err := os.RemoveAll(record.Previous.Path); err != nil {
				t.Fatal(err)
			}
			spoil(t, paths)

			var only *UninstallOnly
			if _, err := Recover(paths, record); !errors.As(err, &only) {
				t.Fatalf("recovery answered %v, want a refusal that only an uninstall may pass", err)
			}
			if kept := reload(t, paths); kept.Previous == nil {
				t.Error("a refusal rewrote the record")
			}
		})
	}
}
