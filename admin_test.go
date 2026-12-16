package admin_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/crenspire/laravel-go-admin"
)

func postPath(post Post, suffix string) string {
	return "/admin/posts/" + strconv.FormatInt(post.ID, 10) + suffix
}

func TestTheDashboardCountsEachResource(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	taylor := createUser(t, ctx, "taylor", true)
	createPost(t, ctx, taylor, "Hello", "draft")
	createPost(t, ctx, taylor, "World", "published")

	client.ActingAs(&taylor).Get("/admin").
		AssertOK().
		AssertViewIs("admin::dashboard").
		AssertViewHas("Cards.0.Label", "Posts").
		AssertViewHas("Cards.0.Count", 2).
		AssertViewHas("Cards.1.Label", "Users").
		AssertViewHas("Cards.1.Count", 1).
		AssertSee("Dashboard")
}

func TestGuestsAndUsersTheGateDeniesCantEnter(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	jess := createUser(t, ctx, "jess", false)
	post := createPost(t, ctx, jess, "Hello", "draft")

	client.Get("/admin").AssertUnauthorized()
	client.ActingAs(&jess).Get("/admin").AssertForbidden()
	client.ActingAs(&jess).Get("/admin/posts").AssertForbidden()
	client.ActingAs(&jess).Delete(postPath(post, "")).AssertForbidden()
	client.AssertModelExists(&post)
}

func TestTheIndexSortsSearchesAndPaginates(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	taylor := createUser(t, ctx, "taylor", true)
	createPost(t, ctx, taylor, "Beta", "draft")
	createPost(t, ctx, taylor, "Alpha", "published")
	createPost(t, ctx, taylor, "Gamma", "draft")
	as := client.ActingAs(&taylor)

	// DefaultSort is title, and the posts resource shows 2 rows per page.
	as.Get("/admin/posts").
		AssertOK().
		AssertViewIs("admin::index").
		AssertViewHas("Total", 3).
		AssertViewHas("Rows.0.Cells.0", "Alpha").
		AssertViewHas("Rows.0.Cells.1", "taylor").
		AssertViewHas("Rows.0.Cells.2", "Published").
		AssertViewHas("Rows.1.Cells.0", "Beta").
		AssertViewWhere("Rows", func(rows []admin.Row) bool { return len(rows) == 2 }).
		AssertDontSee("Gamma")

	as.Get("/admin/posts?page=2").
		AssertOK().
		AssertViewHas("Rows.0.Cells.0", "Gamma").
		AssertViewWhere("Rows", func(rows []admin.Row) bool { return len(rows) == 1 })

	as.Get("/admin/posts?sort=title&direction=desc").
		AssertOK().
		AssertSeeInOrder("Gamma", "Beta")

	as.Get("/admin/posts?search=alp").
		AssertOK().
		AssertViewHas("Total", 1).
		AssertSee("Alpha").
		AssertDontSee("Beta")

	// A column that isn't sortable falls back to the default sort.
	as.Get("/admin/posts?sort=body").
		AssertOK().
		AssertViewHas("Rows.0.Cells.0", "Alpha")
}

func TestTheIndexFilters(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	taylor := createUser(t, ctx, "taylor", true)
	createPost(t, ctx, taylor, "Draft one", "draft")
	createPost(t, ctx, taylor, "Live one", "published")
	as := client.ActingAs(&taylor)

	as.Get("/admin/posts?"+url.Values{"filter[status]": {"published"}}.Encode()).
		AssertOK().
		AssertViewHas("Total", 1).
		AssertSee("Live one").
		AssertDontSee("Draft one")

	as.Get("/admin/posts?"+url.Values{"filter[published]": {"0"}}.Encode()).
		AssertOK().
		AssertViewHas("Total", 2)
}

func TestCreatingFailsValidationAndKeepsTheInput(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client.Context(), "taylor", true)
	as := client.ActingAs(&taylor)

	as.Get("/admin/posts/create").
		AssertOK().
		AssertViewIs("admin::form").
		AssertSee(`name="title"`).
		AssertSee("taylor")

	as.From("/admin/posts/create").
		Post("/admin/posts", url.Values{
			"user_id": {"999"},
			"title":   {""},
			"body":    {"Some text"},
			"status":  {"archived"},
			"views":   {"many"},
		}).
		AssertRedirectBackWithErrors("user_id", "title", "status", "views").
		AssertSessionHasInput("body", "Some text")

	client.AssertDatabaseCount("posts", 0)
}

func TestCreatingStoresTheRecord(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client.Context(), "taylor", true)

	client.ActingAs(&taylor).From("/admin/posts/create").
		Post("/admin/posts", url.Values{
			"user_id":      {strconv.FormatInt(taylor.ID, 10)},
			"title":        {"Hello"},
			"body":         {"First post"},
			"status":       {"draft"},
			"published":    {"1"},
			"views":        {"7"},
			"published_on": {"2026-12-15"},
		}).
		AssertRedirect("/admin/posts").
		AssertSee("Post created.")

	client.AssertDatabaseHas("posts", db.Values{
		"user_id":   taylor.ID,
		"title":     "Hello",
		"body":      "First post",
		"status":    "draft",
		"published": true,
		"views":     7,
	})
	post, err := model.Query[Post]().WhereEq("title", "Hello").First(client.Context())
	must(t, err)
	if post.PublishedOn == nil || post.PublishedOn.Format("2006-01-02") != "2026-12-15" {
		t.Fatalf("got published_on %v, want 2026-12-15", post.PublishedOn)
	}
}

func TestPasswordsAreHashedAndKeptWhenLeftBlank(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client.Context(), "taylor", true)
	as := client.ActingAs(&taylor)

	as.From("/admin/users/create").
		Post("/admin/users", url.Values{"name": {"Abigail"}, "email": {"abigail@example.com"}}).
		AssertRedirectBackWithErrors("password")

	as.From("/admin/users/create").
		Post("/admin/users", url.Values{
			"name":     {"Abigail"},
			"email":    {"abigail@example.com"},
			"password": {"secret-password"},
			"is_admin": {"0"},
		}).
		AssertRedirect("/admin/users")

	abigail, err := model.Query[User]().WhereEq("email", "abigail@example.com").First(client.Context())
	must(t, err)
	if abigail.Password == "secret-password" || !hash.Check("secret-password", abigail.Password) {
		t.Fatalf("the password wasn't hashed: %q", abigail.Password)
	}

	// The edit form keeps the password and accepts the user's own email.
	path := "/admin/users/" + strconv.FormatInt(abigail.ID, 10)
	as.Get(path + "/edit").AssertOK().AssertDontSee(abigail.Password)
	as.From(path+"/edit").
		Put(path, url.Values{
			"name":     {"Abigail Otwell"},
			"email":    {"abigail@example.com"},
			"password": {""},
			"is_admin": {"1"},
		}).
		AssertRedirect("/admin/users")

	updated := mustFind[User](t, client, abigail.ID)
	if updated.Name != "Abigail Otwell" || !updated.IsAdmin || updated.Password != abigail.Password {
		t.Fatalf("got %+v, want the new name, an admin, and the same password", updated)
	}

	// Another user's email is taken.
	as.From(path+"/edit").
		Put(path, url.Values{"name": {"Abigail"}, "email": {taylor.Email}, "is_admin": {"0"}}).
		AssertRedirectBackWithErrors("email")
}

func TestEditingUpdatesTheRecord(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	taylor := createUser(t, ctx, "taylor", true)
	post := createPost(t, ctx, taylor, "Hello", "draft")
	as := client.ActingAs(&taylor)

	as.Get(postPath(post, "/edit")).
		AssertOK().
		AssertViewIs("admin::form").
		AssertViewHas("Method", "PUT").
		AssertSee(`value="Hello"`)

	as.From(postPath(post, "/edit")).
		Put(postPath(post, ""), url.Values{
			"user_id":   {strconv.FormatInt(taylor.ID, 10)},
			"title":     {""},
			"status":    {"draft"},
			"published": {"0"},
		}).
		AssertRedirectBackWithErrors("title")

	as.From(postPath(post, "/edit")).
		Put(postPath(post, ""), url.Values{
			"user_id":   {strconv.FormatInt(taylor.ID, 10)},
			"title":     {"Hello again"},
			"status":    {"published"},
			"published": {"1"},
			"views":     {""},
		}).
		AssertRedirect("/admin/posts").
		AssertSee("Post updated.")

	if err := model.Refresh(client.Context(), &post); err != nil {
		t.Fatal(err)
	}
	if post.Title != "Hello again" || post.Status != "published" || !post.Published {
		t.Fatalf("got %+v, want the updated post", post)
	}
}

func TestDeletingAsksFirstAndRespectsThePolicy(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	taylor := createUser(t, ctx, "taylor", true)
	draft := createPost(t, ctx, taylor, "Draft", "draft")
	live := createPost(t, ctx, taylor, "Live", "published")
	as := client.ActingAs(&taylor)

	as.Get(postPath(draft, "/delete")).
		AssertOK().
		AssertViewIs("admin::delete").
		AssertSee("Are you sure you want to delete").
		AssertSee(`name="_method" value="DELETE"`)

	as.Delete(postPath(draft, "")).
		AssertRedirect("/admin/posts").
		AssertSee("Post deleted.")
	client.AssertModelMissing(&draft)

	// The index hides the delete link of a post the policy protects.
	as.Get("/admin/posts").AssertViewHas("Rows.0.CanDelete", false)
	as.Get(postPath(live, "/delete")).AssertForbidden()
	as.Delete(postPath(live, "")).AssertForbidden()
	client.AssertModelExists(&live)
}

func TestUnknownResourcesAndRecordsAreNotFound(t *testing.T) {
	client := newApp(t)
	taylor := createUser(t, client.Context(), "taylor", true)
	as := client.ActingAs(&taylor)

	as.Get("/admin/widgets").AssertNotFound()
	as.Get("/admin/posts/999/edit").AssertNotFound()
}

func TestTheStylesheetIsServed(t *testing.T) {
	client := newApp(t)

	client.Get("/vendor/admin/admin.css").AssertOK().AssertSee("prefers-color-scheme")
}

func TestThePathComesFromTheEnvironment(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"ADMIN_PATH": "backstage"}))
	taylor := createUser(t, client.Context(), "taylor", true)

	client.ActingAs(&taylor).Get("/backstage/posts").AssertOK()
	client.ActingAs(&taylor).Get("/admin/posts").AssertNotFound()
}

func TestAPanelWithoutAGateStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{admin.New()},
	})

	if err == nil || !strings.Contains(err.Error(), "Config.Gate") {
		t.Fatalf("got %v, want an error about Config.Gate", err)
	}
}

func TestAnUnknownColumnStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Env:    config.NewEnv(nil),
		Packages: []laravel.Package{admin.New(func(cfg *admin.Config) {
			cfg.Gate = admin.Ability(accessAdmin())
			cfg.Resources = []admin.Definition{admin.Resource[Post]{
				Fields: []admin.Field{admin.Text("headline")},
			}}
		})},
	})

	if err == nil || !strings.Contains(err.Error(), `no column "headline"`) {
		t.Fatalf("got %v, want an error about the headline column", err)
	}
}
