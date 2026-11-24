package models_test

import (
	"testing"

	"telebrain/database/models"
)

// Feature: JSON 欄位
//
//	Scenario: 文字與 JSON 值互轉（go-time-model: Typed columns）
//	  Given 字串清單與整數清單的 JSON 欄位
//	  When 寫入再讀回，並讀入 NULL、空白與壞掉的文字
//	  Then 寫入是 JSON 文字，讀回得到同樣的值；NULL 與空白得到零值；壞掉的文字回錯誤
func Test_JSON_ValueAndScan(t *testing.T) {
	times := models.JSON[[]string]{Data: []string{"12:30", "20:00"}}

	value, err := times.Value()
	var back models.JSON[[]string]
	scanErr := back.Scan(value)

	if err != nil || value != `["12:30","20:00"]` || scanErr != nil || len(back.Data) != 2 || back.Data[1] != "20:00" {
		t.Fatalf("Value = %v, %v; back %+v %v", value, err, back.Data, scanErr)
	}
	var ids models.JSON[[]*int64]
	if err := ids.Scan([]byte(`[null, 42]`)); err != nil || len(ids.Data) != 2 || ids.Data[0] != nil || *ids.Data[1] != 42 {
		t.Fatalf("ids = %+v, %v", ids.Data, err)
	}
	var empty models.JSON[[]string]
	if err := empty.Scan(nil); err != nil || empty.Data != nil {
		t.Fatalf("Scan(nil) = %v, %v", empty.Data, err)
	}
	if err := empty.Scan(""); err != nil || empty.Data != nil {
		t.Fatalf("Scan(blank) = %v, %v", empty.Data, err)
	}
	if err := empty.Scan("{not json"); err == nil {
		t.Fatal("broken JSON must be an error")
	}
}
