package router

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"syscall"
	"time"
)

const ethernetHeaderLen = 14

// RouteEntry represents a parsed routing rule.
type RouteEntry struct {
	Network      *net.IPNet
	OutInterface string
	Gateway      net.IP
}

// Endpoint holds the socket and interface metadata.
type Endpoint struct {
	iface net.Interface
	fd    int
}

// Router consumes packets from every interface and forwards them according to routes.
type Router struct {
	endpoints map[string]*Endpoint
	routes    []RouteEntry
	mu        sync.RWMutex
}

// New builds a router using the provided interfaces and routing table.
func New(ifaces []net.Interface, routes []RouteEntry) (*Router, error) {
	endpoints := make(map[string]*Endpoint)
	for _, iface := range ifaces {
		ep, err := openEndpoint(iface)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", iface.Name, err)
		}
		endpoints[iface.Name] = ep
	}

	for _, route := range routes {
		if _, ok := endpoints[route.OutInterface]; !ok {
			for _, ep := range endpoints {
				_ = syscall.Close(ep.fd)
			}
			return nil, fmt.Errorf("route refers to unknown interface %s", route.OutInterface)
		}
	}

	return &Router{endpoints: endpoints, routes: routes}, nil
}

// Run starts packet capture on all interfaces and blocks until ctx is cancelled.
func (r *Router) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	errorsCh := make(chan error, len(r.endpoints))

	for name, ep := range r.endpoints {
		wg.Add(1)
		go func(name string, ep *Endpoint) {
			defer wg.Done()
			if err := r.readLoop(ctx, name, ep); err != nil && !errors.Is(err, context.Canceled) {
				errorsCh <- err
				cancel()
			}
		}(name, ep)
	}

	select {
	case <-ctx.Done():
	case err := <-errorsCh:
		cancel()
		wg.Wait()
		return err
	}

	wg.Wait()
	return nil
}

func (r *Router) readLoop(ctx context.Context, ifaceName string, ep *Endpoint) error {
	buf := make([]byte, 65535)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		n, _, err := syscall.Recvfrom(ep.fd, buf, 0)
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return fmt.Errorf("recvfrom %s: %w", ifaceName, err)
		}
		packet := buf[:n]
		if err := r.handlePacket(packet, ifaceName); err != nil {
			log.Printf("drop packet on %s: %v", ifaceName, err)
		}
	}
}

func (r *Router) handlePacket(packet []byte, inIface string) error {
	if len(packet) < ethernetHeaderLen+20 { // minimum IPv4 header size
		return errors.New("packet too short")
	}

	ipHeaderStart := ethernetHeaderLen
	version := packet[ipHeaderStart] >> 4
	if version != 4 {
		return errors.New("unsupported protocol")
	}

	dest := net.IPv4(packet[ipHeaderStart+16], packet[ipHeaderStart+17], packet[ipHeaderStart+18], packet[ipHeaderStart+19])
	route := r.lookup(dest)
	if route == nil {
		return fmt.Errorf("no route for %s", dest)
	}

	if route.OutInterface == inIface {
		return errors.New("already on target interface")
	}

	return r.forward(packet, route.OutInterface)
}

func (r *Router) lookup(dest net.IP) *RouteEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := range r.routes {
		if r.routes[i].Network.Contains(dest) {
			return &r.routes[i]
		}
	}
	return nil
}

func (r *Router) forward(packet []byte, outIface string) error {
	r.mu.RLock()
	ep, ok := r.endpoints[outIface]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("unknown interface %s", outIface)
	}

	addr := &syscall.SockaddrLinklayer{Ifindex: ep.iface.Index, Protocol: htons(syscall.ETH_P_ALL)}
	if err := syscall.Sendto(ep.fd, packet, 0, addr); err != nil {
		return fmt.Errorf("sendto %s: %w", outIface, err)
	}

	return nil
}

func openEndpoint(iface net.Interface) (*Endpoint, error) {
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW, int(htons(syscall.ETH_P_ALL)))
	if err != nil {
		return nil, fmt.Errorf("create raw socket: %w", err)
	}

	if err := syscall.Bind(fd, &syscall.SockaddrLinklayer{Ifindex: iface.Index, Protocol: htons(syscall.ETH_P_ALL)}); err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("bind socket: %w", err)
	}

	// Set a small timeout to allow context cancellation to be observed.
	tv := syscall.NsecToTimeval(int64(500 * time.Millisecond))
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv); err != nil {
		log.Printf("warn: unable to set timeout on %s: %v", iface.Name, err)
	}

	return &Endpoint{iface: iface, fd: fd}, nil
}

// Close closes all sockets.
func (r *Router) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var firstErr error
	for name, ep := range r.endpoints {
		if err := syscall.Close(ep.fd); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("close %s: %w", name, err)
		}
	}
	return firstErr
}

func htons(i uint16) uint16 {
	return (i<<8)&0xff00 | i>>8
}
