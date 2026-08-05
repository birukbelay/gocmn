package socket_io

import (
	"sync"

	"github.com/zishang520/engine.io/types"

	"github.com/zishang520/socket.io/socket"
)

type SockUser struct {
	UserID   string
	SocketID socket.SocketId
}
type SocketRoom string

func (r SocketRoom) S() string {
	return string(r)
}

// SocketIOService wraps the Socket.IO server for easy use in application services
type SocketIOService struct {
	server         *socket.Server
	userSockets    map[string]socket.SocketId // userID -> socketID @depricated, not much useful
	userSocketPtrs map[string]*socket.Socket  // userID -> socket
	//
	socketUserID   map[socket.SocketId]string // socketId -> userID

	// Namespace tracking for companies
	namespaceUsers      map[string]map[string]socket.SocketId // companyID -> userID -> socketID
	namespaceSocketPtrs map[string]map[string]*socket.Socket  // companyID -> userID -> socket

	mutex sync.RWMutex
}

func DefaultSocketIoService() *SocketIOService {
	socketServer := socket.NewServer(nil, nil)
	return NewNamespaceService(socketServer)
}

func NewPollingSocketIoService() *SocketIOService {
	set := types.NewSet[string]()
	set.Add("polling")
	m := socket.DefaultServerOptions()
	m.SetTransports(set)
	socketServer := socket.NewServer(nil, m)
	return NewNamespaceService(socketServer)
}

// NewNamespaceService creates a new Socket.IO service wrapper with namespace support
func NewNamespaceService(server *socket.Server) *SocketIOService {
	return &SocketIOService{
		server: server,
		// [user_id] -> socket_id
		userSockets: make(map[string]socket.SocketId),
		// [user_id] -> *socket
		userSocketPtrs: make(map[string]*socket.Socket),
		// [socketId] -> userID
		socketUserID: make(map[socket.SocketId]string),
		// [namespace_id] -> [user_id] -> socket_id
		namespaceUsers: make(map[string]map[string]socket.SocketId),
		// [namespace_id] -> [user_id] -> *socket
		namespaceSocketPtrs: make(map[string]map[string]*socket.Socket),
	}
}
