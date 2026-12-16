package behavior

import (
	"context"
	"encoding/binary"
	"github.com/TarsCloud/TarsGo/tars/protocol/codec"
	"github.com/TarsCloud/TarsGo/tars/protocol/res/requestf"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/TarsCloud/TarsGo/tars/protocol/res/basef"
	v1 "tars-interop-go/gen/interoptest"
)

// Separate real server frames by request ID, then interleave notifications with
// deliberately reversed replies. A slow server may queue notices after replies.
func TestPushMixed(t *testing.T) {
	targets := strings.Fields(os.Getenv("RPC_TARGETS"))
	if len(targets) == 0 {
		t.Skip("run via build.sh test-interop --push")
	}
	for _, item := range targets {
		name, port, ok := strings.Cut(item, "=")
		if !ok {
			t.Fatal(item)
		}
		t.Run(name, func(t *testing.T) {
			r := connect(t, os.Getenv("RPC_HOST"), port)
			const burst = 32
			notices := make(chan *v1.PushNotice, burst+1)
			r.proxy.TarsSetPushCallback(v1.NewPushNoticePushCallback(func(msg *v1.PushNotice, err error) {
				select {
				case notices <- msg:
				default:
				}
			}))
			r.recoverCall(7)
			var calls [burst]<-chan result
			for i := range calls {
				calls[i] = r.callText(context.Background(), int32(1000+i), "interop-push-probe")
			}
			var ids [burst]int32
			for i := range calls {
				req, data := r.request(basef.TARSNORMAL, "echoScalars")
				ids[i] = req.IRequestId
				send(t, r.server, data)
			}
			replies := map[int32][]byte{}
			var pushes [][]byte
			for i := 0; i < burst*2; i++ {
				data := frame(t, r.server)
				res := response(t, data)
				if res.IRet != 0 {
					t.Fatalf("server error: %d %s", res.IRet, res.SResultDesc)
				}
				if res.IRequestId == 0 {
					pushes = append(pushes, data)
				} else {
					if replies[res.IRequestId] != nil {
						t.Fatalf("duplicate reply %d", res.IRequestId)
					}
					replies[res.IRequestId] = data
				}
			}
			if len(pushes) != burst {
				t.Fatalf("got %d pushes", len(pushes))
			}
			for i, id := range ids {
				if replies[id] == nil {
					t.Fatalf("missing response %d", id)
				}
				send(t, r.client, append(pushes[i], replies[ids[burst-i-1]]...))
			}
			seen := map[int32]bool{}
			for i, c := range calls {
				res := receive(t, c)
				must(t, res.err)
				if res.code != int32(1000+i) || res.out.IVal != res.code+1 || res.out.StrVal != "echo:interop-push-probe" {
					t.Fatalf("wrong reply %d: %+v", i, res)
				}
				select {
				case notice := <-notices:
					if notice == nil || notice.Text != "push" || notice.Seq < 1000 || notice.Seq >= 1000+burst || seen[notice.Seq] {
						t.Fatalf("bad push %+v", notice)
					}
					seen[notice.Seq] = true
				case <-time.After(3 * time.Second):
					t.Fatal("missing notification")
				}
			}
			// A heartbeat must remain a normal RPC. A control frame must not
			// reach the subscriber. Re-register the business request on a new TCP session.
			ping := make(chan result, 1)
			go func() { ping <- result{err: r.proxy.TarsPing()} }()
			req, data := r.request(basef.TARSNORMAL, "tars_ping")
			send(t, r.server, data)
			pong := frame(t, r.server)
			if res := response(t, pong); res.IRet != 0 || res.IRequestId != req.IRequestId {
				t.Fatal("bad ping reply")
			}
			send(t, r.client, pong)
			must(t, receive(t, ping).err)

			reconnect := requestf.ResponsePacket{IVersion: basef.TARSVERSION, SResultDesc: "_reconnect_"}
			b := codec.NewBuffer()
			must(t, reconnect.WriteTo(b))
			packet := append(make([]byte, 4), b.ToBytes()...)
			binary.BigEndian.PutUint32(packet, uint32(len(packet)))
			send(t, r.client, packet)
			must(t, r.client.SetReadDeadline(time.Now().Add(3*time.Second)))
			if n, err := r.client.Read(make([]byte, 1)); n != 0 || err != io.EOF {
				t.Fatalf("expected graceful disconnect: %v", err)
			}
			must(t, r.server.Close())
			r.client = nil
			peer, err := net.DialTimeout("tcp", net.JoinHostPort(os.Getenv("RPC_HOST"), port), 3*time.Second)
			must(t, err)
			t.Cleanup(func() { peer.Close() })
			r.server = peer
			must(t, r.listener.SetDeadline(time.Now().Add(4*time.Second)))
			next := r.callText(context.Background(), 99, "interop-push-probe")
			req, data = r.request(basef.TARSNORMAL, "echoScalars")
			send(t, r.server, data)
			for i := 0; i < 2; i++ {
				packet = frame(t, r.server)
				res := response(t, packet)
				if res.IRet != 0 || (res.IRequestId != 0 && res.IRequestId != req.IRequestId) {
					t.Fatal("bad reply on new connection")
				}
				send(t, r.client, packet)
			}
			if got := receive(t, next); got.err != nil || got.code != 99 {
				t.Fatalf("new connection: %+v", got)
			}
			select {
			case msg := <-notices:
				if msg == nil || msg.Seq != 99 || msg.Text != "push" {
					t.Fatalf("bad resubscription: %+v", msg)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("push missing after reconnect")
			}
			// An idle notification after unsubscribe must not reach the old listener.
			r.proxy.TarsSetPushCallback(nil)
			send(t, r.client, pushes[0])
			r.recoverCall(8)
			select {
			case extra := <-notices:
				t.Fatalf("extra notification %+v", extra)
			case <-time.After(50 * time.Millisecond):
			}
		})
	}
}
