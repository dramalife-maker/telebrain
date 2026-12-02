package assets_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"

	"telebrain/assets"
)

// Feature: 系統匣圖示
//
//	Scenario: 內嵌的章魚圖示是有效的 ICO（go-desktop-shell: Tray menu and window）
//	  Given 內嵌的 icon.ico
//	  When 讀取系統匣圖示
//	  Then 取得非空的 ICO 資料（開頭為 ICO 標頭）
func Test_TrayIcon_IsAnIcoFile(t *testing.T) {
	icon, err := assets.TrayIcon()

	if err != nil || len(icon) < 6 || !bytes.Equal(icon[:4], []byte{0, 0, 1, 0}) {
		t.Fatalf("icon length %d, err %v", len(icon), err)
	}
}

// iconSizes are the pixel sizes of assets/icon.ico; those up to smallestFullSize use the small source.
var iconSizes = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

const smallestFullSize = 24

// iconImage is one image of an ICO file.
type iconImage struct {
	size int
	data []byte
}

// readICO splits an ICO file into its images, in file order.
func readICO(t *testing.T, file []byte) []iconImage {
	t.Helper()
	if len(file) < 6 || !bytes.Equal(file[:4], []byte{0, 0, 1, 0}) {
		t.Fatalf("not an ICO file: % x", file[:min(len(file), 6)])
	}
	count := int(binary.LittleEndian.Uint16(file[4:]))
	images := make([]iconImage, 0, count)
	for index := range count {
		entry := file[6+16*index:]
		size := int(entry[0])
		if size == 0 {
			size = 256
		}
		length, offset := int(binary.LittleEndian.Uint32(entry[8:])), int(binary.LittleEndian.Uint32(entry[12:]))
		images = append(images, iconImage{size: size, data: file[offset : offset+length]})
	}
	return images
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// iconManifest is assets/icon-build.json, which scripts/make-icon.cjs writes next to the icon it generates.
type iconManifest struct {
	Sources map[string]string `json:"sources"`
	Images  []struct {
		Size   int    `json:"size"`
		Source string `json:"source"`
		SHA256 string `json:"sha256"`
	} `json:"images"`
}

// Feature: 應用程式圖示
//
//	Scenario: icon.ico 恰好含九個尺寸，每張都是該尺寸的有效 PNG（go-desktop-shell: Icon file sizes）
//	  Given assets/icon.ico
//	  When 讀出所有影像
//	  Then 尺寸依序是 16、20、24、32、40、48、64、128、256，每張解碼後的寬高等於尺寸
//
// spectra-scenario: go-desktop-shell / Icon file sizes
func Test_Icon_HoldsTheNineSizes(t *testing.T) {
	file, err := os.ReadFile("icon.ico")
	if err != nil {
		t.Fatal(err)
	}

	images := readICO(t, file)

	var sizes []int
	for _, image := range images {
		sizes = append(sizes, image.size)
		decoded, err := png.Decode(bytes.NewReader(image.data))
		if err != nil {
			t.Fatalf("%d px image: %v", image.size, err)
		}
		if bounds := decoded.Bounds(); bounds.Dx() != image.size || bounds.Dy() != image.size {
			t.Fatalf("image of %d px is %dx%d", image.size, bounds.Dx(), bounds.Dy())
		}
	}
	if !slices.Equal(sizes, iconSizes) {
		t.Fatalf("sizes = %v, want %v", sizes, iconSizes)
	}
}

// Feature: 應用程式圖示
//
//	Scenario: icon.ico 由版本控制的 SVG 產生：小尺寸用 small，其餘用 icon.svg，改了 SVG 沒重跑產生步驟會被抓到（go-desktop-shell: Icon file sizes）
//	  Given assets 裡的兩份 SVG、產生步驟寫下的 icon-build.json 與 icon.ico
//	  When 比對 SVG 的雜湊與每張影像的雜湊與來源
//	  Then 兩份 SVG 的雜湊與記錄相同；24 px 以下的影像記錄來源為 icon-small.svg，其餘為 icon.svg；每張影像的雜湊與記錄相同
//
// spectra-scenario: go-desktop-shell / Icon file sizes
func Test_Icon_MatchesItsSources(t *testing.T) {
	file, err := os.ReadFile("icon.ico")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("icon-build.json")
	if err != nil {
		t.Fatalf("the generation step has not been run: %v", err)
	}
	var manifest iconManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}

	for name, recorded := range manifest.Sources {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := digest([]byte(strings.ReplaceAll(string(source), "\r\n", "\n"))); got != recorded {
			t.Errorf("%s changed since icon.ico was generated; run `make icon`", name)
		}
	}
	if len(manifest.Sources) != 2 {
		t.Fatalf("sources = %v", manifest.Sources)
	}
	images := readICO(t, file)
	if len(manifest.Images) != len(images) {
		t.Fatalf("manifest lists %d images, icon.ico has %d", len(manifest.Images), len(images))
	}
	for index, image := range images {
		want := "icon.svg"
		if image.size <= smallestFullSize {
			want = "icon-small.svg"
		}
		recorded := manifest.Images[index]
		if recorded.Size != image.size || recorded.Source != want || recorded.SHA256 != digest(image.data) {
			t.Errorf("image %d px: manifest says %+v, icon.ico has %s from %s", image.size, recorded, digest(image.data), want)
		}
	}
}
