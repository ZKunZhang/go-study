package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelease(t *testing.T) {
	d := t.TempDir()
	for _, v := range []string{"v1", "v2"} {
		if err := install(d, v, strings.NewReader(v)); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []string{"v1", "../v3", "current"} {
		if install(d, v, strings.NewReader("bad")) == nil {
			t.Fatal(v)
		}
	}
	if activate(d, "v3") == nil {
		t.Fatal("切换到了不存在的版本")
	}
	check := func(want string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(d, "current"))
		if err != nil || string(data) != want {
			t.Fatal(string(data), err)
		}
	}
	check("v2")
	if err := run(d, []string{"rollback", "v1"}); err != nil {
		t.Fatal(err)
	}
	check("v1")
}
