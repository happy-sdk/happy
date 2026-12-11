// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package service

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/happy-sdk/happy/pkg/networking/address"
)

type Info struct {
	mu            sync.RWMutex
	name          string
	slug          string
	addr          *address.Address
	running       bool
	starting      bool
	errs          map[time.Time]error
	startedAt     time.Time
	stoppedAt     time.Time
	loaderTimeout time.Duration
	dependencies  []string
}

func NewInfo(slug, name string, addr *address.Address, loaderTimeout time.Duration) *Info {
	return &Info{
		slug:          slug,
		name:          name,
		addr:          addr,
		loaderTimeout: loaderTimeout,
	}
}

func (s *Info) Valid() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.name != "" && s.addr != nil
}

func (s *Info) Running() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// Starting reports whether the start action is running. A service is Running
// only once it has started successfully.
func (s *Info) Starting() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.starting
}

func (s *Info) Name() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.name
}

func (s *Info) Slug() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.slug
}

func (s *Info) StartedAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.startedAt
}

func (s *Info) StoppedAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.stoppedAt
}

func (s *Info) Addr() *address.Address {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.addr
}

func (s *Info) Failed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.errs) > 0
}

func (s *Info) Errs() map[time.Time]error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.errs == nil {
		return nil
	}
	errsCopy := make(map[time.Time]error, len(s.errs))
	maps.Copy(errsCopy, s.errs)
	return errsCopy
}

func (s *Info) LoaderTimeout() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loaderTimeout
}

// Dependencies are the addresses of the services this one depends on, known
// once the engine has started.
func (s *Info) Dependencies() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.dependencies)
}

// SetDependencies is for the engine, which resolves what a service declared.
func SetDependencies(s *Info, addrs []string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dependencies = slices.Clone(addrs)
}

func (s *Info) markStarting() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting = true
}

func (s *Info) started() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting = false
	s.running = true
	s.startedAt = time.Now().UTC()
}

func (s *Info) stopped() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting = false
	s.running = false
	s.stoppedAt = time.Now().UTC()
}

func (s *Info) addErr(err error) {
	if err == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.errs == nil {
		s.errs = make(map[time.Time]error)
	}
	s.errs[time.Now().UTC()] = err
}

func AddError(s *Info, err error) {
	if s == nil {
		return
	}
	s.addErr(err)
}

// MarkStarting records that the start action began; MarkStarted follows when
// it succeeded, MarkStopped when it failed.
func MarkStarting(s *Info) {
	if s == nil {
		return
	}
	s.markStarting()
}

func MarkStarted(s *Info) {
	if s == nil {
		return
	}
	s.started()
}

func SetFullStartAddr(s *Info, addr *address.Address) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if addr == nil || s.addr == nil {
		return
	}
	if s.addr.Path() == addr.Path() {
		s.addr = addr
	}
}

func MarkStopped(s *Info) {
	if s == nil {
		return
	}
	s.stopped()
}
