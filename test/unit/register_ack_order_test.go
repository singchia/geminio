package unit

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/singchia/geminio"
	"github.com/singchia/geminio/client"
	"github.com/singchia/geminio/delegate"
	"github.com/singchia/geminio/server"
)

type blockingRegisterDelegate struct {
	delegate.UnimplementedDelegate
	entered chan struct{}
	release chan struct{}
}

func (d *blockingRegisterDelegate) GetClientID(wantedID uint64, meta []byte) (uint64, error) {
	return wantedID, nil
}

func (d *blockingRegisterDelegate) RemoteRegistration(method string, clientID uint64, streamID uint64) {
	close(d.entered)
	<-d.release
}

func TestRegisterAckAfterRemoteRegistration(t *testing.T) {
	sConn, cConn := net.Pipe()
	d := &blockingRegisterDelegate{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	var once sync.Once
	unblock := func() { once.Do(func() { close(d.release) }) }
	defer unblock()

	so := server.NewEndOptions()
	so.SetDelegate(d)

	type result struct {
		end geminio.End
		err error
	}
	srvCh := make(chan result, 1)
	go func() {
		end, err := server.NewEndWithConn(sConn, so)
		srvCh <- result{end, err}
	}()

	cEnd, err := client.NewEndWithConn(cConn)
	if err != nil {
		t.Fatalf("client.NewEndWithConn: %v", err)
	}
	defer cEnd.Close()
	res := <-srvCh
	if res.err != nil {
		t.Fatalf("server.NewEndWithConn: %v", res.err)
	}
	sEnd := res.end
	defer sEnd.Close()

	regCh := make(chan error, 1)
	go func() {
		regCh <- cEnd.Register(context.Background(), "echo", func(context.Context, geminio.Request, geminio.Response) {})
	}()

	select {
	case <-d.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("RemoteRegistration callback was not called")
	}

	select {
	case err := <-regCh:
		t.Fatalf("Register returned (%v) before RemoteRegistration returned", err)
	case <-time.After(150 * time.Millisecond):
	}

	unblock()
	select {
	case err := <-regCh:
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Register did not return after RemoteRegistration returned")
	}
}
