package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pb "github.com/benouarets-dev/manduo/api/gen/printgateway/v1"
)

func TestPrintGatewayGRPC(t *testing.T) {
	p, _ := setupPortal(t)
	article := func(number, name string, cents int) string {
		return p.as(201, "POST", "/articles", fmt.Sprintf(`{"number":%q,"name":%q,"unit":"Stk","priceCents":%d,"taxRate":1900}`, number, name, cents))["id"].(string)
	}
	p.as(200, "PUT", "/print/settings", fmt.Sprintf(`{
		"paperGsm": 80, "sheetThicknessUm": 100,
		"inkBwArticleId": %q, "paperArticleId": %q,
		"envelopes": [{"name":"DIN lang mit Fenster","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3,"maxSheets":10,"articleId":%q}]
	}`, article("SW", "Tinte s/w", 5), article("PA", "Papier", 15), article("DL", "Umschlag", 25)))
	p.as(201, "POST", "/customers/"+p.customer+"/print-credit/adjustments", `{"amountCents":1000,"note":"Start"}`)
	jobID := p.put(201, "muster", "/print/jobs", `{"recipient":"Erika Muster\nWeg 2\n57610 Altenkirchen"}`, "a.pdf", testPDF(t, 2, "A4"))["id"].(string)
	code := p.as(201, "POST", "/print/gateways", `{"name":"Büro"}`)["code"].(string)
	_, paired := p.do("POST", "/v1/print-gateway/pair", "", "", fmt.Sprintf(`{"code":%q}`, code))
	token := paired["token"].(string)

	_, srv := newHandlerWithServer(p.app, testAuthenticator{}, testBox(t), slog.New(slog.DiscardHandler), nil, nil)
	g := srv.printGatewayGRPC()
	lis := bufconn.Listen(1 << 20)
	go func() { _ = g.Serve(lis) }()
	defer g.Stop()
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pb.NewGatewayClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Ohne Token: Unauthenticated.
	bad, err := client.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bad.Recv(); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated, got %v", err)
	}

	stream, err := client.Connect(metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token))
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&pb.GatewayMessage{Payload: &pb.GatewayMessage_Hello{Hello: &pb.Hello{
		Version: "0.1.0", Hostname: "pi", MaxParallelJobs: 2, Capabilities: []string{"dashboard_totp"},
		Printers: []*pb.Printer{{Id: "p1", Name: "Brother", State: pb.PrinterState_PRINTER_STATE_IDLE, Supplies: map[string]int32{"black": 50}}},
	}}}); err != nil {
		t.Fatal(err)
	}
	welcome, err := stream.Recv()
	if err != nil || welcome.GetWelcome().GetHeartbeatSeconds() != 30 {
		t.Fatalf("welcome: %v %v", welcome, err)
	}
	// Gateways mit dashboard_totp bekommen nach dem Welcome die (hier leere) Liste der Zugänge.
	if access, err := stream.Recv(); err != nil || access.GetDashboardAccess() == nil || len(access.GetDashboardAccess().GetKeys()) != 0 {
		t.Fatalf("dashboard access: %v %v", access, err)
	}
	assign, err := stream.Recv()
	if err != nil || assign.GetAssignJob().GetJobId() != jobID || assign.GetAssignJob().GetPages() != 3 || len(assign.GetAssignJob().GetSha256()) != 64 {
		t.Fatalf("assignment: %v %v", assign, err)
	}
	if !strings.HasSuffix(assign.GetAssignJob().GetFileUrl(), "/file") {
		t.Fatalf("file url: %v", assign.GetAssignJob())
	}
	if err := stream.Send(&pb.GatewayMessage{Payload: &pb.GatewayMessage_JobUpdate{JobUpdate: &pb.JobUpdate{
		JobId: jobID, State: pb.JobState_JOB_STATE_PRINTED,
	}}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for p.as(200, "GET", "/print/jobs/"+jobID, "")["status"] != "printed" {
		if time.Now().After(deadline) {
			t.Fatal("job not printed via gRPC")
		}
		time.Sleep(50 * time.Millisecond)
	}
	gw := p.as(200, "GET", "/print/gateways", "")["items"].([]any)[0].(map[string]any)
	if gw["online"] != true || gw["hostname"] != "pi" || gw["maxParallelJobs"] != float64(2) || gw["dashboardTotp"] != true {
		t.Fatalf("gateway after gRPC hello: %v", gw)
	}
}
