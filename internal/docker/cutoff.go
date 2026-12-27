package docker

import (
	"slices"
	"strings"
)

// SharesWith says whether c lives in another container's network
// (network_mode: service:gluetun, "container:<id>" once made), and which of
// cs that is: nil when it is no longer there.
func (c Container) SharesWith(cs []Container) (shares bool, with *Container) {
	target, ok := strings.CutPrefix(c.NetworkMode, "container:")
	if !ok || target == "" {
		return false, nil
	}
	i := slices.IndexFunc(cs, func(o Container) bool {
		// Docker may name it by its full id, a short one, or its name.
		return o.ID != "" && (strings.HasPrefix(o.ID, target) || strings.HasPrefix(target, o.ID)) || o.Name == target || o.Name == "/"+target
	})
	if i < 0 {
		return true, nil
	}
	return true, &cs[i]
}

// CutOff is the containers that run in a network that is gone: the container
// they share it with was made again, or started again after them, and they
// hold on to the old one, where nothing reaches them. One that couldn't start
// for that (a plain restart then leaves it stopped) counts too. None is said while the one that has the
// network is stopped: there is nothing to join.
func CutOff(cs []Container) []Container {
	var out []Container
	for _, c := range cs {
		shares, with := c.SharesWith(cs)
		if !shares || !c.Running && c.State != "created" && !strings.Contains(c.Error, "joining network namespace") {
			continue
		}
		switch {
		case !c.Running, with == nil:
			out = append(out, c)
		case with.Running && !c.StartedAt.IsZero() && with.StartedAt.After(c.StartedAt):
			out = append(out, c)
		}
	}
	return out
}
