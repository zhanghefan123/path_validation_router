package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os/signal"
	"syscall"

	"path_validation_router/config"
	"path_validation_router/internal/router"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "router.json", "path to router configuration")
	flag.Parse()

	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	if len(cfg.Routes) == 0 {
		log.Fatalf("no routes configured")
	}

	activeIfaces, err := selectInterfaces(cfg.Interfaces)
	if err != nil {
		log.Fatalf("interfaces: %v", err)
	}

	routes, err := parseRoutes(cfg.Routes)
	if err != nil {
		log.Fatalf("routes: %v", err)
	}

	r, err := router.New(activeIfaces, routes)
	if err != nil {
		log.Fatalf("router: %v", err)
	}
	defer r.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Printf("router started on interfaces: %v", interfaceNames(activeIfaces))
	if err := r.Run(ctx); err != nil && err != context.Canceled {
		log.Fatalf("router stopped: %v", err)
	}
}

func selectInterfaces(names []string) ([]net.Interface, error) {
	var ifaces []net.Interface
	available, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}

	nameSet := make(map[string]struct{})
	for _, name := range names {
		nameSet[name] = struct{}{}
	}

	for _, iface := range available {
		if len(nameSet) > 0 {
			if _, ok := nameSet[iface.Name]; !ok {
				continue
			}
		}
		if (iface.Flags&net.FlagUp) == 0 || (iface.Flags&net.FlagLoopback) != 0 {
			continue
		}
		ifaces = append(ifaces, iface)
	}

	if len(ifaces) == 0 {
		return nil, fmt.Errorf("no suitable interfaces found")
	}
	return ifaces, nil
}

func interfaceNames(ifaces []net.Interface) []string {
	names := make([]string, 0, len(ifaces))
	for _, iface := range ifaces {
		names = append(names, iface.Name)
	}
	return names
}

func parseRoutes(cfgRoutes []config.Route) ([]router.RouteEntry, error) {
	routes := make([]router.RouteEntry, 0, len(cfgRoutes))
	for _, r := range cfgRoutes {
		_, network, err := net.ParseCIDR(r.Network)
		if err != nil {
			return nil, fmt.Errorf("parse network %s: %w", r.Network, err)
		}
		if r.OutInterface == "" {
			return nil, fmt.Errorf("route %s missing out_interface", r.Network)
		}
		var gateway net.IP
		if r.Gateway != "" {
			gateway = net.ParseIP(r.Gateway)
			if gateway == nil {
				return nil, fmt.Errorf("parse gateway %s", r.Gateway)
			}
		}
		routes = append(routes, router.RouteEntry{Network: network, OutInterface: r.OutInterface, Gateway: gateway})
	}
	return routes, nil
}
