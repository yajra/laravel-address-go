package psgc_test

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yajrabox.com/address/internal/psgc"
)

func workbook(t *testing.T, rows string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "PSGC.xlsx")
	out, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	for part, data := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="relationships"><sheets><sheet r:id="first" state="hidden"/><sheet r:id="psgc"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="psgc" Target="/xl/worksheets/sheet7.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><t>10-digit PSGC</t></si><si><r><t>Las </t></r><r><t>Piñas</t></r></si></sst>`,
		"xl/worksheets/sheet7.xml":   "<worksheet><sheetData>" + rows + "</sheetData></worksheet>",
	} {
		entry, err := w.Create(part)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return name
}

const headers = `<row>
<c r="A1" t="s"><v>0</v></c><c r="B1" t="inlineStr"><is><t>Name</t></is></c>
<c r="D1" t="str"><v>Geographic Level</v></c><c r="E1" t="str"><v>City Class</v></c>
<c r="AB1" t="str"><v>Correspondence Code</v></c>
</row>`

func TestReadWorkbookInSheetOrder(t *testing.T) {
	name := workbook(t, headers+`<row/><row>
<c r="A3" t="str"><v>1380200000</v></c><c r="B3" t="s"><v>1</v></c>
<c r="D3" t="inlineStr"><is><t>City</t></is></c>
<c r="AB3"><v>137601000</v></c>
</row>`)
	rows, err := psgc.Read(t.Context(), name, "2")
	want := psgc.Record{Code: "1380200000", Name: "Las Piñas", Level: "City", Correspondence: "137601000"}
	if err != nil || len(rows) != 1 || rows[0] != want {
		t.Fatalf("got %+v, %v", rows, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := psgc.Read(ctx, name, "2"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
}

func TestRejectsUnusableWorksheets(t *testing.T) {
	for _, tc := range []struct {
		rows  string
		sheet string
		want  string
	}{
		{headers, "3", "sheet 3 not found"},
		{headers, "Unknown", "sheet Unknown not found"},
		{headers, "1", "missing worksheet relationship"},
		{headers, "2", "no PSGC data"},
		{`<row><c r="A1"><v>hello</v></c></row>`, "2", "missing"},
		{headers + `<row><c r="A2" t="s"><v>9</v></c></row>`, "2", "invalid shared string"},
		{headers + "<row>", "2", "XML syntax error"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			_, err := psgc.Read(t.Context(), workbook(t, tc.rows), tc.sheet)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
}
