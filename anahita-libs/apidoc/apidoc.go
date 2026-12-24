// Package apidoc describes a service's routes where they are registered, and
// makes an OpenAPI 3.1 document of them.
//
// A route is registered through a Router, which registers it with echo as
// before and keeps it, so that its path is written once:
//
//	api := doc.On(e)
//	hashtags := api.Group("/hashtags")
//	hashtags.GET("/:alias", r.handler.Hashtag.Read, r.setViewer).
//		Summary("One hashtag").
//		Viewer(apidoc.Anyone).
//		Takes(requests.NewHashtagRequest().Read).
//		Sends(200, responses.HashtagNodeItem{}).
//		Refuses(404, "there is no such hashtag")
//
// What a route takes and sends is read from the structs its handler binds and
// answers with: their tags say where each value comes from and what it may
// be, and the comment on each field, read from the source, is its
// description. Nothing is written twice.
//
// Check (check.go) is what keeps it true: every route registered has a
// description, and the document committed is the one the code makes now.
package apidoc

import (
	"net/http"
	"reflect"
	"runtime"
	"strings"

	"github.com/labstack/echo/v4"
)

// Access is who may call a route, before the route's own rules about what
// they may see or do.
type Access string

const (
	// Anyone, signed in or not. A token is read when there is one, and the
	// viewer still decides what is seen.
	Anyone Access = "anyone"
	// Somebody signed in.
	SignedIn Access = "signed_in"
	// A site administrator, or a super administrator.
	Admin Access = "admin"
	// A super administrator.
	SuperAdmin Access = "super_admin"
)

// Service is the description of one service's routes.
type Service struct {
	// The service's name, as its directory is named: "hashtag-service".
	Name string
	// What it is called, and what it is for, in a sentence or two.
	Title       string
	Description string

	// The networks what its own routes make goes out to, for a service
	// whose routes are not all in sections (Federates).
	federates []Network

	routes   []*Route
	sections []Section
}

// Network is a network beyond this server: what a part of the API makes
// goes out to it, or stays here. Every part says which, so that whoever
// reads the reference knows at once (anahita-web docs/plans/roadmap.md,
// the user, 2026-12-11).
type Network string

const (
	// The fediverse: ActivityPub servers.
	Fediverse Network = "fediverse"
	// Bluesky: the AT Protocol, through the accounts people connect.
	Bluesky Network = "bluesky"
	// None: what it makes stays on this server. Said, not left out, so
	// that a part nobody thought about is told apart from one that stays.
	Here Network = "here"
)

// Federates says which networks what the service's own routes make goes
// out to: apidoc.Here for none.
func (s *Service) Federates(on ...Network) *Service {
	s.federates = on
	return s
}

// Federated is a part's networks as the reference writes them: the
// networks in a fixed order, none for Here, nil when nothing was said.
func Federated(on []Network) []string {
	if len(on) == 0 {
		return nil
	}
	networks := []string{}
	for _, want := range []Network{Fediverse, Bluesky} {
		for _, n := range on {
			if n == want {
				networks = append(networks, string(n))
				break
			}
		}
	}
	return networks
}

// FederatedWords is what the reference says of a part's networks, in the
// words every page of the docs opens with (docs/README.md).
func FederatedWords(networks []string) string {
	has := map[string]bool{}
	for _, n := range networks {
		has[n] = true
	}
	switch {
	case has[string(Fediverse)] && has[string(Bluesky)]:
		return "On the fediverse and Bluesky."
	case has[string(Fediverse)]:
		return "On the fediverse; not on Bluesky."
	case has[string(Bluesky)]:
		return "On Bluesky; not on the fediverse."
	}
	return "Stays on this server."
}

// Section is a part of a service's routes that is shown as its own: one kind
// of thing among several that one service serves, as actor-service serves
// people, groups, events and channels. Each is a tag of its own in the
// document, in place of the service's, so the reference has an entry for
// each.
type Section struct {
	// Its tag: what the reference's page for it is called in its address,
	// "groups". Unique across every service.
	Name string
	// What it is called, and what is particular to it.
	Title       string
	Description string
	// The networks what its routes make goes out to: Here for none.
	Federates []Network
}

// Section adds a part of the service's routes, which a Router given it with
// In puts its routes in, and the networks what they make goes out to:
// apidoc.Here for none.
func (s *Service) Section(name, title, description string, on ...Network) *Service {
	s.sections = append(s.sections, Section{Name: name, Title: title, Description: description, Federates: on})
	return s
}

// NewService begins the description of a service.
func NewService(name, title, description string) *Service {
	return &Service{Name: name, Title: title, Description: description}
}

// Routes is every route described, in the order they were registered.
func (s *Service) Routes() []*Route {
	return s.routes
}

// Router registers routes with echo and keeps their descriptions.
type Router struct {
	service *Service
	echo    *echo.Echo
	group   *echo.Group
	prefix  string
	section string
}

// On is a Router over an echo instance.
func (s *Service) On(e *echo.Echo) *Router {
	return &Router{service: s, echo: e}
}

// Group is a Router for the routes under a prefix, as echo.Group is.
func (r *Router) Group(prefix string, m ...echo.MiddlewareFunc) *Router {
	group := &Router{service: r.service, echo: r.echo, prefix: r.prefix + prefix, section: r.section}
	if r.group != nil {
		group.group = r.group.Group(prefix, m...)
	} else {
		group.group = r.echo.Group(prefix, m...)
	}
	return group
}

// In is the same Router, putting what it registers in one of the service's
// sections from now on.
func (r *Router) In(section string) *Router {
	in := *r
	in.section = section
	return &in
}

func (r *Router) add(method, path string, h echo.HandlerFunc, m []echo.MiddlewareFunc) *Route {
	if r.group != nil {
		r.group.Add(method, path, h, m...)
	} else {
		r.echo.Add(method, path, h, m...)
	}
	route := &Route{Method: method, Path: normalizePath(r.prefix + path), handler: HandlerName(h), section: r.section}
	r.service.routes = append(r.service.routes, route)
	return route
}

// Static serves the files under a directory at a prefix, as echo.Static
// does, and describes the route it registers: `<prefix>*`, written in the
// document as `<prefix>/{path}`.
func (r *Router) Static(prefix, root string) *Route {
	if r.group != nil {
		r.group.Static(prefix, root)
	} else {
		r.echo.Static(prefix, root)
	}
	route := &Route{Method: http.MethodGet, Path: normalizePath(r.prefix + prefix + "*"), section: r.section}
	r.service.routes = append(r.service.routes, route)
	return route
}

func (r *Router) GET(path string, h echo.HandlerFunc, m ...echo.MiddlewareFunc) *Route {
	return r.add(http.MethodGet, path, h, m)
}

func (r *Router) POST(path string, h echo.HandlerFunc, m ...echo.MiddlewareFunc) *Route {
	return r.add(http.MethodPost, path, h, m)
}

func (r *Router) PUT(path string, h echo.HandlerFunc, m ...echo.MiddlewareFunc) *Route {
	return r.add(http.MethodPut, path, h, m)
}

func (r *Router) PATCH(path string, h echo.HandlerFunc, m ...echo.MiddlewareFunc) *Route {
	return r.add(http.MethodPatch, path, h, m)
}

func (r *Router) DELETE(path string, h echo.HandlerFunc, m ...echo.MiddlewareFunc) *Route {
	return r.add(http.MethodDelete, path, h, m)
}

// HandlerName is the name of the Go function a handler is, as the
// reference gives it in `x-handler`: empty for a function literal, which
// has no name a reader could look for.
func HandlerName(h echo.HandlerFunc) string {
	if h == nil {
		return ""
	}
	fn := runtime.FuncForPC(reflect.ValueOf(h).Pointer())
	if fn == nil {
		return ""
	}
	name := strings.TrimSuffix(fn.Name(), "-fm")
	if strings.Contains(name, ".func") {
		return ""
	}
	return name
}

// normalizePath is a path as echo keeps it: beginning with a slash.
func normalizePath(path string) string {
	if !strings.HasPrefix(path, "/") {
		return "/" + path
	}
	return path
}

// File is a file sent in a form, for a field of a struct that describes an
// upload, tagged `form:"avatar"` with the field's name. Echo binds no file
// into a struct, so such a struct is a description only; the handler reads
// the file with c.FormFile by the same name.
type File struct{}

// Route is the description of one route.
type Route struct {
	Method string
	// As echo has it: "/hashtags/:alias".
	Path string

	summary     string
	description string
	access      Access
	scope       string
	stepUp      bool
	takes       reflect.Value
	sends       []answer
	refuses     []answer
	notBuilt    string
	// The Go function that answers it, where it can be named:
	// "hashtag/cmd/api/handlers.(*hashtagHandler).Read".
	handler  string
	internal string
	unbound  bool
	media    string
	body     reflect.Type
	// The service's section it is in, or "" for the service itself.
	section string
	// The section that explains it, when it is one of the routes every kind
	// of thing in a service has: x-shared in the document.
	sharedWith string
	// The body may be left out, though it has something in it.
	optionalBody bool
}

type answer struct {
	status int
	// What it says, when it is not a body: why it is sent.
	reason string
	body   reflect.Type
}

// With gives a route a description shared with others: two routes for one
// handler, or the same action on each kind of thing. The route is still
// registered on a line of its own, which the members-only guard
// (anahita-libs/middleware) reads.
func (r *Route) With(describe func(*Route)) *Route {
	describe(r)
	return r
}

// Shared says the route is one that every kind of thing in its service has,
// each at its own address, and that `section` explains it once: the reference
// shows it apart from what is particular to the kind it is under.
func (r *Route) Shared(section string) *Route {
	r.sharedWith = section
	return r
}

// Summary is what the route does, in a few words: "One hashtag".
func (r *Route) Summary(text string) *Route {
	r.summary = text
	return r
}

// Describe says more than the summary can: what the route is for, and
// anything a caller would not guess.
func (r *Route) Describe(text string) *Route {
	r.description = text
	return r
}

// Viewer is who may call it.
func (r *Route) Viewer(access Access) *Route {
	r.access = access
	return r
}

// Scope is the OAuth scope the caller's token must carry (docs/oauth.md).
func (r *Route) Scope(scope string) *Route {
	r.scope = scope
	return r
}

// StepUp says the person must just have proved who they are again.
func (r *Route) StepUp() *Route {
	r.stepUp = true
	return r
}

// Takes is the struct the handler binds the request into, as the handler
// makes it: a value it sets before binding is the default.
func (r *Route) Takes(request any) *Route {
	r.takes = reflect.ValueOf(request)
	return r
}

// Sends is an answer with a body: what the handler answers with on
// `status`, and why, when it is not plain. A nil body is an answer with
// nothing in it.
func (r *Route) Sends(status int, body any, why ...string) *Route {
	a := answer{status: status, reason: strings.Join(why, "; ")}
	if body != nil {
		a.body = reflect.TypeOf(body)
	}
	r.sends = append(r.sends, a)
	return r
}

// SendsNothing is an answer with no body, and what it means.
func (r *Route) SendsNothing(status int, meaning string) *Route {
	r.sends = append(r.sends, answer{status: status, reason: meaning})
	return r
}

// Refuses is a refusal: its status, and why, in words.
func (r *Route) Refuses(status int, reason string) *Route {
	r.refuses = append(r.refuses, answer{status: status, reason: reason})
	return r
}

// Media is the type of the route's bodies, taken and sent, where it is not
// application/json: what other servers speak, `application/activity+json`.
func (r *Route) Media(mediaType string) *Route {
	r.media = mediaType
	return r
}

// TakesBody is a request whose whole body is one value, not the fields of
// a struct: what another server sends to an inbox.
func (r *Route) TakesBody(body any) *Route {
	r.body = reflect.TypeOf(body)
	return r
}

// OptionalBody says the body may be left out as a whole: everything in it
// may be, as an administrator's reason (row 158). A delete's is so already.
func (r *Route) OptionalBody() *Route {
	r.optionalBody = true
	return r
}

// Unbound says the struct given to Takes describes the request and is not
// bound: the handler reads each value itself, and refuses what it does not
// take as it says, so no 400 is assumed.
func (r *Route) Unbound() *Route {
	r.unbound = true
	return r
}

// Internal marks a route for the other services of the installation, which
// the gateway does not send anybody outside to, with what asks it.
func (r *Route) Internal(why string) *Route {
	r.internal = why
	return r
}

// NotBuilt marks a route that is registered and answers 501, with why.
func (r *Route) NotBuilt(why string) *Route {
	r.notBuilt = why
	return r
}
