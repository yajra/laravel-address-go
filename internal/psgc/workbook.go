// Package psgc reads the five columns used by the Philippine address seeder.
package psgc

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// Record preserves the publication's text codes, including initial zeroes.
type Record struct {
	Code, Name, Correspondence, Level, Class string
}

var headers = [...]string{"10-digit PSGC", "Name", "Correspondence Code", "Geographic Level", "City Class"}

// Read opens a local PSA workbook. Sheet numbers follow workbook order,
// including hidden sheets, rather than Excel's internal file numbering.
func Read(ctx context.Context, filename string, sheet int) ([]Record, error) {
	book, err := zip.OpenReader(filename)
	if err != nil {
		return nil, err
	}
	defer book.Close()
	name, err := worksheet(&book.Reader, sheet)
	if err != nil {
		return nil, err
	}
	var shared []string
	if _, err := fs.Stat(&book.Reader, "xl/sharedStrings.xml"); err == nil {
		err := elements(ctx, &book.Reader, "xl/sharedStrings.xml", "si", func(s text) error {
			shared = append(shared, s.String())
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	var columns [len(headers)]string
	var records []Record
	header := true
	err = elements(ctx, &book.Reader, name, "row", func(row sheetRow) error {
		values := make(map[string]string, len(row.Cells))
		for _, c := range row.Cells {
			v := c.Value
			switch c.Type {
			case "s":
				i, err := strconv.Atoi(v)
				if err != nil || i < 0 || i >= len(shared) {
					return fmt.Errorf("cell %s: invalid shared string %q", c.Ref, v)
				}
				v = shared[i]
			case "inlineStr":
				v = c.Inline.String()
			}
			if v != "" {
				values[strings.TrimRight(c.Ref, "0123456789")] = v
			}
		}
		if len(values) == 0 {
			return nil
		}
		if header {
			for i, want := range headers {
				for col, title := range values {
					if strings.TrimSpace(title) == want {
						columns[i] = col
						break
					}
				}
				if columns[i] == "" {
					return fmt.Errorf("sheet %d: missing %q column", sheet, want)
				}
			}
			header = false
			return nil
		}
		records = append(records, Record{
			Code: values[columns[0]], Name: values[columns[1]], Correspondence: values[columns[2]],
			Level: values[columns[3]], Class: values[columns[4]],
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("sheet %d has no PSGC data", sheet)
	}
	return records, nil
}

type sheetRow struct {
	Cells []struct {
		Ref    string `xml:"r,attr"`
		Type   string `xml:"t,attr"`
		Value  string `xml:"v"`
		Inline text   `xml:"is"`
	} `xml:"c"`
}

type text struct {
	Plain string   `xml:"t"`
	Runs  []string `xml:"r>t"`
}

func (t text) String() string {
	return t.Plain + strings.Join(t.Runs, "")
}

func worksheet(book fs.FS, sheet int) (string, error) {
	var workbook struct {
		Sheets []struct {
			ID string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	for name, dst := range map[string]any{"xl/workbook.xml": &workbook, "xl/_rels/workbook.xml.rels": &rels} {
		data, err := fs.ReadFile(book, name)
		if err != nil {
			return "", err
		}
		if err := xml.Unmarshal(data, dst); err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
	}
	if sheet < 1 || sheet > len(workbook.Sheets) {
		return "", fmt.Errorf("sheet %d not found in workbook", sheet)
	}
	for _, rel := range rels.Items {
		if rel.ID == workbook.Sheets[sheet-1].ID {
			if path.IsAbs(rel.Target) {
				return strings.TrimPrefix(rel.Target, "/"), nil
			}
			return path.Join("xl", rel.Target), nil
		}
	}
	return "", fmt.Errorf("missing worksheet relationship for sheet %d", sheet)
}

// Decode large XML parts one row or shared string at a time.
func elements[T any](ctx context.Context, book fs.FS, name, tag string, visit func(T) error) error {
	file, err := book.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	decoder := xml.NewDecoder(file)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if el, ok := token.(xml.StartElement); ok && el.Name.Local == tag {
			var item T
			if err := decoder.DecodeElement(&item, &el); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if err := visit(item); err != nil {
				return err
			}
		}
	}
}
