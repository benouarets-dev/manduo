package httpapi

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/benouarets-dev/manduo/api/gen/printgateway/v1"
	"github.com/benouarets-dev/manduo/api/internal/printing"
)

// gatewayService ist der gRPC-Transport (service Gateway im Vertrag); die Sitzung ist dieselbe
// wie beim WebSocket.
type gatewayService struct {
	pb.UnimplementedGatewayServer
	s *server
}

func (s *server) printGatewayGRPC() *grpc.Server {
	g := grpc.NewServer(grpc.MaxRecvMsgSize(1 << 20))
	pb.RegisterGatewayServer(g, gatewayService{s: s})
	return g
}

func (g gatewayService) Connect(stream grpc.BidiStreamingServer[pb.GatewayMessage, pb.ServerMessage]) error {
	md, _ := metadata.FromIncomingContext(stream.Context())
	var token string
	if values := md.Get("authorization"); len(values) > 0 {
		token = bearerToken(values[0])
	}
	tenant, gateway, err := printing.AuthenticateGateway(stream.Context(), g.s.pool, token)
	if err != nil {
		return status.Error(codes.Unauthenticated, "gateway_unauthorized")
	}
	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()

	incoming := make(chan gatewayMessage)
	readErr := make(chan error, 1)
	go func() {
		for {
			m, err := stream.Recv()
			if err != nil {
				readErr <- err
				return
			}
			select {
			case incoming <- fromProto(m):
			case <-ctx.Done():
				return
			}
		}
	}()
	err = g.s.runGatewaySession(ctx, token, tenant, gateway, incoming, readErr, func(m serverMessage) error {
		return stream.Send(toProto(m))
	})
	switch {
	case errors.Is(err, errHeartbeatMissing):
		return status.Error(codes.DeadlineExceeded, "heartbeat missing")
	case errors.Is(err, printing.ErrGatewayAuth):
		return status.Error(codes.Unauthenticated, "gateway revoked")
	case err != nil:
		return status.Error(codes.Internal, "server error")
	}
	return nil
}

func printersFromProto(list []*pb.Printer) []printing.GatewayPrinter {
	out := make([]printing.GatewayPrinter, 0, len(list))
	for _, p := range list {
		out = append(out, printing.GatewayPrinter{
			ID: p.GetId(), Name: p.GetName(), URI: p.GetUri(), Color: p.GetColor(), Duplex: p.GetDuplex(),
			State: p.GetState().String(), StateMessage: p.GetStateMessage(), Supplies: p.GetSupplies(),
		})
	}
	return out
}

// fromProto übersetzt eine gRPC-Nachricht in dieselbe Form wie Protobuf-JSON beim WebSocket.
func fromProto(m *pb.GatewayMessage) gatewayMessage {
	var out gatewayMessage
	switch p := m.GetPayload().(type) {
	case *pb.GatewayMessage_Hello:
		out.Hello = &gatewayHello{
			Version: p.Hello.GetVersion(), Hostname: p.Hello.GetHostname(), Printers: printersFromProto(p.Hello.GetPrinters()),
			ActiveJobIDs: p.Hello.GetActiveJobIds(), MaxParallelJobs: p.Hello.GetMaxParallelJobs(), Capabilities: p.Hello.GetCapabilities(),
		}
	case *pb.GatewayMessage_Heartbeat:
		out.Heartbeat = &struct {
			Printers []printing.GatewayPrinter `json:"printers"`
		}{printersFromProto(p.Heartbeat.GetPrinters())}
	case *pb.GatewayMessage_JobUpdate:
		out.JobUpdate = &struct {
			JobID        string `json:"jobId"`
			State        string `json:"state"`
			PagesPrinted int32  `json:"pagesPrinted"`
			Message      string `json:"message"`
		}{p.JobUpdate.GetJobId(), p.JobUpdate.GetState().String(), p.JobUpdate.GetPagesPrinted(), p.JobUpdate.GetMessage()}
	}
	return out
}

func toProto(m serverMessage) *pb.ServerMessage {
	switch {
	case m.Welcome != nil:
		return &pb.ServerMessage{Payload: &pb.ServerMessage_Welcome{Welcome: &pb.Welcome{
			GatewayId: m.Welcome.GatewayID, TenantId: m.Welcome.TenantID, HeartbeatSeconds: m.Welcome.HeartbeatSeconds,
		}}}
	case m.AssignJob != nil:
		a := m.AssignJob
		return &pb.ServerMessage{Payload: &pb.ServerMessage_AssignJob{AssignJob: &pb.AssignJob{
			JobId: a.JobID, PrinterId: a.PrinterID, FileUrl: a.FileURL, Sha256: a.SHA256, Pages: a.Pages,
			Color: a.Color, Duplex: a.Duplex, Copies: a.Copies, Title: a.Title,
		}}}
	case m.CancelJob != nil:
		return &pb.ServerMessage{Payload: &pb.ServerMessage_CancelJob{CancelJob: &pb.CancelJob{JobId: m.CancelJob.JobID}}}
	case m.DashboardAccess != nil:
		keys := make([]*pb.TotpKey, 0, len(m.DashboardAccess.Keys))
		for _, k := range m.DashboardAccess.Keys {
			keys = append(keys, &pb.TotpKey{Id: k.ID, Label: k.Label, Secret: k.Secret, Digits: k.Digits, PeriodSeconds: k.PeriodSeconds, Algorithm: k.Algorithm})
		}
		return &pb.ServerMessage{Payload: &pb.ServerMessage_DashboardAccess{DashboardAccess: &pb.DashboardAccess{Keys: keys}}}
	case m.Error != nil:
		return &pb.ServerMessage{Payload: &pb.ServerMessage_Error{Error: &pb.Error{Code: m.Error.Code, Message: m.Error.Message}}}
	}
	return &pb.ServerMessage{}
}
