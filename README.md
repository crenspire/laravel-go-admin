# Admin for Laravel Go

<!-- crenspire:header -->
[![Go Reference](https://pkg.go.dev/badge/github.com/crenspire/laravel-go-admin.svg)](https://pkg.go.dev/github.com/crenspire/laravel-go-admin) ![Laravel Go 0.3](https://img.shields.io/badge/Laravel%20Go-0.3-ff2d20) ![Go 1.27+](https://img.shields.io/badge/go-1.27%2B-00add8) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Also available for Laravel Rust: [crenspire/laravel-rust-admin](https://github.com/crenspire/laravel-rust-admin).

<!-- crenspire:docs -->
**Documentation:** [crenspire.github.io/laravel-go-admin](https://crenspire.github.io/laravel-go-admin/)

- [Introduction](#introduction)
- [Installation](#installation)
- [Configuration](#configuration)
- [Access](#access)
- [Resources](#resources)
    - [Columns](#columns)
    - [Fields](#fields)
    - [Filters](#filters)
    - [Authorizing actions](#authorizing-actions)
- [Pages and routes](#pages-and-routes)
- [Customizing views and styles](#customizing-views-and-styles)
- [Testing](#testing)
- [What's not included](#whats-not-included)
- [Roadmap](#roadmap)

<a name="introduction"></a>
## Introduction

`admin` is a small, server-rendered admin panel for [Laravel Go](https://laravel.com) applications, in the spirit of Filament and Nova. You describe each model as a resource in Go code (its table columns, form fields, filters, and validation rules) and the panel serves a dashboard plus an index, create, edit, and delete page for every resource.

It has no JavaScript build step and no inline scripts or styles: pages are `html/template` views, and one plain stylesheet is served from `/vendor/admin/admin.css`. The look is neutral and minimal, uses the system font stack, has responsive tables, and follows the visitor's dark mode setting.

> [!WARNING]
> This package targets Laravel Go 0.3 (`go.laravel.com` v0.3.0), which is in beta. A framework release may break it until both reach 1.0.

<a name="installation"></a>
## Installation

```shell
go get github.com/crenspire/laravel-go-admin
```

List the package in `bootstrap/app.go`, with a gate and your resources:

```go
import (
	"github.com/crenspire/laravel-go-admin"
	"go.laravel.com/validation/rule"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			admin.New(func(cfg *admin.Config) {
				cfg.Gate = admin.Ability(policies.AccessAdmin())
				cfg.Resources = []admin.Definition{
					admin.Resource[models.Post]{
						Columns: []admin.Column{
							{Name: "title", Sortable: true, Searchable: true},
							{Name: "user_id", Label: "Author"},
							{Name: "published", Sortable: true},
						},
						Fields: []admin.Field{
							admin.BelongsTo[models.User]("user_id", "name").Label("Author").Required(),
							admin.Text("title").Required().Rules(rule.Max(255)),
							admin.Textarea("body"),
							admin.Boolean("published"),
						},
						Filters:     []admin.Filter{admin.BooleanFilter("published")},
						DefaultSort: "-created_at",
					},
				}
			}),
		},
		// ...
	}
}
```

The panel needs a logged-in user, so your application must use `auth.Session` (new applications do). The package has no tables or migrations. When you work on the module itself, `go mod tidy` resolves `go.sum`.

<a name="configuration"></a>
## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `ADMIN_PATH` | `/admin` | URL prefix of the panel. |
| `ADMIN_TITLE` | `Admin` | Name shown in the header and page titles. |
| `ADMIN_PER_PAGE` | `25` | Rows per index page, unless a resource sets `PerPage`. |

Every setting may also be changed in code in the function you pass to `admin.New`. The application refuses to start when `Config.Gate` is missing, when a resource names a column its model doesn't have, when a field's kind doesn't fit its column's Go type, or when two resources share a slug.

<a name="access"></a>
## Access

Every panel route runs `auth.Authenticate` and then `admin.RequireAccess`, which checks `Config.Gate`. A guest is sent to your `login` route, and a user the gate denies gets a `403`. Build the gate from an ordinary ability with `admin.Ability`:

```go
// policies/admin.go
func AccessAdmin() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsAdmin)
	}
}
```

`Gate` is just `func(ctx context.Context) error`, so you may also write one by hand, for example with the `permission` package.

<a name="resources"></a>
## Resources

`admin.Resource[M]` describes one model. Every field is optional:

| Field | Meaning |
| --- | --- |
| `Slug` | URL segment. Defaults to the model name in plural kebab case (`blog-posts`). |
| `Label`, `SingularLabel` | Names shown in the UI. Default to `Blog Posts` and `Blog Post`. |
| `TitleColumn` | Names a record on the delete page and belongs-to selects. Defaults to the first of `name`, `title`, `label`, `email`, or the key. |
| `Columns` | Index table columns. Default to the key and the title column. |
| `Fields` | Form inputs. Only these columns can be written from the panel. |
| `Filters` | Index filters. |
| `DefaultSort` | Column to sort by, `-` for descending. Defaults to `-id`. |
| `PerPage` | Rows per page. |
| `Query` | A scope applied to every query (index, counts, edit, delete). |
| `Can` | Authorizes each action; see [authorizing actions](#authorizing-actions). |
| `Saving` | `func(ctx, record *M, creating bool) error`, run after the form's values are copied into the record and before it's saved, such as to set the author. |

Records are written with `model.Create`, `model.Update` (only the columns that changed), and `model.Delete`, so your model hooks and model events run as usual.

<a name="columns"></a>
### Columns

```go
admin.Column{Name: "title", Sortable: true, Searchable: true, Format: admin.Limit(60)}
```

`Searchable` columns are matched by substring, ignoring case, from the index page's search box. The table sorts by a `Sortable` column when its heading is clicked; a column that isn't sortable can't be sorted by through the query string either.

Unless `Format` is set, times show as `Jan 2, 2006 15:04`, booleans as Yes or No, select fields as their option's label, and belongs-to fields as the related record's title (loaded with one query per page). Built-in formatters: `admin.DateFormat(layout)`, `admin.Limit(n)`, `admin.BoolLabels(yes, no)`, and `admin.OptionLabels(options...)`. Any `func(value any) string` works.

<a name="fields"></a>
### Fields

| Builder | Input | Column type |
| --- | --- | --- |
| `admin.Text("name")` | text | string |
| `admin.Textarea("body")` | textarea | string |
| `admin.Number("views")` | number | integer or float |
| `admin.Email("email")` | email, adds `rule.Email` | string |
| `admin.Password("password")` | password, hashed with `hash.Make` | string |
| `admin.Select("status", options...)` | select, value must be an option | string or number |
| `admin.Boolean("published")` | checkbox | bool |
| `admin.Date("published_on")` | date | `time.Time` or `date.Date` |
| `admin.DateTime("starts_at")` | datetime-local (UTC) | `time.Time` |
| `admin.BelongsTo[models.User]("user_id", "name")` | select of related records, checked with `model.Exists` | the key's type |

Pointer columns (`*string`, `*time.Time`, ...) are nullable: an empty input stores `NULL`. Each builder returns a value you can chain:

```go
admin.Text("title").Required().Rules(rule.Max(255)).Help("Shown in search results.")
admin.Email("email").Required().Unique()
admin.Password("password").CreationRules(rule.Required, rule.Min(8))
admin.Select("status", admin.Choices("draft", "published")...).Default("draft")
admin.Text("slug").HideOnUpdate()
```

`Rules` takes any `validation.Rule`, including your own. `Unique` adds `model.Unique[M]` that ignores the record being edited. A password left blank on the edit form keeps the current one. Validation failures redirect back to the form with the errors and old input, as any Laravel form does.

<a name="filters"></a>
### Filters

```go
Filters: []admin.Filter{
	admin.SelectFilter("status", admin.Choices("draft", "published")...),
	admin.BooleanFilter("published").Label("Live"),
},
```

The chosen value is sent as `filter[<column>]` in the query string, and the pagination links keep it.

<a name="authorizing-actions"></a>
### Authorizing actions

`Can` receives the action (`admin.ActionView`, `ActionCreate`, `ActionUpdate`, or `ActionDelete`) and, for update and delete, the record. Return `nil` to allow or an `auth.Denial` to deny. `admin.Policy` builds it from your policy functions, and a nil ability allows its action:

```go
Can: admin.Policy[models.User, models.Post]{
	ViewAny: policies.ViewAnyPost,
	Create:  policies.CreatePost,
	Update:  policies.UpdatePost,
	Delete:  policies.DeletePost,
}.Can,
```

A resource the user may not view disappears from the dashboard and the navigation, and the edit and delete links hide per row. The handlers check the same abilities, so a hidden link never protects an action on its own.

<a name="pages-and-routes"></a>
## Pages and routes

| Method | Path | Name | Page |
| --- | --- | --- | --- |
| GET | `/admin` | `admin.dashboard` | Resources with record counts |
| GET | `/admin/{resource}` | `admin.index` | Table with search, filters, sort, pagination |
| GET | `/admin/{resource}/create` | `admin.create` | Create form |
| POST | `/admin/{resource}` | `admin.store` | Create |
| GET | `/admin/{resource}/{id}/edit` | `admin.edit` | Edit form |
| PUT | `/admin/{resource}/{id}` | `admin.update` | Update |
| GET | `/admin/{resource}/{id}/delete` | `admin.delete` | Delete confirmation |
| DELETE | `/admin/{resource}/{id}` | `admin.destroy` | Delete |

Routes are in the `web` group, so they have sessions and CSRF protection; every form includes `csrfField`. After a save the panel flashes a message under the session key `admin_status` (`admin.FlashKey`).

<a name="customizing-views-and-styles"></a>
## Customizing views and styles

The views are registered under the `admin` namespace: `admin::layout`, `admin::dashboard`, `admin::index`, `admin::form`, `admin::field`, and `admin::delete`. To change one, copy it into your application and edit it:

```shell
laravel vendor:publish admin index
```

Your copy lives at `resources/views/vendor/admin/index.html`. The data each view receives is documented on the `DashboardPage`, `IndexPage`, `FormPage`, `FieldView`, and `DeletePage` types; pages fill the layout's `admin_content` block. To restyle the panel, place your own `public/vendor/admin/admin.css`. The pages have no inline scripts or styles, so they work under a strict Content Security Policy; the stylesheet link carries the request's `cspNonce` when your middleware sets one.

<a name="testing"></a>
## Testing

```shell
go mod tidy
go test ./...
```

The tests use SQLite in memory and exercise the dashboard, index search, sorting, filters and pagination, creation with validation errors, password hashing, editing, deleting, and access control. In your own application, test the panel with `client.ActingAs(&admin).Get("/admin/posts")`.

<a name="whats-not-included"></a>
## What's not included

This is a deliberately small first version. It does not have:

- **Relation managers**: has-many and many-to-many relationships can't be edited from a record's page; only belongs-to selects exist. A belongs-to select lists at most 1,000 records, without search.
- **File uploads**: there's no file or image field. Store uploads with the `github.com/crenspire/laravel-go-medialibrary` package from your own pages.
- **Bulk actions**, custom actions, soft-delete restore, or a read-only "show" page.
- **Charts**, metrics, or dashboard widgets beyond record counts.
- Rich text, JSON, tag, or multi-select fields; per-field visibility rules beyond create and update; time zones other than UTC for date-time inputs.
- Translations: the UI text is English.

<a name="roadmap"></a>
## Roadmap

- Relation managers for has-many and many-to-many relationships.
- A file field backed by `medialibrary`.
- Bulk delete and custom row actions.
- Searchable belongs-to selects for large tables.
- Dashboard widgets.

## More packages

This package is one of crenspire's community packages for Laravel Go. See them all at [github.com/crenspire](https://github.com/crenspire).

## License

MIT. See [LICENSE](LICENSE).
