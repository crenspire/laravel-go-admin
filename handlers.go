package admin

import (
	"net/http"

	"go.laravel.com/web"
)

// lookup returns the resource that the route's resource parameter names.
func (a *Admin) lookup(r *web.Request) (handler, bool) {
	h, ok := a.bySlug[r.PathValue("resource")]

	return h, ok
}

// layout builds what the layout needs: the navigation lists the resources
// the user may view.
func (a *Admin) layout(r *web.Request, pageTitle, active string) (Layout, error) {
	l := Layout{Title: a.cfg.Title, PageTitle: pageTitle, HomeURL: a.cfg.Path}
	for _, h := range a.resources {
		ok, err := h.allowed(r, ActionView)
		if err != nil {
			return Layout{}, err
		}
		if ok {
			info := h.meta()
			l.Navigation = append(l.Navigation, NavItem{Label: info.Label, URL: info.IndexURL, Active: info.Slug == active})
		}
	}

	return l, nil
}

// dashboard answers GET /admin with a card for each resource the user may
// view, with its number of records.
func (a *Admin) dashboard(r *web.Request) *web.Response {
	l, err := a.layout(r, "Dashboard", "")
	if err != nil {
		return web.Fail(err)
	}
	page := DashboardPage{Layout: l}
	for _, h := range a.resources {
		ok, err := h.allowed(r, ActionView)
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			continue
		}
		count, err := h.count(r)
		if err != nil {
			return web.Fail(err)
		}
		info := h.meta()
		page.Cards = append(page.Cards, Card{Label: info.Label, Count: count, URL: info.IndexURL})
	}

	return web.View("admin::dashboard", page)
}

// resource wraps a resource page handler with the lookup of the resource.
func (a *Admin) resource(serve func(h handler, r *web.Request) *web.Response) web.Handler {
	return func(r *web.Request) *web.Response {
		h, ok := a.lookup(r)
		if !ok {
			return web.Abort(http.StatusNotFound)
		}

		return serve(h, r)
	}
}

func (a *Admin) index(r *web.Request) *web.Response {
	return a.resource(func(h handler, r *web.Request) *web.Response { return h.index(a, r) })(r)
}

func (a *Admin) create(r *web.Request) *web.Response {
	return a.resource(func(h handler, r *web.Request) *web.Response { return h.create(a, r) })(r)
}

func (a *Admin) store(r *web.Request) *web.Response {
	return a.resource(func(h handler, r *web.Request) *web.Response { return h.store(a, r) })(r)
}

func (a *Admin) edit(r *web.Request) *web.Response {
	return a.resource(func(h handler, r *web.Request) *web.Response { return h.edit(a, r) })(r)
}

func (a *Admin) update(r *web.Request) *web.Response {
	return a.resource(func(h handler, r *web.Request) *web.Response { return h.update(a, r) })(r)
}

func (a *Admin) confirmDelete(r *web.Request) *web.Response {
	return a.resource(func(h handler, r *web.Request) *web.Response { return h.confirmDelete(a, r) })(r)
}

func (a *Admin) destroy(r *web.Request) *web.Response {
	return a.resource(func(h handler, r *web.Request) *web.Response { return h.destroy(a, r) })(r)
}
