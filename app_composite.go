package main

// Composite nodes (#152): a landing node reached through an entry, made by
// hand in Provider. The store keeps them (internal/provider/composite.go);
// the config gives each its entry group (core.Entry).

import (
	"fmt"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
)

// addComposite makes a composite node of ch; link is its landing when ch
// takes none from a provider.
func (a *App) addComposite(ch provider.Chain, link string) (ProviderView, error) {
	done := a.begin("add")
	defer done()
	p, err := a.providers.AddComposite(ch, link)
	if err != nil {
		return ProviderView{}, err
	}
	return a.afterProviderAdded(p)
}

// editComposite changes what composite node id is made of; link as in
// addComposite, "" keeping a link it has. A config the core refuses puts
// the chain it had back.
func (a *App) editComposite(id string, ch provider.Chain, link string) error {
	done := a.begin("provider:" + id)
	defer done()
	before, ok := a.providers.Get(id)
	if !ok || before.Chain == nil {
		return fmt.Errorf(i18n.T("没有这个复合节点: %s", "No such composite node: %s"), id)
	}
	old, _ := a.providers.Content(id)
	if _, err := a.providers.SetChain(id, ch, link); err != nil {
		return err
	}
	if err := a.applyConfig(); err != nil {
		if before.Chain.LandingFrom != "" {
			_, _ = a.providers.SetChain(id, *before.Chain, "")
		} else {
			_, _ = a.providers.SetChain(id, *before.Chain, string(old))
		}
		_ = a.applyConfig()
		return fmt.Errorf(i18n.T("没有改：内核不接受改过的配置。%w", "Not changed: the core refuses the changed config. %w"), err)
	}
	go a.healthCheck(id)
	return nil
}
