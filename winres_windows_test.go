//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// windowIconID is the id of the icon resource Wails gives its window, dialogs and task switcher entry.
const windowIconID = 3

// runMake runs make in the repository, without the flags and variables of a make that runs these tests.
func runMake(t *testing.T, arguments ...string) string {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	command := exec.Command("make", arguments...)
	command.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"MAKEFLAGS", "MFLAGS", "MAKELEVEL"}, strings.ToUpper(name))
	})
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("make %v: %v\n%s", arguments, err, output)
	}
	return string(output)
}

// buildWithResources builds an empty program that links the resources `make winres` generates with arguments.
func buildWithResources(t *testing.T, arguments ...string) string {
	t.Helper()
	directory := t.TempDir()
	runMake(t, append([]string{"winres", "WINRES_OUT=" + filepath.ToSlash(filepath.Join(directory, "rsrc"))}, arguments...)...)
	for name, content := range map[string]string{"go.mod": "module iconprobe\n\ngo 1.27\n", "main.go": "package main\n\nfunc main() {}\n"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	executable := filepath.Join(directory, "probe.exe")
	build := exec.Command("go", "build", "-o", executable, ".")
	build.Dir = directory
	build.Env = append(os.Environ(), "GOWORK=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the probe: %v\n%s", err, output)
	}
	return executable
}

// iconImages are the images of an icon directory, sorted; image gives the data of the entry that starts at offset.
func iconImages(directory []byte, entrySize int, image func(offset int) []byte) [][]byte {
	count := int(binary.LittleEndian.Uint16(directory[4:]))
	images := make([][]byte, 0, count)
	for index := range count {
		images = append(images, image(6+index*entrySize))
	}
	slices.SortFunc(images, bytes.Compare)
	return images
}

// sourceImages are the images of assets/icon.ico.
func sourceImages(t *testing.T) [][]byte {
	t.Helper()
	icon, err := os.ReadFile(filepath.Join("assets", "icon.ico"))
	if err != nil {
		t.Fatal(err)
	}
	return iconImages(icon, 16, func(entry int) []byte {
		size, offset := binary.LittleEndian.Uint32(icon[entry+8:]), binary.LittleEndian.Uint32(icon[entry+12:])
		return icon[offset : offset+size]
	})
}

// resourceImages are the images of the icon resource id of the executable.
func resourceImages(t *testing.T, executable string, id uint16) [][]byte {
	t.Helper()
	module, err := windows.LoadLibraryEx(executable, 0, windows.LOAD_LIBRARY_AS_DATAFILE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.FreeLibrary(module) }()
	read := func(id uint16, kind windows.ResourceID) []byte {
		found, err := windows.FindResource(module, windows.ResourceID(id), kind)
		if err != nil {
			t.Fatalf("resource %d of type %d: %v", id, kind, err)
		}
		data, err := windows.LoadResourceData(module, found)
		if err != nil {
			t.Fatalf("resource %d of type %d: %v", id, kind, err)
		}
		// the data lives in the module, which is freed on return
		return slices.Clone(data)
	}
	group := read(id, windows.RT_GROUP_ICON)
	return iconImages(group, 14, func(entry int) []byte {
		return read(binary.LittleEndian.Uint16(group[entry+12:]), windows.RT_ICON)
	})
}

// versionOf reads the fixed file version and the product name and file version strings of the executable.
func versionOf(t *testing.T, executable string) (fixed [4]uint16, productName, fileVersion string) {
	t.Helper()
	var ignored windows.Handle
	size, err := windows.GetFileVersionInfoSize(executable, &ignored)
	if err != nil {
		t.Fatalf("version information: %v", err)
	}
	block := make([]byte, size)
	if err := windows.GetFileVersionInfo(executable, 0, size, unsafe.Pointer(&block[0])); err != nil {
		t.Fatalf("version information: %v", err)
	}
	query := func(path string) unsafe.Pointer {
		var value unsafe.Pointer
		var length uint32
		if err := windows.VerQueryValue(unsafe.Pointer(&block[0]), path, unsafe.Pointer(&value), &length); err != nil {
			t.Fatalf("version value %s: %v", path, err)
		}
		return value
	}
	info := (*windows.VS_FIXEDFILEINFO)(query(`\`))
	fixed = [4]uint16{uint16(info.FileVersionMS >> 16), uint16(info.FileVersionMS), uint16(info.FileVersionLS >> 16), uint16(info.FileVersionLS)}
	translation := (*[2]uint16)(query(`\VarFileInfo\Translation`))
	text := func(name string) string {
		path := `\StringFileInfo\` + hex4(translation[0]) + hex4(translation[1]) + `\` + name
		return windows.UTF16PtrToString((*uint16)(query(path)))
	}
	return fixed, text("ProductName"), text("FileVersion")
}

func hex4(value uint16) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[value>>12], digits[value>>8&0xF], digits[value>>4&0xF], digits[value&0xF]})
}

// Feature: 執行檔圖示與版本資訊
//
//	Scenario: 建置資源帶 assets/icon.ico 與版本資訊；沒有版號時仍帶圖示（go-desktop-shell: Icon in File Explorer；Clean source copy）
//	  Given 以指定版號或空版號執行 make winres（沒有 .git 又沒帶版號的副本就是空版號）
//	  When 用產生的資源建一個空程式
//	  Then Wails 使用的圖示資源 id 3 與 icon.ico 的影像完全相同；產品名稱 telebrain，檔案版本是指定版號或 0.0.0
//
// spectra-scenario: go-desktop-shell / Icon in File Explorer
// spectra-scenario: go-desktop-shell / Clean source copy
func Test_Winres_ExecutableCarriesTheIconAndVersion(t *testing.T) {
	tests := []struct {
		name        string
		version     string
		wantFixed   [4]uint16
		wantVersion string
	}{
		{name: "build version", version: "9.8.7", wantFixed: [4]uint16{9, 8, 7, 0}, wantVersion: "9.8.7"},
		{name: "no version", version: "", wantFixed: [4]uint16{0, 0, 0, 0}, wantVersion: "0.0.0"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			executable := buildWithResources(t, "VERSION="+testCase.version)

			images := resourceImages(t, executable, windowIconID)
			fixed, productName, fileVersion := versionOf(t, executable)

			if want := sourceImages(t); !slices.EqualFunc(images, want, bytes.Equal) {
				t.Fatalf("icon resource has %d images, icon.ico %d, or their data differ", len(images), len(want))
			}
			if fixed != testCase.wantFixed || productName != "telebrain" || fileVersion != testCase.wantVersion {
				t.Fatalf("fixed %v, product %q, file version %q", fixed, productName, fileVersion)
			}
		})
	}
}

// Feature: 執行檔圖示與版本資訊
//
//	Scenario: 兩個建置目標都先以建置版號產生資源再編譯
//	  Given 指定版號
//	  When 對 build 與 build-desktop 做 make 的試跑
//	  Then 兩者列出的指令都先執行帶該版號的資源產生，再 go build
func Test_Makefile_BuildTargetsGenerateResourcesFirst(t *testing.T) {
	for _, target := range []string{"build", "build-desktop"} {
		t.Run(target, func(t *testing.T) {
			commands := runMake(t, "-n", target, "VERSION=9.8.7")

			resources, compile := strings.Index(commands, "go-winres"), strings.Index(commands, "go build")

			if resources < 0 || compile < resources || !strings.Contains(commands, "--file-version=9.8.7") {
				t.Fatalf("commands of %s:\n%s", target, commands)
			}
		})
	}
}
