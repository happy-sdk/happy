// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package engine

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/happy-sdk/happy/pkg/networking/address"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

// linkDependencies resolves what the registered services depend on, and refuses
// a dependency nobody registered and a cycle.
func (e *Engine) linkDependencies(sess *session.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	hostaddr, err := address.Parse(sess.Get("app.address").String())
	if err != nil {
		return fmt.Errorf("%w: %s", Error, err.Error())
	}

	dependencies := make(map[string][]string)
	dependents := make(map[string][]string)
	for addr, svcc := range e.registry {
		for _, name := range svcc.Dependencies() {
			needed := name
			if _, ok := e.registry[needed]; !ok {
				resolved, err := hostaddr.ResolveService(name)
				if err != nil {
					return fmt.Errorf("%w: %s depends on %q: %s", Error, addr, name, err.Error())
				}
				needed = resolved.String()
			}
			if _, ok := e.registry[needed]; !ok {
				return fmt.Errorf("%w: %s depends on %q, which is not registered", Error, addr, name)
			}
			if slices.Contains(dependencies[addr], needed) {
				continue
			}
			dependencies[addr] = append(dependencies[addr], needed)
			dependents[needed] = append(dependents[needed], addr)
		}
	}

	// depth first: meeting a service that is still being visited is a cycle
	const visiting, visited = 1, 2
	state := make(map[string]int)
	var visit func(addr string, path []string) error
	visit = func(addr string, path []string) error {
		path = append(path, addr)
		switch state[addr] {
		case visiting:
			return fmt.Errorf("%w: services depend on each other: %s", Error, strings.Join(path, " -> "))
		case visited:
			return nil
		}
		state[addr] = visiting
		for _, needed := range dependencies[addr] {
			if err := visit(needed, path); err != nil {
				return err
			}
		}
		state[addr] = visited
		return nil
	}
	for addr := range dependencies {
		if err := visit(addr, nil); err != nil {
			return err
		}
	}

	for addr, needed := range dependencies {
		service.SetDependencies(e.registry[addr].Info(), needed)
	}
	e.dependencies, e.dependents = dependencies, dependents
	return nil
}

// startDependencies starts what the service needs and is not running yet, side
// by side.
func (e *Engine) startDependencies(sess *session.Context, svcurl string) error {
	var wg sync.WaitGroup
	for _, needed := range e.dependencies[svcurl] {
		wg.Go(func() { e.serviceStart(sess, needed) })
	}
	wg.Wait()
	for _, needed := range e.dependencies[svcurl] {
		e.mu.RLock()
		svcc := e.registry[needed]
		e.mu.RUnlock()
		if !svcc.Info().Running() {
			return fmt.Errorf("%w: needs %s, which did not start", Error, needed)
		}
	}
	return nil
}

// serviceStopRequested stops a service somebody asked to stop: what depends on
// it is stopped first. It is not restarted.
func (e *Engine) serviceStopRequested(sess *session.Context, svcurl string) {
	for _, dependent := range e.dependents[svcurl] {
		e.mu.RLock()
		svcc := e.registry[dependent]
		e.mu.RUnlock()
		if svcc.Info().Running() {
			e.serviceStopRequested(sess, dependent)
		}
	}
	e.serviceStop(sess, svcurl, ErrServiceTerminated)
}
