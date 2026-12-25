package features

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// What the instance offers (roadmap row 139, docs/instance-features.md):
// instance.json, beside the files of each kind of profile and in their
// form. An instance is one big actor, and every profile has only what it
// has (the user, 2026-11-09).

// InstanceFile is the file's name in the features directory.
const InstanceFile = "instance.json"

// The service whose kinds are the kinds of profile that may be made, and
// the one kind always offered: a person is an account.
const (
	profilesService = "actor-service"
	personKind      = "person"
)

// A reply is saved as a note with a parent, and is offered as a kind of
// its own: ReplyKind, in text-service's list.
const (
	repliesService = "text-service"
	noteKind       = "note"
	ReplyKind      = "reply"
)

// Instance is what instance.json says. Nil is everything: no file, as
// before it was read.
type Instance struct {
	services map[string]*FeatureOverride
}

// LoadInstance reads instance.json from the directory, or nil when there
// is none.
func LoadInstance(dir string) (*Instance, error) {
	data, err := os.ReadFile(filepath.Join(dir, InstanceFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var listed []*FeatureOverride
	if err := json.Unmarshal(data, &listed); err != nil {
		return nil, fmt.Errorf("failed to parse features from %s: %w", InstanceFile, err)
	}
	instance := &Instance{services: map[string]*FeatureOverride{}}
	for _, each := range listed {
		if each != nil && each.Service == profilesService {
			each.NodeTypes = channelsNamedOld(each.NodeTypes)
		}
		if each != nil && each.Service != "" {
			instance.services[each.Service] = each
		}
	}
	return instance, nil
}

// Instance is what the loader's directory says the instance offers, read
// once.
func (fl *FeatureLoader) Instance() (*Instance, error) {
	if fl.instanceRead {
		return fl.instance, nil
	}
	instance, err := LoadInstance(fl.Directory)
	if err != nil {
		return nil, err
	}
	fl.instance, fl.instanceRead = instance, true
	return instance, nil
}

// OffersService is whether a service is offered: not listed, or listed and
// not switched off.
func (in *Instance) OffersService(service string) bool {
	if in == nil {
		return true
	}
	listed, ok := in.services[service]
	return !ok || listed.Enabled == nil || *listed.Enabled
}

// ServicesOff is the services instance.json switches off, in order of
// their names: what NodeInfo says is not offered beside the kinds
// (message-service, roadmap row 123 of anahita-web).
func (in *Instance) ServicesOff() []string {
	off := []string{}
	if in == nil {
		return off
	}
	for name, listed := range in.services {
		if listed.Enabled != nil && !*listed.Enabled {
			off = append(off, name)
		}
	}
	slices.Sort(off)
	return off
}

// Offers is whether a kind of a service is offered: the service is, and
// its kinds are not listed or the kind is among them. A reply is a kind of
// text-service's of its own, offered where it is listed or where notes are,
// since replies were notes before it was a kind: a site of photos alone
// lists "reply" to keep the conversation under them (the user,
// 2026-11-15).
func (in *Instance) Offers(service, kind string) bool {
	if in == nil {
		return true
	}
	if !in.OffersService(service) {
		return false
	}
	listed, ok := in.services[service]
	if !ok || len(listed.NodeTypes) == 0 || slices.Contains(listed.NodeTypes, kind) {
		return true
	}
	return service == repliesService && kind == ReplyKind && slices.Contains(listed.NodeTypes, noteKind)
}

// OffersProfile is whether a kind of profile may be made: a person always.
func (in *Instance) OffersProfile(kind string) bool {
	return kind == personKind || in.Offers(profilesService, kind)
}

// Cut takes out of a profile's merged features what the instance does not
// offer: a service it does not offer, and of one it offers, the kinds it
// does not, with their composers and who may add them. Who may comment,
// like or mention is not a kind, and stays.
func (in *Instance) Cut(merged []*entities.AnahitaNodeFeature) []*entities.AnahitaNodeFeature {
	if in == nil {
		return merged
	}
	kept := merged[:0]
	for _, feature := range merged {
		if !in.OffersService(feature.Service) {
			continue
		}
		kinds := feature.NodeTypes
		offered := func(kind string) bool {
			return !slices.Contains(kinds, kind) || in.Offers(feature.Service, kind)
		}
		feature.NodeTypes = keepIf(feature.NodeTypes, func(kind string) bool { return in.Offers(feature.Service, kind) })
		feature.Composers = keepIf(feature.Composers, func(kind string) bool { return in.Offers(feature.Service, kind) })
		var permissions []entities.AnahitaNodeAddPermission
		for _, each := range feature.AddPermissions {
			if offered(each.Entity) {
				permissions = append(permissions, each)
			}
		}
		feature.AddPermissions = permissions
		kept = append(kept, feature)
	}
	return kept
}

func keepIf(list []string, keep func(string) bool) []string {
	var kept []string
	for _, each := range list {
		if keep(each) {
			kept = append(kept, each)
		}
	}
	return kept
}

// The kinds of profile, by their short names and their types, in the order
// they are said.
var profileKinds = []struct{ Name, Type string }{
	{"person", constants.NodeActorPersonEntityType},
	{"group", constants.NodeActorGroupEntityType},
	{"event", constants.NodeActorEventEntityType},
	{"channel", constants.NodeActorChannelEntityType},
}

// Offered is what the installation offers, for ReadInstance: the kinds of
// profile that may be made, and every kind of post one of them may write,
// as each kind's features say once cut to the site (ForSite).
func (fl *FeatureLoader) Offered() (profiles, posts []string, err error) {
	instance, err := fl.Instance()
	if err != nil {
		return nil, nil, err
	}
	for _, kind := range profileKinds {
		if !instance.OffersProfile(kind.Name) {
			continue
		}
		profiles = append(profiles, kind.Name)
		features, err := fl.Load(kind.Type)
		if err != nil {
			return nil, nil, err
		}
		for _, feature := range fl.ForSite(features) {
			for _, post := range feature.NodeTypes {
				if !slices.Contains(posts, post) {
					posts = append(posts, post)
				}
			}
		}
	}
	return profiles, posts, nil
}

// oldChannelKind is what a channel was called in instance.json before
// roadmap row 147. Read as channel for one release, and said in the log.
const oldChannelKind = "website"

// channelsNamedOld reads the profile kinds of instance.json with website
// taken for channel.
func channelsNamedOld(kinds []string) []string {
	out := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		if kind == oldChannelKind {
			log.Printf("%s: the kind website is channel now (roadmap row 147); it is read as channel for one release", InstanceFile)
			kind = "channel"
		}
		if !slices.Contains(out, kind) {
			out = append(out, kind)
		}
	}
	return out
}
