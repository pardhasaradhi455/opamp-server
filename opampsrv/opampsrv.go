package opampsrv

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"

	"github.com/oklog/ulid/v2"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/open-telemetry/opamp-go/server"
	"github.com/open-telemetry/opamp-go/server/types"
	"github.com/pardhasaradhi455/opamp-server/certs"
	"github.com/pardhasaradhi455/opamp-server/data"
)

type Server struct {
	opampSrv server.OpAMPServer
	agents   *data.Agents
	logger   *Logger
	metrics  *metricsTracker
}

func NewServer(agents *data.Agents, emitMetrics bool) *Server {
	logger := &Logger{
		log.New(
			log.Default().Writer(),
			"[OPAMP] ",
			log.Default().Flags()|log.Lmsgprefix|log.Lmicroseconds,
		),
	}

	metrics, err := NewMetricsTracker(emitMetrics)
	if err != nil {
		panic(err)
	}

	srv := &Server{
		agents:  agents,
		logger:  logger,
		metrics: metrics,
	}

	srv.opampSrv = server.New(logger)

	return srv
}

func (srv *Server) Start() {
	const configPath = "server.yaml"

	config, err := loadServerConfig(configPath)
	if err != nil {
		srv.logger.Errorf(context.Background(), "Cannot load server configuration: %v", err)
		os.Exit(1)
	}

	endpoint, err := url.Parse(config.Server.Endpoint)
	if err != nil {
		srv.logger.Errorf(context.Background(), "Invalid server.endpoint %q: %v", config.Server.Endpoint, err)
		os.Exit(1)
	}
	if endpoint.Scheme != "wss" && endpoint.Scheme != "https" {
		srv.logger.Errorf(context.Background(), "server.endpoint must use wss:// or https://")
		os.Exit(1)
	}

	port := endpoint.Port()
	if port == "" {
		srv.logger.Errorf(context.Background(), "server.endpoint must include a port")
		os.Exit(1)
	}
	listenEndpoint := "0.0.0.0:" + port
	listenPath := endpoint.EscapedPath()
	if listenPath == "" {
		listenPath = "/v1/opamp"
	}

	tlsConfig, err := certs.CreateServerTLSConfigFromFiles(
		resolveConfigPath(configPath, config.Server.CACert),
		resolveConfigPath(configPath, config.Server.ServerCert),
		resolveConfigPath(configPath, config.Server.ServerKey),
	)
	if err != nil {
		srv.logger.Errorf(context.Background(), "Cannot configure mTLS: %v", err)
		os.Exit(1)
	}

	settings := server.StartSettings{
		Settings: server.Settings{
			Callbacks: types.Callbacks{
				OnConnecting: func(request *http.Request) types.ConnectionResponse {
					return types.ConnectionResponse{
						Accept: true,
						ConnectionCallbacks: types.ConnectionCallbacks{
							OnConnected:       func(ctx context.Context, _ types.Connection) { srv.metrics.OnConnected(ctx) },
							OnMessage:         srv.onMessage,
							OnConnectionClose: srv.onDisconnect,
							OnReadMessageError: func(_ types.Connection, _ int, _ []byte, _ error) {
								srv.metrics.OnReadMessageError(context.Background())
							},
							OnMessageResponseError: func(_ types.Connection, _ *protobufs.ServerToAgent, _ error) {
								srv.metrics.OnMessageResponseError(context.Background())
							},
						},
					}
				},
			},
		},
		ListenEndpoint: listenEndpoint,
		ListenPath:     listenPath,
		TLSConfig:      tlsConfig,
		HTTPMiddleware: otelhttp.NewMiddleware("/v1/opamp"),
	}

	if err := srv.opampSrv.Start(settings); err != nil {
		srv.logger.Errorf(context.Background(), "OpAMP server start fail: %v", err.Error())
		os.Exit(1)
	}

	srv.logger.Debugf(context.Background(), "OpAMP server started with mTLS, listening at %s%s", listenEndpoint, listenPath)
}

func (srv *Server) Stop() {
	srv.opampSrv.Stop(context.Background())
}

func (srv *Server) onDisconnect(conn types.Connection) {
	srv.metrics.OnDisconnect(context.Background())
	srv.agents.RemoveConnection(conn)
}

// serverCapabilities is the set of OpAMP capabilities this example Server
// implements. It must be reported in the first ServerToAgent on a connection.
const serverCapabilities = uint64(protobufs.ServerCapabilities_ServerCapabilities_AcceptsStatus |
	protobufs.ServerCapabilities_ServerCapabilities_OffersRemoteConfig |
	protobufs.ServerCapabilities_ServerCapabilities_AcceptsEffectiveConfig |
	protobufs.ServerCapabilities_ServerCapabilities_OffersConnectionSettings |
	protobufs.ServerCapabilities_ServerCapabilities_AcceptsConnectionSettingsRequest)

func (srv *Server) onMessage(ctx context.Context, conn types.Connection, msg *protobufs.AgentToServer) *protobufs.ServerToAgent {
	// Start building the response.
	response := &protobufs.ServerToAgent{Capabilities: serverCapabilities}

	var instanceId data.InstanceId
	if len(msg.InstanceUid) == 26 {
		// This is an old-style ULID.
		u, err := ulid.Parse(string(msg.InstanceUid))
		if err != nil {
			srv.logger.Errorf(ctx, "Cannot parse ULID %s: %v", string(msg.InstanceUid), err)
			return response
		}
		instanceId = data.InstanceId(u.Bytes())
	} else if len(msg.InstanceUid) == 16 {
		// This is a 16 byte, new style UID.
		instanceId = data.InstanceId(msg.InstanceUid)
	} else {
		srv.logger.Errorf(ctx, "Invalid length of msg.InstanceUid")
		return response
	}

	srv.logger.Debugf(ctx, "AgentToServer: InstanceUid=%x", instanceId)

	agent := srv.agents.FindOrCreateAgent(instanceId, conn)

	// Process the status report and continue building the response.
	agent.UpdateStatus(msg, response)

	// Send the response back to the Agent.
	srv.logger.Debugf(ctx, "ServerToAgent: InstanceUid=%x", instanceId)
	return response
}