package behavior

import (
	"context"
	"errors"
	"testing"

	"github.com/TarsCloud/TarsGo/tars/protocol/codec"
	"github.com/TarsCloud/TarsGo/tars/protocol/res/basef"
	"github.com/TarsCloud/TarsGo/tars/protocol/res/requestf"
	"github.com/TarsCloud/TarsGo/tars/util/tools"
	v1 "tars-interop-go/gen/interoptest"
)

type failingService struct {
	v1.ComplexServiceServant
	calls   int
	failure error
}

func (s *failingService) EchoScalars(in, out *v1.LeafDetail) (int32, error) {
	s.calls++
	*out = *in
	return 42, s.failure
}

func TestDispatchErrors(t *testing.T) {
	service := &failingService{failure: errors.New("handler rejected request")}
	dispatcher := v1.NewComplexService()
	dispatch := func(method string, body []byte) error {
		req := requestf.RequestPacket{IVersion: basef.TARSVERSION, SFuncName: method, SBuffer: tools.ByteToInt8(body)}
		var rsp requestf.ResponsePacket
		err := dispatcher.Dispatch(context.Background(), service, &req, &rsp, false)
		if len(rsp.SBuffer) != 0 {
			t.Fatal("failed dispatch encoded a successful result")
		}
		return err
	}
	invalid := codec.NewBuffer()
	must(t, invalid.WriteString("wrong type", 1))
	for _, body := range [][]byte{nil, invalid.ToBytes()} {
		if dispatch("echoScalars", body) == nil || service.calls != 0 {
			t.Fatal("missing or invalid argument reached handler or was accepted")
		}
	}
	var in v1.LeafDetail
	in.ResetDefault()
	valid := codec.NewBuffer()
	must(t, in.WriteBlock(valid, 1))
	if dispatch("renamedEcho", valid.ToBytes()) == nil || service.calls != 0 {
		t.Fatal("unknown method accepted")
	}
	if err := dispatch("echoScalars", valid.ToBytes()); !errors.Is(err, service.failure) || service.calls != 1 {
		t.Fatalf("handler calls=%d error=%v", service.calls, err)
	}
}
