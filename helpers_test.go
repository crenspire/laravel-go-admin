package admin_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation/rule"

	"github.com/crenspire/laravel-go-admin"
)

// User is the test application's user model.
type User struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	IsAdmin       bool      `json:"is_admin"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

var _ auth.Authenticatable = User{}

func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }

func (u User) AuthPassword() string { return u.Password }

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

// Post is the test application's managed model.
type Post struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	Title       string     `json:"title"`
	Body        *string    `json:"body"`
	Status      string     `json:"status"`
	Published   bool       `json:"published"`
	Views       int64      `json:"views"`
	PublishedOn *time.Time `json:"published_on"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func createUsersTable(ctx context.Context) error {
	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.String("password")
		table.Boolean("is_admin").Default(false)
		table.RememberToken()
		table.Timestamps()
	})
}

func createPostsTable(ctx context.Context) error {
	return schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("user_id")
		table.String("title")
		table.Text("body").Nullable()
		table.String("status")
		table.Boolean("published").Default(false)
		table.BigInteger("views").Default(0)
		table.Date("published_on").Nullable()
		table.Timestamps()
	})
}

// accessAdmin is the panel's gate: only administrators may enter.
func accessAdmin() auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		return auth.Allow(user.IsAdmin)
	}
}

// deletePost lets administrators delete drafts only.
func deletePost(post *Post) auth.Ability[User] {
	return func(_ context.Context, _ *User) error {
		if post.Status == "published" {
			return auth.Deny("Published posts can't be deleted.")
		}

		return nil
	}
}

func posts() admin.Resource[Post] {
	statuses := admin.Choices("draft", "published")

	return admin.Resource[Post]{
		PerPage: 2,
		Columns: []admin.Column{
			{Name: "title", Sortable: true, Searchable: true},
			{Name: "user_id", Label: "Author"},
			{Name: "status", Sortable: true},
			{Name: "published"},
		},
		Fields: []admin.Field{
			admin.BelongsTo[User]("user_id", "name").Label("Author").Required(),
			admin.Text("title").Required().Rules(rule.Max(255)),
			admin.Textarea("body"),
			admin.Select("status", statuses...).Required(),
			admin.Boolean("published"),
			admin.Number("views"),
			admin.Date("published_on"),
		},
		Filters: []admin.Filter{
			admin.SelectFilter("status", statuses...),
			admin.BooleanFilter("published"),
		},
		DefaultSort: "title",
		Can: admin.Policy[User, Post]{
			Delete: deletePost,
		}.Can,
	}
}

func users() admin.Resource[User] {
	return admin.Resource[User]{
		Columns: []admin.Column{
			{Name: "name", Sortable: true, Searchable: true},
			{Name: "email", Sortable: true, Searchable: true},
			{Name: "is_admin", Label: "Admin", Format: admin.BoolLabels("Admin", "")},
		},
		Fields: []admin.Field{
			admin.Text("name").Required(),
			admin.Email("email").Required().Unique(),
			admin.Password("password").CreationRules(rule.Required, rule.Min(8)),
			admin.Boolean("is_admin").Label("Administrator"),
		},
	}
}

func configure(cfg *admin.Config) {
	cfg.Gate = admin.Ability(accessAdmin())
	cfg.Resources = []admin.Definition{posts(), users()}
}

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{admin.New(configure)},
		Migrations: []db.Migration{
			{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
			{Name: "0001_01_01_000001_create_posts_table", Run: createPostsTable},
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[User]{})
		},
	}, with...)
}

func createUser(t testing.TB, ctx context.Context, name string, isAdmin bool) User {
	t.Helper()

	user := User{Name: name, Email: name + "@example.com", Password: "not-a-hash", IsAdmin: isAdmin}
	must(t, model.Create(ctx, &user))

	return user
}

func createPost(t testing.TB, ctx context.Context, author User, title, status string) Post {
	t.Helper()

	post := Post{UserID: author.ID, Title: title, Status: status}
	must(t, model.Create(ctx, &post))

	return post
}

func must(t testing.TB, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// mustFind loads the model with key, failing the test if it can't.
func mustFind[T any](t testing.TB, client *laraveltest.Client, key any) T {
	t.Helper()

	found, err := model.Find[T](client.Context(), key)
	if err != nil {
		t.Fatal(err)
	}

	return found
}
