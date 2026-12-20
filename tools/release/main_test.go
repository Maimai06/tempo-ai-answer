package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func contextEnv(tag string) map[string]string {
	return map[string]string{"CNB": "true", "CNB_EVENT": "tag_push", "CNB_IS_TAG": "true", "CNB_BRANCH": tag, "CNB_COMMIT": strings.Repeat("a", 40), "CNB_TAG_MESSAGE": "Changes\n\nLiteral `$()` and `${CNB_TOKEN}` remain text.\n"}
}

func TestContextRequiresTagBuildAndPreservesNotes(t *testing.T) {
	for _, tag := range []string{"v2.0.0", "v2.0.0-rc.3", "v2.0.0-alpha.1+build.4"} {
		env := contextEnv(tag)
		state, err := readContext(func(key string) string { return env[key] })
		if err != nil || state.prerelease != strings.Contains(tag, "-") || state.notes != env["CNB_TAG_MESSAGE"] {
			t.Fatalf("tag=%s state=%+v err=%v", tag, state, err)
		}
	}
	for key, value := range map[string]string{"CNB": "false", "CNB_EVENT": "push", "CNB_IS_TAG": "false", "CNB_COMMIT": "short", "CNB_TAG_MESSAGE": " "} {
		env := contextEnv("v2.0.0-rc.3")
		env[key] = value
		if _, err := readContext(func(key string) string { return env[key] }); err == nil {
			t.Fatal("untrusted context accepted:", key)
		}
	}
	for _, tag := range []string{"main", "python-v1", "v2.0", "v02.0.0", "v2.0.0-01", "v2.0.0-rc..1", "v2.0.0/other"} {
		env := contextEnv(tag)
		if _, err := readContext(func(key string) string { return env[key] }); err == nil {
			t.Fatal("invalid version accepted:", tag)
		}
	}
}

func fixtureZIP(t *testing.T, path string, build manifest, extras map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	binary := "tempo-ai-answer"
	if build.GOOS == "windows" {
		binary += ".exe"
	}
	contents := []byte("fixture binary for " + build.GOOS + "/" + build.GOARCH)
	hash := sha256.Sum256(contents)
	build.BinarySHA256 = hex.EncodeToString(hash[:])
	encoded, err := json.Marshal(build)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{binary: contents, "manifest.json": encoded, "README.md": []byte("usage"), "LICENSE": []byte("license"), "THIRD_PARTY_NOTICES.txt": []byte("notices")}
	for name, value := range extras {
		files[name] = []byte(value)
	}
	for name, contents := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0644)
		if name == binary {
			header.SetMode(0755)
		}
		entry, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(contents); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func fixtureArtifacts(t *testing.T, dir string, state releaseContext) {
	t.Helper()
	for _, target := range targets {
		fixtureZIP(t, filepath.Join(dir, assetName(state.tag, target[0], target[1])), manifest{Version: state.tag, Commit: state.commit, GOOS: target[0], GOARCH: target[1], Variant: "executable-only"}, nil)
	}
	writeSums(t, dir, state)
}

func writeSums(t *testing.T, dir string, state releaseContext) {
	t.Helper()
	lines := []string{}
	for _, target := range targets {
		name := assetName(state.tag, target[0], target[1])
		hash, err := fileSHA256(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, hash+"  "+name)
	}
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
}

func fixtureContext() releaseContext {
	return releaseContext{tag: "v2.0.0-rc.3", commit: strings.Repeat("a", 40), notes: "Release notes\n", prerelease: true}
}

func TestVerifyCompleteReleaseArtifacts(t *testing.T) {
	state := fixtureContext()
	dir := t.TempDir()
	fixtureArtifacts(t, dir, state)
	if err := verifyArtifacts(dir, state); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseRejectsCorruptOrMixedArtifacts(t *testing.T) {
	for _, kind := range []string{"missing", "tampered", "extra version", "config in ZIP", "dirty manifest", "wrong commit", "wrong version", "wrong target", "wrong checksum", "incomplete checksums", "duplicate checksums", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			state := fixtureContext()
			dir := t.TempDir()
			fixtureArtifacts(t, dir, state)
			first := filepath.Join(dir, assetName(state.tag, "windows", "amd64"))
			sums := filepath.Join(dir, "SHA256SUMS")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			build := manifest{Version: state.tag, Commit: state.commit, GOOS: "windows", GOARCH: "amd64", Variant: "executable-only"}
			switch kind {
			case "missing":
				must(os.Remove(first))
			case "tampered":
				f, err := os.OpenFile(first, os.O_APPEND|os.O_WRONLY, 0644)
				must(err)
				_, err = f.WriteString("tampered")
				must(err)
				must(f.Close())
			case "extra version":
				must(os.WriteFile(filepath.Join(dir, "old.zip"), []byte("old"), 0644))
			case "config in ZIP":
				fixtureZIP(t, first, build, map[string]string{"config.json": "private"})
				writeSums(t, dir, state)
			case "dirty manifest":
				build.Dirty = true
				fixtureZIP(t, first, build, nil)
				writeSums(t, dir, state)
			case "wrong commit":
				build.Commit = strings.Repeat("b", 40)
				fixtureZIP(t, first, build, nil)
				writeSums(t, dir, state)
			case "wrong version":
				build.Version = "v1.0.0"
				fixtureZIP(t, first, build, nil)
				writeSums(t, dir, state)
			case "wrong target":
				build.GOARCH = "arm64"
				fixtureZIP(t, first, build, nil)
				writeSums(t, dir, state)
			case "wrong checksum":
				data, err := os.ReadFile(sums)
				must(err)
				must(os.WriteFile(sums, append([]byte(strings.Repeat("0", 64)), data[64:]...), 0644))
			case "incomplete checksums":
				data, err := os.ReadFile(sums)
				must(err)
				must(os.WriteFile(sums, []byte(strings.Join(strings.Split(string(data), "\n")[1:], "\n")), 0644))
			case "duplicate checksums":
				data, err := os.ReadFile(sums)
				must(err)
				must(os.WriteFile(sums, append(data, []byte(strings.Split(string(data), "\n")[0]+"\n")...), 0644))
			case "symlink":
				data, err := os.ReadFile(first)
				must(err)
				replacement := filepath.Join(t.TempDir(), "outside.zip")
				must(os.WriteFile(replacement, data, 0644))
				must(os.Remove(first))
				must(os.Symlink(replacement, first))
			}
			if err := verifyArtifacts(dir, state); err == nil {
				t.Fatal("invalid publish set accepted")
			}
		})
	}
}

func TestMetadataIsRetryableAndUsesBooleanReleaseFlags(t *testing.T) {
	dir := t.TempDir()
	state := fixtureContext()
	state.notes = "# Changes\n`$(command)` stays literal.\n"
	for _, pre := range []bool{true, false} {
		state.prerelease = pre
		if err := writeMetadata(dir, state); err != nil {
			t.Fatal(err)
		}
		if err := writeMetadata(dir, state); err != nil {
			t.Fatal("same-run preparation cannot be retried:", err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "OPTIONS.json"))
		if err != nil {
			t.Fatal(err)
		}
		var options map[string]bool
		if err := json.Unmarshal(data, &options); err != nil {
			t.Fatal(err)
		}
		if options["preRelease"] != pre || options["latest"] == pre {
			t.Fatal(options)
		}
		notes, err := os.ReadFile(filepath.Join(dir, "NOTES.md"))
		if err != nil || string(notes) != state.notes {
			t.Fatal("tag description changed")
		}
	}
	path := filepath.Join(dir, "NOTES.md")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "outside"), path); err != nil {
		t.Fatal(err)
	}
	if err := writeMetadata(dir, state); err == nil {
		t.Fatal("metadata symlink followed")
	}
}

func TestGitReleaseRequiresCleanAnnotatedMatchingTag(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, data)
		}
		return strings.TrimSpace(string(data))
	}
	git("init", "--initial-branch=main")
	git("config", "user.name", "Release Fixture")
	git("config", "user.email", "release@example.invalid")
	if err := os.WriteFile(filepath.Join(root, "source.txt"), []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "source.txt")
	git("commit", "-m", "fixture")
	state := fixtureContext()
	state.commit = git("rev-parse", "HEAD")
	git("tag", "-a", state.tag, "-m", "notes")
	if err := verifyGit(root, state); err != nil {
		t.Fatal(err)
	}
	invalid := state
	invalid.commit = strings.Repeat("b", 40)
	if err := verifyGit(root, invalid); err == nil {
		t.Fatal("mismatched commit accepted")
	}
	git("tag", "v2.0.0")
	invalid = state
	invalid.tag = "v2.0.0"
	if err := verifyGit(root, invalid); err == nil {
		t.Fatal("lightweight tag accepted")
	}
	if err := os.WriteFile(filepath.Join(root, "source.txt"), []byte("dirty"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := verifyGit(root, state); err == nil {
		t.Fatal("dirty checkout accepted")
	}
}
