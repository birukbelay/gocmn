package socket_io

import (
	"encoding/json"
	"fmt"

	soc "github.com/zishang520/socket.io/socket"
)

// TrackUserInNamespace maps a userID to their socket ID within a company namespace
func (s *SocketIOService) TrackUserInNamespace(userID string, socketID soc.SocketId, socket *soc.Socket, companyID string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	// Global tracking (existing functionality)
	s.userSockets[userID] = socketID
	s.userSocketPtrs[userID] = socket

	// Namespace-specific tracking
	if s.namespaceUsers[companyID] == nil {
		s.namespaceUsers[companyID] = make(map[string]soc.SocketId)
		s.namespaceSocketPtrs[companyID] = make(map[string]*soc.Socket)
	}
	s.namespaceUsers[companyID][userID] = socketID
	s.namespaceSocketPtrs[companyID][userID] = socket
}

// UntrackUserFromNamespace removes a user from a specific company namespace
func (s *SocketIOService) UntrackUserFromNamespace(userID string, companyID string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	// Remove from global tracking
	delete(s.userSockets, userID)
	delete(s.userSocketPtrs, userID)

	// Remove from namespace tracking
	if s.namespaceUsers[companyID] != nil {
		delete(s.namespaceUsers[companyID], userID)
		delete(s.namespaceSocketPtrs[companyID], userID)

		// Clean up empty company maps
		if len(s.namespaceUsers[companyID]) == 0 {
			delete(s.namespaceUsers, companyID)
			delete(s.namespaceSocketPtrs, companyID)
		}
	}
}

// EmitToNameSpace sends an event to all users in a company namespace
func (s *SocketIOService) EmitToNameSpace(nameSpaceId, event string, data interface{}) error {
	namespace := fmt.Sprintf("/namespace-%s", nameSpaceId)

	jsonData, err := json.Marshal(map[string]interface{}{
		"event": event,
		"data":  data,
	})
	if err != nil {
		return err
	}

	// Emit to entire namespace
	s.server.Of(namespace, nil).Emit(event, string(jsonData))
	return nil
}

// EmitToNamespaceRoom sends an event to a specific room within a company namespace
func (s *SocketIOService) EmitToNamespaceRoom(nameSpaceId, roomName, event string, data interface{}) error {
	namespace := fmt.Sprintf("/namespace-%s", nameSpaceId)

	jsonData, err := json.Marshal(map[string]interface{}{
		"event": event,
		"data":  data,
	})
	if err != nil {
		return err
	}

	// Emit to room within namespace
	s.server.Of(namespace, nil).To(soc.Room(roomName)).Emit(event, string(jsonData))
	return nil
}

// EmitToUserInNamespace sends an event to a specific user within a company
func (s *SocketIOService) EmitToUserInNamespace(userID, namespaceId, event string, data interface{}) error {
	s.mutex.RLock()
	namespaceUsers := s.namespaceUsers[namespaceId]
	s.mutex.RUnlock()

	if namespaceUsers == nil {
		return fmt.Errorf("namespace %s not found", namespaceId)
	}

	socketID, exists := namespaceUsers[userID]
	if !exists {
		return fmt.Errorf("user %s not found in namespace %s", userID, namespaceId)
	}

	namespace := fmt.Sprintf("/namespace-%s", namespaceId)

	jsonData, err := json.Marshal(map[string]interface{}{
		"event": event,
		"data":  data,
	})
	if err != nil {
		return err
	}

	// Emit to specific socket in namespace
	s.server.Of(namespace, nil).To(soc.Room(socketID)).Emit(event, string(jsonData))
	return nil
}

// JoinNamespaceRoom adds a user to a room within their company namespace
func (s *SocketIOService) JoinNamespaceRoom(userID, companyID, roomName string) error {
	s.mutex.RLock()
	namespaceSocketPtrs := s.namespaceSocketPtrs[companyID]
	s.mutex.RUnlock()

	if namespaceSocketPtrs == nil {
		return fmt.Errorf("namespace %s not found", companyID)
	}

	socket, exists := namespaceSocketPtrs[userID]
	if !exists {
		return fmt.Errorf("user %s not found in namespace %s", userID, companyID)
	}

	// Join the room within the company namespace
	socket.Join(soc.Room(roomName))
	return nil
}

// GetNamespaceOnlineUsers returns all online users in a specific company
func (s *SocketIOService) GetNamespaceOnlineUsers(companyID string) []string {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	companyUsers := s.namespaceUsers[companyID]
	if companyUsers == nil {
		return []string{}
	}

	users := make([]string, 0, len(companyUsers))
	for userID := range companyUsers {
		users = append(users, userID)
	}
	return users
}

// IsUserOnlineInNamespace checks if a user is online in a specific company
func (s *SocketIOService) IsUserOnlineInNamespace(userID, companyID string) bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	companyUsers := s.namespaceUsers[companyID]
	if companyUsers == nil {
		return false
	}

	_, exists := companyUsers[userID]
	return exists
}

// GetNameSpaceRoomUsers returns all users in a specific room within a company
func (s *SocketIOService) GetNameSpaceRoomUsers(companyID, roomName string) []string {
	namespace := fmt.Sprintf("/namespace-%s", companyID)

	s.mutex.RLock()
	defer s.mutex.RUnlock()

	// Get all sockets in the room within the namespace
	roomSocketIDs := make([]soc.SocketId, 0)
	s.server.Of(namespace, nil).Sockets().Range(func(sid soc.SocketId, sock *soc.Socket) bool {
		rooms := sock.Rooms()
		if rooms.Has(soc.Room(roomName)) {
			roomSocketIDs = append(roomSocketIDs, sid)
		}
		return true
	})

	// Map socket IDs back to user IDs for this company
	companyUsers := s.namespaceUsers[companyID]
	if companyUsers == nil {
		return []string{}
	}

	socketIDMap := make(map[soc.SocketId]bool)
	for _, sid := range roomSocketIDs {
		socketIDMap[sid] = true
	}

	users := make([]string, 0)
	for userID, socketID := range companyUsers {
		if socketIDMap[socketID] {
			users = append(users, userID)
		}
	}
	return users
}
