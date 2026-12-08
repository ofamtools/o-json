package main

import (
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"slices"
)

func (a *App) themeCycle(s core.State, c core.Command) (core.State, []core.Effect) {
	if c.ID == "density.cycle" {
		ds := []string{ui.DensityCompact, ui.DensityBalanced, ui.DensitySpacious}
		a.theme.Density = ds[(slices.Index(ds, a.theme.EffectiveDensity())+1)%len(ds)]
		a.info("density " + a.theme.Density)
	} else {
		ps := a.catalog.Themes()
		if len(ps) == 0 {
			return s, nil
		}
		i := slices.IndexFunc(ps, func(t ui.Theme) bool { return t.Name == a.theme.Name })
		density := a.theme.Density
		a.theme = ps[(i+1)%len(ps)]
		a.theme.Density = density
		a.info("theme " + a.theme.Name)
	}
	return s, []core.Effect{core.CustomEffect{Kind: "theme", Data: a.theme}}
}
