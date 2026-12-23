package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// root 为本机可信的专用目录。将完整制品发布为新版本，禁止覆盖旧版本。
func install(root, version string, src io.Reader) error {
	if !valid.MatchString(version) {
		return fmt.Errorf("版本号示例 v1 或 v1.2")
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(root, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, src)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 {
		return fmt.Errorf("制品为空")
	}
	if err = os.Chmod(f.Name(), 0755); err != nil {
		return err
	}
	if err = os.Link(f.Name(), filepath.Join(root, version)); err != nil {
		return err
	}
	return activate(root, version)
}

var valid = regexp.MustCompile(`^v[0-9]+([.][0-9]+)*$`)

// 用同一文件系统内的 rename 切换 current。回滚也走这条路径。
func activate(root, version string) error {
	if !valid.MatchString(version) {
		return fmt.Errorf("版本号无效")
	}
	info, err := os.Lstat(filepath.Join(root, version))
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("版本必须为普通文件")
	}
	dir, err := os.MkdirTemp(root, ".switch-*")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	link := filepath.Join(dir, "next")
	if err = os.Symlink(version, link); err != nil {
		return err
	}
	defer os.Remove(link)
	return os.Rename(link, filepath.Join(root, "current"))
}
func run(root string, args []string) error {
	switch {
	case len(args) == 3 && args[0] == "deploy":
		f, err := os.Open(args[2])
		if err != nil {
			return err
		}
		defer f.Close()
		return install(root, args[1], f)
	case len(args) == 2 && args[0] == "rollback":
		return activate(root, args[1])
	case len(args) == 1 && args[0] == "status":
		v, err := os.Readlink(filepath.Join(root, "current"))
		if err == nil {
			fmt.Println("当前版本", v)
		}
		return err
	default:
		return fmt.Errorf("用法 deploy v1 文件 | rollback v1 | status")
	}
}
func demo() error {
	dir, err := os.MkdirTemp("", "release-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	for _, args := range [][]string{{"deploy", "v1", exe}, {"deploy", "v2", exe}, {"rollback", "v1"}} {
		if err := run(dir, args); err != nil {
			return err
		}
		if err := run(dir, []string{"status"}); err != nil {
			return err
		}
	}
	return nil
}
func main() {
	root := flag.String("root", "./releases", "本地发布目录")
	flag.Parse()
	var err error
	if flag.NArg() == 0 {
		err = demo()
	} else {
		err = run(*root, flag.Args())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
