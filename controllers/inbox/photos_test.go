package inbox_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
)

// storePhoto puts a photo of an advice into the photo folder of the fixture.
func (f *fixture) storePhoto(t *testing.T, adviceID, messageID int64, content string) {
	t.Helper()
	folder := filepath.Join(f.media, itoa(adviceID))
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, itoa(messageID)+".jpg"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) raw(t *testing.T, path string) (int, http.Header, string) {
	t.Helper()
	response, err := f.app.Test(httptest.NewRequest(http.MethodGet, path, nil), fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, response.Header, string(body)
}

// Feature: 建議照片 API
//
//	Scenario: 詳情列出照片的訊息 id，圖片端點回該 JPEG（inbox-advice-images: Console shows advice photos）
//	  Given 已送出的建議存了訊息 505 與 507 的照片
//	  When GET 詳情與其中一張圖，另查一個不存在的建議
//	  Then 詳情列出 505、507；圖片是原內容、image/jpeg 且 nosniff；不存在的建議回 404
//
// spectra-scenario: inbox-advice-images / Thumbnail opens the photo
func Test_AdvicePhotos_ListAndServe(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)
	f.storePhoto(t, id, 507, "jpeg 507")
	f.storePhoto(t, id, 505, "jpeg 505")

	status, detail := f.call(t, http.MethodGet, "/api/inbox/advice/"+itoa(id))
	imageStatus, header, body := f.raw(t, "/api/inbox/advice/"+itoa(id)+"/images/505")
	missing, _ := f.call(t, http.MethodGet, "/api/inbox/advice/999")

	images, _ := detail["images"].([]any)
	if status != http.StatusOK || detail["ok"] != true || len(images) != 2 || images[0].(map[string]any)["message_id"] != float64(505) || images[1].(map[string]any)["message_id"] != float64(507) {
		t.Fatalf("detail %d %v", status, detail)
	}
	if imageStatus != http.StatusOK || body != "jpeg 505" || header.Get("Content-Type") != "image/jpeg" || header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("image %d %v %q", imageStatus, header, body)
	}
	if missing != http.StatusNotFound {
		t.Fatalf("unknown advice = %d", missing)
	}
}

// Feature: 建議照片 API
//
//	Scenario: 只認數字訊息 id 與這則建議的資料夾，其他一律 404（inbox-advice-images: Console shows advice photos）
//	  Given 兩則建議各有照片
//	  When 以路徑花招、非數字、別則建議的訊息 id、沒有的訊息請求
//	  Then 都回 404，不回任何檔案內容
//
// spectra-scenario: inbox-advice-images / Path tricks are refused
func Test_AdvicePhotos_RefusesEverythingElse_Table(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)
	f.storePhoto(t, id, 505, "jpeg 505")
	f.storePhoto(t, id+1, 600, "jpeg 600")
	other := itoa(id + 1)
	for _, name := range []string{"..%2F" + other + "%2F600", "..%5C" + other + "%5C600", "505.jpg", "+505", "-505", "0505x", "600", "999"} {
		t.Run(name, func(t *testing.T) {
			status, _, body := f.raw(t, "/api/inbox/advice/"+itoa(id)+"/images/"+name)

			if status != http.StatusNotFound || body == "jpeg 600" || body == "jpeg 505" {
				t.Fatalf("%d %q", status, body)
			}
		})
	}
}
