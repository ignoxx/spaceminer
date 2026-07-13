//go:build windows

package steamclient

import (
	"context"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

const maxTicketBytes = 2560

type TicketSource struct {
	dll      *syscall.LazyDLL
	get      *syscall.LazyProc
	shutdown *syscall.LazyProc
}

func NewTicketSource() (*TicketSource, error) {
	dll := syscall.NewLazyDLL("spaceminer_steam_bridge.dll")
	init := dll.NewProc("SpaceminerSteamInit")
	if err := dll.Load(); err != nil {
		return nil, fmt.Errorf("load spaceminer_steam_bridge.dll: %w", err)
	}
	result, _, _ := init.Call()
	if result != 0 {
		return nil, fmt.Errorf("initialize Steamworks: bridge status %d (launch the client through Steam)", result)
	}
	return &TicketSource{dll: dll, get: dll.NewProc("SpaceminerSteamGetWebAPITicket"), shutdown: dll.NewProc("SpaceminerSteamShutdown")}, nil
}

func (s *TicketSource) WebAPIAuthTicket(ctx context.Context, identity string) ([]byte, error) {
	identityBytes, err := syscall.BytePtrFromString(identity)
	if err != nil {
		return nil, fmt.Errorf("Steam Web API identity: %w", err)
	}
	deadline, ok := ctx.Deadline()
	timeout := 20 * time.Second
	if ok {
		timeout = time.Until(deadline)
	}
	if timeout <= 0 {
		return nil, ctx.Err()
	}
	buffer := make([]byte, maxTicketBytes)
	var length uint32
	status, _, _ := s.get.Call(
		uintptr(unsafe.Pointer(identityBytes)),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
		uintptr(unsafe.Pointer(&length)),
		uintptr(timeout.Milliseconds()),
	)
	if status != 0 {
		return nil, fmt.Errorf("obtain Steam Web API ticket: bridge status %d", status)
	}
	if length == 0 || length > uint32(len(buffer)) {
		return nil, fmt.Errorf("Steam bridge returned invalid ticket length %d", length)
	}
	return append([]byte(nil), buffer[:length]...), nil
}

func (s *TicketSource) Close() error {
	if s != nil && s.shutdown != nil {
		s.shutdown.Call()
	}
	return nil
}
