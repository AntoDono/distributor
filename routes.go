package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

type Route struct {
	Port        int    `json:"port"`
	Description string `json:"description"`
}

type RouteStore struct {
	mu       sync.RWMutex
	routes   map[string]Route
	filePath string
}

func NewRouteStore(path string) (*RouteStore, error) {
	s := &RouteStore{
		routes:   make(map[string]Route),
		filePath: path,
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Create empty file
			return s, s.save()
		}
		return nil, err
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.routes); err != nil {
			return nil, fmt.Errorf("invalid routes.json: %w", err)
		}
	}

	return s, nil
}

func (s *RouteStore) save() error {
	data, err := json.MarshalIndent(s.routes, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.filePath, data, 0644)
}

func (s *RouteStore) GetAll() map[string]Route {
	s.mu.RLock()
	defer s.mu.RUnlock()
	copy := make(map[string]Route, len(s.routes))
	for k, v := range s.routes {
		copy[k] = v
	}
	return copy
}

func (s *RouteStore) Get(name string) (Route, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.routes[name]
	return r, ok
}

func (s *RouteStore) Add(name string, route Route) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.routes[name]; exists {
		return fmt.Errorf("route '%s' already exists", name)
	}

	// Check duplicate port
	for n, r := range s.routes {
		if r.Port == route.Port {
			return fmt.Errorf("port %d already used by '%s'", route.Port, n)
		}
	}

	s.routes[name] = route
	return s.save()
}

func (s *RouteStore) Update(name string, route Route) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.routes[name]; !exists {
		return fmt.Errorf("route '%s' not found", name)
	}

	// Check duplicate port (excluding self)
	for n, r := range s.routes {
		if n != name && r.Port == route.Port {
			return fmt.Errorf("port %d already used by '%s'", route.Port, n)
		}
	}

	s.routes[name] = route
	return s.save()
}

func (s *RouteStore) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.routes[name]; !exists {
		return fmt.Errorf("route '%s' not found", name)
	}

	delete(s.routes, name)
	return s.save()
}
