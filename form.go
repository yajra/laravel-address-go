package address

import (
	"context"
	"embed"
	"html/template"
	"io/fs"

	laravel "go.laravel.com"
)

//go:embed views public
var resources embed.FS

func (s *Service) registerForm(app *laravel.Registrar) error {
	views, err := fs.Sub(resources, "views")
	if err != nil {
		return err
	}
	assets, err := fs.Sub(resources, "public")
	if err != nil {
		return err
	}
	app.Views("address", views)
	app.Assets("address", assets)
	app.ViewFuncs(func(ctx context.Context) template.FuncMap {
		return template.FuncMap{
			"addressPrefix":  func() string { return s.cfg.Prefix },
			"addressRegions": func() ([]Region, error) { return s.Regions(ctx) },
		}
	})
	return nil
}
