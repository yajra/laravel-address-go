// The demo runs only on loopback, with an in-memory copy of the publication.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"example.com/address-demo/bootstrap"
)

func main() {
	port := flag.Int("port", 18427, "local HTTP port")
	flag.Parse()
	if err := serve(fmt.Sprintf("127.0.0.1:%d", *port)); err != nil {
		log.Fatal(err)
	}
}

func serve(addr string) error {
	app, err := bootstrap.New("http://" + addr)
	if err != nil {
		return err
	}
	defer app.Close()
	log.Printf("Address demo at http://%s", addr)
	return app.Serve(context.Background(), addr)
}
