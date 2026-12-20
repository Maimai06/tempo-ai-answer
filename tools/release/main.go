// release 校验 tag 产物并准备原生 git:release 参数，不联网、不直接发布。
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const numeric = `(?:0|[1-9][0-9]*)`
const identifier = `(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)`

var semver = regexp.MustCompile(`^v` + numeric + `\.` + numeric + `\.` + numeric + `(?:-(` + identifier + `(?:\.` + identifier + `)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

var targets = [][2]string{{"windows", "amd64"}, {"darwin", "amd64"}, {"darwin", "arm64"}, {"linux", "amd64"}}

type releaseContext struct {
	tag, commit, notes string
	prerelease         bool
}
type manifest struct {
	Version      string `json:"version"`
	Commit       string `json:"commit"`
	GOOS         string `json:"goos"`
	GOARCH       string `json:"goarch"`
	Variant      string `json:"variant"`
	Dirty        bool   `json:"dirty"`
	CGO          bool   `json:"cgo"`
	BinarySHA256 string `json:"binary_sha256"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "发布准备失败：", err)
		os.Exit(1)
	}
}

func run() error {
	state, err := readContext(os.Getenv)
	if err != nil {
		return err
	}
	if err := verifyGit(".", state); err != nil {
		return err
	}
	if err := verifyArtifacts("artifacts/release", state); err != nil {
		return err
	}
	if err := writeMetadata("artifacts/release-metadata", state); err != nil {
		return err
	}
	fmt.Printf("%s：四平台 ZIP、manifest 和 SHA256SUMS 校验通过；已准备发布说明（预发布=%t）。\n", state.tag, state.prerelease)
	return nil
}

func readContext(env func(string) string) (releaseContext, error) {
	if env("CNB") != "true" || env("CNB_EVENT") != "tag_push" || env("CNB_IS_TAG") != "true" {
		return releaseContext{}, errors.New("只接受 CNB tag_push 构建，不在分支或 PR 中创建发布参数")
	}
	tag := env("CNB_BRANCH")
	parts := semver.FindStringSubmatch(tag)
	if parts == nil {
		return releaseContext{}, errors.New("发布标签必须是 v 开头的 SemVer，如 v2.0.0 或 v2.0.0-rc.2")
	}
	commit := env("CNB_COMMIT")
	if matched, _ := regexp.MatchString(`^[a-f0-9]{40}$`, commit); !matched {
		return releaseContext{}, errors.New("CNB_COMMIT 不是完整提交号")
	}
	notes := env("CNB_TAG_MESSAGE")
	if strings.TrimSpace(notes) == "" {
		return releaseContext{}, errors.New("缺少 annotated tag 的发布说明")
	}
	return releaseContext{tag: tag, commit: commit, notes: notes, prerelease: parts[1] != ""}, nil
}

func verifyGit(root string, state releaseContext) error {
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		output, err := cmd.Output()
		return strings.TrimSpace(string(output)), err
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil || head != state.commit {
		return errors.New("工作区提交与 CNB_COMMIT 不一致")
	}
	kind, err := git("cat-file", "-t", "refs/tags/"+state.tag)
	if err != nil || kind != "tag" {
		return errors.New("发布需要当前仓库中的 annotated tag")
	}
	target, err := git("rev-parse", "refs/tags/"+state.tag+"^{}")
	if err != nil || target != state.commit {
		return errors.New("标签指向与当前提交不一致")
	}
	dirty, err := git("status", "--porcelain")
	if err != nil || dirty != "" {
		return errors.New("工作区存在未提交改动，拒绝发布")
	}
	return nil
}

func assetName(tag, system, arch string) string {
	return "tempo-ai-answer-" + tag + "-" + system + "-" + arch + "-executable-only.zip"
}

func regularFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("%s 缺失、为空或不是普通文件", filepath.Base(path))
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func verifyArtifacts(dir string, state releaseContext) error {
	names := map[string][2]string{}
	for _, target := range targets {
		names[assetName(state.tag, target[0], target[1])] = target
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if _, ok := names[entry.Name()]; !ok && entry.Name() != "SHA256SUMS" {
			return fmt.Errorf("发布目录含非本标签文件：%s", entry.Name())
		}
	}
	sumsPath := filepath.Join(dir, "SHA256SUMS")
	if err := regularFile(sumsPath); err != nil {
		return err
	}
	data, err := os.ReadFile(sumsPath)
	if err != nil {
		return err
	}
	checksums := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return errors.New("SHA256SUMS 行格式无效")
		}
		name := fields[1]
		if _, ok := names[name]; !ok {
			return fmt.Errorf("校验清单含非发布文件：%s", name)
		}
		if _, duplicate := checksums[name]; duplicate {
			return errors.New("SHA256SUMS 有重复文件")
		}
		if digest, err := hex.DecodeString(fields[0]); err != nil || len(digest) != sha256.Size {
			return errors.New("SHA256SUMS 摘要格式无效")
		}
		checksums[name] = fields[0]
	}
	if len(checksums) != len(names) {
		return errors.New("SHA256SUMS 未完整列出四平台 ZIP")
	}
	for name, target := range names {
		path := filepath.Join(dir, name)
		if err := regularFile(path); err != nil {
			return err
		}
		digest, err := fileSHA256(path)
		if err != nil {
			return err
		}
		if digest != checksums[name] {
			return fmt.Errorf("%s 的 SHA256 与清单不符", name)
		}
		if err := verifyZIP(path, state, target); err != nil {
			return fmt.Errorf("%s：%w", name, err)
		}
	}
	return nil
}

func verifyZIP(path string, state releaseContext, target [2]string) error {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer archive.Close()
	binary := "tempo-ai-answer"
	if target[0] == "windows" {
		binary += ".exe"
	}
	allowed := map[string]bool{binary: true, "manifest.json": true, "README.md": true, "LICENSE": true, "THIRD_PARTY_NOTICES.txt": true}
	seen := map[string]bool{}
	binaryDigest := ""
	var build manifest
	for _, file := range archive.File {
		if !allowed[file.Name] || seen[file.Name] || !file.Mode().IsRegular() || file.UncompressedSize64 == 0 {
			return errors.New("ZIP 含非预期、重复、空文件或非普通文件")
		}
		seen[file.Name] = true
		reader, err := file.Open()
		if err != nil {
			return err
		}
		if file.Name == "manifest.json" {
			err = json.NewDecoder(io.LimitReader(reader, 1<<20)).Decode(&build)
		} else {
			hash := sha256.New()
			_, err = io.Copy(hash, reader)
			if file.Name == binary {
				binaryDigest = hex.EncodeToString(hash.Sum(nil))
			}
		}
		closeErr := reader.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if len(seen) != len(allowed) {
		return errors.New("ZIP 缺少程序、清单或许可文件")
	}
	if build.Version != state.tag || build.Commit != state.commit || build.GOOS != target[0] || build.GOARCH != target[1] || build.Variant != "executable-only" || build.Dirty || build.CGO {
		return errors.New("manifest 的版本、提交、目标或干净状态不符")
	}
	if build.BinarySHA256 != binaryDigest {
		return errors.New("可执行文件摘要与 manifest 不符")
	}
	return nil
}

func writeMetadata(dir string, state releaseContext) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	options, err := json.MarshalIndent(map[string]bool{"preRelease": state.prerelease, "latest": !state.prerelease}, "", "  ")
	if err != nil {
		return err
	}
	for name, contents := range map[string][]byte{"NOTES.md": []byte(state.notes), "OPTIONS.json": append(options, '\n')} {
		path := filepath.Join(dir, name)
		if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("发布元数据 %s 不是普通文件", name)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
		if err != nil {
			return err
		}
		_, err = file.Write(contents)
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
