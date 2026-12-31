// SPDX-License-Identifier: GPL-2.0-only
package ps4

import (
	"slices"
	"testing"
)

func TestParsePubToolInfo(t *testing.T) {
	date, sdk := parsePubToolInfo("c_date=20231005,sdk_ver=10500000,st_type=digital50,img0_l0_size=23000")
	if date != "2023-10-05" || sdk != "10.50" {
		t.Fatalf("got date=%q sdk=%q", date, sdk)
	}
}

func TestParseChangeInfoXML(t *testing.T) {
	raw := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<changeinfo>
  <changes app_ver="01.02"><![CDATA[Fixed crash & improved performance.]]></changes>
  <changes app_ver="01.01">Added photo mode.</changes>
</changeinfo>`)
	entries := parseChangeInfoXML(raw, "EN-US")
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d: %+v", len(entries), entries)
	}
	if entries[0].Version != "01.02" || entries[0].Lang != "EN-US" || entries[0].Text != "Fixed crash & improved performance." {
		t.Fatalf("unexpected entry[0]: %+v", entries[0])
	}
	if entries[1].Version != "01.01" || entries[1].Text != "Added photo mode." {
		t.Fatalf("unexpected entry[1]: %+v", entries[1])
	}
}

func TestPS4LangCodesPresent(t *testing.T) {
	codes := []string{ps4LangCodes["01"], ps4LangCodes["08"], ps4LangCodes["26"]}
	if !slices.Equal(codes, []string{"EN-US", "RUS", "ROM"}) {
		t.Fatalf("unexpected lang codes: %v", codes)
	}
}
