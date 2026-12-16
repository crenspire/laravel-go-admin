package admin

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"
)

// RequireAccess is the middleware on every panel route. It lets through only
// a logged-in user whom the panel's [Config.Gate] allows. A guest gets what
// auth.Authenticate gives a guest (a redirect to the login route), and a
// user the gate denies gets the denial's status, usually 403.
//
// You may also put it on routes of your own that belong to the panel.
type RequireAccess struct{}

// Handle checks the user, then calls next.
func (RequireAccess) Handle(r *web.Request, next web.Next) *web.Response {
	if err := auth.Authenticated(r); err != nil {
		return web.Fail(err)
	}
	if err := From(r).cfg.Gate(r); err != nil {
		return web.Fail(err)
	}

	return next(r)
}
