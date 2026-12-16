package admin

import (
	"net/url"
	"reflect"

	"go.laravel.com/model"
	"go.laravel.com/web"
)

// confirmDelete answers GET /admin/{resource}/{id}/delete with a page that
// asks the user to confirm. The confirmation is a form, so deleting needs no
// JavaScript.
func (c *compiled[M]) confirmDelete(a *Admin, r *web.Request) *web.Response {
	record, err := c.find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := c.authorize(r, ActionDelete, &record); err != nil {
		return web.Fail(err)
	}
	v := reflect.ValueOf(&record).Elem()
	title := c.recordTitle(v)
	layout, err := a.layout(r, "Delete "+title, c.info.Slug)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("admin::delete", DeletePage{
		Layout:      layout,
		Resource:    c.info,
		RecordTitle: title,
		Action:      c.info.IndexURL + "/" + url.PathEscape(c.key(v)),
		CancelURL:   c.info.IndexURL,
	})
}

// destroy answers DELETE /admin/{resource}/{id}.
func (c *compiled[M]) destroy(a *Admin, r *web.Request) *web.Response {
	record, err := c.find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := c.authorize(r, ActionDelete, &record); err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &record); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(c.info.IndexURL).With(FlashKey, c.info.SingularLabel+" deleted.")
}
