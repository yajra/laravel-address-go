// Command snapshot extracts the seeder's input columns without shipping
// workbook metadata, images or unrelated worksheets.
package main

import (
	"compress/gzip"
	"context"
	"encoding/csv"
	"log"
	"os"

	"go.yajrabox.com/address/internal/psgc"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./internal/snapshot publication.xlsx > snapshot.csv.gz")
	}
	records, err := psgc.Read(context.Background(), os.Args[1], "4")
	if err != nil {
		log.Fatal(err)
	}
	out := gzip.NewWriter(os.Stdout)
	w := csv.NewWriter(out)
	for _, r := range records {
		if err := w.Write([]string{r.Code, r.Name, r.Correspondence, r.Level, r.Class}); err != nil {
			log.Fatal(err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		log.Fatal(err)
	}
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
}
