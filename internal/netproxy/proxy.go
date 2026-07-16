// Package netproxy forwards TCP streams without interpreting the WebSocket or
// Protobuf traffic carried by them.
package netproxy

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
)

type Proxy struct {
	Target string
}

func (p Proxy) Serve(ctx context.Context, listener net.Listener) error {
	if p.Target == "" {
		return errors.New("proxy target is required")
	}
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()
	for {
		client, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go p.forward(ctx, client)
	}
}

func (p Proxy) forward(ctx context.Context, client net.Conn) {
	defer client.Close()
	dialer := net.Dialer{}
	upstream, err := dialer.DialContext(ctx, "tcp", p.Target)
	if err != nil {
		return
	}
	defer upstream.Close()

	var wg sync.WaitGroup
	copyStream := func(destination, source net.Conn) {
		defer wg.Done()
		_, _ = io.Copy(destination, source)
		if closer, ok := destination.(interface{ CloseWrite() error }); ok {
			_ = closer.CloseWrite()
		}
	}
	wg.Add(2)
	go copyStream(upstream, client)
	go copyStream(client, upstream)
	wg.Wait()
}
