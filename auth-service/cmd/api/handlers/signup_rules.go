package handlers

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"anahita-libs/federation"
	"anahita-libs/moderation"
	libs_responses "anahita-libs/responses"

	"auth/data/repositories"
	"auth/screening"

	"github.com/labstack/echo/v4"
)

// The administrators' rules for sign-ups (roadmap row 190 of anahita-web;
// docs/registration.md, "Who may sign up"): email domains and addresses to
// refuse sign-ups from, or to send to approval. Administrators read them as
// they read the approval queue, and change them as they answer it.

type signupRulesHandler struct {
	*Env
}

func newSignupRulesHandler(env *Env) *signupRulesHandler {
	return &signupRulesHandler{env}
}

// SignupRulesBrowse is a page of rules.
type SignupRulesBrowse struct {
	// Narrows the list to the names, addresses and notes it is found in.
	Q string `query:"q"`
	// How many, 50 unless asked; 200 at most.
	Limit int `query:"limit"`
	// Where the page starts.
	Start int `query:"start"`
}

// SignupDomainRequest is an email domain to refuse, or send to approval.
type SignupDomainRequest struct {
	// The domain, or an address at it: example.com, @example.com.
	Domain string `json:"domain"`
	// `refuse` (the default) or `approval`.
	Action string `json:"action"`
	// Why, for the other administrators. At most 500 letters.
	Note string `json:"note"`
}

// SignupDomainRef names a domain.
type SignupDomainRef struct {
	Domain string `param:"domain"`
}

// SignupAddressRequest is an address or a range to refuse, or send to
// approval.
type SignupAddressRequest struct {
	// An address, 203.0.113.7, or a range, 203.0.113.0/24.
	Address string `json:"address"`
	// `refuse` (the default) or `approval`.
	Action string `json:"action"`
	// Why. At most 500 letters.
	Note string `json:"note"`
	// For how many days, 1 to 1095; 0 or none for good.
	Days int `json:"days"`
}

// SignupAddressRef names an address rule.
type SignupAddressRef struct {
	ID int64 `param:"id"`
}

// How many of a list are sent at once.
const (
	signupRulesPage    = 50
	signupRulesPageMax = 200
	signupRuleDaysMax  = 1095
)

func pageOf(req *SignupRulesBrowse) (int, int) {
	limit := req.Limit
	if limit < 1 || limit > signupRulesPageMax {
		limit = signupRulesPage
	}
	return limit, max(req.Start, 0)
}

func actionOf(text string) (string, bool) {
	switch strings.TrimSpace(text) {
	case "", repositories.SignupRuleRefuse:
		return repositories.SignupRuleRefuse, true
	case repositories.SignupRuleApproval:
		return repositories.SignupRuleApproval, true
	}
	return "", false
}

func noteOf(text string) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > 500 {
		text = string([]rune(text)[:500])
	}
	return text
}

func pagination(total, limit, offset int) libs_responses.Pagination {
	return libs_responses.Pagination{Total: uint64(total), Limit: uint64(limit), Offset: uint64(offset)}
}

// BrowseDomains lists the email domains, by name.
func (h *signupRulesHandler) BrowseDomains(c echo.Context) error {
	if err := h.Perms.SignupRequest.CanBrowse(getViewer(c)); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	req := &SignupRulesBrowse{}
	_ = (&echo.DefaultBinder{}).BindQueryParams(c, req)
	limit, offset := pageOf(req)

	domains, total, err := h.Repos.SignupRules.BrowseDomains(req.Q, limit, offset)
	if err != nil {
		log.Println("signup rules:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, libs_responses.List[*repositories.SignupEmailDomain]{
		Data: domains, Pagination: pagination(total, limit, offset),
	})
}

// AddDomain refuses an email domain, or sends it to approval; or changes
// what it does and why.
func (h *signupRulesHandler) AddDomain(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.SignupRequest.CanApprove(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	req := &SignupDomainRequest{}
	if err := c.Bind(req); err != nil {
		return refuse(c, http.StatusBadRequest, "domain_unreadable", "That is not an email domain.")
	}
	domain := screening.CleanDomain(req.Domain)
	if at := strings.LastIndex(domain, "@"); at >= 0 {
		domain = domain[at+1:]
	}
	if !federation.IsDomainName(domain) {
		return refuse(c, http.StatusBadRequest, "domain_unreadable", "That is not an email domain.")
	}
	action, ok := actionOf(req.Action)
	if !ok {
		return refuse(c, http.StatusBadRequest, "action_unknown", "The action is refuse or approval.")
	}

	rule := &repositories.SignupEmailDomain{Domain: domain, Action: action, Note: noteOf(req.Note), CreatedBy: viewer.ID}
	if err := h.Repos.SignupRules.AddDomain(rule); err != nil {
		log.Println("signup rules:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.forgetRules()
	h.moderated(moderation.Entry{
		ActorID: viewer.ID, Action: moderation.DomainRuleSet,
		TargetType: moderation.TargetAccountRule, TargetName: domain,
		Details: ruleDetails(action, rule.Note, nil),
	})
	return c.JSON(http.StatusCreated, rule)
}

// DeleteDomain stops a domain's rule.
func (h *signupRulesHandler) DeleteDomain(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.SignupRequest.CanApprove(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	domain := screening.CleanDomain(c.Param("domain"))
	deleted, err := h.Repos.SignupRules.DeleteDomain(domain)
	if err != nil {
		log.Println("signup rules:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if !deleted {
		return c.NoContent(http.StatusNotFound)
	}
	h.forgetRules()
	h.moderated(moderation.Entry{
		ActorID: viewer.ID, Action: moderation.DomainRuleRemoved,
		TargetType: moderation.TargetAccountRule, TargetName: domain,
	})
	return c.NoContent(http.StatusNoContent)
}

// BrowseAddresses lists the address rules that have not ended, newest
// first.
func (h *signupRulesHandler) BrowseAddresses(c echo.Context) error {
	if err := h.Perms.SignupRequest.CanBrowse(getViewer(c)); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	req := &SignupRulesBrowse{}
	_ = (&echo.DefaultBinder{}).BindQueryParams(c, req)
	limit, offset := pageOf(req)

	rules, total, err := h.Repos.SignupRules.BrowseAddresses(req.Q, limit, offset)
	if err != nil {
		log.Println("signup rules:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, libs_responses.List[*repositories.SignupAddressRule]{
		Data: rules, Pagination: pagination(total, limit, offset),
	})
}

// AddAddress refuses an address or a range, or sends it to approval; or
// changes the rule for the same range.
func (h *signupRulesHandler) AddAddress(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.SignupRequest.CanApprove(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	req := &SignupAddressRequest{}
	if err := c.Bind(req); err != nil {
		return refuse(c, http.StatusBadRequest, "address_unreadable", "That is not an address or a range.")
	}
	prefix, err := screening.ParseAddress(req.Address)
	if err != nil {
		return refuse(c, http.StatusBadRequest, "address_unreadable", "That is not an address or a range.")
	}
	// Not the whole internet, nor most of it.
	if (prefix.Addr().Is4() && prefix.Bits() < 8) || (prefix.Addr().Is6() && prefix.Bits() < 16) {
		return refuse(c, http.StatusBadRequest, "range_too_wide", "That range is too wide: /8 at the widest, /16 for IPv6.")
	}
	action, ok := actionOf(req.Action)
	if !ok {
		return refuse(c, http.StatusBadRequest, "action_unknown", "The action is refuse or approval.")
	}
	if req.Days < 0 || req.Days > signupRuleDaysMax {
		return refuse(c, http.StatusBadRequest, "days_out_of_range", "From 1 to 1095 days, or none for good.")
	}

	rule := &repositories.SignupAddressRule{CIDR: prefix.String(), Action: action, Note: noteOf(req.Note), CreatedBy: viewer.ID}
	if req.Days > 0 {
		ends := time.Now().UTC().AddDate(0, 0, req.Days)
		rule.ExpiresAt = &ends
	}
	kept, err := h.Repos.SignupRules.AddAddress(rule)
	if err != nil || kept == nil {
		log.Println("signup rules:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.forgetRules()
	h.moderated(moderation.Entry{
		ActorID: viewer.ID, Action: moderation.AddressRuleAdded,
		TargetType: moderation.TargetAccountRule, TargetID: kept.ID, TargetName: kept.CIDR,
		Details: ruleDetails(action, kept.Note, kept.ExpiresAt),
	})
	return c.JSON(http.StatusCreated, kept)
}

// DeleteAddress stops an address rule.
func (h *signupRulesHandler) DeleteAddress(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.SignupRequest.CanApprove(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.NoContent(http.StatusNotFound)
	}
	// Its range, for the log, read while it is there.
	cidr := ""
	if rules, err := h.Repos.SignupRules.Addresses(); err == nil {
		for _, rule := range rules {
			if rule.ID == id {
				cidr = rule.CIDR
			}
		}
	}
	deleted, err := h.Repos.SignupRules.DeleteAddress(id)
	if err != nil {
		log.Println("signup rules:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if !deleted {
		return c.NoContent(http.StatusNotFound)
	}
	h.forgetRules()
	h.moderated(moderation.Entry{
		ActorID: viewer.ID, Action: moderation.AddressRuleRemoved,
		TargetType: moderation.TargetAccountRule, TargetID: id, TargetName: cidr,
	})
	return c.NoContent(http.StatusNoContent)
}

// ruleDetails is what a sign-up rule does, why, and until when, for the
// moderation log.
func ruleDetails(action, note string, expires *time.Time) map[string]any {
	details := map[string]any{"action": action}
	if note != "" {
		details["note"] = note
	}
	if expires != nil {
		details["until"] = expires.UTC().Format(time.RFC3339)
	}
	return details
}

// forgetRules makes this copy of the service read the rules again at the
// next sign-up; the others do within half a minute.
func (h *signupRulesHandler) forgetRules() {
	if h.Screener != nil {
		h.Screener.Forget()
	}
}
