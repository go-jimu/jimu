package lint

import (
	"context"
	"fmt"
	"slices"

	"github.com/go-jimu/jimu/internal/rules"
)

func (pl *plan) runModules(ctx context.Context, changes *Changes) ([]Diagnostic, error) {
	in := rules.ModuleInput{Model: pl.model, Changed: func(file string) bool {
		return changes != nil && slices.Contains(changes.Files, file)
	}}
	var diags []Diagnostic
	for _, r := range pl.modules {
		found, err := r.Module.Run(ctx, in)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.ID, err)
		}
		for _, f := range found {
			diags = append(diags, pl.finding(r, f))
		}
	}
	return diags, nil
}
