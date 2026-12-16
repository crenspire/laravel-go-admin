// Package admin is a lightweight, server-rendered admin panel for Laravel Go
// applications, in the spirit of Filament and Nova.
//
// Describe each model you want to manage as a [Resource] (its table columns,
// form fields, filters, and validation rules), give the panel a [Gate] that
// decides who may use it, and list the package in laravel.Options.Packages:
//
//	admin.New(func(cfg *admin.Config) {
//		cfg.Gate = admin.Ability(policies.AccessAdmin())
//		cfg.Resources = []admin.Definition{
//			admin.Resource[models.Post]{
//				Columns: []admin.Column{
//					{Name: "title", Sortable: true, Searchable: true},
//					{Name: "published", Sortable: true},
//				},
//				Fields: []admin.Field{
//					admin.Text("title").Rules(rule.Required, rule.Max(255)),
//					admin.Textarea("body"),
//					admin.Boolean("published"),
//				},
//			},
//		}
//	})
//
// The panel serves a dashboard, and an index, create, edit, and delete page for
// each resource, under ADMIN_PATH (/admin unless set). Its views live in the
// admin view namespace, so an application may override any of them, and its
// stylesheet is served from /vendor/admin/admin.css.
package admin

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
)

//go:embed views
var views embed.FS

//go:embed public
var public embed.FS

// Namespace is the view and asset namespace of the package: views are
// admin::index and friends, and assets are served from /vendor/admin/.
const Namespace = "admin"

// FlashKey is the session key under which the panel flashes its status
// messages, such as "Post created.".
const FlashKey = "admin_status"

// Config is the package's settings.
type Config struct {
	// Path is the URL prefix of the panel. ADMIN_PATH sets it, and it is
	// /admin unless set.
	Path string
	// Title is the panel's name, shown in the header and the page titles.
	// ADMIN_TITLE sets it, and it is "Admin" unless set.
	Title string
	// PerPage is the number of rows on each index page, unless a resource
	// sets its own. ADMIN_PER_PAGE sets it, and it is 25 unless set.
	PerPage int
	// Gate decides whether the logged-in user may use the panel at all. It
	// is required: build one from an ability with [Ability].
	Gate Gate
	// Resources are the models the panel manages, in the order the
	// navigation lists them.
	Resources []Definition
}

// Gate decides whether the user in ctx may use the panel. It returns nil to
// allow, an *auth.Denial to deny (the user gets a 403), or another error for
// an unexpected failure.
type Gate func(ctx context.Context) error

// Ability returns a [Gate] that checks ability for the logged-in user with
// auth.Authorize, so the panel uses your application's own policies:
//
//	cfg.Gate = admin.Ability(policies.AccessAdmin())
func Ability[U any](ability auth.Ability[U]) Gate {
	return func(ctx context.Context) error {
		return auth.Authorize[U](ctx, ability)
	}
}

// Admin is the package. Install it with laravel.Options.Packages.
type Admin struct {
	configure []func(cfg *Config)
	cfg       Config
	resources []handler
	bySlug    map[string]handler
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *Admin {
	return &Admin{configure: configure}
}

// Register installs the package in an application.
func (a *Admin) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Path:    env.String("ADMIN_PATH", "/admin"),
		Title:   env.String("ADMIN_TITLE", "Admin"),
		PerPage: env.Int("ADMIN_PER_PAGE", 25),
	}
	for _, change := range a.configure {
		change(&cfg)
	}

	cfg.Path = "/" + strings.Trim(strings.TrimSpace(cfg.Path), "/")
	if cfg.Path == "/" {
		return fmt.Errorf("admin: the panel needs a path of its own, such as /admin: set ADMIN_PATH")
	}
	if cfg.Gate == nil {
		return fmt.Errorf("admin: set Config.Gate to decide who may use the panel, for example admin.Ability(policies.AccessAdmin())")
	}
	if cfg.PerPage < 1 {
		return fmt.Errorf("admin: ADMIN_PER_PAGE is %d, but a page needs at least 1 row", cfg.PerPage)
	}

	resources := make([]handler, 0, len(cfg.Resources))
	bySlug := make(map[string]handler, len(cfg.Resources))
	for _, definition := range cfg.Resources {
		if definition == nil {
			return fmt.Errorf("admin: Config.Resources holds a nil resource")
		}
		h, err := definition.compile(&cfg)
		if err != nil {
			return err
		}
		slug := h.meta().Slug
		if _, taken := bySlug[slug]; taken {
			return fmt.Errorf("admin: two resources use the slug %q: give one a Slug of its own", slug)
		}
		bySlug[slug] = h
		resources = append(resources, h)
	}
	a.cfg = cfg
	a.resources = resources
	a.bySlug = bySlug

	viewFiles, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	assetFiles, err := fs.Sub(public, "public")
	if err != nil {
		return err
	}

	app.Services(a)
	app.Views(Namespace, viewFiles)
	app.Assets(Namespace, assetFiles)
	app.Web(func(route *routing.Router, _ *config.Config) {
		a.routes(route)
	})

	return nil
}

// Config returns the settings the package registered with.
func (a *Admin) Config() Config {
	return a.cfg
}

// Resources returns the slugs of the registered resources, in navigation
// order.
func (a *Admin) Resources() []string {
	slugs := make([]string, len(a.resources))
	for i, h := range a.resources {
		slugs[i] = h.meta().Slug
	}

	return slugs
}

// From returns the Admin that ctx's application installed. It panics if the
// application didn't list the package in laravel.Options.Packages.
func From(ctx context.Context) *Admin {
	return laravel.ServicesOf[*Admin](ctx)
}

// routes registers the panel's pages. Route names start with admin.
func (a *Admin) routes(route *routing.Router) {
	panel := route.Prefix(a.cfg.Path).Name("admin.").Middleware(auth.Authenticate{}, RequireAccess{})

	panel.Get("/", a.dashboard).Name("dashboard")
	panel.Get("/{resource}", a.index).Name("index")
	panel.Get("/{resource}/create", a.create).Name("create")
	panel.Post("/{resource}", a.store).Name("store")
	panel.Get("/{resource}/{id}/edit", a.edit).Name("edit")
	panel.Put("/{resource}/{id}", a.update).Name("update")
	panel.Get("/{resource}/{id}/delete", a.confirmDelete).Name("delete")
	panel.Delete("/{resource}/{id}", a.destroy).Name("destroy")
}
