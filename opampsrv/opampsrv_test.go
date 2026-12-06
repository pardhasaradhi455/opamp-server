package opampsrv

import (
	"context"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/pardhasaradhi455/opamp-server/data"
)

// fakeConnection is a types.Connection that does nothing. It must be a
// comparable type because Agents stores connections as map keys.
type fakeConnection struct {
	id int
}

func (fakeConnection) Connection() net.Conn { return nil }

func (fakeConnection) Send(context.Context, *protobufs.ServerToAgent) error { return nil }

func (fakeConnection) Disconnect() error { return nil }

func newTestServer() *Server {
	return &Server{
		agents: &data.AllAgents,
		logger: &Logger{log.New(io.Discard, "", 0)},
	}
}

func TestLoadServerConfig(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "server.yaml")
	err := os.WriteFile(configPath, []byte(`server:
  endpoint: "wss://localhost:4320/v1/opamp"
  ca_cert: "ca.cert.pem"
  server_cert: "server.cert.pem"
  server_key: "server.key.pem"
`), 0o600)
	require.NoError(t, err)

	config, err := loadServerConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "wss://localhost:4320/v1/opamp", config.Server.Endpoint)
	assert.Equal(t, filepath.Join(dir, "ca.cert.pem"), resolveConfigPath(configPath, config.Server.CACert))
}

// The Server must report its capabilities in the first ServerToAgent message
// it sends on a connection, otherwise the Agent cannot know which features it
// may use.
func TestOnMessageReportsServerCapabilities(t *testing.T) {
	srv := newTestServer()
	conn := fakeConnection{id: 1}
	defer srv.agents.RemoveConnection(conn)

	response := srv.onMessage(context.Background(), conn, &protobufs.AgentToServer{
		InstanceUid: []byte("0123456789abcdef"),
		SequenceNum: 1,
	})

	require.NotNil(t, response)
	assert.Equal(t,
		uint64(protobufs.ServerCapabilities_ServerCapabilities_AcceptsStatus|
			protobufs.ServerCapabilities_ServerCapabilities_OffersRemoteConfig|
			protobufs.ServerCapabilities_ServerCapabilities_AcceptsEffectiveConfig|
			protobufs.ServerCapabilities_ServerCapabilities_OffersConnectionSettings|
			protobufs.ServerCapabilities_ServerCapabilities_AcceptsConnectionSettingsRequest),
		response.Capabilities)
}
